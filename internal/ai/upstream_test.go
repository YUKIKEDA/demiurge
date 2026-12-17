package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"demiurge/internal/db"
)

type scriptedClient struct {
	responses []string
	idx       int
}

func (s *scriptedClient) Name() string { return "scripted-mock" }
func (s *scriptedClient) Complete(_ context.Context, _, _ string) (string, error) {
	if s.idx >= len(s.responses) {
		return s.responses[len(s.responses)-1], nil
	}
	out := s.responses[s.idx]
	s.idx++
	return out, nil
}

func newTestUpstreamEngine(t *testing.T, cl Client) *GrillEngine {
	t.Helper()
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	eng := NewGrillEngine(st, cl)
	eng.CharterLoader = func() ([]string, []string, error) {
		return []string{"Strict EARS First"}, []string{"汎用プロジェクト管理・カンバン・チケット管理ツール (Jira / Asana クローン) にはならない。"}, nil
	}
	eng.EARSValidator = func(specKey, bodyMD string) EARSSpecValidation {
		if strings.Contains(bodyMD, "適切に") || !strings.Contains(bodyMD, "事前条件") {
			return EARSSpecValidation{
				SpecKey:    specKey,
				Valid:      false,
				ErrorCount: 1,
				Summary:    "EARS error",
				Issues: []EARSLintIssueSummary{{
					Code:     "EARS_WEASEL",
					Severity: "error",
					Message:  "曖昧語または事前条件不足",
				}},
			}
		}
		return EARSSpecValidation{SpecKey: specKey, Valid: true, Summary: "PASS"}
	}
	return eng
}

func TestGenerateUpstreamCascade_EARSAutoRetryAndNonGoalGuard(t *testing.T) {
	ctx := context.Background()
	badJSON := `{
		"summary": "カンバンボード追加案",
		"strategy_proposal": {"action": "new", "theme_key": "TH-1", "title": "カンバン導入", "rationale": "要望", "suggested_priority": 2, "non_goal_conflicts": []},
		"items": [
			{"temp_id": "T1", "item_type": "story", "title": "ストーリー", "component": "ui", "priority": 2, "body_md": "価値"},
			{"temp_id": "T2", "item_type": "req", "title": "要件", "component": "ui", "priority": 2, "body_md": "要件"},
			{"temp_id": "T3", "item_type": "spec", "title": "仕様", "component": "ui", "priority": 2, "body_md": "システムは適切に動作する"}
		],
		"links": [{"from_temp_id": "T2", "to_ref": "T1", "link_type": "derives_from"}, {"from_temp_id": "T3", "to_ref": "T2", "link_type": "derives_from"}],
		"github_issues": [{"title": "Issue 1", "body": "body", "labels": ["ui"], "linked_temp_id": "T3"}]
	}`
	goodJSON := strings.ReplaceAll(badJSON, "システムは適切に動作する", "### AC-1 (Event-driven)\\n- **事前条件:** ユーザーが保存ボタンを押下した場合\\n- **対象:** UI\\n- **事後条件:** 状態が保存される")

	cl := &scriptedClient{responses: []string{badJSON, goodJSON}}
	eng := newTestUpstreamEngine(t, cl)

	res, err := eng.GenerateUpstreamCascade(ctx, "voice", "INSIGHT-001", "カンバンでタスクを見たい", "alice")
	if err != nil {
		t.Fatalf("GenerateUpstreamCascade: %v", err)
	}
	if cl.idx != 2 {
		t.Fatalf("expected 2 AI calls due to EARS auto-retry, got %d", cl.idx)
	}
	if res.QueueItem.Status != "proposed" {
		t.Fatalf("expected queued status=proposed, got %q", res.QueueItem.Status)
	}
	if len(res.NonGoalConflicts) == 0 {
		t.Fatalf("expected non_goal_conflicts to be detected for カンバン")
	}

	// Approving without override_reason must fail
	if _, approveErr := eng.ApproveUpstreamProposal(ctx, res.QueueItem.ID, "alice", "", nil); !errors.Is(approveErr, ErrOverrideReasonRequired) {
		t.Fatalf("expected ErrOverrideReasonRequired, got %v", approveErr)
	}

	// Approving with override_reason must succeed and create STORY/REQ/SPEC
	exported := false
	eng.GitOpsExporter = func(_ context.Context) error {
		exported = true
		return nil
	}
	approved, err := eng.ApproveUpstreamProposal(ctx, res.QueueItem.ID, "alice", "顧客要望検証のため例外承認", nil)
	if err != nil {
		t.Fatalf("ApproveUpstreamProposal: %v", err)
	}
	if !exported {
		t.Fatalf("expected GitOpsExporter to be called")
	}
	if len(approved.CreatedItems) != 3 {
		t.Fatalf("expected 3 created items, got %d", len(approved.CreatedItems))
	}
	if approved.QueueItem.Status != "approved" {
		t.Fatalf("expected status=approved, got %q", approved.QueueItem.Status)
	}
}
