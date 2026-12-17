package db

import (
	"context"
	"errors"
	"testing"
)

func TestProposalQueueCRUD(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	// Invalid source_type must fail
	if _, err1 := st.CreateProposalQueueItem(ctx, ProposalQueueItem{
		SourceType: "invalid",
		SourceText: "hello",
	}); !errors.Is(err1, ErrInvalidProposalQueue) {
		t.Fatalf("expected ErrInvalidProposalQueue, got %v", err1)
	}

	// Empty source_text must fail
	if _, err2 := st.CreateProposalQueueItem(ctx, ProposalQueueItem{
		SourceType: "voice",
		SourceText: "   ",
	}); !errors.Is(err2, ErrInvalidProposalQueue) {
		t.Fatalf("expected ErrInvalidProposalQueue for empty source_text, got %v", err2)
	}

	created, err := st.CreateProposalQueueItem(ctx, ProposalQueueItem{
		SourceType:           "voice",
		SourceRef:            "INSIGHT-001",
		SourceText:           "ユーザーからオフラインでも確認したいという声がある",
		ProposalJSON:         `{"summary":"test"}`,
		NonGoalConflictsJSON: `[]`,
		CreatedBy:            "alice",
	})
	if err != nil {
		t.Fatalf("CreateProposalQueueItem: %v", err)
	}
	if created.Status != "proposed" {
		t.Fatalf("expected status=proposed, got %q", created.Status)
	}

	list, err := st.ListProposalQueueItems(ctx, "proposed")
	if err != nil {
		t.Fatalf("ListProposalQueueItems: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("unexpected list: %+v", list)
	}

	// Defer without reason must fail
	if _, err3 := st.MarkProposalDeferred(ctx, created.ID, "bob", "  "); !errors.Is(err3, ErrInvalidProposalQueue) {
		t.Fatalf("expected ErrInvalidProposalQueue for empty defer_reason, got %v", err3)
	}

	deferred, err := st.MarkProposalDeferred(ctx, created.ID, "bob", "今期スコープ外")
	if err != nil {
		t.Fatalf("MarkProposalDeferred: %v", err)
	}
	if deferred.Status != "deferred" || deferred.DeferReason != "今期スコープ外" || deferred.ReviewedAt == nil {
		t.Fatalf("unexpected deferred item: %+v", deferred)
	}

	// Create second item and approve
	created2, err := st.CreateProposalQueueItem(ctx, ProposalQueueItem{
		SourceType: "diagnosis",
		SourceRef:  "DIAG-01",
		SourceText: "価値診断ギャップ",
		CreatedBy:  "alice",
	})
	if err != nil {
		t.Fatalf("CreateProposalQueueItem 2: %v", err)
	}
	approved, err := st.MarkProposalApproved(ctx, created2.ID, "alice", "例外承認", `["STORY-010","SPEC-030"]`, "")
	if err != nil {
		t.Fatalf("MarkProposalApproved: %v", err)
	}
	if approved.Status != "approved" || approved.OverrideReason != "例外承認" || approved.ApprovedKeysJSON != `["STORY-010","SPEC-030"]` {
		t.Fatalf("unexpected approved item: %+v", approved)
	}
}
