package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// @relation(SPEC-023#AC-2, SPEC-023#AC-3)

const (
	defaultAnthropicEndpoint = "https://api.anthropic.com/v1/messages"
	defaultAnthropicModel    = "claude-sonnet-4-5"
	anthropicAPIVersion      = "2023-06-01"
)

// AnthropicClient connects directly to the Anthropic Messages API using x-api-key header authentication.
type AnthropicClient struct {
	Endpoint string
	Token    string
	Model    string
	HTTP     *http.Client

	mu sync.RWMutex
}

func (c *AnthropicClient) getModel() string {
	c.mu.RLock()
	m := strings.TrimSpace(c.Model)
	c.mu.RUnlock()
	if m == "" {
		return defaultAnthropicModel
	}
	return m
}

// SetModel updates the active Claude model in a thread-safe manner.
func (c *AnthropicClient) SetModel(model string) {
	m := strings.TrimSpace(model)
	if m == "" {
		return
	}
	c.mu.Lock()
	c.Model = m
	c.mu.Unlock()
}

func (c *AnthropicClient) messagesURL() string {
	u := strings.TrimSpace(c.Endpoint)
	if u == "" {
		return defaultAnthropicEndpoint
	}
	u = strings.TrimRight(u, "/")
	if strings.HasSuffix(u, "/messages") {
		return u
	}
	if strings.HasSuffix(u, "/v1") {
		return u + "/messages"
	}
	return u + "/v1/messages"
}

func (c *AnthropicClient) modelsURL() string {
	u := c.messagesURL()
	if idx := strings.Index(u, "/messages"); idx != -1 {
		return u[:idx] + "/models"
	}
	return strings.TrimRight(u, "/") + "/models"
}

func (c *AnthropicClient) httpClient(timeout time.Duration) *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: timeout}
}

func (c *AnthropicClient) Name() string {
	return "anthropic:" + c.getModel()
}

func (c *AnthropicClient) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", anthropicAPIVersion)
	if tok := strings.TrimSpace(c.Token); tok != "" {
		req.Header.Set("x-api-key", tok)
	}
}

func (c *AnthropicClient) buildPayload(systemPrompt, userPrompt string, stream bool) map[string]any {
	payload := map[string]any{
		"model":       c.getModel(),
		"max_tokens":  8192,
		"temperature": 0.2,
		"messages": []map[string]string{
			{"role": "user", "content": userPrompt},
		},
	}
	if strings.TrimSpace(systemPrompt) != "" {
		payload["system"] = systemPrompt
	}
	if stream {
		payload["stream"] = true
	}
	return payload
}

type anthropicMessageResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func extractAnthropicText(resp anthropicMessageResponse) (string, error) {
	if resp.Error != nil && resp.Error.Message != "" {
		return "", fmt.Errorf("anthropic error (%s): %s", resp.Error.Type, resp.Error.Message)
	}
	var b strings.Builder
	for _, blk := range resp.Content {
		if blk.Type == "text" {
			b.WriteString(blk.Text)
		}
	}
	return b.String(), nil
}

// Complete executes a single non-streaming request against the Anthropic Messages API.
func (c *AnthropicClient) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	buf, err := json.Marshal(c.buildPayload(systemPrompt, userPrompt, false))
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.messagesURL(), bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	c.setHeaders(req)

	resp, err := c.httpClient(60 * time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("anthropic endpoint %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	var parsed anthropicMessageResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	return extractAnthropicText(parsed)
}

// CompleteStream streams incremental text deltas from the Anthropic Messages API over SSE.
func (c *AnthropicClient) CompleteStream(
	ctx context.Context,
	systemPrompt, userPrompt string,
	onDelta func(delta string) error,
) (string, error) {
	buf, err := json.Marshal(c.buildPayload(systemPrompt, userPrompt, true))
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.messagesURL(), bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	c.setHeaders(req)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.httpClient(90 * time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("anthropic endpoint %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var parsed anthropicMessageResponse
		if decodeErr := json.NewDecoder(resp.Body).Decode(&parsed); decodeErr != nil {
			return "", decodeErr
		}
		full, exErr := extractAnthropicText(parsed)
		if exErr != nil {
			return "", exErr
		}
		if emitErr := emitChunkedDeltas(ctx, full, 24, onDelta); emitErr != nil {
			return "", emitErr
		}
		return full, nil
	}

	var full strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	for sc.Scan() {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return full.String(), ctxErr
		}
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		var ev struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
			Error *struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error,omitempty"`
		}
		if uErr := json.Unmarshal([]byte(data), &ev); uErr != nil {
			continue
		}
		switch ev.Type {
		case "error":
			if ev.Error != nil && ev.Error.Message != "" {
				return full.String(), fmt.Errorf("anthropic stream error (%s): %s", ev.Error.Type, ev.Error.Message)
			}
			return full.String(), fmt.Errorf("anthropic stream error")
		case "message_stop":
			return full.String(), nil
		case "content_block_delta":
			if ev.Delta.Type != "text_delta" || ev.Delta.Text == "" {
				continue
			}
			full.WriteString(ev.Delta.Text)
			if onDelta != nil {
				if cbErr := onDelta(ev.Delta.Text); cbErr != nil {
					return full.String(), cbErr
				}
			}
		}
	}
	if scanErr := sc.Err(); scanErr != nil {
		return full.String(), scanErr
	}
	return full.String(), nil
}

// ListModels queries the Anthropic /v1/models endpoint for models authorized for this API key.
func (c *AnthropicClient) ListModels(ctx context.Context) ([]AvailableModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.modelsURL(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("anthropic-version", anthropicAPIVersion)
	if tok := strings.TrimSpace(c.Token); tok != "" {
		req.Header.Set("x-api-key", tok)
	}

	resp, err := c.httpClient(15 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("anthropic models HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse anthropic models response: %w", err)
	}
	out := make([]AvailableModel, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(m.DisplayName)
		if name == "" {
			name = id
		}
		out = append(out, AvailableModel{ID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
