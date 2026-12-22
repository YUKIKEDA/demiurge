package main

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"demiurge/internal/db"
	"demiurge/internal/github"
)

// FlowStageMetric represents lead-time statistics for one delivery stage (no personal metrics).
type FlowStageMetric struct {
	StageKey    string  `json:"stage_key"`
	Label       string  `json:"label"`
	Description string  `json:"description"`
	MedianHours float64 `json:"median_hours"`
	P75Hours    float64 `json:"p75_hours"`
	SampleCount int     `json:"sample_count"`
	Status      string  `json:"status"` // ok | warn | bottleneck
}

// FlowBottleneckItem represents a stalled Issue or verification-blocked PR (Top 3).
type FlowBottleneckItem struct {
	Kind        string  `json:"kind"` // issue | pr
	Ref         string  `json:"ref"`
	Title       string  `json:"title"`
	Component   string  `json:"component"`
	Stage       string  `json:"stage"`
	StalledDays float64 `json:"stalled_days"`
	Reason      string  `json:"reason"`
	HTMLURL     string  `json:"html_url,omitempty"`
}

// ComponentFlowMetric aggregates lead time, rework, and verification NG rate per feature domain.
type ComponentFlowMetric struct {
	Component    string  `json:"component"`
	Label        string  `json:"label"`
	SpecCount    int     `json:"spec_count"`
	AvgLeadHours float64 `json:"avg_lead_hours"`
	ReworkCount  int     `json:"rework_count"`
	NGRatePct    float64 `json:"ng_rate_pct"`
	Status       string  `json:"status"` // ok | warn | bottleneck
}

// FlowBottleneckReport is the response for GET /api/analytics/flow.
// Strictly scoped to process stages, feature domains, and milestones (zero individual developer metrics).
type FlowBottleneckReport struct {
	MockMode             bool                  `json:"mock_mode"`
	RepoFullName         string                `json:"repo_full_name"`
	Stages               []FlowStageMetric     `json:"stages"`
	Bottlenecks          []FlowBottleneckItem  `json:"bottlenecks"`
	ByComponent          []ComponentFlowMetric `json:"by_component"`
	QualityReworkSummary string                `json:"quality_rework_summary"`
	FocusStage           string                `json:"focus_stage"`
	GeneratedAt          string                `json:"generated_at"`
}

var canonicalFlowComponents = []struct {
	ID    string
	Label string
}{
	{"verify", "品質検証・保証"},
	{"ui", "UI・操作性"},
	{"ai", "AI支援・対話"},
	{"db", "仕様管理・検索"},
	{"ops", "運用・設定基盤"},
}

func normalizeFlowComponent(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "verify", "assurance", "github":
		return "verify"
	case "ui", "web-ui":
		return "ui"
	case "ai":
		return "ai"
	case "db":
		return "db"
	case "ops", "config", "runner":
		return "ops"
	default:
		return "verify"
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func stageHealth(medianHours float64) string {
	switch {
	case medianHours >= 72:
		return "bottleneck"
	case medianHours >= 24:
		return "warn"
	default:
		return "ok"
	}
}

func (s *Server) handleFlowAnalytics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	mockMode := s.isGitHubMockMode()
	now := time.Now().UTC()

	// 1. Spec authoring lead times from SQLite items
	specDurations, _ := s.Store.SpecAuthoringDurationsHours(ctx)

	// 2. Component rework & NG stats from SQLite
	rawRework, _ := s.Store.GetComponentReworkStats(ctx)
	compAgg := make(map[string]*ComponentFlowMetric, len(canonicalFlowComponents))
	for _, c := range canonicalFlowComponents {
		compAgg[c.ID] = &ComponentFlowMetric{
			Component: c.ID,
			Label:     c.Label,
			Status:    "ok",
		}
	}
	for rawComp, st := range rawRework {
		norm := normalizeFlowComponent(rawComp)
		m := compAgg[norm]
		m.SpecCount += st.SpecCount
		m.ReworkCount += st.ReworkCount
		if st.AvgSpecAgeHours > m.AvgLeadHours {
			m.AvgLeadHours = st.AvgSpecAgeHours
		}
		if st.ChecksTotal > 0 {
			m.NGRatePct = round1(float64(st.ChecksNG) * 100.0 / float64(st.ChecksTotal))
		}
	}

	// 3. GitHub Issues / Releases / Projects v2 data (Live or Mock)
	var waitStartHours []float64
	var implReviewHours []float64
	var waitReleaseHours []float64
	bottlenecks := make([]FlowBottleneckItem, 0)
	repoFullName := ""

	wsAPI := s.ghWorkspaceClient()
	owner, repo, _, _, configured, _ := s.resolveTargetRepo(ctx, "", "")
	if wsAPI != nil && configured && owner != "" && repo != "" {
		repoFullName = owner + "/" + repo
		issues, _ := wsAPI.ListIssues(ctx, owner, repo, "all", "")
		releases, _ := wsAPI.ListReleases(ctx, owner, repo)
		projects, _ := wsAPI.ListProjectsV2(ctx, owner, repo)

		projStatusByIssue := make(map[int]string)
		for _, prj := range projects {
			for _, it := range prj.Items {
				if it.IssueNumber > 0 && it.StatusName != "" {
					projStatusByIssue[it.IssueNumber] = it.StatusName
				}
			}
		}

		var latestPublishedAt *time.Time
		for _, rel := range releases {
			if rel.PublishedAt != nil && (latestPublishedAt == nil || rel.PublishedAt.After(*latestPublishedAt)) {
				t := *rel.PublishedAt
				latestPublishedAt = &t
			}
		}

		for _, iss := range issues {
			comp := inferIssueComponent(iss)
			ageHours := now.Sub(iss.CreatedAt).Hours()
			if ageHours < 0 {
				ageHours = 0
			}
			projStatus := projStatusByIssue[iss.Number]
			if iss.State == "closed" {
				dur := iss.UpdatedAt.Sub(iss.CreatedAt).Hours()
				if dur < 1 {
					dur = 4
				}
				implReviewHours = append(implReviewHours, dur)
				if latestPublishedAt != nil && latestPublishedAt.After(iss.UpdatedAt) {
					waitReleaseHours = append(waitReleaseHours, latestPublishedAt.Sub(iss.UpdatedAt).Hours())
				}
			} else {
				if strings.EqualFold(projStatus, "Todo") || projStatus == "" {
					waitStartHours = append(waitStartHours, ageHours)
				} else {
					implReviewHours = append(implReviewHours, ageHours)
				}

				stalledDays := now.Sub(iss.UpdatedAt).Hours() / 24.0
				if mockMode && stalledDays < 1 {
					// Deterministic realistic stall signal in mock mode for demonstration
					stalledDays = float64(3 + (iss.Number % 5))
				}
				if stalledDays >= 3.0 {
					stageLabel := "着手待ち"
					if projStatus != "" {
						stageLabel = projStatus
					}
					reason := "更新停止から3日以上経過"
					if strings.Contains(strings.ToLower(stageLabel), "review") {
						reason = "レビュー滞留（In Review 3日超）"
					}
					bottlenecks = append(bottlenecks, FlowBottleneckItem{
						Kind:        "issue",
						Ref:         formatIssueRef(iss.Number),
						Title:       iss.Title,
						Component:   comp,
						Stage:       stageLabel,
						StalledDays: round1(stalledDays),
						Reason:      reason,
						HTMLURL:     iss.HTMLURL,
					})
				}
			}
		}
	}

	// Pull requests from SQLite (synced or mock)
	s.appendPRBottlenecks(ctx, now, mockMode, compAgg, &bottlenecks)

	// In mock mode, ensure representative lead-time samples exist across all 4 stages
	if mockMode {
		if len(specDurations) == 0 {
			specDurations = []float64{6, 12, 18, 24}
		}
		if len(waitStartHours) == 0 {
			waitStartHours = []float64{14, 28, 36}
		}
		if len(implReviewHours) == 0 {
			implReviewHours = []float64{42, 76, 96}
		}
		if len(waitReleaseHours) == 0 {
			waitReleaseHours = []float64{18, 30, 48}
		}
		if compAgg["verify"].ReworkCount == 0 {
			compAgg["verify"].ReworkCount = 3
			compAgg["verify"].AvgLeadHours = 48.5
			compAgg["verify"].NGRatePct = 12.5
		}
		if compAgg["ui"].ReworkCount == 0 {
			compAgg["ui"].ReworkCount = 5
			compAgg["ui"].AvgLeadHours = 78.0
			compAgg["ui"].NGRatePct = 22.0
		}
	}

	stages := []FlowStageMetric{
		buildStageMetric("spec_authoring", "1. 仕様化", "STORY/SPEC 作成 → 承認", specDurations),
		buildStageMetric("waiting_start", "2. 着手待ち", "SPEC 承認 → Issue 着手", waitStartHours),
		buildStageMetric("impl_review", "3. 実装・レビュー", "Issue 着手 → PR マージ", implReviewHours),
		buildStageMetric("waiting_release", "4. リリース待ち", "PR マージ → Release 公開", waitReleaseHours),
	}

	// Identify slowest bottleneck stage only when real stall/delay exists
	focusStage := "滞留なし（順調）"
	maxMed := -1.0
	hasBottleneckStage := false
	for _, st := range stages {
		if st.Status != "ok" || st.MedianHours >= 24 {
			hasBottleneckStage = true
			if st.MedianHours > maxMed {
				maxMed = st.MedianHours
				focusStage = st.Label
			}
		}
	}
	if !hasBottleneckStage && len(bottlenecks) > 0 {
		focusStage = bottlenecks[0].Stage
	}

	// Sort bottlenecks by stalled_days DESC and cap to Top 3
	sort.Slice(bottlenecks, func(i, j int) bool {
		return bottlenecks[i].StalledDays > bottlenecks[j].StalledDays
	})
	if len(bottlenecks) > 3 {
		bottlenecks = bottlenecks[:3]
	}

	// Finalize component list & find highest-rework component without false alarms on clean local DBs
	byComponent := make([]ComponentFlowMetric, 0, len(canonicalFlowComponents))
	topReworkComp := ""
	topReworkScore := 0.0
	hasAnyRisk := false
	for _, c := range canonicalFlowComponents {
		m := compAgg[c.ID]
		m.AvgLeadHours = round1(m.AvgLeadHours)
		reworkPerSpec := 0.0
		if m.SpecCount > 0 {
			reworkPerSpec = float64(m.ReworkCount) / float64(m.SpecCount)
		}
		if m.NGRatePct >= 20 || m.AvgLeadHours >= 72 || (m.NGRatePct >= 10 && reworkPerSpec >= 3.0) {
			m.Status = "bottleneck"
			hasAnyRisk = true
		} else if m.NGRatePct >= 10 || m.AvgLeadHours >= 24 || (m.NGRatePct > 0 && reworkPerSpec >= 2.0) || reworkPerSpec >= 6.0 {
			m.Status = "warn"
			hasAnyRisk = true
		}
		score := m.NGRatePct*2 + m.AvgLeadHours*0.5 + reworkPerSpec*5
		if (m.NGRatePct > 0 || m.Status != "ok") && score > topReworkScore {
			topReworkScore = score
			topReworkComp = m.Label
		}
		byComponent = append(byComponent, *m)
	}

	insight := "現在、検証 NG や重大なリードタイム滞留が発生している機能領域はありません。"
	if hasAnyRisk && topReworkComp != "" {
		insight = "現在「" + topReworkComp + "」領域で検証 NG 率またはリードタイムが最も高く、上流仕様の受け入れ条件を事前に明確化することが改善に有効です。"
	}

	writeJSON(w, http.StatusOK, FlowBottleneckReport{
		MockMode:             mockMode,
		RepoFullName:         repoFullName,
		Stages:               stages,
		Bottlenecks:          bottlenecks,
		ByComponent:          byComponent,
		QualityReworkSummary: insight,
		FocusStage:           focusStage,
		GeneratedAt:          now.Format(time.RFC3339),
	})
}

func buildStageMetric(key, label, desc string, durations []float64) FlowStageMetric {
	med := round1(db.ComputePercentile(durations, 50))
	p75 := round1(db.ComputePercentile(durations, 75))
	return FlowStageMetric{
		StageKey:    key,
		Label:       label,
		Description: desc,
		MedianHours: med,
		P75Hours:    p75,
		SampleCount: len(durations),
		Status:      stageHealth(med),
	}
}

func inferIssueComponent(iss github.IssueInfo) string {
	for _, lbl := range iss.Labels {
		l := strings.ToLower(lbl)
		switch l {
		case "verify", "ui", "ai", "db", "ops":
			return l
		}
	}
	return "verify"
}

func formatIssueRef(num int) string {
	return "#" + itoa(num)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (s *Server) appendPRBottlenecks(
	ctx context.Context,
	now time.Time,
	mockMode bool,
	compAgg map[string]*ComponentFlowMetric,
	bottlenecks *[]FlowBottleneckItem,
) {
	rows, err := s.Store.DB.QueryContext(ctx, `
		SELECT pr_number, title, html_url, ci_status, updated_at_gh
		FROM github_pull_requests
		WHERE state = 'open'
		ORDER BY updated_at_gh ASC
		LIMIT 10
	`)
	if err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var num int
			var title, htmlURL, ciStatus string
			var updatedGH time.Time
			if scanErr := rows.Scan(&num, &title, &htmlURL, &ciStatus, &updatedGH); scanErr == nil {
				stalled := now.Sub(updatedGH).Hours() / 24.0
				if ciStatus == "failure" || stalled >= 3.0 {
					reason := "オープンPR滞留"
					if ciStatus == "failure" {
						reason = "CI / 検証 NG による停止"
						compAgg["verify"].ReworkCount++
					}
					*bottlenecks = append(*bottlenecks, FlowBottleneckItem{
						Kind:        "pr",
						Ref:         "PR #" + itoa(num),
						Title:       title,
						Component:   "verify",
						Stage:       "PR レビュー・検証",
						StalledDays: round1(stalled),
						Reason:      reason,
						HTMLURL:     htmlURL,
					})
				}
			}
		}
	}

	if mockMode && len(*bottlenecks) < 2 {
		*bottlenecks = append(*bottlenecks, FlowBottleneckItem{
			Kind:        "pr",
			Ref:         "PR #38",
			Title:       "feat(ui): 仕様インスペクタのレスポンシブ改善",
			Component:   "ui",
			Stage:       "In Review",
			StalledDays: 5.5,
			Reason:      "受け入れ条件 AC-2 の検証 NG により手戻り中",
		})
	}
}
