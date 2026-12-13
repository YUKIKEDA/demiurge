package verify

import "testing"

// @relation(SPEC-009)
func TestParseAndLintEARS_AllPatternsAndViolations(t *testing.T) {
	validSpec := `## 受け入れ条件 (EARS)

### AC-1 (Ubiquitous)
- **対象:** 設定ローダー
- **事後条件:** CLIフラグ、プロセス環境変数、.env、demi.yaml、デフォルト値の順で設定を結合する

### AC-2 (Event-driven)
- **事前条件:** ` + "`go test -json`" + ` によるライブテストが実行されたとき
- **対象:** 証跡エンジン
- **事後条件:** 各テスト関数のPASS/FAIL/SKIP結果と実行時間(ms)を対応するSPECのテスト証跡へ紐づける

### AC-3 (State-driven)
- **事前条件:** GitHub PR の CI ステータスが pending の間
- **対象:** ポーリングワーカー
- **事後条件:** 状態が success または failure に遷移するまでポーリングを継続する

### AC-4 (Unwanted behavior)
- **事前条件:** AI が不正な JSON レスポンスを返却したとき
- **対象:** AI Grill エンジン
- **事後条件:** スキーマ検証エラーを返して最大2回自動リトライする

### AC-5 (Optional feature)
- **事前条件:** ` + "`specs/product.md`" + ` がリポジトリ内に存在する場合
- **対象:** 起動ブートストラップ処理
- **事後条件:** Product Charter を読み込み、Assurance API 経由で返却する
`

	res := ParseAndLintEARS("SPEC-009", validSpec)
	if !res.Valid {
		t.Fatalf("expected valid EARS report, got invalid: %+v", res)
	}
	if len(res.Clauses) != 5 {
		t.Fatalf("expected 5 clauses, got %d", len(res.Clauses))
	}

	wantPatterns := []EARSPattern{
		EARSUbiquitous,
		EARSEventDriven,
		EARSStateDriven,
		EARSUnwantedBehavior,
		EARSOptionalFeature,
	}
	for i, wp := range wantPatterns {
		if res.Clauses[i].Pattern != wp {
			t.Errorf("clause %d: want pattern %s, got %s", i+1, wp, res.Clauses[i].Pattern)
		}
		if res.Clauses[i].Target == "" || res.Clauses[i].Postcondition == "" {
			t.Errorf("clause %d: expected target and postcondition populated: %+v", i+1, res.Clauses[i])
		}
		if wp != EARSUbiquitous && res.Clauses[i].Precondition == "" {
			t.Errorf("clause %d: expected precondition populated: %+v", i+1, res.Clauses[i])
		}
	}

	// Next-line / multi-line structured field format (without markdown bullets)
	multilineSpec := `## 受け入れ条件
### AC-1 (Event-driven)
事前条件：
` + "`go test -json`" + ` によるライブテストが実行されたとき

対象：
証跡エンジン

事後条件：
各テスト関数のPASS/FAIL/SKIP結果と実行時間(ms)を対応するSPECのテスト証跡へ紐づける
`
	ml := ParseAndLintEARS("SPEC-ML", multilineSpec)
	if !ml.Valid || len(ml.Clauses) != 1 {
		t.Fatalf("expected multiline structured EARS to pass, got %+v", ml)
	}
	if ml.Clauses[0].Target != "証跡エンジン" || ml.Clauses[0].Precondition == "" || ml.Clauses[0].Postcondition == "" {
		t.Fatalf("unexpected multiline parsed fields: %+v", ml.Clauses[0])
	}

	// Ambiguous weasel word (EARS004)
	weasel := ParseAndLintEARS("SPEC-BAD-1", `### AC-1 (Ubiquitous)
- **対象:** システム
- **事後条件:** 検索結果を高速かつ適切に返却する
`)
	if weasel.Valid {
		t.Fatalf("expected weasel word rejection, got valid")
	}
	if !hasIssueCode(weasel.Clauses[0].Issues, "EARS004") {
		t.Fatalf("expected EARS004, got %+v", weasel.Clauses[0].Issues)
	}

	// Weak modal (EARS005)
	weak := ParseAndLintEARS("SPEC-BAD-2", `### AC-1 (Event-driven)
- **事前条件:** 検索が実行されたとき
- **対象:** API サーバー
- **事後条件:** エラーログを出力することが望ましい
`)
	if weak.Valid || !hasIssueCode(weak.Clauses[0].Issues, "EARS005") {
		t.Fatalf("expected EARS005 weak modal rejection, got %+v", weak)
	}

	// Missing required precondition on Event-driven (EARS003)
	missingPre := ParseAndLintEARS("SPEC-BAD-3", `### AC-1 (Event-driven)
- **対象:** API サーバー
- **事後条件:** ステータス200を返却する
`)
	if missingPre.Valid || !hasIssueCode(missingPre.Clauses[0].Issues, "EARS003") {
		t.Fatalf("expected EARS003 missing precondition rejection, got %+v", missingPre)
	}

	// Duplicate AC ID (EARS006)
	dup := ParseAndLintEARS("SPEC-BAD-4", `### AC-1 (Ubiquitous)
- **対象:** A
- **事後条件:** 処理Xを実行する

### AC-1 (Ubiquitous)
- **対象:** B
- **事後条件:** 処理Yを実行する
`)
	if dup.Valid || !hasIssueCode(dup.Clauses[1].Issues, "EARS006") {
		t.Fatalf("expected EARS006 duplicate ID rejection, got %+v", dup)
	}

	// Empty spec body (EARS001)
	empty := ParseAndLintEARS("SPEC-BAD-5", "## 概要\n受け入れ条件なし")
	if empty.Valid || len(empty.Clauses) == 0 || !hasIssueCode(empty.Clauses[0].Issues, "EARS001") {
		t.Fatalf("expected EARS001 for empty spec, got %+v", empty)
	}
}
