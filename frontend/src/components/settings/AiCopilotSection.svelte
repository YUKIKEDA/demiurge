<script lang="ts">
  // @relation(SPEC-018)
  // @relation(SPEC-020)
  // @relation(SPEC-023)
  import {
    apiFetch,
    type AIProviderConfig,
    type AISessionStatus,
    type AITestResponse,
    type AdminStatus,
    type AvailableModel,
  } from '../../lib/api';
  import { aiConnectionModeJa, aiProviderJa } from '../../lib/glossary';
  import type { NotifyFn } from '../../lib/toast';
  import DarkSelect from '../DarkSelect.svelte';
  import Icon from '../Icon.svelte';
  import StatusBadge from '../ui/StatusBadge.svelte';

  type PersonalFamily = 'copilot' | 'claude' | 'openai' | 'gemini';
  type PersonalAuthMethod = 'oauth' | 'local-cli' | 'pat' | 'api-key';
  type PersonalCLIProvider = 'copilot-sdk' | 'claude-cli' | 'codex-cli' | 'antigravity-cli' | 'gemini-cli';

  interface Props {
    adminStatus: AdminStatus;
    adminBusy: boolean;
    aiSession: AISessionStatus;
    aiConfig: AIProviderConfig;
    personalMethod: PersonalAuthMethod;
    availableModels: AvailableModel[];
    loadingModels: boolean;
    modelsError: string;
    onSessionUpdated: (sess: AISessionStatus) => void;
    onConfigUpdated: (cfg: AIProviderConfig) => void;
    onModelsCleared: () => void;
    onReloadModels: () => Promise<void>;
    onReloadAIState: () => Promise<void>;
    onRefreshHealth: () => Promise<void>;
    onRequestAdminLogin?: () => void;
    onNotify: NotifyFn;
  }

  let {
    adminStatus,
    adminBusy,
    aiSession,
    aiConfig = $bindable(),
    personalMethod = $bindable(),
    availableModels,
    loadingModels,
    modelsError,
    onSessionUpdated,
    onConfigUpdated,
    onModelsCleared,
    onReloadModels,
    onReloadAIState,
    onRefreshHealth,
    onRequestAdminLogin,
    onNotify,
  }: Props = $props();

  let personalFamily = $state<PersonalFamily>('copilot');
  let selectedGeminiCLI = $state<'antigravity-cli' | 'gemini-cli'>('antigravity-cli');
  let personalToken = $state('');
  let customModelInput = $state('');
  let connectingPersonal = $state(false);
  let disconnectingPersonal = $state(false);
  let connectError = $state('');
  let switchingModel = $state(false);

  let showAdminAI = $state(false);
  let aiTokenInput = $state('');
  let savingAI = $state(false);
  let testingAI = $state(false);
  let testResult = $state<AITestResponse | null>(null);
  let lastSyncedSessionModel = '';

  $effect(() => {
    if (!adminStatus.can_manage) {
      showAdminAI = false;
    }
  });

  $effect(() => {
    const serverModel = aiSession.connected ? aiSession.model || '' : '';
    if (serverModel !== lastSyncedSessionModel) {
      lastSyncedSessionModel = serverModel;
      customModelInput = serverModel;
    }
  });

  $effect(() => {
    if (personalFamily === 'copilot') {
      if (personalMethod === 'api-key') {
        selectFamily('copilot');
      } else if (personalMethod === 'oauth' && !aiSession.oauth_available) {
        personalMethod = isCLIDetected('copilot') ? 'local-cli' : 'pat';
      } else if (personalMethod === 'local-cli' && !isCLIDetected('copilot')) {
        personalMethod = aiSession.oauth_available ? 'oauth' : 'pat';
      }
    } else if (personalMethod !== 'local-cli' && personalMethod !== 'api-key') {
      selectFamily(personalFamily);
    }
  });

  function familyFromProvider(provider?: string): PersonalFamily {
    switch (provider) {
      case 'anthropic':
      case 'claude-cli':
        return 'claude';
      case 'openai':
      case 'codex-cli':
        return 'openai';
      case 'gemini':
      case 'antigravity-cli':
      case 'gemini-cli':
        return 'gemini';
      default:
        return 'copilot';
    }
  }

  function isCLIDetected(key: 'copilot' | 'claude' | 'codex' | 'antigravity' | 'gemini'): boolean {
    if (key === 'copilot') {
      return Boolean(aiSession.local_cli_detected || aiSession.detected_clis?.copilot);
    }
    return Boolean(aiSession.detected_clis?.[key]);
  }

  function selectFamily(family: PersonalFamily) {
    personalFamily = family;
    connectError = '';
    personalToken = '';
    if (family === 'copilot') {
      if (aiSession.oauth_available) {
        personalMethod = 'oauth';
      } else if (isCLIDetected('copilot')) {
        personalMethod = 'local-cli';
      } else {
        personalMethod = 'pat';
      }
      return;
    }
    if (family === 'claude') {
      personalMethod = isCLIDetected('claude') ? 'local-cli' : 'api-key';
      return;
    }
    if (family === 'openai') {
      personalMethod = isCLIDetected('codex') ? 'local-cli' : 'api-key';
      return;
    }
    if (isCLIDetected('antigravity')) {
      selectedGeminiCLI = 'antigravity-cli';
      personalMethod = 'local-cli';
    } else if (isCLIDetected('gemini')) {
      selectedGeminiCLI = 'gemini-cli';
      personalMethod = 'local-cli';
    } else {
      personalMethod = 'api-key';
    }
  }

  function currentPersonalTarget(): { provider: string; mode: 'pat' | 'api-key' | 'local-cli' } {
    if (personalFamily === 'copilot') {
      return {
        provider: 'copilot-sdk',
        mode: personalMethod === 'local-cli' ? 'local-cli' : 'pat',
      };
    }
    if (personalFamily === 'claude') {
      return personalMethod === 'local-cli'
        ? { provider: 'claude-cli', mode: 'local-cli' }
        : { provider: 'anthropic', mode: 'api-key' };
    }
    if (personalFamily === 'openai') {
      return personalMethod === 'local-cli'
        ? { provider: 'codex-cli', mode: 'local-cli' }
        : { provider: 'openai', mode: 'api-key' };
    }
    return personalMethod === 'local-cli'
      ? { provider: selectedGeminiCLI, mode: 'local-cli' }
      : { provider: 'gemini', mode: 'api-key' };
  }

  function tokenPlaceholder(): string {
    if (personalFamily === 'claude') return 'Anthropic API キー (sk-ant-...)';
    if (personalFamily === 'openai') return 'OpenAI API キー (sk-...)';
    if (personalFamily === 'gemini') return 'Google Gemini API キー (AIza...)';
    return '個人用 Fine-grained PAT (github_pat_... · Copilot Requests 権限)';
  }

  function tokenAriaLabel(): string {
    if (personalFamily === 'claude') return '個人用 Anthropic API キー';
    if (personalFamily === 'openai') return '個人用 OpenAI API キー';
    if (personalFamily === 'gemini') return '個人用 Gemini API キー';
    return '個人用 GitHub Copilot トークン';
  }

  function cliDetectedForSelection(): boolean {
    if (personalFamily === 'claude') return isCLIDetected('claude');
    if (personalFamily === 'openai') return isCLIDetected('codex');
    if (personalFamily === 'gemini') {
      return selectedGeminiCLI === 'antigravity-cli' ? isCLIDetected('antigravity') : isCLIDetected('gemini');
    }
    return isCLIDetected('copilot');
  }

  function cliCommandLabel(provider: PersonalCLIProvider): string {
    switch (provider) {
      case 'claude-cli':
        return 'claude';
      case 'codex-cli':
        return 'codex';
      case 'antigravity-cli':
        return 'agy';
      case 'gemini-cli':
        return 'gemini';
      default:
        return 'copilot';
    }
  }

  async function connectPersonalSession(providerOverride?: string, modeOverride?: 'pat' | 'api-key' | 'local-cli') {
    const resolved = providerOverride && modeOverride ? { provider: providerOverride, mode: modeOverride } : currentPersonalTarget();
    const needsToken = resolved.mode === 'pat' || resolved.mode === 'api-key';
    if (needsToken && !personalToken.trim()) {
      onNotify(
        resolved.mode === 'pat' ? '個人用 Fine-grained PAT を入力してください' : '個人用 API キーを入力してください',
        'info',
      );
      return;
    }
    connectingPersonal = true;
    testResult = null;
    connectError = '';
    try {
      const updated = await apiFetch<AISessionStatus>('/api/ai/session/connect', {
        method: 'POST',
        body: JSON.stringify({
          provider: resolved.provider,
          mode: resolved.mode,
          token: needsToken ? personalToken.trim() : '',
        }),
      });
      onSessionUpdated(updated);
      personalToken = '';
      customModelInput = updated.model || '';
      await Promise.all([onRefreshHealth(), onReloadModels()]);
      onNotify(
        resolved.mode === 'local-cli'
          ? `${aiProviderJa(resolved.provider)} で個人セッションを接続しました`
          : `${aiProviderJa(resolved.provider)} の個人セッションを接続しました（このブラウザのみ有効）`,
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
    const cleaned = modelId.trim();
    if (!cleaned) return;
    switchingModel = true;
    try {
      const updated = await apiFetch<AISessionStatus>('/api/ai/session/model', {
        method: 'POST',
        body: JSON.stringify({ model: cleaned }),
      });
      onSessionUpdated(updated);
      customModelInput = cleaned;
      await onRefreshHealth();
      onNotify(`個人セッションのモデルを ${cleaned} に変更しました`, 'success');
    } catch (err) {
      onNotify('モデル変更失敗: ' + (err as Error).message, 'error');
    } finally {
      switchingModel = false;
    }
  }

  async function disconnectPersonalSession() {
    const prevProvider = aiSession.provider;
    disconnectingPersonal = true;
    testResult = null;
    try {
      const updated = await apiFetch<AISessionStatus>('/api/ai/session/disconnect', { method: 'POST' });
      onSessionUpdated(updated);
      customModelInput = '';
      lastSyncedSessionModel = '';
      selectFamily(familyFromProvider(prevProvider));
      if (prevProvider === 'gemini-cli') {
        selectedGeminiCLI = 'gemini-cli';
      } else if (prevProvider === 'antigravity-cli') {
        selectedGeminiCLI = 'antigravity-cli';
      }
      onModelsCleared();
      await onRefreshHealth();
      onNotify('個人 AI セッションを解除しました', 'success');
    } catch (err) {
      onNotify('解除失敗: ' + (err as Error).message, 'error');
    } finally {
      disconnectingPersonal = false;
    }
  }

  function isTeamCLIProvider(provider: string): boolean {
    return (
      provider === 'antigravity-cli' ||
      provider === 'claude-cli' ||
      provider === 'codex-cli' ||
      provider === 'gemini-cli'
    );
  }

  function isTeamAPIProvider(provider: string): boolean {
    return provider === 'anthropic' || provider === 'openai' || provider === 'gemini';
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
      onConfigUpdated(updated);
      aiTokenInput = '';
      await Promise.all([onReloadAIState(), onRefreshHealth()]);
      onNotify(`チーム共通 AI プロバイダを ${aiProviderJa(updated.active_name)} へ更新しました`, 'success');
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
</script>

<!-- 2-Tier AI Authentication (Personal Developer Override + Admin Team Shared Fallback) -->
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
          個人 AI ({aiProviderJa(aiSession.effective_provider)} · {aiSession.login || '接続中'})
        {:else if aiSession.effective_scope === 'team'}
          チーム共通 AI（認証不要）
        {:else}
          オフライン検証モード
        {/if}
      </span>
    </div>
    <div class="gh-stat-item">
      <span class="gh-stat-label">アクティブプロバイダ</span>
      <span class="gh-stat-val">{aiProviderJa(aiSession.effective_provider)}</span>
    </div>
  </div>
  <p class="muted scope-note">
    個人ログイン不要でチーム共通 AI をそのまま利用できます。開発者が自分の GitHub Copilot / Claude / Codex / Gemini・Antigravity 枠を使う場合のみ下の個人接続を行ってください。
  </p>
</section>

<!-- Tier 1: Personal Developer AI Connection -->
<section class="gh-section">
  <div class="personal-head">
    <h4 class="gh-h4">
      <Icon name="users" size={13} class="ico-muted" />
      個人 AI 接続（開発者向け・このブラウザのみ有効）
    </h4>
    {#if aiSession.connected}
      <StatusBadge tone="ok">接続済（{aiConnectionModeJa(aiSession.mode)}）</StatusBadge>
    {/if}
  </div>

  {#if aiSession.connected}
    <div class="connected-panel">
      <div class="connected-row">
        <div class="connected-meta">
          <span>アカウント: <strong>{aiSession.login || '個人アカウント'}</strong></span>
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
          <DarkSelect
            size="sm"
            ariaLabel="個人セッションのモデル"
            value={aiSession.model || availableModels[0]?.id || ''}
            disabled={switchingModel}
            onchange={(v) => changePersonalModel(v)}
            options={availableModels.map((m) => ({
              value: m.id,
              label: m.name !== m.id ? `${m.name} (${m.id})` : m.id,
            }))}
          />
        {:else}
          <form
            class="custom-model-form"
            onsubmit={(e) => {
              e.preventDefault();
              changePersonalModel(customModelInput);
            }}
          >
            <input
              type="text"
              bind:value={customModelInput}
              placeholder={modelsError ? '既定モデル (手動指定可)' : 'モデルIDを任意で指定'}
              aria-label="カスタムモデルID"
            />
            <button type="submit" class="btn secondary small" disabled={switchingModel || !customModelInput.trim()}>
              モデル適用
            </button>
          </form>
        {/if}
      </div>
    </div>
  {:else}
    <!-- Provider Family Selector -->
    <div class="method-segmented" role="radiogroup" aria-label="個人 AI ファミリ" data-testid="personal-provider-tabs">
      <button
        type="button"
        role="radio"
        aria-checked={personalFamily === 'copilot'}
        class="method-seg-btn {personalFamily === 'copilot' ? 'active' : ''}"
        onclick={() => selectFamily('copilot')}
      >
        Copilot
      </button>
      <button
        type="button"
        role="radio"
        aria-checked={personalFamily === 'claude'}
        class="method-seg-btn {personalFamily === 'claude' ? 'active' : ''}"
        onclick={() => selectFamily('claude')}
      >
        Claude
      </button>
      <button
        type="button"
        role="radio"
        aria-checked={personalFamily === 'openai'}
        class="method-seg-btn {personalFamily === 'openai' ? 'active' : ''}"
        onclick={() => selectFamily('openai')}
      >
        Codex / OpenAI
      </button>
      <button
        type="button"
        role="radio"
        aria-checked={personalFamily === 'gemini'}
        class="method-seg-btn {personalFamily === 'gemini' ? 'active' : ''}"
        onclick={() => selectFamily('gemini')}
      >
        Gemini / Antigravity
      </button>
    </div>

    <!-- Mutually Exclusive Connection Method Selector -->
    <div class="method-segmented" role="radiogroup" aria-label="個人 AI 接続方式" data-testid="personal-method-tabs">
      {#if personalFamily === 'copilot'}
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
        {#if isCLIDetected('copilot')}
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
      {:else if personalFamily === 'claude'}
        <button
          type="button"
          role="radio"
          aria-checked={personalMethod === 'local-cli'}
          class="method-seg-btn {personalMethod === 'local-cli' ? 'active' : ''}"
          onclick={() => (personalMethod = 'local-cli')}
        >
          <Icon name="terminal" size={13} />
          Claude Code CLI ({isCLIDetected('claude') ? '検出済' : '未検出'})
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={personalMethod === 'api-key'}
          class="method-seg-btn {personalMethod === 'api-key' ? 'active' : ''}"
          onclick={() => (personalMethod = 'api-key')}
        >
          <Icon name="shield-check" size={13} />
          Anthropic API キー
        </button>
      {:else if personalFamily === 'openai'}
        <button
          type="button"
          role="radio"
          aria-checked={personalMethod === 'local-cli'}
          class="method-seg-btn {personalMethod === 'local-cli' ? 'active' : ''}"
          onclick={() => (personalMethod = 'local-cli')}
        >
          <Icon name="terminal" size={13} />
          Codex CLI ({isCLIDetected('codex') ? '検出済' : '未検出'})
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={personalMethod === 'api-key'}
          class="method-seg-btn {personalMethod === 'api-key' ? 'active' : ''}"
          onclick={() => (personalMethod = 'api-key')}
        >
          <Icon name="shield-check" size={13} />
          OpenAI API キー
        </button>
      {:else}
        <button
          type="button"
          role="radio"
          aria-checked={personalMethod === 'local-cli' && selectedGeminiCLI === 'antigravity-cli'}
          class="method-seg-btn {personalMethod === 'local-cli' && selectedGeminiCLI === 'antigravity-cli' ? 'active' : ''}"
          onclick={() => {
            selectedGeminiCLI = 'antigravity-cli';
            personalMethod = 'local-cli';
          }}
        >
          <Icon name="terminal" size={13} />
          Antigravity CLI (agy · {isCLIDetected('antigravity') ? '検出済' : '未検出'})
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={personalMethod === 'local-cli' && selectedGeminiCLI === 'gemini-cli'}
          class="method-seg-btn {personalMethod === 'local-cli' && selectedGeminiCLI === 'gemini-cli' ? 'active' : ''}"
          onclick={() => {
            selectedGeminiCLI = 'gemini-cli';
            personalMethod = 'local-cli';
          }}
        >
          <Icon name="terminal" size={13} />
          Gemini CLI ({isCLIDetected('gemini') ? '検出済' : '未検出'})
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={personalMethod === 'api-key'}
          class="method-seg-btn {personalMethod === 'api-key' ? 'active' : ''}"
          onclick={() => (personalMethod = 'api-key')}
        >
          <Icon name="shield-check" size={13} />
          Gemini API キー
        </button>
      {/if}
    </div>

    <div class="method-panel">
      {#if personalFamily === 'copilot' && personalMethod === 'oauth' && aiSession.oauth_available}
        <p class="muted scope-note">
          GitHub アカウント（SSO / OAuth）でサインインし、あなたの Copilot 枠でこのブラウザセッションを接続します。
        </p>
        <div class="ai-actions-row">
          <a class="btn small oauth-btn" href="/api/auth/github/login">
            <Icon name="git-branch" size={13} />
            GitHub アカウントでサインイン
          </a>
        </div>
      {:else if personalMethod === 'local-cli'}
        {@const target = currentPersonalTarget()}
        {@const detected = cliDetectedForSelection()}
        <p class="muted scope-note">
          {#if detected}
            ローカルにログイン済みの <code>{cliCommandLabel(target.provider as PersonalCLIProvider)}</code> CLI 認証情報をそのまま利用します（トークン入力不要）。
          {:else}
            ローカルに <code>{cliCommandLabel(target.provider as PersonalCLIProvider)}</code> CLI が見つかりません。インストールしてログイン後に再確認するか、API キー方式を選択してください。
          {/if}
        </p>
        <div class="ai-actions-row">
          <button
            type="button"
            class="btn small"
            disabled={connectingPersonal || !detected}
            onclick={() => connectPersonalSession(target.provider, 'local-cli')}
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
            connectPersonalSession();
          }}
        >
          <input
            type="password"
            bind:value={personalToken}
            placeholder={tokenPlaceholder()}
            aria-label={tokenAriaLabel()}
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
        利用可能なモデル一覧は接続後にアカウント権限から自動取得されます（CLI で未対応の場合は手動指定できます）。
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
          <strong>疎通OK</strong>（{aiProviderJa(testResult.provider)} · {testResult.latency_ms}ms）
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
      <StatusBadge tone="neutral">{aiProviderJa(aiConfig.provider)}</StatusBadge>
    </button>

    {#if showAdminAI}
      <form class="admin-body" onsubmit={saveTeamAIProviderConfig}>
        <div class="ai-grid-2">
          <label class="field-lbl">
            <span>チーム共通 AI プロバイダ</span>
            <DarkSelect
              bind:value={aiConfig.provider}
              ariaLabel="AI プロバイダ"
              options={[
                { value: 'http', label: 'OpenAI 互換 HTTP / Azure OpenAI (BYOK・チーム推奨)' },
                { value: 'copilot-sdk', label: 'GitHub Copilot SDK (サーバー共通)' },
                { value: 'antigravity-cli', label: 'Antigravity CLI (agy · ローカル)' },
                { value: 'claude-cli', label: 'Claude Code CLI (ローカル)' },
                { value: 'codex-cli', label: 'OpenAI Codex CLI (ローカル)' },
                { value: 'gemini-cli', label: 'Google Gemini CLI (ローカル)' },
                { value: 'anthropic', label: 'Claude API (Anthropic Messages API)' },
                { value: 'openai', label: 'OpenAI / Codex API' },
                { value: 'gemini', label: 'Google Gemini REST API' },
                { value: 'cli', label: '汎用 CLI ラッパーコマンド' },
                { value: 'mock', label: 'Mock (オフライン検証用)' },
              ]}
            />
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
              <input type="text" bind:value={aiConfig.cli_path} placeholder="例: copilot" />
            </label>
            <label class="field-lbl">
              <span>Copilot CLI サーバーURL (任意)</span>
              <input type="text" bind:value={aiConfig.cli_url} placeholder="例: http://127.0.0.1:4321" />
            </label>
          </div>
        {:else if isTeamCLIProvider(aiConfig.provider)}
          <label class="field-lbl">
            <span>CLI バイナリパス (任意: 空で PATH から自動検出)</span>
            <input type="text" bind:value={aiConfig.cli_path} placeholder="例: {cliCommandLabel(aiConfig.provider as PersonalCLIProvider)}" />
          </label>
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
        {:else if isTeamAPIProvider(aiConfig.provider)}
          <label class="field-lbl">
            <span>API エンドポイント URL 上書き (任意: 空で公式既定値)</span>
            <input
              type="text"
              bind:value={aiConfig.api_url}
              placeholder={aiConfig.provider === 'anthropic'
                ? 'https://api.anthropic.com/v1/messages'
                : aiConfig.provider === 'gemini'
                  ? 'https://generativelanguage.googleapis.com/v1beta'
                  : 'https://api.openai.com/v1/chat/completions'}
            />
          </label>
        {/if}

        {#if aiConfig.provider !== 'mock' && !isTeamCLIProvider(aiConfig.provider)}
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
  <section class="gh-section">
    <div class="section-head-row">
      <h4 class="gh-h4">
        <Icon name="server" size={13} class="ico-muted" />
        チーム共通 AI（サーバー既定）
      </h4>
      <StatusBadge tone="neutral">{aiProviderJa(aiSession.team_provider)}</StatusBadge>
    </div>
    {#if adminStatus.configured}
      <div class="admin-redirect-row">
        <p class="muted scope-note" style="margin:0;">チーム共通 AI の変更には上部の「管理者認証」からログインしてください。</p>
        {#if onRequestAdminLogin}
          <button type="button" class="btn secondary small" disabled={adminBusy} onclick={onRequestAdminLogin}>
            <Icon name="shield-check" size={13} />
            管理者認証を開く
          </button>
        {/if}
      </div>
    {:else}
      <p class="muted scope-note">チーム共通 AI の変更はサーバー管理者権限が必要です。</p>
    {/if}
  </section>
{/if}

<style>
  .gh-section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .section-head-row,
  .personal-head {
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
  .ico-blue {
    color: var(--blue);
  }
  .scope-note {
    margin: 0;
    font-size: var(--text-xs);
    line-height: 1.45;
  }
  .model-fetch-note {
    font-size: var(--text-xs);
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
    font-size: var(--text-xs);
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
  .admin-redirect-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .personal-pat-form {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
  }
  .custom-model-form {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: 1;
    max-width: 340px;
  }
  .custom-model-form input {
    min-width: 0;
    flex: 1;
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
    font-size: var(--text-sm);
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
  .dynamic-model-row :global(.ds-root) {
    max-width: 320px;
  }
  .field-inline-lbl {
    font-size: var(--text-xs);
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
    font-size: var(--text-xs);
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
    font-size: var(--text-xs);
    color: var(--muted);
    min-width: 0;
  }
  .ai-actions-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
</style>
