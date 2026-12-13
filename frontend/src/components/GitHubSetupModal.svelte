<script lang="ts">
  // @relation(SPEC-016)
  // @relation(SPEC-018)
  import {
    apiFetch,
    type AIProviderConfig,
    type AISessionStatus,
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

  // Two-tier AI session & team config state (SPEC-018)
  let sessionStatus = $state<AISessionStatus>({
    connected: false,
    effective_scope: 'mock',
    effective_provider: 'mock-copilot-sdk',
    oauth_available: false,
    local_cli_detected: false,
    team_configured: false,
    team_provider: 'mock-copilot-sdk',
  });
  let personalPat = $state('');
  let personalModel = $state('gpt-5');
  let connectingPersonal = $state(false);
  let disconnectingPersonal = $state(false);

  // Admin: team shared default AI config (collapsed by default)
  let adminExpanded = $state(false);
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

  function onModalKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
    }
  }

  $effect(() => {
    loadRepos();
    loadAIState();
    window.addEventListener('keydown', onModalKeyDown);
    return () => window.removeEventListener('keydown', onModalKeyDown);
  });

  async function loadRepos() {
    loadingRepos = true;
    try {
      repos = await apiFetch<GitHubRepo[]>('/api/github/repos');
    } catch (e) {
      onNotify('監視リポジトリ取得失敗: ' + (e as Error).message);
    } finally {
      loadingRepos = false;
    }
  }

  async function loadAIState() {
    try {
      const [sess, cfg] = await Promise.all([
        apiFetch<AISessionStatus>('/api/ai/session'),
        apiFetch<AIProviderConfig>('/api/ai/config'),
      ]);
      sessionStatus = sess;
      aiConfig = cfg;
      if (sess.model) {
        personalModel = sess.model;
      }
    } catch {
      /* noop */
    }
  }

  async function registerRepo(e: SubmitEvent) {
    e.preventDefault();
    const o = owner.trim();
    const r = repoName.trim();
    if (!o || !r) {
      onNotify('owner と repo を両方入力してください');
      return;
    }
    savingRepo = true;
    try {
      await apiFetch('/api/github/repos', {
        method: 'POST',
        body: JSON.stringify({
          owner: o,
          repo: r,
          default_branch: defaultBranch.trim() || 'main',
          local_path: localPath.trim(),
        }),
      });
      owner = '';
      repoName = '';
      localPath = '';
      await Promise.all([loadRepos(), onRefreshHealth()]);
      onNotify(`監視リポジトリ ${o}/${r} を登録しました`);
    } catch (err) {
      onNotify('リポジトリ登録失敗: ' + (err as Error).message);
    } finally {
      savingRepo = false;
    }
  }

  async function connectPersonalSession(mode: 'pat' | 'local-cli') {
    if (mode === 'pat' && !personalPat.trim()) {
      onNotify('個人用 Fine-grained PAT を入力してください');
      return;
    }
    connectingPersonal = true;
    aiTestResult = null;
    try {
      const updated = await apiFetch<AISessionStatus>('/api/ai/session/connect', {
        method: 'POST',
        body: JSON.stringify({
          mode,
          token: mode === 'pat' ? personalPat.trim() : '',
          model: personalModel.trim() || 'gpt-5',
        }),
      });
      sessionStatus = updated;
      personalPat = '';
      await onRefreshHealth();
      onNotify(
        mode === 'local-cli'
          ? 'ローカル Copilot CLI ログインで個人セッションを接続しました'
          : '個人 Copilot セッションを接続しました（このブラウザのみ有効）',
      );
    } catch (err) {
      onNotify('個人セッション接続失敗: ' + (err as Error).message);
    } finally {
      connectingPersonal = false;
    }
  }

  async function disconnectPersonalSession() {
    disconnectingPersonal = true;
    aiTestResult = null;
    try {
      sessionStatus = await apiFetch<AISessionStatus>('/api/ai/session/disconnect', {
        method: 'POST',
      });
      await onRefreshHealth();
      onNotify('個人 Copilot セッションを解除しました');
    } catch (err) {
      onNotify('解除失敗: ' + (err as Error).message);
    } finally {
      disconnectingPersonal = false;
    }
  }

  async function saveTeamAIConfig(e: SubmitEvent) {
    e.preventDefault();
    savingAI = true;
    aiTestResult = null;
    try {
      const updated = await apiFetch<AIProviderConfig>('/api/ai/config', {
        method: 'POST',
        body: JSON.stringify({
          provider: aiConfig.provider,
          model: aiConfig.model,
          cli_path: aiConfig.cli_path,
          cli_url: aiConfig.cli_url,
          cli_cmd: aiConfig.cli_cmd,
          api_url: aiConfig.api_url,
          token: aiTokenInput.trim(),
        }),
      });
      aiConfig = updated;
      aiTokenInput = '';
      await Promise.all([loadAIState(), onRefreshHealth()]);
      onNotify(`チーム共通 AI プロバイダを ${updated.active_name} へ切り替えました`);
    } catch (err) {
      onNotify('チーム共通 AI 設定の適用に失敗しました: ' + (err as Error).message);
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
        provider: sessionStatus.effective_provider,
        latency_ms: 0,
        error: (err as Error).message,
      };
    } finally {
      testingAI = false;
    }
  }

  async function handleRefresh() {
    refreshing = true;
    try {
      await Promise.all([onRefreshHealth(), loadRepos(), loadAIState()]);
      onNotify('連携状態を再確認しました');
    } finally {
      refreshing = false;
    }
  }

  let tokenSet = $derived(health?.github_token_set ?? false);
  let repoCount = $derived(health?.github_repo_count ?? repos.length);
  let ghConfigured = $derived(health?.github_configured ?? false);
  let reason = $derived(
    health?.github_reason ||
      '環境変数 GITHUB_TOKEN（または .env / demi.yaml の github_token）と監視リポジトリを設定すると GitHub PR / CI 状態の自動同期が有効になります。',
  );
</script>

<div class="gh-backdrop" role="presentation" onclick={onClose}></div>
<div
  class="gh-modal"
  role="dialog"
  aria-modal="true"
  aria-labelledby="gh-setup-title"
>
  <div class="gh-modal-header">
    <div class="gh-modal-title-wrap">
      <Icon name={activeModalTab === 'copilot' ? 'cpu' : 'git-branch'} size={17} class="ico-warn" />
      <h3 id="gh-setup-title" class="mt-0 mb-0">
        {activeModalTab === 'copilot' ? GLOSSARY.copilotSdkSetup.label : GLOSSARY.githubSetup.label}
      </h3>
      <div class="modal-tabs" role="tablist" aria-label="連携設定カテゴリ">
        <button
          type="button"
          role="tab"
          aria-selected={activeModalTab === 'github'}
          class="modal-tab {activeModalTab === 'github' ? 'active' : ''}"
          onclick={() => (activeModalTab = 'github')}
        >
          GitHub 連携
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeModalTab === 'copilot'}
          class="modal-tab {activeModalTab === 'copilot' ? 'active' : ''}"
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
      <!-- Status & reason -->
      <section class="gh-section">
        <div class="gh-status-grid">
          <div class="gh-stat-item">
            <span class="gh-stat-label">GITHUB_TOKEN</span>
            <span class="gh-stat-val {tokenSet ? 'ico-ok' : 'ico-warn'}">
              <Icon name={tokenSet ? 'check-circle' : 'alert-triangle'} size={13} />
              {tokenSet ? '検出済' : '未検出'}
            </span>
          </div>
          <div class="gh-stat-item">
            <span class="gh-stat-label">監視リポジトリ</span>
            <span class="gh-stat-val {repoCount > 0 ? 'ico-ok' : 'ico-warn'}">
              <Icon name={repoCount > 0 ? 'check-circle' : 'alert-triangle'} size={13} />
              {repoCount} 件登録済
            </span>
          </div>
        </div>
        {#if !ghConfigured}
          <div class="gh-banner warn" role="status">
            <Icon name="alert-triangle" size={14} />
            <span><strong>未設定の理由:</strong> {reason}</span>
          </div>
        {:else}
          <div class="gh-banner ok" role="status">
            <Icon name="check-circle" size={14} />
            <span>GitHub PR / CI 状態の自動同期が有効です（ETag Polling）。</span>
          </div>
        {/if}
      </section>

      <!-- Compact Tabbed Token Setup Guide -->
      <section class="gh-section">
        <div class="guide-head">
          <h4 class="gh-h4">
            <Icon name="terminal" size={13} class="ico-muted" />
            認証トークン設定手順（<code>repo</code> / <code>checks:read</code>）
          </h4>
          <div class="guide-tabs" role="tablist" aria-label="設定方法">
            <button type="button" class="guide-tab {guideTab === 'env' ? 'active' : ''}" onclick={() => (guideTab = 'env')}>
              環境変数
            </button>
            <button type="button" class="guide-tab {guideTab === 'dotenv' ? 'active' : ''}" onclick={() => (guideTab = 'dotenv')}>
              .env
            </button>
            <button type="button" class="guide-tab {guideTab === 'yaml' ? 'active' : ''}" onclick={() => (guideTab = 'yaml')}>
              demi.yaml
            </button>
          </div>
        </div>
        <div class="gh-step">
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
        </div>
      </section>

      <!-- Repository Registration & List (always visible without scrolling) -->
      <section class="gh-section">
        <h4 class="gh-h4">
          <Icon name="folder" size={13} class="ico-muted" />
          監視リポジトリの登録・一覧（<code>/api/github/repos</code>）
        </h4>
        <form class="gh-repo-form" onsubmit={registerRepo}>
          <input type="text" bind:value={owner} placeholder="owner (例: YUKIKEDA)" aria-label="GitHub オーナー" />
          <input type="text" bind:value={repoName} placeholder="repo (例: demiurge)" aria-label="GitHub リポジトリ名" />
          <input type="text" bind:value={defaultBranch} placeholder="main" aria-label="既定ブランチ" />
          <input type="text" bind:value={localPath} placeholder="ローカルGitパス (任意)" aria-label="ローカルGitパス" />
          <button type="submit" class="btn small" disabled={savingRepo}>
            <Icon name="plus" size={13} />
            {savingRepo ? '登録中...' : 'リポジトリを登録'}
          </button>
        </form>

        <div class="gh-repo-list">
          {#if loadingRepos}
            <p class="muted mb-0 mt-0">読み込み中...</p>
          {:else if repos.length === 0}
            <p class="muted mb-0 mt-0">登録済みの監視リポジトリはまだありません。</p>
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
      <!-- Tab 2: Two-Tier AI Auth (Personal Copilot Session + Team Shared Default Fallback) -->
      <section class="gh-section">
        <div class="gh-status-grid">
          <div class="gh-stat-item">
            <span class="gh-stat-label">利用中の AI スコープ</span>
            <span
              class="gh-stat-val {sessionStatus.effective_scope === 'personal'
                ? 'ico-ok'
                : sessionStatus.effective_scope === 'team'
                  ? 'ico-blue'
                  : 'ico-warn'}"
              data-testid="ai-scope-status"
            >
              <Icon
                name={sessionStatus.effective_scope === 'mock' ? 'alert-triangle' : 'check-circle'}
                size={13}
              />
              {#if sessionStatus.effective_scope === 'personal'}
                個人 Copilot ({sessionStatus.login || '接続中'})
              {:else if sessionStatus.effective_scope === 'team'}
                チーム共通 AI（認証不要）
              {:else}
                オフライン検証モード
              {/if}
            </span>
          </div>
          <div class="gh-stat-item">
            <span class="gh-stat-label">アクティブプロバイダ</span>
            <span class="gh-stat-val">
              <code>{sessionStatus.effective_provider}</code>
            </span>
          </div>
        </div>
        <p class="muted scope-note">
          GitHub Copilot を持たないメンバー（QC・マネジメント等）は個人ログイン不要でチーム共通 AI をそのまま利用できます。開発者が自分の Copilot 枠を使う場合のみ下の個人接続を行ってください。
        </p>
      </section>

      <!-- Tier 1: Personal Developer Session Auth (isolated per HttpOnly cookie) -->
      <section class="gh-section personal-box">
        <div class="personal-head">
          <h4 class="gh-h4">
            <Icon name="users" size={13} class="ico-muted" />
            個人 GitHub Copilot 接続（開発者向け・このブラウザのみ有効）
          </h4>
          {#if sessionStatus.connected}
            <span class="badge ok">接続済 ({sessionStatus.mode})</span>
          {/if}
        </div>

        {#if sessionStatus.connected}
          <div class="connected-row">
            <div class="connected-meta">
              <span>アカウント: <strong>{sessionStatus.login || 'personal'}</strong></span>
              <span class="muted">モデル: <code>{sessionStatus.model || 'gpt-5'}</code></span>
            </div>
            <div class="ai-actions-row">
              <button type="button" class="btn secondary small" onclick={testAIConnection} disabled={testingAI}>
                <Icon name={testingAI ? 'loader' : 'play'} size={13} class={testingAI ? 'spin' : ''} />
                {testingAI ? '接続テスト中...' : '接続テスト'}
              </button>
              <button
                type="button"
                class="btn danger small"
                onclick={disconnectPersonalSession}
                disabled={disconnectingPersonal}
              >
                <Icon name="x" size={13} />
                {disconnectingPersonal ? '解除中...' : '個人接続を解除'}
              </button>
            </div>
          </div>
        {:else}
          <div class="personal-auth-methods">
            {#if sessionStatus.oauth_available}
              <a class="btn small oauth-btn" href="/api/auth/github/login">
                <Icon name="git-branch" size={13} />
                GitHub アカウントでサインイン（SSO / OAuth）
              </a>
            {/if}
            {#if sessionStatus.local_cli_detected}
              <button
                type="button"
                class="btn secondary small"
                onclick={() => connectPersonalSession('local-cli')}
                disabled={connectingPersonal}
              >
                <Icon name="terminal" size={13} />
                ローカル Copilot CLI ログインを使用（入力不要）
              </button>
            {/if}
          </div>

          <form
            class="personal-pat-form"
            onsubmit={(e) => {
              e.preventDefault();
              connectPersonalSession('pat');
            }}
          >
            <input
              type="password"
              bind:value={personalPat}
              placeholder="個人用 Fine-grained PAT (github_pat_... · Copilot Requests 権限)"
              aria-label="個人用 GitHub Copilot トークン"
              autocomplete="off"
              data-testid="personal-pat-input"
            />
            <select bind:value={personalModel} aria-label="個人セッションのモデル">
              <option value="gpt-5">gpt-5</option>
              <option value="claude-sonnet-4">claude-sonnet-4</option>
              <option value="gpt-4.1">gpt-4.1</option>
            </select>
            <button type="submit" class="btn small" disabled={connectingPersonal || !personalPat.trim()}>
              <Icon name="check-circle" size={13} />
              {connectingPersonal ? '接続中...' : '個人接続'}
            </button>
            <button type="button" class="btn secondary small" onclick={testAIConnection} disabled={testingAI}>
              <Icon name={testingAI ? 'loader' : 'play'} size={13} class={testingAI ? 'spin' : ''} />
              接続テスト
            </button>
          </form>
        {/if}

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
      </section>

      <!-- Tier 2: Admin-only Team Shared Default AI (collapsed by default) -->
      <section class="gh-section admin-accordion">
        <button
          type="button"
          class="admin-toggle"
          aria-expanded={adminExpanded}
          onclick={() => (adminExpanded = !adminExpanded)}
          data-testid="admin-ai-toggle"
        >
          <span class="admin-toggle-title">
            <Icon name={adminExpanded ? 'chevron-down' : 'chevron-right'} size={14} class="ico-muted" />
            <Icon name="sliders" size={13} class="ico-muted" />
            チーム共通 AI・管理者設定（QC・マネジメント含む全員の既定）
          </span>
          <span class="badge neutral">{aiConfig.provider}</span>
        </button>

        {#if adminExpanded}
          <form class="admin-body" onsubmit={saveTeamAIConfig}>
            <div class="ai-grid-2">
              <label class="field-lbl">
                <span>チーム共通 AI プロバイダ</span>
                <select bind:value={aiConfig.provider} aria-label="AI プロバイダ">
                  <option value="http">OpenAI 互換 HTTP / Azure OpenAI (BYOK・チーム推奨)</option>
                  <option value="copilot-sdk">GitHub Copilot SDK (サーバー共通)</option>
                  <option value="cli">Copilot CLI ラッパーコマンド</option>
                  <option value="mock">Mock (オフライン検証用)</option>
                </select>
              </label>
              <label class="field-lbl">
                <span>既定モデル名</span>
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
                <input type="text" bind:value={aiConfig.api_url} placeholder="https://your-org-llm-proxy/v1/chat/completions" required />
              </label>
            {/if}

            {#if aiConfig.provider !== 'mock'}
              <label class="field-lbl">
                <span>サーバー共通 API キー / トークン (任意・空欄で既存環境変数を維持)</span>
                <input type="password" bind:value={aiTokenInput} placeholder="sk-... または ghp_..." autocomplete="off" />
              </label>
            {/if}

            <div class="ai-actions-row">
              <button type="submit" class="btn small" disabled={savingAI}>
                <Icon name="check-circle" size={13} />
                {savingAI ? '適用中...' : 'チーム共通設定を適用'}
              </button>
              <span class="muted env-tip">OAuth SSO: <code>GITHUB_OAUTH_CLIENT_ID</code> / <code>SECRET</code></span>
            </div>
          </form>
        {/if}
      </section>
    {/if}
  </div>

  <div class="gh-modal-footer">
    <div class="gh-footer-left">
      <button type="button" class="btn secondary small" onclick={handleRefresh} disabled={refreshing}>
        <Icon name="refresh" size={13} />
        {refreshing ? '確認中...' : '設定状態を再確認'}
      </button>
      {#if activeModalTab === 'github' && ghConfigured}
        <button type="button" class="btn small" onclick={onSyncNow}>
          <Icon name="refresh" size={13} />
          今すぐ GitHub 同期
        </button>
      {/if}
    </div>
    <button type="button" class="btn ghost small" onclick={onClose}>閉じる</button>
  </div>
</div>

<style>
  .gh-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.62);
    z-index: 60;
  }
  .gh-modal {
    position: fixed;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    width: min(760px, 94vw);
    max-height: 92dvh;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    z-index: 70;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    box-shadow: 0 22px 60px rgba(0, 0, 0, 0.55);
  }
  .gh-modal-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 12px 16px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-elev);
    flex-shrink: 0;
  }
  .gh-modal-title-wrap {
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
  .modal-tab {
    background: transparent;
    border: none;
    color: var(--muted);
    padding: 4px 10px;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .modal-tab:hover {
    color: var(--text);
  }
  .modal-tab.active {
    background: var(--panel-2);
    color: var(--text);
  }
  .gh-modal-body {
    padding: 14px 16px;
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
  .gh-h4 {
    margin: 0;
    font-size: 12.5px;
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
  .ico-blue {
    color: var(--blue);
  }
  .scope-note {
    margin: 0;
    font-size: 11.5px;
    line-height: 1.45;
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
    color: #fcd34d;
  }
  .gh-banner.ok {
    background: rgba(63, 185, 80, 0.1);
    border: 1px solid rgba(63, 185, 80, 0.35);
    color: #7ee787;
  }
  .personal-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 11px 12px;
  }
  .personal-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .personal-auth-methods {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .oauth-btn {
    text-decoration: none;
  }
  .personal-pat-form {
    display: grid;
    grid-template-columns: minmax(0, 1.8fr) minmax(120px, 0.7fr) auto auto;
    gap: 7px;
    align-items: center;
  }
  @media (max-width: 680px) {
    .personal-pat-form {
      grid-template-columns: 1fr;
    }
  }
  .connected-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .connected-meta {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: 12.5px;
    flex-wrap: wrap;
  }
  .admin-accordion {
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
    background: var(--bg);
    gap: 0;
  }
  .admin-toggle {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 9px 12px;
    background: transparent;
    border: none;
    color: var(--text);
    cursor: pointer;
    font-size: 12px;
    font-weight: 600;
    text-align: left;
  }
  .admin-toggle:hover {
    background: rgba(255, 255, 255, 0.03);
  }
  .admin-toggle-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .admin-body {
    border-top: 1px solid var(--border);
    padding: 11px 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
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
  .guide-tab {
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
    padding: 2px 8px;
    border-radius: 5px;
    font-size: 11px;
    font-family: var(--mono);
    cursor: pointer;
  }
  .guide-tab.active {
    border-color: var(--amber);
    color: var(--text);
  }
  .gh-step {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 8px 10px;
  }
  .gh-code {
    margin: 0;
    font-family: var(--mono);
    font-size: 11.5px;
    color: #c9d1d9;
    white-space: pre-wrap;
    word-break: break-all;
    line-height: 1.45;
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
  .gh-repo-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 8px 11px;
    font-size: 12px;
    max-height: 120px;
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
  }
  .gh-local-path {
    font-family: var(--mono);
    font-size: 11px;
  }
  .ai-grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  @media (max-width: 600px) {
    .ai-grid-2 {
      grid-template-columns: 1fr;
    }
  }
  .field-lbl {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 11.5px;
    color: var(--muted);
    min-width: 0;
  }
  .ai-actions-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .env-tip {
    margin-left: auto;
    font-size: 11px;
  }
  .gh-modal-footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 10px 16px;
    border-top: 1px solid var(--border);
    background: var(--bg-elev);
    flex-shrink: 0;
  }
  .gh-footer-left {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
</style>
