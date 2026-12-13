<script lang="ts">
  import { apiFetch, type HealthInfo } from './lib/api';
  import {
    SIDEBAR_COLLAPSED_WIDTH,
    SIDEBAR_DEFAULT_WIDTH,
    SIDEBAR_MAX_WIDTH,
    SIDEBAR_MIN_WIDTH,
    clampSidebarWidth,
  } from './lib/graphViewport';
  import Icon, { type IconName } from './components/Icon.svelte';
  import ProductAssuranceTab from './components/ProductAssuranceTab.svelte';
  import SpecsRunnerTab from './components/SpecsRunnerTab.svelte';
  import TraceMatrixTab from './components/TraceMatrixTab.svelte';
  import IntakeGrillTab from './components/IntakeGrillTab.svelte';
  import StatsTreemapTab from './components/StatsTreemapTab.svelte';

  type TabName = 'assurance' | 'specs' | 'matrix' | 'intake' | 'stats';

  const STORAGE_SIDEBAR_WIDTH = 'demi.sidebar.width';
  const STORAGE_SIDEBAR_COLLAPSED = 'demi.sidebar.collapsed';

  function loadSidebarWidth(): number {
    try {
      const raw = window.localStorage.getItem(STORAGE_SIDEBAR_WIDTH);
      if (raw !== null) return clampSidebarWidth(Number(raw));
    } catch {
      // Ignore storage access errors
    }
    return SIDEBAR_DEFAULT_WIDTH;
  }

  function loadSidebarCollapsed(): boolean {
    try {
      return window.localStorage.getItem(STORAGE_SIDEBAR_COLLAPSED) === '1';
    } catch {
      return false;
    }
  }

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

  // Collapsible & resizable left sidebar state
  let sidebarWidth = $state(loadSidebarWidth());
  let sidebarCollapsed = $state(loadSidebarCollapsed());
  let resizingSidebar = $state(false);
  let resizeStartX = 0;
  let resizeStartWidth = SIDEBAR_DEFAULT_WIDTH;
  let resizePointerId: number | null = null;

  $effect(() => {
    try {
      window.localStorage.setItem(STORAGE_SIDEBAR_WIDTH, String(sidebarWidth));
      window.localStorage.setItem(STORAGE_SIDEBAR_COLLAPSED, sidebarCollapsed ? '1' : '0');
    } catch {
      // Ignore storage errors
    }
  });

  function toggleSidebar() {
    sidebarCollapsed = !sidebarCollapsed;
  }

  function onSidebarResizeDown(e: PointerEvent) {
    if (sidebarCollapsed || e.button !== 0) return;
    e.preventDefault();
    resizingSidebar = true;
    resizePointerId = e.pointerId;
    resizeStartX = e.clientX;
    resizeStartWidth = sidebarWidth;
    try {
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    } catch {
      // Ignore if pointer capture is unavailable in synthetic events
    }
  }

  function onSidebarResizeMove(e: PointerEvent) {
    if (!resizingSidebar || resizePointerId !== e.pointerId) return;
    sidebarWidth = clampSidebarWidth(resizeStartWidth + (e.clientX - resizeStartX));
  }

  function endSidebarResize(e?: PointerEvent) {
    if (!resizingSidebar) return;
    if (e) {
      const target = e.currentTarget as HTMLElement | null;
      if (target?.hasPointerCapture(e.pointerId)) {
        try {
          target.releasePointerCapture(e.pointerId);
        } catch {
          // Ignore
        }
      }
    }
    resizingSidebar = false;
    resizePointerId = null;
  }

  function onSidebarResizeKeyDown(e: KeyboardEvent) {
    if (sidebarCollapsed) return;
    if (e.key === 'ArrowLeft') {
      e.preventDefault();
      sidebarWidth = clampSidebarWidth(sidebarWidth - 16);
    } else if (e.key === 'ArrowRight') {
      e.preventDefault();
      sidebarWidth = clampSidebarWidth(sidebarWidth + 16);
    } else if (e.key === 'Home') {
      e.preventDefault();
      sidebarWidth = SIDEBAR_DEFAULT_WIDTH;
    }
  }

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

<aside
  class="sidebar"
  class:collapsed={sidebarCollapsed}
  class:resizing={resizingSidebar}
  style="width: {sidebarCollapsed ? SIDEBAR_COLLAPSED_WIDTH : sidebarWidth}px;"
  aria-label="メインナビゲーション"
>
  <div class="brand">
    {#if !sidebarCollapsed}
      <div class="brand-ident">
        <img src="/favicon.svg" width="28" height="28" alt="Demiurge" />
        <div class="brand-text">
          <div class="brand-name">Demiurge</div>
          <div class="brand-sub">Assurance Platform</div>
        </div>
      </div>
    {/if}
    <button
      type="button"
      class="btn ghost small sidebar-toggle"
      onclick={toggleSidebar}
      title={sidebarCollapsed ? 'サイドバーを展開' : 'サイドバーを折りたたむ'}
      aria-label={sidebarCollapsed ? 'サイドバーを展開' : 'サイドバーを折りたたむ'}
      aria-expanded={!sidebarCollapsed}
    >
      <Icon name={sidebarCollapsed ? 'panel-left-open' : 'panel-left-close'} size={15} />
    </button>
  </div>

  <nav class="nav">
    {#each navItems as item (item.id)}
      <button
        type="button"
        class="nav-btn {activeTab === item.id ? 'active' : ''}"
        title={sidebarCollapsed ? item.label : undefined}
        aria-label={item.label}
        onclick={() => {
          if (item.id === 'specs') selectedItemKey = '';
          activeTab = item.id;
        }}
      >
        <Icon name={item.icon} size={16} />
        {#if !sidebarCollapsed}
          <span class="nav-label">{item.label}</span>
        {/if}
      </button>
    {/each}
  </nav>

  <div class="sidebar-footer">
    {#if sidebarCollapsed}
      <div
        class="sys-compact"
        title="API: {health ? health.status : 'offline'} · {health?.specs_loaded ? health.specs_dir || './specs' : 'not loaded'}"
      >
        <span class="dot {health?.status === 'ok' ? 'online' : 'offline'}"></span>
      </div>
      <button
        type="button"
        class="btn secondary icon-only"
        onclick={syncGithub}
        disabled={!health?.github_configured}
        title={health?.github_configured ? 'GitHub PR 状態を即時同期' : 'GITHUB_TOKEN 未設定'}
        aria-label={health?.github_configured ? 'GitHub 同期' : 'GitHub 未設定'}
      >
        <Icon name="refresh" size={14} />
      </button>
    {:else}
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
        type="button"
        class="btn secondary full"
        onclick={syncGithub}
        disabled={!health?.github_configured}
        title={health?.github_configured ? 'GitHub PR 状態を即時同期' : 'GITHUB_TOKEN 未設定'}
      >
        <Icon name="refresh" size={14} />
        <span>{health?.github_configured ? 'GitHub 同期' : 'GitHub 未設定'}</span>
      </button>
    {/if}
  </div>
</aside>

{#if !sidebarCollapsed}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div
    class="sidebar-resizer"
    class:active={resizingSidebar}
    role="separator"
    aria-orientation="vertical"
    aria-label="サイドバーの幅を変更"
    aria-valuemin={SIDEBAR_MIN_WIDTH}
    aria-valuemax={SIDEBAR_MAX_WIDTH}
    aria-valuenow={sidebarWidth}
    tabindex="0"
    title="ドラッグで幅変更 · ダブルクリックでリセット"
    onpointerdown={onSidebarResizeDown}
    onpointermove={onSidebarResizeMove}
    onpointerup={endSidebarResize}
    onpointercancel={endSidebarResize}
    ondblclick={() => (sidebarWidth = SIDEBAR_DEFAULT_WIDTH)}
    onkeydown={onSidebarResizeKeyDown}
  ></div>
{/if}

<main class:resizing-panel={resizingSidebar}>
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
  aside.sidebar {
    background: var(--bg-elev);
    border-right: 1px solid var(--border);
    padding: 14px 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex-shrink: 0;
    overflow: hidden;
    transition: width 0.14s ease;
  }
  aside.sidebar.resizing {
    transition: none;
    user-select: none;
  }
  aside.sidebar.collapsed {
    padding: 14px 8px;
    align-items: center;
  }
  .brand {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 4px 4px 14px;
    border-bottom: 1px solid var(--border);
    margin-bottom: 6px;
    width: 100%;
    min-width: 0;
  }
  aside.sidebar.collapsed .brand {
    justify-content: center;
    padding: 4px 0 14px;
  }
  .brand-ident {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    overflow: hidden;
  }
  .brand-text {
    min-width: 0;
    overflow: hidden;
  }
  .brand-name {
    font-weight: 800;
    font-size: 15.5px;
    letter-spacing: -0.01em;
    line-height: 1.1;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .brand-sub {
    font-size: 11px;
    color: var(--muted);
    margin-top: 2px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sidebar-toggle {
    padding: 4px 6px;
    flex-shrink: 0;
  }
  .nav {
    display: flex;
    flex-direction: column;
    gap: 3px;
    width: 100%;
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
    padding: 8px 10px;
    border-radius: 6px;
    cursor: pointer;
    font-size: 13px;
    font-weight: 500;
    min-width: 0;
    transition:
      background 0.12s ease,
      color 0.12s ease;
  }
  aside.sidebar.collapsed .nav-btn {
    justify-content: center;
    padding: 8px;
  }
  .nav-label {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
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
    width: 100%;
  }
  aside.sidebar.collapsed .sidebar-footer {
    align-items: center;
    gap: 8px;
  }
  .sys-compact {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 24px;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .icon-only {
    width: 34px;
    height: 32px;
    padding: 0;
  }
  .sys-card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 9px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }
  .sys-row {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 999px;
    display: inline-block;
    flex-shrink: 0;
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
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sidebar-resizer {
    position: relative;
    width: 6px;
    margin-left: -3px;
    margin-right: -3px;
    cursor: col-resize;
    flex-shrink: 0;
    z-index: 10;
    touch-action: none;
    outline: none;
  }
  .sidebar-resizer::after {
    content: '';
    position: absolute;
    top: 0;
    bottom: 0;
    left: 2px;
    width: 2px;
    background: transparent;
    transition: background 0.12s ease;
  }
  .sidebar-resizer:hover::after,
  .sidebar-resizer:focus-visible::after,
  .sidebar-resizer.active::after {
    background: var(--blue);
  }
  main {
    flex: 1;
    min-width: 0;
    padding: 22px 26px;
    overflow-y: auto;
  }
  main.resizing-panel {
    user-select: none;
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
