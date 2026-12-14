<script lang="ts">
  // @relation(SPEC-016)
  // @relation(SPEC-018)
  // @relation(SPEC-019)
  // @relation(SPEC-020)
  import {
    apiFetch,
    type AIProviderConfig,
    type AIModelsResponse,
    type AISessionStatus,
    type AITestResponse,
    type AdminStatus,
    type AvailableModel,
    type GitHubRepo,
    type HealthInfo,
  } from '../lib/api';
  import { onMount } from 'svelte';
  import { GLOSSARY } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import Icon from './Icon.svelte';

  interface Props {
    health: HealthInfo | null;
    initialTab?: 'github' | 'copilot';
    initialFocusAdmin?: boolean;
    onClose: () => void;
    onRefreshHealth: () => Promise<void>;
    onSyncNow?: () => void;
    onNotify: NotifyFn;
  }

  let {
    health,
    initialTab = 'github',
    initialFocusAdmin = false,
    onClose,
    onRefreshHealth,
    onSyncNow,
    onNotify,
  }: Props = $props();

  let activeTab = $state<'github' | 'copilot'>('github');

  // Admin RBAC state (SPEC-019 / SPEC-020)
  let adminStatus = $state<AdminStatus>({
    configured: false,
    bootstrap_token: false,
    proxy_enabled: false,
    authenticated: false,
    can_manage: false,
    role: 'user',
    user: '',
    auth_method: 'none',
  });
  let connectError = $state('');
  let adminTokenInput = $state('');
  let adminBusy = $state(false);
  let showAdminLoginBox = $state(false);

  // Watched repositories state
  let repos = $state<GitHubRepo[]>([]);
  let loadingRepos = $state(true);
  let savingRepo = $state(false);
  let deletingRepoId = $state<number | null>(null);
  let rechecking = $state(false);
  let mockBusy = $state(false);

  let owner = $state('');
  let repo = $state('');
  let defaultBranch = $state('main');
  let localPath = $state('');

  // Tier 1: Personal Developer Copilot Session (isolated per browser)
  let aiSession = $state<AISessionStatus>({
    connected: false,
    effective_scope: 'mock',
    effective_provider: 'mock-copilot-sdk',
    oauth_available: false,
    local_cli_detected: false,
    team_configured: false,
    team_provider: 'mock-copilot-sdk',
  });
  type PersonalAuthMethod = 'oauth' | 'local-cli' | 'pat';
  let personalMethod = $state<PersonalAuthMethod>('pat');
  let personalToken = $state('');
  let connectingPersonal = $state(false);
  let disconnectingPersonal = $state(false);

  // Dynamically discovered models (fetched ONLY when connected; never hardcoded pre-connection)
  let availableModels = $state<AvailableModel[]>([]);
  let loadingModels = $state(false);
  let modelsError = $state('');
  let switchingModel = $state(false);

  // Tier 2: Admin Team Shared AI Default (gated by adminStatus.can_manage)
  let showAdminAI = $state(false);
  let aiConfig = $state<AIProviderConfig>({
    provider: 'mock',
    model: '',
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
  let testResult = $state<AITestResponse | null>(null);

  $effect(() => {
    activeTab = initialTab;
    if (initialFocusAdmin) {
      showAdminLoginBox = true;
    }
  });

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
    }
  }

  onMount(() => {
    loadAll();
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  });

  async function loadAll() {
    await Promise.all([loadAdminStatus(), loadRepos(), loadAIState()]);
  }

  async function loadAdminStatus() {
    try {
      adminStatus = await apiFetch<AdminStatus>('/api/admin/status');
    } catch {
      // keep default read-only
    }
  }

  async function loadRepos() {
    loadingRepos = true;
    try {
      repos = await apiFetch<GitHubRepo[]>('/api/github/repos');
    } catch (e) {
      onNotify('監視リポジトリ取得失敗: ' + (e as Error).message, 'error');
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
      aiSession = sess;
      aiConfig = cfg;
      // Pick the best available default personal connection method
      if (sess.oauth_available) {
        personalMethod = 'oauth';
      } else if (sess.local_cli_detected) {
        personalMethod = 'local-cli';
      } else {
        personalMethod = 'pat';
      }
      if (sess.connected || sess.effective_scope !== 'mock') {
        await loadAvailableModels();
      } else {
        availableModels = [];
        modelsError = '';
      }
    } catch {
      // ignore initial error
    }
  }

  async function loadAvailableModels() {
    loadingModels = true;
    modelsError = '';
    try {
      const res = await apiFetch<AIModelsResponse>('/api/ai/models');
      availableModels = res.models ?? [];
      modelsError = res.error || res.note || '';
    } catch (e) {
      availableModels = [];
      modelsError = (e as Error).message;
    } finally {
      loadingModels = false;
    }
  }

  async function loginAdmin(e: SubmitEvent) {
    e.preventDefault();
    if (!adminTokenInput.trim()) {
      onNotify('管理者トークンを入力してください', 'info');
      return;
    }
    adminBusy = true;
    try {
      adminStatus = await apiFetch<AdminStatus>('/api/admin/login', {
        method: 'POST',
        body: JSON.stringify({ token: adminTokenInput.trim() }),
      });
      adminTokenInput = '';
      showAdminLoginBox = false;
      await onRefreshHealth();
      onNotify('管理者として認証しました', 'success');
    } catch (err) {
      onNotify('管理者認証失敗: ' + (err as Error).message, 'error');
    } finally {
      adminBusy = false;
    }
  }

  async function logoutAdmin() {
    adminBusy = true;
    try {
      adminStatus = await apiFetch<AdminStatus>('/api/admin/logout', { method: 'POST' });
      showAdminAI = false;
      await onRefreshHealth();
      onNotify('管理者セッションを終了しました', 'success');
    } catch (err) {
      onNotify('管理者ログアウト失敗: ' + (err as Error).message, 'error');
    } finally {
      adminBusy = false;
    }
  }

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
      await Promise.all([loadRepos(), onRefreshHealth()]);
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
      await Promise.all([loadRepos(), onRefreshHealth()]);
      onNotify(`監視リポジトリ ${gr.owner}/${gr.repo} を解除しました`, 'success');
    } catch (err) {
      onNotify('リポジトリ削除失敗: ' + (err as Error).message, 'error');
    } finally {
      deletingRepoId = null;
    }
  }

  async function connectPersonalSession(mode: 'pat' | 'local-cli') {
    if (mode === 'pat' && !personalToken.trim()) {
      onNotify('個人用 Fine-grained PAT を入力してください', 'info');
      return;
    }
    connectingPersonal = true;
    testResult = null;
    connectError = '';
    try {
      const updated = await apiFetch<AISessionStatus>('/api/ai/session/connect', {
        method: 'POST',
        body: JSON.stringify({
          mode,
          token: mode === 'pat' ? personalToken.trim() : '',
        }),
      });
      aiSession = updated;
      personalToken = '';
      await Promise.all([onRefreshHealth(), loadAvailableModels()]);
      onNotify(
        mode === 'local-cli'
          ? 'ローカル Copilot CLI ログインで個人セッションを接続しました'
          : '個人 Copilot セッションを接続しました（このブラウザのみ有効）',
        'success',
      );
    } catch (err) {
      const msg = (err as Error).message;
      connectError = msg;
      onNotify('個人セッション接続失敗: ' + msg, 'error');
    } finally {
      connectingPersonal = false;
    }
  }

  async function changePersonalModel(modelId: string) {
    if (!modelId) return;
    switchingModel = true;
    try {
      aiSession = await apiFetch<AISessionStatus>('/api/ai/session/model', {
        method: 'POST',
        body: JSON.stringify({ model: modelId }),
      });
      await onRefreshHealth();
      onNotify(`個人セッションのモデルを ${modelId} に変更しました`, 'success');
    } catch (err) {
      onNotify('モデル変更失敗: ' + (err as Error).message, 'error');
    } finally {
      switchingModel = false;
    }
  }

  async function disconnectPersonalSession() {
    disconnectingPersonal = true;
    testResult = null;
    try {
      aiSession = await apiFetch<AISessionStatus>('/api/ai/session/disconnect', { method: 'POST' });
      availableModels = [];
      modelsError = '';
      await onRefreshHealth();
      onNotify('個人 Copilot セッションを解除しました', 'success');
    } catch (err) {
      onNotify('解除失敗: ' + (err as Error).message, 'error');
    } finally {
      disconnectingPersonal = false;
    }
  }

  async function saveTeamAIProviderConfig(e: SubmitEvent) {
    e.preventDefault();
    savingAI = true;
    testResult = null;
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
      onNotify(`チーム共通 AI プロバイダを ${updated.active_name} へ更新しました`, 'success');
    } catch (err) {
      onNotify('チーム共通 AI 設定の適用に失敗しました: ' + (err as Error).message, 'error');
    } finally {
      savingAI = false;
    }
  }

  async function runAITest() {
    testingAI = true;
    testResult = null;
    try {
      testResult = await apiFetch<AITestResponse>('/api/ai/test', { method: 'POST' });
    } catch (err) {
      testResult = {
        ok: false,
        provider: aiSession.effective_provider,
        latency_ms: 0,
        error: (err as Error).message,
      };
    } finally {
      testingAI = false;
    }
  }

  async function handleRecheck() {
    rechecking = true;
    try {
      await Promise.all([onRefreshHealth(), loadAll()]);
      onNotify('連携状態を再確認しました', 'info');
    } finally {
      rechecking = false;
    }
  }

  async function toggleGitHubMock(enabled: boolean, reset = false) {
    mockBusy = true;
    try {
      await apiFetch('/api/github/mock', {
        method: 'POST',
        body: JSON.stringify({ enabled, reset }),
      });
      await Promise.all([onRefreshHealth(), loadRepos()]);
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

  let mockMode = $derived(health?.github_mock_mode ?? false);
  let tokenSet = $derived(health?.github_token_set ?? false);
  let repoCount = $derived(health?.github_repo_count ?? repos.length);
  let configured = $derived(health?.github_configured ?? false);
</script>

<div class="gh-backdrop" onclick={onClose} role="presentation"></div>
<div class="gh-modal" role="dialog" aria-modal="true" aria-labelledby="gh-setup-title">
  <div class="gh-modal-header">
    <div class="gh-modal-title-wrap">
      <Icon name={activeTab === 'copilot' ? 'cpu' : 'git-branch'} size={17} class="ico-warn" />
      <h3 id="gh-setup-title" class="mt-0 mb-0">
        {activeTab === 'copilot' ? GLOSSARY.copilotSdkSetup.label : GLOSSARY.githubSetup.label}
      </h3>
      <div class="modal-tabs" role="tablist" aria-label="連携設定カテゴリ">
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'github'}
          class="modal-tab {activeTab === 'github' ? 'active' : ''}"
          onclick={() => (activeTab = 'github')}
        >
          GitHub 連携
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'copilot'}
          class="modal-tab {activeTab === 'copilot' ? 'active' : ''}"
          onclick={() => (activeTab = 'copilot')}
        >
          GitHub Copilot SDK
        </button>
      </div>
    </div>
    <button
      type="button"
      class="btn ghost small icon-close-btn"
      onclick={onClose}
      aria-label="閉じる"
      title="閉じる (Esc)"
      data-testid="modal-close-btn"
    >
      <Icon name="x" size={15} />
    </button>
  </div>

  <div class="gh-modal-body">
    <!-- Persistent Role & Admin Login Bar (visible across both GitHub & Copilot tabs) -->
    <div class="admin-role-bar {adminStatus.can_manage ? 'is-admin' : ''}" data-testid="admin-auth-gate">
      <div class="admin-role-row">
        <div class="admin-role-info">
          <Icon name="shield-check" size={14} class={adminStatus.can_manage ? 'ico-ok' : 'ico-muted'} />
          {#if adminStatus.can_manage}
            <span>
              現在の権限: <strong class="ico-ok">管理者モード</strong>
              <span class="muted">
                （{adminStatus.auth_method === 'proxy_sso' ? `SSO: ${adminStatus.user || 'admin'}` : 'トークン認証'}・監査ログ記録対象）
              </span>
            </span>
          {:else}
            <span>
              現在の権限: <strong>一般ユーザー</strong>
              <span class="muted">（監視リポジトリ・チーム共通AIの変更には管理者ログインが必要）</span>
            </span>
          {/if}
        </div>
        <div class="admin-role-actions">
          {#if adminStatus.can_manage && adminStatus.auth_method === 'token'}
            <button type="button" class="btn ghost small" disabled={adminBusy} onclick={logoutAdmin}>
              管理者ログアウト
            </button>
          {:else if !adminStatus.can_manage}
            <button
              type="button"
              class="btn secondary small"
              onclick={() => (showAdminLoginBox = !showAdminLoginBox)}
              data-testid="toggle-admin-login-btn"
            >
              <Icon name="shield-check" size={13} />
              {showAdminLoginBox ? '閉じる' : '管理者ログイン'}
            </button>
          {/if}
        </div>
      </div>

      {#if !adminStatus.can_manage && (showAdminLoginBox || (adminStatus.configured && activeTab === 'github'))}
        <div class="admin-login-drawer">
          {#if adminStatus.configured}
            <p class="muted scope-note mt-0">
              {#if adminStatus.bootstrap_token}
                サーバー起動時のターミナルに表示された <strong>管理者ログイン用トークン</strong>（<code>demi_adm_...</code>）を入力してください。固定する場合は環境変数 <code>DEMI_ADMIN_TOKEN</code> を設定します。
              {:else}
                サーバー起動時に設定した <code>DEMI_ADMIN_TOKEN</code>（または <code>demi.yaml</code> の <code>admin_token</code>）を入力してください。
              {/if}
            </p>
            <form class="admin-login-form" onsubmit={loginAdmin}>
              <input
                type="password"
                bind:value={adminTokenInput}
                placeholder={adminStatus.bootstrap_token ? '起動ログの管理者トークン (demi_adm_...)' : '管理者トークン (DEMI_ADMIN_TOKEN)'}
                aria-label="管理者トークン"
                autocomplete="off"
                data-testid="admin-token-input"
              />
              <button type="submit" class="btn small" disabled={adminBusy || !adminTokenInput.trim()}>
                <Icon name="shield-check" size={13} />
                {adminBusy ? '認証中...' : '管理者として認証'}
              </button>
            </form>
          {:else if adminStatus.proxy_enabled}
            <p class="muted scope-note mt-0">
              SSO ユーザー（<code>{adminStatus.user || '未認証'}</code>）には管理者ロールが付与されていません。リバースプロキシ経由の管理者グループ（<code>DEMI_ADMIN_GROUPS</code> / <code>DEMI_ADMIN_USERS</code>）でアクセスしてください。
            </p>
          {:else}
            <p class="muted scope-note mt-0">
              管理者ログインを有効にするには、サーバーを <code>DEMI_ADMIN_TOKEN=任意トークン ./demi</code> で起動するか、社内リバースプロキシ SSO（<code>DEMI_AUTH_PROXY_ENABLED=true</code>）を設定してください。
            </p>
          {/if}
        </div>
      {/if}
    </div>

    {#if activeTab === 'github'}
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
            <span>GitHub モックモードが有効です。トークンなしで Issues / Projects v2 / マイルストーン / Draft Release / PR・AI 照合を確認できます。</span>
          </div>
        {:else if configured}
          <div class="gh-banner ok">
            <Icon name="check-circle" size={14} />
            <span>GitHub PR / CI 自動同期が有効です。</span>
          </div>
        {/if}
      </section>

      <!-- Offline GitHub Mock Mode (compact inline row to keep modal scroll-free) -->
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
              <span class="badge warn" data-testid="modal-mock-active-badge">動作中</span>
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

      <!-- Watched Repositories (Read-only for regular users; runtime add/delete for admins) -->
      <section class="gh-section">
        <div class="section-head-row">
          <h4 class="gh-h4">
            <Icon name="folder" size={13} class="ico-muted" />
            監視リポジトリ一覧
          </h4>
          {#if adminStatus.can_manage}
            <span class="badge ok" data-testid="admin-mode-badge">
              {adminStatus.auth_method === 'proxy_sso'
                ? `管理者 SSO (${adminStatus.user || 'admin'})`
                : '管理者認証済'}
            </span>
          {:else}
            <span class="badge neutral">
              {adminStatus.auth_method === 'proxy_sso' && adminStatus.user
                ? `${adminStatus.user}（閲覧専用）`
                : '閲覧専用'}
            </span>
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
                  <span class="badge neutral">{r.default_branch}</span>
                  {#if r.local_path}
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


    {:else}
      <!-- Tab 2: 2-Tier AI Authentication (Personal Developer Override + Admin Team Shared Fallback) -->
      <section class="gh-section">
        <div class="gh-status-grid">
          <div class="gh-stat-item">
            <span class="gh-stat-label">利用中の AI スコープ</span>
            <span
              class="gh-stat-val {aiSession.effective_scope === 'personal' ? 'ico-ok' : aiSession.effective_scope === 'team' ? 'ico-blue' : 'ico-warn'}"
              data-testid="ai-scope-status"
            >
              <Icon name={aiSession.effective_scope === 'mock' ? 'alert-triangle' : 'check-circle'} size={13} />
              {#if aiSession.effective_scope === 'personal'}
                個人 Copilot ({aiSession.login || '接続中'})
              {:else if aiSession.effective_scope === 'team'}
                チーム共通 AI（認証不要）
              {:else}
                オフライン検証モード
              {/if}
            </span>
          </div>
          <div class="gh-stat-item">
            <span class="gh-stat-label">アクティブプロバイダ</span>
            <span class="gh-stat-val"><code>{aiSession.effective_provider}</code></span>
          </div>
        </div>
        <p class="muted scope-note">
          GitHub Copilot を持たないメンバー（QC・マネジメント等）は個人ログイン不要でチーム共通 AI をそのまま利用できます。開発者が自分の Copilot 枠を使う場合のみ下の個人接続を行ってください。
        </p>
      </section>

      <!-- Tier 1: Personal Developer Copilot Connection (Exclusive Segmented Choice) -->
      <section class="gh-section personal-box">
        <div class="personal-head">
          <h4 class="gh-h4">
            <Icon name="users" size={13} class="ico-muted" />
            個人 GitHub Copilot 接続（開発者向け・このブラウザのみ有効）
          </h4>
          {#if aiSession.connected}
            <span class="badge ok">接続済 ({aiSession.mode})</span>
          {/if}
        </div>

        {#if aiSession.connected}
          <div class="connected-panel">
            <div class="connected-row">
              <div class="connected-meta">
                <span>アカウント: <strong>{aiSession.login || 'personal'}</strong></span>
                {#if aiSession.model}
                  <span class="muted">現在のモデル: <code>{aiSession.model}</code></span>
                {/if}
              </div>
              <div class="ai-actions-row">
                <button type="button" class="btn secondary small" disabled={testingAI} onclick={runAITest}>
                  <Icon name={testingAI ? 'loader' : 'play'} size={13} class={testingAI ? 'spin' : ''} />
                  {testingAI ? '接続テスト中...' : '接続テスト'}
                </button>
                <button type="button" class="btn danger small" disabled={disconnectingPersonal} onclick={disconnectPersonalSession}>
                  <Icon name="x" size={13} />
                  {disconnectingPersonal ? '解除中...' : '個人接続を解除'}
                </button>
              </div>
            </div>

            <!-- Dynamic Model Selector (ONLY after connection, populated from GET /api/ai/models) -->
            <div class="dynamic-model-row" data-testid="dynamic-model-section">
              <span class="field-inline-lbl">利用可能モデル</span>
              {#if loadingModels}
                <span class="muted scope-note">
                  <Icon name="loader" size={12} class="spin" />
                  アカウントの利用可能モデルを取得中...
                </span>
              {:else if availableModels.length > 0}
                <select
                  aria-label="個人セッションのモデル"
                  value={aiSession.model || availableModels[0]?.id || ''}
                  disabled={switchingModel}
                  onchange={(e) => changePersonalModel((e.currentTarget as HTMLSelectElement).value)}
                >
                  {#each availableModels as m (m.id)}
                    <option value={m.id}>{m.name !== m.id ? `${m.name} (${m.id})` : m.id}</option>
                  {/each}
                </select>
              {:else}
                <span class="muted scope-note">
                  {modelsError ? `モデル一覧を取得できませんでした（${modelsError}）` : 'アカウント既定モデルで実行されます'}
                </span>
              {/if}
            </div>
          </div>
        {:else}
          <!-- Mutually Exclusive Connection Method Selector -->
          <div class="method-segmented" role="radiogroup" aria-label="個人 Copilot 接続方式" data-testid="personal-method-tabs">
            {#if aiSession.oauth_available}
              <button
                type="button"
                role="radio"
                aria-checked={personalMethod === 'oauth'}
                class="method-seg-btn {personalMethod === 'oauth' ? 'active' : ''}"
                onclick={() => (personalMethod = 'oauth')}
              >
                <Icon name="git-branch" size={13} />
                GitHub SSO
              </button>
            {/if}
            {#if aiSession.local_cli_detected}
              <button
                type="button"
                role="radio"
                aria-checked={personalMethod === 'local-cli'}
                class="method-seg-btn {personalMethod === 'local-cli' ? 'active' : ''}"
                onclick={() => (personalMethod = 'local-cli')}
              >
                <Icon name="terminal" size={13} />
                ローカル Copilot CLI
              </button>
            {/if}
            <button
              type="button"
              role="radio"
              aria-checked={personalMethod === 'pat'}
              class="method-seg-btn {personalMethod === 'pat' ? 'active' : ''}"
              onclick={() => (personalMethod = 'pat')}
            >
              <Icon name="shield-check" size={13} />
              個人 PAT
            </button>
          </div>

          <div class="method-panel">
            {#if personalMethod === 'oauth' && aiSession.oauth_available}
              <p class="muted scope-note">
                GitHub アカウント（SSO / OAuth）でサインインし、あなたの Copilot 枠でこのブラウザセッションを接続します。
              </p>
              <div class="ai-actions-row">
                <a class="btn small oauth-btn" href="/api/auth/github/login">
                  <Icon name="git-branch" size={13} />
                  GitHub アカウントでサインイン
                </a>
              </div>
            {:else if personalMethod === 'local-cli' && aiSession.local_cli_detected}
              <p class="muted scope-note">
                ローカルにログイン済みの <code>copilot</code> CLI 認証情報をそのまま利用します（トークン入力不要）。
              </p>
              <div class="ai-actions-row">
                <button
                  type="button"
                  class="btn small"
                  disabled={connectingPersonal}
                  onclick={() => connectPersonalSession('local-cli')}
                >
                  <Icon name="check-circle" size={13} />
                  {connectingPersonal ? '接続中...' : 'ローカル CLI で個人接続'}
                </button>
              </div>
            {:else}
              <form
                class="personal-pat-form"
                onsubmit={(e) => {
                  e.preventDefault();
                  connectPersonalSession('pat');
                }}
              >
                <input
                  type="password"
                  bind:value={personalToken}
                  placeholder="個人用 Fine-grained PAT (github_pat_... · Copilot Requests 権限)"
                  aria-label="個人用 GitHub Copilot トークン"
                  autocomplete="off"
                  data-testid="personal-pat-input"
                />
                <button type="submit" class="btn small" disabled={connectingPersonal || !personalToken.trim()}>
                  <Icon name="check-circle" size={13} />
                  {connectingPersonal ? '接続中...' : '個人接続'}
                </button>
              </form>
            {/if}
            <p class="muted scope-note model-fetch-note">
              利用可能なモデル一覧は接続後にアカウント権限から自動取得されます。
            </p>
          </div>
        {/if}

        {#if connectError}
          <div class="gh-banner warn" role="alert" data-testid="personal-connect-error">
            <Icon name="alert-triangle" size={14} />
            <div><strong>接続失敗:</strong> {connectError}</div>
          </div>
        {/if}

        {#if testResult}
          <div class="gh-banner {testResult.ok ? 'ok' : 'warn'}">
            <Icon name={testResult.ok ? 'check-circle' : 'alert-triangle'} size={14} />
            <div>
              {#if testResult.ok}
                <strong>疎通OK</strong> ({testResult.provider} · {testResult.latency_ms}ms)
              {:else}
                <strong>接続失敗:</strong> {testResult.error}
              {/if}
            </div>
          </div>
        {/if}
      </section>

      <!-- Tier 2: Admin-Only Team Shared AI Settings -->
      {#if adminStatus.can_manage}
        <section class="gh-section admin-accordion">
          <button
            type="button"
            class="admin-toggle"
            aria-expanded={showAdminAI}
            data-testid="admin-ai-toggle"
            onclick={() => (showAdminAI = !showAdminAI)}
          >
            <span class="admin-toggle-title">
              <Icon name={showAdminAI ? 'chevron-down' : 'chevron-right'} size={14} class="ico-muted" />
              <Icon name="sliders" size={13} class="ico-muted" />
              管理者設定: チーム共通 AI（QC・マネジメント含む全員の既定）
            </span>
            <span class="badge neutral">{aiConfig.provider}</span>
          </button>

          {#if showAdminAI}
            <form class="admin-body" onsubmit={saveTeamAIProviderConfig}>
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
                  <span>既定モデル名（任意）</span>
                  <input
                    type="text"
                    bind:value={aiConfig.model}
                    placeholder="接続先プロバイダのモデルID"
                    disabled={aiConfig.provider === 'mock' || aiConfig.provider === 'cli'}
                    aria-label="AI モデル名"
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
              </div>
            </form>
          {/if}
        </section>
      {:else}
        <section class="gh-section admin-gate-box">
          <div class="section-head-row">
            <h4 class="gh-h4">
              <Icon name="server" size={13} class="ico-muted" />
              チーム共通 AI（サーバー既定）
            </h4>
            <span class="badge neutral">{aiSession.team_provider}</span>
          </div>
          {#if adminStatus.configured}
            <form class="admin-login-form" onsubmit={loginAdmin}>
              <input
                type="password"
                bind:value={adminTokenInput}
                placeholder="管理者トークンでチーム共通設定を解除"
                aria-label="管理者トークン"
                autocomplete="off"
              />
              <button type="submit" class="btn secondary small" disabled={adminBusy || !adminTokenInput.trim()}>
                <Icon name="shield-check" size={13} />
                管理者認証
              </button>
            </form>
          {:else}
            <p class="muted scope-note">チーム共通 AI の変更はサーバー管理者権限が必要です。</p>
          {/if}
        </section>
      {/if}
    {/if}
  </div>

  <div class="gh-modal-footer">
    <div class="gh-footer-left">
      <button type="button" class="btn secondary small" onclick={handleRecheck} disabled={rechecking}>
        <Icon name="refresh" size={13} />
        {rechecking ? '確認中...' : '設定状態を再確認'}
      </button>
      {#if activeTab === 'github' && configured && onSyncNow}
        <button type="button" class="btn small" onclick={onSyncNow}>
          <Icon name="refresh" size={13} />
          今すぐ GitHub 同期
        </button>
      {/if}
    </div>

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
    border-radius: var(--r-lg);
    z-index: 70;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    box-shadow: 0 22px 60px rgba(0, 0, 0, 0.55);
  }
  .icon-close-btn {
    padding: 5px;
    line-height: 1;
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
  .section-head-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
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
  .gh-banner.mock {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 9px 12px;
    border-radius: 8px;
    background: rgba(245, 158, 11, 0.1);
    border: 1px solid rgba(245, 158, 11, 0.32);
    color: var(--text);
    font-size: 0.82rem;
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
    font-size: 0.8rem;
    flex: 1;
    min-width: 240px;
  }
  .gh-mock-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }
  .gh-banner.ok {
    background: rgba(63, 185, 80, 0.1);
    border: 1px solid rgba(63, 185, 80, 0.35);
    color: #7ee787;
  }
  .personal-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .method-segmented {
    display: inline-flex;
    align-self: flex-start;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 3px;
    gap: 3px;
    flex-wrap: wrap;
  }
  .method-seg-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    background: transparent;
    border: 1px solid transparent;
    color: var(--muted);
    padding: 5px 11px;
    border-radius: 5px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition:
      background-color 140ms var(--ease-out),
      color 140ms var(--ease-out),
      border-color 140ms var(--ease-out);
  }
  .method-seg-btn:hover {
    color: var(--text);
  }
  .method-seg-btn.active {
    background: var(--panel-2);
    border-color: var(--amber);
    color: var(--text);
  }
  .method-panel {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-top: 2px;
  }
  .oauth-btn {
    text-decoration: none;
  }
  .personal-pat-form {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
  }
  .admin-login-form {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
  }
  .model-fetch-note {
    font-size: 11px;
  }
  .connected-panel {
    display: flex;
    flex-direction: column;
    gap: 10px;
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
  .dynamic-model-row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-top: 8px;
    border-top: 1px solid var(--border);
    flex-wrap: wrap;
  }
  .dynamic-model-row select {
    max-width: 320px;
  }
  .field-inline-lbl {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--muted);
    white-space: nowrap;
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
    font-size: 11px;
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
  .admin-role-bar {
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg);
    padding: 9px 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .admin-role-bar.is-admin {
    border-color: rgba(63, 185, 80, 0.4);
    background: rgba(63, 185, 80, 0.06);
  }
  .admin-role-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .admin-role-info {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 12.5px;
    line-height: 1.4;
  }
  .admin-role-actions {
    flex-shrink: 0;
  }
  .admin-login-drawer {
    border-top: 1px solid var(--border);
    padding-top: 8px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
</style>
