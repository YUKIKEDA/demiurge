<script lang="ts">
  // @relation(SPEC-021)
  // @relation(SPEC-017)
  import type { GitHubProjectV2, GitHubWorkspaceIssue, GitHubWorkspaceOverview } from '../../lib/api';
  import { FEATURE_CATALOG, featureLabel } from '../../lib/features';
  import { issueStateJa } from '../../lib/glossary';
  import DarkSelect from '../DarkSelect.svelte';
  import Icon from '../Icon.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import StatusBadge from '../ui/StatusBadge.svelte';

  interface Props {
    overview: GitHubWorkspaceOverview;
    primaryProject: GitHubProjectV2 | null;
    canManage?: boolean;
    boardIssuesCount: number;
    projectOptionsFor: (iss: GitHubWorkspaceIssue) => Array<{ id: string; name: string }>;
    onOpenSpec?: (key: string) => void;
    onOpenBoard: () => void;
    onEditIssue: (iss: GitHubWorkspaceIssue) => void;
    onCloseIssue: (iss: GitHubWorkspaceIssue) => void;
    onReopenIssue: (iss: GitHubWorkspaceIssue) => void;
    onUpdateProjectStatus: (iss: GitHubWorkspaceIssue, optionId: string) => void;
    onAddIssueToProject: (iss: GitHubWorkspaceIssue) => void;
    onRemoveIssueFromProject: (iss: GitHubWorkspaceIssue) => void;
  }

  let {
    overview,
    primaryProject,
    canManage = false,
    boardIssuesCount,
    projectOptionsFor,
    onOpenSpec,
    onOpenBoard,
    onEditIssue,
    onCloseIssue,
    onReopenIssue,
    onUpdateProjectStatus,
    onAddIssueToProject,
    onRemoveIssueFromProject,
  }: Props = $props();

  let keyword = $state('');
  let featureFilter = $state('');
  let milestoneFilter = $state('');
  let stateFilter = $state<'open' | 'closed' | 'all'>('open');
  let projectStatusFilter = $state('');

  let filteredIssues = $derived.by(() => {
    const list = overview.issues || [];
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

  function issueTone(iss: GitHubWorkspaceIssue): 'open' | 'closed' | 'not-planned' {
    if (iss.state === 'open') return 'open';
    return iss.state_reason === 'not_planned' ? 'not-planned' : 'closed';
  }

  function issueIcon(iss: GitHubWorkspaceIssue): 'circle-dot' | 'ban' | 'check-circle' {
    if (iss.state === 'open') return 'circle-dot';
    return iss.state_reason === 'not_planned' ? 'ban' : 'check-circle';
  }

  function issueStateText(iss: GitHubWorkspaceIssue): string {
    return issueStateJa(iss.state, iss.state_reason);
  }
</script>

{#if !overview.projects_available && overview.projects_reason}
  <div class="scope-notice" role="status" data-testid="projects-scope-notice">
    <Icon name="alert-triangle" size={14} class="ico-warn" />
    <span>{overview.projects_reason}</span>
  </div>
{/if}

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
    <DarkSelect
      size="sm"
      fullWidth={false}
      bind:value={featureFilter}
      ariaLabel="機能領域絞り込み"
      testId="tasks-feature-filter"
      options={[
        { value: '', label: 'すべての機能領域' },
        ...FEATURE_CATALOG.map((f) => ({ value: f.id, label: f.label })),
      ]}
    />
    <DarkSelect
      size="sm"
      fullWidth={false}
      bind:value={milestoneFilter}
      ariaLabel="マイルストーン絞り込み"
      options={[
        { value: '', label: 'すべてのマイルストーン' },
        { value: '__none__', label: '未割り当て' },
        ...overview.milestones.map((m) => ({ value: String(m.number), label: m.title })),
      ]}
    />
    <DarkSelect
      size="sm"
      fullWidth={false}
      bind:value={stateFilter}
      ariaLabel="状態絞り込み"
      options={[
        { value: 'open', label: '未完了のみ' },
        { value: 'closed', label: 'クローズ済のみ' },
        { value: 'all', label: 'すべて' },
      ]}
    />
    {#if primaryProject && primaryProject.status_options.length > 0}
      <DarkSelect
        size="sm"
        fullWidth={false}
        bind:value={projectStatusFilter}
        ariaLabel="プロジェクト状態絞り込み"
        options={[
          { value: '', label: 'プロジェクト状態: すべて' },
          { value: '__none__', label: 'プロジェクト未登録のみ' },
          ...primaryProject.status_options.map((opt) => ({ value: opt.name, label: opt.name })),
        ]}
      />
    {/if}
  </div>
  <div class="filter-meta">
    <StatusBadge tone="neutral">表示 {filteredIssues.length} / {overview.issues.length} 件</StatusBadge>
    {#if overview.projects_available && primaryProject}
      <button
        type="button"
        class="btn ghost small board-jump-btn"
        onclick={onOpenBoard}
        data-testid="open-board-shortcut-btn"
      >
        <Icon name="layers" size={12} />
        <span>「{primaryProject.title}」ボードを表示（登録済 {boardIssuesCount} 件）</span>
      </button>
    {/if}
  </div>
</div>

<div class="scroll-region">
  {#if filteredIssues.length === 0}
    <EmptyState message="条件に一致する Issue はありません。" />
  {:else}
    <div class="issue-list">
      {#each filteredIssues as iss (iss.number)}
        <article class="card issue-card" data-testid="issue-card">
          <div class="issue-main">
            <div class="issue-head">
              <StatusBadge tone={issueTone(iss)} icon={issueIcon(iss)}>
                {issueStateText(iss)}
              </StatusBadge>
              <a class="issue-num" href={iss.html_url} target="_blank" rel="noreferrer">#{iss.number}</a>
              <span class="issue-title">{iss.title}</span>
            </div>

            <div class="issue-meta">
              {#if iss.feature_component}
                <StatusBadge tone="neutral">{featureLabel(iss.feature_component)}</StatusBadge>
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
              {#each iss.labels.filter((lbl) => !iss.feature_component || featureLabel(lbl) !== featureLabel(iss.feature_component)) as lbl (lbl)}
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
                  <DarkSelect
                    size="sm"
                    fullWidth={false}
                    ariaLabel={`#${iss.number} のプロジェクトステータス`}
                    value={iss.project_item.status_id || ''}
                    disabled={!canManage}
                    onchange={(v) => onUpdateProjectStatus(iss, v)}
                    options={[
                      { value: '', label: 'ステータス未設定' },
                      ...projectOptionsFor(iss).map((opt) => ({ value: opt.id, label: opt.name })),
                    ]}
                  />
                  <button
                    type="button"
                    class="btn ghost small"
                    disabled={!canManage}
                    title={canManage
                      ? `プロジェクト「${iss.project_item.project_title || primaryProject.title}」から除外（Issue 自体は残ります）`
                      : '変更には管理者ログインが必要です'}
                    onclick={() => onRemoveIssueFromProject(iss)}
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
                  title={canManage
                    ? `プロジェクト「${primaryProject.title}」に追加`
                    : '変更には管理者ログインが必要です'}
                  onclick={() => onAddIssueToProject(iss)}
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
              onclick={() => onEditIssue(iss)}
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
                onclick={() => onCloseIssue(iss)}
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
                onclick={() => onReopenIssue(iss)}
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

<style>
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
  }
  .filter-bar {
    display: flex;
    flex-direction: column;
    gap: 8px;
    background: transparent;
    border: none;
    border-bottom: 1px solid var(--border);
    border-radius: 0;
    padding: 0 0 10px 0;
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
  .board-jump-btn {
    color: var(--blue);
  }
  .scroll-region {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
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
  .issue-num {
    font-family: var(--mono);
    font-size: var(--text-xs);
    color: var(--muted);
    text-decoration: none;
  }
  .issue-num:hover {
    color: var(--info);
  }
  .issue-title {
    font-size: var(--text-sm);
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
    font-size: var(--text-xs);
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
    font-size: var(--text-xs);
  }
  .label-chip {
    font-size: var(--text-xs);
    padding: 2px 6px;
    border-radius: 4px;
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
  }
  .assignee-text {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .issue-actions {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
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
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--blue);
    white-space: nowrap;
    max-width: 150px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .add-proj-btn {
    border: 1px dashed var(--border-strong);
    color: var(--blue);
  }
  .add-proj-btn:hover {
    border-color: var(--blue);
    background: rgba(88, 166, 255, 0.08);
  }
</style>
