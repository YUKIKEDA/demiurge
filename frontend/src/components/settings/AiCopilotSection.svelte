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
    pane?: 'personal' | 'team';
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
    pane = 'personal',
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

  let aiTokenInput = $state('');
  let savingAI = $state(false);
  let testingAI = $state(false);
  let testResult = $state<AITestResponse | null>(null);
  let lastSyncedSessionModel = '';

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
    if (personalFamily === 'claude') return 'sk-ant-...';
    if (personalFamily === 'openai') return 'sk-...';
    if (personalFamily === 'gemini') return 'AIza...';
    return 'github_pat_...';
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
          : `${aiProviderJa(resolved.provider)} の個人セッションを接続しました`,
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
      onNotify(`モデルを ${cleaned} に変更しました`, 'success');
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
      onNotify(`チーム共通 AI を ${aiProviderJa(updated.active_name)} へ更新しました`, 'success');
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

{#if pane === 'personal'}
  <div class="pane-head">
    <div class="pane-title-row">
      <h4 class="pane-title">個人 AI</h4>
      {#if aiSession.connected}
        <StatusBadge tone="ok">接続済 · {aiConnectionModeJa(aiSession.mode)}</StatusBadge>
      {/if}
    </div>
    <p class="pane-desc">このブラウザセッションだけで使う自分の AI 接続を設定します。</p>
  </div>

  <!-- Compact single-line effective status -->
  <div class="scope-strip" data-testid="ai-scope-status">
    <span class="scope-dot {aiSession.effective_scope === 'personal' ? 'ok' : aiSession.effective_scope === 'team' ? 'blue' : ''}"></span>
    <span class="scope-lbl">現在の実行経路:</span>
    <strong>
      {#if aiSession.effective_scope === 'personal'}
        個人 AI · {aiProviderJa(aiSession.effective_provider)}
      {:else if aiSession.effective_scope === 'team'}
        チーム共通 AI · {aiProviderJa(aiSession.effective_provider)}
      {:else}
        オフライン検証モード
      {/if}
    </strong>
  </div>

  {#if aiSession.connected}
    <div class="connected-block">
      <div class="connected-row">
        <div class="connected-meta">
          <strong>{aiSession.login || '個人アカウント'}</strong>
          {#if aiSession.model}
            <code class="muted">{aiSession.model}</code>
          {/if}
        </div>
        <div class="inline-actions">
          <button type="button" class="btn secondary small" disabled={testingAI} onclick={runAITest}>
            <Icon name={testingAI ? 'loader' : 'play'} size={12} class={testingAI ? 'spin' : ''} />
            {testingAI ? '確認中...' : '疎通テスト'}
          </button>
          <button type="button" class="btn danger small" disabled={disconnectingPersonal} onclick={disconnectPersonalSession}>
            {disconnectingPersonal ? '解除中...' : '個人接続を解除'}
          </button>
        </div>
      </div>

      <div class="field-group" data-testid="dynamic-model-section">
        <span class="field-label">モデル</span>
        {#if loadingModels}
          <span class="muted field-hint">
            <Icon name="loader" size={12} class="spin" />
            利用可能モデルを取得中...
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
            class="input-row"
            onsubmit={(e) => {
              e.preventDefault();
              changePersonalModel(customModelInput);
            }}
          >
            <input
              type="text"
              bind:value={customModelInput}
              placeholder={modelsError ? '既定モデル (手動指定可)' : 'モデルIDを入力'}
              aria-label="カスタムモデルID"
            />
            <button type="submit" class="btn secondary small" disabled={switchingModel || !customModelInput.trim()}>
              適用
            </button>
          </form>
        {/if}
      </div>
    </div>
  {:else}
    <div class="field-group">
      <span class="field-label">プロバイダ</span>
      <div class="seg-bar" role="radiogroup" aria-label="個人 AI ファミリ" data-testid="personal-provider-tabs">
        <button
          type="button"
          role="radio"
          aria-checked={personalFamily === 'copilot'}
          class="seg-item {personalFamily === 'copilot' ? 'active' : ''}"
          onclick={() => selectFamily('copilot')}
        >
          Copilot
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={personalFamily === 'claude'}
          class="seg-item {personalFamily === 'claude' ? 'active' : ''}"
          onclick={() => selectFamily('claude')}
        >
          Claude
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={personalFamily === 'openai'}
          class="seg-item {personalFamily === 'openai' ? 'active' : ''}"
          onclick={() => selectFamily('openai')}
        >
          Codex / OpenAI
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={personalFamily === 'gemini'}
          class="seg-item {personalFamily === 'gemini' ? 'active' : ''}"
          onclick={() => selectFamily('gemini')}
        >
          Gemini / Antigravity
        </button>
      </div>
    </div>

    <div class="field-group">
      <span class="field-label">接続方式</span>
      <div class="seg-bar" role="radiogroup" aria-label="個人 AI 接続方式" data-testid="personal-method-tabs">
        {#if personalFamily === 'copilot'}
          {#if aiSession.oauth_available}
            <button
              type="button"
              role="radio"
              aria-checked={personalMethod === 'oauth'}
              class="seg-item {personalMethod === 'oauth' ? 'active' : ''}"
              onclick={() => (personalMethod = 'oauth')}
            >
              GitHub SSO
            </button>
          {/if}
          {#if isCLIDetected('copilot')}
            <button
              type="button"
              role="radio"
              aria-checked={personalMethod === 'local-cli'}
              class="seg-item {personalMethod === 'local-cli' ? 'active' : ''}"
              onclick={() => (personalMethod = 'local-cli')}
            >
              Copilot CLI
            </button>
          {/if}
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'pat'}
            class="seg-item {personalMethod === 'pat' ? 'active' : ''}"
            onclick={() => (personalMethod = 'pat')}
          >
            個人 PAT
          </button>
        {:else if personalFamily === 'claude'}
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'local-cli'}
            class="seg-item {personalMethod === 'local-cli' ? 'active' : ''}"
            onclick={() => (personalMethod = 'local-cli')}
          >
            Claude Code CLI ({isCLIDetected('claude') ? '検出済' : '未検出'})
          </button>
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'api-key'}
            class="seg-item {personalMethod === 'api-key' ? 'active' : ''}"
            onclick={() => (personalMethod = 'api-key')}
          >
            Anthropic API キー
          </button>
        {:else if personalFamily === 'openai'}
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'local-cli'}
            class="seg-item {personalMethod === 'local-cli' ? 'active' : ''}"
            onclick={() => (personalMethod = 'local-cli')}
          >
            Codex CLI ({isCLIDetected('codex') ? '検出済' : '未検出'})
          </button>
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'api-key'}
            class="seg-item {personalMethod === 'api-key' ? 'active' : ''}"
            onclick={() => (personalMethod = 'api-key')}
          >
            OpenAI API キー
          </button>
        {:else}
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'local-cli' && selectedGeminiCLI === 'antigravity-cli'}
            class="seg-item {personalMethod === 'local-cli' && selectedGeminiCLI === 'antigravity-cli' ? 'active' : ''}"
            onclick={() => {
              selectedGeminiCLI = 'antigravity-cli';
              personalMethod = 'local-cli';
            }}
          >
            Antigravity CLI ({isCLIDetected('antigravity') ? '検出済' : '未検出'})
          </button>
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'local-cli' && selectedGeminiCLI === 'gemini-cli'}
            class="seg-item {personalMethod === 'local-cli' && selectedGeminiCLI === 'gemini-cli' ? 'active' : ''}"
            onclick={() => {
              selectedGeminiCLI = 'gemini-cli';
              personalMethod = 'local-cli';
            }}
          >
            Gemini CLI ({isCLIDetected('gemini') ? '検出済' : '未検出'})
          </button>
          <button
            type="button"
            role="radio"
            aria-checked={personalMethod === 'api-key'}
            class="seg-item {personalMethod === 'api-key' ? 'active' : ''}"
            onclick={() => (personalMethod = 'api-key')}
          >
            Gemini API キー
          </button>
        {/if}
      </div>

      {#if personalFamily === 'copilot' && personalMethod === 'oauth' && aiSession.oauth_available}
        <p class="field-hint">GitHub アカウントでサインインしてこのブラウザのみ接続します。</p>
        <div>
          <a class="btn small oauth-btn" href="/api/auth/github/login">
            GitHub アカウントでサインイン
          </a>
        </div>
      {:else if personalMethod === 'local-cli'}
        {@const target = currentPersonalTarget()}
        {@const detected = cliDetectedForSelection()}
        <p class="field-hint">
          {#if detected}
            ローカルの <code>{cliCommandLabel(target.provider as PersonalCLIProvider)}</code> CLI のログイン状態を利用します（キー入力不要）。
          {:else}
            <code>{cliCommandLabel(target.provider as PersonalCLIProvider)}</code> CLI が未検出です。ログイン後に再確認するか API キーを使用してください。
          {/if}
        </p>
        <div>
          <button
            type="button"
            class="btn small"
            disabled={connectingPersonal || !detected}
            onclick={() => connectPersonalSession(target.provider, 'local-cli')}
          >
            {connectingPersonal ? '接続中...' : 'ローカル CLI で個人接続'}
          </button>
        </div>
      {:else}
        <form
          class="input-row"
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
            {connectingPersonal ? '接続中...' : '個人接続'}
          </button>
        </form>
        <p class="field-hint">
          モデル一覧は接続後に自動取得されます。トークンはこのブラウザセッションでのみ保持されます。
        </p>
      {/if}
    </div>
  {/if}

  {#if connectError}
    <div class="inline-alert ng" role="alert" data-testid="personal-connect-error">
      <Icon name="alert-triangle" size={14} />
      <span>{connectError}</span>
    </div>
  {/if}

  {#if testResult}
    <div class="inline-alert {testResult.ok ? 'ok' : 'ng'}" role="status">
      <Icon name={testResult.ok ? 'check-circle' : 'alert-triangle'} size={14} />
      <span>
        {#if testResult.ok}
          疎通OK · {aiProviderJa(testResult.provider)} ({testResult.latency_ms}ms)
        {:else}
          接続失敗: {testResult.error}
        {/if}
      </span>
    </div>
  {/if}
{:else}
  <div class="pane-head">
    <div class="pane-title-row">
      <h4 class="pane-title">チーム共通 AI</h4>
      <StatusBadge tone={aiSession.team_configured ? 'ok' : 'neutral'}>
        {aiProviderJa(aiSession.team_provider)}
      </StatusBadge>
    </div>
    <p class="pane-desc">個人接続をしていないメンバー全員に適用される既定プロバイダです。</p>
  </div>

  {#if !adminStatus.can_manage}
    <div class="readonly-gate">
      <span class="muted">
        {adminStatus.configured
          ? '設定を変更するには管理者認証が必要です。'
          : 'サーバー管理者権限が必要です。'}
      </span>
      {#if adminStatus.configured && onRequestAdminLogin}
        <button type="button" class="btn secondary small" disabled={adminBusy} onclick={onRequestAdminLogin}>
          管理者認証を開く
        </button>
      {/if}
    </div>
  {:else}
    <form class="team-form" onsubmit={saveTeamAIProviderConfig}>
      <label class="field-group">
        <span class="field-label">AI プロバイダ</span>
        <DarkSelect
          bind:value={aiConfig.provider}
          ariaLabel="AI プロバイダ"
          options={[
            { value: 'http', label: 'OpenAI 互換 HTTP / Azure OpenAI (チーム推奨)' },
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

      <label class="field-group">
        <span class="field-label">既定モデル名（任意）</span>
        <input
          type="text"
          bind:value={aiConfig.model}
          placeholder="接続先プロバイダのモデルID"
          disabled={aiConfig.provider === 'mock' || aiConfig.provider === 'cli'}
          aria-label="AI モデル名"
        />
      </label>

      {#if aiConfig.provider === 'copilot-sdk'}
        <div class="field-row-2">
          <label class="field-group">
            <span class="field-label">Copilot CLI パス（任意）</span>
            <input type="text" bind:value={aiConfig.cli_path} placeholder="copilot" />
          </label>
          <label class="field-group">
            <span class="field-label">Copilot CLI サーバーURL（任意）</span>
            <input type="text" bind:value={aiConfig.cli_url} placeholder="http://127.0.0.1:4321" />
          </label>
        </div>
      {:else if isTeamCLIProvider(aiConfig.provider)}
        <label class="field-group">
          <span class="field-label">CLI バイナリパス（任意）</span>
          <input type="text" bind:value={aiConfig.cli_path} placeholder={cliCommandLabel(aiConfig.provider as PersonalCLIProvider)} />
        </label>
      {:else if aiConfig.provider === 'cli'}
        <label class="field-group">
          <span class="field-label">CLI コマンド</span>
          <input type="text" bind:value={aiConfig.cli_cmd} placeholder="gh copilot ..." required />
        </label>
      {:else if aiConfig.provider === 'http'}
        <label class="field-group">
          <span class="field-label">Chat Completions URL</span>
          <input type="text" bind:value={aiConfig.api_url} placeholder="https://your-org-llm-proxy/v1/chat/completions" required />
        </label>
      {:else if isTeamAPIProvider(aiConfig.provider)}
        <label class="field-group">
          <span class="field-label">API エンドポイント URL 上書き（任意）</span>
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
        <label class="field-group">
          <span class="field-label">サーバー共通 API キー / トークン（任意・空欄で既存維持）</span>
          <input type="password" bind:value={aiTokenInput} placeholder="sk-... または ghp_..." autocomplete="off" />
        </label>
      {/if}

      <div class="inline-actions">
        <button type="submit" class="btn small" disabled={savingAI}>
          {savingAI ? '保存中...' : 'チーム設定を保存'}
        </button>
        <button type="button" class="btn secondary small" disabled={testingAI} onclick={runAITest}>
          <Icon name={testingAI ? 'loader' : 'play'} size={12} class={testingAI ? 'spin' : ''} />
          {testingAI ? '確認中...' : '疎通テスト'}
        </button>
      </div>
    </form>

    {#if testResult}
      <div class="inline-alert {testResult.ok ? 'ok' : 'ng'}" role="status">
        <Icon name={testResult.ok ? 'check-circle' : 'alert-triangle'} size={14} />
        <span>
          {#if testResult.ok}
            疎通OK · {aiProviderJa(testResult.provider)} ({testResult.latency_ms}ms)
          {:else}
            接続失敗: {testResult.error}
          {/if}
        </span>
      </div>
    {/if}
  {/if}
{/if}

<style>
  .pane-head {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .pane-title-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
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
  .scope-strip {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    font-size: var(--text-sm);
  }
  .scope-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--amber);
    flex-shrink: 0;
  }
  .scope-dot.ok {
    background: var(--green);
  }
  .scope-dot.blue {
    background: var(--blue);
  }
  .scope-lbl {
    color: var(--muted);
  }
  .field-group {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .field-label {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--text-sec);
  }
  .field-hint {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--muted);
    line-height: 1.5;
  }
  .field-row-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  @media (max-width: 560px) {
    .field-row-2 {
      grid-template-columns: 1fr;
    }
  }
  .seg-bar {
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 3px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--r-sm);
    flex-wrap: wrap;
  }
  .seg-item {
    flex: 1 1 auto;
    height: 30px;
    padding: 0 10px;
    border: none;
    border-radius: 4px;
    background: transparent;
    color: var(--muted);
    font-family: inherit;
    font-size: var(--text-xs);
    font-weight: 500;
    white-space: nowrap;
    cursor: pointer;
    transition:
      background-color 140ms var(--ease-out),
      color 140ms var(--ease-out);
  }
  .seg-item:hover {
    color: var(--text);
    background: rgba(237, 237, 239, 0.04);
  }
  .seg-item.active {
    background: var(--panel-3);
    color: var(--text);
    font-weight: 600;
  }
  .input-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
  }
  .connected-block {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 14px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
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
    gap: 8px;
    font-size: var(--text-sm);
  }
  .team-form {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .inline-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .oauth-btn {
    text-decoration: none;
  }
  .inline-alert {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    border-radius: var(--r-sm);
    font-size: var(--text-xs);
  }
  .readonly-gate {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    padding: 12px;
    border-radius: var(--r-sm);
    background: var(--panel-2);
    font-size: var(--text-xs);
  }
</style>
