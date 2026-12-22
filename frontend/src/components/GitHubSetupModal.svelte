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
  import type { NotifyFn } from '../lib/toast';
  import Icon from './Icon.svelte';
  import AdminAuthSection from './settings/AdminAuthSection.svelte';
  import AiCopilotSection from './settings/AiCopilotSection.svelte';
  import GitHubReposSection from './settings/GitHubReposSection.svelte';
  import Modal from './ui/Modal.svelte';

  export type SettingsSection = 'personal-ai' | 'team-ai' | 'github' | 'admin';

  interface Props {
    health: HealthInfo | null;
    initialTab?: 'github' | 'copilot' | SettingsSection;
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

  function resolveSection(tab: string, focusAdmin: boolean): SettingsSection {
    if (focusAdmin || tab === 'admin') return 'admin';
    if (tab === 'copilot' || tab === 'personal-ai') return 'personal-ai';
    if (tab === 'team-ai') return 'team-ai';
    return 'github';
  }

  let activeSection = $state<SettingsSection>('github');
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
    activeSection = resolveSection(initialTab, initialFocusAdmin);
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
  size="xl"
  flushBody={true}
  titleId="gh-setup-title"
  closeTestId="modal-close-btn"
  {onClose}
>
  {#snippet header()}
    <div class="settings-head">
      <Icon name="sliders" size={15} class="ico-muted" />
      <h3 id="gh-setup-title" class="settings-head-title">設定</h3>
    </div>
  {/snippet}

  <div class="settings-layout">
    <div class="settings-nav" role="tablist" aria-orientation="vertical" aria-label="設定カテゴリ">
      <button
        type="button"
        role="tab"
        aria-selected={activeSection === 'personal-ai'}
        data-testid="settings-tab-personal-ai"
        class="settings-nav-item {activeSection === 'personal-ai' ? 'active' : ''}"
        onclick={() => (activeSection = 'personal-ai')}
      >
        <Icon name="users" size={14} />
        <span class="nav-lbl">個人 AI</span>
        <span class="nav-dot {aiSession.connected ? 'ok' : ''}"></span>
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={activeSection === 'team-ai'}
        data-testid="settings-tab-team-ai"
        class="settings-nav-item {activeSection === 'team-ai' ? 'active' : ''}"
        onclick={() => (activeSection = 'team-ai')}
      >
        <Icon name="cpu" size={14} />
        <span class="nav-lbl">チーム共通 AI</span>
        <span class="nav-dot {aiSession.team_configured ? 'ok' : ''}"></span>
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={activeSection === 'github'}
        data-testid="settings-tab-github"
        class="settings-nav-item {activeSection === 'github' ? 'active' : ''}"
        onclick={() => (activeSection = 'github')}
      >
        <Icon name="git-branch" size={14} />
        <span class="nav-lbl">GitHub 連携</span>
        <span class="nav-dot {configured || mockMode ? 'ok' : ''}"></span>
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={activeSection === 'admin'}
        data-testid="settings-tab-admin"
        class="settings-nav-item {activeSection === 'admin' ? 'active' : ''}"
        onclick={() => (activeSection = 'admin')}
      >
        <Icon name="shield-check" size={14} />
        <span class="nav-lbl">管理者認証</span>
        {#if adminStatus.can_manage}
          <span class="nav-tag ok">認証済</span>
        {/if}
      </button>

      <div class="settings-nav-foot">
        <button
          type="button"
          class="btn ghost small full nav-recheck"
          onclick={handleRecheck}
          disabled={rechecking}
        >
          <Icon name="refresh" size={13} class={rechecking ? 'spin' : ''} />
          <span>{rechecking ? '確認中...' : '設定状態を再確認'}</span>
        </button>
      </div>
    </div>

    <div class="gh-modal-body settings-pane" role="tabpanel">
      {#if activeSection === 'personal-ai'}
        <AiCopilotSection
          pane="personal"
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
          onRequestAdminLogin={() => (activeSection = 'admin')}
          {onNotify}
        />
      {:else if activeSection === 'team-ai'}
        <AiCopilotSection
          pane="team"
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
          onRequestAdminLogin={() => (activeSection = 'admin')}
          {onNotify}
        />
      {:else if activeSection === 'github'}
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
          onRequestAdminLogin={() => (activeSection = 'admin')}
          {onSyncNow}
          {onNotify}
        />
      {:else}
        <AdminAuthSection
          {adminStatus}
          {adminBusy}
          onLogin={loginAdmin}
          onLogout={logoutAdmin}
        />
      {/if}
    </div>
  </div>
</Modal>

<style>
  .settings-head {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .settings-head-title {
    margin: 0;
    font-size: var(--text-base);
    font-weight: 600;
    color: var(--text);
  }
  .settings-layout {
    display: grid;
    grid-template-columns: 196px minmax(0, 1fr);
    min-height: 440px;
    max-height: calc(90dvh - 54px);
  }
  .settings-nav {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 12px 8px;
    background: var(--bg);
    border-right: 1px solid var(--border);
  }
  .settings-nav-item {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 8px 10px;
    border: none;
    border-radius: var(--r-sm);
    background: transparent;
    color: var(--muted);
    font-family: inherit;
    font-size: var(--text-sm);
    font-weight: 500;
    text-align: left;
    cursor: pointer;
    transition:
      background-color 140ms var(--ease-out),
      color 140ms var(--ease-out);
  }
  .settings-nav-item:hover {
    background: rgba(237, 237, 239, 0.05);
    color: var(--text);
  }
  .settings-nav-item.active {
    background: var(--panel-2);
    color: var(--text);
    font-weight: 600;
  }
  .settings-nav-item.active::before {
    content: '';
    position: absolute;
    left: 0;
    top: 7px;
    bottom: 7px;
    width: 2px;
    border-radius: 0 2px 2px 0;
    background: var(--amber);
  }
  .nav-lbl {
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nav-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: rgba(237, 237, 239, 0.18);
    flex-shrink: 0;
  }
  .nav-dot.ok {
    background: var(--green);
  }
  .nav-tag {
    font-size: var(--text-xs);
    padding: 1px 6px;
    border-radius: 999px;
    flex-shrink: 0;
  }
  .settings-nav-foot {
    margin-top: auto;
    padding-top: 12px;
    border-top: 1px solid var(--border);
  }
  .nav-recheck {
    justify-content: flex-start;
  }
  .settings-pane {
    padding: 20px 24px;
    overflow-y: auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  @media (max-width: 680px) {
    .settings-layout {
      grid-template-columns: 1fr;
      min-height: 0;
    }
    .settings-nav {
      flex-direction: row;
      flex-wrap: wrap;
      border-right: none;
      border-bottom: 1px solid var(--border);
      padding: 8px;
    }
    .settings-nav-item {
      width: auto;
      padding: 6px 10px;
    }
    .settings-nav-foot {
      margin-top: 0;
      padding-top: 0;
      border-top: none;
      margin-left: auto;
    }
    .settings-pane {
      padding: 16px;
    }
  }
</style>
