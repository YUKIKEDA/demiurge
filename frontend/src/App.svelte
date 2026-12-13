<script lang="ts">
  import { apiFetch, type HealthInfo } from './lib/api';
  import ProductAssuranceTab from './components/ProductAssuranceTab.svelte';
  import SpecsRunnerTab from './components/SpecsRunnerTab.svelte';
  import TraceMatrixTab from './components/TraceMatrixTab.svelte';
  import IntakeGrillTab from './components/IntakeGrillTab.svelte';
  import StatsTreemapTab from './components/StatsTreemapTab.svelte';

  type TabName = 'assurance' | 'specs' | 'matrix' | 'intake' | 'stats';

  let activeTab = $state<TabName>('assurance');
  let health = $state<HealthInfo | null>(null);
  let selectedComponent = $state('');
  let selectedItemKey = $state('');
  let toast = $state('');
  let logModal = $state<{ title: string; text: string } | null>(null);

  let toastTimer: number | undefined;
  function notify(msg: string) {
    toast = msg;
    clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => (toast = ''), 3400);
  }

  $effect(() => {
    apiFetch<HealthInfo>('/api/health')
      .then((h) => (health = h))
      .catch(() => (health = null));
  });

  async function syncGithub() {
    try {
      await apiFetch('/api/github/sync', { method: 'POST' });
      notify('GitHub Polling 同期を開始しました');
    } catch (e) {
      notify('同期エラー: ' + (e as Error).message);
    }
  }

  function openSpecFromAssurance(key: string) {
    selectedComponent = '';
    selectedItemKey = key;
    activeTab = 'specs';
  }
</script>

<aside>
  <div class="brand">
    <img src="/favicon.svg" width="28" height="28" alt="Demiurge" />
    <div>
      <div class="brand-name">Demiurge</div>
      <div class="brand-sub">Assurance Platform</div>
    </div>
  </div>

  <nav class="nav">
    <button
      class="nav-btn {activeTab === 'assurance' ? 'active' : ''}"
      onclick={() => (activeTab = 'assurance')}
    >
      Product &amp; Assurance
    </button>
    <button
      class="nav-btn {activeTab === 'specs' ? 'active' : ''}"
      onclick={() => {
        selectedItemKey = '';
        activeTab = 'specs';
      }}
    >
      Specs &amp; EARS
    </button>
    <button
      class="nav-btn {activeTab === 'matrix' ? 'active' : ''}"
      onclick={() => (activeTab = 'matrix')}
    >
      Traceability
    </button>
    <button
      class="nav-btn {activeTab === 'intake' ? 'active' : ''}"
      onclick={() => (activeTab = 'intake')}
    >
      Intake &amp; AI Grill
    </button>
    <button
      class="nav-btn {activeTab === 'stats' ? 'active' : ''}"
      onclick={() => (activeTab = 'stats')}
    >
      Analytics
    </button>
  </nav>

  <div class="sidebar-footer">
    <div class="sys-card">
      <div class="sys-row">
        <span class="dot {health?.status === 'ok' ? 'online' : 'offline'}"></span>
        <span>API: {health ? health.status : 'offline'}</span>
      </div>
      <div class="sys-meta">
        <span>Specs: {health?.specs_loaded ? health.specs_dir || './specs' : 'not loaded'}</span>
        <span>AI: {health ? health.ai_provider : '-'}</span>
      </div>
    </div>
    <button
      class="btn secondary full"
      onclick={syncGithub}
      disabled={!health?.github_configured}
      title={health?.github_configured ? 'GitHub PR 状態を即時同期' : 'GITHUB_TOKEN 未設定'}
    >
      {health?.github_configured ? 'GitHub 同期' : 'GitHub 未設定'}
    </button>
  </div>
</aside>

<main>
  {#if activeTab === 'assurance'}
    <ProductAssuranceTab onNotify={notify} onOpenSpec={openSpecFromAssurance} />
  {:else if activeTab === 'specs'}
    <SpecsRunnerTab
      initialComponent={selectedComponent}
      initialKey={selectedItemKey}
      onNotify={notify}
      onOpenLog={(title, text) => (logModal = { title, text })}
    />
  {:else if activeTab === 'matrix'}
    <TraceMatrixTab onNotify={notify} />
  {:else if activeTab === 'intake'}
    <IntakeGrillTab onNotify={notify} onApproved={() => (activeTab = 'assurance')} />
  {:else}
    <StatsTreemapTab
      onNotify={notify}
      onSelectComponent={(c) => {
        selectedComponent = c;
        selectedItemKey = '';
        activeTab = 'specs';
      }}
    />
  {/if}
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
    width: 240px;
    background: #080d19;
    border-right: 1px solid var(--border);
    padding: 18px 14px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex-shrink: 0;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 4px 6px 14px;
    border-bottom: 1px solid var(--border);
    margin-bottom: 6px;
  }
  .brand-name {
    font-weight: 800;
    font-size: 16px;
    letter-spacing: -0.01em;
    line-height: 1.1;
  }
  .brand-sub {
    font-size: 11px;
    color: var(--muted);
    margin-top: 2px;
  }
  .nav {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .nav-btn {
    background: transparent;
    border: 1px solid transparent;
    color: var(--muted);
    text-align: left;
    padding: 9px 12px;
    border-radius: 7px;
    cursor: pointer;
    font-size: 13.5px;
    font-weight: 500;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .nav-btn:hover {
    background: rgba(30, 41, 59, 0.7);
    color: var(--text);
  }
  .nav-btn.active {
    background: var(--panel);
    color: var(--text);
    border-color: var(--border-strong);
    font-weight: 600;
  }
  .sidebar-footer {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    gap: 10px;
    border-top: 1px solid var(--border);
    padding-top: 12px;
  }
  .sys-card {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .sys-row {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 12px;
    font-weight: 600;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 999px;
    display: inline-block;
  }
  .dot.online {
    background: var(--green);
  }
  .dot.offline {
    background: var(--red);
  }
  .sys-meta {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: 11px;
    color: var(--muted);
    font-family: var(--mono);
  }
  main {
    flex: 1;
    padding: 24px 28px;
    overflow-y: auto;
  }
  .toast {
    position: fixed;
    bottom: 20px;
    right: 20px;
    background: #0b192c;
    border: 1px solid var(--border-strong);
    color: var(--text);
    padding: 10px 16px;
    border-radius: 8px;
    z-index: 60;
    font-size: 13px;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
  }
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.6);
    z-index: 40;
  }
  .modal {
    position: fixed;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    width: min(760px, 92vw);
    max-height: 82vh;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    z-index: 50;
    display: flex;
    flex-direction: column;
  }
  .modal-header {
    padding: 14px 18px;
    border-bottom: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .modal-body {
    padding: 16px 18px;
    overflow-y: auto;
  }
</style>
