package ai

import (
	"context"
	"fmt"
	"strings"
)

// ExtractedMarketSignal is a single competitor/market update extracted by AI with mandatory source URL.
type ExtractedMarketSignal struct {
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	SourceURL string `json:"source_url"`
}

// MarketSignalExtractionOutput is the structured AI output for [PHASE:MARKET_SIGNAL].
type MarketSignalExtractionOutput struct {
	Signals []ExtractedMarketSignal `json:"signals"`
}

// DiagnosisGap represents an unfulfilled customer/market gap discovered by product value diagnosis.
type DiagnosisGap struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	Severity          string   `json:"severity"` // high | medium | low
	EvidenceRefs      []string `json:"evidence_refs"`
	RecommendedAction string   `json:"recommended_action"`
	SuggestedPrompt   string   `json:"suggested_prompt"`
}

// ValueDiagnosisOutput is the structured AI output for [PHASE:VALUE_DIAGNOSIS].
type ValueDiagnosisOutput struct {
	Summary           string         `json:"summary"`
	Strengths         []string       `json:"strengths"`
	Gaps              []DiagnosisGap `json:"gaps"`
	ObsolescenceRisks []string       `json:"obsolescence_risks"`
	NonGoalBoundaries []string       `json:"non_goal_boundaries"`
}

// ExtractMarketSignals extracts structured market/competitor signals and filters out entries without valid http(s) URLs.
func ExtractMarketSignals(
	ctx context.Context,
	cl Client,
	watchlistName, kind, target, rawContext string,
) ([]ExtractedMarketSignal, error) {
	if cl == nil {
		return nil, fmt.Errorf("ai client is required")
	}
	sysPrompt := `You are Demiurge Market & Competitor Signal Extractor. [PHASE:MARKET_SIGNAL]
Extract concrete product/competitor updates from the given watchlist target and context.
CRITICAL RULE: Every signal MUST include a real http:// or https:// source_url. Never invent ungrounded claims.
Output ONLY JSON:
{"signals":[{"title":"string","summary":"string","source_url":"https://..."}]}`

	userPrompt := fmt.Sprintf("WATCHLIST_NAME: %s\nKIND: %s\nTARGET: %s\nCONTEXT:\n%s", watchlistName, kind, target, rawContext)
	out, err := CompleteJSON[MarketSignalExtractionOutput](ctx, cl, sysPrompt, userPrompt, 2)
	if err != nil {
		return nil, err
	}

	valid := make([]ExtractedMarketSignal, 0, len(out.Signals))
	for _, s := range out.Signals {
		if strings.TrimSpace(s.Title) == "" {
			continue
		}
		u := strings.TrimSpace(s.SourceURL)
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			if kind == "competitor_repo" && strings.Contains(target, "/") && !strings.Contains(target, " ") {
				u = "https://github.com/" + strings.TrimSpace(target)
			} else {
				continue
			}
		}
		s.SourceURL = u
		valid = append(valid, s)
	}
	return valid, nil
}

// GenerateValueDiagnosis synthesizes market signals, primary customer voices (high weight),
// and current product reality (product.md, STORY/REQ/SPEC, stats) into a structured diagnosis report.
func GenerateValueDiagnosis(
	ctx context.Context,
	cl Client,
	signalsContext, voicesContext, charterContext, productStateContext string,
) (ValueDiagnosisOutput, error) {
	if cl == nil {
		return ValueDiagnosisOutput{}, fmt.Errorf("ai client is required")
	}
	sysPrompt := `You are Demiurge Product Value Diagnosis Engine. [PHASE:VALUE_DIAGNOSIS]
Compare:
1. PRIMARY_CUSTOMER_VOICES (highest weight — real field feedback)
2. MARKET_SIGNALS (competitor & market updates)
3. PRODUCT_CHARTER (specs/product.md principles & non_goals)
4. CURRENT_PRODUCT_STATE (existing STORY/REQ/SPEC & coverage)
Rules:
- Never auto-modify specs or strategy; output a structured diagnostic report for human review.
- Every gap must include a concrete "suggested_prompt" ready to send to the upstream draft pipeline.
- Explicitly check non_goal_boundaries against specs/product.md non_goals.
Output ONLY JSON:
{"summary":"string","strengths":["string"],"gaps":[{"id":"GAP-1","title":"string","description":"string","severity":"high|medium|low","evidence_refs":["string"],"recommended_action":"string","suggested_prompt":"string"}],"obsolescence_risks":["string"],"non_goal_boundaries":["string"]}`

	userPrompt := fmt.Sprintf(
		"PRIMARY_CUSTOMER_VOICES:\n%s\n\nMARKET_SIGNALS:\n%s\n\nPRODUCT_CHARTER:\n%s\n\nCURRENT_PRODUCT_STATE:\n%s",
		voicesContext, signalsContext, charterContext, productStateContext,
	)
	return CompleteJSON[ValueDiagnosisOutput](ctx, cl, sysPrompt, userPrompt, 2)
}
