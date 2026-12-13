package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// AvailableModel represents a model dynamically discovered from a connected AI provider.
type AvailableModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ModelLister is implemented by live AI providers that can enumerate models authorized for the current account.
type ModelLister interface {
	ListModels(ctx context.Context) ([]AvailableModel, error)
}

// @relation(SPEC-019)
// ListModels queries the official GitHub Copilot SDK for models authorized for this account/session.
func (c *CopilotSDKClient) ListModels(ctx context.Context) ([]AvailableModel, error) {
	cl, err := c.ensureClient(ctx)
	if err != nil {
		return nil, err
	}
	infos, err := cl.ListModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("copilot list models: %w", err)
	}
	out := make([]AvailableModel, 0, len(infos))
	for _, m := range infos {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = id
		}
		out = append(out, AvailableModel{ID: id, Name: name})
	}
	return out, nil
}

// @relation(SPEC-019)
// ListModels queries an OpenAI-compatible /models endpoint derived from the configured chat completions URL.
func (c *CopilotHTTPClient) ListModels(ctx context.Context) ([]AvailableModel, error) {
	modelsURL := deriveModelsURL(c.Endpoint)
	if modelsURL == "" {
		return nil, fmt.Errorf("models endpoint cannot be derived")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("models endpoint HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse models response: %w", err)
	}
	out := make([]AvailableModel, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = id
		}
		out = append(out, AvailableModel{ID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func deriveModelsURL(chatEndpoint string) string {
	u := strings.TrimSpace(chatEndpoint)
	if u == "" {
		return ""
	}
	if idx := strings.Index(u, "/chat/completions"); idx != -1 {
		return u[:idx] + "/models"
	}
	return strings.TrimRight(u, "/") + "/models"
}
