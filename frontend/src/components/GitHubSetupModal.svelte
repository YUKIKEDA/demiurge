<script lang="ts">
  // @relation(SPEC-016)
  import { apiFetch, type GitHubRepo, type HealthInfo } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
  import Icon from './Icon.svelte';

  interface Props {
    health: HealthInfo | null;
    onClose: () => void;
    onNotify: (msg: string) => void;
    onRefreshHealth: () => Promise<void>;
    onSyncNow: () => Promise<void>;
  }

  let { health, onClose, onNotify, onRefreshHealth, onSyncNow }: Props = $props();

  let repos = $state<GitHubRepo[]>([]);
  let loadingRepos = $state(true);
  let savingRepo = $state(false);
  let refreshing = $state(false);

  let owner = $state('');
  let repoName = $state('');
  let defaultBranch = $state('main');
  let localPath = $state('');

  $effect(() => {
    loadRepos();
  });

  function handleEscapeKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
    }
  }

  $effect(() => {
    window.addEventListener('keydown', handleEscapeKey);
    return () => window.removeEventListener('keydown', handleEscapeKey);
  });

  async function loadRepos() {
    loadingRepos = true;
    try {
      repos = await apiFetch<GitHubRepo[]>('/api/github/repos');
    } catch (e) {
      onNotify('監視リポジトリ一覧の取得失敗: ' + (e as Error).message);
    } finally {
      loadingRepos = false;
    }
  }

  async function addRepo(e: SubmitEvent) {
    e.preventDefault();
    if (!owner.trim() || !repoName.trim()) {
      onNotify('owner と repo を入力してください');
      return;
    }
    savingRepo = true;
    try {
      await apiFetch('/api/github/repos', {
        method: 'POST',
        body: JSON.stringify({
          owner: owner.trim(),
          repo: repoName.trim(),
          default_branch: defaultBranch.trim() || 'main',
          local_path: localPath.trim(),
        }),
      });
      owner = '';
      repoName = '';
      localPath = '';
      onNotify('監視リポジトリを登録しました');
      await loadRepos();
      await onRefreshHealth();
    } catch (err) {
      onNotify('リポジトリ登録失敗: ' + (err as Error).message);
    } finally {
      savingRepo = false;
    }
  }

  async function recheckStatus() {
    refreshing = true;
    try {
      await Promise.all([onRefreshHealth(), loadRepos()]);
      onNotify('GitHub 連携状態を再確認しました');
    } finally {
      refreshing = false;
    }
  }
</script>

<div class="gh-backdrop" role="presentation" onclick={onClose}></div>
<div
  class="gh-modal"
  role="dialog"
  aria-modal="true"
  aria-labelledby="gh-setup-title"
>
  <div class="gh-modal-header">
    <div class="gh-title-wrap">
      <Icon name="git-branch" size={18} class={health?.github_configured ? 'ico-ok' : 'ico-warn'} />
      <h3 id="gh-setup-title" class="mt-0 mb-0">{GLOSSARY.githubSetup.label}</h3>
      <span class="badge {health?.github_configured ? 'ok' : 'warn'}">
        {health?.github_configured ? '接続可能' : '要設定'}
      </span>
    </div>
    <button type="button" class="btn ghost small" onclick={onClose} aria-label="閉じる">
      <Icon name="x" size={14} />
      閉じる
    </button>
  </div>

  <div class="gh-modal-body">
    <!-- 1. Current status & reason -->
    <section class="gh-section">
      <div class="gh-status-grid">
        <div class="gh-stat-item">
          <span class="gh-stat-label">GITHUB_TOKEN</span>
          <span class="gh-stat-val {health?.github_token_set ? 'ico-ok' : 'ico-warn'}">
            <Icon name={health?.github_token_set ? 'check-circle' : 'alert-triangle'} size={14} />
            {health?.github_token_set ? '検出済' : '未検出'}
          </span>
        </div>
        <div class="gh-stat-item">
          <span class="gh-stat-label">監視リポジトリ</span>
          <span class="gh-stat-val {repos.length > 0 ? 'ico-ok' : 'ico-warn'}">
            <Icon name={repos.length > 0 ? 'check-circle' : 'alert-triangle'} size={14} />
            {repos.length} 件登録済
          </span>
        </div>
      </div>

      {#if health?.github_configured}
        <div class="gh-banner ok">
          <Icon name="check-circle" size={15} />
          <span>アウトバウンド ETag Polling による GitHub PR / CI 同期が利用可能です。</span>
        </div>
      {:else}
        <div class="gh-banner warn" role="status">
          <Icon name="alert-triangle" size={15} />
          <div>
            <strong>未設定の理由:</strong>
            <span>
              {health?.github_reason || '環境変数 GITHUB_TOKEN または監視リポジトリの設定が完了していません。'}
            </span>
          </div>
        </div>
      {/if}
    </section>

    <!-- 2. Token setup instructions -->
    <section class="gh-section">
      <h4 class="gh-subhead">
        <Icon name="terminal" size={14} class="ico-muted" />
        認証トークン設定手順（Webhook不要・アウトバウンド通信のみ）
      </h4>
      <p class="muted gh-desc">
        以下のいずれかの方法で Personal Access Token（<code>repo</code> / <code>checks:read</code> 権限）を設定し、Demiurge を再起動してください。
      </p>
      <div class="gh-guides">
        <div class="gh-guide-box">
          <div class="gh-guide-title">1. 環境変数 <code>GITHUB_TOKEN</code></div>
          <pre class="gh-code"># PowerShell
$env:GITHUB_TOKEN = "ghp_xxxxxxxxxxxxxxxxxxxx"
# bash / zsh
export GITHUB_TOKEN="ghp_xxxxxxxxxxxxxxxxxxxx"</pre>
        </div>
        <div class="gh-guide-box">
          <div class="gh-guide-title">2. プロジェクト直下の <code>.env</code></div>
          <pre class="gh-code">GITHUB_TOKEN=ghp_xxxxxxxxxxxxxxxxxxxx</pre>
        </div>
        <div class="gh-guide-box">
          <div class="gh-guide-title">3. 設定ファイル <code>demi.yaml</code></div>
          <pre class="gh-code">github_token: ghp_xxxxxxxxxxxxxxxxxxxx
github_poll_interval: 60s</pre>
        </div>
      </div>
    </section>

    <!-- 3. Monitored Repository Registration & List -->
    <section class="gh-section">
      <h4 class="gh-subhead">
        <Icon name="folder" size={14} class="ico-muted" />
        監視リポジトリの登録・一覧（<code>/api/github/repos</code>）
      </h4>
      <form class="gh-repo-form" onsubmit={addRepo}>
        <input
          type="text"
          bind:value={owner}
          placeholder="owner (例: YUKIKEDA)"
          aria-label="GitHub オーナー"
          required
        />
        <input
          type="text"
          bind:value={repoName}
          placeholder="repo (例: demiurge)"
          aria-label="GitHub リポジトリ名"
          required
        />
        <input
          type="text"
          bind:value={defaultBranch}
          placeholder="デフォルトブランチ (main)"
          aria-label="デフォルトブランチ"
        />
        <input
          type="text"
          bind:value={localPath}
          placeholder="ローカルGitパス (任意)"
          aria-label="ローカルGitパス"
        />
        <button type="submit" class="btn small" disabled={savingRepo}>
          <Icon name="plus" size={13} />
          {savingRepo ? '登録中...' : 'リポジトリを登録'}
        </button>
      </form>

      <div class="gh-repo-list">
        {#if loadingRepos}
          <div class="muted gh-empty">読み込み中...</div>
        {:else if repos.length === 0}
          <div class="muted gh-empty">登録済みの監視リポジトリはまだありません。</div>
        {:else}
          {#each repos as rp (rp.id)}
            <div class="gh-repo-row">
              <div class="gh-repo-name">
                <Icon name="git-branch" size={13} class="ico-muted" />
                <code>{rp.owner}/{rp.repo}</code>
                <span class="badge neutral">{rp.default_branch}</span>
              </div>
              {#if rp.local_path}
                <span class="muted gh-local-path">{rp.local_path}</span>
              {/if}
            </div>
          {/each}
        {/if}
      </div>
    </section>
  </div>

  <div class="gh-modal-footer">
    <button type="button" class="btn secondary small" onclick={recheckStatus} disabled={refreshing}>
      <Icon name="refresh" size={13} class={refreshing ? 'spin' : ''} />
      設定状態を再確認
    </button>
    <div class="gh-footer-right">
      {#if health?.github_configured}
        <button
          type="button"
          class="btn small"
          onclick={async () => {
            await onSyncNow();
          }}
        >
          <Icon name="refresh" size={13} />
          今すぐ同期
        </button>
      {/if}
      <button type="button" class="btn ghost small" onclick={onClose}>閉じる</button>
    </div>
  </div>
</div>

<style>
  .gh-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.62);
    z-index: 50;
  }
  .gh-modal {
    position: fixed;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    width: min(720px, 94vw);
    max-height: 86vh;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    z-index: 55;
    display: flex;
    flex-direction: column;
    box-shadow: 0 20px 56px rgba(0, 0, 0, 0.65);
  }
  .gh-modal-header {
    padding: 14px 18px;
    border-bottom: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
  }
  .gh-title-wrap {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .gh-modal-body {
    padding: 16px 18px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .gh-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .gh-status-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .gh-stat-item {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .gh-stat-label {
    font-size: 12px;
    font-family: var(--mono);
    color: var(--muted);
  }
  .gh-stat-val {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12.5px;
    font-weight: 600;
  }
  .gh-banner {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 6px;
    font-size: 12.5px;
    line-height: 1.5;
  }
  .gh-banner.warn {
    background: rgba(245, 158, 11, 0.1);
    border: 1px solid rgba(245, 158, 11, 0.35);
    color: #fcd34d;
  }
  .gh-banner.ok {
    background: rgba(63, 185, 80, 0.1);
    border: 1px solid rgba(63, 185, 80, 0.35);
    color: #86efac;
  }
  .gh-subhead {
    margin: 0;
    font-size: 13px;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .gh-desc {
    margin: 0;
    font-size: 12px;
    line-height: 1.5;
  }
  .gh-guides {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .gh-guide-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
  }
  .gh-guide-title {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--muted);
    margin-bottom: 4px;
  }
  .gh-code {
    margin: 0;
    font-family: var(--mono);
    font-size: 11.5px;
    line-height: 1.45;
    color: var(--text);
    overflow-x: auto;
  }
  .gh-repo-form {
    display: grid;
    grid-template-columns: 1fr 1fr 0.8fr 1fr auto;
    gap: 8px;
    align-items: center;
  }
  @media (max-width: 720px) {
    .gh-status-grid {
      grid-template-columns: 1fr;
    }
    .gh-repo-form {
      grid-template-columns: 1fr;
    }
  }
  .gh-repo-list {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .gh-repo-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    font-size: 12.5px;
    padding: 4px 2px;
    border-bottom: 1px solid var(--border);
  }
  .gh-repo-row:last-child {
    border-bottom: none;
  }
  .gh-repo-name {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .gh-local-path {
    font-family: var(--mono);
    font-size: 11px;
  }
  .gh-empty {
    font-size: 12px;
    padding: 4px 2px;
  }
  .gh-modal-footer {
    padding: 12px 18px;
    border-top: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .gh-footer-right {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
</style>
