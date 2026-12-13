package ai

import (
	"context"
	"path/filepath"
	"testing"

	"demiurge/internal/db"
)

type flakyClient struct {
	calls int
}

func (f *flakyClient) Name() string { return "flaky" }
func (f *flakyClient) Complete(_ context.Context, _, _ string) (string, error) {
	f.calls++
	if f.calls == 1 {
		return "not valid json {{{", nil
	}
	return "```json\n{\"ok\":true,\"value\":42}\n```", nil
}

// @relation(SPEC-003)
func TestCompleteJSONRetry(t *testing.T) {
	type sample struct {
		OK    bool `json:"ok"`
		Value int  `json:"value"`
	}
	fc := &flakyClient{}
	out, err := CompleteJSON[sample](context.Background(), fc, "sys", "user", 2)
	if err != nil {
		t.Fatalf("expected retry success, got %v", err)
	}
	if !out.OK || out.Value != 42 || fc.calls != 2 {
		t.Fatalf("unexpected output=%+v calls=%d", out, fc.calls)
	}
}

// @relation(SPEC-004)
func TestGrillEndToEndApprovalNumbering(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "grill.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = st.Close() }()

	eng := NewGrillEngine(st, &MockClient{})
	ctx := context.Background()

	tri, err := eng.StartTriage(ctx, "設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい", "alice")
	if err != nil {
		t.Fatalf("StartTriage: %v", err)
	}
	if len(tri.Triage.Questions) == 0 {
		t.Fatalf("expected initial triage questions")
	}

	ans, err := eng.AnswerGrill(ctx, tri.Session.ID, "Q1: 終了コード1\nQ2: 管理者のみ", "alice", false)
	if err != nil {
		t.Fatalf("AnswerGrill: %v", err)
	}
	if !ans.Turn.ReadyToDraft {
		t.Fatalf("expected ready_to_draft on turn 2")
	}

	dr, err := eng.GenerateDraft(ctx, tri.Session.ID)
	if err != nil {
		t.Fatalf("GenerateDraft: %v", err)
	}
	if len(dr.Draft.Items) < 2 {
		t.Fatalf("expected req + spec draft items, got %d", len(dr.Draft.Items))
	}

	app, err := eng.ApproveDraft(ctx, tri.Session.ID, "alice", nil)
	if err != nil {
		t.Fatalf("ApproveDraft: %v", err)
	}
	if app.TempToKey["T1"] != "STORY-001" || app.TempToKey["T2"] != "REQ-001" || app.TempToKey["T3"] != "SPEC-001" {
		t.Fatalf("unexpected key mapping: %+v", app.TempToKey)
	}

	// トレースで STORY-001 -> REQ-001 -> SPEC-001 が繋がっていること
	traced, err := st.TraceDown(ctx, "STORY-001")
	if err != nil || len(traced) != 3 {
		t.Fatalf("expected traced length 3 (STORY->REQ->SPEC), got %d (err=%v)", len(traced), err)
	}
}
