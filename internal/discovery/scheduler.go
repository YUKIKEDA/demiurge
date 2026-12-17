package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
)

// WatchlistRunResult summarizes a single watchlist extraction run.
type WatchlistRunResult struct {
	WatchlistID       string            `json:"watchlist_id"`
	WatchlistName     string            `json:"watchlist_name"`
	ExtractedCount    int               `json:"extracted_count"`
	InsertedCount     int               `json:"inserted_count"`
	SkippedDuplicates int               `json:"skipped_duplicates"`
	Signals           []db.MarketSignal `json:"signals"`
}

// ParsedDiagnosisReport pairs the persisted DB row with its parsed structured JSON fields.
type ParsedDiagnosisReport struct {
	Report            db.ValueDiagnosisReport `json:"report"`
	Strengths         []string                `json:"strengths"`
	Gaps              []ai.DiagnosisGap       `json:"gaps"`
	ObsolescenceRisks []string                `json:"obsolescence_risks"`
	NonGoalBoundaries []string                `json:"non_goal_boundaries"`
}

// Scheduler periodically runs enabled market watchlists and triggers product value diagnosis.
type Scheduler struct {
	Store         *db.Store
	AIProvider    func() (ai.Client, func())
	CharterLoader func() string
	TickInterval  time.Duration

	mu sync.Mutex
}

// Start runs the background scheduler loop until ctx is canceled.
// Watchlists default to enabled=false, so nothing executes automatically unless explicitly enabled.
func (s *Scheduler) Start(ctx context.Context) {
	interval := s.TickInterval
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.RunDueWatchlists(ctx); err != nil {
				log.Printf("[discovery-scheduler] run due watchlists error: %v", err)
			}
		}
	}
}

// RunDueWatchlists executes all enabled watchlists whose interval_hours has elapsed.
func (s *Scheduler) RunDueWatchlists(ctx context.Context) ([]WatchlistRunResult, error) {
	watchlists, err := s.Store.ListMarketWatchlists(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	results := make([]WatchlistRunResult, 0)
	for _, wl := range watchlists {
		if !wl.Enabled {
			continue
		}
		if wl.LastRunAt != nil {
			interval := time.Duration(wl.IntervalHours) * time.Hour
			if interval <= 0 {
				interval = 168 * time.Hour
			}
			if now.Sub(*wl.LastRunAt) < interval {
				continue
			}
		}
		res, runErr := s.RunWatchlist(ctx, wl.ID, "")
		if runErr != nil {
			log.Printf("[discovery-scheduler] watchlist %s error: %v", wl.ID, runErr)
			continue
		}
		results = append(results, res)
	}
	return results, nil
}

// RunWatchlist executes signal extraction for a specific watchlist and stores deduplicated signals.
func (s *Scheduler) RunWatchlist(ctx context.Context, watchlistID, rawContext string) (WatchlistRunResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	wl, err := s.Store.GetMarketWatchlist(ctx, watchlistID)
	if err != nil {
		return WatchlistRunResult{}, err
	}

	var cl ai.Client
	release := func() {}
	if s.AIProvider != nil {
		cl, release = s.AIProvider()
	}
	defer release()
	if cl == nil {
		return WatchlistRunResult{}, fmt.Errorf("ai client not configured")
	}

	if strings.TrimSpace(rawContext) == "" {
		rawContext = fmt.Sprintf("監視対象: %s (%s: %s)", wl.Name, wl.Kind, wl.Target)
	}

	extracted, err := ai.ExtractMarketSignals(ctx, cl, wl.Name, wl.Kind, wl.Target, rawContext)
	if err != nil {
		return WatchlistRunResult{}, err
	}

	res := WatchlistRunResult{
		WatchlistID:    wl.ID,
		WatchlistName:  wl.Name,
		ExtractedCount: len(extracted),
		Signals:        make([]db.MarketSignal, 0),
	}

	for _, ex := range extracted {
		saved, recErr := s.Store.RecordMarketSignal(ctx, db.MarketSignal{
			WatchlistID: wl.ID,
			SourceKind:  "market_signal",
			Title:       ex.Title,
			Summary:     ex.Summary,
			SourceURL:   ex.SourceURL,
		})
		if errors.Is(recErr, db.ErrDuplicateSignal) {
			res.SkippedDuplicates++
			continue
		}
		if recErr != nil {
			return WatchlistRunResult{}, recErr
		}
		res.InsertedCount++
		res.Signals = append(res.Signals, saved)
	}

	_ = s.Store.MarkWatchlistRun(ctx, wl.ID)
	return res, nil
}

// RunDiagnosis synthesizes market signals, primary customer voices, specs/product.md, and existing items
// into a persisted ValueDiagnosisReport.
func (s *Scheduler) RunDiagnosis(ctx context.Context, createdBy, triggerMode string) (ParsedDiagnosisReport, error) {
	if triggerMode == "" {
		triggerMode = "manual"
	}
	if createdBy == "" {
		createdBy = "system"
	}

	var cl ai.Client
	release := func() {}
	if s.AIProvider != nil {
		cl, release = s.AIProvider()
	}
	defer release()
	if cl == nil {
		return ParsedDiagnosisReport{}, fmt.Errorf("ai client not configured")
	}

	signals, err := s.Store.ListMarketSignals(ctx, "market_signal", 30)
	if err != nil {
		return ParsedDiagnosisReport{}, err
	}
	voices, err := s.Store.ListMarketSignals(ctx, "customer_voice", 30)
	if err != nil {
		return ParsedDiagnosisReport{}, err
	}

	var sigBuf strings.Builder
	for _, sg := range signals {
		fmt.Fprintf(&sigBuf, "- [%s] %s (%s): %s\n", sg.CapturedAt.Format("2006-01-02"), sg.Title, sg.SourceURL, sg.Summary)
	}

	var voiceBuf strings.Builder
	for _, vc := range voices {
		fmt.Fprintf(&voiceBuf, "- [一次情報] %s: %s\n", vc.Title, vc.Summary)
	}
	// Interoperate with Issue #45 discovery_insights table if present.
	voiceExtra := s.loadExternalDiscoveryInsights(ctx, &voiceBuf)

	charterCtx := ""
	if s.CharterLoader != nil {
		charterCtx = s.CharterLoader()
	}

	items, _ := s.Store.ListItems(ctx, "", "", "")
	var stateBuf strings.Builder
	for _, it := range items {
		if it.ItemType == "story" || it.ItemType == "req" || it.ItemType == "spec" {
			fmt.Fprintf(&stateBuf, "- [%s] (%s/%s) %s\n", it.Key, it.ItemType, it.Status, it.Title)
		}
	}

	diagOut, err := ai.GenerateValueDiagnosis(ctx, cl, sigBuf.String(), voiceBuf.String(), charterCtx, stateBuf.String())
	if err != nil {
		return ParsedDiagnosisReport{}, err
	}

	strengthsJSON, _ := json.Marshal(diagOut.Strengths)
	gapsJSON, _ := json.Marshal(diagOut.Gaps)
	risksJSON, _ := json.Marshal(diagOut.ObsolescenceRisks)
	boundariesJSON, _ := json.Marshal(diagOut.NonGoalBoundaries)

	rep, err := s.Store.CreateValueDiagnosisReport(ctx, db.ValueDiagnosisReport{
		TriggerMode:           triggerMode,
		Summary:               diagOut.Summary,
		StrengthsJSON:         string(strengthsJSON),
		GapsJSON:              string(gapsJSON),
		ObsolescenceRisksJSON: string(risksJSON),
		NonGoalBoundariesJSON: string(boundariesJSON),
		SignalCount:           len(signals),
		VoiceCount:            len(voices) + voiceExtra,
		CreatedBy:             createdBy,
	})
	if err != nil {
		return ParsedDiagnosisReport{}, err
	}

	return ParseDiagnosisReport(rep), nil
}

func (s *Scheduler) loadExternalDiscoveryInsights(ctx context.Context, buf *strings.Builder) int {
	var exists int
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='discovery_insights'`).Scan(&exists); err != nil || exists == 0 {
		return 0
	}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT title, content FROM discovery_insights ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		return 0
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var title, content string
		if err := rows.Scan(&title, &content); err == nil {
			fmt.Fprintf(buf, "- [現場インサイト] %s: %s\n", title, content)
			count++
		}
	}
	return count
}

// ParseDiagnosisReport decodes JSON array fields of a persisted ValueDiagnosisReport.
func ParseDiagnosisReport(rep db.ValueDiagnosisReport) ParsedDiagnosisReport {
	out := ParsedDiagnosisReport{
		Report:            rep,
		Strengths:         []string{},
		Gaps:              []ai.DiagnosisGap{},
		ObsolescenceRisks: []string{},
		NonGoalBoundaries: []string{},
	}
	_ = json.Unmarshal([]byte(rep.StrengthsJSON), &out.Strengths)
	_ = json.Unmarshal([]byte(rep.GapsJSON), &out.Gaps)
	_ = json.Unmarshal([]byte(rep.ObsolescenceRisksJSON), &out.ObsolescenceRisks)
	_ = json.Unmarshal([]byte(rep.NonGoalBoundariesJSON), &out.NonGoalBoundaries)
	return out
}
