package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/logging"
	"demiurge/internal/runner"
	"demiurge/internal/verify"
)

type sseWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
	mu sync.Mutex
}

// @relation(SPEC-019)
// newSSEWriter configures SSE response headers and verifies ResponseController.Flush() works through WrapHTTP.
func newSSEWriter(w http.ResponseWriter) (*sseWriter, error) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if err := rc.Flush(); err != nil {
		return nil, err
	}
	return &sseWriter{w: w, rc: rc}, nil
}

func (sw *sseWriter) Send(event string, payload any) error {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if event != "" {
		if _, writeErr := fmt.Fprintf(sw.w, "event: %s\n", event); writeErr != nil {
			return writeErr
		}
	}
	if _, writeErr := fmt.Fprintf(sw.w, "data: %s\n\n", data); writeErr != nil {
		return writeErr
	}
	return sw.rc.Flush()
}

// @relation(SPEC-018)
func (s *Server) handleAIChatStream(w http.ResponseWriter, r *http.Request) {
	var req aiChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		writeErr(w, http.StatusBadRequest, errors.New("message is required"))
		return
	}

	cl, release, scope, login, _ := s.resolveAIForRequest(r)
	defer release()
	sysPrompt, userPrompt, contextLabel := s.buildAIChatPrompt(r.Context(), req, msg)

	sw, err := newSSEWriter(w)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported: %w", err))
		return
	}

	_ = sw.Send("meta", map[string]any{
		"provider":      cl.Name(),
		"scope":         scope,
		"login":         login,
		"context_label": contextLabel,
	})

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	reply, streamErr := ai.CompleteWithStream(ctx, cl, sysPrompt, userPrompt, func(delta string) error {
		if delta == "" {
			return nil
		}
		return sw.Send("delta", map[string]string{"text": delta})
	})
	if streamErr != nil {
		if errors.Is(streamErr, context.Canceled) || r.Context().Err() != nil {
			return
		}
		_ = sw.Send("error", map[string]string{"error": streamErr.Error()})
		return
	}

	_ = sw.Send("done", map[string]any{
		"reply":         strings.TrimSpace(reply),
		"provider":      cl.Name(),
		"scope":         scope,
		"login":         login,
		"context_label": contextLabel,
	})
}

// @relation(SPEC-010)
func (s *Server) handleRunAssuranceVerifyStream(w http.ResponseWriter, r *http.Request) {
	if s.Assurance == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("assurance engine not initialized"))
		return
	}

	sw, err := newSSEWriter(w)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported: %w", err))
		return
	}

	runErr := s.Assurance.RunLiveVerificationStream(r.Context(), func(ev verify.LiveProgressEvent) {
		if r.Context().Err() != nil {
			return
		}
		_ = sw.Send("progress", ev)
	})
	if runErr != nil {
		if errors.Is(runErr, context.Canceled) || r.Context().Err() != nil {
			return
		}
		_ = sw.Send("error", map[string]string{"error": runErr.Error()})
		return
	}

	rep, repErr := s.Assurance.BuildReport(r.Context())
	if repErr != nil {
		_ = sw.Send("error", map[string]string{"error": repErr.Error()})
		return
	}
	_ = sw.Send("done", rep)
}

// @relation(SPEC-010, SPEC-023#AC-4)
func (s *Server) handleStartRunnerStream(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r, "runner.start", "runner")
	if !ok {
		return
	}
	if s.Runner == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("runner not initialized"))
		return
	}
	var req runner.RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	req.StartedBy = actor
	cl, rel, scope, _, _ := s.resolveAIForRequest(r)
	defer rel()
	if scope == "personal" {
		if execAgent, isAgent := cl.(ai.AgentExecutor); isAgent {
			req.AgentOverride = execAgent
		}
	}

	sw, err := newSSEWriter(w)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported: %w", err))
		return
	}

	job, runErr := s.Runner.StartWithProgress(r.Context(), req, func(ev runner.ProgressEvent) {
		if r.Context().Err() != nil {
			return
		}
		_ = sw.Send(ev.Type, ev)
	})
	if runErr != nil {
		if errors.Is(runErr, context.Canceled) || r.Context().Err() != nil {
			return
		}
		_ = sw.Send("error", map[string]any{"error": runErr.Error(), "job": job})
		return
	}
	logging.Audit(r.Context(), actor, "runner.start", req.SpecKey, "ok", "mode", req.Mode, "job_id", job.ID, "stream", true)
	_ = sw.Send("done", job)
}

// @relation(SPEC-010)
func (s *Server) handleStreamRunnerJob(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("store not initialized"))
		return
	}
	jobID := strings.TrimSpace(r.PathValue("id"))
	if jobID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("invalid job id"))
		return
	}

	findJob := func(ctx context.Context) (db.ImplJob, bool, error) {
		jobs, listErr := s.Store.ListImplJobs(ctx, 200)
		if listErr != nil {
			return db.ImplJob{}, false, listErr
		}
		for _, j := range jobs {
			if j.ID == jobID {
				return j, true, nil
			}
		}
		return db.ImplJob{}, false, nil
	}

	job, found, findErr := findJob(r.Context())
	if findErr != nil {
		writeErr(w, http.StatusInternalServerError, findErr)
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, errors.New("runner job not found"))
		return
	}

	sw, sseErr := newSSEWriter(w)
	if sseErr != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported: %w", sseErr))
		return
	}

	lastLogLen := 0
	lastStatus := ""
	emitSnapshot := func(j db.ImplJob) bool {
		if j.Status != lastStatus {
			lastStatus = j.Status
			_ = sw.Send("status", map[string]any{"job_id": j.ID, "status": j.Status})
		}
		if len(j.LogText) > lastLogLen {
			delta := j.LogText[lastLogLen:]
			lastLogLen = len(j.LogText)
			_ = sw.Send("log", map[string]any{"job_id": j.ID, "status": j.Status, "message": delta})
		}
		if j.Status == "succeeded" || j.Status == "failed" || j.Status == "canceled" {
			_ = sw.Send("done", j)
			return true
		}
		return false
	}

	if emitSnapshot(job) {
		return
	}

	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			cur, ok, pollErr := findJob(r.Context())
			if pollErr != nil {
				_ = sw.Send("error", map[string]string{"error": pollErr.Error()})
				return
			}
			if !ok {
				_ = sw.Send("error", map[string]string{"error": "runner job not found"})
				return
			}
			if emitSnapshot(cur) {
				return
			}
		}
	}
}
