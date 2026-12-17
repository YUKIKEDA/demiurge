package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ReleaseDeferredItem records an intentional scope-out (Deferred or Won't) decision for a milestone.
type ReleaseDeferredItem struct {
	Title    string `json:"title"`
	Category string `json:"category"` // deferred | wont
	Reason   string `json:"reason"`
	SpecKey  string `json:"spec_key,omitempty"`
}

// ReleaseStrategy stores milestone-level strategic alignment, planning mode rationale, and scope-out log.
type ReleaseStrategy struct {
	ID                string                `json:"id"`
	RepoOwner         string                `json:"repo_owner"`
	RepoName          string                `json:"repo_name"`
	MilestoneNumber   int                   `json:"milestone_number"`
	MilestoneTitle    string                `json:"milestone_title"`
	StrategyKey       string                `json:"strategy_key"`
	PlanningMode      string                `json:"planning_mode"` // time_boxed | scope_boxed
	PlanningRationale string                `json:"planning_rationale"`
	DeferredItems     []ReleaseDeferredItem `json:"deferred_items"`
	UpdatedBy         string                `json:"updated_by"`
	CreatedAt         time.Time             `json:"created_at"`
	UpdatedAt         time.Time             `json:"updated_at"`
}

var ErrInvalidReleaseStrategy = errors.New("invalid release strategy input")

func normalizeReleaseStrategy(in *ReleaseStrategy) error {
	in.RepoOwner = strings.TrimSpace(in.RepoOwner)
	in.RepoName = strings.TrimSpace(in.RepoName)
	in.MilestoneTitle = strings.TrimSpace(in.MilestoneTitle)
	in.StrategyKey = strings.ToUpper(strings.TrimSpace(in.StrategyKey))
	in.PlanningMode = strings.ToLower(strings.TrimSpace(in.PlanningMode))
	if in.PlanningMode == "" {
		in.PlanningMode = "time_boxed"
	}
	in.PlanningRationale = strings.TrimSpace(in.PlanningRationale)
	if strings.TrimSpace(in.UpdatedBy) == "" {
		in.UpdatedBy = "web"
	}

	if in.RepoOwner == "" || in.RepoName == "" {
		return fmt.Errorf("%w: repo_owner and repo_name are required", ErrInvalidReleaseStrategy)
	}
	if in.MilestoneNumber <= 0 {
		return fmt.Errorf("%w: milestone_number must be positive", ErrInvalidReleaseStrategy)
	}
	if in.PlanningMode != "time_boxed" && in.PlanningMode != "scope_boxed" {
		return fmt.Errorf("%w: planning_mode must be time_boxed or scope_boxed", ErrInvalidReleaseStrategy)
	}

	clean := make([]ReleaseDeferredItem, 0, len(in.DeferredItems))
	for _, d := range in.DeferredItems {
		title := strings.TrimSpace(d.Title)
		reason := strings.TrimSpace(d.Reason)
		cat := strings.ToLower(strings.TrimSpace(d.Category))
		if title == "" && reason == "" {
			continue
		}
		if title == "" || reason == "" {
			return fmt.Errorf("%w: deferred item requires both title and reason", ErrInvalidReleaseStrategy)
		}
		if cat == "" {
			cat = "deferred"
		}
		if cat != "deferred" && cat != "wont" {
			return fmt.Errorf("%w: deferred category must be deferred or wont", ErrInvalidReleaseStrategy)
		}
		clean = append(clean, ReleaseDeferredItem{
			Title:    title,
			Category: cat,
			Reason:   reason,
			SpecKey:  strings.ToUpper(strings.TrimSpace(d.SpecKey)),
		})
	}
	in.DeferredItems = clean
	return nil
}

// UpsertReleaseStrategy inserts or updates a milestone's release strategy metadata.
func (s *Store) UpsertReleaseStrategy(ctx context.Context, in ReleaseStrategy) (ReleaseStrategy, error) {
	if err := normalizeReleaseStrategy(&in); err != nil {
		return ReleaseStrategy{}, err
	}
	rawDeferred, err := json.Marshal(in.DeferredItems)
	if err != nil {
		return ReleaseStrategy{}, err
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}

	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO release_strategies(
			id, repo_owner, repo_name, milestone_number, milestone_title,
			strategy_key, planning_mode, planning_rationale, deferred_items_json, updated_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(repo_owner, repo_name, milestone_number) DO UPDATE SET
			milestone_title = CASE WHEN excluded.milestone_title != '' THEN excluded.milestone_title ELSE release_strategies.milestone_title END,
			strategy_key = excluded.strategy_key,
			planning_mode = excluded.planning_mode,
			planning_rationale = excluded.planning_rationale,
			deferred_items_json = excluded.deferred_items_json,
			updated_by = excluded.updated_by,
			updated_at = CURRENT_TIMESTAMP
	`, in.ID, in.RepoOwner, in.RepoName, in.MilestoneNumber, in.MilestoneTitle,
		in.StrategyKey, in.PlanningMode, in.PlanningRationale, string(rawDeferred), in.UpdatedBy)
	if err != nil {
		return ReleaseStrategy{}, err
	}
	return s.GetReleaseStrategy(ctx, in.RepoOwner, in.RepoName, in.MilestoneNumber)
}

// GetReleaseStrategy fetches a single milestone's release strategy metadata.
func (s *Store) GetReleaseStrategy(ctx context.Context, owner, repo string, milestoneNumber int) (ReleaseStrategy, error) {
	var out ReleaseStrategy
	var deferredJSON string
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, repo_owner, repo_name, milestone_number, milestone_title,
			strategy_key, planning_mode, planning_rationale, deferred_items_json,
			updated_by, created_at, updated_at
		FROM release_strategies
		WHERE repo_owner = ? AND repo_name = ? AND milestone_number = ?
	`, strings.TrimSpace(owner), strings.TrimSpace(repo), milestoneNumber).Scan(
		&out.ID, &out.RepoOwner, &out.RepoName, &out.MilestoneNumber, &out.MilestoneTitle,
		&out.StrategyKey, &out.PlanningMode, &out.PlanningRationale, &deferredJSON,
		&out.UpdatedBy, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ReleaseStrategy{}, ErrNotFound
		}
		return ReleaseStrategy{}, err
	}
	out.DeferredItems = []ReleaseDeferredItem{}
	if strings.TrimSpace(deferredJSON) != "" {
		_ = json.Unmarshal([]byte(deferredJSON), &out.DeferredItems)
	}
	return out, nil
}

// ListReleaseStrategies lists all release strategy records for a repository (or all repos if owner/repo empty).
func (s *Store) ListReleaseStrategies(ctx context.Context, owner, repo string) ([]ReleaseStrategy, error) {
	q := `
		SELECT id, repo_owner, repo_name, milestone_number, milestone_title,
			strategy_key, planning_mode, planning_rationale, deferred_items_json,
			updated_by, created_at, updated_at
		FROM release_strategies
	`
	var args []any
	if strings.TrimSpace(owner) != "" && strings.TrimSpace(repo) != "" {
		q += ` WHERE repo_owner = ? AND repo_name = ?`
		args = append(args, strings.TrimSpace(owner), strings.TrimSpace(repo))
	}
	q += ` ORDER BY milestone_number ASC`

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []ReleaseStrategy{}
	for rows.Next() {
		var it ReleaseStrategy
		var deferredJSON string
		if err = rows.Scan(
			&it.ID, &it.RepoOwner, &it.RepoName, &it.MilestoneNumber, &it.MilestoneTitle,
			&it.StrategyKey, &it.PlanningMode, &it.PlanningRationale, &deferredJSON,
			&it.UpdatedBy, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		it.DeferredItems = []ReleaseDeferredItem{}
		if strings.TrimSpace(deferredJSON) != "" {
			_ = json.Unmarshal([]byte(deferredJSON), &it.DeferredItems)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// DeleteReleaseStrategy deletes a milestone's release strategy metadata.
func (s *Store) DeleteReleaseStrategy(ctx context.Context, owner, repo string, milestoneNumber int) error {
	res, err := s.DB.ExecContext(ctx, `
		DELETE FROM release_strategies
		WHERE repo_owner = ? AND repo_name = ? AND milestone_number = ?
	`, strings.TrimSpace(owner), strings.TrimSpace(repo), milestoneNumber)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
