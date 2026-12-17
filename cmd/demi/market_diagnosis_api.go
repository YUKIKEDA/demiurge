package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/discovery"
	"demiurge/internal/verify"
)

func (s *Server) ensureDiscoveryScheduler() *discovery.Scheduler {
	s.discoveryMu.Lock()
	defer s.discoveryMu.Unlock()
	if s.Discovery == nil {
		s.Discovery = &discovery.Scheduler{
			Store: s.Store,
			AIProvider: func() (ai.Client, func()) {
				return s.ensureAIManager().Acquire()
			},
			CharterLoader: func() string {
				if s.SpecsDir == "" {
					return ""
				}
				ch, err := verify.LoadProductCharter(filepath.Join(s.SpecsDir, "product.md"))
				if err != nil {
					return ""
				}
				return fmt.Sprintf("Purpose: %s\nPrinciples: %s\nNon-Goals: %s",
					ch.Purpose, strings.Join(ch.Principles, "; "), strings.Join(ch.NonGoals, "; "))
			},
		}
	}
	return s.Discovery
}

func (s *Server) handleListMarketWatchlists(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListMarketWatchlists(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateMarketWatchlist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, "discovery.watchlist.create", "market_watchlists"); !ok {
		return
	}
	var req db.MarketWatchlist
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	created, err := s.Store.CreateMarketWatchlist(r.Context(), req)
	if errors.Is(err, db.ErrInvalidDiscovery) {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateMarketWatchlist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, "discovery.watchlist.update", "market_watchlists"); !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req db.MarketWatchlist
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	req.ID = id
	updated, err := s.Store.UpdateMarketWatchlist(r.Context(), req)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if errors.Is(err, db.ErrInvalidDiscovery) {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteMarketWatchlist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, "discovery.watchlist.delete", "market_watchlists"); !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.Store.DeleteMarketWatchlist(r.Context(), id); errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleRunMarketWatchlist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r, "discovery.watchlist.run", "market_watchlists"); !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Context string `json:"context"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	res, err := s.ensureDiscoveryScheduler().RunWatchlist(r.Context(), id, req.Context)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListMarketSignals(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("source_kind"))
	list, err := s.Store.ListMarketSignals(r.Context(), kind, 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateCustomerVoice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title     string `json:"title"`
		Summary   string `json:"summary"`
		SourceURL string `json:"source_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sig, err := s.Store.RecordMarketSignal(r.Context(), db.MarketSignal{
		SourceKind: "customer_voice",
		Title:      req.Title,
		Summary:    req.Summary,
		SourceURL:  req.SourceURL,
	})
	if errors.Is(err, db.ErrInvalidDiscovery) {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if errors.Is(err, db.ErrDuplicateSignal) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, sig)
}

func (s *Server) handleListValueDiagnosisReports(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.ListValueDiagnosisReports(r.Context(), 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]discovery.ParsedDiagnosisReport, 0, len(rows))
	for _, rep := range rows {
		out = append(out, discovery.ParseDiagnosisReport(rep))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRunValueDiagnosis(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "discovery.diagnosis.run", "value_diagnosis_reports")
	if !ok {
		return
	}
	rep, err := s.ensureDiscoveryScheduler().RunDiagnosis(r.Context(), actor, "manual")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, rep)
}
