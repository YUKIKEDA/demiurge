package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// @relation(SPEC-018)
// StreamingClient is an optional extension to Client for AI providers that stream incremental deltas.
type StreamingClient interface {
	Client
	CompleteStream(ctx context.Context, systemPrompt, userPrompt string, onDelta func(delta string) error) (string, error)
}

// @relation(SPEC-018)
// CompleteWithStream streams completion deltas via StreamingClient when supported,
// or falls back to Client.Complete and emits rune-safe chunks while honoring ctx cancellation.
func CompleteWithStream(
	ctx context.Context,
	cl Client,
	systemPrompt, userPrompt string,
	onDelta func(delta string) error,
) (string, error) {
	if cl == nil {
		return "", fmt.Errorf("ai client is nil")
	}
	if sc, ok := cl.(StreamingClient); ok {
		return sc.CompleteStream(ctx, systemPrompt, userPrompt, onDelta)
	}
	full, err := cl.Complete(ctx, systemPrompt, userPrompt)
	if err != nil {
		return "", err
	}
	if err := emitChunkedDeltas(ctx, full, 24, onDelta); err != nil {
		return "", err
	}
	return full, nil
}

// emitChunkedDeltas splits text into rune-safe chunks so non-streaming providers
// deliver progressive SSE updates and respect context cancellation.
func emitChunkedDeltas(ctx context.Context, text string, chunkRunes int, onDelta func(delta string) error) error {
	if onDelta == nil || text == "" {
		return nil
	}
	if chunkRunes <= 0 {
		chunkRunes = 24
	}
	runes := []rune(text)
	for i := 0; i < len(runes); i += chunkRunes {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := i + chunkRunes
		if end > len(runes) {
			end = len(runes)
		}
		if err := onDelta(string(runes[i:end])); err != nil {
			return err
		}
	}
	return nil
}

// @relation(SPEC-018)
// CompleteStream calls an OpenAI-compatible Chat Completions endpoint with stream=true
// and invokes onDelta as SSE content tokens arrive.
func (c *CopilotHTTPClient) CompleteStream(
	ctx context.Context,
	systemPrompt, userPrompt string,
	onDelta func(delta string) error,
) (string, error) {
	model := c.getModel()
	payload := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"stream": true,
	}
	if c.supportsTemperature(model) {
		payload["temperature"] = 0.2
	}
	if !strings.Contains(systemPrompt, "PHASE:CHAT") && strings.TrimSpace(systemPrompt) != "ping" {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("copilot endpoint %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	// Fallback if the endpoint responds with a single JSON payload instead of SSE.
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var parsed struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if decodeErr := json.NewDecoder(resp.Body).Decode(&parsed); decodeErr != nil {
			return "", decodeErr
		}
		if len(parsed.Choices) == 0 {
			return "", fmt.Errorf("empty choices from copilot endpoint")
		}
		full := parsed.Choices[0].Message.Content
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
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if unmarshalErr := json.Unmarshal([]byte(data), &chunk); unmarshalErr != nil {
			continue
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta.Content
		if delta == "" {
			delta = chunk.Choices[0].Message.Content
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
