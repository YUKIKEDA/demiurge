<script lang="ts">
  // @relation(SPEC-021)
  // @relation(SPEC-022)
  // @relation(SPEC-017)
  import {
    apiFetch,
    type GitHubMilestone,
    type ReleaseDeferredItem,
    type ReleaseStrategy,
    type StrategyCoverageDiagnostics,
    type GitHubProjectV2,
    type GitHubWorkspaceIssue,
    type GitHubWorkspaceOverview,
    type Item,
    type ReleaseNotesPreview,
  } from '../lib/api';
  import { FEATURE_CATALOG, featureLabel } from '../lib/features';
  import { GLOSSARY } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    onNotify: NotifyFn;
    onOpenSpec?: (key: string) => void;
    onOpenGitHubSetup?: () => void;
    githubMockMode?: boolean;
    onHealthChanged?: () => Promise<void> | void;
    prefillSpecKey?: string;
    onConsumedPrefill?: () => void;
    canManage?: boolean;
    onRequestAdminLogin?: () => void;
  }

  let {
    onNotify,
    onOpenSpec,
    onOpenGitHubSetup,
    githubMockMode = false,
    onHealthChanged,
    prefillSpecKey = '',
    onConsumedPrefill,
    canManage = false,
    onRequestAdminLogin,
  }: Props = $props();

  let subView = $state<'tasks' | 'board' | 'releases'>('tasks');
  let loading = $state(false);
  let togglingMock = $state(false);
  let overview = $state<GitHubWorkspaceOverview | null>(null);
  let demiItems = $state<Item[]>([]);
  let selectedRepoKey = $state('');
  let selectedProjectId = $state('');

  // Task filters
  let keyword = $state('');
  let featureFilter = $state('');
  let milestoneFilter = $state('');
  let stateFilter = $state<'open' | 'closed' | 'all'>('open');
  let projectStatusFilter = $state('');

  // Issue Create/Edit modal (structured multi-select pickers for specs, labels, assignees)
  let showIssueModal = $state(false);
  let editingIssue = $state<GitHubWorkspaceIssue | null>(null);
  let issueTitle = $state('');
  let issueBody = $state('');
  let issueSelectedSpecs = $state<string[]>([]);
  let issueSpecSearch = $state('');
  let issueSpecTypeFilter = $state<'' | 'story' | 'req' | 'spec'>('');
  let issueSpecFeatureFilter = $state('');
  let showSpecDropdown = $state(false);
  let issueMilestone = $state('');
  let issueSelectedLabels = $state<string[]>([]);
  let issueLabelPickerValue = $state('');
  let customLabelInput = $state('');
  let issueSelectedAssignees = $state<string[]>([]);
  let issueAssigneePickerValue = $state('');
  let customAssigneeInput = $state('');
  let issueProjectId = $state('');
  let savingIssue = $state(false);

  // Close Issue confirmation modal
  let closingIssue = $state<GitHubWorkspaceIssue | null>(null);
  let closeReason = $state<'completed' | 'not_planned'>('completed');
  let closingBusy = $state(false);

  // Milestone Create/Edit modal
  let showMilestoneModal = $state(false);
  let editingMilestone = $state<GitHubMilestone | null>(null);
  let msTitle = $state('');
  let msDesc = $state('');
  let msDueOn = $state('');
  let savingMilestone = $state(false);
  let releaseStrategies = $state<Record<number, ReleaseStrategy>>({});
  let coverageDiagnostics = $state<StrategyCoverageDiagnostics | null>(null);
  let showStrategyModal = $state(false);
  let savingStrategy = $state(false);
  let strategyForm = $state({
    milestone_number: 0,
    milestone_title: '',
    strategy_key: '',
    planning_mode: 'time_boxed' as 'time_boxed' | 'scope_boxed',
    planning_rationale: '',
    deferred_items: [] as ReleaseDeferredItem[],
  });

  // Draft Release modal
  let showReleaseModal = $state(false);
  let relTag = $state('');
  let relName = $state('');
  let relMilestone = $state('');
  let relBody = $state('');
  let relDraft = $state(true);
  let relPrerelease = $state(false);
  let generatingNotes = $state(false);
  let savingRelease = $state(false);

  function activeOwnerRepo(): { owner: string; repo: string } | null {
    if (selectedRepoKey && selectedRepoKey.includes('/')) {
      const [owner, repo] = selectedRepoKey.split('/');
      return { owner, repo };
    }
    if (overview?.active_repo) {
      return { owner: overview.active_repo.owner, repo: overview.active_repo.repo };
    }
    return null;
  }

  async function loadAll() {
    loading = true;
    try {
      const target = selectedRepoKey.includes('/') ? selectedRepoKey.split('/') : null;
      const qs = target ? `?owner=${encodeURIComponent(target[0])}&repo=${encodeURIComponent(target[1])}` : '';
      const [ov, items] = await Promise.all([
        apiFetch<GitHubWorkspaceOverview>(`/api/github/workspace/overview${qs}`),
        apiFetch<Item[]>('/api/items').catch(() => [] as Item[]),
      ]);
      overview = ov;
      if (ov.configured) {
        void loadReleaseStrategies(ov.active_repo?.owner, ov.active_repo?.repo);
      } else {
        releaseStrategies = {};
        coverageDiagnostics = null;
      }
      demiItems = items.filter((it) => it.item_type === 'spec' || it.item_type === 'story' || it.item_type === 'req');
      if (!selectedRepoKey && ov.active_repo) {
        selectedRepoKey = `${ov.active_repo.owner}/${ov.active_repo.repo}`;
      }
      if (ov.projects && ov.projects.length > 0) {
        if (!selectedProjectId || !ov.projects.some((pr) => pr.id === selectedProjectId)) {
          selectedProjectId = ov.projects[0].id;
        }
      } else {
        selectedProjectId = '';
        if (subView === 'board') subView = 'tasks';
      }
    } catch (e) {
      onNotify('GitHub ワークスペースの取得に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      loading = false;
    }
  }

  async function setGitHubMock(enabled: boolean, reset = false) {
    togglingMock = true;
    try {
      await apiFetch('/api/github/mock', {
        method: 'POST',
        body: JSON.stringify({ enabled, reset }),
      });
      selectedRepoKey = '';
      await Promise.all([loadAll(), Promise.resolve(onHealthChanged?.())]);
      if (reset) {
        onNotify('GitHub モックデータを初期状態に戻しました', 'success');
      } else if (enabled) {
        onNotify('GitHub モックモードを有効にしました（demo-org/demiurge）', 'success');
      } else {
        onNotify('GitHub モックモードを終了しました', 'success');
      }
    } catch (e) {
      onNotify('モックモード切替に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      togglingMock = false;
    }
  }

  $effect(() => {
    void githubMockMode;
    loadAll();
  });

  $effect(() => {
    if (prefillSpecKey && overview?.configured) {
      if (canManage) {
        openCreateIssueModal(prefillSpecKey);
      }
      onConsumedPrefill?.();
    }
  });

  let primaryProject = $derived<GitHubProjectV2 | null>(
    overview?.projects && overview.projects.length > 0
      ? overview.projects.find((pr) => pr.id === selectedProjectId) || overview.projects[0]
      : null,
  );

  let boardIssues = $derived.by(() => {
    if (!primaryProject) return [] as GitHubWorkspaceIssue[];
    return (overview?.issues || []).filter((iss) => iss.project_item?.project_id === primaryProject.id);
  });

  let unregisteredIssues = $derived.by(() => {
    if (!primaryProject) return [] as GitHubWorkspaceIssue[];
    return (overview?.issues || []).filter((iss) => iss.project_item?.project_id !== primaryProject.id);
  });

  let boardColumns = $derived.by(() => {
    if (!primaryProject) return [] as Array<{ id: string; name: string; issues: GitHubWorkspaceIssue[] }>;
    const cols: Array<{ id: string; name: string; issues: GitHubWorkspaceIssue[] }> = primaryProject.status_options.map(
      (opt) => ({
        id: opt.id,
        name: opt.name,
        issues: boardIssues.filter(
          (iss) => iss.project_item?.status_id === opt.id || iss.project_item?.status_name === opt.name,
        ),
      }),
    );
    const assignedNums = new Set(cols.flatMap((c) => c.issues.map((i) => i.number)));
    const unset = boardIssues.filter((iss) => !assignedNums.has(iss.number));
    if (unset.length > 0) {
      cols.push({ id: '__unset__', name: 'ステータス未設定', issues: unset });
    }
    return cols;
  });

  let filteredIssues = $derived.by(() => {
    const list = overview?.issues || [];
    const kw = keyword.trim().toLowerCase();
    return list.filter((iss) => {
      if (stateFilter !== 'all' && iss.state !== stateFilter) return false;
      if (featureFilter && (iss.feature_component || '') !== featureFilter) return false;
      if (milestoneFilter === '__none__' && iss.milestone) return false;
      if (milestoneFilter && milestoneFilter !== '__none__' && String(iss.milestone?.number || '') !== milestoneFilter) {
        return false;
      }
      if (projectStatusFilter === '__none__') {
        if (iss.project_item && (!primaryProject || iss.project_item.project_id === primaryProject.id)) return false;
      } else if (projectStatusFilter) {
        if (!iss.project_item || (primaryProject && iss.project_item.project_id !== primaryProject.id)) return false;
        if ((iss.project_item.status_name || '') !== projectStatusFilter) return false;
      }
      if (kw) {
        const hay = [
          `#${iss.number}`,
          iss.title,
          iss.body,
          ...(iss.labels || []),
          ...(iss.linked_keys || []),
          featureLabel(iss.feature_component),
        ]
          .join(' ')
          .toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  });

  const DEFAULT_LABEL_SUGGESTIONS = ['enhancement', 'bug', 'documentation', 'priority:high'];

  let availableLabels = $derived.by(() => {
    const set = new Set<string>(DEFAULT_LABEL_SUGGESTIONS);
    for (const f of FEATURE_CATALOG) set.add(f.id);
    for (const iss of overview?.issues || []) {
      for (const lb of iss.labels || []) {
        if (lb.trim()) set.add(lb.trim());
      }
    }
    return Array.from(set)
      .filter((lb) => !issueSelectedLabels.includes(lb))
      .toSorted((a, b) => a.localeCompare(b));
  });

  let availableAssignees = $derived.by(() => {
    const set = new Set<string>();
    for (const iss of overview?.issues || []) {
      for (const u of iss.assignees || []) {
        if (u.trim()) set.add(u.trim());
      }
    }
    if (overview?.mock_mode && set.size === 0) {
      set.add('yukikeda');
      set.add('alice');
      set.add('bob');
    }
    return Array.from(set)
      .filter((u) => !issueSelectedAssignees.includes(u))
      .toSorted((a, b) => a.localeCompare(b));
  });

  const ITEM_TYPE_ORDER: Record<string, number> = { story: 0, req: 1, spec: 2 };
  const ITEM_TYPE_JA: Record<string, string> = { story: 'ストーリー', req: '要件', spec: '仕様' };

  function compareItemKey(a: Item, b: Item): number {
    const ta = ITEM_TYPE_ORDER[a.item_type] ?? 9;
    const tb = ITEM_TYPE_ORDER[b.item_type] ?? 9;
    if (ta !== tb) return ta - tb;
    return a.key.localeCompare(b.key, undefined, { numeric: true });
  }

  let availableSpecs = $derived.by(() =>
    demiItems.filter((it) => !issueSelectedSpecs.includes(it.key)).toSorted(compareItemKey),
  );

  let filteredAvailableSpecs = $derived.by(() => {
    const kw = issueSpecSearch.trim().toLowerCase();
    return availableSpecs.filter((it) => {
      if (issueSpecTypeFilter && it.item_type !== issueSpecTypeFilter) return false;
      if (issueSpecFeatureFilter && it.component !== issueSpecFeatureFilter) return false;
      if (kw) {
        const hay = `${it.key} ${it.title} ${featureLabel(it.component)} ${ITEM_TYPE_JA[it.item_type] || ''}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  });

  function specTitleByKey(key: string): string {
    return demiItems.find((it) => it.key === key)?.title || '';
  }

  function stripAutoSpecHeader(body: string): string {
    return body.replace(/^関連仕様:\s*[^\n]+\n*/m, '').trimStart();
  }

  function composeBodyWithSpecs(body: string, specs: string[]): string {
    const clean = stripAutoSpecHeader(body).trim();
    if (specs.length === 0) return clean;
    const header = `関連仕様: ${specs.join(', ')}`;
    return clean ? `${header}\n\n${clean}` : header;
  }

  function addSpecToIssue(key: string) {
    const k = key.trim();
    if (!k || issueSelectedSpecs.includes(k)) return;
    issueSelectedSpecs = [...issueSelectedSpecs, k];
    issueSpecSearch = '';
    const matched = demiItems.find((it) => it.key === k);
    if (!matched) return;
    if (!editingIssue && !issueTitle.trim()) {
      issueTitle = `[${matched.key}] ${matched.title}`;
    }
    if (matched.component && !issueSelectedLabels.includes(matched.component)) {
      issueSelectedLabels = [...issueSelectedLabels, matched.component];
    }
  }

  function removeSpecFromIssue(key: string) {
    issueSelectedSpecs = issueSelectedSpecs.filter((k) => k !== key);
  }

  function addLabelToIssue(label: string) {
    const v = label.trim();
    if (!v || issueSelectedLabels.includes(v)) return;
    issueSelectedLabels = [...issueSelectedLabels, v];
    issueLabelPickerValue = '';
  }

  function addCustomLabel() {
    if (!customLabelInput.trim()) return;
    addLabelToIssue(customLabelInput.trim());
    customLabelInput = '';
  }

  function removeLabelFromIssue(label: string) {
    issueSelectedLabels = issueSelectedLabels.filter((l) => l !== label);
  }

  function addAssigneeToIssue(user: string) {
    const v = user.trim().replace(/^@/, '');
    if (!v || issueSelectedAssignees.includes(v)) return;
    issueSelectedAssignees = [...issueSelectedAssignees, v];
    issueAssigneePickerValue = '';
  }

  function addCustomAssignee() {
    if (!customAssigneeInput.trim()) return;
    addAssigneeToIssue(customAssigneeInput.trim());
    customAssigneeInput = '';
  }

  function removeAssigneeFromIssue(user: string) {
    issueSelectedAssignees = issueSelectedAssignees.filter((u) => u !== user);
  }

  function openCreateIssueModal(specKey = '') {
    editingIssue = null;
    const matched = specKey ? demiItems.find((it) => it.key === specKey) : null;
    issueSelectedSpecs = matched ? [matched.key] : [];
    issueSpecSearch = '';
    issueSpecTypeFilter = '';
    issueSpecFeatureFilter = '';
    showSpecDropdown = false;
    issueTitle = matched ? `[${matched.key}] ${matched.title}` : '';
    issueBody = matched ? `## 作業内容\n- \n` : '';
    issueSelectedLabels = matched?.component ? [matched.component] : [];
    issueLabelPickerValue = '';
    customLabelInput = '';
    issueSelectedAssignees = [];
    issueAssigneePickerValue = '';
    customAssigneeInput = '';
    issueMilestone = '';
    issueProjectId = primaryProject?.id || '';
    showIssueModal = true;
  }

  function openEditIssueModal(iss: GitHubWorkspaceIssue) {
    editingIssue = iss;
    issueSelectedSpecs = [...(iss.linked_keys || [])];
    issueSpecSearch = '';
    issueSpecTypeFilter = '';
    issueSpecFeatureFilter = '';
    showSpecDropdown = false;
    issueTitle = iss.title;
    issueBody = stripAutoSpecHeader(iss.body || '');
    issueSelectedLabels = [...(iss.labels || [])];
    issueLabelPickerValue = '';
    customLabelInput = '';
    issueSelectedAssignees = [...(iss.assignees || [])];
    issueAssigneePickerValue = '';
    customAssigneeInput = '';
    issueMilestone = iss.milestone ? String(iss.milestone.number) : '';
    issueProjectId = '';
    showIssueModal = true;
  }

  async function saveIssue() {
    if (!issueTitle.trim()) {
      onNotify('Issue のタイトルを入力してください', 'info');
      return;
    }
    const target = activeOwnerRepo();
    if (!target) return;
    savingIssue = true;
    try {
      const labels = [...issueSelectedLabels];
      const assignees = [...issueSelectedAssignees];
      const finalBody = composeBodyWithSpecs(issueBody, issueSelectedSpecs);
      const msNum = issueMilestone ? Number(issueMilestone) : null;
      if (editingIssue) {
        await apiFetch(`/api/github/issues/${editingIssue.number}`, {
          method: 'PATCH',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: issueTitle.trim(),
            body: finalBody,
            labels,
            assignees,
            milestone: msNum,
            clear_milestone: msNum === null,
          }),
        });
        onNotify(`Issue #${editingIssue.number} を更新しました`, 'success');
      } else {
        const res = await apiFetch<{ issue: GitHubWorkspaceIssue; project_warning?: string }>('/api/github/issues', {
          method: 'POST',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: issueTitle.trim(),
            body: finalBody,
            labels,
            assignees,
            milestone: msNum,
            project_id: issueProjectId || '',
          }),
        });
        if (res.project_warning) {
          onNotify(`Issue #${res.issue.number} を作成しました（Project追加警告: ${res.project_warning}）`, 'success');
        } else {
          onNotify(`Issue #${res.issue.number} を作成しました`, 'success');
        }
      }
      showIssueModal = false;
      await loadAll();
    } catch (e) {
      onNotify('Issue 保存に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      savingIssue = false;
    }
  }

  async function confirmCloseIssue() {
    if (!closingIssue) return;
    const target = activeOwnerRepo();
    if (!target) return;
    closingBusy = true;
    try {
      await apiFetch(`/api/github/issues/${closingIssue.number}/close`, {
        method: 'POST',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          state_reason: closeReason,
        }),
      });
      onNotify(`Issue #${closingIssue.number} をクローズしました`, 'success');
      closingIssue = null;
      await loadAll();
    } catch (e) {
      onNotify('Issue クローズに失敗しました: ' + (e as Error).message, 'error');
    } finally {
      closingBusy = false;
    }
  }

  async function reopenIssue(iss: GitHubWorkspaceIssue) {
    const target = activeOwnerRepo();
    if (!target) return;
    try {
      await apiFetch(`/api/github/issues/${iss.number}`, {
        method: 'PATCH',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          state: 'open',
          state_reason: 'reopened',
        }),
      });
      onNotify(`Issue #${iss.number} を再オープンしました`, 'success');
      await loadAll();
    } catch (e) {
      onNotify('再オープンに失敗しました: ' + (e as Error).message, 'error');
    }
  }

  async function updateProjectStatus(iss: GitHubWorkspaceIssue, optionId: string) {
    if (!iss.project_item || !iss.project_item.status_field_id || !optionId) return;
    try {
      await apiFetch('/api/github/projects/items/status', {
        method: 'PATCH',
        body: JSON.stringify({
          project_id: iss.project_item.project_id,
          item_id: iss.project_item.item_id,
          field_id: iss.project_item.status_field_id,
          option_id: optionId,
        }),
      });
      onNotify(`#${iss.number} の Project ステータスを更新しました`, 'success');
      await loadAll();
    } catch (e) {
      onNotify('Project ステータス更新に失敗しました: ' + (e as Error).message, 'error');
    }
  }

  async function addIssueToPrimaryProject(iss: GitHubWorkspaceIssue) {
    if (!primaryProject || !iss.node_id) return;
    try {
      await apiFetch('/api/github/projects/items', {
        method: 'POST',
        body: JSON.stringify({
          project_id: primaryProject.id,
          content_node_id: iss.node_id,
        }),
      });
      onNotify(`#${iss.number} をプロジェクト「${primaryProject.title}」へ追加しました`, 'success');
      await loadAll();
    } catch (e) {
      onNotify('Project への追加に失敗しました: ' + (e as Error).message, 'error');
    }
  }

  async function removeIssueFromProject(iss: GitHubWorkspaceIssue) {
    if (!iss.project_item) return;
    try {
      await apiFetch('/api/github/projects/items', {
        method: 'DELETE',
        body: JSON.stringify({
          project_id: iss.project_item.project_id,
          item_id: iss.project_item.item_id,
        }),
      });
      const projName = iss.project_item.project_title || primaryProject?.title || 'Project';
      onNotify(`#${iss.number} をプロジェクト「${projName}」から除外しました`, 'success');
      await loadAll();
    } catch (e) {
      onNotify('Project からの除外に失敗しました: ' + (e as Error).message, 'error');
    }
  }

  async function loadReleaseStrategies(owner?: string, repo?: string) {
    try {
      const qs = owner && repo ? `?owner=${encodeURIComponent(owner)}&repo=${encodeURIComponent(repo)}` : '';
      const [list, diag] = await Promise.all([
        apiFetch<ReleaseStrategy[]>(`/api/release-strategies${qs}`),
        apiFetch<StrategyCoverageDiagnostics>(`/api/strategy/coverage-diagnostics${qs}`),
      ]);
      const map: Record<number, ReleaseStrategy> = {};
      for (const item of list || []) {
        map[item.milestone_number] = item;
      }
      releaseStrategies = map;
      coverageDiagnostics = diag;
    } catch {
      // Non-fatal: keep overview usable
    }
  }

  function openReleaseStrategyModal(r: { milestone_number: number; title: string; planning_mode: string }) {
    const existing = releaseStrategies[r.milestone_number];
    strategyForm = {
      milestone_number: r.milestone_number,
      milestone_title: r.title,
      strategy_key: existing?.strategy_key || '',
      planning_mode: (existing?.planning_mode || r.planning_mode || 'time_boxed') as 'time_boxed' | 'scope_boxed',
      planning_rationale: existing?.planning_rationale || '',
      deferred_items: (existing?.deferred_items || []).map((d) => ({ ...d })),
    };
    showStrategyModal = true;
  }

  async function saveReleaseStrategy() {
    savingStrategy = true;
    try {
      const owner = overview?.active_repo?.owner || '';
      const repo = overview?.active_repo?.repo || '';
      const qs = owner && repo ? `?owner=${encodeURIComponent(owner)}&repo=${encodeURIComponent(repo)}` : '';
      await apiFetch(`/api/release-strategies/${strategyForm.milestone_number}${qs}`, {
        method: 'PUT',
        body: JSON.stringify({
          repo_owner: owner,
          repo_name: repo,
          milestone_title: strategyForm.milestone_title,
          strategy_key: strategyForm.strategy_key,
          planning_mode: strategyForm.planning_mode,
          planning_rationale: strategyForm.planning_rationale,
          deferred_items: strategyForm.deferred_items,
        }),
      });
      showStrategyModal = false;
      onNotify(`マイルストーン #${strategyForm.milestone_number} のリリース戦略・スコープ外記録を保存しました`, 'success');
      await loadReleaseStrategies(owner, repo);
    } catch (e) {
      onNotify('リリース戦略保存失敗: ' + (e as Error).message, 'error');
    } finally {
      savingStrategy = false;
    }
  }

  // --- Milestones ---
  function openCreateMilestoneModal() {
    editingMilestone = null;
    msTitle = '';
    msDesc = '';
    msDueOn = '';
    showMilestoneModal = true;
  }

  function openEditMilestoneModal(m: GitHubMilestone) {
    editingMilestone = m;
    msTitle = m.title;
    msDesc = m.description || '';
    msDueOn = m.due_on ? m.due_on.slice(0, 10) : '';
    showMilestoneModal = true;
  }

  async function saveMilestone() {
    if (!msTitle.trim()) {
      onNotify('マイルストーン名を入力してください', 'info');
      return;
    }
    const target = activeOwnerRepo();
    if (!target) return;
    savingMilestone = true;
    try {
      if (editingMilestone) {
        await apiFetch(`/api/github/milestones/${editingMilestone.number}`, {
          method: 'PATCH',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: msTitle.trim(),
            description: msDesc,
            due_on: msDueOn.trim(),
            clear_due_on: msDueOn.trim() === '',
          }),
        });
        onNotify(`マイルストーン「${msTitle.trim()}」を更新しました`, 'success');
      } else {
        await apiFetch('/api/github/milestones', {
          method: 'POST',
          body: JSON.stringify({
            owner: target.owner,
            repo: target.repo,
            title: msTitle.trim(),
            description: msDesc,
            due_on: msDueOn.trim() || undefined,
          }),
        });
        onNotify(`マイルストーン「${msTitle.trim()}」を作成しました`, 'success');
      }
      showMilestoneModal = false;
      await loadAll();
    } catch (e) {
      onNotify('マイルストーン保存に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      savingMilestone = false;
    }
  }

  async function toggleMilestoneState(m: GitHubMilestone) {
    const target = activeOwnerRepo();
    if (!target) return;
    const nextState = m.state === 'open' ? 'closed' : 'open';
    try {
      await apiFetch(`/api/github/milestones/${m.number}`, {
        method: 'PATCH',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          title: m.title,
          description: m.description,
          state: nextState,
        }),
      });
      onNotify(`マイルストーン「${m.title}」を ${nextState === 'closed' ? 'クローズ' : '再オープン'}しました`, 'success');
      await loadAll();
    } catch (e) {
      onNotify('マイルストーン状態更新に失敗しました: ' + (e as Error).message, 'error');
    }
  }

  async function deleteMilestone(m: GitHubMilestone) {
    if (!window.confirm(`マイルストーン「${m.title}」を削除しますか？（紐づく Issue 自体は削除されません）`)) return;
    const target = activeOwnerRepo();
    if (!target) return;
    try {
      await apiFetch(
        `/api/github/milestones/${m.number}?owner=${encodeURIComponent(target.owner)}&repo=${encodeURIComponent(target.repo)}`,
        { method: 'DELETE' },
      );
      onNotify(`マイルストーン「${m.title}」を削除しました`, 'success');
      await loadAll();
    } catch (e) {
      onNotify('マイルストーン削除に失敗しました: ' + (e as Error).message, 'error');
    }
  }

  // --- Draft Release ---
  async function openReleaseModal(milestoneNum?: number, suggestedTitle?: string) {
    relMilestone = milestoneNum ? String(milestoneNum) : '';
    relTag = suggestedTitle && /^v\d/.test(suggestedTitle) ? suggestedTitle : '';
    relName = suggestedTitle || '';
    relBody = '';
    relDraft = true;
    relPrerelease = false;
    showReleaseModal = true;
    if (milestoneNum) {
      await generateReleaseNotes();
    }
  }

  async function generateReleaseNotes() {
    const target = activeOwnerRepo();
    if (!target) return;
    generatingNotes = true;
    try {
      const preview = await apiFetch<ReleaseNotesPreview>('/api/github/releases/notes-preview', {
        method: 'POST',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          milestone_number: relMilestone ? Number(relMilestone) : 0,
          tag_name: relTag.trim() || relName.trim(),
        }),
      });
      relBody = preview.markdown;
      if (!relName.trim() && preview.suggested_name) {
        relName = preview.suggested_name;
      }
      onNotify(`検証済仕様 ${preview.spec_count}件・完了Issue ${preview.closed_count}件からノートを生成しました`, 'success');
    } catch (e) {
      onNotify('リリースノート生成に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      generatingNotes = false;
    }
  }

  async function saveRelease() {
    if (!relTag.trim()) {
      onNotify('タグ名（例: v1.0.0）を入力してください', 'info');
      return;
    }
    const target = activeOwnerRepo();
    if (!target) return;
    savingRelease = true;
    try {
      await apiFetch('/api/github/releases', {
        method: 'POST',
        body: JSON.stringify({
          owner: target.owner,
          repo: target.repo,
          tag_name: relTag.trim(),
          name: relName.trim() || relTag.trim(),
          body: relBody,
          draft: relDraft,
          prerelease: relPrerelease,
        }),
      });
      onNotify(`GitHub Release「${relTag.trim()}」を${relDraft ? '下書き (Draft) として' : ''}作成しました`, 'success');
      showReleaseModal = false;
      await loadAll();
    } catch (e) {
      onNotify('Release 作成に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      savingRelease = false;
    }
  }

  function handleWindowKeydown(e: KeyboardEvent) {
    if (e.key !== 'Escape') return;
    if (showIssueModal && showSpecDropdown) {
      showSpecDropdown = false;
      return;
    }
    if (showIssueModal) showIssueModal = false;
    else if (closingIssue) closingIssue = null;
    else if (showMilestoneModal) showMilestoneModal = false;
    else if (showReleaseModal) showReleaseModal = false;
  }

  function projectOptionsFor(iss: GitHubWorkspaceIssue) {
    if (!iss.project_item || !overview?.projects) return [];
    const proj = overview.projects.find((p) => p.id === iss.project_item?.project_id);
    return proj?.status_options || [];
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<div class="tasks-shell" data-testid="tasks-releases-tab">
  <div class="header tasks-header">
    <div class="header-left">
      <h2>
        <Icon name="check-square" size={20} class="ico-muted" />
        {GLOSSARY.navTasks.label}
        <HelpTooltip text={GLOSSARY.navTasks.help} label="タスク・リリースの説明" align="left" />
      </h2>
      {#if overview?.configured && overview.repos.length > 0}
        <label class="repo-picker" title="表示・操作対象の GitHub リポジトリ">
          <span class="repo-picker-label">
            <Icon name="git-branch" size={12} />
            対象リポジトリ
          </span>
          <select
            class="repo-select"
            bind:value={selectedRepoKey}
            onchange={() => loadAll()}
            aria-label="対象リポジトリ"
            data-testid="repo-picker-select"
          >
            {#each overview.repos as r (r.id)}
              <option value={`${r.owner}/${r.repo}`}>{r.owner}/{r.repo}</option>
            {/each}
          </select>
        </label>
      {/if}
      {#if overview?.configured && overview.projects_available && primaryProject}
        <div class="repo-picker project-picker" data-testid="project-picker-wrap" title="表示・操作対象の GitHub Projects v2 ボード">
          <label class="project-picker-inner">
            <span class="repo-picker-label">
              <Icon name="layers" size={12} />
              対象プロジェクト
            </span>
            <select
              class="repo-select project-select"
              bind:value={selectedProjectId}
              aria-label="対象プロジェクト"
              data-testid="project-picker-select"
            >
              {#each overview.projects as pr (pr.id)}
                <option value={pr.id}>{pr.title}</option>
              {/each}
            </select>
          </label>
          <a
            class="proj-link header-proj-link"
            href={primaryProject.url}
            target="_blank"
            rel="noreferrer"
            title={`GitHub でプロジェクト「${primaryProject.title}」を開く`}
            data-testid="primary-project-link"
          >
            <span>GitHub</span>
            <Icon name="external-link" size={11} />
          </a>
        </div>
      {/if}
    </div>

    <div class="header-actions">
      {#if overview?.configured}
        <div class="seg-control" role="tablist" aria-label="表示モード">
          <button
            type="button"
            role="tab"
            aria-selected={subView === 'tasks'}
            class="seg-btn {subView === 'tasks' ? 'active' : ''}"
            data-testid="subview-tasks-btn"
            onclick={() => (subView = 'tasks')}
          >
            <Icon name="list" size={14} />
            タスク一覧 ({overview.issues.length})
          </button>
          {#if overview.projects_available && primaryProject}
            <button
              type="button"
              role="tab"
              aria-selected={subView === 'board'}
              class="seg-btn {subView === 'board' ? 'active' : ''}"
              data-testid="subview-board-btn"
              onclick={() => (subView = 'board')}
            >
              <Icon name="layers" size={14} />
              プロジェクトボード ({boardIssues.length})
            </button>
          {/if}
          <button
            type="button"
            role="tab"
            aria-selected={subView === 'releases'}
            class="seg-btn {subView === 'releases' ? 'active' : ''}"
            data-testid="subview-releases-btn"
            onclick={() => (subView = 'releases')}
          >
            <Icon name="target" size={14} />
            リリース計画 ({overview.readiness.length})
          </button>
        </div>

        {#if subView === 'tasks' || subView === 'board'}
          <button
            type="button"
            class="btn primary small"
            data-testid="new-issue-btn"
            disabled={!canManage}
            title={canManage ? '新しい GitHub Issue を作成します' : 'Issue の作成には管理者ログインが必要です'}
            onclick={() => openCreateIssueModal()}
          >
            <Icon name="plus" size={14} />
            新規 Issue
          </button>
        {:else}
          <button
            type="button"
            class="btn secondary small"
            data-testid="new-release-btn"
            disabled={!canManage}
            title={canManage ? 'Draft Release を作成します' : 'Release の作成には管理者ログインが必要です'}
            onclick={() => openReleaseModal()}
          >
            <Icon name="sparkles" size={14} />
            Draft Release 作成
          </button>
          <button
            type="button"
            class="btn primary small"
            data-testid="new-milestone-btn"
            disabled={!canManage}
            title={canManage ? '新しいマイルストーンを作成します' : 'マイルストーンの作成には管理者ログインが必要です'}
            onclick={openCreateMilestoneModal}
          >
            <Icon name="plus" size={14} />
            新規マイルストーン
          </button>
        {/if}
      {/if}
      <button type="button" class="btn secondary small" onclick={loadAll} disabled={loading}>
        <Icon name="refresh" size={14} />
        更新
      </button>
    </div>
  </div>

  {#if overview?.mock_mode}
    <div class="mock-banner" role="status" data-testid="github-mock-banner">
      <div class="mock-banner-info">
        <Icon name="flask" size={14} class="ico-warn" />
        <span>
          <strong>GitHub モックモード動作中</strong>
          <span class="muted">（<code>demo-org/demiurge</code> のサンプルデータで Issues / Projects v2 / マイルストーン / Draft Release / PR・AI 照合を操作できます）</span>
        </span>
      </div>
      <div class="mock-banner-actions">
        <button
          type="button"
          class="btn ghost small"
          data-testid="reset-github-mock-btn"
          disabled={togglingMock || !canManage}
          title={canManage ? 'モックデータを初期状態へ戻します' : 'モック操作には管理者ログインが必要です'}
          onclick={() => setGitHubMock(true, true)}
        >
          <Icon name="refresh" size={13} />
          初期データに戻す
        </button>
        <button
          type="button"
          class="btn secondary small"
          data-testid="disable-github-mock-btn"
          disabled={togglingMock || !canManage}
          title={canManage ? 'モックモードを終了します' : 'モック操作には管理者ログインが必要です'}
          onclick={() => setGitHubMock(false)}
        >
          モック終了
        </button>
      </div>
    </div>
  {/if}

  {#if overview?.configured && !canManage}
    <div class="scope-notice admin-readonly-banner" role="status" data-testid="tasks-admin-readonly-banner">
      <Icon name="shield-check" size={14} class="ico-warn" />
      <span>閲覧専用モード（Issue・Project・マイルストーン・Release の変更やモック切替には管理者ログインが必要です）</span>
      {#if onRequestAdminLogin}
        <button
          type="button"
          class="btn secondary small"
          data-testid="tasks-admin-login-btn"
          onclick={onRequestAdminLogin}
        >
          <Icon name="shield-check" size={12} />
          管理者ログイン
        </button>
      {/if}
    </div>
  {/if}

  {#if !overview}
    <div class="card empty-state">読み込み中...</div>
  {:else if !overview.configured}
    <div class="card unconfigured-card" data-testid="tasks-unconfigured-card">
      <div class="unconf-icon">
        <Icon name="git-branch" size={26} />
      </div>
      <div class="unconf-body">
        <h3>GitHub 連携を設定すると、タスク管理とリリース計画が利用できます</h3>
        <p class="muted">{overview.reason || 'GitHub トークンと監視リポジトリを登録してください。'}</p>
        <div class="unconf-features">
          <div class="unconf-pill"><Icon name="check-square" size={13} /> Issues 閲覧・作成・更新・クローズ</div>
          <div class="unconf-pill"><Icon name="layers" size={13} /> Projects v2 ステータス連動</div>
          <div class="unconf-pill"><Icon name="target" size={13} /> Milestones 計画線/機能先行管理</div>
          <div class="unconf-pill"><Icon name="sparkles" size={13} /> 検証済仕様からの Draft Release 生成</div>
        </div>
        <div class="unconf-actions">
          <button
            type="button"
            class="btn primary"
            data-testid="enable-github-mock-btn"
            disabled={togglingMock || !canManage}
            title={canManage ? 'オフラインのモックモードを有効化します' : 'モックモードの切替には管理者ログインが必要です'}
            onclick={() => setGitHubMock(true)}
          >
            <Icon name="flask" size={14} />
            {togglingMock ? '切替中...' : 'モックモードで動作確認する'}
          </button>
          {#if !canManage && onRequestAdminLogin}
            <button
              type="button"
              class="btn secondary"
              data-testid="tasks-unconf-admin-login-btn"
              onclick={onRequestAdminLogin}
            >
              <Icon name="shield-check" size={14} />
              管理者ログイン
            </button>
          {/if}
          {#if onOpenGitHubSetup}
            <button type="button" class="btn secondary" data-testid="tasks-open-gh-setup-btn" onclick={onOpenGitHubSetup}>
              <Icon name="sliders" size={14} />
              {GLOSSARY.githubSetup.label}
            </button>
          {/if}
        </div>
      </div>
    </div>
  {:else if subView === 'tasks'}
    <!-- Projects v2 graceful scope notice -->
    {#if !overview.projects_available && overview.projects_reason}
      <div class="scope-notice" role="status" data-testid="projects-scope-notice">
        <Icon name="alert-triangle" size={14} class="ico-warn" />
        <span>{overview.projects_reason}</span>
      </div>
    {/if}

    <!-- Filter bar -->
    <div class="card filter-bar">
      <div class="tasks-filter-grid">
        <div class="search-wrap">
          <Icon name="search" size={14} class="search-ico" />
          <input
            type="text"
            bind:value={keyword}
            placeholder="キーワード検索 (#番号 / タイトル / SPEC / ラベル)"
            aria-label="Issue キーワード検索"
          />
        </div>
        <select bind:value={featureFilter} aria-label="機能領域絞り込み" data-testid="tasks-feature-filter">
          <option value="">すべての機能領域</option>
          {#each FEATURE_CATALOG as f (f.id)}
            <option value={f.id}>{f.label}</option>
          {/each}
        </select>
        <select bind:value={milestoneFilter} aria-label="マイルストーン絞り込み">
          <option value="">すべてのマイルストーン</option>
          <option value="__none__">未割り当て</option>
          {#each overview.milestones as m (m.number)}
            <option value={String(m.number)}>{m.title}</option>
          {/each}
        </select>
        <select bind:value={stateFilter} aria-label="状態絞り込み">
          <option value="open">Open のみ</option>
          <option value="closed">Closed のみ</option>
          <option value="all">すべて</option>
        </select>
        {#if primaryProject && primaryProject.status_options.length > 0}
          <select bind:value={projectStatusFilter} aria-label="プロジェクト状態絞り込み">
            <option value="">プロジェクト状態: すべて</option>
            <option value="__none__">プロジェクト未登録のみ</option>
            {#each primaryProject.status_options as opt (opt.id)}
              <option value={opt.name}>{opt.name}</option>
            {/each}
          </select>
        {/if}
      </div>
      <div class="filter-meta">
        <span class="badge neutral count-badge">表示 {filteredIssues.length} / {overview.issues.length} 件</span>
        {#if overview.projects_available && primaryProject}
          <button
            type="button"
            class="btn ghost small board-jump-btn"
            onclick={() => (subView = 'board')}
            data-testid="open-board-shortcut-btn"
          >
            <Icon name="layers" size={12} />
            <span>「{primaryProject.title}」ボードを表示（登録済 {boardIssues.length} 件）</span>
          </button>
        {/if}
      </div>
    </div>

    <!-- Issue list (scrollable interior) -->
    <div class="scroll-region">
      {#if filteredIssues.length === 0}
        <div class="card empty-state">条件に一致する Issue はありません。</div>
      {:else}
        <div class="issue-list">
          {#each filteredIssues as iss (iss.number)}
            <article class="card issue-card" data-testid="issue-card">
              <div class="issue-main">
                <div class="issue-head">
                  <span class="issue-state-badge {iss.state === 'open' ? 'open' : iss.state_reason === 'not_planned' ? 'not-planned' : 'closed'}">
                    <Icon
                      name={iss.state === 'open' ? 'circle-dot' : iss.state_reason === 'not_planned' ? 'ban' : 'check-circle'}
                      size={12}
                    />
                    {iss.state === 'open' ? 'Open' : iss.state_reason === 'not_planned' ? '対応しない' : '完了'}
                  </span>
                  <a class="issue-num" href={iss.html_url} target="_blank" rel="noreferrer">#{iss.number}</a>
                  <span class="issue-title">{iss.title}</span>
                </div>

                <div class="issue-meta">
                  {#if iss.feature_component}
                    <span class="badge neutral">{featureLabel(iss.feature_component)}</span>
                  {/if}
                  {#each iss.linked_specs as sp (sp.key)}
                    {#if onOpenSpec}
                      <button type="button" class="spec-chip" onclick={() => onOpenSpec(sp.key)} title={sp.title}>
                        <code>{sp.key}</code>
                        {#if sp.verdict === 'consistent'}
                          <Icon name="check-circle" size={11} class="ico-ok" />
                        {/if}
                      </button>
                    {:else}
                      <span class="spec-chip"><code>{sp.key}</code></span>
                    {/if}
                  {/each}
                  {#if iss.milestone}
                    <span class="ms-pill">
                      <Icon name="target" size={11} />
                      {iss.milestone.title}
                    </span>
                  {/if}
                  {#each iss.labels as lbl (lbl)}
                    <span class="label-chip">{lbl}</span>
                  {/each}
                  {#if iss.assignees.length > 0}
                    <span class="assignee-text">担当: {iss.assignees.join(', ')}</span>
                  {/if}
                </div>
              </div>

              <div class="issue-actions">
                {#if overview.projects_available && primaryProject}
                  {#if iss.project_item && projectOptionsFor(iss).length > 0}
                    <div class="proj-ctrl" data-testid="issue-project-ctrl">
                      <span
                        class="proj-ctrl-name"
                        title={`所属プロジェクト: ${iss.project_item.project_title || primaryProject.title}`}
                      >
                        <Icon name="layers" size={11} />
                        {iss.project_item.project_title || primaryProject.title}
                      </span>
                      <select
                        class="proj-status-select"
                        aria-label={`#${iss.number} のプロジェクトステータス`}
                        value={iss.project_item.status_id || ''}
                        disabled={!canManage}
                        onchange={(e) => updateProjectStatus(iss, (e.currentTarget as HTMLSelectElement).value)}
                      >
                        <option value="">ステータス未設定</option>
                        {#each projectOptionsFor(iss) as opt (opt.id)}
                          <option value={opt.id}>{opt.name}</option>
                        {/each}
                      </select>
                      <button
                        type="button"
                        class="btn ghost small"
                        disabled={!canManage}
                        title={canManage ? `プロジェクト「${iss.project_item.project_title || primaryProject.title}」から除外（Issue 自体は残ります）` : '変更には管理者ログインが必要です'}
                        onclick={() => removeIssueFromProject(iss)}
                      >
                        <Icon name="x" size={12} />
                      </button>
                    </div>
                  {:else}
                    <button
                      type="button"
                      class="btn ghost small add-proj-btn"
                      data-testid="add-to-project-btn"
                      disabled={!canManage}
                      title={canManage ? `プロジェクト「${primaryProject.title}」に追加` : '変更には管理者ログインが必要です'}
                      onclick={() => addIssueToPrimaryProject(iss)}
                    >
                      <Icon name="plus" size={12} />
                      「{primaryProject.title}」に追加
                    </button>
                  {/if}
                {/if}

                <button
                  type="button"
                  class="btn ghost small"
                  disabled={!canManage}
                  title={canManage ? 'Issue を編集します' : '編集には管理者ログインが必要です'}
                  onclick={() => openEditIssueModal(iss)}
                >
                  <Icon name="pencil" size={12} />
                  編集
                </button>
                {#if iss.state === 'open'}
                  <button
                    type="button"
                    class="btn ghost small"
                    disabled={!canManage}
                    title={canManage ? 'Issue をクローズします' : 'クローズには管理者ログインが必要です'}
                    onclick={() => {
                      closingIssue = iss;
                      closeReason = 'completed';
                    }}
                  >
                    <Icon name="check-circle" size={12} />
                    クローズ
                  </button>
                {:else}
                  <button
                    type="button"
                    class="btn ghost small"
                    disabled={!canManage}
                    title={canManage ? 'Issue を再オープンします' : '再オープンには管理者ログインが必要です'}
                    onclick={() => reopenIssue(iss)}
                  >
                    <Icon name="rotate-ccw" size={12} />
                    再オープン
                  </button>
                {/if}
              </div>
            </article>
          {/each}
        </div>
      {/if}
    </div>
  {:else if subView === 'board' && primaryProject}
    <!-- Sub-view 2: Project Kanban Board -->
    <div class="card board-summary-bar" data-testid="project-board-summary">
      <div class="board-summary-left">
        <span class="board-title">
          <Icon name="layers" size={15} class="ico-info" />
          <strong>{primaryProject.title}</strong>
        </span>
        <span class="badge neutral">ボード登録済 {boardIssues.length} 件</span>
        <span class="badge neutral">未登録 Issue {unregisteredIssues.length} 件</span>
      </div>
      <div class="board-summary-right">
        <button type="button" class="btn ghost small" onclick={() => (subView = 'tasks')}>
          <Icon name="list" size={12} />
          タスク一覧へ
        </button>
        <a
          class="proj-link"
          href={primaryProject.url}
          target="_blank"
          rel="noreferrer"
          title={`GitHub で「${primaryProject.title}」を開く`}
        >
          <span>GitHub Projects で開く</span>
          <Icon name="external-link" size={11} />
        </a>
      </div>
    </div>

    <div class="scroll-region board-layout" data-testid="project-board-view">
      <div class="kanban-grid">
        {#each boardColumns as col (col.id)}
          <section class="kanban-col" data-testid="kanban-col" data-col-name={col.name}>
            <div class="kanban-col-head">
              <span class="kanban-col-title">{col.name}</span>
              <span class="badge neutral">{col.issues.length}</span>
            </div>
            <div class="kanban-col-body">
              {#if col.issues.length === 0}
                <div class="kanban-empty">該当 Issue なし</div>
              {:else}
                {#each col.issues as iss (iss.number)}
                  <article class="card kanban-card" data-testid="kanban-card">
                    <div class="kanban-card-top">
                      <a class="issue-num" href={iss.html_url} target="_blank" rel="noreferrer">#{iss.number}</a>
                      <span class="issue-state-badge {iss.state === 'open' ? 'open' : iss.state_reason === 'not_planned' ? 'not-planned' : 'closed'}">
                        {iss.state === 'open' ? 'Open' : iss.state_reason === 'not_planned' ? '対応しない' : '完了'}
                      </span>
                    </div>
                    <div class="kanban-card-title">{iss.title}</div>
                    <div class="kanban-card-meta">
                      {#if iss.feature_component}
                        <span class="badge neutral">{featureLabel(iss.feature_component)}</span>
                      {/if}
                      {#each iss.linked_specs as sp (sp.key)}
                        {#if onOpenSpec}
                          <button type="button" class="spec-chip" onclick={() => onOpenSpec(sp.key)} title={sp.title}>
                            <code>{sp.key}</code>
                          </button>
                        {:else}
                          <span class="spec-chip"><code>{sp.key}</code></span>
                        {/if}
                      {/each}
                      {#if iss.milestone}
                        <span class="ms-pill">
                          <Icon name="target" size={10} />
                          {iss.milestone.title}
                        </span>
                      {/if}
                      {#if iss.assignees.length > 0}
                        <span class="assignee-text">@{iss.assignees.join(', @')}</span>
                      {/if}
                    </div>
                    <div class="kanban-card-foot">
                      <select
                        class="proj-status-select"
                        aria-label={`#${iss.number} のプロジェクトステータス`}
                        value={iss.project_item?.status_id || ''}
                        disabled={!canManage}
                        onchange={(e) => updateProjectStatus(iss, (e.currentTarget as HTMLSelectElement).value)}
                      >
                        <option value="">ステータス未設定</option>
                        {#each projectOptionsFor(iss) as opt (opt.id)}
                          <option value={opt.id}>{opt.name}</option>
                        {/each}
                      </select>
                      <div class="kanban-card-btns">
                        <button
                          type="button"
                          class="btn ghost small"
                          disabled={!canManage}
                          title={canManage ? 'Issue を編集' : '編集には管理者ログインが必要です'}
                          onclick={() => openEditIssueModal(iss)}
                        >
                          <Icon name="pencil" size={11} />
                        </button>
                        <button
                          type="button"
                          class="btn ghost small"
                          disabled={!canManage}
                          title={canManage ? `「${primaryProject.title}」から除外（Issue 自体は残ります）` : '変更には管理者ログインが必要です'}
                          onclick={() => removeIssueFromProject(iss)}
                        >
                          <Icon name="x" size={11} />
                        </button>
                      </div>
                    </div>
                  </article>
                {/each}
              {/if}
            </div>
          </section>
        {/each}
      </div>

      <section class="card unregistered-tray" data-testid="unregistered-tray">
        <div class="unregistered-tray-head">
          <h4>
            <Icon name="list" size={14} class="ico-muted" />
            「{primaryProject.title}」に未登録の Issue（{unregisteredIssues.length} 件）
          </h4>
          <span class="muted small-hint">リポジトリ内の Issue をプロジェクトボードへ追加できます</span>
        </div>
        {#if unregisteredIssues.length === 0}
          <div class="unregistered-empty">すべての Issue が「{primaryProject.title}」に登録されています。</div>
        {:else}
          <div class="unregistered-list">
            {#each unregisteredIssues as iss (iss.number)}
              <div class="unregistered-row">
                <div class="unregistered-row-info">
                  <span class="issue-state-badge {iss.state === 'open' ? 'open' : iss.state_reason === 'not_planned' ? 'not-planned' : 'closed'}">
                    {iss.state === 'open' ? 'Open' : iss.state_reason === 'not_planned' ? '対応しない' : '完了'}
                  </span>
                  <a class="issue-num" href={iss.html_url} target="_blank" rel="noreferrer">#{iss.number}</a>
                  <span class="unregistered-row-title">{iss.title}</span>
                  {#if iss.milestone}
                    <span class="ms-pill">
                      <Icon name="target" size={10} />
                      {iss.milestone.title}
                    </span>
                  {/if}
                </div>
                <button
                  type="button"
                  class="btn secondary small"
                  data-testid="tray-add-to-project-{iss.number}"
                  disabled={!canManage}
                  title={canManage ? 'プロジェクトボードへ追加します' : '追加には管理者ログインが必要です'}
                  onclick={() => addIssueToPrimaryProject(iss)}
                >
                  <Icon name="plus" size={12} />
                  「{primaryProject.title}」に追加
                </button>
              </div>
            {/each}
          </div>
        {/if}
      </section>
    </div>
  {:else}
    <!-- Sub-view 3: Releases & Milestones -->
    <div class="scroll-region releases-layout">
      <section class="section-block">
        <div class="section-head">
          <h3>
            <Icon name="target" size={16} class="ico-muted" />
            リリース計画（Milestones）と品質準備率
          </h3>
          <span class="muted section-sub">期日あり＝計画線先行 / 期日なし＝機能先行 の両運用に対応</span>
        </div>

        {#if coverageDiagnostics && (coverageDiagnostics.summary.unlinked_milestones_count > 0 || coverageDiagnostics.summary.unstarted_strategies > 0)}
          <div class="strategy-diag-banner" data-testid="release-strategy-gap-banner">
            <Icon name="alert-triangle" size={14} class="ico-warn" />
            <span>
              戦略ギャップ診断:
              戦略未紐づけマイルストーン <strong>{coverageDiagnostics.summary.unlinked_milestones_count}件</strong>
              ／ 仕様・マイルストーン未着手 <strong>{coverageDiagnostics.summary.unstarted_strategies}件</strong>
              （スコープ外記録 {coverageDiagnostics.summary.deferred_items_count}件）
            </span>
          </div>
        {/if}

        {#if overview.readiness.length === 0}
          <div class="card empty-state">マイルストーンがまだありません。「新規マイルストーン」から作成してください。</div>
        {:else}
          <div class="ms-grid">
            {#each overview.readiness as r (r.milestone_number)}
              {@const rawMs = overview.milestones.find((m) => m.number === r.milestone_number)}
              {@const relStrat = releaseStrategies[r.milestone_number]}
              <article class="card ms-card" data-testid="milestone-card">
                <div class="ms-card-head">
                  <div class="ms-title-row">
                    <span class="badge {r.state === 'open' ? 'ok' : 'neutral'}">{r.state === 'open' ? '進行中' : 'クローズ済'}</span>
                    <span class="badge {r.planning_mode === 'time_boxed' ? 'info' : 'warn'}">
                      {r.planning_mode === 'time_boxed' ? '計画線先行' : '機能先行'}
                    </span>
                    <a class="ms-title" href={r.html_url} target="_blank" rel="noreferrer">{r.title}</a>
                  </div>
                  <div class="ms-due">
                    {#if r.due_on}
                      <Icon name="clock" size={12} />
                      期日: <code>{r.due_on}</code>
                    {:else}
                      <span class="muted">期日未設定</span>
                    {/if}
                  </div>
                </div>

                {#if r.description}
                  <p class="ms-desc">{r.description}</p>
                {/if}
                <div class="ms-strategy-box">
                  <div class="ms-strategy-head">
                    {#if relStrat?.strategy_key}
                      <span class="badge info">戦略: {relStrat.strategy_key}</span>
                    {:else}
                      <span class="badge warn">戦略未紐づけ</span>
                    {/if}
                    <span class="badge neutral">
                      スコープ外記録: {relStrat?.deferred_items?.length || 0}件
                    </span>
                  </div>
                  {#if relStrat?.planning_rationale}
                    <p class="ms-rationale">判断根拠: {relStrat.planning_rationale}</p>
                  {/if}
                  {#if relStrat?.deferred_items && relStrat.deferred_items.length > 0}
                    <ul class="deferred-mini-list">
                      {#each relStrat.deferred_items as d, idx (idx)}
                        <li>
                          <span class="badge {d.category === 'wont' ? 'neutral' : 'warn'}">
                            {d.category === 'wont' ? "Won't" : 'Deferred'}
                          </span>
                          <strong>{d.title}</strong>
                          <span class="muted">— {d.reason}</span>
                        </li>
                      {/each}
                    </ul>
                  {/if}
                </div>

                <div class="readiness-bars">
                  <div class="bar-block">
                    <div class="bar-head">
                      <span>Issue 消化率</span>
                      <strong>{r.issue_completion_pct}% ({r.closed_issues}/{r.total_issues})</strong>
                    </div>
                    <div class="bar-track">
                      <div class="bar-fill bar-fill-issue" style="width: {r.issue_completion_pct}%"></div>
                    </div>
                  </div>
                  <div class="bar-block">
                    <div class="bar-head">
                      <span>仕様検証 PASS 率</span>
                      <strong>{r.spec_pass_pct}% ({r.linked_specs_passed}/{r.linked_specs_total})</strong>
                    </div>
                    <div class="bar-track">
                      <div class="bar-fill bar-fill-spec" style="width: {r.spec_pass_pct}%"></div>
                    </div>
                  </div>
                </div>

                {#if r.linked_stories.length > 0 || r.linked_specs.length > 0}
                  <div class="ms-specs-strip">
                    {#each r.linked_stories as st (st.key)}
                      <button type="button" class="spec-chip" onclick={() => onOpenSpec?.(st.key)}>
                        <code>{st.key}</code>
                      </button>
                    {/each}
                    {#each r.linked_specs as sp (sp.key)}
                      <button type="button" class="spec-chip" onclick={() => onOpenSpec?.(sp.key)}>
                        <code>{sp.key}</code>
                        {#if sp.verdict === 'consistent'}
                          <Icon name="check-circle" size={11} class="ico-ok" />
                        {/if}
                      </button>
                    {/each}
                  </div>
                {/if}

                <div class="ms-actions">
                  <button
                    type="button"
                    class="btn primary small"
                    disabled={!canManage}
                    title={canManage ? 'リリースノートを生成して Draft Release を作成します' : 'Draft Release の作成には管理者ログインが必要です'}
                    onclick={() => openReleaseModal(r.milestone_number, r.title)}
                  >
                    <Icon name="sparkles" size={12} />
                    リリースノート生成・Draft作成
                  </button>
                  <button
                    type="button"
                    class="btn secondary small"
                    disabled={!canManage}
                    title={canManage ? '戦略紐づけ・計画方式の根拠・スコープ外判断を記録します' : '編集には管理者ログインが必要です'}
                    onclick={() => openReleaseStrategyModal(r)}
                  >
                    <Icon name="target" size={12} />
                    戦略・スコープ外
                  </button>
                  {#if rawMs}
                    <button
                      type="button"
                      class="btn ghost small"
                      disabled={!canManage}
                      title={canManage ? 'マイルストーンを編集します' : '編集には管理者ログインが必要です'}
                      onclick={() => openEditMilestoneModal(rawMs)}
                    >
                      <Icon name="pencil" size={12} />
                      編集
                    </button>
                    <button
                      type="button"
                      class="btn ghost small"
                      disabled={!canManage}
                      title={canManage ? 'マイルストーンの状態を切り替えます' : '変更には管理者ログインが必要です'}
                      onclick={() => toggleMilestoneState(rawMs)}
                    >
                      {rawMs.state === 'open' ? 'クローズ' : '再オープン'}
                    </button>
                    <button
                      type="button"
                      class="btn ghost small danger-text"
                      disabled={!canManage}
                      title={canManage ? 'マイルストーンを削除します' : '削除には管理者ログインが必要です'}
                      onclick={() => deleteMilestone(rawMs)}
                    >
                      <Icon name="trash" size={12} />
                      削除
                    </button>
                  {/if}
                </div>
              </article>
            {/each}
          </div>
        {/if}
      </section>

      <section class="section-block">
        <div class="section-head">
          <h3>
            <Icon name="sparkles" size={16} class="ico-muted" />
            GitHub Releases
          </h3>
        </div>
        {#if overview.releases.length === 0}
          <div class="card empty-state">GitHub Releases はまだ作成されていません。</div>
        {:else}
          <div class="release-list">
            {#each overview.releases as rel (rel.id)}
              <div class="card release-row">
                <div class="rel-info">
                  <code class="rel-tag">{rel.tag_name}</code>
                  <span class="badge {rel.draft ? 'warn' : rel.prerelease ? 'info' : 'ok'}">
                    {rel.draft ? 'Draft' : rel.prerelease ? 'Pre-release' : 'Published'}
                  </span>
                  <span class="rel-name">{rel.name || rel.tag_name}</span>
                </div>
                <a class="btn ghost small" href={rel.html_url} target="_blank" rel="noreferrer">
                  <Icon name="external-link" size={12} />
                  GitHub で開く
                </a>
              </div>
            {/each}
          </div>
        {/if}
      </section>
    </div>
  {/if}
</div>

<!-- Create / Edit Issue Modal -->
{#if showIssueModal}
  <div class="modal-backdrop" role="presentation" onclick={() => (showIssueModal = false)}></div>
  <div class="modal-box" role="dialog" aria-modal="true" aria-label={editingIssue ? 'Issue 編集' : '新規 Issue 作成'}>
    <div class="modal-head">
      <h3>{editingIssue ? `Issue #${editingIssue.number} を編集` : '新規 GitHub Issue を作成'}</h3>
      <button type="button" class="btn ghost small" aria-label="閉じる" onclick={() => (showIssueModal = false)}>
        <Icon name="x" size={15} />
      </button>
    </div>
    <div class="modal-body">
      <div class="form-row">
        <label for="issue-title-input">タイトル <span class="req-mark">*</span></label>
        <input id="issue-title-input" type="text" bind:value={issueTitle} placeholder="[SPEC-021] 実装タスクのタイトル" />
      </div>

      <div class="form-row">
        <label for="issue-spec-search">関連仕様・ストーリー</label>
        <div class="chip-picker" data-testid="issue-spec-picker">
          {#if issueSelectedSpecs.length > 0}
            <div class="chip-list">
              {#each issueSelectedSpecs as key (key)}
                <span class="picker-chip chip-spec" title={specTitleByKey(key) || key}>
                  <code>{key}</code>
                  {#if specTitleByKey(key)}
                    <span class="chip-sub">{specTitleByKey(key)}</span>
                  {/if}
                  <button
                    type="button"
                    class="chip-remove"
                    aria-label="{key} を解除"
                    onclick={() => removeSpecFromIssue(key)}
                  >
                    <Icon name="x" size={11} />
                  </button>
                </span>
              {/each}
            </div>
          {/if}
          <div class="spec-filter-bar">
            <div class="search-wrap spec-search-wrap">
              <Icon name="search" size={13} class="search-ico" />
              <input
                id="issue-spec-search"
                type="text"
                bind:value={issueSpecSearch}
                onfocus={() => (showSpecDropdown = true)}
                oninput={() => (showSpecDropdown = true)}
                placeholder="仕様キー・タイトルで検索（例: SPEC-021 / 認証）"
                aria-label="関連仕様を検索"
                data-testid="issue-spec-search"
              />
            </div>
            <select
              class="spec-filter-select"
              bind:value={issueSpecTypeFilter}
              onchange={() => (showSpecDropdown = true)}
              aria-label="種別で絞り込み"
              data-testid="issue-spec-type-filter"
            >
              <option value="">全種別</option>
              <option value="story">ストーリー</option>
              <option value="req">要件</option>
              <option value="spec">仕様</option>
            </select>
            <select
              class="spec-filter-select"
              bind:value={issueSpecFeatureFilter}
              onchange={() => (showSpecDropdown = true)}
              aria-label="機能領域で絞り込み"
              data-testid="issue-spec-feature-filter"
            >
              <option value="">全機能領域</option>
              {#each FEATURE_CATALOG as f (f.id)}
                <option value={f.id}>{f.label}</option>
              {/each}
            </select>
          </div>
          {#if showSpecDropdown || issueSpecSearch.trim() !== '' || issueSpecTypeFilter !== '' || issueSpecFeatureFilter !== ''}
            <div class="spec-dropdown" data-testid="issue-spec-options">
              <div class="spec-dropdown-head">
                <span class="muted">候補 {filteredAvailableSpecs.length} / {availableSpecs.length} 件（クリックで追加）</span>
                <button
                  type="button"
                  class="btn ghost small"
                  onclick={() => {
                    showSpecDropdown = false;
                    issueSpecSearch = '';
                    issueSpecTypeFilter = '';
                    issueSpecFeatureFilter = '';
                  }}
                >
                  閉じる
                </button>
              </div>
              {#if filteredAvailableSpecs.length === 0}
                <div class="spec-dropdown-empty">条件に一致する仕様がありません</div>
              {:else}
                <div class="spec-dropdown-list" role="listbox" aria-label="関連仕様の候補">
                  {#each filteredAvailableSpecs as it (it.key)}
                    <button
                      type="button"
                      class="spec-option-row"
                      role="option"
                      aria-selected="false"
                      data-testid="spec-option-{it.key}"
                      onclick={() => addSpecToIssue(it.key)}
                    >
                      <span class="spec-opt-type badge neutral">{ITEM_TYPE_JA[it.item_type] || it.item_type}</span>
                      <code class="spec-opt-key">{it.key}</code>
                      {#if it.component}
                        <span class="spec-opt-feat">{featureLabel(it.component)}</span>
                      {/if}
                      <span class="spec-opt-title" title={it.title}>{it.title}</span>
                      <span class="spec-opt-add">+ 追加</span>
                    </button>
                  {/each}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      </div>

      <div class="form-grid-2">
        <div class="form-row">
          <label for="issue-ms-select">マイルストーン</label>
          <select id="issue-ms-select" bind:value={issueMilestone}>
            <option value="">未設定</option>
            {#each overview?.milestones || [] as m (m.number)}
              <option value={String(m.number)}>{m.title}</option>
            {/each}
          </select>
        </div>
        {#if !editingIssue && overview?.projects_available && overview.projects.length > 0}
          <div class="form-row">
            <label for="issue-proj-select">Projects v2 に同時追加</label>
            <select id="issue-proj-select" bind:value={issueProjectId}>
              <option value="">追加しない</option>
              {#each overview.projects as p (p.id)}
                <option value={p.id}>{p.title}</option>
              {/each}
            </select>
          </div>
        {/if}
      </div>

      <div class="form-grid-2">
        <div class="form-row">
          <label for="issue-label-pick">ラベル</label>
          <div class="chip-picker" data-testid="issue-label-picker">
            {#if issueSelectedLabels.length > 0}
              <div class="chip-list">
                {#each issueSelectedLabels as lb (lb)}
                  <span class="picker-chip chip-label">
                    <span>{lb}</span>
                    <button
                      type="button"
                      class="chip-remove"
                      aria-label="ラベル {lb} を削除"
                      onclick={() => removeLabelFromIssue(lb)}
                    >
                      <Icon name="x" size={11} />
                    </button>
                  </span>
                {/each}
              </div>
            {/if}
            <select
              id="issue-label-pick"
              bind:value={issueLabelPickerValue}
              onchange={() => addLabelToIssue(issueLabelPickerValue)}
            >
              <option value="">+ 既存ラベルから選択</option>
              {#each availableLabels as lb (lb)}
                <option value={lb}>{lb}</option>
              {/each}
            </select>
            <div class="picker-custom-row">
              <input
                type="text"
                bind:value={customLabelInput}
                placeholder="新規ラベル名を入力"
                aria-label="新規ラベル名"
                onkeydown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    addCustomLabel();
                  }
                }}
              />
              <button type="button" class="btn secondary small" onclick={addCustomLabel} disabled={!customLabelInput.trim()}>
                追加
              </button>
            </div>
          </div>
        </div>

        <div class="form-row">
          <label for="issue-assignee-pick">担当者</label>
          <div class="chip-picker" data-testid="issue-assignee-picker">
            {#if issueSelectedAssignees.length > 0}
              <div class="chip-list">
                {#each issueSelectedAssignees as user (user)}
                  <span class="picker-chip chip-user">
                    <span>@{user}</span>
                    <button
                      type="button"
                      class="chip-remove"
                      aria-label="担当者 {user} を解除"
                      onclick={() => removeAssigneeFromIssue(user)}
                    >
                      <Icon name="x" size={11} />
                    </button>
                  </span>
                {/each}
              </div>
            {/if}
            <select
              id="issue-assignee-pick"
              bind:value={issueAssigneePickerValue}
              onchange={() => addAssigneeToIssue(issueAssigneePickerValue)}
            >
              <option value="">+ 担当者を選択</option>
              {#each availableAssignees as u (u)}
                <option value={u}>@{u}</option>
              {/each}
            </select>
            <div class="picker-custom-row">
              <input
                type="text"
                bind:value={customAssigneeInput}
                placeholder="GitHub ID を直接追加"
                aria-label="担当者 GitHub ID"
                onkeydown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    addCustomAssignee();
                  }
                }}
              />
              <button
                type="button"
                class="btn secondary small"
                onclick={addCustomAssignee}
                disabled={!customAssigneeInput.trim()}
              >
                追加
              </button>
            </div>
          </div>
        </div>
      </div>

      <div class="form-row">
        <label for="issue-body-input">説明・作業内容（Markdown）</label>
        <textarea id="issue-body-input" rows="5" bind:value={issueBody} placeholder="実装方針や完了条件などを記入してください"></textarea>
      </div>
    </div>
    <div class="modal-foot">
      <button type="button" class="btn ghost" onclick={() => (showIssueModal = false)}>キャンセル</button>
      <button type="button" class="btn primary" onclick={saveIssue} disabled={savingIssue}>
        {savingIssue ? '保存中...' : editingIssue ? '変更を保存' : 'Issue を作成'}
      </button>
    </div>
  </div>
{/if}

<!-- Close Issue Modal -->
{#if closingIssue}
  <div class="modal-backdrop" role="presentation" onclick={() => (closingIssue = null)}></div>
  <div class="modal-box modal-sm" role="dialog" aria-modal="true" aria-label="Issue をクローズ">
    <div class="modal-head">
      <h3>Issue #{closingIssue.number} をクローズ</h3>
      <button type="button" class="btn ghost small" aria-label="閉じる" onclick={() => (closingIssue = null)}>
        <Icon name="x" size={15} />
      </button>
    </div>
    <div class="modal-body">
      <p class="muted" style="margin-top:0;">GitHub では Issue の履歴を保持するため、物理削除ではなくクローズ理由を指定して終了します。</p>
      <div class="radio-group">
        <label class="radio-card">
          <input type="radio" bind:group={closeReason} value="completed" />
          <div>
            <strong>完了（completed）</strong>
            <div class="muted small-hint">実装・対応が完了した通常クローズ</div>
          </div>
        </label>
        <label class="radio-card">
          <input type="radio" bind:group={closeReason} value="not_planned" />
          <div>
            <strong>対応しない（not_planned）</strong>
            <div class="muted small-hint">重複・方針変更・見送りによるクローズ</div>
          </div>
        </label>
      </div>
    </div>
    <div class="modal-foot">
      <button type="button" class="btn ghost" onclick={() => (closingIssue = null)}>キャンセル</button>
      <button type="button" class="btn primary" onclick={confirmCloseIssue} disabled={closingBusy}>
        {closingBusy ? '処理中...' : 'クローズする'}
      </button>
    </div>
  </div>
{/if}

<!-- Create / Edit Milestone Modal -->
{#if showMilestoneModal}
  <div class="modal-backdrop" role="presentation" onclick={() => (showMilestoneModal = false)}></div>
  <div class="modal-box modal-sm" role="dialog" aria-modal="true" aria-label={editingMilestone ? 'マイルストーン編集' : '新規マイルストーン作成'}>
    <div class="modal-head">
      <h3>{editingMilestone ? `マイルストーン「${editingMilestone.title}」を編集` : '新規マイルストーンを作成'}</h3>
      <button type="button" class="btn ghost small" aria-label="閉じる" onclick={() => (showMilestoneModal = false)}>
        <Icon name="x" size={15} />
      </button>
    </div>
    <div class="modal-body">
      <div class="form-row">
        <label for="ms-title-input">マイルストーン名 <span class="req-mark">*</span></label>
        <input id="ms-title-input" type="text" bind:value={msTitle} placeholder="例: v1.0.0 または 認証基盤刷新" />
      </div>
      <div class="form-row">
        <label for="ms-due-input">目標期日（任意）</label>
        <input id="ms-due-input" type="date" bind:value={msDueOn} />
        <span class="small-hint muted">期日を設定すると「計画線先行」、空欄にすると「機能先行」マイルストーンとして管理されます。</span>
      </div>
      <div class="form-row">
        <label for="ms-desc-input">説明・リリース目標</label>
        <textarea id="ms-desc-input" rows="4" bind:value={msDesc} placeholder="このリリースの目的やスコープ方針"></textarea>
      </div>
    </div>
    <div class="modal-foot">
      <button type="button" class="btn ghost" onclick={() => (showMilestoneModal = false)}>キャンセル</button>
      <button type="button" class="btn primary" onclick={saveMilestone} disabled={savingMilestone}>
        {savingMilestone ? '保存中...' : editingMilestone ? '変更を保存' : 'マイルストーンを作成'}
      </button>
    </div>
  </div>
{/if}

<!-- Draft Release Modal -->
{#if showReleaseModal}
  <div class="modal-backdrop" role="presentation" onclick={() => (showReleaseModal = false)}></div>
  <div class="modal-box" role="dialog" aria-modal="true" aria-label="GitHub Draft Release 作成">
    <div class="modal-head">
      <h3>GitHub Release 作成</h3>
      <button type="button" class="btn ghost small" aria-label="閉じる" onclick={() => (showReleaseModal = false)}>
        <Icon name="x" size={15} />
      </button>
    </div>
    <div class="modal-body">
      <div class="form-grid-2">
        <div class="form-row">
          <label for="rel-tag-input">タグ名 <span class="req-mark">*</span></label>
          <input id="rel-tag-input" type="text" bind:value={relTag} placeholder="v1.0.0" />
        </div>
        <div class="form-row">
          <label for="rel-name-input">リリースタイトル</label>
          <input id="rel-name-input" type="text" bind:value={relName} placeholder="v1.0.0 — 品質保証リリース" />
        </div>
      </div>
      <div class="form-row">
        <label for="rel-ms-select">集計元マイルストーン</label>
        <div class="inline-action-row">
          <select id="rel-ms-select" bind:value={relMilestone}>
            <option value="">すべての Issue から集計</option>
            {#each overview?.milestones || [] as m (m.number)}
              <option value={String(m.number)}>{m.title}</option>
            {/each}
          </select>
          <button type="button" class="btn secondary small" onclick={generateReleaseNotes} disabled={generatingNotes}>
            <Icon name="sparkles" size={13} />
            {generatingNotes ? '生成中...' : '検証済仕様から自動生成'}
          </button>
        </div>
      </div>
      <div class="form-row">
        <label for="rel-body-input">リリースノート（Markdown）</label>
        <textarea id="rel-body-input" rows="9" bind:value={relBody} placeholder="上のボタンで検証済 STORY / SPEC と完了 Issue から自動生成できます"></textarea>
      </div>
      <div class="check-row">
        <label class="inline-check">
          <input type="checkbox" bind:checked={relDraft} />
          Draft（下書き）として保存する（推奨）
        </label>
        <label class="inline-check">
          <input type="checkbox" bind:checked={relPrerelease} />
          Pre-release としてマーク
        </label>
      </div>
    </div>
    <div class="modal-foot">
      <button type="button" class="btn ghost" onclick={() => (showReleaseModal = false)}>キャンセル</button>
      <button type="button" class="btn primary" onclick={saveRelease} disabled={savingRelease}>
        {savingRelease ? '作成中...' : relDraft ? 'Draft Release を作成' : 'Release を公開作成'}
      </button>
    </div>
  </div>
{/if}


{#if showStrategyModal}
  <div class="modal-backdrop" role="dialog" aria-modal="true" aria-label="リリース戦略とスコープ外判断">
    <div class="modal-panel">
      <div class="modal-head">
        <h3>
          <Icon name="target" size={16} />
          #{strategyForm.milestone_number} {strategyForm.milestone_title} — 戦略・スコープ外記録
        </h3>
        <button type="button" class="btn ghost small" onclick={() => (showStrategyModal = false)}>
          <Icon name="x" size={14} />
        </button>
      </div>
      <div class="modal-body">
        <div class="field-row two">
          <label>
            紐づく戦略テーマ / ストーリー
            <select class="dark-select" bind:value={strategyForm.strategy_key}>
              <option value="">（未紐づけ）</option>
              {#each coverageDiagnostics?.strategy_sources || [] as srcNode (srcNode.key)}
                <option value={srcNode.key}>{srcNode.key}: {srcNode.title}</option>
              {/each}
            </select>
          </label>
          <label>
            計画方式
            <select class="dark-select" bind:value={strategyForm.planning_mode}>
              <option value="time_boxed">計画線先行（期日固定・スコープ調整）</option>
              <option value="scope_boxed">機能先行（機能固定・期日調整）</option>
            </select>
          </label>
        </div>
        <label>
          計画線先行 / 機能先行の採用理由
          <textarea
            rows="2"
            placeholder="例: 展示デモ期日に合わせて必須機能のみに絞るため計画線先行を採用"
            bind:value={strategyForm.planning_rationale}
          ></textarea>
        </label>
        <div class="sub-box">
          <div class="sub-box-head">
            <span>スコープ外判断ログ (Deferred / Won't)</span>
            <button
              type="button"
              class="btn ghost small"
              onclick={() =>
                (strategyForm.deferred_items = [
                  ...strategyForm.deferred_items,
                  { title: '', category: 'deferred', reason: '', spec_key: '' },
                ])}
            >
              + 追加
            </button>
          </div>
          {#if strategyForm.deferred_items.length === 0}
            <p class="muted" style="font-size:12px;margin:0;">スコープ外項目はまだ登録されていません。</p>
          {:else}
            {#each strategyForm.deferred_items as item, idx (idx)}
              <div class="deferred-edit-row">
                <select class="dark-select" bind:value={item.category}>
                  <option value="deferred">Deferred (延期)</option>
                  <option value="wont">Won't (非対象)</option>
                </select>
                <input type="text" placeholder="対象機能・項目名 *" bind:value={item.title} />
                <input type="text" placeholder="見送り理由 *" bind:value={item.reason} />
                <button
                  type="button"
                  class="btn ghost small"
                  onclick={() =>
                    (strategyForm.deferred_items = strategyForm.deferred_items.filter((_, i) => i !== idx))}
                >
                  <Icon name="trash" size={12} />
                </button>
              </div>
            {/each}
          {/if}
        </div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn ghost" onclick={() => (showStrategyModal = false)}>キャンセル</button>
        <button type="button" class="btn primary" disabled={savingStrategy} onclick={saveReleaseStrategy}>
          {savingStrategy ? '保存中...' : '保存'}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .tasks-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    width: 100%;
    overflow: hidden;
  }
  .tasks-header {
    margin-bottom: 10px;
    padding-bottom: 8px;
    flex-shrink: 0;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .header-left,
  .header-actions {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .repo-picker {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 3px 4px 3px 10px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--panel);
  }
  .repo-picker-label {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--muted);
    white-space: nowrap;
  }
  .repo-select {
    width: auto;
    min-width: 160px;
    padding: 4px 28px 4px 9px;
    font-family: var(--mono);
    font-size: 12px;
    border-color: transparent;
    background-color: var(--bg);
  }
  .seg-control {
    display: inline-flex;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 2px;
    gap: 2px;
  }
  .seg-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 5px 10px;
    border-radius: 6px;
    border: none;
    background: transparent;
    color: var(--muted);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .seg-btn.active {
    background: var(--bg-elev);
    color: var(--text);
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.25);
  }
  .scope-notice {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    margin-bottom: 10px;
    border-radius: 8px;
    background: rgba(210, 153, 34, 0.08);
    border: 1px solid rgba(210, 153, 34, 0.28);
    font-size: 12px;
    color: var(--text);
    flex-shrink: 0;
  }
  .filter-bar {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px 12px;
    margin-bottom: 10px;
    flex-shrink: 0;
  }
  .tasks-filter-grid {
    display: grid;
    grid-template-columns: minmax(180px, 1.5fr) repeat(4, minmax(0, 1fr));
    gap: 8px;
    align-items: center;
  }
  .tasks-filter-grid > * {
    min-width: 0;
  }
  @media (max-width: 1180px) {
    .tasks-filter-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .tasks-filter-grid .search-wrap {
      grid-column: 1 / -1;
    }
  }
  .filter-meta {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .proj-link {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12px;
    font-weight: 500;
    color: var(--blue);
    padding: 3px 8px;
    border-radius: 6px;
    text-decoration: underline;
    text-underline-offset: 3px;
    text-decoration-color: rgba(88, 166, 255, 0.45);
    transition: background-color 0.14s ease, color 0.14s ease, text-decoration-color 0.14s ease;
  }
  .proj-link:hover {
    color: #79c0ff;
    background: rgba(88, 166, 255, 0.1);
    text-decoration-color: #79c0ff;
  }
  .chip-picker {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .chip-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .picker-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    max-width: 100%;
    padding: 3px 6px 3px 8px;
    border-radius: 6px;
    font-size: 12px;
    line-height: 1.3;
    border: 1px solid var(--border-strong);
    background: var(--panel-2);
    color: var(--text);
  }
  .chip-spec {
    border-color: rgba(245, 158, 11, 0.38);
    background: rgba(245, 158, 11, 0.1);
  }
  .chip-spec code {
    color: var(--amber);
    font-family: var(--mono);
    font-weight: 600;
    font-size: 11.5px;
  }
  .chip-sub {
    color: var(--muted);
    font-size: 11px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 240px;
  }
  .chip-label {
    border-color: rgba(88, 166, 255, 0.35);
    background: rgba(88, 166, 255, 0.1);
    color: #93c5fd;
  }
  .chip-user {
    border-color: rgba(63, 185, 80, 0.35);
    background: rgba(63, 185, 80, 0.1);
    color: #7ee787;
  }
  .chip-remove {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: transparent;
    border: none;
    color: var(--muted);
    padding: 2px;
    border-radius: 4px;
    cursor: pointer;
  }
  .chip-remove:hover {
    color: var(--text);
    background: rgba(255, 255, 255, 0.12);
  }
  .picker-custom-row {
    display: flex;
    gap: 6px;
    align-items: center;
  }
  .spec-filter-bar {
    display: grid;
    grid-template-columns: minmax(180px, 1fr) 110px 140px;
    gap: 6px;
    align-items: center;
  }
  .spec-search-wrap input {
    padding-top: 6px;
    padding-bottom: 6px;
    font-size: 12.5px;
  }
  .spec-filter-select {
    padding: 6px 26px 6px 8px;
    font-size: 12px;
  }
  .spec-dropdown {
    border: 1px solid var(--border-strong);
    border-radius: 8px;
    background: var(--bg-elev);
    overflow: hidden;
  }
  .spec-dropdown-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 5px 10px;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
    font-size: 11.5px;
  }
  .spec-dropdown-empty {
    padding: 14px;
    text-align: center;
    color: var(--muted);
    font-size: 12px;
  }
  .spec-dropdown-list {
    max-height: 210px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
  }
  .spec-option-row {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 8px 12px;
    border: none;
    border-bottom: 1px solid rgba(238, 240, 245, 0.04);
    background: transparent;
    color: var(--text);
    text-align: left;
    font-size: 12px;
    cursor: pointer;
    transition: background-color 140ms var(--ease-out);
  }
  .spec-option-row:last-child {
    border-bottom: none;
  }
  .spec-option-row:hover {
    background: rgba(88, 166, 255, 0.1);
  }
  .spec-opt-type {
    flex-shrink: 0;
    font-size: 10.5px;
    padding: 1px 6px;
  }
  .spec-opt-key {
    font-family: var(--mono);
    font-weight: 600;
    color: var(--amber);
    flex-shrink: 0;
    font-size: 11.5px;
  }
  .spec-opt-feat {
    flex-shrink: 0;
    font-size: 11px;
    color: var(--muted);
    padding: 1px 6px;
    border-radius: 4px;
    background: rgba(255, 255, 255, 0.04);
  }
  .spec-opt-title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .spec-opt-add {
    flex-shrink: 0;
    font-size: 11px;
    color: var(--blue);
    opacity: 0.75;
  }
  .spec-option-row:hover .spec-opt-add {
    opacity: 1;
  }
  .picker-custom-row input {
    flex: 1;
    min-width: 0;
    padding: 5px 8px;
    font-size: 12px;
  }
  .scroll-region {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .empty-state {
    padding: 28px;
    text-align: center;
    color: var(--muted);
    font-size: 13px;
  }
  .unconfigured-card {
    display: flex;
    gap: 18px;
    align-items: flex-start;
    padding: 24px;
  }
  .unconf-icon {
    width: 48px;
    height: 48px;
    border-radius: 12px;
    background: rgba(88, 166, 255, 0.12);
    border: 1px solid rgba(88, 166, 255, 0.3);
    color: var(--info);
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
  .unconf-body h3 {
    margin: 0 0 6px;
    font-size: 15px;
  }
  .unconf-body p {
    margin: 0 0 12px;
    font-size: 13px;
  }
  .unconf-features {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .mock-banner {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    padding: 10px 14px;
    border-radius: 10px;
    border: 1px solid rgba(245, 158, 11, 0.35);
    background: rgba(245, 158, 11, 0.08);
    font-size: 0.84rem;
  }
  .mock-banner-info {
    display: flex;
    align-items: center;
    gap: 8px;
    flex: 1;
    min-width: 240px;
    line-height: 1.45;
  }
  .mock-banner-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
  }
  .unconf-actions {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    margin-top: 14px;
  }
  .unconf-pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px;
    border-radius: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    font-size: 12px;
    color: var(--text);
  }
  .issue-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-bottom: 12px;
  }
  .issue-card {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    padding: 12px 14px;
    margin-bottom: 0;
    flex-wrap: wrap;
  }
  .issue-main {
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex: 1;
    min-width: 260px;
  }
  .issue-head {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .issue-state-badge {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 11px;
    font-weight: 500;
    padding: 2px 8px;
    border-radius: var(--r-sm);
  }
  .issue-state-badge.open {
    color: var(--ok);
    background: rgba(76, 195, 138, 0.12);
    border: 1px solid rgba(76, 195, 138, 0.28);
  }
  .issue-state-badge.closed {
    color: var(--text-sec);
    background: rgba(238, 240, 245, 0.06);
    border: 1px solid var(--border-strong);
  }
  .issue-state-badge.not-planned {
    color: var(--muted);
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .issue-num {
    font-family: var(--mono);
    font-size: 12px;
    color: var(--muted);
    text-decoration: none;
  }
  .issue-num:hover {
    color: var(--info);
  }
  .issue-title {
    font-size: 13.5px;
    font-weight: 600;
    color: var(--text);
  }
  .issue-meta {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .spec-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 7px;
    border-radius: 6px;
    background: rgba(240, 180, 41, 0.1);
    border: 1px solid rgba(240, 180, 41, 0.3);
    color: var(--accent);
    font-size: 11px;
    cursor: pointer;
  }
  .spec-chip code {
    font-family: var(--mono);
    font-weight: 600;
  }
  .ms-pill {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 7px;
    border-radius: 6px;
    background: rgba(88, 166, 255, 0.1);
    border: 1px solid rgba(88, 166, 255, 0.25);
    color: var(--info);
    font-size: 11px;
  }
  .label-chip {
    font-size: 11px;
    padding: 2px 6px;
    border-radius: 4px;
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
  }
  .assignee-text {
    font-size: 11.5px;
    color: var(--muted);
  }
  .issue-actions {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .project-picker {
    gap: 6px;
    padding-right: 6px;
  }
  .project-picker-inner {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .project-select {
    font-family: var(--sans);
    font-weight: 600;
    min-width: 150px;
  }
  .header-proj-link {
    font-size: 11.5px;
    padding: 2px 6px;
  }
  .board-jump-btn {
    color: var(--blue);
  }
  .proj-ctrl {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 2px 4px 2px 8px;
    border-radius: 7px;
    border: 1px solid rgba(88, 166, 255, 0.25);
    background: rgba(88, 166, 255, 0.06);
  }
  .proj-ctrl-name {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 11px;
    font-weight: 600;
    color: var(--blue);
    white-space: nowrap;
    max-width: 150px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .proj-status-select {
    width: auto;
    font-size: 11.5px;
    padding: 3px 24px 3px 8px;
  }
  .add-proj-btn {
    border: 1px dashed var(--border-strong);
    color: var(--blue);
  }
  .add-proj-btn:hover {
    border-color: var(--blue);
    background: rgba(88, 166, 255, 0.08);
  }

  /* Project Kanban Board */
  .board-summary-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    padding: 9px 12px;
    margin-bottom: 10px;
    flex-shrink: 0;
  }
  .board-summary-left,
  .board-summary-right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .board-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13.5px;
  }
  .board-layout {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding-bottom: 16px;
  }
  .kanban-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: 10px;
    align-items: start;
  }
  .kanban-col {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px;
    border-radius: 10px;
    background: rgba(255, 255, 255, 0.02);
    border: 1px solid var(--border);
    min-height: 180px;
  }
  .kanban-col-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding-bottom: 6px;
    border-bottom: 1px solid var(--border);
  }
  .kanban-col-title {
    font-size: 12.5px;
    font-weight: 700;
    color: var(--text);
  }
  .kanban-col-body {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .kanban-empty {
    padding: 18px 8px;
    text-align: center;
    color: var(--muted);
    font-size: 12px;
  }
  .kanban-card {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px;
    margin-bottom: 0;
  }
  .kanban-card-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }
  .kanban-card-title {
    font-size: 12.5px;
    font-weight: 600;
    line-height: 1.4;
    color: var(--text);
  }
  .kanban-card-meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
  }
  .kanban-card-foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    padding-top: 6px;
    border-top: 1px solid rgba(255, 255, 255, 0.05);
  }
  .kanban-card-btns {
    display: inline-flex;
    align-items: center;
    gap: 2px;
  }
  .unregistered-tray {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px 14px;
    margin-bottom: 0;
  }
  .unregistered-tray-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .unregistered-tray-head h4 {
    margin: 0;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
  }
  .unregistered-empty {
    font-size: 12px;
    color: var(--muted);
    padding: 6px 0;
  }
  .unregistered-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .unregistered-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    padding: 8px 10px;
    border-radius: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .unregistered-row-info {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    min-width: 0;
    flex: 1;
  }
  .unregistered-row-title {
    font-size: 12.5px;
    font-weight: 500;
    color: var(--text);
  }

  /* Releases & Milestones */
  .releases-layout {
    display: flex;
    flex-direction: column;
    gap: 18px;
    padding-bottom: 16px;
  }
  .section-block {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .section-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .section-head h3 {
    margin: 0;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: 14px;
  }
  .section-sub {
    font-size: 12px;
  }
  .ms-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
    gap: 12px;
  }
  .ms-card {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 14px 16px;
    margin-bottom: 0;
  }
  .ms-card-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 8px;
    flex-wrap: wrap;
  }
  .ms-title-row {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .ms-title {
    font-size: 14.5px;
    font-weight: 700;
    color: var(--text);
    text-decoration: none;
  }
  .ms-title:hover {
    color: var(--info);
  }
  .ms-due {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 11.5px;
    color: var(--muted);
  }
  .ms-desc {
    margin: 0;
    font-size: 12.5px;
    color: var(--muted);
    line-height: 1.5;
  }
  .readiness-bars {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
    padding: 10px;
    border-radius: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .bar-block {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .bar-head {
    display: flex;
    justify-content: space-between;
    font-size: 11.5px;
    color: var(--muted);
  }
  .bar-head strong {
    color: var(--text);
    font-family: var(--mono);
  }
  .bar-track {
    height: 6px;
    border-radius: 999px;
    background: var(--bg-elev);
    overflow: hidden;
  }
  .bar-fill {
    height: 100%;
    border-radius: 999px;
  }
  .bar-fill-issue {
    background: var(--info);
  }
  .bar-fill-spec {
    background: var(--ok);
  }
  .ms-specs-strip {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .ms-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    padding-top: 6px;
    border-top: 1px solid var(--border);
  }
  .danger-text {
    color: var(--ng);
  }
  .release-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .release-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    padding: 10px 14px;
    margin-bottom: 0;
    flex-wrap: wrap;
  }
  .rel-info {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .rel-tag {
    font-family: var(--mono);
    font-weight: 700;
    font-size: 12.5px;
    color: var(--accent);
  }
  .rel-name {
    font-size: 13px;
    font-weight: 600;
  }

  /* Modals */
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(5, 8, 13, 0.65);
    backdrop-filter: blur(2px);
    z-index: 60;
  }
  .modal-box {
    position: fixed;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    width: min(640px, 94vw);
    max-height: 90dvh;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-radius: 12px;
    box-shadow: 0 20px 50px rgba(0, 0, 0, 0.5);
    z-index: 70;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
  .modal-box.modal-sm {
    width: min(480px, 94vw);
  }
  .modal-head {
    padding: 14px 18px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-elev);
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .modal-head h3 {
    margin: 0;
    font-size: 14.5px;
  }
  .modal-body {
    padding: 16px 18px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .modal-foot {
    padding: 12px 18px;
    border-top: 1px solid var(--border);
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .form-row {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .form-row label {
    font-size: 12px;
    font-weight: 600;
    color: var(--text);
  }
  .req-mark {
    color: var(--ng);
  }
  .form-grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .inline-action-row {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .inline-action-row select {
    flex: 1;
  }
  .check-row {
    display: flex;
    gap: 16px;
    flex-wrap: wrap;
  }
  .inline-check {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    cursor: pointer;
  }
  .radio-group {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .radio-card {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 10px 12px;
    border-radius: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    cursor: pointer;
    font-size: 13px;
  }
  .small-hint {
    font-size: 11.5px;
  }

  .strategy-diag-banner {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 8px;
    border: 1px solid rgba(245, 158, 11, 0.35);
    background: rgba(245, 158, 11, 0.08);
    font-size: 12.5px;
  }
  .ms-strategy-box {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 8px 10px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.02);
    font-size: 12px;
  }
  .ms-strategy-head {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .ms-rationale {
    margin: 0;
    color: var(--muted);
    font-size: 12px;
    line-height: 1.4;
  }
  .deferred-mini-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .deferred-mini-list li {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .deferred-edit-row {
    display: grid;
    grid-template-columns: 140px 1fr 1.4fr auto;
    gap: 6px;
    align-items: center;
  }
  .dark-select {
    background: #141923;
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 6px 8px;
    font-size: 12.5px;
  }
  .sub-box {
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .sub-box-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 12px;
    font-weight: 600;
  }
</style>
