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
  } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';
  import CloseIssueModal from './tasks/CloseIssueModal.svelte';
  import DraftReleaseModal from './tasks/DraftReleaseModal.svelte';
  import IssueFormModal from './tasks/IssueFormModal.svelte';
  import IssuesListView from './tasks/IssuesListView.svelte';
  import MilestoneFormModal from './tasks/MilestoneFormModal.svelte';
  import ProjectBoardView from './tasks/ProjectBoardView.svelte';
  import ReleasesPlanView from './tasks/ReleasesPlanView.svelte';
  import EmptyState from './ui/EmptyState.svelte';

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
    <IssuesListView
      {overview}
      {primaryProject}
      {canManage}
      boardIssuesCount={boardIssues.length}
      {projectOptionsFor}
      {onOpenSpec}
      onOpenBoard={() => (subView = 'board')}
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
      onBackToTasks={() => (subView = 'tasks')}
      onEditIssue={openEditIssueModal}
      onUpdateProjectStatus={updateProjectStatus}
      onAddIssueToProject={addIssueToPrimaryProject}
      onRemoveIssueFromProject={removeIssueFromProject}
    />
  {:else}
    <ReleasesPlanView
      {overview}
      {canManage}
      {onOpenSpec}
      onOpenReleaseModal={openReleaseModal}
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
  .header-proj-link {
    font-size: 11.5px;
    padding: 2px 6px;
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
    font-size: 12px;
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
</style>
