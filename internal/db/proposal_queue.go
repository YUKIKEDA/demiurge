package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrInvalidProposalQueue indicates invalid input for a proposal queue operation.
var ErrInvalidProposalQueue = errors.New("invalid proposal queue input")

// ProposalQueueItem represents a staged upstream cascade proposal awaiting human review.
type ProposalQueueItem struct {
	ID                   string     `json:"id"`
	SourceType           string     `json:"source_type"`
	SourceRef            string     `json:"source_ref"`
	SourceText           string     `json:"source_text"`
	Status               string     `json:"status"`
	ProposalJSON         string     `json:"proposal_json"`
	NonGoalConflictsJSON string     `json:"non_goal_conflicts_json"`
	OverrideReason       string     `json:"override_reason"`
	DeferReason          string     `json:"defer_reason"`
	ApprovedKeysJSON     string     `json:"approved_keys_json"`
	CreatedBy            string     `json:"created_by"`
	ReviewedBy           string     `json:"reviewed_by"`
	ReviewedAt           *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

func validateProposalSourceType(st string) error {
	switch st {
	case "voice", "diagnosis", "manual":
		return nil
	default:
		return fmt.Errorf("%w: unsupported source_type %q", ErrInvalidProposalQueue, st)
	}
}

// CreateProposalQueueItem inserts a new proposal into the Human-in-the-Loop approval queue.
func (s *Store) CreateProposalQueueItem(ctx context.Context, item ProposalQueueItem) (ProposalQueueItem, error) {
	if err := validateProposalSourceType(item.SourceType); err != nil {
		return ProposalQueueItem{}, err
	}
	if strings.TrimSpace(item.SourceText) == "" {
		return ProposalQueueItem{}, fmt.Errorf("%w: source_text is required", ErrInvalidProposalQueue)
	}
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.Status == "" {
		item.Status = "proposed"
	}
	if item.ProposalJSON == "" {
		item.ProposalJSON = "{}"
	}
	if item.NonGoalConflictsJSON == "" {
		item.NonGoalConflictsJSON = "[]"
	}
	if item.ApprovedKeysJSON == "" {
		item.ApprovedKeysJSON = "[]"
	}

	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO proposal_queue (
			id, source_type, source_ref, source_text, status,
			proposal_json, non_goal_conflicts_json, override_reason, defer_reason,
			approved_keys_json, created_by, reviewed_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		item.ID, item.SourceType, item.SourceRef, item.SourceText, item.Status,
		item.ProposalJSON, item.NonGoalConflictsJSON, item.OverrideReason, item.DeferReason,
		item.ApprovedKeysJSON, item.CreatedBy, item.ReviewedBy,
	)
	if err != nil {
		return ProposalQueueItem{}, err
	}
	return s.GetProposalQueueItem(ctx, item.ID)
}

// GetProposalQueueItem retrieves a single proposal queue record by ID.
func (s *Store) GetProposalQueueItem(ctx context.Context, id string) (ProposalQueueItem, error) {
	var item ProposalQueueItem
	var reviewedAt sql.NullTime
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, source_type, source_ref, source_text, status,
			proposal_json, non_goal_conflicts_json, override_reason, defer_reason,
			approved_keys_json, created_by, reviewed_by, reviewed_at, created_at, updated_at
		FROM proposal_queue
		WHERE id = ?
	`, id).Scan(
		&item.ID, &item.SourceType, &item.SourceRef, &item.SourceText, &item.Status,
		&item.ProposalJSON, &item.NonGoalConflictsJSON, &item.OverrideReason, &item.DeferReason,
		&item.ApprovedKeysJSON, &item.CreatedBy, &item.ReviewedBy, &reviewedAt, &item.CreatedAt, &item.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ProposalQueueItem{}, ErrNotFound
	}
	if err != nil {
		return ProposalQueueItem{}, err
	}
	if reviewedAt.Valid {
		t := reviewedAt.Time
		item.ReviewedAt = &t
	}
	return item, nil
}

// ListProposalQueueItems lists proposals ordered newest-first, optionally filtered by status.
func (s *Store) ListProposalQueueItems(ctx context.Context, statusFilter string) ([]ProposalQueueItem, error) {
	query := `
		SELECT id, source_type, source_ref, source_text, status,
			proposal_json, non_goal_conflicts_json, override_reason, defer_reason,
			approved_keys_json, created_by, reviewed_by, reviewed_at, created_at, updated_at
		FROM proposal_queue
	`
	args := make([]any, 0, 1)
	if strings.TrimSpace(statusFilter) != "" {
		query += ` WHERE status = ?`
		args = append(args, strings.TrimSpace(statusFilter))
	}
	query += ` ORDER BY created_at DESC, rowid DESC`

	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]ProposalQueueItem, 0)
	for rows.Next() {
		var item ProposalQueueItem
		var reviewedAt sql.NullTime
		if err := rows.Scan(
			&item.ID, &item.SourceType, &item.SourceRef, &item.SourceText, &item.Status,
			&item.ProposalJSON, &item.NonGoalConflictsJSON, &item.OverrideReason, &item.DeferReason,
			&item.ApprovedKeysJSON, &item.CreatedBy, &item.ReviewedBy, &reviewedAt, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if reviewedAt.Valid {
			t := reviewedAt.Time
			item.ReviewedAt = &t
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// MarkProposalApproved updates a proposal queue record to approved with formal keys and optional override reason.
func (s *Store) MarkProposalApproved(ctx context.Context, id, reviewedBy, overrideReason, approvedKeysJSON, proposalJSON string) (ProposalQueueItem, error) {
	if approvedKeysJSON == "" {
		approvedKeysJSON = "[]"
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE proposal_queue
		SET status = 'approved',
			reviewed_by = ?,
			override_reason = ?,
			approved_keys_json = ?,
			proposal_json = CASE WHEN ? != '' THEN ? ELSE proposal_json END,
			reviewed_at = CURRENT_TIMESTAMP,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, reviewedBy, overrideReason, approvedKeysJSON, proposalJSON, proposalJSON, id)
	if err != nil {
		return ProposalQueueItem{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ProposalQueueItem{}, ErrNotFound
	}
	return s.GetProposalQueueItem(ctx, id)
}

// MarkProposalDeferred updates a proposal queue record to deferred with a mandatory reason.
func (s *Store) MarkProposalDeferred(ctx context.Context, id, reviewedBy, deferReason string) (ProposalQueueItem, error) {
	if strings.TrimSpace(deferReason) == "" {
		return ProposalQueueItem{}, fmt.Errorf("%w: defer_reason is required", ErrInvalidProposalQueue)
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE proposal_queue
		SET status = 'deferred',
			reviewed_by = ?,
			defer_reason = ?,
			reviewed_at = CURRENT_TIMESTAMP,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, reviewedBy, strings.TrimSpace(deferReason), id)
	if err != nil {
		return ProposalQueueItem{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ProposalQueueItem{}, ErrNotFound
	}
	return s.GetProposalQueueItem(ctx, id)
}
