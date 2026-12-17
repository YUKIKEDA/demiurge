package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"demiurge/internal/db"
)

var (
	// ErrInvalidUpstreamProposal indicates invalid state or input when approving/deferring an upstream proposal.
	ErrInvalidUpstreamProposal = errors.New("invalid upstream proposal")
	// ErrOverrideReasonRequired is returned when approving a proposal that conflicts with specs/product.md non_goals without a rationale.
	ErrOverrideReasonRequired = errors.New("override_reason is required when non_goals conflicts exist")
	// ErrInvalidEARSSpec is returned when a drafted SPEC fails ParseAndLintEARS validation.
	ErrInvalidEARSSpec = errors.New("spec draft failed EARS validation")
)

// EARSLintIssueSummary mirrors verify.EARSLintIssue without introducing a package import cycle.
type EARSLintIssueSummary struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// EARSSpecValidation holds the EARS parse & lint outcome for a drafted SPEC.
type EARSSpecValidation struct {
	SpecKey      string                 `json:"spec_key"`
	Valid        bool                   `json:"valid"`
	ErrorCount   int                    `json:"error_count"`
	WarningCount int                    `json:"warning_count"`
	Summary      string                 `json:"summary"`
	Issues       []EARSLintIssueSummary `json:"issues"`
}

// NonGoalConflict represents a detected collision with specs/product.md non_goals.
type NonGoalConflict struct {
	NonGoal  string `json:"non_goal"`
	Reason   string `json:"reason"`
	Severity string `json:"severity"` // "warning" | "conflict"
}

// StrategyReviewProposal represents a proposed update or alignment check on strategic themes.
type StrategyReviewProposal struct {
	Action            string            `json:"action"` // "keep" | "update" | "new"
	ThemeKey          string            `json:"theme_key"`
	Title             string            `json:"title"`
	Rationale         string            `json:"rationale"`
	SuggestedPriority int               `json:"suggested_priority"`
	NonGoalConflicts  []NonGoalConflict `json:"non_goal_conflicts"`
}

// UpstreamDraftItem represents a staged STORY / REQ / SPEC / ADR draft generated from voice or diagnosis.
type UpstreamDraftItem struct {
	TempID           string              `json:"temp_id"`
	ItemType         string              `json:"item_type"` // story, req, spec, adr
	Title            string              `json:"title"`
	Component        string              `json:"component"`
	Priority         int                 `json:"priority"`
	BodyMD           string              `json:"body_md"`
	SourceInsightRef string              `json:"source_insight_ref,omitempty"`
	EARSLint         *EARSSpecValidation `json:"ears_lint,omitempty"`
}

// GitHubIssueProposal represents an optional GitHub Issue draft linked to a staged item.
type GitHubIssueProposal struct {
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	Labels       []string `json:"labels"`
	LinkedTempID string   `json:"linked_temp_id"`
}

// UpstreamCascadeOutput is the structured AI output for Strategy -> STORY -> REQ -> SPEC -> Issue.
type UpstreamCascadeOutput struct {
	Summary          string                 `json:"summary"`
	StrategyProposal StrategyReviewProposal `json:"strategy_proposal"`
	Items            []UpstreamDraftItem    `json:"items"`
	Links            []DraftLink            `json:"links"`
	GitHubIssues     []GitHubIssueProposal  `json:"github_issues"`
}

// UpstreamProposalResponse is returned by generation and queue inspection endpoints.
type UpstreamProposalResponse struct {
	QueueItem        db.ProposalQueueItem  `json:"queue_item"`
	Cascade          UpstreamCascadeOutput `json:"cascade"`
	NonGoalConflicts []NonGoalConflict     `json:"non_goal_conflicts"`
}

// UpstreamApproveResult is returned when a human approves a queued proposal.
type UpstreamApproveResult struct {
	QueueItem      db.ProposalQueueItem `json:"queue_item"`
	CreatedItems   []db.Item            `json:"created_items"`
	TempToKey      map[string]string    `json:"temp_to_key"`
	GitOpsExported bool                 `json:"gitops_exported"`
}

// GenerateUpstreamCascade generates a staged Strategy -> STORY -> REQ -> SPEC -> GitHub Issue proposal
// from customer/market voice or periodic value diagnosis, validates SPECs via EARSValidator with auto-retry,
// checks non_goals collisions, and stores it in proposal_queue with status="proposed".
func (g *GrillEngine) GenerateUpstreamCascade(
	ctx context.Context,
	sourceType, sourceRef, sourceText, startedBy string,
) (UpstreamProposalResponse, error) {
	if strings.TrimSpace(sourceText) == "" {
		return UpstreamProposalResponse{}, fmt.Errorf("%w: source_text is required", ErrInvalidUpstreamProposal)
	}
	if sourceType == "" {
		sourceType = "voice"
	}
	if startedBy == "" {
		startedBy = "anonymous"
	}

	var principles, nonGoals []string
	if g.CharterLoader != nil {
		p, ng, err := g.CharterLoader()
		if err == nil {
			principles = p
			nonGoals = ng
		}
	}

	stories, _ := g.Store.ListItems(ctx, "story", "", "")
	var storyCtx strings.Builder
	for _, st := range stories {
		fmt.Fprintf(&storyCtx, "- [%s] (%s) %s\n", st.Key, st.Component, st.Title)
	}

	similar, _ := g.Store.SearchSimilar(ctx, sourceText, 5)
	var simCtx strings.Builder
	for _, it := range similar {
		fmt.Fprintf(&simCtx, "- [%s] (%s/%s) %s\n", it.Key, it.ItemType, it.Status, it.Title)
	}

	sysPrompt := `You are Demiurge Upstream Discovery & Value Cascade Architect. [PHASE:UPSTREAM]
Given raw customer/market voice or a product value diagnosis gap, generate a staged JSON proposal:
1. strategy_proposal: evaluate whether to keep, update, or add a strategic theme, and check for ANY collision with PRODUCT_NON_GOALS or PRODUCT_PRINCIPLES.
2. items: draft a complete 3-layer chain using temporary IDs (T1, T2, T3...):
   - "story" (User Story anchored to source_insight_ref)
   - "req" (Requirement linked via derives_from -> story)
   - "spec" (Strict EARS Specification linked via derives_from -> req)
3. CRITICAL EARS RULE for every "spec" item_type:
   Write testable acceptance criteria using structured blocks:
   ### AC-1 (Event-driven)
   - **事前条件:** [具体的なトリガー条件]
   - **対象:** [システム/コンポーネント]
   - **事後条件:** [検証可能な応答・状態変化]
   NEVER use vague words (適切に, なるべく, 高速に, 柔軟に, 適宜, など, should, may, appropriately, fast, properly, etc.).
4. github_issues: optional actionable GitHub Issue drafts linked to temp_id.
Output ONLY valid JSON matching:
{"summary":"string","strategy_proposal":{"action":"keep|update|new","theme_key":"string","title":"string","rationale":"string","suggested_priority":2,"non_goal_conflicts":[{"non_goal":"string","reason":"string","severity":"conflict"}]},"items":[{"temp_id":"T1","item_type":"story|req|spec|adr","title":"string","component":"verify|ui|ai|db|ops","priority":2,"body_md":"markdown","source_insight_ref":"string"}],"links":[{"from_temp_id":"T2","to_ref":"T1","link_type":"derives_from"}],"github_issues":[{"title":"string","body":"markdown","labels":["enhancement"],"linked_temp_id":"T3"}]}`

	var charterCtx strings.Builder
	if len(principles) > 0 {
		charterCtx.WriteString("PRODUCT_PRINCIPLES:\n")
		for _, p := range principles {
			fmt.Fprintf(&charterCtx, "- %s\n", p)
		}
	}
	if len(nonGoals) > 0 {
		charterCtx.WriteString("PRODUCT_NON_GOALS:\n")
		for _, ng := range nonGoals {
			fmt.Fprintf(&charterCtx, "- %s\n", ng)
		}
	}

	baseUserPrompt := fmt.Sprintf(
		"SOURCE_TYPE: %s\nSOURCE_REF: %s\nSOURCE_TEXT:\n%s\n\n%s\nEXISTING_STORIES:\n%s\nSIMILAR_ITEMS:\n%s",
		sourceType, sourceRef, sourceText, charterCtx.String(), storyCtx.String(), simCtx.String(),
	)

	cl, release := g.acquireClient()
	defer release()

	maxAttempts := g.MaxRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	var cascade UpstreamCascadeOutput
	var err error
	currentPrompt := baseUserPrompt
	for attempt := 0; attempt < maxAttempts; attempt++ {
		cascade, err = CompleteJSON[UpstreamCascadeOutput](ctx, cl, sysPrompt, currentPrompt, g.MaxRetries)
		if err != nil {
			return UpstreamProposalResponse{}, err
		}
		earsErrors := g.validateCascadeEARS(&cascade)
		if len(earsErrors) == 0 {
			break
		}
		if attempt+1 < maxAttempts {
			currentPrompt = fmt.Sprintf(
				"%s\n\nPREVIOUS_EARS_VALIDATION_ERRORS (FIX ALL OF THESE IN SPEC body_md):\n%s",
				baseUserPrompt, strings.Join(earsErrors, "\n"),
			)
		}
	}

	// Ensure source_insight_ref is populated on story items when sourceRef is provided.
	for i := range cascade.Items {
		if cascade.Items[i].ItemType == "story" && cascade.Items[i].SourceInsightRef == "" && sourceRef != "" {
			cascade.Items[i].SourceInsightRef = sourceRef
		}
	}

	conflicts := mergeNonGoalConflicts(cascade.StrategyProposal.NonGoalConflicts, nonGoals, cascade)
	cascade.StrategyProposal.NonGoalConflicts = conflicts

	proposalBytes, _ := json.Marshal(cascade)
	conflictsBytes, _ := json.Marshal(conflicts)

	qItem, err := g.Store.CreateProposalQueueItem(ctx, db.ProposalQueueItem{
		SourceType:           sourceType,
		SourceRef:            sourceRef,
		SourceText:           sourceText,
		Status:               "proposed",
		ProposalJSON:         string(proposalBytes),
		NonGoalConflictsJSON: string(conflictsBytes),
		CreatedBy:            startedBy,
	})
	if err != nil {
		return UpstreamProposalResponse{}, err
	}

	return UpstreamProposalResponse{
		QueueItem:        qItem,
		Cascade:          cascade,
		NonGoalConflicts: conflicts,
	}, nil
}

// ValidateCascadeEARS runs EARSValidator on all spec items in the cascade and returns error descriptions.
func (g *GrillEngine) ValidateCascadeEARS(cascade *UpstreamCascadeOutput) []string {
	return g.validateCascadeEARS(cascade)
}

func (g *GrillEngine) validateCascadeEARS(cascade *UpstreamCascadeOutput) []string {
	if g.EARSValidator == nil || cascade == nil {
		return nil
	}
	var errs []string
	for i := range cascade.Items {
		if cascade.Items[i].ItemType != "spec" {
			continue
		}
		key := cascade.Items[i].TempID
		if key == "" {
			key = fmt.Sprintf("SPEC-DRAFT-%d", i+1)
		}
		res := g.EARSValidator(key, cascade.Items[i].BodyMD)
		cascade.Items[i].EARSLint = &res
		if !res.Valid {
			for _, iss := range res.Issues {
				if iss.Severity == "error" {
					errs = append(errs, fmt.Sprintf("- [%s] (%s): %s", key, iss.Code, iss.Message))
				}
			}
		}
	}
	return errs
}

var nonGoalTriggerKeywords = []struct {
	nonGoalSubstr string
	keywords      []string
}{
	{"カンバン", []string{"カンバン", "kanban", "jira", "asana", "チケット管理ツール"}},
	{"SaaS", []string{"saas", "コンテナ基盤", "kubernetes", "外部クラウド db"}},
	{"Wiki", []string{"wiki", "検証なしの自然言語", "曖昧な自然言語"}},
	{"ダミーデータ", []string{"ダミーデータ投入", "ユーザー偽装"}},
}

func mergeNonGoalConflicts(aiConflicts []NonGoalConflict, nonGoals []string, cascade UpstreamCascadeOutput) []NonGoalConflict {
	seen := make(map[string]struct{})
	out := make([]NonGoalConflict, 0, len(aiConflicts))
	for _, c := range aiConflicts {
		if strings.TrimSpace(c.NonGoal) == "" && strings.TrimSpace(c.Reason) == "" {
			continue
		}
		if c.Severity == "" {
			c.Severity = "conflict"
		}
		key := strings.ToLower(strings.TrimSpace(c.NonGoal))
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			out = append(out, c)
		}
	}

	if len(nonGoals) == 0 {
		return out
	}

	var corpus strings.Builder
	corpus.WriteString(strings.ToLower(cascade.Summary))
	corpus.WriteByte(' ')
	corpus.WriteString(strings.ToLower(cascade.StrategyProposal.Title))
	corpus.WriteByte(' ')
	corpus.WriteString(strings.ToLower(cascade.StrategyProposal.Rationale))
	for _, it := range cascade.Items {
		corpus.WriteByte(' ')
		corpus.WriteString(strings.ToLower(it.Title))
		corpus.WriteByte(' ')
		corpus.WriteString(strings.ToLower(it.BodyMD))
	}
	corpusStr := corpus.String()

	for _, ng := range nonGoals {
		key := strings.ToLower(strings.TrimSpace(ng))
		if _, ok := seen[key]; ok {
			continue
		}
		for _, rule := range nonGoalTriggerKeywords {
			if !strings.Contains(ng, rule.nonGoalSubstr) {
				continue
			}
			for _, kw := range rule.keywords {
				if strings.Contains(corpusStr, strings.ToLower(kw)) {
					seen[key] = struct{}{}
					out = append(out, NonGoalConflict{
						NonGoal:  ng,
						Reason:   fmt.Sprintf("提案内容に非目標キーワード %q が含まれています", kw),
						Severity: "conflict",
					})
					break
				}
			}
		}
	}
	return out
}

// ApproveUpstreamProposal approves a queued proposal after enforcing Non-Goal override rationale
// and strict EARS validation on all SPEC drafts, then registers formal items/links in SQLite.
func (g *GrillEngine) ApproveUpstreamProposal(
	ctx context.Context,
	proposalID, approvedBy, overrideReason string,
	override *UpstreamCascadeOutput,
) (UpstreamApproveResult, error) {
	qItem, err := g.Store.GetProposalQueueItem(ctx, proposalID)
	if err != nil {
		return UpstreamApproveResult{}, err
	}
	if qItem.Status != "proposed" {
		return UpstreamApproveResult{}, fmt.Errorf("%w: proposal %s is already %s", ErrInvalidUpstreamProposal, proposalID, qItem.Status)
	}
	if approvedBy == "" {
		approvedBy = qItem.CreatedBy
	}
	if approvedBy == "" {
		approvedBy = "reviewer"
	}

	var cascade UpstreamCascadeOutput
	if override != nil && len(override.Items) > 0 {
		cascade = *override
	} else {
		if err = json.Unmarshal([]byte(qItem.ProposalJSON), &cascade); err != nil {
			return UpstreamApproveResult{}, fmt.Errorf("parse proposal_json: %w", err)
		}
	}
	if len(cascade.Items) == 0 {
		return UpstreamApproveResult{}, fmt.Errorf("%w: no draft items to approve", ErrInvalidUpstreamProposal)
	}

	var conflicts []NonGoalConflict
	_ = json.Unmarshal([]byte(qItem.NonGoalConflictsJSON), &conflicts)
	if len(cascade.StrategyProposal.NonGoalConflicts) > 0 {
		conflicts = cascade.StrategyProposal.NonGoalConflicts
	}
	if len(conflicts) > 0 && strings.TrimSpace(overrideReason) == "" {
		return UpstreamApproveResult{}, ErrOverrideReasonRequired
	}

	if earsErrs := g.validateCascadeEARS(&cascade); len(earsErrs) > 0 {
		return UpstreamApproveResult{}, fmt.Errorf("%w: %s", ErrInvalidEARSSpec, strings.Join(earsErrs, "; "))
	}

	tx, err := g.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return UpstreamApproveResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	tempToID := make(map[string]string, len(cascade.Items))
	tempToKey := make(map[string]string, len(cascade.Items))
	created := make([]db.Item, 0, len(cascade.Items))
	createdKeys := make([]string, 0, len(cascade.Items))

	for _, di := range cascade.Items {
		itemType := di.ItemType
		if itemType == "" {
			itemType = "spec"
		}
		sourceRef := "upstream:" + qItem.ID
		if di.SourceInsightRef != "" {
			sourceRef = di.SourceInsightRef
		} else if qItem.SourceRef != "" {
			sourceRef = qItem.SourceRef
		}
		it, createErr := g.Store.CreateItemTx(ctx, tx, db.Item{
			ItemType:   itemType,
			Title:      di.Title,
			BodyMD:     di.BodyMD,
			Status:     "approved",
			Component:  di.Component,
			Priority:   di.Priority,
			CreatedBy:  approvedBy,
			ApprovedBy: &approvedBy,
			SourceRef:  &sourceRef,
		})
		if createErr != nil {
			return UpstreamApproveResult{}, createErr
		}
		if di.TempID != "" {
			tempToID[di.TempID] = it.ID
			tempToKey[di.TempID] = it.Key
		}
		created = append(created, it)
		createdKeys = append(createdKeys, it.Key)
	}

	for _, dl := range cascade.Links {
		srcID, ok := tempToID[dl.FromTempID]
		if !ok {
			continue
		}
		dstID, ok := tempToID[dl.ToRef]
		if !ok {
			var existingID string
			if scanErr := tx.QueryRowContext(ctx, `SELECT id FROM items WHERE key = ?`, dl.ToRef).Scan(&existingID); scanErr == nil {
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
		if linkErr := g.Store.CreateLinkTx(ctx, tx, srcID, dstID, linkType, approvedBy); linkErr != nil {
			return UpstreamApproveResult{}, fmt.Errorf("create link %s->%s: %w", dl.FromTempID, dl.ToRef, linkErr)
		}
	}

	if commitErr := tx.Commit(); commitErr != nil {
		return UpstreamApproveResult{}, commitErr
	}

	keysJSON, _ := json.Marshal(createdKeys)
	updatedProposalJSON, _ := json.Marshal(cascade)
	updatedQ, err := g.Store.MarkProposalApproved(
		ctx,
		qItem.ID,
		approvedBy,
		strings.TrimSpace(overrideReason),
		string(keysJSON),
		string(updatedProposalJSON),
	)
	if err != nil {
		return UpstreamApproveResult{}, err
	}

	exported := false
	if g.GitOpsExporter != nil {
		if err := g.GitOpsExporter(ctx); err == nil {
			exported = true
		}
	}

	return UpstreamApproveResult{
		QueueItem:      updatedQ,
		CreatedItems:   created,
		TempToKey:      tempToKey,
		GitOpsExported: exported,
	}, nil
}

// DeferUpstreamProposal records a human decision to defer a queued proposal with a mandatory reason.
func (g *GrillEngine) DeferUpstreamProposal(ctx context.Context, proposalID, reviewedBy, deferReason string) (db.ProposalQueueItem, error) {
	qItem, err := g.Store.GetProposalQueueItem(ctx, proposalID)
	if err != nil {
		return db.ProposalQueueItem{}, err
	}
	if qItem.Status != "proposed" {
		return db.ProposalQueueItem{}, fmt.Errorf("%w: proposal %s is already %s", ErrInvalidUpstreamProposal, proposalID, qItem.Status)
	}
	if reviewedBy == "" {
		reviewedBy = "reviewer"
	}
	return g.Store.MarkProposalDeferred(ctx, proposalID, reviewedBy, deferReason)
}
