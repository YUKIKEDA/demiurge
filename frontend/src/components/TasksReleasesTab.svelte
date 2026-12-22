<script lang="ts">
  // @relation(SPEC-021)
  // @relation(SPEC-022)
  // @relation(SPEC-017)
  import {
    apiFetch,
    type GitHubMilestone,
    type GitHubProjectV2,
    type GitHubWorkspaceIssue,
    type GitHubWorkspaceOverview,
    type Item,
    type ReleaseDeferredItem,
    type ReleaseStrategy,
    type StrategyCoverageDiagnostics,
  } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';
  import CloseIssueModal from './tasks/CloseIssueModal.svelte';
  import DraftReleaseModal from './tasks/DraftReleaseModal.svelte';
  import IssueFormModal from './tasks/IssueFormModal.svelte';
  import IssuesListView from './tasks/IssuesListView.svelte';
  import FlowBottleneckView from './tasks/FlowBottleneckView.svelte';
  import MilestoneFormModal from './tasks/MilestoneFormModal.svelte';
  import ProjectBoardView from './tasks/ProjectBoardView.svelte';
  import ReleasesPlanView from './tasks/ReleasesPlanView.svelte';
  import EmptyState from './ui/EmptyState.svelte';
  import DarkSelect from './DarkSelect.svelte';
  import Modal from './ui/Modal.svelte';

  interface Props {
    initialView?: string;
    onRouteChange?: (patch: { view?: string }, replace?: boolean) => void;
    onNotify: NotifyFn;
    onOpenSpec?: (key: string) => void;
    onSelectComponent?: (comp: string) => void;
    onOpenGitHubSetup?: () => void;
    githubMockMode?: boolean;
    onHealthChanged?: () => Promise<void> | void;
    prefillSpecKey?: string;
    onConsumedPrefill?: () => void;
    canManage?: boolean;
    onRequestAdminLogin?: () => void;
  }

  let {
    initialView = '',
    onRouteChange,
    onNotify,
    onOpenSpec,
    onSelectComponent,
    onOpenGitHubSetup,
    githubMockMode = false,
    onHealthChanged,
    prefillSpecKey = '',
    onConsumedPrefill,
    canManage = false,
    onRequestAdminLogin,
  }: Props = $props();

  type TasksSubView = 'tasks' | 'board' | 'releases' | 'flow';
  function toSubView(v?: string): TasksSubView {
    return v === 'board' || v === 'releases' || v === 'flow' ? v : 'tasks';
  }
  let subView = $state<TasksSubView>('tasks');
  let flowViewRef = $state<FlowBottleneckView | null>(null);

  function switchSubView(next: TasksSubView, replace = false) {
    if (subView === next) return;
    subView = next;
    onRouteChange?.({ view: next === 'tasks' ? '' : next }, replace);
  }

  $effect(() => {
    const next = toSubView(initialView);
    if (subView !== next) {
      subView = next;
    }
  });
  let loading = $state(false);
  let togglingMock = $state(false);
  let overview = $state<GitHubWorkspaceOverview | null>(null);
  let demiItems = $state<Item[]>([]);
  let selectedRepoKey = $state('');
  let selectedProjectId = $state('');

  // Modal state
  let showIssueModal = $state(false);
  let editingIssue = $state<GitHubWorkspaceIssue | null>(null);
  let issueInitialSpecKey = $state('');

  let closingIssue = $state<GitHubWorkspaceIssue | null>(null);

  let showMilestoneModal = $state(false);
  let editingMilestone = $state<GitHubMilestone | null>(null);

  let showReleaseModal = $state(false);
  let releaseInitMilestone = $state<number | undefined>(undefined);
  let releaseInitTitle = $state('');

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

  let activeTarget = $derived.by<{ owner: string; repo: string } | null>(() => {
    if (selectedRepoKey && selectedRepoKey.includes('/')) {
      const [owner, repo] = selectedRepoKey.split('/');
      return { owner, repo };
    }
    if (overview?.active_repo) {
      return { owner: overview.active_repo.owner, repo: overview.active_repo.repo };
    }
    return null;
  });

  async function loadAll(forceRefresh = false) {
    loading = true;
    try {
      const target = selectedRepoKey.includes('/') ? selectedRepoKey.split('/') : null;
      const params = new URLSearchParams();
      if (target) {
        params.set('owner', target[0]);
        params.set('repo', target[1]);
      }
      if (forceRefresh) {
        params.set('refresh', '1');
      }
      const qs = params.toString() ? `?${params.toString()}` : '';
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
        if (subView === 'board') switchSubView('tasks', true);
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

  function openCreateIssueModal(specKey = '') {
    editingIssue = null;
    issueInitialSpecKey = specKey;
    showIssueModal = true;
  }

  function openEditIssueModal(iss: GitHubWorkspaceIssue) {
    editingIssue = iss;
    issueInitialSpecKey = '';
    showIssueModal = true;
  }

  function openCreateMilestoneModal() {
    editingMilestone = null;
    showMilestoneModal = true;
  }

  function openEditMilestoneModal(m: GitHubMilestone) {
    editingMilestone = m;
    showMilestoneModal = true;
  }

  function openReleaseModal(milestoneNum?: number, suggestedTitle?: string) {
    releaseInitMilestone = milestoneNum;
    releaseInitTitle = suggestedTitle || '';
    showReleaseModal = true;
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
      const owner = activeTarget?.owner || overview?.active_repo?.owner || '';
      const repo = activeTarget?.repo || overview?.active_repo?.repo || '';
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

  async function reopenIssue(iss: GitHubWorkspaceIssue) {
    const target = activeTarget;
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

  async function toggleMilestoneState(m: GitHubMilestone) {
    const target = activeTarget;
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
    const target = activeTarget;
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

  // --- Evidence Pack Export (Issue #25) ---
  function evidencePackUrl(format: 'html' | 'markdown' | 'json', milestoneNum?: number, title?: string): string {
    const params = new URLSearchParams({ format, download: '1' });
    const target = activeTarget;
    if (target) {
      params.set('owner', target.owner);
      params.set('repo', target.repo);
    }
    if (milestoneNum && milestoneNum > 0) {
      params.set('milestone', String(milestoneNum));
    }
    if (title && title.trim()) {
      params.set('title', title.trim());
    }
    return `/api/evidence-pack?${params.toString()}`;
  }

  function downloadEvidencePack(format: 'html' | 'markdown' | 'json', milestoneNum?: number, title?: string) {
    const url = evidencePackUrl(format, milestoneNum, title);
    const a = document.createElement('a');
    a.href = url;
    a.rel = 'noreferrer';
    document.body.appendChild(a);
    a.click();
    a.remove();
    const label = format === 'html' ? 'HTML' : format === 'markdown' ? 'Markdown' : 'JSON';
    onNotify(`リリース品質証明書（Evidence Pack / ${label}）のダウンロードを開始しました`, 'info');
  }

  function projectOptionsFor(iss: GitHubWorkspaceIssue) {
    if (!iss.project_item || !overview?.projects) return [];
    const proj = overview.projects.find((p) => p.id === iss.project_item?.project_id);
    return proj?.status_options || [];
  }
</script>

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
            <span class="picker-lbl-text">対象リポジトリ</span>
          </span>
          <DarkSelect
            size="sm"
            fullWidth={false}
            bind:value={selectedRepoKey}
            onchange={() => loadAll()}
            ariaLabel="対象リポジトリ"
            testId="repo-picker-select"
            options={overview.repos.map((r) => ({
              value: `${r.owner}/${r.repo}`,
              label: `${r.owner}/${r.repo}`,
            }))}
          />
        </label>
      {/if}
      {#if overview?.configured && overview.projects_available && primaryProject}
        <div class="repo-picker project-picker" data-testid="project-picker-wrap" title="表示・操作対象の GitHub Projects v2 ボード">
          <label class="project-picker-inner">
            <span class="repo-picker-label">
              <Icon name="layers" size={12} />
              <span class="picker-lbl-text">対象プロジェクト</span>
            </span>
            <DarkSelect
              size="sm"
              fullWidth={false}
              bind:value={selectedProjectId}
              ariaLabel="対象プロジェクト"
              testId="project-picker-select"
              options={overview.projects.map((pr) => ({ value: pr.id, label: pr.title }))}
            />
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
      <div class="ui-segmented" role="tablist" aria-label="表示モード">
        {#if overview?.configured}
          <button
            type="button"
            role="tab"
            aria-selected={subView === 'tasks'}
            class="ui-seg-btn {subView === 'tasks' ? 'active' : ''}"
            data-testid="subview-tasks-btn"
            onclick={() => switchSubView('tasks')}
          >
            <Icon name="list" size={14} />
            タスク一覧 ({overview.issues.length})
          </button>
          {#if overview.projects_available && primaryProject}
            <button
              type="button"
              role="tab"
              aria-selected={subView === 'board'}
              class="ui-seg-btn {subView === 'board' ? 'active' : ''}"
              data-testid="subview-board-btn"
              onclick={() => switchSubView('board')}
            >
              <Icon name="layers" size={14} />
              プロジェクトボード ({boardIssues.length})
            </button>
          {/if}
          <button
            type="button"
            role="tab"
            aria-selected={subView === 'releases'}
            class="ui-seg-btn {subView === 'releases' ? 'active' : ''}"
            data-testid="subview-releases-btn"
            onclick={() => switchSubView('releases')}
          >
            <Icon name="target" size={14} />
            リリース計画 ({overview.readiness.length})
          </button>
        {:else}
          <button
            type="button"
            role="tab"
            aria-selected={subView !== 'flow'}
            class="ui-seg-btn {subView !== 'flow' ? 'active' : ''}"
            data-testid="subview-tasks-btn"
            onclick={() => switchSubView('tasks')}
          >
            <Icon name="list" size={14} />
            タスク・リリース
          </button>
        {/if}
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'flow'}
          class="ui-seg-btn {subView === 'flow' ? 'active' : ''}"
          data-testid="flow-subtab-btn"
          onclick={() => switchSubView('flow')}
        >
          <Icon name="clock" size={14} />
          開発フロー分析
        </button>
      </div>

      {#if overview?.configured && subView !== 'flow'}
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
        {:else if subView === 'releases'}
          <button
            type="button"
            class="btn secondary small"
            data-testid="new-release-btn"
            disabled={!canManage}
            title={canManage ? 'リリース下書きを作成します' : 'リリースの作成には管理者ログインが必要です'}
            onclick={() => openReleaseModal()}
          >
            <Icon name="sparkles" size={14} />
            リリース下書き作成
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
      <button
        type="button"
        class="btn secondary small"
        onclick={() => (subView === 'flow' ? flowViewRef?.reload() : loadAll(true))}
        disabled={loading}
      >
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
          <span class="muted">（<code>demo-org/demiurge</code> のサンプルデータで Issues / Projects v2 / マイルストーン / リリース下書き / PR・AI 照合を操作できます）</span>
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
      <Icon name="shield-check" size={14} class="ico-muted" />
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

  {#if subView === 'flow'}
    <FlowBottleneckView bind:this={flowViewRef} {onNotify} {onSelectComponent} />
  {:else if !overview}
    <EmptyState message="読み込み中..." />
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
          <div class="unconf-pill"><Icon name="sparkles" size={13} /> 検証済仕様からのリリース下書き生成</div>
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
    <IssuesListView
      {overview}
      {primaryProject}
      {canManage}
      boardIssuesCount={boardIssues.length}
      {projectOptionsFor}
      {onOpenSpec}
      onOpenBoard={() => switchSubView('board')}
      onEditIssue={openEditIssueModal}
      onCloseIssue={(iss) => (closingIssue = iss)}
      onReopenIssue={reopenIssue}
      onUpdateProjectStatus={updateProjectStatus}
      onAddIssueToProject={addIssueToPrimaryProject}
      onRemoveIssueFromProject={removeIssueFromProject}
    />
  {:else if subView === 'board' && primaryProject}
    <ProjectBoardView
      {primaryProject}
      {canManage}
      {boardIssues}
      {unregisteredIssues}
      {boardColumns}
      {projectOptionsFor}
      {onOpenSpec}
      onBackToTasks={() => switchSubView('tasks')}
      onEditIssue={openEditIssueModal}
      onUpdateProjectStatus={updateProjectStatus}
      onAddIssueToProject={addIssueToPrimaryProject}
      onRemoveIssueFromProject={removeIssueFromProject}
    />
  {:else}
    <ReleasesPlanView
      {overview}
      {canManage}
      {releaseStrategies}
      {coverageDiagnostics}
      {onOpenSpec}
      onOpenReleaseModal={openReleaseModal}
      onOpenStrategyModal={openReleaseStrategyModal}
      onEditMilestone={openEditMilestoneModal}
      onToggleMilestoneState={toggleMilestoneState}
      onDeleteMilestone={deleteMilestone}
      onDownloadEvidencePack={downloadEvidencePack}
    />
  {/if}
</div>

{#if showIssueModal && activeTarget}
  <IssueFormModal
    {editingIssue}
    initialSpecKey={issueInitialSpecKey}
    {overview}
    {primaryProject}
    {demiItems}
    target={activeTarget}
    onClose={() => (showIssueModal = false)}
    onSaved={loadAll}
    {onNotify}
  />
{/if}

{#if closingIssue && activeTarget}
  <CloseIssueModal
    issue={closingIssue}
    target={activeTarget}
    onClose={() => (closingIssue = null)}
    onClosed={loadAll}
    {onNotify}
  />
{/if}

{#if showMilestoneModal && activeTarget}
  <MilestoneFormModal
    {editingMilestone}
    target={activeTarget}
    onClose={() => (showMilestoneModal = false)}
    onSaved={loadAll}
    {onNotify}
  />
{/if}

{#if showReleaseModal && activeTarget}
  <DraftReleaseModal
    milestones={overview?.milestones || []}
    initialMilestoneNum={releaseInitMilestone}
    suggestedTitle={releaseInitTitle}
    target={activeTarget}
    onClose={() => (showReleaseModal = false)}
    onSaved={loadAll}
    {onNotify}
    onDownloadEvidencePack={downloadEvidencePack}
  />
{/if}

{#if showStrategyModal}
  <Modal ariaLabel="リリース戦略とスコープ外判断" size="lg" onClose={() => (showStrategyModal = false)}>
    {#snippet header()}
      <h3 class="strategy-modal-title">
        <Icon name="target" size={16} />
        #{strategyForm.milestone_number} {strategyForm.milestone_title} — 戦略・スコープ外記録
      </h3>
    {/snippet}

    <div class="field-row two">
      <label class="strategy-field">
        紐づく戦略テーマ / ストーリー
        <DarkSelect
          bind:value={strategyForm.strategy_key}
          ariaLabel="紐づく戦略テーマ / ストーリー"
          options={[
            { value: '', label: '（未紐づけ）' },
            ...(coverageDiagnostics?.strategy_sources || []).map((srcNode) => ({
              value: srcNode.key,
              label: `${srcNode.key}: ${srcNode.title}`,
            })),
          ]}
        />
      </label>
      <label class="strategy-field">
        計画方式
        <DarkSelect
          bind:value={strategyForm.planning_mode}
          ariaLabel="計画方式"
          options={[
            { value: 'time_boxed', label: '計画線先行（期日固定・スコープ調整）' },
            { value: 'scope_boxed', label: '機能先行（機能固定・期日調整）' },
          ]}
        />
      </label>
    </div>
    <label class="strategy-field">
      計画線先行 / 機能先行の採用理由
      <textarea
        rows="2"
        placeholder="例: 展示デモ期日に合わせて必須機能のみに絞るため計画線先行を採用"
        bind:value={strategyForm.planning_rationale}
      ></textarea>
    </label>
    <div class="sub-box">
      <div class="sub-box-head">
        <span>スコープ外判断ログ（延期・対象外）</span>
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
        <p class="muted" style="font-size: var(--text-xs);margin:0;">スコープ外項目はまだ登録されていません。</p>
      {:else}
        {#each strategyForm.deferred_items as item, idx (idx)}
          <div class="deferred-edit-row">
            <DarkSelect
              size="sm"
              bind:value={item.category}
              ariaLabel="スコープ外区分"
              options={[
                { value: 'deferred', label: '次回以降へ延期' },
                { value: 'wont', label: '対象外' },
              ]}
            />
            <input type="text" placeholder="対象機能・項目名 *" bind:value={item.title} />
            <input type="text" placeholder="見送り理由 *" bind:value={item.reason} />
            <button
              type="button"
              class="btn ghost small"
              aria-label="スコープ外項目を削除"
              onclick={() =>
                (strategyForm.deferred_items = strategyForm.deferred_items.filter((_, i) => i !== idx))}
            >
              <Icon name="trash" size={12} />
            </button>
          </div>
        {/each}
      {/if}
    </div>

    {#snippet footer()}
      <button type="button" class="btn ghost" onclick={() => (showStrategyModal = false)}>キャンセル</button>
      <button type="button" class="btn primary" disabled={savingStrategy} onclick={saveReleaseStrategy}>
        {savingStrategy ? '保存中...' : '保存'}
      </button>
    {/snippet}
  </Modal>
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
    margin-bottom: 8px;
    padding-bottom: 6px;
    flex-shrink: 0;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .tasks-header h2 {
    font-size: var(--text-md);
    white-space: nowrap;
  }
  .header-left,
  .header-actions {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .repo-picker {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 2px 3px 2px 8px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--panel);
  }
  .repo-picker-label {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--muted);
    white-space: nowrap;
  }
  @media (max-width: 1480px) {
    .picker-lbl-text {
      position: absolute;
      width: 1px;
      height: 1px;
      padding: 0;
      margin: -1px;
      overflow: hidden;
      clip: rect(0, 0, 0, 0);
      white-space: nowrap;
      border: 0;
    }
  }
  .repo-picker :global(.ds-root) {
    min-width: 124px;
  }
  .project-picker {
    gap: 5px;
    padding-right: 5px;
  }
  .project-picker-inner {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .project-picker-inner :global(.ds-root) {
    min-width: 120px;
  }
  .proj-link {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--text-xs);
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
  .header-proj-link {
    font-size: var(--text-xs);
    padding: 2px 6px;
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
    font-size: var(--text-sm);
    margin-bottom: 10px;
    flex-shrink: 0;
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
  .scope-notice {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    margin-bottom: 10px;
    border-radius: 8px;
    background: rgba(210, 153, 34, 0.08);
    border: 1px solid rgba(210, 153, 34, 0.28);
    font-size: var(--text-xs);
    color: var(--text);
    flex-shrink: 0;
    flex-wrap: wrap;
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
    font-size: var(--text-md);
  }
  .unconf-body p {
    margin: 0 0 12px;
    font-size: var(--text-sm);
  }
  .unconf-features {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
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
    font-size: var(--text-xs);
    color: var(--text);
  }
  .strategy-modal-title {
    margin: 0;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: var(--text-base);
  }
  .field-row.two {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .strategy-field {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--text);
  }
  .deferred-edit-row {
    display: grid;
    grid-template-columns: 140px 1fr 1.4fr auto;
    gap: 6px;
    align-items: center;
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
    font-size: var(--text-xs);
    font-weight: 600;
  }
</style>
