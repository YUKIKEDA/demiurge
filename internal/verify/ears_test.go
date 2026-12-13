package verify

import (
	"testing"
)

// @relation(SPEC-009)
func TestParseAndLintEARS_AllPatternsAndViolations(t *testing.T) {
	// 日本語 EARS 全5パターン
	validJA := `## 受け入れ条件 (Strict EARS)
- **AC-1 (Ubiquitous):** 設定ローダーは、CLIフラグ ＞ 環境変数 ＞ ` + "`.env`" + ` ＞ ` + "`demi.yaml`" + ` ＞ デフォルトの優先順位で設定値をマージすること。
- **AC-2 (Event-driven):** 検索クエリが送信されたとき、検索エンジンは該当アイテムを返却すること。
- **AC-3 (State-driven):** オープンPRの ` + "`ci_status`" + ` が ` + "`pending`" + ` の状態では、ポーラーはCIステータスを再確認すること。
- **AC-4 (Unwanted behavior):** もしJSONパースに失敗した場合、AIクライアントは最大2回まで自動リトライすること。
- **AC-5 (Optional feature):** GitHubトークンが有効な場合、ポーラーはETagヘッダ付きでPR一覧を同期すること。
`
	resJA := ParseAndLintEARS("SPEC-JA", validJA)
	if !resJA.Valid || resJA.ErrorCount != 0 || resJA.WarningCount != 0 {
		t.Fatalf("expected clean Japanese EARS pass, got valid=%v errors=%d warnings=%d clauses=%+v", resJA.Valid, resJA.ErrorCount, resJA.WarningCount, resJA.Clauses)
	}
	if len(resJA.Clauses) != 5 {
		t.Fatalf("expected 5 Japanese clauses, got %d", len(resJA.Clauses))
	}
	wantPatterns := []EARSPattern{
		EARSUbiquitous,
		EARSEventDriven,
		EARSStateDriven,
		EARSUnwantedBehavior,
		EARSOptionalFeature,
	}
	for i, want := range wantPatterns {
		if resJA.Clauses[i].Pattern != want {
			t.Errorf("ja clause %d pattern = %s, want %s", i+1, resJA.Clauses[i].Pattern, want)
		}
		if resJA.Clauses[i].Language != "ja" {
			t.Errorf("ja clause %d language = %q, want ja", i+1, resJA.Clauses[i].Language)
		}
	}

	// 英語 EARS 全5パターンも引き続きサポート
	validEN := `## Acceptance Criteria (Strict EARS)
- **AC-1 (Ubiquitous):** THE Demiurge server SHALL serve HTTP API responses in UTF-8 JSON.
- **AC-2 (Event-driven):** WHEN a client submits a search query, THE Demiurge search engine SHALL return matching items.
- **AC-3 (State-driven):** WHILE the database is in WAL mode, THE Demiurge store SHALL allow concurrent readers.
- **AC-4 (Unwanted behavior):** IF an invalid token is supplied, THEN THE Demiurge gateway SHALL return HTTP 401.
- **AC-5 (Optional feature):** WHERE GitHub integration is enabled, THE Demiurge poller SHALL sync pull requests using ETag headers.
`
	resEN := ParseAndLintEARS("SPEC-EN", validEN)
	if !resEN.Valid || resEN.ErrorCount != 0 || resEN.WarningCount != 0 {
		t.Fatalf("expected clean English EARS pass, got %+v", resEN)
	}

	// 違反ケース: 義務語尾欠落・曖昧語・宣言ラベル不一致・ID重複
	badBody := `## 受け入れ条件
- **AC-1 (Event-driven):** 適切に動作する。
- **AC-2 (Event-driven):** 保存ボタンが押されたとき、システムはなるべくデータを保存すること。
- **AC-3 (State-driven):** トリガーが発火したとき、システムはイベントを記録すること。
- **AC-3 (Ubiquitous):** システムは、処理を実行することが望ましい。
`
	bad := ParseAndLintEARS("SPEC-BAD", badBody)
	if bad.Valid {
		t.Fatalf("expected bad EARS spec to fail lint")
	}
	codes := make(map[string]bool)
	for _, cl := range bad.Clauses {
		for _, iss := range cl.Issues {
			codes[iss.Code] = true
		}
	}
	for _, wantCode := range []string{"EARS002", "EARS003", "EARS004", "EARS005", "EARS006"} {
		if !codes[wantCode] {
			t.Errorf("expected lint code %s to be reported, got %v", wantCode, codes)
		}
	}

	// 空 SPEC -> EARS001
	empty := ParseAndLintEARS("SPEC-EMPTY", "受け入れ条件なし。")
	if empty.Valid || len(empty.Clauses) != 1 || empty.Clauses[0].Issues[0].Code != "EARS001" {
		t.Fatalf("expected EARS001 for empty spec, got %+v", empty)
	}
}
