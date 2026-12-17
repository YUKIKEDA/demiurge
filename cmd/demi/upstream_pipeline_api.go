package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/logging"
	"demiurge/internal/verify"
)

func (s *Server) wireUpstreamHooks() {
	if s.Grill == nil {
		return
	}
	if s.Grill.EARSValidator == nil {
		s.Grill.EARSValidator = func(specKey, bodyMD string) ai.EARSSpecValidation {
			report := verify.ParseAndLintEARS(specKey, bodyMD)
			issues := make([]ai.EARSLintIssueSummary, 0)
			for _, cl := range report.Clauses {
				for _, iss := range cl.Issues {
					issues = append(issues, ai.EARSLintIssueSummary{
						Code:     iss.Code,
						Severity: iss.Severity,
						Message:  fmt.Sprintf("[%s] %s", cl.ID, iss.Message),
					})
				}
			}
			if len(report.Clauses) == 0 && !report.Valid {
				issues = append(issues, ai.EARSLintIssueSummary{
					Code:     "EARS_NO_CLAUSES",
					Severity: "error",
					Message:  report.Summary,
				})
			}
			return ai.EARSSpecValidation{
				SpecKey:      report.SpecKey,
				Valid:        report.Valid,
				ErrorCount:   report.ErrorCount,
				WarningCount: report.WarningCount,
				Summary:      report.Summary,
				Issues:       issues,
			}
		}
	}
	if s.Grill.CharterLoader == nil {
		s.Grill.CharterLoader = func() ([]string, []string, error) {
			if s.SpecsDir == "" {
				return nil, nil, nil
			}
			ch, err := verify.LoadProductCharter(filepath.Join(s.SpecsDir, "product.md"))
			if err != nil {
				return nil, nil, err
			}
			return ch.Principles, ch.NonGoals, nil
		}
	}
	if s.Grill.GitOpsExporter == nil {
		s.Grill.GitOpsExporter = func(ctx context.Context) error {
			if s.SpecsDir == "" || !s.SpecsLoaded {
				return nil
			}
			_, err := verify.ExportToDir(ctx, s.Store, s.SpecsDir)
			return err
		}
	}
}

func (s *Server) handleListUpstreamProposals(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	items, err := s.Store.ListProposalQueueItems(r.Context(), status)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]ai.UpstreamProposalResponse, 0, len(items))
	for _, it := range items {
		var cascade ai.UpstreamCascadeOutput
		_ = json.Unmarshal([]byte(it.ProposalJSON), &cascade)
		if s.Grill != nil {
			_ = s.Grill.ValidateCascadeEARS(&cascade)
		}
		var conflicts []ai.NonGoalConflict
		_ = json.Unmarshal([]byte(it.NonGoalConflictsJSON), &conflicts)
		if conflicts == nil {
			conflicts = []ai.NonGoalConflict{}
		}
		out = append(out, ai.UpstreamProposalResponse{
			QueueItem:        it,
			Cascade:          cascade,
			NonGoalConflicts: conflicts,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGenerateUpstreamProposal(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "upstream.proposal.generate", "proposal_queue")
	if !ok {
		return
	}
	var req struct {
		SourceType string `json:"source_type"`
		SourceRef  string `json:"source_ref"`
		SourceText string `json:"source_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.Grill.GenerateUpstreamCascade(r.Context(), req.SourceType, req.SourceRef, req.SourceText, actor)
	if errors.Is(err, ai.ErrInvalidUpstreamProposal) {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "upstream.proposal.generate", res.QueueItem.ID, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleLintUpstreamProposal(w http.ResponseWriter, r *http.Request) {
	var cascade ai.UpstreamCascadeOutput
	if err := json.NewDecoder(r.Body).Decode(&cascade); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var earsErrors []string
	if s.Grill != nil {
		earsErrors = s.Grill.ValidateCascadeEARS(&cascade)
	}
	if earsErrors == nil {
		earsErrors = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cascade":     cascade,
		"ears_errors": earsErrors,
	})
}

func (s *Server) handleApproveUpstreamProposal(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	actor, ok := s.requireAdmin(w, r, "upstream.proposal.approve", id)
	if !ok {
		return
	}
	var req struct {
		OverrideReason string                    `json:"override_reason"`
		Cascade        *ai.UpstreamCascadeOutput `json:"cascade"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	res, err := s.Grill.ApproveUpstreamProposal(r.Context(), id, actor, req.OverrideReason, req.Cascade)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if errors.Is(err, ai.ErrOverrideReasonRequired) || errors.Is(err, ai.ErrInvalidEARSSpec) || errors.Is(err, ai.ErrInvalidUpstreamProposal) {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "upstream.proposal.approve", id, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeferUpstreamProposal(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	actor, ok := s.requireAdmin(w, r, "upstream.proposal.defer", id)
	if !ok {
		return
	}
	var req struct {
		DeferReason string `json:"defer_reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.Grill.DeferUpstreamProposal(r.Context(), id, actor, req.DeferReason)
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if errors.Is(err, db.ErrInvalidProposalQueue) || errors.Is(err, ai.ErrInvalidUpstreamProposal) {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	logging.Audit(r.Context(), actor, "upstream.proposal.defer", id, "success", "remote_addr", r.RemoteAddr)
	writeJSON(w, http.StatusOK, updated)
}
