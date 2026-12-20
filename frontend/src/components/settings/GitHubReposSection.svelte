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

<!-- Read-only server integration status for all users -->
<section class="gh-section">
  <div class="gh-status-grid">
    <div class="gh-stat-item">
      <span class="gh-stat-label">サーバー GitHub 認証</span>
      <span class="gh-stat-val {tokenSet || mockMode ? 'ico-ok' : 'ico-warn'}">
        <Icon name={tokenSet || mockMode ? 'check-circle' : 'alert-triangle'} size={13} />
        {mockMode ? 'モックモード有効' : tokenSet ? '設定済' : '未設定（サーバー管理者設定）'}
      </span>
    </div>
    <div class="gh-stat-item">
      <span class="gh-stat-label">監視リポジトリ</span>
      <span class="gh-stat-val {repoCount > 0 || mockMode ? 'ico-ok' : 'ico-warn'}">
        <Icon name={repoCount > 0 || mockMode ? 'check-circle' : 'alert-triangle'} size={13} />
        {mockMode ? 'demo-org/demiurge (モック)' : `${repoCount} 件登録済`}
      </span>
    </div>
  </div>
  {#if mockMode}
    <div class="gh-banner mock">
      <Icon name="flask" size={14} />
      <span>GitHub モックモードが有効です。トークンなしで Issues / Projects v2 / マイルストーン / リリース下書き / PR・AI 照合を確認できます。</span>
    </div>
  {:else if configured}
    <div class="gh-banner ok">
      <Icon name="check-circle" size={14} />
      <span>GitHub PR / CI 自動同期が有効です。</span>
    </div>
  {/if}
</section>

<!-- Offline GitHub Mock Mode -->
<section class="gh-section gh-mock-card" data-testid="github-mock-section">
  <div class="gh-mock-row">
    <div class="gh-mock-text">
      <Icon name="flask" size={13} class="ico-warn" />
      <span>
        <strong>オフライン動作確認（GitHub モック）</strong>
        <span class="muted"> — トークンなしで Issues / Projects / リリース / PR・AI 照合を操作</span>
      </span>
    </div>
    <div class="gh-mock-actions">
      {#if mockMode}
        <StatusBadge tone="warn" testId="modal-mock-active-badge">動作中</StatusBadge>
        <button
          type="button"
          class="btn secondary small"
          data-testid="modal-reset-github-mock-btn"
          disabled={mockBusy || !adminStatus.can_manage}
          title={adminStatus.can_manage ? 'モックデータを初期化します' : 'モック操作には管理者ログインが必要です'}
          onclick={() => toggleGitHubMock(true, true)}
        >
          <Icon name="refresh" size={12} />
          初期化
        </button>
        <button
          type="button"
          class="btn ghost small"
          data-testid="modal-disable-github-mock-btn"
          disabled={mockBusy || !adminStatus.can_manage}
          title={adminStatus.can_manage ? 'モックモードを終了します' : 'モック操作には管理者ログインが必要です'}
          onclick={() => toggleGitHubMock(false)}
        >
          終了
        </button>
      {:else}
        <button
          type="button"
          class="btn secondary small"
          data-testid="modal-enable-github-mock-btn"
          disabled={mockBusy || !adminStatus.can_manage}
          title={adminStatus.can_manage ? 'モックモードを有効化します' : 'モックモードの切替には管理者ログインが必要です'}
          onclick={() => toggleGitHubMock(true)}
        >
          <Icon name="flask" size={12} />
          {mockBusy ? '切替中...' : 'モック有効化'}
        </button>
      {/if}
    </div>
  </div>
</section>

<!-- Watched Repositories -->
<section class="gh-section">
  <div class="section-head-row">
    <h4 class="gh-h4">
      <Icon name="folder" size={13} class="ico-muted" />
      監視リポジトリ一覧
    </h4>
    {#if adminStatus.can_manage}
      <StatusBadge tone="ok" testId="admin-mode-badge">
        {adminStatus.auth_method === 'proxy_sso' ? `管理者 SSO (${adminStatus.user || 'admin'})` : '管理者認証済'}
      </StatusBadge>
    {:else}
      <StatusBadge tone="neutral">
        {adminStatus.auth_method === 'proxy_sso' && adminStatus.user ? `${adminStatus.user}（閲覧専用）` : '閲覧専用'}
      </StatusBadge>
    {/if}
  </div>

  <div class="gh-repo-list">
    {#if loadingRepos}
      <p class="muted mb-0 mt-0">読み込み中...</p>
    {:else if repos.length === 0}
      <p class="muted mb-0 mt-0">登録済みの監視リポジトリはまだありません。</p>
    {:else}
      {#each repos as r (r.id)}
        <div class="gh-repo-row" data-testid="watched-repo-row">
          <div class="gh-repo-name">
            <Icon name="git-branch" size={13} class="ico-muted" />
            <code>{r.owner}/{r.repo}</code>
            <StatusBadge tone="neutral">{r.default_branch}</StatusBadge>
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
              title="この監視リポジトリを解除"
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
      <input type="text" bind:value={owner} placeholder="owner (例: YUKIKEDA)" aria-label="GitHub オーナー" />
      <input type="text" bind:value={repo} placeholder="repo (例: demiurge)" aria-label="GitHub リポジトリ名" />
      <input type="text" bind:value={defaultBranch} placeholder="main" aria-label="既定ブランチ" />
      <input type="text" bind:value={localPath} placeholder="ローカルGitパス (任意)" aria-label="ローカルGitパス" />
      <button type="submit" class="btn small" disabled={savingRepo}>
        <Icon name="plus" size={13} />
        {savingRepo ? '登録中...' : '追加'}
      </button>
    </form>
  {/if}
</section>

<style>
  .gh-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .section-head-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .gh-h4 {
    margin: 0;
    font-size: var(--text-sm);
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text);
  }
  .gh-status-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  @media (max-width: 560px) {
    .gh-status-grid {
      grid-template-columns: 1fr;
    }
  }
  .gh-stat-item {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 8px 11px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .gh-stat-label {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .gh-stat-val {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--text-xs);
    font-weight: 700;
  }
  .gh-banner {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 8px 11px;
    border-radius: 7px;
    font-size: var(--text-xs);
    line-height: 1.45;
  }
  .gh-banner.mock {
    align-items: center;
    padding: 9px 12px;
    border-radius: 8px;
    background: rgba(245, 158, 11, 0.1);
    border: 1px solid rgba(245, 158, 11, 0.32);
    color: var(--text);
    font-size: var(--text-sm);
  }
  .gh-banner.ok {
    background: rgba(63, 185, 80, 0.1);
    border: 1px solid rgba(63, 185, 80, 0.35);
    color: #7ee787;
  }
  .gh-mock-card {
    padding: 9px 12px;
    border-radius: 9px;
    border: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.02);
  }
  .gh-mock-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .gh-mock-text {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: var(--text-xs);
    flex: 1;
    min-width: 240px;
  }
  .gh-mock-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }
  .gh-repo-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 8px 11px;
    font-size: var(--text-xs);
    max-height: 150px;
    overflow-y: auto;
  }
  .gh-repo-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .gh-repo-name {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .gh-local-path {
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
  .danger-icon-btn {
    color: #ff7b72;
    border-color: rgba(248, 81, 73, 0.3);
  }
  .danger-icon-btn:hover:not(:disabled) {
    background: rgba(248, 81, 73, 0.14);
    border-color: rgba(248, 81, 73, 0.55);
    color: #ffa198;
  }
  .gh-repo-form {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr)) auto;
    gap: 7px;
    align-items: center;
  }
  @media (max-width: 680px) {
    .gh-repo-form {
      grid-template-columns: 1fr 1fr;
    }
    .gh-repo-form button {
      grid-column: 1 / -1;
    }
  }
</style>
