package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// @relation(SPEC-023#AC-2, SPEC-023#AC-3)

const (
	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"
	defaultGeminiModel   = "gemini-2.5-pro"
)

// GeminiClient connects directly to the Google Gemini REST API using the x-goog-api-key header.
type GeminiClient struct {
	BaseURL string
	Token   string
	Model   string
	HTTP    *http.Client

	mu sync.RWMutex
}

func (c *GeminiClient) getModel() string {
	c.mu.RLock()
	m := strings.TrimSpace(c.Model)
	c.mu.RUnlock()
	m = strings.TrimPrefix(m, "models/")
	if m == "" {
		return defaultGeminiModel
	}
	return m
}

// SetModel updates the active Gemini model in a thread-safe manner.
func (c *GeminiClient) SetModel(model string) {
	m := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	if m == "" {
		return
	}
	c.mu.Lock()
	c.Model = m
	c.mu.Unlock()
}

func (c *GeminiClient) baseURL() string {
	u := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if u == "" {
		return defaultGeminiBaseURL
	}
	return u
}

func (c *GeminiClient) httpClient(timeout time.Duration) *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: timeout}
}

func (c *GeminiClient) Name() string {
	return "gemini:" + c.getModel()
}

func (c *GeminiClient) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	if tok := strings.TrimSpace(c.Token); tok != "" {
		req.Header.Set("x-goog-api-key", tok)
	}
}

func (c *GeminiClient) buildPayload(systemPrompt, userPrompt string) map[string]any {
	genCfg := map[string]any{
		"temperature": 0.2,
	}
	if !strings.Contains(systemPrompt, "PHASE:CHAT") && strings.TrimSpace(systemPrompt) != "ping" {
		genCfg["responseMimeType"] = "application/json"
	}
	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": userPrompt}},
			},
		},
		"generationConfig": genCfg,
	}
	if strings.TrimSpace(systemPrompt) != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		}
	}
	return payload
}

type geminiGenerateResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text    string `json:"text"`
				Thought bool   `json:"thought,omitempty"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

func extractGeminiText(resp geminiGenerateResponse) (string, error) {
	if resp.Error != nil && resp.Error.Message != "" {
		return "", fmt.Errorf("gemini error (%s): %s", resp.Error.Status, resp.Error.Message)
	}
	if len(resp.Candidates) == 0 {
		return "", nil
	}
	var b strings.Builder
	for _, p := range resp.Candidates[0].Content.Parts {
		if p.Thought || p.Text == "" {
			continue
		}
		b.WriteString(p.Text)
	}
	return b.String(), nil
}

// Complete executes a single non-streaming generateContent request against the Gemini REST API.
func (c *GeminiClient) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", c.baseURL(), url.PathEscape(c.getModel()))
	buf, err := json.Marshal(c.buildPayload(systemPrompt, userPrompt))
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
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
		return "", fmt.Errorf("gemini endpoint %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	var parsed geminiGenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	return extractGeminiText(parsed)
}

// CompleteStream streams incremental deltas from streamGenerateContent?alt=sse.
func (c *GeminiClient) CompleteStream(
	ctx context.Context,
	systemPrompt, userPrompt string,
	onDelta func(delta string) error,
) (string, error) {
	endpoint := fmt.Sprintf("%s/models/%s:streamGenerateContent?alt=sse", c.baseURL(), url.PathEscape(c.getModel()))
	buf, err := json.Marshal(c.buildPayload(systemPrompt, userPrompt))
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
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
		return "", fmt.Errorf("gemini endpoint %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var parsed geminiGenerateResponse
		if decodeErr := json.NewDecoder(resp.Body).Decode(&parsed); decodeErr != nil {
			return "", decodeErr
		}
		full, exErr := extractGeminiText(parsed)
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
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk geminiGenerateResponse
		if uErr := json.Unmarshal([]byte(data), &chunk); uErr != nil {
			continue
		}
		delta, exErr := extractGeminiText(chunk)
		if exErr != nil {
			return full.String(), exErr
		}
		if delta == "" {
			continue
		}
		full.WriteString(delta)
		if onDelta != nil {
			if cbErr := onDelta(delta); cbErr != nil {
				return full.String(), cbErr
			}
		}
	}
	if scanErr := sc.Err(); scanErr != nil {
		return full.String(), scanErr
	}
	return full.String(), nil
}

// ListModels queries the Gemini /models endpoint and returns models supporting generateContent.
func (c *GeminiClient) ListModels(ctx context.Context) ([]AvailableModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+"/models?pageSize=200", nil)
	if err != nil {
		return nil, err
	}
	if tok := strings.TrimSpace(c.Token); tok != "" {
		req.Header.Set("x-goog-api-key", tok)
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
		return nil, fmt.Errorf("gemini models HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Models []struct {
			Name                       string   `json:"name"`
			DisplayName                string   `json:"displayName"`
			SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse gemini models response: %w", err)
	}
	out := make([]AvailableModel, 0, len(parsed.Models))
	for _, m := range parsed.Models {
		if len(m.SupportedGenerationMethods) > 0 {
			supported := false
			for _, method := range m.SupportedGenerationMethods {
				if method == "generateContent" {
					supported = true
					break
				}
			}
			if !supported {
				continue
			}
		}
		id := strings.TrimPrefix(strings.TrimSpace(m.Name), "models/")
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
