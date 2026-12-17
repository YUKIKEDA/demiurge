package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrInvalidDiscovery indicates invalid input for market monitoring or value diagnosis.
var ErrInvalidDiscovery = errors.New("invalid discovery input")

// ErrDuplicateSignal indicates a market signal with identical source_kind, title, and source_url already exists.
var ErrDuplicateSignal = errors.New("duplicate market signal")

// MarketWatchlist defines a monitored competitor repository, product, or keyword.
type MarketWatchlist struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Kind          string     `json:"kind"` // competitor_repo | product | keyword
	Target        string     `json:"target"`
	IntervalHours int        `json:"interval_hours"`
	Enabled       bool       `json:"enabled"`
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// MarketSignal stores either an AI-extracted market signal (with mandatory source_url) or a primary customer voice.
type MarketSignal struct {
	ID          string    `json:"id"`
	WatchlistID string    `json:"watchlist_id,omitempty"`
	SourceKind  string    `json:"source_kind"` // market_signal | customer_voice
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	SourceURL   string    `json:"source_url"`
	DedupeHash  string    `json:"dedupe_hash"`
	CapturedAt  time.Time `json:"captured_at"`
	CreatedAt   time.Time `json:"created_at"`
}

// ValueDiagnosisReport stores a persisted product value diagnosis snapshot.
type ValueDiagnosisReport struct {
	ID                    string    `json:"id"`
	TriggerMode           string    `json:"trigger_mode"` // manual | scheduled
	Summary               string    `json:"summary"`
	StrengthsJSON         string    `json:"strengths_json"`
	GapsJSON              string    `json:"gaps_json"`
	ObsolescenceRisksJSON string    `json:"obsolescence_risks_json"`
	NonGoalBoundariesJSON string    `json:"non_goal_boundaries_json"`
	SignalCount           int       `json:"signal_count"`
	VoiceCount            int       `json:"voice_count"`
	CreatedBy             string    `json:"created_by"`
	CreatedAt             time.Time `json:"created_at"`
}

func validateWatchlist(w MarketWatchlist) error {
	if strings.TrimSpace(w.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidDiscovery)
	}
	if strings.TrimSpace(w.Target) == "" {
		return fmt.Errorf("%w: target is required", ErrInvalidDiscovery)
	}
	switch w.Kind {
	case "competitor_repo", "product", "keyword":
	default:
		return fmt.Errorf("%w: unsupported kind %q", ErrInvalidDiscovery, w.Kind)
	}
	return nil
}

// CreateMarketWatchlist creates a new market/competitor watchlist entry (defaults to enabled=false).
func (s *Store) CreateMarketWatchlist(ctx context.Context, w MarketWatchlist) (MarketWatchlist, error) {
	if err := validateWatchlist(w); err != nil {
		return MarketWatchlist{}, err
	}
	if w.ID == "" {
		w.ID = uuid.NewString()
	}
	if w.IntervalHours <= 0 {
		w.IntervalHours = 168
	}
	enabledInt := 0
	if w.Enabled {
		enabledInt = 1
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO market_watchlists (id, name, kind, target, interval_hours, enabled)
		VALUES (?, ?, ?, ?, ?, ?)
	`, w.ID, strings.TrimSpace(w.Name), w.Kind, strings.TrimSpace(w.Target), w.IntervalHours, enabledInt)
	if err != nil {
		return MarketWatchlist{}, err
	}
	return s.GetMarketWatchlist(ctx, w.ID)
}

// GetMarketWatchlist retrieves a watchlist by ID.
func (s *Store) GetMarketWatchlist(ctx context.Context, id string) (MarketWatchlist, error) {
	var w MarketWatchlist
	var enabledInt int
	var lastRun sql.NullTime
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, name, kind, target, interval_hours, enabled, last_run_at, created_at, updated_at
		FROM market_watchlists WHERE id = ?
	`, id).Scan(&w.ID, &w.Name, &w.Kind, &w.Target, &w.IntervalHours, &enabledInt, &lastRun, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return MarketWatchlist{}, ErrNotFound
	}
	if err != nil {
		return MarketWatchlist{}, err
	}
	w.Enabled = enabledInt != 0
	if lastRun.Valid {
		t := lastRun.Time
		w.LastRunAt = &t
	}
	return w, nil
}

// ListMarketWatchlists lists all watchlists ordered newest-first.
func (s *Store) ListMarketWatchlists(ctx context.Context) ([]MarketWatchlist, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, kind, target, interval_hours, enabled, last_run_at, created_at, updated_at
		FROM market_watchlists
		ORDER BY created_at DESC, rowid DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]MarketWatchlist, 0)
	for rows.Next() {
		var w MarketWatchlist
		var enabledInt int
		var lastRun sql.NullTime
		if err := rows.Scan(&w.ID, &w.Name, &w.Kind, &w.Target, &w.IntervalHours, &enabledInt, &lastRun, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		w.Enabled = enabledInt != 0
		if lastRun.Valid {
			t := lastRun.Time
			w.LastRunAt = &t
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// UpdateMarketWatchlist updates watchlist fields.
func (s *Store) UpdateMarketWatchlist(ctx context.Context, w MarketWatchlist) (MarketWatchlist, error) {
	if err := validateWatchlist(w); err != nil {
		return MarketWatchlist{}, err
	}
	if w.IntervalHours <= 0 {
		w.IntervalHours = 168
	}
	enabledInt := 0
	if w.Enabled {
		enabledInt = 1
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE market_watchlists
		SET name = ?, kind = ?, target = ?, interval_hours = ?, enabled = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, strings.TrimSpace(w.Name), w.Kind, strings.TrimSpace(w.Target), w.IntervalHours, enabledInt, w.ID)
	if err != nil {
		return MarketWatchlist{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return MarketWatchlist{}, ErrNotFound
	}
	return s.GetMarketWatchlist(ctx, w.ID)
}

// MarkWatchlistRun updates last_run_at to CURRENT_TIMESTAMP.
func (s *Store) MarkWatchlistRun(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE market_watchlists SET last_run_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
}

// DeleteMarketWatchlist deletes a watchlist by ID.
func (s *Store) DeleteMarketWatchlist(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM market_watchlists WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ComputeSignalDedupeHash computes a deterministic SHA-256 hash to prevent duplicate signal insertion.
func ComputeSignalDedupeHash(sourceKind, title, sourceURL string) string {
	norm := strings.ToLower(strings.TrimSpace(sourceKind)) + "|" +
		strings.ToLower(strings.TrimSpace(title)) + "|" +
		strings.ToLower(strings.TrimSpace(sourceURL))
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

// RecordMarketSignal inserts a market signal or customer voice, enforcing source_url for market_signal and deduplication.
func (s *Store) RecordMarketSignal(ctx context.Context, sig MarketSignal) (MarketSignal, error) {
	if sig.SourceKind != "market_signal" && sig.SourceKind != "customer_voice" {
		return MarketSignal{}, fmt.Errorf("%w: unsupported source_kind %q", ErrInvalidDiscovery, sig.SourceKind)
	}
	if strings.TrimSpace(sig.Title) == "" {
		return MarketSignal{}, fmt.Errorf("%w: title is required", ErrInvalidDiscovery)
	}
	if sig.SourceKind == "market_signal" {
		u := strings.TrimSpace(sig.SourceURL)
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return MarketSignal{}, fmt.Errorf("%w: market_signal requires an http(s) source_url", ErrInvalidDiscovery)
		}
	}
	if sig.ID == "" {
		sig.ID = uuid.NewString()
	}
	if sig.DedupeHash == "" {
		sig.DedupeHash = ComputeSignalDedupeHash(sig.SourceKind, sig.Title, sig.SourceURL)
	}

	var wlID any
	if strings.TrimSpace(sig.WatchlistID) != "" {
		wlID = strings.TrimSpace(sig.WatchlistID)
	}

	res, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO market_signals (id, watchlist_id, source_kind, title, summary, source_url, dedupe_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, sig.ID, wlID, sig.SourceKind, strings.TrimSpace(sig.Title), strings.TrimSpace(sig.Summary), strings.TrimSpace(sig.SourceURL), sig.DedupeHash)
	if err != nil {
		return MarketSignal{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return MarketSignal{}, ErrDuplicateSignal
	}
	return s.GetMarketSignal(ctx, sig.ID)
}

// GetMarketSignal retrieves a single market signal by ID.
func (s *Store) GetMarketSignal(ctx context.Context, id string) (MarketSignal, error) {
	var sig MarketSignal
	var wlID sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, watchlist_id, source_kind, title, summary, source_url, dedupe_hash, captured_at, created_at
		FROM market_signals WHERE id = ?
	`, id).Scan(&sig.ID, &wlID, &sig.SourceKind, &sig.Title, &sig.Summary, &sig.SourceURL, &sig.DedupeHash, &sig.CapturedAt, &sig.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return MarketSignal{}, ErrNotFound
	}
	if err != nil {
		return MarketSignal{}, err
	}
	if wlID.Valid {
		sig.WatchlistID = wlID.String
	}
	return sig, nil
}

// ListMarketSignals lists recorded signals and voices ordered newest-first.
func (s *Store) ListMarketSignals(ctx context.Context, sourceKind string, limit int) ([]MarketSignal, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, watchlist_id, source_kind, title, summary, source_url, dedupe_hash, captured_at, created_at
		FROM market_signals
	`
	args := make([]any, 0, 2)
	if strings.TrimSpace(sourceKind) != "" {
		query += ` WHERE source_kind = ?`
		args = append(args, strings.TrimSpace(sourceKind))
	}
	query += ` ORDER BY captured_at DESC, rowid DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]MarketSignal, 0)
	for rows.Next() {
		var sig MarketSignal
		var wlID sql.NullString
		if err := rows.Scan(&sig.ID, &wlID, &sig.SourceKind, &sig.Title, &sig.Summary, &sig.SourceURL, &sig.DedupeHash, &sig.CapturedAt, &sig.CreatedAt); err != nil {
			return nil, err
		}
		if wlID.Valid {
			sig.WatchlistID = wlID.String
		}
		out = append(out, sig)
	}
	return out, rows.Err()
}

// CreateValueDiagnosisReport stores a new product value diagnosis report.
func (s *Store) CreateValueDiagnosisReport(ctx context.Context, rep ValueDiagnosisReport) (ValueDiagnosisReport, error) {
	if rep.TriggerMode != "manual" && rep.TriggerMode != "scheduled" {
		return ValueDiagnosisReport{}, fmt.Errorf("%w: unsupported trigger_mode %q", ErrInvalidDiscovery, rep.TriggerMode)
	}
	if strings.TrimSpace(rep.Summary) == "" {
		return ValueDiagnosisReport{}, fmt.Errorf("%w: summary is required", ErrInvalidDiscovery)
	}
	if rep.ID == "" {
		rep.ID = uuid.NewString()
	}
	if rep.StrengthsJSON == "" {
		rep.StrengthsJSON = "[]"
	}
	if rep.GapsJSON == "" {
		rep.GapsJSON = "[]"
	}
	if rep.ObsolescenceRisksJSON == "" {
		rep.ObsolescenceRisksJSON = "[]"
	}
	if rep.NonGoalBoundariesJSON == "" {
		rep.NonGoalBoundariesJSON = "[]"
	}

	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO value_diagnosis_reports (
			id, trigger_mode, summary, strengths_json, gaps_json,
			obsolescence_risks_json, non_goal_boundaries_json, signal_count, voice_count, created_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		rep.ID, rep.TriggerMode, rep.Summary, rep.StrengthsJSON, rep.GapsJSON,
		rep.ObsolescenceRisksJSON, rep.NonGoalBoundariesJSON, rep.SignalCount, rep.VoiceCount, rep.CreatedBy,
	)
	if err != nil {
		return ValueDiagnosisReport{}, err
	}
	return s.GetValueDiagnosisReport(ctx, rep.ID)
}

// GetValueDiagnosisReport retrieves a single value diagnosis report by ID.
func (s *Store) GetValueDiagnosisReport(ctx context.Context, id string) (ValueDiagnosisReport, error) {
	var rep ValueDiagnosisReport
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, trigger_mode, summary, strengths_json, gaps_json,
			obsolescence_risks_json, non_goal_boundaries_json, signal_count, voice_count, created_by, created_at
		FROM value_diagnosis_reports WHERE id = ?
	`, id).Scan(
		&rep.ID, &rep.TriggerMode, &rep.Summary, &rep.StrengthsJSON, &rep.GapsJSON,
		&rep.ObsolescenceRisksJSON, &rep.NonGoalBoundariesJSON, &rep.SignalCount, &rep.VoiceCount, &rep.CreatedBy, &rep.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ValueDiagnosisReport{}, ErrNotFound
	}
	if err != nil {
		return ValueDiagnosisReport{}, err
	}
	return rep, nil
}

// ListValueDiagnosisReports lists diagnosis reports ordered newest-first.
func (s *Store) ListValueDiagnosisReports(ctx context.Context, limit int) ([]ValueDiagnosisReport, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, trigger_mode, summary, strengths_json, gaps_json,
			obsolescence_risks_json, non_goal_boundaries_json, signal_count, voice_count, created_by, created_at
		FROM value_diagnosis_reports
		ORDER BY created_at DESC, rowid DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]ValueDiagnosisReport, 0)
	for rows.Next() {
		var rep ValueDiagnosisReport
		if err := rows.Scan(
			&rep.ID, &rep.TriggerMode, &rep.Summary, &rep.StrengthsJSON, &rep.GapsJSON,
			&rep.ObsolescenceRisksJSON, &rep.NonGoalBoundariesJSON, &rep.SignalCount, &rep.VoiceCount, &rep.CreatedBy, &rep.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rep)
	}
	return out, rows.Err()
}
