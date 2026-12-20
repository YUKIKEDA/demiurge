package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// StrategyTheme represents a structured product strategy theme / bet with KPI and STORY linkage.
type StrategyTheme struct {
	ID            string    `json:"id"`
	Key           string    `json:"key"`
	Title         string    `json:"title"`
	Objective     string    `json:"objective"`
	TargetPersona string    `json:"target_persona"`
	KPIName       string    `json:"kpi_name"`
	KPITarget     string    `json:"kpi_target"`
	KPICurrent    string    `json:"kpi_current"`
	KPIUnit       string    `json:"kpi_unit"`
	PriorityScore int       `json:"priority_score"`
	Timeframe     string    `json:"timeframe"`
	Status        string    `json:"status"`
	LinkedStories []string  `json:"linked_stories"`
	CreatedBy     string    `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

var ErrInvalidStrategyInput = errors.New("invalid strategy theme input")

func normalizeStrategyTheme(in *StrategyTheme) error {
	in.Key = strings.ToUpper(strings.TrimSpace(in.Key))
	in.Title = strings.TrimSpace(in.Title)
	in.Objective = strings.TrimSpace(in.Objective)
	in.TargetPersona = strings.TrimSpace(in.TargetPersona)
	in.KPIName = strings.TrimSpace(in.KPIName)
	in.KPITarget = strings.TrimSpace(in.KPITarget)
	in.KPICurrent = strings.TrimSpace(in.KPICurrent)
	in.KPIUnit = strings.TrimSpace(in.KPIUnit)
	in.Timeframe = strings.TrimSpace(in.Timeframe)
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if in.Status == "" {
		in.Status = "active"
	}
	if in.PriorityScore == 0 {
		in.PriorityScore = 50
	}
	if in.CreatedBy == "" {
		in.CreatedBy = "system"
	}

	if in.Title == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidStrategyInput)
	}
	if in.TargetPersona == "" {
		return fmt.Errorf("%w: target_persona is required", ErrInvalidStrategyInput)
	}
	if in.KPIName == "" || in.KPITarget == "" {
		return fmt.Errorf("%w: kpi_name and kpi_target are required", ErrInvalidStrategyInput)
	}
	if in.PriorityScore < 1 || in.PriorityScore > 100 {
		return fmt.Errorf("%w: priority_score must be between 1 and 100", ErrInvalidStrategyInput)
	}
	switch in.Status {
	case "active", "achieved", "paused", "archived":
	default:
		return fmt.Errorf("%w: unsupported status %q", ErrInvalidStrategyInput, in.Status)
	}
	return nil
}

func nextStrategyKeyTx(ctx context.Context, tx *sql.Tx) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT key FROM strategy_themes WHERE key LIKE 'STRAT-%'`)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()

	maxNum := 0
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return "", err
		}
		numStr := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(k)), "STRAT-") //nolint:misspell
		if n, convErr := strconv.Atoi(numStr); convErr == nil && n > maxNum {
			maxNum = n
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return fmt.Sprintf("STRAT-%03d", maxNum+1), nil //nolint:misspell
}

func (s *Store) listLinkedStoryKeys(ctx context.Context, strategyID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT i.key
		FROM strategy_story_links ssl
		JOIN items i ON i.id = ssl.story_id
		WHERE ssl.strategy_id = ?
		ORDER BY i.key ASC
	`, strategyID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []string{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func replaceStrategyStoriesTx(ctx context.Context, tx *sql.Tx, strategyID string, storyKeys []string, createdBy string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM strategy_story_links WHERE strategy_id = ?`, strategyID); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(storyKeys))
	for _, rawKey := range storyKeys {
		k := strings.ToUpper(strings.TrimSpace(rawKey))
		if k == "" {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}

		var storyID, itemType string
		err := tx.QueryRowContext(ctx, `SELECT id, item_type FROM items WHERE key = ?`, k).Scan(&storyID, &itemType)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: story %s not found", ErrNotFound, k)
			}
			return err
		}
		if itemType != "story" {
			return fmt.Errorf("%w: %s is %s, expected story", ErrInvalidStrategyInput, k, itemType)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO strategy_story_links(strategy_id, story_id, created_by) VALUES (?, ?, ?)`,
			strategyID, storyID, createdBy,
		); err != nil {
			return err
		}
	}
	return nil
}

// CreateStrategyTheme creates a new structured strategy theme (auto-assigning the next sequential key if Key is empty).
func (s *Store) CreateStrategyTheme(ctx context.Context, in StrategyTheme) (StrategyTheme, error) {
	if err := normalizeStrategyTheme(&in); err != nil {
		return StrategyTheme{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return StrategyTheme{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	if in.Key == "" {
		k, kErr := nextStrategyKeyTx(ctx, tx)
		if kErr != nil {
			return StrategyTheme{}, kErr
		}
		in.Key = k
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO strategy_themes(
			id, key, title, objective, target_persona,
			kpi_name, kpi_target, kpi_current, kpi_unit,
			priority_score, timeframe, status, created_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, in.ID, in.Key, in.Title, in.Objective, in.TargetPersona,
		in.KPIName, in.KPITarget, in.KPICurrent, in.KPIUnit,
		in.PriorityScore, in.Timeframe, in.Status, in.CreatedBy)
	if err != nil {
		return StrategyTheme{}, err
	}

	if len(in.LinkedStories) > 0 {
		if err := replaceStrategyStoriesTx(ctx, tx, in.ID, in.LinkedStories, in.CreatedBy); err != nil {
			return StrategyTheme{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return StrategyTheme{}, err
	}
	return s.GetStrategyThemeByKey(ctx, in.Key)
}

// UpsertStrategyTheme creates or updates a strategy theme by key (used for GitOps sync).
func (s *Store) UpsertStrategyTheme(ctx context.Context, in StrategyTheme, syncStories bool) (StrategyTheme, error) {
	if err := normalizeStrategyTheme(&in); err != nil {
		return StrategyTheme{}, err
	}
	if in.Key == "" {
		return s.CreateStrategyTheme(ctx, in)
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return StrategyTheme{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var existingID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM strategy_themes WHERE key = ?`, in.Key).Scan(&existingID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if in.ID == "" {
			in.ID = uuid.NewString()
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO strategy_themes(
				id, key, title, objective, target_persona,
				kpi_name, kpi_target, kpi_current, kpi_unit,
				priority_score, timeframe, status, created_by
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, in.ID, in.Key, in.Title, in.Objective, in.TargetPersona,
			in.KPIName, in.KPITarget, in.KPICurrent, in.KPIUnit,
			in.PriorityScore, in.Timeframe, in.Status, in.CreatedBy)
		if err != nil {
			return StrategyTheme{}, err
		}
		existingID = in.ID
	case err != nil:
		return StrategyTheme{}, err
	default:
		_, err = tx.ExecContext(ctx, `
			UPDATE strategy_themes
			SET title = ?, objective = ?, target_persona = ?,
				kpi_name = ?, kpi_target = ?, kpi_current = ?, kpi_unit = ?,
				priority_score = ?, timeframe = ?, status = ?,
				updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, in.Title, in.Objective, in.TargetPersona,
			in.KPIName, in.KPITarget, in.KPICurrent, in.KPIUnit,
			in.PriorityScore, in.Timeframe, in.Status, existingID)
		if err != nil {
			return StrategyTheme{}, err
		}
	}

	if syncStories {
		// Only link stories that currently exist in items (ignore dangling keys during early bootstrap if any).
		validKeys := make([]string, 0, len(in.LinkedStories))
		for _, sk := range in.LinkedStories {
			k := strings.ToUpper(strings.TrimSpace(sk))
			if k == "" {
				continue
			}
			var itemType string
			if qErr := tx.QueryRowContext(ctx, `SELECT item_type FROM items WHERE key = ?`, k).Scan(&itemType); qErr == nil && itemType == "story" {
				validKeys = append(validKeys, k)
			}
		}
		if err := replaceStrategyStoriesTx(ctx, tx, existingID, validKeys, in.CreatedBy); err != nil {
			return StrategyTheme{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return StrategyTheme{}, err
	}
	return s.GetStrategyThemeByKey(ctx, in.Key)
}

// UpdateStrategyTheme updates an existing strategy theme by key.
func (s *Store) UpdateStrategyTheme(ctx context.Context, key string, upd StrategyTheme) (StrategyTheme, error) {
	upd.Key = key
	if err := normalizeStrategyTheme(&upd); err != nil {
		return StrategyTheme{}, err
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE strategy_themes
		SET title = ?, objective = ?, target_persona = ?,
			kpi_name = ?, kpi_target = ?, kpi_current = ?, kpi_unit = ?,
			priority_score = ?, timeframe = ?, status = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE key = ?
	`, upd.Title, upd.Objective, upd.TargetPersona,
		upd.KPIName, upd.KPITarget, upd.KPICurrent, upd.KPIUnit,
		upd.PriorityScore, upd.Timeframe, upd.Status, upd.Key)
	if err != nil {
		return StrategyTheme{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return StrategyTheme{}, ErrNotFound
	}
	return s.GetStrategyThemeByKey(ctx, upd.Key)
}

// DeleteStrategyTheme deletes a strategy theme by key.
func (s *Store) DeleteStrategyTheme(ctx context.Context, key string) error {
	k := strings.ToUpper(strings.TrimSpace(key))
	res, err := s.DB.ExecContext(ctx, `DELETE FROM strategy_themes WHERE key = ?`, k)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetStrategyThemeByKey fetches a single strategy theme by key with its linked STORY keys.
func (s *Store) GetStrategyThemeByKey(ctx context.Context, key string) (StrategyTheme, error) {
	k := strings.ToUpper(strings.TrimSpace(key))
	var out StrategyTheme
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, key, title, objective, target_persona,
			kpi_name, kpi_target, kpi_current, kpi_unit,
			priority_score, timeframe, status, created_by, created_at, updated_at
		FROM strategy_themes
		WHERE key = ?
	`, k).Scan(
		&out.ID, &out.Key, &out.Title, &out.Objective, &out.TargetPersona,
		&out.KPIName, &out.KPITarget, &out.KPICurrent, &out.KPIUnit,
		&out.PriorityScore, &out.Timeframe, &out.Status, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return StrategyTheme{}, ErrNotFound
		}
		return StrategyTheme{}, err
	}
	stories, err := s.listLinkedStoryKeys(ctx, out.ID)
	if err != nil {
		return StrategyTheme{}, err
	}
	out.LinkedStories = stories
	return out, nil
}

// ListStrategyThemes lists all strategy themes ordered by priority_score DESC, key ASC.
func (s *Store) ListStrategyThemes(ctx context.Context, status string) ([]StrategyTheme, error) {
	q := `
		SELECT id, key, title, objective, target_persona,
			kpi_name, kpi_target, kpi_current, kpi_unit,
			priority_score, timeframe, status, created_by, created_at, updated_at
		FROM strategy_themes
	`
	var args []any
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" && st != "all" {
		q += ` WHERE status = ?`
		args = append(args, st)
	}
	q += ` ORDER BY priority_score DESC, key ASC`

	rows, err := s.reader().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	out := []StrategyTheme{}
	for rows.Next() {
		var it StrategyTheme
		if err := rows.Scan(
			&it.ID, &it.Key, &it.Title, &it.Objective, &it.TargetPersona,
			&it.KPIName, &it.KPITarget, &it.KPICurrent, &it.KPIUnit,
			&it.PriorityScore, &it.Timeframe, &it.Status, &it.CreatedBy, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	for i := range out {
		stories, err := s.listLinkedStoryKeys(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].LinkedStories = stories
	}
	return out, nil
}

// LinkStrategyStory links an existing STORY item to a strategy theme.
func (s *Store) LinkStrategyStory(ctx context.Context, strategyKey, storyKey, createdBy string) error {
	sk := strings.ToUpper(strings.TrimSpace(strategyKey))
	yk := strings.ToUpper(strings.TrimSpace(storyKey))
	if createdBy == "" {
		createdBy = "system"
	}

	var strategyID string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM strategy_themes WHERE key = ?`, sk).Scan(&strategyID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: strategy %s not found", ErrNotFound, sk)
		}
		return err
	}

	var storyID, itemType string
	if err := s.DB.QueryRowContext(ctx, `SELECT id, item_type FROM items WHERE key = ?`, yk).Scan(&storyID, &itemType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: story %s not found", ErrNotFound, yk)
		}
		return err
	}
	if itemType != "story" {
		return fmt.Errorf("%w: %s is %s, expected story", ErrInvalidStrategyInput, yk, itemType)
	}

	_, err := s.DB.ExecContext(ctx,
		`INSERT OR IGNORE INTO strategy_story_links(strategy_id, story_id, created_by) VALUES (?, ?, ?)`,
		strategyID, storyID, createdBy,
	)
	return err
}

// UnlinkStrategyStory removes the link between a strategy theme and a STORY item.
func (s *Store) UnlinkStrategyStory(ctx context.Context, strategyKey, storyKey string) error {
	sk := strings.ToUpper(strings.TrimSpace(strategyKey))
	yk := strings.ToUpper(strings.TrimSpace(storyKey))

	res, err := s.DB.ExecContext(ctx, `
		DELETE FROM strategy_story_links
		WHERE strategy_id = (SELECT id FROM strategy_themes WHERE key = ?)
		  AND story_id = (SELECT id FROM items WHERE key = ?)
	`, sk, yk)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListUnlinkedStoriesForStrategy returns non-deprecated STORY items not linked to any strategy theme.
func (s *Store) ListUnlinkedStoriesForStrategy(ctx context.Context) ([]Item, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, key, item_type, title, body_md, status, component, priority, created_by, COALESCE(approved_by,''), approved_at, COALESCE(source_ref,''), metadata_json, created_at, updated_at
		FROM items
		WHERE item_type = 'story'
		  AND status != 'deprecated'
		  AND id NOT IN (SELECT story_id FROM strategy_story_links)
		ORDER BY priority ASC, key ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Item{}
	for rows.Next() {
		var it Item
		var approvedAt sql.NullTime
		if err := rows.Scan(
			&it.ID, &it.Key, &it.ItemType, &it.Title, &it.BodyMD, &it.Status, &it.Component, &it.Priority,
			&it.CreatedBy, &it.ApprovedBy, &approvedAt, &it.SourceRef, &it.MetadataJSON, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if approvedAt.Valid {
			it.ApprovedAt = &approvedAt.Time
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
