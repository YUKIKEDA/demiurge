<script lang="ts">
  import { apiFetch, type HealthInfo } from './lib/api';
  import Icon, { type IconName } from './components/Icon.svelte';
  import ProductAssuranceTab from './components/ProductAssuranceTab.svelte';
  import SpecsRunnerTab from './components/SpecsRunnerTab.svelte';
  import TraceMatrixTab from './components/TraceMatrixTab.svelte';
  import IntakeGrillTab from './components/IntakeGrillTab.svelte';
  import StatsTreemapTab from './components/StatsTreemapTab.svelte';

  type TabName = 'assurance' | 'specs' | 'matrix' | 'intake' | 'stats';

  const navItems: { id: TabName; label: string; icon: IconName }[] = [
    { id: 'assurance', label: 'Product & Assurance', icon: 'shield-check' },
    { id: 'specs', label: 'Specs & EARS', icon: 'file-code' },
    { id: 'matrix', label: 'Traceability', icon: 'git-branch' },
    { id: 'intake', label: 'Intake & AI Grill', icon: 'sparkles' },
    { id: 'stats', label: 'Analytics', icon: 'bar-chart' },
  ];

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
    {#each navItems as item (item.id)}
      <button
        class="nav-btn {activeTab === item.id ? 'active' : ''}"
        onclick={() => {
          if (item.id === 'specs') selectedItemKey = '';
          activeTab = item.id;
        }}
      >
        <Icon name={item.icon} size={16} />
        <span>{item.label}</span>
      </button>
    {/each}
  </nav>

  <div class="sidebar-footer">
    <div class="sys-card">
      <div class="sys-row">
        <span class="dot {health?.status === 'ok' ? 'online' : 'offline'}"></span>
        <Icon name="server" size={13} class="ico-muted" />
        <span>API: {health ? health.status : 'offline'}</span>
      </div>
      <div class="sys-meta">
        <span class="sys-meta-line">
          <Icon name="folder" size={12} />
          {health?.specs_loaded ? health.specs_dir || './specs' : 'not loaded'}
        </span>
        <span class="sys-meta-line">
          <Icon name="cpu" size={12} />
          {health ? health.ai_provider : '-'}
        </span>
      </div>
    </div>
    <button
      class="btn secondary full"
      onclick={syncGithub}
      disabled={!health?.github_configured}
      title={health?.github_configured ? 'GitHub PR 状態を即時同期' : 'GITHUB_TOKEN 未設定'}
    >
      <Icon name="refresh" size={14} />
      <span>{health?.github_configured ? 'GitHub 同期' : 'GitHub 未設定'}</span>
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
      <button class="btn ghost small" onclick={() => (logModal = null)}>
        <Icon name="x" size={14} />
        閉じる
      </button>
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
    width: 236px;
    background: var(--bg-elev);
    border-right: 1px solid var(--border);
    padding: 16px 12px;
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
    font-size: 15.5px;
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
    gap: 3px;
  }
  .nav-btn {
    position: relative;
    display: flex;
    align-items: center;
    gap: 10px;
    background: transparent;
    border: 1px solid transparent;
    color: var(--muted);
    text-align: left;
    padding: 8px 11px;
    border-radius: 6px;
    cursor: pointer;
    font-size: 13px;
    font-weight: 500;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .nav-btn:hover {
    background: rgba(255, 255, 255, 0.04);
    color: var(--text);
  }
  .nav-btn.active {
    background: var(--panel);
    color: var(--text);
    border-color: var(--border);
    font-weight: 600;
  }
  .nav-btn.active::before {
    content: '';
    position: absolute;
    left: 0;
    top: 6px;
    bottom: 6px;
    width: 3px;
    border-radius: 0 3px 3px 0;
    background: var(--amber);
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
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 9px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .sys-row {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
  }
  .dot {
    width: 7px;
    height: 7px;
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
    gap: 3px;
    font-size: 11px;
    color: var(--muted);
    font-family: var(--mono);
  }
  .sys-meta-line {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  main {
    flex: 1;
    padding: 22px 26px;
    overflow-y: auto;
  }
  .toast {
    position: fixed;
    bottom: 20px;
    right: 20px;
    background: var(--panel-2);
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
