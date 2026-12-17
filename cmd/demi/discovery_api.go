package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"demiurge/internal/db"
	"demiurge/internal/logging"
	"demiurge/internal/verify"
)

func (s *Server) handleListDiscoveryInsights(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("store not initialized"))
		return
	}
	ctx := r.Context()
	q := r.URL.Query()
	insights, err := s.Store.ListDiscoveryInsights(ctx, q.Get("source_type"), q.Get("q"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	gaps, err := s.Store.GetDiscoveryTraceabilityGaps(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	stories, err := s.Store.ListItems(ctx, "story", "", "")
	if err != nil {
		stories = []db.Item{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"insights": insights,
		"gaps":     gaps,
		"stories":  stories,
	})
}

func (s *Server) handleCreateDiscoveryInsight(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.insight.create", "discovery_insights")
	if !ok {
		return
	}
	var req db.DiscoveryInsight
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	req.CreatedBy = actor
	created, err := s.Store.CreateDiscoveryInsight(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	logging.Audit(r.Context(), actor, "discovery.insight.create", created.Key, "success", "source_type", created.SourceType, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateDiscoveryInsight(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.insight.update", "discovery_insights")
	if !ok {
		return
	}
	key := strings.ToUpper(strings.TrimSpace(r.PathValue("key")))
	if key == "" {
		writeErr(w, http.StatusBadRequest, errors.New("insight key is required"))
		return
	}
	var req db.DiscoveryInsight
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	req.Key = key
	updated, err := s.Store.UpdateDiscoveryInsight(r.Context(), req)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, fmt.Errorf("insight %s not found", key))
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	logging.Audit(r.Context(), actor, "discovery.insight.update", updated.Key, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleLinkDiscoveryStory(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.insight.link_story", "discovery_story_links")
	if !ok {
		return
	}
	insightKey := strings.ToUpper(strings.TrimSpace(r.PathValue("key")))
	var req struct {
		StoryKey string `json:"story_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.StoryKey) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("story_key is required"))
		return
	}
	if err := s.Store.LinkInsightStory(r.Context(), insightKey, req.StoryKey, actor); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ins, err := s.Store.GetDiscoveryInsightByKey(r.Context(), insightKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "discovery.insight.link_story", insightKey, "success", "story_key", strings.ToUpper(req.StoryKey), "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, ins)
}

func (s *Server) handleUnlinkDiscoveryStory(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.insight.unlink_story", "discovery_story_links")
	if !ok {
		return
	}
	insightKey := strings.ToUpper(strings.TrimSpace(r.PathValue("key")))
	storyKey := strings.ToUpper(strings.TrimSpace(r.PathValue("storyKey")))
	if err := s.Store.UnlinkInsightStory(r.Context(), insightKey, storyKey); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ins, err := s.Store.GetDiscoveryInsightByKey(r.Context(), insightKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "discovery.insight.unlink_story", insightKey, "success", "story_key", storyKey, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, ins)
}

// @relation(SPEC-004)
// @relation(SPEC-014)
func (s *Server) handleCreateStoryFromInsight(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.insight.create_story", "items")
	if !ok {
		return
	}
	ctx := r.Context()
	insightKey := strings.ToUpper(strings.TrimSpace(r.PathValue("key")))
	ins, err := s.Store.GetDiscoveryInsightByKey(ctx, insightKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, fmt.Errorf("insight %s not found", insightKey))
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	var req struct {
		Title     string `json:"title"`
		Component string `json:"component"`
		BodyMD    string `json:"body_md"`
		Priority  int    `json:"priority"`
		Status    string `json:"status"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = ins.Title
	}
	component := strings.TrimSpace(req.Component)
	if component == "" {
		component = "core"
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "draft"
	}
	priority := req.Priority
	if priority < 1 || priority > 5 {
		priority = ins.Severity
	}
	body := strings.TrimSpace(req.BodyMD)
	if body == "" {
		body = fmt.Sprintf("## ユーザーストーリー\n%s として、%s の課題を解決したい。\n\n## 根拠インサイト\n- 出典: %s (%s)\n- 元インサイト: %s\n\n%s",
			ins.TargetPersona, ins.Title, ins.Key, ins.EvidenceSource, ins.Title, ins.SummaryMD)
	}

	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	var key string
	for {
		key, err = s.Store.NextKeyTx(ctx, tx, "story")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		var exists int
		if qErr := tx.QueryRowContext(ctx, `SELECT 1 FROM items WHERE key = ?`, key).Scan(&exists); qErr != nil {
			break
		}
	}
	sourceRef := ins.Key
	story, err := s.Store.CreateItemTx(ctx, tx, db.Item{
		Key:       key,
		ItemType:  "story",
		Title:     title,
		BodyMD:    body,
		Status:    status,
		Component: component,
		Priority:  priority,
		CreatedBy: actor,
		SourceRef: &sourceRef,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.Store.LinkInsightStory(ctx, ins.Key, story.Key, actor); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	updatedIns, _ := s.Store.GetDiscoveryInsightByKey(ctx, ins.Key)
	logging.Audit(ctx, actor, "discovery.insight.create_story", story.Key, "success", "insight_key", ins.Key, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]any{
		"story":   story,
		"insight": updatedIns,
	})
}

func (s *Server) handleDiscoverySyncDiff(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("store not initialized"))
		return
	}
	specsDir := strings.TrimSpace(s.SpecsDir)
	if specsDir == "" {
		specsDir = "./specs"
	}
	diff, err := verify.DiffDiscoveryWithDir(r.Context(), s.Store, specsDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (s *Server) handleDiscoverySyncImport(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.sync.import", "discovery_insights")
	if !ok {
		return
	}
	specsDir := strings.TrimSpace(s.SpecsDir)
	if specsDir == "" {
		specsDir = "./specs"
	}
	n, err := verify.SyncDiscoveryFromDir(r.Context(), s.Store, specsDir)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	logging.Audit(r.Context(), actor, "discovery.sync.import", specsDir, "success", "imported", n, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"imported": n})
}

func (s *Server) handleDiscoverySyncExport(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.sync.export", "discovery_insights")
	if !ok {
		return
	}
	specsDir := strings.TrimSpace(s.SpecsDir)
	if specsDir == "" {
		specsDir = "./specs"
	}
	n, err := verify.ExportDiscoveryToDir(r.Context(), s.Store, specsDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "discovery.sync.export", specsDir, "success", "exported", n, "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"exported": n, "discovery_dir": specsDir + "/discovery"})
}
