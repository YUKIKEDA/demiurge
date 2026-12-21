package github

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// @relation(SPEC-021)
// @relation(SPEC-022)

const (
	MockDefaultOwner = "demo-org"
	MockDefaultRepo  = "demiurge"
)

// MockWorkspaceClient is a stateful in-memory implementation of WorkspaceAPI
// for offline verification and interactive testing of GitHub Issues, Projects v2,
// Milestones, and Releases without requiring a live GitHub token.
type MockWorkspaceClient struct {
	mu              sync.RWMutex
	nextIssueNumber int
	nextMilestoneNo int
	nextReleaseID   int64
	nextProjectItem int

	issues     []IssueInfo
	milestones []MilestoneInfo
	releases   []ReleaseInfo
	projects   []ProjectV2Info
}

// NewMockWorkspaceClient creates a pre-seeded stateful GitHub workspace mock.
func NewMockWorkspaceClient() *MockWorkspaceClient {
	m := &MockWorkspaceClient{}
	m.Reset()
	return m
}

// Reset restores the mock workspace to its initial realistic seed data.
func (m *MockWorkspaceClient) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UTC().Truncate(time.Second)
	dueV05 := time.Date(now.Year(), 12, 31, 0, 0, 0, 0, time.UTC)
	if dueV05.Before(now) {
		dueV05 = dueV05.AddDate(1, 0, 0)
	}
	publishedAt := now.Add(-7 * 24 * time.Hour)

	m.nextIssueNumber = 107
	m.nextMilestoneNo = 3
	m.nextReleaseID = 5003
	m.nextProjectItem = 10

	m.milestones = []MilestoneInfo{
		{
			Number:       1,
			Title:        "v0.5.0 リリース（計画線先行）",
			Description:  "GitHub Issues / Projects v2 統合・リリース計画・表記統一を含む次期マイナーリリース",
			State:        "open",
			DueOn:        &dueV05,
			PlanningMode: "time_boxed",
			HTMLURL:      fmt.Sprintf("https://github.com/%s/%s/milestone/1", MockDefaultOwner, MockDefaultRepo),
			UpdatedAt:    now.Add(-2 * time.Hour),
		},
		{
			Number:       2,
			Title:        "品質保証・AI連携強化（機能先行）",
			Description:  "期日を固定せず、対象機能の品質検証 PASS を満たした時点でリリースする機能先行マイルストーン",
			State:        "open",
			DueOn:        nil,
			PlanningMode: "scope_boxed",
			HTMLURL:      fmt.Sprintf("https://github.com/%s/%s/milestone/2", MockDefaultOwner, MockDefaultRepo),
			UpdatedAt:    now.Add(-6 * time.Hour),
		},
	}

	ms1Ref := &MilestoneRef{Number: 1, Title: m.milestones[0].Title, State: "open", DueOn: &dueV05}
	ms2Ref := &MilestoneRef{Number: 2, Title: m.milestones[1].Title, State: "open"}

	m.issues = []IssueInfo{
		{
			Number:      101,
			NodeID:      "I_mock_101",
			Title:       "[SPEC-021] GitHub Issues CRUD と Projects v2 ステータス連動の実装",
			Body:        "関連仕様: SPEC-021\n\nタスク・リリース画面から GitHub Issues の閲覧・作成・更新・クローズおよび Projects v2 ステータス変更を行えるようにする。",
			State:       "closed",
			StateReason: "completed",
			HTMLURL:     fmt.Sprintf("https://github.com/%s/%s/issues/101", MockDefaultOwner, MockDefaultRepo),
			Labels:      []string{"ops", "github"},
			Assignees:   []string{"yukikeda"},
			Milestone:   ms1Ref,
			Comments:    3,
			CreatedAt:   now.Add(-72 * time.Hour),
			UpdatedAt:   now.Add(-4 * time.Hour),
			LinkedKeys:  []string{"SPEC-021"},
		},
		{
			Number:      102,
			NodeID:      "I_mock_102",
			Title:       "[SPEC-022] Milestones 計画線/機能先行と Draft Release 自動生成",
			Body:        "関連仕様: SPEC-022\n\nIssue 消化率と仕様検証 PASS 率の2指標を可視化し、検証済仕様から Draft Release を生成する。",
			State:       "closed",
			StateReason: "completed",
			HTMLURL:     fmt.Sprintf("https://github.com/%s/%s/issues/102", MockDefaultOwner, MockDefaultRepo),
			Labels:      []string{"release"},
			Assignees:   []string{"yukikeda"},
			Milestone:   ms1Ref,
			Comments:    2,
			CreatedAt:   now.Add(-60 * time.Hour),
			UpdatedAt:   now.Add(-3 * time.Hour),
			LinkedKeys:  []string{"SPEC-022"},
		},
		{
			Number:     103,
			NodeID:     "I_mock_103",
			Title:      "[SPEC-020] 全画面の仕様属性・実装証跡・テスト保証の表記統一",
			Body:       "関連仕様: SPEC-020\n\n仕様一覧・関連マトリクス・6層グラフインスペクタの属性表示と証跡コンポーネントを統一する。",
			State:      "open",
			HTMLURL:    fmt.Sprintf("https://github.com/%s/%s/issues/103", MockDefaultOwner, MockDefaultRepo),
			Labels:     []string{"enhancement"},
			Assignees:  []string{"yukikeda"},
			Milestone:  ms1Ref,
			Comments:   1,
			CreatedAt:  now.Add(-24 * time.Hour),
			UpdatedAt:  now.Add(-1 * time.Hour),
			LinkedKeys: []string{"SPEC-020"},
		},
		{
			Number:     104,
			NodeID:     "I_mock_104",
			Title:      "[SPEC-015] 関連マトリクス検証詳細ドロワーと CI Check Runs の統合表示",
			Body:       "関連仕様: SPEC-015\n\nGitHub PR の Check Runs とローカルテスト保証をドロワー内で一貫表示する。",
			State:      "open",
			HTMLURL:    fmt.Sprintf("https://github.com/%s/%s/issues/104", MockDefaultOwner, MockDefaultRepo),
			Labels:     []string{"enhancement", "qa"},
			Assignees:  []string{"qa-lead"},
			Milestone:  ms1Ref,
			Comments:   4,
			CreatedAt:  now.Add(-36 * time.Hour),
			UpdatedAt:  now.Add(-2 * time.Hour),
			LinkedKeys: []string{"SPEC-015"},
		},
		{
			Number:     105,
			NodeID:     "I_mock_105",
			Title:      "[SPEC-018] AI アシスタントのコンテキスト引き継ぎ精度向上",
			Body:       "関連仕様: SPEC-018\n\n選択中仕様の受け入れ条件とテスト証跡を AI チャット文脈に自動付与する。",
			State:      "open",
			HTMLURL:    fmt.Sprintf("https://github.com/%s/%s/issues/105", MockDefaultOwner, MockDefaultRepo),
			Labels:     []string{"ai-context"},
			Assignees:  []string{"yukikeda"},
			Milestone:  ms2Ref,
			Comments:   0,
			CreatedAt:  now.Add(-18 * time.Hour),
			UpdatedAt:  now.Add(-5 * time.Hour),
			LinkedKeys: []string{"SPEC-018"},
		},
		{
			Number:     106,
			NodeID:     "I_mock_106",
			Title:      "[STORY-001] 6層品質保証グラフのフィルタ操作性改善",
			Body:       "関連仕様: STORY-001\n\n機能領域チップ選択時のフォーカス移動とハイライト視認性をさらに磨く。",
			State:      "open",
			HTMLURL:    fmt.Sprintf("https://github.com/%s/%s/issues/106", MockDefaultOwner, MockDefaultRepo),
			Labels:     []string{"ux"},
			Assignees:  []string{},
			Milestone:  ms2Ref,
			Comments:   0,
			CreatedAt:  now.Add(-10 * time.Hour),
			UpdatedAt:  now.Add(-1 * time.Hour),
			LinkedKeys: []string{"STORY-001"},
		},
	}

	m.projects = []ProjectV2Info{
		{
			ID:            "PVT_mock_1",
			Number:        1,
			Title:         "Demiurge 開発ボード",
			URL:           fmt.Sprintf("https://github.com/orgs/%s/projects/1", MockDefaultOwner),
			StatusFieldID: "PVTSSF_mock_status",
			StatusOptions: []ProjectStatusOption{
				{ID: "opt_todo", Name: "Todo"},
				{ID: "opt_inprog", Name: "In Progress"},
				{ID: "opt_review", Name: "In Review"},
				{ID: "opt_done", Name: "Done"},
			},
			Items: []ProjectV2Item{
				{ItemID: "PVTI_mock_1", ContentType: "Issue", IssueNumber: 101, Title: m.issues[0].Title, State: "CLOSED", URL: m.issues[0].HTMLURL, StatusID: "opt_done", StatusName: "Done", RepoOwner: MockDefaultOwner, RepoName: MockDefaultRepo},
				{ItemID: "PVTI_mock_2", ContentType: "Issue", IssueNumber: 102, Title: m.issues[1].Title, State: "CLOSED", URL: m.issues[1].HTMLURL, StatusID: "opt_done", StatusName: "Done", RepoOwner: MockDefaultOwner, RepoName: MockDefaultRepo},
				{ItemID: "PVTI_mock_3", ContentType: "Issue", IssueNumber: 103, Title: m.issues[2].Title, State: "OPEN", URL: m.issues[2].HTMLURL, StatusID: "opt_review", StatusName: "In Review", RepoOwner: MockDefaultOwner, RepoName: MockDefaultRepo},
				{ItemID: "PVTI_mock_4", ContentType: "Issue", IssueNumber: 104, Title: m.issues[3].Title, State: "OPEN", URL: m.issues[3].HTMLURL, StatusID: "opt_inprog", StatusName: "In Progress", RepoOwner: MockDefaultOwner, RepoName: MockDefaultRepo},
				{ItemID: "PVTI_mock_5", ContentType: "Issue", IssueNumber: 105, Title: m.issues[4].Title, State: "OPEN", URL: m.issues[4].HTMLURL, StatusID: "opt_todo", StatusName: "Todo", RepoOwner: MockDefaultOwner, RepoName: MockDefaultRepo},
			},
		},
	}

	m.releases = []ReleaseInfo{
		{
			ID:         5002,
			TagName:    "v0.5.0-rc.1",
			Name:       "v0.5.0-rc.1 (Draft)",
			Body:       "## リリース候補ドラフト\n\n- SPEC-021: GitHub Issues / Projects v2 統合\n- SPEC-022: リリース計画・品質準備率可視化",
			Draft:      true,
			Prerelease: true,
			HTMLURL:    fmt.Sprintf("https://github.com/%s/%s/releases/tag/v0.5.0-rc.1", MockDefaultOwner, MockDefaultRepo),
			CreatedAt:  now.Add(-3 * time.Hour),
		},
		{
			ID:          5001,
			TagName:     "v0.4.0",
			Name:        "v0.4.0 — 6層品質保証グラフ & 商用基盤",
			Body:        "## 主な変更点\n\n- ハイブリッド6層品質保証モデル (STORY-001)\n- 2層 AI 認証と全画面常駐 AI チャット (SPEC-018)",
			Draft:       false,
			Prerelease:  false,
			HTMLURL:     fmt.Sprintf("https://github.com/%s/%s/releases/tag/v0.4.0", MockDefaultOwner, MockDefaultRepo),
			CreatedAt:   publishedAt,
			PublishedAt: &publishedAt,
		},
	}
}

func (m *MockWorkspaceClient) findMilestoneRefLocked(num int) *MilestoneRef {
	for i := range m.milestones {
		if m.milestones[i].Number == num {
			ms := m.milestones[i]
			return &MilestoneRef{
				Number: ms.Number,
				Title:  ms.Title,
				State:  ms.State,
				DueOn:  ms.DueOn,
			}
		}
	}
	return nil
}

func cloneIssue(in IssueInfo) IssueInfo {
	out := in
	if in.Labels != nil {
		out.Labels = append([]string{}, in.Labels...)
	} else {
		out.Labels = []string{}
	}
	if in.Assignees != nil {
		out.Assignees = append([]string{}, in.Assignees...)
	} else {
		out.Assignees = []string{}
	}
	if in.LinkedKeys != nil {
		out.LinkedKeys = append([]string{}, in.LinkedKeys...)
	} else {
		out.LinkedKeys = []string{}
	}
	if in.Milestone != nil {
		ref := *in.Milestone
		out.Milestone = &ref
	}
	return out
}

func (m *MockWorkspaceClient) ListIssues(_ context.Context, _, _, state, milestone string) ([]IssueInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	wantState := strings.ToLower(strings.TrimSpace(state))
	if wantState == "" {
		wantState = "all"
	}
	wantMS := strings.TrimSpace(milestone)

	out := make([]IssueInfo, 0, len(m.issues))
	for _, iss := range m.issues {
		if wantState != "all" && strings.ToLower(iss.State) != wantState {
			continue
		}
		if wantMS != "" && wantMS != "*" {
			if wantMS == "none" {
				if iss.Milestone != nil {
					continue
				}
			} else if n, err := strconv.Atoi(wantMS); err == nil {
				if iss.Milestone == nil || iss.Milestone.Number != n {
					continue
				}
			}
		}
		out = append(out, cloneIssue(iss))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out, nil
}

func (m *MockWorkspaceClient) CreateIssueFull(_ context.Context, owner, repo string, in IssueCreateInput) (IssueInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(in.Title) == "" {
		return IssueInfo{}, fmt.Errorf("title is required")
	}
	if owner == "" {
		owner = MockDefaultOwner
	}
	if repo == "" {
		repo = MockDefaultRepo
	}
	num := m.nextIssueNumber
	m.nextIssueNumber++
	now := time.Now().UTC().Truncate(time.Second)

	var msRef *MilestoneRef
	if in.Milestone != nil && *in.Milestone > 0 {
		msRef = m.findMilestoneRefLocked(*in.Milestone)
	}
	labels := append([]string{}, in.Labels...)
	if labels == nil {
		labels = []string{}
	}
	assignees := append([]string{}, in.Assignees...)
	if assignees == nil {
		assignees = []string{}
	}

	iss := IssueInfo{
		Number:     num,
		NodeID:     fmt.Sprintf("I_mock_%d", num),
		Title:      strings.TrimSpace(in.Title),
		Body:       in.Body,
		State:      "open",
		HTMLURL:    fmt.Sprintf("https://github.com/%s/%s/issues/%d", owner, repo, num),
		Labels:     labels,
		Assignees:  assignees,
		Milestone:  msRef,
		Comments:   0,
		CreatedAt:  now,
		UpdatedAt:  now,
		LinkedKeys: ExtractSpecKeys(in.Title, in.Body),
	}
	m.issues = append(m.issues, iss)
	return cloneIssue(iss), nil
}

func (m *MockWorkspaceClient) UpdateIssue(_ context.Context, _, _ string, number int, in IssueUpdateInput) (IssueInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.issues {
		if m.issues[i].Number != number {
			continue
		}
		iss := &m.issues[i]
		if in.Title != nil {
			iss.Title = strings.TrimSpace(*in.Title)
		}
		if in.Body != nil {
			iss.Body = *in.Body
		}
		if in.State != nil {
			iss.State = strings.ToLower(strings.TrimSpace(*in.State))
		}
		if in.StateReason != nil {
			iss.StateReason = strings.TrimSpace(*in.StateReason)
		}
		if in.HasLabels {
			iss.Labels = append([]string{}, in.Labels...)
		}
		if in.HasAssignees {
			iss.Assignees = append([]string{}, in.Assignees...)
		}
		if in.ClearMilestone {
			iss.Milestone = nil
		} else if in.Milestone != nil && *in.Milestone > 0 {
			iss.Milestone = m.findMilestoneRefLocked(*in.Milestone)
		}
		iss.LinkedKeys = ExtractSpecKeys(iss.Title, iss.Body)
		iss.UpdatedAt = time.Now().UTC().Truncate(time.Second)

		// Keep project item state/title in sync
		for p := range m.projects {
			for j := range m.projects[p].Items {
				if m.projects[p].Items[j].IssueNumber == number {
					m.projects[p].Items[j].Title = iss.Title
					m.projects[p].Items[j].State = strings.ToUpper(iss.State)
				}
			}
		}
		return cloneIssue(*iss), nil
	}
	return IssueInfo{}, fmt.Errorf("mock issue #%d not found", number)
}

func (m *MockWorkspaceClient) ListMilestones(_ context.Context, _, _, state string) ([]MilestoneInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	wantState := strings.ToLower(strings.TrimSpace(state))
	if wantState == "" {
		wantState = "all"
	}

	openCounts := map[int]int{}
	closedCounts := map[int]int{}
	for _, iss := range m.issues {
		if iss.Milestone == nil {
			continue
		}
		if iss.State == "closed" {
			closedCounts[iss.Milestone.Number]++
		} else {
			openCounts[iss.Milestone.Number]++
		}
	}

	out := make([]MilestoneInfo, 0, len(m.milestones))
	for _, ms := range m.milestones {
		if wantState != "all" && strings.ToLower(ms.State) != wantState {
			continue
		}
		cp := ms
		cp.OpenIssues = openCounts[ms.Number]
		cp.ClosedIssues = closedCounts[ms.Number]
		out = append(out, cp)
	}
	return out, nil
}

func parseMockDueOn(raw *string) *time.Time {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	s := strings.TrimSpace(*raw)
	if len(s) == 10 {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		u := t.UTC()
		return &u
	}
	return nil
}

func (m *MockWorkspaceClient) CreateMilestone(_ context.Context, owner, repo string, in MilestoneInput) (MilestoneInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(in.Title) == "" {
		return MilestoneInfo{}, fmt.Errorf("milestone title is required")
	}
	if owner == "" {
		owner = MockDefaultOwner
	}
	if repo == "" {
		repo = MockDefaultRepo
	}
	num := m.nextMilestoneNo
	m.nextMilestoneNo++
	due := parseMockDueOn(in.DueOn)
	mode := "scope_boxed"
	if due != nil {
		mode = "time_boxed"
	}
	st := strings.TrimSpace(in.State)
	if st == "" {
		st = "open"
	}
	ms := MilestoneInfo{
		Number:       num,
		Title:        strings.TrimSpace(in.Title),
		Description:  in.Description,
		State:        st,
		DueOn:        due,
		PlanningMode: mode,
		HTMLURL:      fmt.Sprintf("https://github.com/%s/%s/milestone/%d", owner, repo, num),
		UpdatedAt:    time.Now().UTC().Truncate(time.Second),
	}
	m.milestones = append(m.milestones, ms)
	return ms, nil
}

func (m *MockWorkspaceClient) UpdateMilestone(_ context.Context, _, _ string, number int, in MilestoneInput) (MilestoneInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.milestones {
		if m.milestones[i].Number != number {
			continue
		}
		ms := &m.milestones[i]
		if strings.TrimSpace(in.Title) != "" {
			ms.Title = strings.TrimSpace(in.Title)
		}
		if in.Description != "" {
			ms.Description = in.Description
		}
		if strings.TrimSpace(in.State) != "" {
			ms.State = strings.TrimSpace(in.State)
		}
		if in.ClearDueOn {
			ms.DueOn = nil
			ms.PlanningMode = "scope_boxed"
		} else if in.DueOn != nil {
			ms.DueOn = parseMockDueOn(in.DueOn)
			if ms.DueOn != nil {
				ms.PlanningMode = "time_boxed"
			} else {
				ms.PlanningMode = "scope_boxed"
			}
		}
		ms.UpdatedAt = time.Now().UTC().Truncate(time.Second)

		// Sync milestone references on issues
		for j := range m.issues {
			if m.issues[j].Milestone != nil && m.issues[j].Milestone.Number == number {
				m.issues[j].Milestone.Title = ms.Title
				m.issues[j].Milestone.State = ms.State
				m.issues[j].Milestone.DueOn = ms.DueOn
			}
		}
		return *ms, nil
	}
	return MilestoneInfo{}, fmt.Errorf("mock milestone #%d not found", number)
}

func (m *MockWorkspaceClient) DeleteMilestone(_ context.Context, _, _ string, number int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i := range m.milestones {
		if m.milestones[i].Number == number {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("mock milestone #%d not found", number)
	}
	m.milestones = append(m.milestones[:idx], m.milestones[idx+1:]...)
	for j := range m.issues {
		if m.issues[j].Milestone != nil && m.issues[j].Milestone.Number == number {
			m.issues[j].Milestone = nil
		}
	}
	return nil
}

func (m *MockWorkspaceClient) ListReleases(_ context.Context, _, _ string) ([]ReleaseInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]ReleaseInfo, len(m.releases))
	copy(out, m.releases)
	return out, nil
}

func (m *MockWorkspaceClient) CreateRelease(_ context.Context, owner, repo string, in ReleaseCreateInput) (ReleaseInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(in.TagName) == "" {
		return ReleaseInfo{}, fmt.Errorf("tag_name is required")
	}
	if owner == "" {
		owner = MockDefaultOwner
	}
	if repo == "" {
		repo = MockDefaultRepo
	}
	now := time.Now().UTC().Truncate(time.Second)
	id := m.nextReleaseID
	m.nextReleaseID++
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = strings.TrimSpace(in.TagName)
	}
	var pub *time.Time
	if !in.Draft {
		pub = &now
	}
	rel := ReleaseInfo{
		ID:          id,
		TagName:     strings.TrimSpace(in.TagName),
		Name:        name,
		Body:        in.Body,
		Draft:       in.Draft,
		Prerelease:  in.Prerelease,
		HTMLURL:     fmt.Sprintf("https://github.com/%s/%s/releases/tag/%s", owner, repo, strings.TrimSpace(in.TagName)),
		CreatedAt:   now,
		PublishedAt: pub,
	}
	m.releases = append([]ReleaseInfo{rel}, m.releases...)
	return rel, nil
}

func (m *MockWorkspaceClient) ListProjectsV2(_ context.Context, _, _ string) ([]ProjectV2Info, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]ProjectV2Info, len(m.projects))
	for i, p := range m.projects {
		cp := p
		cp.StatusOptions = append([]ProjectStatusOption{}, p.StatusOptions...)
		cp.Items = append([]ProjectV2Item{}, p.Items...)
		out[i] = cp
	}
	return out, nil
}

func (m *MockWorkspaceClient) AddIssueToProjectV2(_ context.Context, projectID, contentNodeID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var targetIssue *IssueInfo
	for i := range m.issues {
		if m.issues[i].NodeID == contentNodeID {
			targetIssue = &m.issues[i]
			break
		}
	}
	if targetIssue == nil {
		return "", fmt.Errorf("mock issue node %s not found", contentNodeID)
	}
	for i := range m.projects {
		if m.projects[i].ID != projectID {
			continue
		}
		for _, it := range m.projects[i].Items {
			if it.IssueNumber == targetIssue.Number {
				return it.ItemID, nil
			}
		}
		itemID := fmt.Sprintf("PVTI_mock_%d", m.nextProjectItem)
		m.nextProjectItem++
		firstOpt := ProjectStatusOption{ID: "opt_todo", Name: "Todo"}
		if len(m.projects[i].StatusOptions) > 0 {
			firstOpt = m.projects[i].StatusOptions[0]
		}
		m.projects[i].Items = append(m.projects[i].Items, ProjectV2Item{
			ItemID:      itemID,
			ContentType: "Issue",
			IssueNumber: targetIssue.Number,
			Title:       targetIssue.Title,
			State:       strings.ToUpper(targetIssue.State),
			URL:         targetIssue.HTMLURL,
			StatusID:    firstOpt.ID,
			StatusName:  firstOpt.Name,
			RepoOwner:   MockDefaultOwner,
			RepoName:    MockDefaultRepo,
		})
		return itemID, nil
	}
	return "", fmt.Errorf("mock project %s not found", projectID)
}

func (m *MockWorkspaceClient) UpdateProjectV2ItemStatus(_ context.Context, projectID, itemID, _, optionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.projects {
		if m.projects[i].ID != projectID {
			continue
		}
		optName := optionID
		for _, o := range m.projects[i].StatusOptions {
			if o.ID == optionID {
				optName = o.Name
				break
			}
		}
		for j := range m.projects[i].Items {
			if m.projects[i].Items[j].ItemID == itemID {
				m.projects[i].Items[j].StatusID = optionID
				m.projects[i].Items[j].StatusName = optName
				return nil
			}
		}
		return fmt.Errorf("mock project item %s not found", itemID)
	}
	return fmt.Errorf("mock project %s not found", projectID)
}

func (m *MockWorkspaceClient) DeleteProjectV2Item(_ context.Context, projectID, itemID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.projects {
		if m.projects[i].ID != projectID {
			continue
		}
		for j := range m.projects[i].Items {
			if m.projects[i].Items[j].ItemID == itemID {
				m.projects[i].Items = append(m.projects[i].Items[:j], m.projects[i].Items[j+1:]...)
				return nil
			}
		}
		return fmt.Errorf("mock project item %s not found", itemID)
	}
	return fmt.Errorf("mock project %s not found", projectID)
}
