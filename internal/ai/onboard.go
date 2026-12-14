package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// @relation(SPEC-003)
// @relation(SPEC-009)

// OnboardSymbol represents a static code symbol extracted from an existing repository.
type OnboardSymbol struct {
	File          string `json:"file"`
	Line          int    `json:"line"`
	Symbol        string `json:"symbol"`
	Component     string `json:"component"`
	IsTest        bool   `json:"is_test"`
	CommentPrefix string `json:"comment_prefix"`
}

// OnboardRepoInventory holds the read-only structural summary of an existing codebase.
type OnboardRepoInventory struct {
	RepoName      string          `json:"repo_name"`
	ReadmeExcerpt string          `json:"readme_excerpt,omitempty"`
	Directories   []string        `json:"directories"`
	PublicSymbols []OnboardSymbol `json:"public_symbols"`
	TestSymbols   []OnboardSymbol `json:"test_symbols"`
	ScannedFiles  int             `json:"scanned_files"`
}

// OnboardDraftItem represents a proposed STORY, REQ, or SPEC draft item.
type OnboardDraftItem struct {
	TempKey    string   `json:"temp_key"`
	ItemType   string   `json:"item_type"` // story | req | spec
	Title      string   `json:"title"`
	Component  string   `json:"component"`
	BodyMD     string   `json:"body_md"`
	ParentKeys []string `json:"parent_keys,omitempty"`
}

// OnboardRelationProposal represents a suggested @relation(SPEC-xxx) annotation location.
type OnboardRelationProposal struct {
	SpecKey       string `json:"spec_key"`
	File          string `json:"file"`
	Line          int    `json:"line"`
	Symbol        string `json:"symbol"`
	IsTest        bool   `json:"is_test"`
	CommentPrefix string `json:"comment_prefix"`
	CommentLine   string `json:"comment_line"`
	Rationale     string `json:"rationale"`
}

// OnboardAIProposal is the structured JSON payload returned by the AI onboarding prompt.
type OnboardAIProposal struct {
	Stories      []OnboardDraftItem        `json:"stories"`
	Requirements []OnboardDraftItem        `json:"requirements"`
	Specs        []OnboardDraftItem        `json:"specs"`
	Relations    []OnboardRelationProposal `json:"relations"`
}

const onboardSystemPrompt = `You are Demiurge's brownfield reverse-onboarding architect.
Given a read-only static inventory of an existing codebase (README excerpt, directories, exported symbols, and tests), generate a structured JSON proposal of:
1. User Stories (item_type: "story", temp_key: "DRAFT-STORY-001", ...)
2. Functional Requirements (item_type: "req", temp_key: "DRAFT-REQ-001", ..., parent_keys referencing DRAFT-STORY-*)
3. Strict EARS Specifications (item_type: "spec", temp_key: "DRAFT-SPEC-001", ..., parent_keys referencing DRAFT-REQ-*)
4. Recommended @relation(DRAFT-SPEC-xxx) annotation locations for existing implementation and test symbols.

STRICT RULES:
- Every SPEC body_md MUST contain at least one structured EARS acceptance criterion block in Japanese using:
  ### AC-1 (Event-driven)
  - **事前条件**: <concrete trigger>
  - **対象**: <specific component or module>
  - **事後条件**: <concrete verifiable outcome>
- Never use vague/weasel words (e.g., "適切に", "よしなに", "高速に", "など", "等", "可能であれば").
- Return ONLY a single valid JSON object matching the schema:
  {"stories":[...],"requirements":[...],"specs":[...],"relations":[...]}`

func buildOnboardUserPrompt(inv OnboardRepoInventory) string {
	trimmed := inv
	if len(trimmed.PublicSymbols) > 60 {
		trimmed.PublicSymbols = trimmed.PublicSymbols[:60]
	}
	if len(trimmed.TestSymbols) > 60 {
		trimmed.TestSymbols = trimmed.TestSymbols[:60]
	}
	raw, _ := json.MarshalIndent(trimmed, "", "  ")
	return fmt.Sprintf("以下の既存リポジトリ静的解析結果から、STORY / REQ / 厳格EARS SPEC ドラフト案と推奨 @relation 付与箇所リストを JSON で生成してください。\n\n```json\n%s\n```", string(raw))
}

// @relation(SPEC-003)
// GenerateOnboardProposal invokes the configured AI client with structured JSON retry,
// or falls back to deterministic offline synthesis when client is nil or a MockClient.
func GenerateOnboardProposal(ctx context.Context, client Client, inv OnboardRepoInventory) (OnboardAIProposal, string, error) {
	if client == nil || strings.HasPrefix(strings.ToLower(strings.TrimSpace(client.Name())), "mock") {
		return BuildDeterministicOnboardProposal(inv), "deterministic", nil
	}
	prop, err := CompleteJSON[OnboardAIProposal](ctx, client, onboardSystemPrompt, buildOnboardUserPrompt(inv), 2)
	if err != nil {
		return OnboardAIProposal{}, "ai", err
	}
	if prop.Stories == nil {
		prop.Stories = []OnboardDraftItem{}
	}
	if prop.Requirements == nil {
		prop.Requirements = []OnboardDraftItem{}
	}
	if prop.Specs == nil {
		prop.Specs = []OnboardDraftItem{}
	}
	if prop.Relations == nil {
		prop.Relations = []OnboardRelationProposal{}
	}
	return prop, "ai", nil
}

// BuildDeterministicOnboardProposal synthesizes reviewable STORY/REQ/strict-EARS SPEC drafts
// and @relation proposals deterministically from static code symbols without external AI calls.
func BuildDeterministicOnboardProposal(inv OnboardRepoInventory) OnboardAIProposal {
	repoName := strings.TrimSpace(inv.RepoName)
	if repoName == "" {
		repoName = "repository"
	}

	storyKey := "DRAFT-STORY-001"
	storyBody := fmt.Sprintf("開発者として、%s の主要コンポーネントの振る舞いを検証可能な仕様とテスト証跡で管理したい。", repoName)
	if strings.TrimSpace(inv.ReadmeExcerpt) != "" {
		firstLine := strings.TrimSpace(strings.Split(inv.ReadmeExcerpt, "\n")[0])
		firstLine = strings.TrimLeft(firstLine, "# ")
		if firstLine != "" {
			storyBody = fmt.Sprintf("利用者および開発者として、%s（%s）の既存機能を 6 層品質保証モデルで追跡・検証したい。", repoName, firstLine)
		}
	}

	stories := []OnboardDraftItem{{
		TempKey:   storyKey,
		ItemType:  "story",
		Title:     fmt.Sprintf("%s 既存機能の品質保証オンボーディング", repoName),
		Component: "core",
		BodyMD:    storyBody,
	}}

	type compBucket struct {
		impls []OnboardSymbol
		tests []OnboardSymbol
	}
	byComp := make(map[string]*compBucket)
	ensure := func(c string) *compBucket {
		c = strings.TrimSpace(c)
		if c == "" {
			c = "core"
		}
		b, ok := byComp[c]
		if !ok {
			b = &compBucket{}
			byComp[c] = b
		}
		return b
	}
	for _, s := range inv.PublicSymbols {
		b := ensure(s.Component)
		b.impls = append(b.impls, s)
	}
	for _, s := range inv.TestSymbols {
		b := ensure(s.Component)
		b.tests = append(b.tests, s)
	}

	compNames := make([]string, 0, len(byComp))
	for c := range byComp {
		compNames = append(compNames, c)
	}
	sort.Strings(compNames)
	if len(compNames) > 6 {
		compNames = compNames[:6]
	}

	reqs := make([]OnboardDraftItem, 0, len(compNames))
	specs := make([]OnboardDraftItem, 0, len(compNames))
	relations := make([]OnboardRelationProposal, 0)

	for i, comp := range compNames {
		idx := i + 1
		reqKey := fmt.Sprintf("DRAFT-REQ-%03d", idx)
		specKey := fmt.Sprintf("DRAFT-SPEC-%03d", idx)
		bucket := byComp[comp]

		implNames := make([]string, 0, minInt(len(bucket.impls), 3))
		for _, s := range bucket.impls {
			if len(implNames) < 3 {
				implNames = append(implNames, s.Symbol)
			}
		}
		implSummary := comp + " モジュール"
		if len(implNames) > 0 {
			implSummary = strings.Join(implNames, " / ")
		}

		reqs = append(reqs, OnboardDraftItem{
			TempKey:    reqKey,
			ItemType:   "req",
			Title:      fmt.Sprintf("%s コンポーネントの主要振る舞い保証", comp),
			Component:  comp,
			BodyMD:     fmt.Sprintf("%s コンポーネント（%s）の公開処理および既存テストの整合性を仕様として明文化する。", comp, implSummary),
			ParentKeys: []string{storyKey},
		})

		specBody := fmt.Sprintf(`## 概要
既存コンポーネント `+"`%s`"+` から逆引き抽出した仕様ドラフトです。レビュー後に受け入れ条件を精緻化して承認してください。

## 受け入れ条件 (EARS)

### AC-1 (Event-driven)
- **事前条件**: 呼び出し元が %s コンポーネントの公開処理（%s）を実行したとき
- **対象**: %s コンポーネント
- **事後条件**: 定義済みの戻り値または状態更新を返却し、自動テストで検証可能な結果を出力する`, comp, comp, implSummary, comp)

		specs = append(specs, OnboardDraftItem{
			TempKey:    specKey,
			ItemType:   "spec",
			Title:      fmt.Sprintf("%s コンポーネント公開処理仕様（ドラフト）", comp),
			Component:  comp,
			BodyMD:     specBody,
			ParentKeys: []string{reqKey},
		})

		for j, s := range bucket.impls {
			if j >= 3 {
				break
			}
			prefix := s.CommentPrefix
			if prefix == "" {
				prefix = "//"
			}
			relations = append(relations, OnboardRelationProposal{
				SpecKey:       specKey,
				File:          s.File,
				Line:          s.Line,
				Symbol:        s.Symbol,
				IsTest:        false,
				CommentPrefix: prefix,
				CommentLine:   fmt.Sprintf("%s @relation(%s)", prefix, specKey),
				Rationale:     fmt.Sprintf("%s の公開実装シンボル %s に対する証跡紐づけ候補", comp, s.Symbol),
			})
		}
		for j, s := range bucket.tests {
			if j >= 3 {
				break
			}
			prefix := s.CommentPrefix
			if prefix == "" {
				prefix = "//"
			}
			relations = append(relations, OnboardRelationProposal{
				SpecKey:       specKey,
				File:          s.File,
				Line:          s.Line,
				Symbol:        s.Symbol,
				IsTest:        true,
				CommentPrefix: prefix,
				CommentLine:   fmt.Sprintf("%s @relation(%s)", prefix, specKey),
				Rationale:     fmt.Sprintf("%s の既存テスト %s に対する検証証跡紐づけ候補", comp, s.Symbol),
			})
		}
	}

	return OnboardAIProposal{
		Stories:      stories,
		Requirements: reqs,
		Specs:        specs,
		Relations:    relations,
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
