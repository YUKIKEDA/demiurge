<script lang="ts">
  import { apiFetch, getOperator, setOperator, type HealthInfo } from './lib/api';
  import IntakeGrillTab from './components/IntakeGrillTab.svelte';
  import SpecsRunnerTab from './components/SpecsRunnerTab.svelte';
  import TraceMatrixTab from './components/TraceMatrixTab.svelte';
  import StatsTreemapTab from './components/StatsTreemapTab.svelte';

  type TabName = 'intake' | 'specs' | 'matrix' | 'stats';

  let activeTab = $state<TabName>('intake');
  let operator = $state(getOperator());
  let health = $state<HealthInfo | null>(null);
  let selectedComponent = $state('');
  let toast = $state('');
  let logModal = $state<{ title: string; text: string } | null>(null);
  let seedVersion = $state(0);

  let toastTimer: number | undefined;
  function notify(msg: string) {
    toast = msg;
    clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => (toast = ''), 3200);
  }

  $effect(() => {
    apiFetch<HealthInfo>('/api/health')
      .then((h) => (health = h))
      .catch(() => (health = null));
  });

  function updateOperator() {
    setOperator(operator);
    notify(`操作者を ${getOperator()} に設定しました`);
  }

  async function syncGithub() {
    try {
      await apiFetch('/api/github/sync', { method: 'POST' });
      notify('GitHub Polling同期を開始しました');
    } catch (e) {
      notify('同期エラー: ' + (e as Error).message);
    }
  }

  async function seedDemo() {
    try {
      const r = await apiFetch<{ specs: string[] }>('/api/demo/seed', { method: 'POST' });
      seedVersion += 1;
      notify(`サンプル投入完了 (${(r.specs || []).join(', ')})`);
    } catch (e) {
      notify('投入エラー: ' + (e as Error).message);
    }
  }
</script>

<aside>
  <div class="brand">
    <img src="/favicon.svg" width="28" height="28" alt="Demiurge" />
    <span>Demiurge</span>
  </div>

  <nav class="nav">
    <button class="nav-btn {activeTab === 'intake' ? 'active' : ''}" onclick={() => (activeTab = 'intake')}>1. Intake &amp; AI Grill</button>
    <button class="nav-btn {activeTab === 'specs' ? 'active' : ''}" onclick={() => (activeTab = 'specs')}>2. 要件・仕様 &amp; 実装</button>
    <button class="nav-btn {activeTab === 'matrix' ? 'active' : ''}" onclick={() => (activeTab = 'matrix')}>3. トレーサビリティ</button>
    <button class="nav-btn {activeTab === 'stats' ? 'active' : ''}" onclick={() => (activeTab = 'stats')}>4. 統計・ツリーマップ</button>
  </nav>

  <div class="sidebar-footer">
    <label class="field-label" for="op">操作者 (X-Demi-User)</label>
    <input id="op" type="text" bind:value={operator} onchange={updateOperator} />
    <div class="status-line">API: {health ? health.status : 'オフライン'}</div>
    <div class="status-line muted">AI: {health ? health.ai_provider : '-'}</div>
    <button class="btn secondary full" onclick={syncGithub}>GitHub 今すぐ同期</button>
    <button class="btn ghost full" onclick={seedDemo}>サンプルデータ投入</button>
  </div>
</aside>

<main>
  {#key seedVersion}
    {#if activeTab === 'intake'}
      <IntakeGrillTab onNotify={notify} onApproved={() => (activeTab = 'specs')} />
    {:else if activeTab === 'specs'}
      <SpecsRunnerTab
        initialComponent={selectedComponent}
        onNotify={notify}
        onOpenLog={(title, text) => (logModal = { title, text })}
      />
    {:else if activeTab === 'matrix'}
      <TraceMatrixTab onNotify={notify} />
    {:else}
      <StatsTreemapTab
        onNotify={notify}
        onSelectComponent={(c) => {
          selectedComponent = c;
          activeTab = 'specs';
        }}
      />
    {/if}
  {/key}
</main>

{#if logModal}
  <div class="modal-backdrop" role="presentation" onclick={() => (logModal = null)}></div>
  <div class="modal">
    <div class="modal-header">
      <h3 class="mt-0 mb-0">{logModal.title}</h3>
      <button class="btn secondary small" onclick={() => (logModal = null)}>閉じる</button>
    </div>
    <div class="modal-body">
      <pre class="log-view">{logModal.text}</pre>
    </div>
  </div>
{/if}

{#if toast}
  <div class="toast">{toast}</div>
{/if}

<style>
  aside {
    width: 245px;
    background: #0b192c;
    border-right: 1px solid var(--border);
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex-shrink: 0;
  }
  .brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-size: 18px; margin-bottom: 14px; }
  .nav { display: flex; flex-direction: column; gap: 6px; }
  .nav-btn {
    background: transparent;
    border: none;
    color: var(--muted);
    text-align: left;
    padding: 10px 12px;
    border-radius: 6px;
    cursor: pointer;
    font-size: 14px;
  }
  .nav-btn.active, .nav-btn:hover { background: var(--panel); color: var(--text); }
  .sidebar-footer {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    gap: 8px;
    border-top: 1px solid var(--border);
    padding-top: 12px;
  }
  .field-label { font-size: 11px; color: var(--muted); }
  .status-line { font-size: 12px; }
  main { flex: 1; padding: 24px; overflow-y: auto; }
  .toast {
    position: fixed;
    bottom: 20px;
    right: 20px;
    background: #0b192c;
    border: 1px solid var(--amber);
    color: var(--text);
    padding: 10px 16px;
    border-radius: 8px;
    z-index: 60;
    font-size: 13px;
  }
  .modal-backdrop { position: fixed; inset: 0; background: rgba(0,0,0,.55); z-index: 40; }
  .modal {
    position: fixed;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    width: min(720px, 92vw);
    max-height: 82vh;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    z-index: 50;
    display: flex;
    flex-direction: column;
  }
  .modal-header { padding: 14px 18px; border-bottom: 1px solid var(--border); display: flex; justify-content: space-between; align-items: center; }
  .modal-body { padding: 16px 18px; overflow-y: auto; }
</style>
