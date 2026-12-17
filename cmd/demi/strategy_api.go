package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"demiurge/internal/db"
	"demiurge/internal/logging"
	"demiurge/internal/verify"
)

func (s *Server) handleGetProductCharter(w http.ResponseWriter, r *http.Request) {
	ch, err := verify.LoadProductCharter(s.effectiveSpecsDir())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (s *Server) handleDiffProductCharter(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("failed to read request body"))
		return
	}
	var proposed *verify.ProductCharter
	if len(strings.TrimSpace(string(body))) > 0 {
		var ch verify.ProductCharter
		if uErr := json.Unmarshal(body, &ch); uErr != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid json: %w", uErr))
			return
		}
		proposed = &ch
	}
	diff, err := verify.DiffProductCharter(s.effectiveSpecsDir(), proposed)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (s *Server) handleUpdateProductCharter(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "strategy.product.update", "product.md")
	if !ok {
		return
	}
	var ch verify.ProductCharter
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&ch); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid json: %w", err))
		return
	}
	specsDir := s.effectiveSpecsDir()
	diff, err := verify.DiffProductCharter(specsDir, &ch)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := verify.SaveProductCharter(specsDir, ch)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if s.Assurance != nil {
		_ = s.Assurance.ScanStatic()
	}
	logging.Audit(r.Context(), actor, "strategy.product.update", "product.md", "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{
		"product": saved,
		"diff":    diff,
	})
}

func (s *Server) handleListStrategyThemes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	status := r.URL.Query().Get("status")
	themes, err := s.Store.ListStrategyThemes(ctx, status)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	var report verify.AssuranceReport
	if s.Assurance != nil {
		var repErr error
		report, repErr = s.Assurance.BuildReport(ctx)
		if repErr != nil {
			writeErr(w, http.StatusInternalServerError, repErr)
			return
		}
	}

	withProgress, err := verify.ComputeStrategyProgress(ctx, s.Store, themes, report)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	unlinkedStories, err := s.Store.ListUnlinkedStoriesForStrategy(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	allStories, err := s.Store.ListItems(ctx, "story", "", "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"themes":           withProgress,
		"unlinked_stories": unlinkedStories,
		"all_stories":      allStories,
	})
}

func (s *Server) handleCreateStrategyTheme(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "strategy.theme.create", "strategy_themes")
	if !ok {
		return
	}
	var req db.StrategyTheme
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid json: %w", err))
		return
	}
	created, err := s.Store.CreateStrategyTheme(r.Context(), req)
	if err != nil {
		if errors.Is(err, db.ErrInvalidStrategyInput) || errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "strategy.theme.create", created.Key, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateStrategyTheme(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	actor, ok := s.requireAdmin(w, r, "strategy.theme.update", key)
	if !ok {
		return
	}
	var req db.StrategyTheme
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid json: %w", err))
		return
	}
	updated, err := s.Store.UpdateStrategyTheme(r.Context(), key, req)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeErr(w, http.StatusNotFound, err)
		case errors.Is(err, db.ErrInvalidStrategyInput):
			writeErr(w, http.StatusBadRequest, err)
		default:
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	logging.Audit(r.Context(), actor, "strategy.theme.update", updated.Key, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteStrategyTheme(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	actor, ok := s.requireAdmin(w, r, "strategy.theme.delete", key)
	if !ok {
		return
	}
	if err := s.Store.DeleteStrategyTheme(r.Context(), key); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "strategy.theme.delete", strings.ToUpper(strings.TrimSpace(key)), "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": strings.ToUpper(strings.TrimSpace(key))})
}

func (s *Server) handleLinkStrategyStory(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	actor, ok := s.requireAdmin(w, r, "strategy.theme.link_story", key)
	if !ok {
		return
	}
	var req struct {
		StoryKey string `json:"story_key"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid json: %w", err))
		return
	}
	if err := s.Store.LinkStrategyStory(r.Context(), key, req.StoryKey, actor); err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeErr(w, http.StatusNotFound, err)
		case errors.Is(err, db.ErrInvalidStrategyInput):
			writeErr(w, http.StatusBadRequest, err)
		default:
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	updated, err := s.Store.GetStrategyThemeByKey(r.Context(), key)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "strategy.theme.link_story", key, "success", "story_key", strings.ToUpper(req.StoryKey), "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleUnlinkStrategyStory(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	storyKey := r.PathValue("storyKey")
	actor, ok := s.requireAdmin(w, r, "strategy.theme.unlink_story", key)
	if !ok {
		return
	}
	if err := s.Store.UnlinkStrategyStory(r.Context(), key, storyKey); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	updated, err := s.Store.GetStrategyThemeByKey(r.Context(), key)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "strategy.theme.unlink_story", key, "success", "story_key", storyKey, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleStrategySyncDiff(w http.ResponseWriter, r *http.Request) {
	specsDir := s.effectiveSpecsDir()
	productDiff, err := verify.DiffProductCharter(specsDir, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	themeDiffs, err := verify.DiffStrategyWithDir(r.Context(), s.Store, specsDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"product_diff": productDiff,
		"themes":       themeDiffs,
	})
}

func (s *Server) handleStrategySyncImport(w http.ResponseWriter, r *http.Request) {
	specsDir := s.effectiveSpecsDir()
	actor, ok := s.requireAdmin(w, r, "strategy.sync.import", specsDir)
	if !ok {
		return
	}
	n, err := verify.SyncStrategyFromDir(r.Context(), s.Store, specsDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "strategy.sync.import", specsDir, "success", "imported", n, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"imported": n})
}

func (s *Server) handleStrategySyncExport(w http.ResponseWriter, r *http.Request) {
	specsDir := s.effectiveSpecsDir()
	actor, ok := s.requireAdmin(w, r, "strategy.sync.export", specsDir)
	if !ok {
		return
	}
	n, err := verify.ExportStrategyToDir(r.Context(), s.Store, specsDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "strategy.sync.export", specsDir, "success", "exported", n, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"exported": n})
}
