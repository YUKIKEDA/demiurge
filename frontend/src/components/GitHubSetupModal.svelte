<script lang="ts">
  // @relation(SPEC-016)
  // @relation(SPEC-018)
  import {
    apiFetch,
    type AIProviderConfig,
    type AITestResponse,
    type GitHubRepo,
    type HealthInfo,
  } from '../lib/api';
  import { GLOSSARY } from '../lib/glossary';
  import Icon from './Icon.svelte';

  interface Props {
    health: HealthInfo | null;
    initialTab?: 'github' | 'copilot';
    onClose: () => void;
    onNotify: (msg: string) => void;
    onRefreshHealth: () => Promise<void>;
    onSyncNow: () => Promise<void>;
  }

  let { health, initialTab = 'github', onClose, onNotify, onRefreshHealth, onSyncNow }: Props = $props();

  let activeModalTab = $state<'github' | 'copilot'>('github');
  let guideTab = $state<'env' | 'dotenv' | 'yaml'>('env');

  // GitHub repos state
  let repos = $state<GitHubRepo[]>([]);
  let loadingRepos = $state(true);
  let savingRepo = $state(false);
  let refreshing = $state(false);
  let owner = $state('');
  let repoName = $state('');
  let defaultBranch = $state('main');
  let localPath = $state('');

  // Copilot SDK / AI config state
  let aiConfig = $state<AIProviderConfig>({
    provider: 'mock',
    model: 'gpt-5',
    cli_path: '',
    cli_url: '',
    cli_cmd: '',
    api_url: '',
    token_set: false,
    active_name: 'mock-copilot-sdk',
    configured: false,
    reason: '',
  });
  let aiTokenInput = $state('');
  let savingAI = $state(false);
  let testingAI = $state(false);
  let aiTestResult = $state<AITestResponse | null>(null);

  $effect(() => {
    activeModalTab = initialTab;
  });

  $effect(() => {
    loadRepos();
    loadAIConfig();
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

  async function loadAIConfig() {
    try {
      aiConfig = await apiFetch<AIProviderConfig>('/api/ai/config');
    } catch (e) {
      onNotify('AI 設定の取得失敗: ' + (e as Error).message);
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

  async function saveAIConfig(e: SubmitEvent) {
    e.preventDefault();
    savingAI = true;
    aiTestResult = null;
    try {
      aiConfig = await apiFetch<AIProviderConfig>('/api/ai/config', {
        method: 'POST',
        body: JSON.stringify({
          provider: aiConfig.provider,
          model: aiConfig.model,
          cli_path: aiConfig.cli_path,
          cli_url: aiConfig.cli_url,
          cli_cmd: aiConfig.cli_cmd,
          api_url: aiConfig.api_url,
          token: aiTokenInput.trim() || undefined,
        }),
      });
      aiTokenInput = '';
      await onRefreshHealth();
      onNotify(`AI プロバイダを ${aiConfig.active_name} へ切り替えました`);
    } catch (err) {
      onNotify('AI 設定の保存失敗: ' + (err as Error).message);
    } finally {
      savingAI = false;
    }
  }

  async function testAIConnection() {
    testingAI = true;
    aiTestResult = null;
    try {
      aiTestResult = await apiFetch<AITestResponse>('/api/ai/test', { method: 'POST' });
    } catch (err) {
      aiTestResult = {
        ok: false,
        provider: aiConfig.active_name,
        latency_ms: 0,
        error: (err as Error).message,
      };
    } finally {
      testingAI = false;
    }
  }

  async function recheckStatus() {
    refreshing = true;
    try {
      await Promise.all([onRefreshHealth(), loadRepos(), loadAIConfig()]);
      onNotify('連携状態を再確認しました');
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
      <Icon name={activeModalTab === 'copilot' ? 'cpu' : 'git-branch'} size={18} class="ico-warn" />
      <h3 id="gh-setup-title" class="mt-0 mb-0">
        {activeModalTab === 'copilot' ? GLOSSARY.copilotSdkSetup.label : GLOSSARY.githubSetup.label}
      </h3>
      <div class="modal-tabs" role="tablist" aria-label="連携設定カテゴリ">
        <button
          type="button"
          role="tab"
          aria-selected={activeModalTab === 'github'}
          class="mtab-btn {activeModalTab === 'github' ? 'active' : ''}"
          onclick={() => (activeModalTab = 'github')}
        >
          GitHub 連携
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeModalTab === 'copilot'}
          class="mtab-btn {activeModalTab === 'copilot' ? 'active' : ''}"
          onclick={() => (activeModalTab = 'copilot')}
        >
          GitHub Copilot SDK
        </button>
      </div>
    </div>
    <button type="button" class="btn ghost small" onclick={onClose} aria-label="閉じる">
      <Icon name="x" size={14} />
      閉じる
    </button>
  </div>

  <div class="gh-modal-body">
    {#if activeModalTab === 'github'}
      <!-- 1. Compact Status & Reason -->
      <section class="gh-section">
        <div class="gh-status-grid">
          <div class="gh-stat-item">
            <span class="gh-stat-label">GITHUB_TOKEN</span>
            <span class="gh-stat-val {health?.github_token_set ? 'ico-ok' : 'ico-warn'}">
              <Icon name={health?.github_token_set ? 'check-circle' : 'alert-triangle'} size={13} />
              {health?.github_token_set ? '検出済' : '未検出'}
            </span>
          </div>
          <div class="gh-stat-item">
            <span class="gh-stat-label">監視リポジトリ</span>
            <span class="gh-stat-val {repos.length > 0 ? 'ico-ok' : 'ico-warn'}">
              <Icon name={repos.length > 0 ? 'check-circle' : 'alert-triangle'} size={13} />
              {repos.length} 件登録済
            </span>
          </div>
        </div>

        {#if health?.github_configured}
          <div class="gh-banner ok">
            <Icon name="check-circle" size={14} />
            <span>アウトバウンド ETag Polling による GitHub PR / CI 同期が利用可能です。</span>
          </div>
        {:else}
          <div class="gh-banner warn" role="status">
            <Icon name="alert-triangle" size={14} />
            <span>
              <strong>未設定の理由:</strong>
              {health?.github_reason || '環境変数 GITHUB_TOKEN または監視リポジトリの設定が完了していません。'}
            </span>
          </div>
        {/if}
      </section>

      <!-- 2. Compact Tabbed Token Guide (fits without pushing form below fold) -->
      <section class="gh-section">
        <div class="guide-head">
          <h4 class="gh-subhead">
            <Icon name="terminal" size={13} class="ico-muted" />
            認証トークン設定手順（<code>repo</code> / <code>checks:read</code>）
          </h4>
          <div class="guide-tabs" role="tablist" aria-label="トークン設定方法">
            <button type="button" class="gtab {guideTab === 'env' ? 'active' : ''}" onclick={() => (guideTab = 'env')}>環境変数</button>
            <button type="button" class="gtab {guideTab === 'dotenv' ? 'active' : ''}" onclick={() => (guideTab = 'dotenv')}>.env</button>
            <button type="button" class="gtab {guideTab === 'yaml' ? 'active' : ''}" onclick={() => (guideTab = 'yaml')}>demi.yaml</button>
          </div>
        </div>
        {#if guideTab === 'env'}
          <pre class="gh-code"># PowerShell: $env:GITHUB_TOKEN = "ghp_xxxxxxxxxxxxxxxxxxxx"
# bash / zsh: export GITHUB_TOKEN="ghp_xxxxxxxxxxxxxxxxxxxx"</pre>
        {:else if guideTab === 'dotenv'}
          <pre class="gh-code"># プロジェクト直下の .env に追記して再起動
GITHUB_TOKEN=ghp_xxxxxxxxxxxxxxxxxxxx</pre>
        {:else}
          <pre class="gh-code"># demi.yaml に追記して再起動
github_token: ghp_xxxxxxxxxxxxxxxxxxxx
github_poll_interval: 60s</pre>
        {/if}
      </section>

      <!-- 3. Monitored Repository Registration & List (always visible without scrolling) -->
      <section class="gh-section">
        <h4 class="gh-subhead">
          <Icon name="folder" size={13} class="ico-muted" />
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
            placeholder="ブランチ (main)"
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
    {:else}
      <!-- Tab 2: GitHub Copilot SDK / AI Provider Configuration -->
      <section class="gh-section">
        <div class="gh-status-grid">
          <div class="gh-stat-item">
            <span class="gh-stat-label">現在のプロバイダ</span>
            <span class="gh-stat-val {aiConfig.configured ? 'ico-ok' : 'ico-warn'}">
              <Icon name={aiConfig.configured ? 'check-circle' : 'alert-triangle'} size={13} />
              <code>{aiConfig.active_name}</code>
            </span>
          </div>
          <div class="gh-stat-item">
            <span class="gh-stat-label">認証トークン</span>
            <span class="gh-stat-val {aiConfig.token_set ? 'ico-ok' : 'ico-muted'}">
              {aiConfig.token_set ? '設定済 (環境変数/入力)' : 'Copilot CLI認証を使用'}
            </span>
          </div>
        </div>
        {#if !aiConfig.configured && aiConfig.reason}
          <div class="gh-banner warn" role="status">
            <Icon name="alert-triangle" size={14} />
            <span>{aiConfig.reason}</span>
          </div>
        {/if}
      </section>

      <form class="gh-section ai-form" onsubmit={saveAIConfig}>
        <div class="ai-grid-2">
          <label class="field-lbl">
            <span>AI プロバイダ</span>
            <select bind:value={aiConfig.provider} aria-label="AI プロバイダ">
              <option value="copilot-sdk">GitHub Copilot SDK (公式Go SDK)</option>
              <option value="cli">Copilot CLI ラッパーコマンド</option>
              <option value="http">OpenAI 互換 HTTP エンドポイント</option>
              <option value="mock">Mock (オフライン検証用)</option>
            </select>
          </label>
          <label class="field-lbl">
            <span>モデル名</span>
            <input
              type="text"
              bind:value={aiConfig.model}
              placeholder="gpt-5 / claude-sonnet-4"
              aria-label="AI モデル名"
              disabled={aiConfig.provider === 'mock' || aiConfig.provider === 'cli'}
            />
          </label>
        </div>

        {#if aiConfig.provider === 'copilot-sdk'}
          <div class="ai-grid-2">
            <label class="field-lbl">
              <span>Copilot CLI パス (任意: 空で自動検出)</span>
              <input type="text" bind:value={aiConfig.cli_path} placeholder="例: copilot または /usr/local/bin/copilot" />
            </label>
            <label class="field-lbl">
              <span>Copilot CLI サーバーURL (任意)</span>
              <input type="text" bind:value={aiConfig.cli_url} placeholder="例: http://127.0.0.1:4321" />
            </label>
          </div>
        {:else if aiConfig.provider === 'cli'}
          <label class="field-lbl">
            <span>CLI コマンド (<code>COPILOT_CLI_CMD</code>)</span>
            <input type="text" bind:value={aiConfig.cli_cmd} placeholder="例: gh copilot ..." required />
          </label>
        {:else if aiConfig.provider === 'http'}
          <label class="field-lbl">
            <span>Chat Completions URL (<code>COPILOT_API_URL</code>)</span>
            <input type="text" bind:value={aiConfig.api_url} placeholder="https://api.githubcopilot.com/chat/completions" required />
          </label>
        {/if}

        {#if aiConfig.provider !== 'mock'}
          <label class="field-lbl">
            <span>GitHub / Copilot トークン (任意・空欄で既存環境変数を維持)</span>
            <input type="password" bind:value={aiTokenInput} placeholder="ghp_... または github_pat_..." autocomplete="off" />
          </label>
        {/if}

        <div class="ai-actions-row">
          <button type="submit" class="btn small" disabled={savingAI}>
            <Icon name="check-circle" size={13} />
            {savingAI ? '適用中...' : '設定を適用'}
          </button>
          <button type="button" class="btn secondary small" onclick={testAIConnection} disabled={testingAI}>
            <Icon name={testingAI ? 'loader' : 'play'} size={13} class={testingAI ? 'spin' : ''} />
            {testingAI ? '接続テスト中...' : '接続テスト'}
          </button>
          <span class="muted env-tip">永続化: <code>COPILOT_SDK=1</code> / <code>COPILOT_MODEL</code></span>
        </div>

        {#if aiTestResult}
          <div class="gh-banner {aiTestResult.ok ? 'ok' : 'warn'}">
            <Icon name={aiTestResult.ok ? 'check-circle' : 'alert-triangle'} size={14} />
            <span>
              {#if aiTestResult.ok}
                <strong>疎通OK</strong> ({aiTestResult.provider} · {aiTestResult.latency_ms}ms)
              {:else}
                <strong>接続失敗:</strong> {aiTestResult.error}
              {/if}
            </span>
          </div>
        {/if}
      </form>
    {/if}
  </div>

  <div class="gh-modal-footer">
    <button type="button" class="btn secondary small" onclick={recheckStatus} disabled={refreshing}>
      <Icon name="refresh" size={13} class={refreshing ? 'spin' : ''} />
      設定状態を再確認
    </button>
    <div class="gh-footer-right">
      {#if activeModalTab === 'github' && health?.github_configured}
        <button type="button" class="btn small" onclick={async () => await onSyncNow()}>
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
    background: rgba(6, 10, 16, 0.72);
    z-index: 60;
  }
  .gh-modal {
    position: fixed;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    width: min(760px, 94vw);
    max-height: 92vh;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    z-index: 65;
    display: flex;
    flex-direction: column;
    box-shadow: 0 24px 64px rgba(0, 0, 0, 0.72);
    overflow: hidden;
  }
  .gh-modal-header {
    padding: 12px 18px;
    border-bottom: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    background: var(--bg-elev);
    flex-wrap: wrap;
  }
  .gh-title-wrap {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .modal-tabs {
    display: inline-flex;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 2px;
    gap: 2px;
  }
  .mtab-btn {
    background: transparent;
    border: none;
    color: var(--muted);
    font-size: 11.5px;
    font-weight: 600;
    padding: 4px 10px;
    border-radius: 4px;
    cursor: pointer;
  }
  .mtab-btn.active {
    background: var(--panel-2);
    color: var(--text);
  }
  .gh-modal-body {
    padding: 14px 18px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .gh-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .gh-status-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .gh-stat-item {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 8px 12px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .gh-stat-label {
    font-size: 11.5px;
    color: var(--muted);
    font-family: var(--mono);
  }
  .gh-stat-val {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12px;
    font-weight: 700;
  }
  .gh-banner {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 8px 11px;
    border-radius: 7px;
    font-size: 12px;
    line-height: 1.45;
  }
  .gh-banner.warn {
    background: rgba(245, 158, 11, 0.1);
    border: 1px solid rgba(245, 158, 11, 0.35);
    color: #fbbf24;
  }
  .gh-banner.ok {
    background: rgba(63, 185, 80, 0.1);
    border: 1px solid rgba(63, 185, 80, 0.35);
    color: #56d364;
  }
  .guide-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .guide-tabs {
    display: inline-flex;
    gap: 4px;
  }
  .gtab {
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
    font-size: 11px;
    font-family: var(--mono);
    padding: 2px 8px;
    border-radius: 4px;
    cursor: pointer;
  }
  .gtab.active {
    border-color: var(--amber);
    color: var(--text);
  }
  .gh-subhead {
    margin: 0;
    font-size: 12.5px;
    font-weight: 700;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .gh-code {
    margin: 0;
    padding: 8px 11px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    font-family: var(--mono);
    font-size: 11.5px;
    line-height: 1.5;
    color: #c9d1d9;
    overflow-x: auto;
  }
  .gh-repo-form {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr)) auto;
    gap: 7px;
    align-items: center;
  }
  @media (max-width: 720px) {
    .gh-status-grid,
    .gh-repo-form,
    .ai-grid-2 {
      grid-template-columns: 1fr;
    }
  }
  .gh-repo-list {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 8px 11px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-height: 120px;
    overflow-y: auto;
  }
  .gh-empty {
    font-size: 12px;
  }
  .gh-repo-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    font-size: 12px;
    padding-bottom: 5px;
    border-bottom: 1px solid var(--border);
  }
  .gh-repo-row:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }
  .gh-repo-name {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .gh-local-path {
    font-size: 11px;
    font-family: var(--mono);
  }
  .ai-form {
    gap: 10px;
  }
  .ai-grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .field-lbl {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 11.5px;
    color: var(--muted);
  }
  .ai-actions-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .env-tip {
    font-size: 11px;
    margin-left: auto;
  }
  .gh-modal-footer {
    padding: 10px 18px;
    border-top: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    background: var(--bg-elev);
  }
  .gh-footer-right {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
</style>
