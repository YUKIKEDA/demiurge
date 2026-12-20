<script lang="ts">
  // @relation(SPEC-016)
  // @relation(SPEC-018)
  // @relation(SPEC-019)
  // @relation(SPEC-020)
  // @relation(SPEC-023)
  import {
    apiFetch,
    type AIProviderConfig,
    type AIModelsResponse,
    type AISessionStatus,
    type AdminStatus,
    type AvailableModel,
    type GitHubRepo,
    type HealthInfo,
  } from '../lib/api';
  import { onMount } from 'svelte';
  import { GLOSSARY } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import Icon from './Icon.svelte';
  import AdminAuthSection from './settings/AdminAuthSection.svelte';
  import AiCopilotSection from './settings/AiCopilotSection.svelte';
  import GitHubReposSection from './settings/GitHubReposSection.svelte';
  import Modal from './ui/Modal.svelte';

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
  let rechecking = $state(false);
  let aiMethodInitialized = false;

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
  let adminBusy = $state(false);
  let showAdminLoginBox = $state(false);

  // Watched repositories state
  let repos = $state<GitHubRepo[]>([]);
  let loadingRepos = $state(true);

  // AI state (Tier 1 personal + Tier 2 team)
  let aiSession = $state<AISessionStatus>({
    connected: false,
    effective_scope: 'mock',
    effective_provider: 'mock',
    oauth_available: false,
    local_cli_detected: false,
    team_configured: false,
    team_provider: 'mock',
  });
  let personalMethod = $state<'oauth' | 'local-cli' | 'pat' | 'api-key'>('pat');
  let availableModels = $state<AvailableModel[]>([]);
  let loadingModels = $state(false);
  let modelsError = $state('');
  let aiConfig = $state<AIProviderConfig>({
    provider: 'mock',
    model: '',
    cli_path: '',
    cli_url: '',
    cli_cmd: '',
    api_url: '',
    token_set: false,
    active_name: 'mock',
    configured: false,
    reason: '',
  });

  $effect(() => {
    activeTab = initialTab;
    if (initialFocusAdmin) {
      showAdminLoginBox = true;
    }
  });

  onMount(() => {
    loadAll();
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
      if (!aiMethodInitialized) {
        aiMethodInitialized = true;
        if (sess.oauth_available) {
          personalMethod = 'oauth';
        } else if (sess.local_cli_detected || sess.detected_clis?.copilot) {
          personalMethod = 'local-cli';
        } else {
          personalMethod = 'pat';
        }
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

  async function loginAdmin(token: string): Promise<boolean> {
    if (!token.trim()) {
      onNotify('管理者トークンを入力してください', 'info');
      return false;
    }
    adminBusy = true;
    try {
      adminStatus = await apiFetch<AdminStatus>('/api/admin/login', {
        method: 'POST',
        body: JSON.stringify({ token: token.trim() }),
      });
      await onRefreshHealth();
      onNotify('管理者として認証しました', 'success');
      return true;
    } catch (err) {
      onNotify('管理者認証失敗: ' + (err as Error).message, 'error');
      return false;
    } finally {
      adminBusy = false;
    }
  }

  async function logoutAdmin() {
    adminBusy = true;
    try {
      adminStatus = await apiFetch<AdminStatus>('/api/admin/logout', { method: 'POST' });
      await onRefreshHealth();
      onNotify('管理者セッションを終了しました', 'success');
    } catch (err) {
      onNotify('管理者ログアウト失敗: ' + (err as Error).message, 'error');
    } finally {
      adminBusy = false;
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

  let mockMode = $derived(health?.github_mock_mode ?? false);
  let tokenSet = $derived(health?.github_token_set ?? false);
  let repoCount = $derived(health?.github_repo_count ?? repos.length);
  let configured = $derived(health?.github_configured ?? false);
</script>

<Modal
  size="lg"
  titleId="gh-setup-title"
  closeTestId="modal-close-btn"
  footerAlign="between"
  {onClose}
>
  {#snippet header()}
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
          AI / GitHub Copilot SDK
        </button>
      </div>
    </div>
  {/snippet}

  <AdminAuthSection
    {adminStatus}
    {adminBusy}
    {activeTab}
    bind:showLoginBox={showAdminLoginBox}
    onLogin={loginAdmin}
    onLogout={logoutAdmin}
  />

  {#if activeTab === 'github'}
    <GitHubReposSection
      {adminStatus}
      {repos}
      {loadingRepos}
      {mockMode}
      {tokenSet}
      {repoCount}
      {configured}
      onReloadRepos={loadRepos}
      {onRefreshHealth}
      {onNotify}
    />
  {:else}
    <AiCopilotSection
      {adminStatus}
      {adminBusy}
      {aiSession}
      bind:aiConfig
      bind:personalMethod
      {availableModels}
      {loadingModels}
      {modelsError}
      onSessionUpdated={(sess) => (aiSession = sess)}
      onConfigUpdated={(cfg) => (aiConfig = cfg)}
      onModelsCleared={() => {
        availableModels = [];
        modelsError = '';
      }}
      onReloadModels={loadAvailableModels}
      onReloadAIState={loadAIState}
      {onRefreshHealth}
      onRequestAdminLogin={() => (showAdminLoginBox = true)}
      {onNotify}
    />
  {/if}

  {#snippet footer()}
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
  {/snippet}
</Modal>

<style>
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
    font-size: var(--text-xs);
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
  .gh-footer-left {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
</style>
