<script lang="ts">
  // @relation(SPEC-016)
  // @relation(SPEC-020)
  import { apiFetch, type AdminStatus, type GitHubRepo } from '../../lib/api';
  import type { NotifyFn } from '../../lib/toast';
  import Icon from '../Icon.svelte';
  import StatusBadge from '../ui/StatusBadge.svelte';

  interface Props {
    adminStatus: AdminStatus;
    repos: GitHubRepo[];
    loadingRepos: boolean;
    mockMode: boolean;
    tokenSet: boolean;
    repoCount: number;
    configured: boolean;
    onReloadRepos: () => Promise<void>;
    onRefreshHealth: () => Promise<void>;
    onRequestAdminLogin?: () => void;
    onSyncNow?: () => void;
    onNotify: NotifyFn;
  }

  let {
    adminStatus,
    repos,
    loadingRepos,
    mockMode,
    tokenSet,
    repoCount,
    configured,
    onReloadRepos,
    onRefreshHealth,
    onRequestAdminLogin,
    onSyncNow,
    onNotify,
  }: Props = $props();

  let savingRepo = $state(false);
  let deletingRepoId = $state<number | null>(null);
  let mockBusy = $state(false);

  let owner = $state('');
  let repo = $state('');
  let defaultBranch = $state('main');
  let localPath = $state('');

  async function addRepo(e: SubmitEvent) {
    e.preventDefault();
    const o = owner.trim();
    const r = repo.trim();
    if (!o || !r) {
      onNotify('owner と repo を両方入力してください', 'info');
      return;
    }
    savingRepo = true;
    try {
      await apiFetch<GitHubRepo>('/api/github/repos', {
        method: 'POST',
        body: JSON.stringify({
          owner: o,
          repo: r,
          default_branch: defaultBranch.trim() || 'main',
          local_path: localPath.trim(),
        }),
      });
      owner = '';
      repo = '';
      localPath = '';
      await Promise.all([onReloadRepos(), onRefreshHealth()]);
      onNotify(`監視リポジトリ ${o}/${r} を登録しました`, 'success');
    } catch (err) {
      onNotify('リポジトリ登録失敗: ' + (err as Error).message, 'error');
    } finally {
      savingRepo = false;
    }
  }

  async function deleteRepo(gr: GitHubRepo) {
    deletingRepoId = gr.id;
    try {
      await apiFetch(`/api/github/repos/${gr.id}`, { method: 'DELETE' });
      await Promise.all([onReloadRepos(), onRefreshHealth()]);
      onNotify(`監視リポジトリ ${gr.owner}/${gr.repo} を解除しました`, 'success');
    } catch (err) {
      onNotify('リポジトリ削除失敗: ' + (err as Error).message, 'error');
    } finally {
      deletingRepoId = null;
    }
  }

  async function toggleGitHubMock(enabled: boolean, reset = false) {
    mockBusy = true;
    try {
      await apiFetch('/api/github/mock', {
        method: 'POST',
        body: JSON.stringify({ enabled, reset }),
      });
      await Promise.all([onRefreshHealth(), onReloadRepos()]);
      if (reset) {
        onNotify('GitHub モックデータを初期状態に戻しました', 'success');
      } else if (enabled) {
        onNotify('GitHub モックモードを有効にしました（demo-org/demiurge）', 'success');
      } else {
        onNotify('GitHub モックモードを終了しました', 'success');
      }
    } catch (err) {
      onNotify('モックモード切替失敗: ' + (err as Error).message, 'error');
    } finally {
      mockBusy = false;
    }
  }
</script>

<div class="pane-head">
  <h4 class="pane-title">GitHub 連携</h4>
  <p class="pane-desc">監視対象リポジトリと PR・CI 自動同期の状態を管理します。</p>
</div>

<!-- Compact status + mock toggle row -->
<div class="gh-summary-row" data-testid="github-mock-section">
  <div class="gh-summary-stats">
    <div class="gh-stat">
      <span class="gh-stat-lbl">サーバー GitHub 認証</span>
      <span class="gh-stat-val {tokenSet || mockMode ? 'ico-ok' : 'ico-muted'}">
        {mockMode ? 'モック有効' : tokenSet ? '設定済' : '未設定'}
      </span>
    </div>
    <div class="gh-stat">
      <span class="gh-stat-lbl">監視対象</span>
      <span class="gh-stat-val">
        {mockMode ? 'demo-org/demiurge' : `${repoCount} 件`}
      </span>
    </div>
  </div>
  <div class="gh-summary-actions">
    {#if configured && onSyncNow}
      <button type="button" class="btn secondary small" onclick={onSyncNow}>
        <Icon name="refresh" size={12} />
        今すぐ同期
      </button>
    {/if}
    {#if mockMode}
      <button
        type="button"
        class="btn ghost small"
        data-testid="modal-reset-github-mock-btn"
        disabled={mockBusy || !adminStatus.can_manage}
        onclick={() => toggleGitHubMock(true, true)}
      >
        初期化
      </button>
      <button
        type="button"
        class="btn secondary small"
        data-testid="modal-disable-github-mock-btn"
        disabled={mockBusy || !adminStatus.can_manage}
        onclick={() => toggleGitHubMock(false)}
      >
        モック終了
      </button>
    {:else}
      <button
        type="button"
        class="btn ghost small"
        data-testid="modal-enable-github-mock-btn"
        disabled={mockBusy || !adminStatus.can_manage}
        title={adminStatus.can_manage ? 'オフラインで Issues / PR / リリースを検証します' : '管理者ログインが必要です'}
        onclick={() => toggleGitHubMock(true)}
      >
        <Icon name="flask" size={12} />
        モック有効化
      </button>
    {/if}
  </div>
</div>

<!-- Watched Repositories -->
<section class="gh-section">
  <div class="section-head-row">
    <h5 class="gh-h5">監視リポジトリ一覧</h5>
    {#if adminStatus.can_manage}
      <StatusBadge tone="ok" testId="admin-mode-badge">編集可能</StatusBadge>
    {:else}
      <StatusBadge tone="neutral">閲覧専用</StatusBadge>
    {/if}
  </div>

  <div class="gh-repo-list">
    {#if loadingRepos}
      <p class="muted repo-empty">読み込み中...</p>
    {:else if repos.length === 0}
      <p class="muted repo-empty">登録済みの監視リポジトリはまだありません。</p>
    {:else}
      {#each repos as r (r.id)}
        <div class="gh-repo-row" data-testid="watched-repo-row">
          <div class="gh-repo-name">
            <code>{r.owner}/{r.repo}</code>
            <span class="repo-branch">{r.default_branch}</span>
            {#if r.local_path && adminStatus.can_manage}
              <span class="muted gh-local-path">{r.local_path}</span>
            {/if}
          </div>
          {#if adminStatus.can_manage}
            <button
              type="button"
              class="btn ghost small danger-icon-btn"
              disabled={deletingRepoId === r.id}
              onclick={() => deleteRepo(r)}
              aria-label="{r.owner}/{r.repo} を削除"
            >
              <Icon name="trash" size={12} />
              削除
            </button>
          {/if}
        </div>
      {/each}
    {/if}
  </div>

  {#if adminStatus.can_manage}
    <form class="gh-repo-form" onsubmit={addRepo} data-testid="admin-repo-form">
      <div class="gh-repo-row-top">
        <label class="gh-field">
          <span>オーナー (Owner)</span>
          <input type="text" bind:value={owner} placeholder="例: YUKIKEDA" aria-label="GitHub オーナー" />
        </label>
        <label class="gh-field">
          <span>リポジトリ名 (Repo)</span>
          <input type="text" bind:value={repo} placeholder="例: demiurge" aria-label="GitHub リポジトリ名" />
        </label>
        <label class="gh-field">
          <span>既定ブランチ</span>
          <input type="text" bind:value={defaultBranch} placeholder="main" aria-label="既定ブランチ" />
        </label>
      </div>
      <div class="gh-repo-row-bottom">
        <label class="gh-field">
          <span>ローカル Git パス（任意）</span>
          <input type="text" bind:value={localPath} placeholder="例: /path/to/repo" aria-label="ローカルGitパス" />
        </label>
        <button type="submit" class="btn small" disabled={savingRepo}>
          {savingRepo ? '登録中...' : '追加'}
        </button>
      </div>
    </form>
  {:else}
    <div class="readonly-gate" data-testid="admin-auth-gate">
      <span class="muted">追加・削除・モック切替を行うには管理者認証が必要です。</span>
      {#if onRequestAdminLogin}
        <button type="button" class="btn secondary small" onclick={onRequestAdminLogin}>
          管理者認証を開く
        </button>
      {/if}
    </div>
  {/if}
</section>

<style>
  .pane-head {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .pane-title {
    margin: 0;
    font-size: var(--text-md);
    font-weight: 600;
    color: var(--text);
  }
  .pane-desc {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--muted);
  }
  .gh-summary-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    padding: 12px 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
  }
  .gh-summary-stats {
    display: flex;
    align-items: center;
    gap: 20px;
    flex-wrap: wrap;
  }
  .gh-stat {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .gh-stat-lbl {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .gh-stat-val {
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text);
  }
  .gh-summary-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .gh-section {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .section-head-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .gh-h5 {
    margin: 0;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text);
  }
  .gh-repo-list {
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    background: var(--bg);
    overflow: hidden;
  }
  .repo-empty {
    margin: 0;
    padding: 14px 12px;
    font-size: var(--text-sm);
  }
  .gh-repo-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 10px 12px;
    border-bottom: 1px solid var(--border);
  }
  .gh-repo-row:last-child {
    border-bottom: none;
  }
  .gh-repo-name {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    flex-wrap: wrap;
    font-size: var(--text-sm);
  }
  .repo-branch {
    font-size: var(--text-xs);
    color: var(--muted);
    font-family: var(--mono);
  }
  .gh-local-path {
    font-size: var(--text-xs);
    font-family: var(--mono);
  }
  .danger-icon-btn:hover:not(:disabled) {
    color: var(--red);
  }
  .gh-repo-form {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .gh-repo-row-top {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 108px;
    gap: 8px;
    align-items: end;
  }
  .gh-repo-row-bottom {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: end;
  }
  .gh-field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  .gh-field span {
    font-size: var(--text-xs);
    color: var(--muted);
    font-weight: 500;
  }
  @media (max-width: 680px) {
    .gh-repo-row-top,
    .gh-repo-row-bottom {
      grid-template-columns: 1fr;
    }
  }
  .readonly-gate {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    padding: 10px 12px;
    border-radius: var(--r-sm);
    background: var(--panel-2);
    font-size: var(--text-xs);
  }
</style>
