package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"demiurge/internal/db"
)

// GrillQuestion はAIからユーザーへ提示する選択式・推奨案付きの深掘り質問
type GrillQuestion struct {
	ID          string   `json:"id"`
	Category    string   `json:"category"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Recommended string   `json:"recommended"`
}

// ConflictHint は既存仕様との潜在的な矛盾・重複候補
type ConflictHint struct {
	ExistingKey string `json:"existing_key"`
	Reason      string `json:"reason"`
}

// TriageOutput はPhase 1 (Triage) の構造化出力
type TriageOutput struct {
	SuggestedType string          `json:"suggested_type"` // story, req, spec, task
	Component     string          `json:"component"`
	Summary       string          `json:"summary"`
	Conflicts     []ConflictHint  `json:"conflicts"`
	Questions     []GrillQuestion `json:"questions"`
}

// GrillTurnOutput はPhase 2 (Grilling) の構造化出力
type GrillTurnOutput struct {
	Summary      string          `json:"summary"`
	ReadyToDraft bool            `json:"ready_to_draft"`
	Questions    []GrillQuestion `json:"questions"`
}

// DraftItem はPhase 3 (Drafting) でAIが生成する一時ID付きアイテム案
type DraftItem struct {
	TempID    string `json:"temp_id"`   // 例: T1, T2
	ItemType  string `json:"item_type"` // story, req, spec, adr, task
	Title     string `json:"title"`
	Component string `json:"component"`
	Priority  int    `json:"priority"`
	BodyMD    string `json:"body_md"`
}

// DraftLink は一時ID間または既存キーへのDAGリンク案
type DraftLink struct {
	FromTempID string `json:"from_temp_id"`
	ToRef      string `json:"to_ref"` // 一時ID (T1等) または既存キー (REQ-001等)
	LinkType   string `json:"link_type"`
}

// DraftOutput はPhase 3 (Drafting) の構造化出力
type DraftOutput struct {
	Items []DraftItem `json:"items"`
	Links []DraftLink `json:"links"`
}

// SemanticACCheck は意味的検証におけるACごとの根拠付き判定
type SemanticACCheck struct {
	ACID     string `json:"ac_id"`
	Status   string `json:"status"` // pass, fail, missing
	File     string `json:"file"`
	Line     int    `json:"line"`
	TestFunc string `json:"test_func"`
	Reason   string `json:"reason"`
}

// SemanticVerifyOutput はTask 2 Stage 3 (意味的検証) の構造化出力
type SemanticVerifyOutput struct {
	Verdict             string            `json:"verdict"` // consistent, warning, inconsistent
	Summary             string            `json:"summary"`
	ACChecks            []SemanticACCheck `json:"ac_checks"`
	UndocumentedChanges []string          `json:"undocumented_changes"`
}

// GrillEngine はTriage -> Grilling -> Drafting -> 承認採番の3フェーズを統括する
type GrillEngine struct {
	Store          *db.Store
	Client         Client
	ClientProvider func() (Client, func())
	EARSValidator  func(specKey, bodyMD string) EARSSpecValidation
	CharterLoader  func() (principles []string, nonGoals []string, err error)
	GitOpsExporter func(ctx context.Context) error
	MaxRetries     int
}

func (g *GrillEngine) acquireClient() (Client, func()) {
	if g.ClientProvider != nil {
		return g.ClientProvider()
	}
	return g.Client, func() {}
}

func NewGrillEngine(store *db.Store, client Client) *GrillEngine {
	return &GrillEngine{
		Store:      store,
		Client:     client,
		MaxRetries: 2,
	}
}

type TriageResponse struct {
	Session      db.GrillSession `json:"session"`
	Triage       TriageOutput    `json:"triage"`
	SimilarItems []db.Item       `json:"similar_items"`
}

// StartTriage は原文からFTS5で類似既存仕様を抽出し、粒度分類・矛盾検知・初回質問を生成する
func (g *GrillEngine) StartTriage(ctx context.Context, rawInput, startedBy string) (TriageResponse, error) {
	if strings.TrimSpace(rawInput) == "" {
		return TriageResponse{}, fmt.Errorf("raw_input is required")
	}
	if startedBy == "" {
		startedBy = "anonymous"
	}

	similar, err := g.Store.SearchSimilar(ctx, rawInput, 5)
	if err != nil {
		similar = []db.Item{}
	}

	stories, _ := g.Store.ListItems(ctx, "story", "", "")
	var storyCtx strings.Builder
	for _, st := range stories {
		fmt.Fprintf(&storyCtx, "- [%s] (%s) %s\n", st.Key, st.Component, st.Title)
	}

	var simCtx strings.Builder
	for _, it := range similar {
		fmt.Fprintf(&simCtx, "- [%s] (%s/%s) %s\n", it.Key, it.ItemType, it.Status, it.Title)
	}

	sysPrompt := `You are Demiurge AI ALM Triage assistant. [PHASE:TRIAGE]
Follow Demiurge's value-first 6-layer assurance hierarchy: Product Goal -> User Story (value axis) -> Requirement (REQ) -> EARS Specification (SPEC).
CRITICAL RULE: Always establish the VALUE AXIS (User Story: who benefits, what outcome they achieve, and whether this aligns with an existing STORY-xxx or requires a new User Story) BEFORE drilling into requirements or specs.
1. Compare RAW_INPUT against EXISTING_USER_STORIES and EXISTING_SIMILAR_ITEMS.
2. Unless the user already explicitly specified the target User Story and user value, make Q1 have category "価値軸 / User Story" asking which existing STORY-xxx this belongs to or whether to create a new User Story.
3. Follow with at most 2 high-leverage questions on scope, error handling, or authorization boundaries.
Output ONLY a valid JSON object matching:
{"suggested_type":"story|req|spec|task","component":"string","summary":"string","conflicts":[{"existing_key":"SPEC-001","reason":"string"}],"questions":[{"id":"Q1","category":"string","question":"string","options":["opt1","opt2"],"recommended":"opt1"}]}
Limit to at most 3 questions with concrete recommended options.`

	userPrompt := fmt.Sprintf("RAW_INPUT:\n%s\n\nEXISTING_USER_STORIES:\n%s\nEXISTING_SIMILAR_ITEMS:\n%s", rawInput, storyCtx.String(), simCtx.String())

	cl, release := g.acquireClient()
	defer release()
	out, err := CompleteJSON[TriageOutput](ctx, cl, sysPrompt, userPrompt, g.MaxRetries)
	if err != nil {
		return TriageResponse{}, err
	}
	if len(out.Questions) > 3 {
		out.Questions = out.Questions[:3]
	}

	qJSON, _ := json.Marshal(out.Questions)
	phase := "grilling"
	if len(out.Questions) == 0 {
		phase = "drafting"
	}

	sess, err := g.Store.CreateGrillSession(ctx, db.GrillSession{
		RawInput:          rawInput,
		Phase:             phase,
		TurnCount:         1,
		OpenQuestionsJSON: string(qJSON),
		StartedBy:         startedBy,
	})
	if err != nil {
		return TriageResponse{}, err
	}

	_ = g.Store.AddGrillMessage(ctx, sess.ID, "user", startedBy, rawInput)
	assistantMsg, _ := json.Marshal(out)
	_ = g.Store.AddGrillMessage(ctx, sess.ID, "assistant", cl.Name(), string(assistantMsg))

	return TriageResponse{
		Session:      sess,
		Triage:       out,
		SimilarItems: similar,
	}, nil
}

type GrillAnswerResponse struct {
	Session db.GrillSession `json:"session"`
	Turn    GrillTurnOutput `json:"turn"`
}

// AnswerGrill は対話ループを進める（1ターン最大3問、最大3往復で打ち切り可）
func (g *GrillEngine) AnswerGrill(ctx context.Context, sessionID, answer, author string, forceFinish bool) (GrillAnswerResponse, error) {
	sess, err := g.Store.GetGrillSession(ctx, sessionID)
	if err != nil {
		return GrillAnswerResponse{}, err
	}
	if author == "" {
		author = sess.StartedBy
	}

	if strings.TrimSpace(answer) != "" {
		if err = g.Store.AddGrillMessage(ctx, sess.ID, "user", author, answer); err != nil {
			return GrillAnswerResponse{}, err
		}
	}

	sess.TurnCount++
	if sess.TurnCount >= 3 {
		forceFinish = true
	}

	msgs, err := g.Store.ListGrillMessages(ctx, sess.ID)
	if err != nil {
		return GrillAnswerResponse{}, err
	}
	var history strings.Builder
	for _, m := range msgs {
		fmt.Fprintf(&history, "[%s/%s]: %s\n", m.Role, m.Author, m.Content)
	}

	sysPrompt := `You are Demiurge AI Grill facilitator. [PHASE:GRILL]
Ensure the value axis (User Story: target persona, user goal, and business/user value) is locked in first, then clarify concrete requirement boundaries and testable EARS acceptance criteria (normal, error, and authorization cases).
Review the Q&A transcript. Ask up to 3 follow-up multiple-choice questions with recommended options, OR set ready_to_draft=true once the value axis (story) and core spec boundaries are clear or FORCE_FINISH is true.
Output ONLY JSON:
{"summary":"string","ready_to_draft":true|false,"questions":[{"id":"Q1","category":"string","question":"string","options":["..."],"recommended":"..."}]}`

	userPrompt := fmt.Sprintf("TURN_COUNT: %d\nFORCE_FINISH: %v\n\nTRANSCRIPT:\n%s", sess.TurnCount, forceFinish, history.String())

	cl, release := g.acquireClient()
	defer release()
	turnOut, err := CompleteJSON[GrillTurnOutput](ctx, cl, sysPrompt, userPrompt, g.MaxRetries)
	if err != nil {
		return GrillAnswerResponse{}, err
	}
	if forceFinish {
		turnOut.ReadyToDraft = true
		turnOut.Questions = []GrillQuestion{}
	}
	if len(turnOut.Questions) > 3 {
		turnOut.Questions = turnOut.Questions[:3]
	}

	qJSON, _ := json.Marshal(turnOut.Questions)
	sess.OpenQuestionsJSON = string(qJSON)
	if turnOut.ReadyToDraft {
		sess.Phase = "drafting"
	} else {
		sess.Phase = "grilling"
	}
	if err := g.Store.UpdateGrillSession(ctx, sess); err != nil {
		return GrillAnswerResponse{}, err
	}

	msgJSON, _ := json.Marshal(turnOut)
	_ = g.Store.AddGrillMessage(ctx, sess.ID, "assistant", cl.Name(), string(msgJSON))

	return GrillAnswerResponse{Session: sess, Turn: turnOut}, nil
}

type DraftResponse struct {
	Session db.GrillSession `json:"session"`
	Draft   DraftOutput     `json:"draft"`
}

// GenerateDraft は対話ログからEARS記法のspec・AC・adr・リンク案（一時ID付き）を生成する
func (g *GrillEngine) GenerateDraft(ctx context.Context, sessionID string) (DraftResponse, error) {
	sess, err := g.Store.GetGrillSession(ctx, sessionID)
	if err != nil {
		return DraftResponse{}, err
	}
	msgs, err := g.Store.ListGrillMessages(ctx, sess.ID)
	if err != nil {
		return DraftResponse{}, err
	}
	var history strings.Builder
	for _, m := range msgs {
		fmt.Fprintf(&history, "[%s/%s]: %s\n", m.Role, m.Author, m.Content)
	}

	stories, _ := g.Store.ListItems(ctx, "story", "", "")
	var storyCtx strings.Builder
	for _, st := range stories {
		fmt.Fprintf(&storyCtx, "- [%s] (%s) %s\n", st.Key, st.Component, st.Title)
	}

	sysPrompt := `You are Demiurge Specification Drafter. [PHASE:DRAFT]
Convert the grill transcript into a value-anchored 3-layer ALM chain: User Story (story) -> Requirement (req) -> EARS Specification (spec), plus optional adr.
Rules:
1. Assign ONLY temporary IDs (T1, T2, T3...). Never invent formal keys like SPEC-999; you MAY reference existing STORY-xxx keys in links[].to_ref when linking to an existing User Story.
2. Anchor EVERY requirement to a User Story: either draft a new "story" item (defining 対象ユーザー / 達成したいこと / 提供価値) and link req -> story via "derives_from", OR link req -> an existing STORY-xxx key from EXISTING_USER_STORIES via "derives_from".
3. Every spec body_md MUST write testable acceptance criteria (AC-1, AC-2...) in strict EARS notation (事前条件 / 対象 / 事後条件).
4. Link spec -> req via "derives_from", and spec -> adr via "decided_by".
Output ONLY JSON:
{"items":[{"temp_id":"T1","item_type":"story|req|spec|adr|task","title":"string","component":"string","priority":2,"body_md":"markdown"}],"links":[{"from_temp_id":"T2","to_ref":"T1","link_type":"derives_from|decided_by|relates_to|conflicts_with"}]}`

	userPrompt := fmt.Sprintf("RAW_INPUT:\n%s\n\nEXISTING_USER_STORIES:\n%s\nTRANSCRIPT:\n%s", sess.RawInput, storyCtx.String(), history.String())

	cl, release := g.acquireClient()
	defer release()
	draft, err := CompleteJSON[DraftOutput](ctx, cl, sysPrompt, userPrompt, g.MaxRetries)
	if err != nil {
		return DraftResponse{}, err
	}

	draftJSON, _ := json.Marshal(draft)
	sess.Phase = "drafting"
	sess.ProposedSplitJSON = string(draftJSON)
	if err := g.Store.UpdateGrillSession(ctx, sess); err != nil {
		return DraftResponse{}, err
	}

	return DraftResponse{Session: sess, Draft: draft}, nil
}

type ApproveResult struct {
	SessionID    string            `json:"session_id"`
	CreatedItems []db.Item         `json:"created_items"`
	TempToKey    map[string]string `json:"temp_to_key"`
}

// @relation(SPEC-004)
// ApproveDraft はSQLiteトランザクション内でGo側が正式キー（REQ-001, SPEC-001等）を採番して一括保存する
func (g *GrillEngine) ApproveDraft(ctx context.Context, sessionID, approvedBy string, override *DraftOutput) (ApproveResult, error) {
	sess, err := g.Store.GetGrillSession(ctx, sessionID)
	if err != nil {
		return ApproveResult{}, err
	}
	if approvedBy == "" {
		approvedBy = sess.StartedBy
	}

	var draft DraftOutput
	if override != nil && len(override.Items) > 0 {
		draft = *override
	} else {
		if err = json.Unmarshal([]byte(sess.ProposedSplitJSON), &draft); err != nil {
			return ApproveResult{}, fmt.Errorf("parse proposed draft: %w", err)
		}
	}
	if len(draft.Items) == 0 {
		return ApproveResult{}, fmt.Errorf("no draft items to approve")
	}

	tx, err := g.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return ApproveResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	tempToID := make(map[string]string, len(draft.Items))
	tempToKey := make(map[string]string, len(draft.Items))
	created := make([]db.Item, 0, len(draft.Items))

	for _, di := range draft.Items {
		itemType := di.ItemType
		if itemType == "" {
			itemType = "spec"
		}
		sourceRef := "grill:" + sess.ID
		it, err := g.Store.CreateItemTx(ctx, tx, db.Item{
			ItemType:   itemType,
			Title:      di.Title,
			BodyMD:     di.BodyMD,
			Status:     "approved",
			Component:  di.Component,
			Priority:   di.Priority,
			CreatedBy:  sess.StartedBy,
			ApprovedBy: &approvedBy,
			SourceRef:  &sourceRef,
		})
		if err != nil {
			return ApproveResult{}, err
		}
		if di.TempID != "" {
			tempToID[di.TempID] = it.ID
			tempToKey[di.TempID] = it.Key
		}
		created = append(created, it)
	}

	for _, dl := range draft.Links {
		srcID, ok := tempToID[dl.FromTempID]
		if !ok {
			continue
		}
		dstID, ok := tempToID[dl.ToRef]
		if !ok {
			// 既存キー参照を解決
			var existingID string
			if err := tx.QueryRowContext(ctx, `SELECT id FROM items WHERE key = ?`, dl.ToRef).Scan(&existingID); err == nil {
				dstID = existingID
			}
		}
		if dstID == "" || srcID == dstID {
			continue
		}
		linkType := dl.LinkType
		if linkType == "" {
			linkType = "derives_from"
		}
		if err := g.Store.CreateLinkTx(ctx, tx, srcID, dstID, linkType, approvedBy); err != nil {
			return ApproveResult{}, fmt.Errorf("create link %s->%s: %w", dl.FromTempID, dl.ToRef, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE grill_sessions SET phase = 'completed', updated_at = CURRENT_TIMESTAMP WHERE id = ?`, sess.ID); err != nil {
		return ApproveResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return ApproveResult{}, err
	}

	return ApproveResult{
		SessionID:    sess.ID,
		CreatedItems: created,
		TempToKey:    tempToKey,
	}, nil
}
