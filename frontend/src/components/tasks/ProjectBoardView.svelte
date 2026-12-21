<script lang="ts">
  // @relation(SPEC-021)
  // @relation(SPEC-017)
  import type { GitHubProjectV2, GitHubWorkspaceIssue } from '../../lib/api';
  import { featureLabel } from '../../lib/features';
  import { issueStateJa } from '../../lib/glossary';
  import DarkSelect from '../DarkSelect.svelte';
  import Icon from '../Icon.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import StatusBadge from '../ui/StatusBadge.svelte';

  interface BoardColumn {
    id: string;
    name: string;
    issues: GitHubWorkspaceIssue[];
  }

  interface Props {
    primaryProject: GitHubProjectV2;
    canManage?: boolean;
    boardIssues: GitHubWorkspaceIssue[];
    unregisteredIssues: GitHubWorkspaceIssue[];
    boardColumns: BoardColumn[];
    projectOptionsFor: (iss: GitHubWorkspaceIssue) => Array<{ id: string; name: string }>;
    onOpenSpec?: (key: string) => void;
    onBackToTasks: () => void;
    onEditIssue: (iss: GitHubWorkspaceIssue) => void;
    onUpdateProjectStatus: (iss: GitHubWorkspaceIssue, optionId: string) => void | Promise<void>;
    onAddIssueToProject: (iss: GitHubWorkspaceIssue) => void;
    onRemoveIssueFromProject: (iss: GitHubWorkspaceIssue) => void;
  }

  let {
    primaryProject,
    canManage = false,
    boardIssues,
    unregisteredIssues,
    boardColumns,
    projectOptionsFor,
    onOpenSpec,
    onBackToTasks,
    onEditIssue,
    onUpdateProjectStatus,
    onAddIssueToProject,
    onRemoveIssueFromProject,
  }: Props = $props();

  function issueTone(iss: GitHubWorkspaceIssue): 'open' | 'closed' | 'not-planned' {
    if (iss.state === 'open') return 'open';
    return iss.state_reason === 'not_planned' ? 'not-planned' : 'closed';
  }

  function issueStateText(iss: GitHubWorkspaceIssue): string {
    return issueStateJa(iss.state, iss.state_reason);
  }

  async function moveCardAndRefocus(iss: GitHubWorkspaceIssue, optionId: string, dir: 'prev' | 'next') {
    await onUpdateProjectStatus(iss, optionId);
    if (typeof document === 'undefined') return;
    requestAnimationFrame(() => {
      const target =
        document.querySelector<HTMLButtonElement>(`button[data-board-move="${iss.number}-${dir}"]:not(:disabled)`) ||
        document.querySelector<HTMLButtonElement>(`button[data-board-move^="${iss.number}-"]:not(:disabled)`);
      target?.focus();
    });
  }
</script>

<div class="card board-summary-bar" data-testid="project-board-summary">
  <div class="board-summary-left">
    <span class="board-title">
      <Icon name="layers" size={15} class="ico-info" />
      <strong>{primaryProject.title}</strong>
    </span>
    <StatusBadge tone="neutral">ボード登録済 {boardIssues.length} 件</StatusBadge>
    <StatusBadge tone="neutral">未登録 Issue {unregisteredIssues.length} 件</StatusBadge>
  </div>
  <div class="board-summary-right">
    <button type="button" class="btn ghost small" onclick={onBackToTasks}>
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
          <StatusBadge tone="neutral">{col.issues.length}</StatusBadge>
        </div>
        <div class="kanban-col-body">
          {#if col.issues.length === 0}
            <EmptyState message="該当 Issue なし" compact card={false} />
          {:else}
            {#each col.issues as iss (iss.number)}
              <article class="card kanban-card" data-testid="kanban-card">
                <div class="kanban-card-top">
                  <a class="issue-num" href={iss.html_url} target="_blank" rel="noreferrer">#{iss.number}</a>
                  <StatusBadge tone={issueTone(iss)}>{issueStateText(iss)}</StatusBadge>
                </div>
                <div class="kanban-card-title">{iss.title}</div>
                <div class="kanban-card-meta">
                  {#if iss.feature_component}
                    <StatusBadge tone="neutral">{featureLabel(iss.feature_component)}</StatusBadge>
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
                  {#each [projectOptionsFor(iss)] as opts}
                    {@const optIdx = opts.findIndex((o) => o.id === (iss.project_item?.status_id || ''))}
                    <div class="kanban-card-status-row">
                      <DarkSelect
                        size="sm"
                        ariaLabel={`#${iss.number} のプロジェクトステータス`}
                        value={iss.project_item?.status_id || ''}
                        disabled={!canManage}
                        onchange={(v) => onUpdateProjectStatus(iss, v)}
                        options={[
                          { value: '', label: 'ステータス未設定' },
                          ...opts.map((opt) => ({ value: opt.id, label: opt.name })),
                        ]}
                      />
                    </div>
                    <div class="kanban-card-actions-row">
                      <div class="kanban-card-moves">
                        {#if canManage && opts.length > 1}
                          <button
                            type="button"
                            class="btn ghost small"
                            data-board-move={`${iss.number}-prev`}
                            disabled={optIdx <= 0}
                            aria-label={`#${iss.number} を前の列へ移動`}
                            title="前の列へ移動"
                            onclick={() => opts[optIdx - 1] && moveCardAndRefocus(iss, opts[optIdx - 1].id, 'prev')}
                          >←</button>
                          <button
                            type="button"
                            class="btn ghost small"
                            data-board-move={`${iss.number}-next`}
                            disabled={optIdx < 0 || optIdx >= opts.length - 1}
                            aria-label={`#${iss.number} を次の列へ移動`}
                            title="次の列へ移動"
                            onclick={() => opts[optIdx + 1] && moveCardAndRefocus(iss, opts[optIdx + 1].id, 'next')}
                          >→</button>
                        {/if}
                      </div>
                      <div class="kanban-card-btns">
                        <button
                          type="button"
                          class="btn ghost small"
                          disabled={!canManage}
                          title={canManage ? 'Issue を編集' : '編集には管理者ログインが必要です'}
                          onclick={() => onEditIssue(iss)}
                        >
                          <Icon name="pencil" size={11} />
                        </button>
                        <button
                          type="button"
                          class="btn ghost small"
                          disabled={!canManage}
                          title={canManage
                            ? `「${primaryProject.title}」から除外（Issue 自体は残ります）`
                            : '変更には管理者ログインが必要です'}
                          onclick={() => onRemoveIssueFromProject(iss)}
                        >
                          <Icon name="x" size={11} />
                        </button>
                      </div>
                    </div>
                  {/each}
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
              <StatusBadge tone={issueTone(iss)}>{issueStateText(iss)}</StatusBadge>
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
              onclick={() => onAddIssueToProject(iss)}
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

<style>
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
    font-size: var(--text-sm);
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
  .scroll-region {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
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
    font-size: var(--text-sm);
    font-weight: 700;
    color: var(--text);
  }
  .kanban-col-body {
    display: flex;
    flex-direction: column;
    gap: 8px;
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
    font-size: var(--text-sm);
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
    flex-direction: column;
    gap: 4px;
    padding-top: 6px;
    border-top: 1px solid rgba(255, 255, 255, 0.05);
  }
  .kanban-card-status-row {
    width: 100%;
    min-width: 0;
  }
  .kanban-card-actions-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 4px;
  }
  .kanban-card-moves {
    display: inline-flex;
    align-items: center;
    gap: 2px;
  }
  .kanban-card-btns {
    display: inline-flex;
    align-items: center;
    gap: 2px;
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
  .assignee-text {
    font-size: var(--text-xs);
    color: var(--muted);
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
    font-size: var(--text-sm);
  }
  .unregistered-empty {
    font-size: var(--text-xs);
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
    font-size: var(--text-sm);
    font-weight: 500;
    color: var(--text);
  }
  .small-hint {
    font-size: var(--text-xs);
  }
</style>
