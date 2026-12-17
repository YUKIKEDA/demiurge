package db

import (
	"context"
	"sort"
	"strings"
	"time"
)

// FlowStageEvent records a process-level timestamp transition (no personal/individual metrics).
type FlowStageEvent struct {
	ID         int64     `json:"id"`
	EntityType string    `json:"entity_type"`
	EntityRef  string    `json:"entity_ref"`
	Component  string    `json:"component"`
	Stage      string    `json:"stage"`
	OccurredAt time.Time `json:"occurred_at"`
}

// RecordFlowStageEvent idempotently records a process-stage transition timestamp.
func (s *Store) RecordFlowStageEvent(ctx context.Context, ev FlowStageEvent) error {
	if strings.TrimSpace(ev.EntityRef) == "" || strings.TrimSpace(ev.Stage) == "" {
		return nil
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = time.Now().UTC()
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO flow_stage_events (entity_type, entity_ref, component, stage, occurred_at)
		VALUES (?, ?, ?, ?, ?)
	`, ev.EntityType, ev.EntityRef, ev.Component, ev.Stage, ev.OccurredAt)
	return err
}

// ComponentRevisionStats aggregates SPEC/REQ revision counts and consistency NG counts per component.
type ComponentRevisionStats struct {
	Component       string
	SpecCount       int
	ReworkCount     int
	ChecksTotal     int
	ChecksNG        int
	AvgSpecAgeHours float64
}

// GetComponentReworkStats computes component-level revision churn and consistency check NG rates.
func (s *Store) GetComponentReworkStats(ctx context.Context) (map[string]ComponentRevisionStats, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT
			i.component,
			COUNT(DISTINCT CASE WHEN i.item_type = 'spec' THEN i.id END) AS spec_count,
			COALESCE(SUM(CASE WHEN rev.rev_cnt > 1 THEN rev.rev_cnt - 1 ELSE 0 END), 0) AS rework_count,
			COALESCE(SUM(cc.total_cnt), 0) AS checks_total,
			COALESCE(SUM(cc.ng_cnt), 0) AS checks_ng,
			COALESCE(AVG((julianday(COALESCE(i.approved_at, i.updated_at)) - julianday(i.created_at)) * 24.0), 0) AS avg_hours
		FROM items i
		LEFT JOIN (
			SELECT item_id, COUNT(*) AS rev_cnt FROM item_revisions GROUP BY item_id
		) rev ON rev.item_id = i.id
		LEFT JOIN (
			SELECT item_id,
				COUNT(*) AS total_cnt,
				SUM(CASE WHEN verdict IN ('inconsistent', 'warning') THEN 1 ELSE 0 END) AS ng_cnt
			FROM consistency_checks GROUP BY item_id
		) cc ON cc.item_id = i.id
		WHERE i.item_type IN ('story', 'req', 'spec')
		GROUP BY i.component
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]ComponentRevisionStats)
	for rows.Next() {
		var st ComponentRevisionStats
		if err := rows.Scan(&st.Component, &st.SpecCount, &st.ReworkCount, &st.ChecksTotal, &st.ChecksNG, &st.AvgSpecAgeHours); err != nil {
			return nil, err
		}
		if st.AvgSpecAgeHours < 0 {
			st.AvgSpecAgeHours = 0
		}
		out[st.Component] = st
	}
	return out, rows.Err()
}

// SpecAuthoringDurationsHours returns authoring lead times (created -> approved/updated) in hours for STORY/SPEC items.
func (s *Store) SpecAuthoringDurationsHours(ctx context.Context) ([]float64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT COALESCE((julianday(COALESCE(approved_at, updated_at)) - julianday(created_at)) * 24.0, 0.0) AS hrs
		FROM items
		WHERE item_type IN ('story', 'spec') AND status IN ('approved', 'in_progress', 'done')
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]float64, 0)
	for rows.Next() {
		var h float64
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		if h < 0 {
			h = 0
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SaveFlowSnapshot persists a computed flow analytics snapshot.
func (s *Store) SaveFlowSnapshot(ctx context.Context, owner, repo, metricsJSON string) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO flow_snapshots (repo_owner, repo_name, metrics_json)
		VALUES (?, ?, ?)
	`, owner, repo, metricsJSON)
	return err
}

// ComputePercentile computes the p-th percentile (0..100) from a slice of durations.
func ComputePercentile(vals []float64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	if len(sorted) == 1 {
		return sorted[0]
	}
	idx := (p / 100.0) * float64(len(sorted)-1)
	lo := int(idx)
	hi := lo + 1
	if hi >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	frac := idx - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}
