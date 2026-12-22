<script lang="ts">
  // @relation(SPEC-011)
  // @relation(SPEC-012)
  // @relation(SPEC-016)
  // @relation(SPEC-017)
  // @relation(SPEC-018)
  import { onMount } from 'svelte';
  import { apiFetch, type AdminStatus, type AssuranceReport, type HealthInfo } from './lib/api';
  import { isAiChatShortcut, isCommandPaletteShortcut, type PaletteActionId } from './lib/commandPalette';
  import { formatDurationMS } from './lib/ears';
  import { confirmDiscardIfDirty } from './lib/editGuard';
  import { resolveToastTone, type ToastTone } from './lib/toast';
  import { featureLabel } from './lib/features';
  import { focusTrap } from './lib/focusTrap';
  import { aiProviderJa, GLOSSARY, TAB_LABEL_BY_ID, type NavTabId } from './lib/glossary';
  import {
    SIDEBAR_COLLAPSED_WIDTH,
    SIDEBAR_DEFAULT_WIDTH,
    SIDEBAR_MAX_WIDTH,
    SIDEBAR_MIN_WIDTH,
    clampSidebarWidth,
  } from './lib/graphViewport';
  import {
    buildSearchFromRoute,
    normalizeRoute,
    parseRouteFromSearch,
    routesEqual,
    subViewBreadcrumbLabel,
    type HistoryEntryState,
    type RouteState,
  } from './lib/navigation';
  import Icon, { type IconName } from './components/Icon.svelte';
  import DiscoveryTab from './components/DiscoveryTab.svelte';
  import StrategyKpiView from './components/discovery/StrategyKpiView.svelte';
  import ProductAssuranceTab from './components/ProductAssuranceTab.svelte';
  import SpecsRunnerTab from './components/SpecsRunnerTab.svelte';
  import TraceMatrixTab from './components/TraceMatrixTab.svelte';
  import TasksReleasesTab from './components/TasksReleasesTab.svelte';
  import IntakeGrillTab from './components/IntakeGrillTab.svelte';
  import StatsTreemapTab from './components/StatsTreemapTab.svelte';
  import GitHubSetupModal from './components/GitHubSetupModal.svelte';
  import AiChatPanel from './components/AiChatPanel.svelte';
  import CommandPalette from './components/CommandPalette.svelte';
  import Modal from './components/ui/Modal.svelte';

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

  const navGroups: { label: string; items: { id: NavTabId; label: string; help: string; icon: IconName }[] }[] = [
    {
      label: '監視・監査',
      items: [
        { id: 'assurance', label: GLOSSARY.navAssurance.label, help: GLOSSARY.navAssurance.help, icon: 'shield-check' },
        { id: 'matrix', label: GLOSSARY.navMatrix.label, help: GLOSSARY.navMatrix.help, icon: 'git-branch' },
        { id: 'stats', label: GLOSSARY.navStats.label, help: GLOSSARY.navStats.help, icon: 'bar-chart' },
      ],
    },
    {
      label: '発見・仕様定義',
      items: [
        { id: 'strategy', label: GLOSSARY.navStrategy.label, help: GLOSSARY.navStrategy.help, icon: 'target' },
        { id: 'discovery', label: GLOSSARY.navDiscovery.label, help: GLOSSARY.navDiscovery.help, icon: 'compass' },
        { id: 'intake', label: GLOSSARY.navIntake.label, help: GLOSSARY.navIntake.help, icon: 'sparkles' },
        { id: 'specs', label: GLOSSARY.navSpecs.label, help: GLOSSARY.navSpecs.help, icon: 'file-code' },
      ],
    },
    {
      label: '開発・出荷',
      items: [
        { id: 'tasks', label: GLOSSARY.navTasks.label, help: GLOSSARY.navTasks.help, icon: 'check-square' },
      ],
    },
  ];

  const initialRoute = parseRouteFromSearch(window.location.search);

  let activeTab = $state<NavTabId>(initialRoute.tab);
  let health = $state<HealthInfo | null>(null);
  let selectedComponent = $state(initialRoute.component);
  let selectedItemKey = $state(initialRoute.item);
  let activeView = $state(initialRoute.view);
  let activeMode = $state(initialRoute.mode);
  let historyIndex = $state(0);
  let historyMaxIndex = $state(0);
  let toast = $state('');
  let logModal = $state<{ title: string; text: string } | null>(null);
  let showGitHubModal = $state(false);
  let githubModalTab = $state<'github' | 'copilot' | 'personal-ai' | 'team-ai' | 'admin'>('github');
  let focusAdminLogin = $state(false);
  let adminStatus = $state<AdminStatus | null>(null);
  let showAiChat = $state(false);
  let showCommandPalette = $state(false);
  let prefillIssueSpecKey = $state('');
  let prefillIntakePrompt = $state('');
  let hasUnsavedSpecEdit = $state(false);
  let hasUnsavedIntakeEdit = $state(false);
  let hasUnsavedAnyEdit = $derived(hasUnsavedSpecEdit || hasUnsavedIntakeEdit);
  let viewportWidth = $state(typeof window !== 'undefined' ? window.innerWidth : 1440);
  let mobileSidebarOpen = $state(false);
  let rightDetailOpen = $state(false);
  let isMobileShell = $derived(viewportWidth <= 900);

  $effect(() => {
    if (!isMobileShell && mobileSidebarOpen) {
      mobileSidebarOpen = false;
    }
  });

  function mobileDrawerTrap(node: HTMLElement, active: boolean) {
    let instance: ReturnType<typeof focusTrap> | null = null;
    const sync = (enabled: boolean) => {
      if (enabled && !instance) {
        instance = focusTrap(node, { onEscape: () => (mobileSidebarOpen = false) });
      } else if (!enabled && instance) {
        instance.destroy();
        instance = null;
      }
    };
    sync(active);
    return {
      update(nextActive: boolean) {
        sync(nextActive);
      },
      destroy() {
        instance?.destroy();
        instance = null;
      },
    };
  }

  function openIssueCreatorForSpec(key: string) {
    if (!adminStatus?.can_manage) {
      openSettingsModal('github', true);
      notify('Issue の起票には管理者ログインが必要です', 'info');
      return;
    }
    if (!navigate({ tab: 'tasks', item: '', component: '' })) return;
    prefillIssueSpecKey = key;
  }

  function openSettingsModal(
    tab: 'github' | 'copilot' | 'personal-ai' | 'team-ai' | 'admin' = 'github',
    openAdmin = false,
  ) {
    mobileSidebarOpen = false;
    githubModalTab = openAdmin ? 'admin' : tab === 'copilot' ? 'personal-ai' : tab;
    focusAdminLogin = openAdmin;
    showGitHubModal = true;
  }

  // Collapsible & resizable left sidebar state
  let sidebarWidth = $state(loadSidebarWidth());
  let sidebarCollapsed = $state(loadSidebarCollapsed());
  let effectiveSidebarCollapsed = $derived(isMobileShell ? false : sidebarCollapsed);
  let resizingSidebar = $state(false);
  let resizeStartX = 0;
  let resizeStartWidth = SIDEBAR_DEFAULT_WIDTH;
  let resizePointerId: number | null = null;

  function applyRoute(route: RouteState) {
    const normalized = normalizeRoute(route);
    if (activeTab !== normalized.tab) {
      rightDetailOpen = false;
    }
    mobileSidebarOpen = false;
    activeTab = normalized.tab;
    selectedItemKey = normalized.item;
    selectedComponent = normalized.component;
    activeView = normalized.view;
    activeMode = normalized.mode;
  }

  function currentRoute(): RouteState {
    return normalizeRoute({
      tab: activeTab,
      item: selectedItemKey,
      component: selectedComponent,
      view: activeView,
      mode: activeMode,
    });
  }

  function requiresDirtyConfirmation(cur: RouteState, target: RouteState): boolean {
    const leavesSpecsItem =
      hasUnsavedSpecEdit && (target.tab !== 'specs' || target.item !== cur.item);
    const leavesIntake =
      hasUnsavedIntakeEdit && (target.tab !== 'intake' || target.mode !== cur.mode);
    return leavesSpecsItem || leavesIntake;
  }

  function navigate(next: Partial<RouteState>, replace = false, skipDirtyCheck = false): boolean {
    const cur = currentRoute();
    const sameTab = (next.tab ?? activeTab) === activeTab;
    const target = normalizeRoute({
      tab: next.tab ?? activeTab,
      item: next.item ?? '',
      component: next.component ?? '',
      view: next.view ?? (sameTab ? activeView : ''),
      mode: next.mode ?? (sameTab ? activeMode : ''),
    });
    if (!replace && routesEqual(cur, target)) {
      return true;
    }
    const mustConfirm = !skipDirtyCheck && requiresDirtyConfirmation(cur, target);
    if (mustConfirm && !confirmDiscardIfDirty(true)) {
      return false;
    }
    if (mustConfirm) {
      hasUnsavedSpecEdit = false;
      hasUnsavedIntakeEdit = false;
    }
    applyRoute(target);
    const search = buildSearchFromRoute(target);
    const nextUrl = `${window.location.pathname}${search}${window.location.hash}`;
    if (replace) {
      const entry: HistoryEntryState = { ...target, historyIndex };
      window.history.replaceState(entry, '', nextUrl);
    } else {
      historyIndex += 1;
      historyMaxIndex = historyIndex;
      const entry: HistoryEntryState = { ...target, historyIndex };
      window.history.pushState(entry, '', nextUrl);
    }
    return true;
  }

  function goBack() {
    if (historyIndex <= 0) return;
    window.history.back();
  }

  function goForward() {
    if (historyIndex >= historyMaxIndex) return;
    window.history.forward();
  }

  function onGlobalKeyDown(e: KeyboardEvent) {
    if (isCommandPaletteShortcut(e)) {
      e.preventDefault();
      showCommandPalette = !showCommandPalette;
      return;
    }
    if (isAiChatShortcut(e)) {
      e.preventDefault();
      showAiChat = !showAiChat;
      return;
    }
    if (e.key === 'Escape' && mobileSidebarOpen && !showCommandPalette && !showGitHubModal && !logModal) {
      mobileSidebarOpen = false;
    }
  }

  onMount(() => {
    const existingState = window.history.state as Partial<HistoryEntryState> | null;
    const initIdx = typeof existingState?.historyIndex === 'number' ? existingState.historyIndex : 0;
    historyIndex = initIdx;
    historyMaxIndex = Math.max(historyMaxIndex, initIdx);
    const entry: HistoryEntryState = { ...initialRoute, historyIndex: initIdx };
    const nextUrl = `${window.location.pathname}${buildSearchFromRoute(initialRoute)}${window.location.hash}`;
    window.history.replaceState(entry, '', nextUrl);

    let ignoreNextPopState = false;
    const onPopState = (e: PopStateEvent) => {
      if (ignoreNextPopState) {
        ignoreNextPopState = false;
        return;
      }
      const state = e.state as Partial<HistoryEntryState> | null;
      const restored = state?.tab ? normalizeRoute(state) : parseRouteFromSearch(window.location.search);
      if (requiresDirtyConfirmation(currentRoute(), restored)) {
        if (!confirmDiscardIfDirty(true)) {
          const targetIdx = typeof state?.historyIndex === 'number' ? state.historyIndex : 0;
          const delta = historyIndex - targetIdx;
          if (delta !== 0) {
            ignoreNextPopState = true;
            window.history.go(delta);
          } else {
            const cur = currentRoute();
            const curEntry: HistoryEntryState = { ...cur, historyIndex };
            const curUrl = `${window.location.pathname}${buildSearchFromRoute(cur)}${window.location.hash}`;
            window.history.pushState(curEntry, '', curUrl);
          }
          return;
        }
        hasUnsavedSpecEdit = false;
        hasUnsavedIntakeEdit = false;
      }
      applyRoute(restored);
      if (typeof state?.historyIndex === 'number') {
        historyIndex = state.historyIndex;
        if (historyIndex > historyMaxIndex) {
          historyMaxIndex = historyIndex;
        }
      } else {
        historyIndex = 0;
      }
    };
    loadHealth();
    window.addEventListener('popstate', onPopState);
    window.addEventListener('keydown', onGlobalKeyDown);
    return () => {
      window.removeEventListener('popstate', onPopState);
      window.removeEventListener('keydown', onGlobalKeyDown);
    };
  });

  $effect(() => {
    try {
      window.localStorage.setItem(STORAGE_SIDEBAR_WIDTH, String(sidebarWidth));
      window.localStorage.setItem(STORAGE_SIDEBAR_COLLAPSED, sidebarCollapsed ? '1' : '0');
    } catch {
      // Ignore storage errors
    }
  });

  function toggleSidebar() {
    if (isMobileShell) {
      mobileSidebarOpen = false;
      return;
    }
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

  let toastTone = $state<ToastTone>('info');
  let toastTimer: number | undefined;

  function notify(msg: string, tone: ToastTone = 'info') {
    toast = msg;
    toastTone = resolveToastTone(tone);
    clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => (toast = ''), 3800);
  }

  function dismissToast() {
    clearTimeout(toastTimer);
    toast = '';
  }

  async function loadHealth() {
    try {
      const [h, adm] = await Promise.all([
        apiFetch<HealthInfo>('/api/health'),
        apiFetch<AdminStatus>('/api/admin/status').catch(() => null),
      ]);
      health = h;
      if (adm) adminStatus = adm;
    } catch {
      health = null;
    }
  }

  async function syncGithub() {
    try {
      await apiFetch('/api/github/sync', { method: 'POST' });
      notify(
        health?.github_mock_mode ? 'GitHub モック状態を同期しました' : 'GitHub Polling 同期を開始しました',
        health?.github_mock_mode ? 'success' : 'info',
      );
    } catch (e) {
      notify('同期エラー: ' + (e as Error).message, 'error');
    }
  }

  async function enableGitHubMockQuick() {
    if (!adminStatus?.can_manage) {
      openSettingsModal('github', true);
      notify('GitHub モックモードの切替には管理者ログインが必要です', 'info');
      return;
    }
    try {
      await apiFetch('/api/github/mock', {
        method: 'POST',
        body: JSON.stringify({ enabled: true }),
      });
      await loadHealth();
      notify('GitHub モックモードを有効にしました（demo-org/demiurge）', 'success');
    } catch (e) {
      notify('モックモード切替エラー: ' + (e as Error).message, 'error');
    }
  }

  function openSpecFromAssurance(key: string) {
    navigate({ tab: 'specs', item: key, component: '', view: '', mode: '' });
  }

  function handleSelectSpecItem(key: string) {
    navigate(
      { tab: 'specs', item: key, component: selectedComponent, view: activeView, mode: activeMode },
      false,
      true,
    );
  }

  function handleSpecSubRouteChange(patch: { view?: string; mode?: string }, replace = false) {
    navigate(
      {
        tab: 'specs',
        item: selectedItemKey,
        component: selectedComponent,
        view: patch.view ?? activeView,
        mode: patch.mode ?? activeMode,
      },
      replace,
      true,
    );
  }

  function handleSelectComponent(comp: string) {
    navigate({ tab: 'specs', item: '', component: comp, view: '', mode: '' });
  }

  let activeBreadcrumbSubView = $derived(
    subViewBreadcrumbLabel({
      tab: activeTab,
      item: selectedItemKey,
      component: selectedComponent,
      view: activeView,
      mode: activeMode,
    }),
  );
  let activeBreadcrumbKey = $derived(
    selectedItemKey ? selectedItemKey.replace(/^(?:story|req|spec|impl|test):/, '').split(':')[0] : '',
  );

  async function runPaletteAction(action: PaletteActionId) {
    if (action === 'create-spec') {
      navigate({ tab: 'intake', item: '', component: '' });
    } else if (action === 'open-settings') {
      openSettingsModal('github');
    } else if (action === 'toggle-ai-chat') {
      showAiChat = !showAiChat;
    } else if (action === 'run-live-verify') {
      notify('ライブテスト検証を実行しています...', 'info');
      try {
        const rep = await apiFetch<AssuranceReport>('/api/assurance/verify', { method: 'POST' });
        const s = rep.summary;
        notify(
          `テスト再実行完了 (${formatDurationMS(rep.live_run_duration_ms)}): ${s.live_tests_passed}/${s.live_tests_total} PASS`,
          'success',
        );
      } catch (e) {
        notify('テスト再実行エラー: ' + (e as Error).message, 'error');
      }
    }
  }
</script>

<svelte:window bind:innerWidth={viewportWidth} />

{#if isMobileShell && mobileSidebarOpen}
  <div
    class="mobile-sidebar-backdrop"
    data-testid="mobile-sidebar-backdrop"
    role="presentation"
    onclick={() => (mobileSidebarOpen = false)}
  ></div>
{/if}

<aside
  class="sidebar"
  class:collapsed={effectiveSidebarCollapsed}
  class:mobile-open={mobileSidebarOpen}
  class:resizing={resizingSidebar}
  style="width: {effectiveSidebarCollapsed ? SIDEBAR_COLLAPSED_WIDTH : sidebarWidth}px;"
  aria-label="メインナビゲーション"
  use:mobileDrawerTrap={isMobileShell && mobileSidebarOpen}
>
  <div class="brand">
    {#if !effectiveSidebarCollapsed}
      <div class="brand-ident">
        <img src="/favicon.svg" width="28" height="28" alt="Demiurge" />
        <div class="brand-text">
          <div class="brand-name">Demiurge</div>
          <div class="brand-sub">品質保証プラットフォーム</div>
        </div>
      </div>
    {/if}
    <button
      type="button"
      class="btn ghost small sidebar-toggle"
      onclick={toggleSidebar}
      title={isMobileShell ? 'メニューを閉じる' : effectiveSidebarCollapsed ? 'サイドバーを展開' : 'サイドバーを折りたたむ'}
      aria-label={isMobileShell ? 'メニューを閉じる' : effectiveSidebarCollapsed ? 'サイドバーを展開' : 'サイドバーを折りたたむ'}
      aria-expanded={isMobileShell ? mobileSidebarOpen : !effectiveSidebarCollapsed}
    >
      <Icon name={effectiveSidebarCollapsed ? 'panel-left-open' : 'panel-left-close'} size={15} />
    </button>
  </div>

  <nav class="nav">
    {#each navGroups as group (group.label)}
      <div class="nav-group">
        {#if !effectiveSidebarCollapsed}
          <div class="nav-group-label">{group.label}</div>
        {/if}
        {#each group.items as item (item.id)}
          <button
            type="button"
            class="nav-btn {activeTab === item.id ? 'active' : ''}"
            title={effectiveSidebarCollapsed ? `${item.label}: ${item.help}` : item.help}
            aria-label={item.label}
            onclick={() => {
              mobileSidebarOpen = false;
              navigate({ tab: item.id, item: '', component: '', view: '', mode: '' });
            }}
          >
            <Icon name={item.icon} size={16} />
            {#if !effectiveSidebarCollapsed}
              <span class="nav-label">{item.label}</span>
            {/if}
          </button>
        {/each}
      </div>
    {/each}
  </nav>

  <div class="sidebar-footer">
    {#if effectiveSidebarCollapsed}
      <div
        class="sys-compact"
        title="API: {health ? health.status : 'offline'} · {health?.specs_loaded ? '仕様定義 読込済' : '仕様定義 未読込'}"
      >
        <span class="dot {health?.status === 'ok' ? 'online' : 'offline'}"></span>
      </div>
      {#if health?.github_configured}
        <button
          type="button"
          class="btn secondary icon-only"
          onclick={syncGithub}
          title="GitHub PR 状態を即時同期"
          aria-label="GitHub 同期"
        >
          <Icon name="refresh" size={14} />
        </button>
        <button
          type="button"
          class="btn ghost icon-only"
          onclick={() => openSettingsModal('github')}
          title={GLOSSARY.githubSetup.help}
          aria-label="GitHub 連携設定を開く"
        >
          <Icon name="sliders" size={14} />
        </button>
      {:else}
        <button
          type="button"
          class="btn secondary icon-only gh-setup-btn"
          onclick={() => openSettingsModal('github')}
          title={health?.github_reason || GLOSSARY.githubSetup.help}
          aria-label={GLOSSARY.githubSetup.label}
        >
          <Icon name="sliders" size={14} />
        </button>
      {/if}
      <button
        type="button"
        class="btn ghost icon-only"
        onclick={() => openSettingsModal('copilot')}
        title={health?.ai_reason || GLOSSARY.copilotSdkSetup.help}
        aria-label={GLOSSARY.copilotSdkSetup.label}
      >
        <Icon name="cpu" size={14} />
      </button>
      <button
        type="button"
        class="btn {adminStatus?.can_manage ? 'secondary' : 'ghost'} icon-only"
        onclick={() => openSettingsModal('github', true)}
        title={adminStatus?.can_manage ? '管理者モードでログイン中' : '管理者ログイン'}
        aria-label={adminStatus?.can_manage ? '管理者モード' : '管理者ログイン'}
      >
        <Icon name="shield-check" size={14} class={adminStatus?.can_manage ? 'ico-ok' : 'ico-muted'} />
      </button>
    {:else}
      <div class="footer-status-strip">
        <span class="footer-health" title={health ? `API: ${health.status}` : 'API オフライン'}>
          <span class="dot {health?.status === 'ok' ? 'online' : 'offline'}"></span>
          <span>{health?.status === 'ok' ? '稼働中' : 'オフライン'}</span>
        </span>
        <button
          type="button"
          class="footer-ai-pill"
          onclick={() => openSettingsModal('personal-ai')}
          title={health?.ai_reason || GLOSSARY.copilotSdkSetup.help}
          data-testid="sidebar-copilot-btn"
        >
          <span class="ai-dot {health?.ai_configured ? 'online' : 'warn'}"></span>
          <span class="footer-ai-text">{health ? aiProviderJa(health.ai_provider) : '未設定'}</span>
        </button>
      </div>
      <div class="footer-action-row">
        <button
          type="button"
          class="btn ghost small footer-settings-btn"
          onclick={() => openSettingsModal('github')}
          title={health?.github_reason || GLOSSARY.githubSetup.help}
          aria-label={health?.github_configured ? 'ワークスペース設定' : GLOSSARY.githubSetup.label}
        >
          <Icon name="sliders" size={13} />
          <span>設定</span>
        </button>
        {#if health?.github_configured}
          <button
            type="button"
            class="btn ghost icon-only"
            onclick={syncGithub}
            title="GitHub PR 状態を即時同期"
            aria-label="GitHub 同期"
          >
            <Icon name={health?.github_mock_mode ? 'flask' : 'refresh'} size={13} />
          </button>
        {/if}
        <button
          type="button"
          class="btn ghost icon-only {adminStatus?.can_manage ? 'admin-authed-icon' : ''}"
          onclick={() => openSettingsModal('admin')}
          title={adminStatus?.can_manage
            ? '管理者モードでログイン中（クリックして認証管理）'
            : '管理者認証'}
          aria-label={adminStatus?.can_manage ? '管理者モード（認証済）' : '管理者ログイン'}
          data-testid="sidebar-admin-btn"
        >
          <Icon name="shield-check" size={13} class={adminStatus?.can_manage ? 'ico-ok' : 'ico-muted'} />
        </button>
      </div>
    {/if}
  </div>
</aside>

{#if !effectiveSidebarCollapsed && !isMobileShell}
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
  <div class="history-bar" aria-label="画面履歴ナビゲーション">
    <div class="history-controls">
      <button
        type="button"
        class="btn ghost small mobile-menu-btn"
        data-testid="mobile-menu-btn"
        onclick={() => (mobileSidebarOpen = !mobileSidebarOpen)}
        aria-expanded={mobileSidebarOpen}
        aria-label={mobileSidebarOpen ? 'ナビゲーションメニューを閉じる' : 'ナビゲーションメニューを開く'}
        title="ナビゲーションメニュー"
      >
        <Icon name="list" size={15} />
      </button>
      <button
        type="button"
        class="btn ghost small"
        onclick={goBack}
        disabled={historyIndex <= 0}
        title="直前の画面に戻る（ブラウザの戻る連動）"
        aria-label="戻る"
      >
        <Icon name="arrow-left" size={13} />
        <span class="top-btn-text">戻る</span>
      </button>
      <button
        type="button"
        class="btn ghost small"
        onclick={goForward}
        disabled={historyIndex >= historyMaxIndex}
        title="次の画面へ進む（ブラウザの進む連動）"
        aria-label="進む"
      >
        <span class="top-btn-text">進む</span>
        <Icon name="arrow-right" size={13} />
      </button>
    </div>
    <nav class="breadcrumb" aria-label="現在位置">
      <span class="crumb-current">{TAB_LABEL_BY_ID[activeTab]}</span>
      {#if activeBreadcrumbSubView}
        <Icon name="chevron-right" size={12} class="ico-muted" />
        <span class="crumb-tag">{activeBreadcrumbSubView}</span>
      {/if}
      {#if (activeTab === 'specs' || activeTab === 'matrix') && selectedComponent}
        <Icon name="chevron-right" size={12} class="ico-muted" />
        <span class="crumb-tag">{featureLabel(selectedComponent)}</span>
      {/if}
      {#if activeBreadcrumbKey}
        <Icon name="chevron-right" size={12} class="ico-muted" />
        <code class="crumb-key">{activeBreadcrumbKey}</code>
      {/if}
    </nav>
    <div class="history-right">
      <button
        type="button"
        class="btn ghost small cp-trigger-btn"
        onclick={() => (showCommandPalette = true)}
        data-testid="command-palette-btn"
        aria-label="検索"
        title="クイック検索・コマンドパレットを開く (Ctrl+K)"
      >
        <Icon name="search" size={13} class="ico-muted" />
        <span class="top-btn-text">検索</span>
        <kbd class="kbd-hint">Ctrl+K</kbd>
      </button>
      <button
        type="button"
        class="btn {showAiChat ? 'secondary ai-btn-active' : 'ghost'} small ai-toggle-btn"
        onclick={() => (showAiChat = !showAiChat)}
        aria-pressed={showAiChat}
        aria-label={GLOSSARY.aiChat.label}
        data-testid="ai-chat-toggle-btn"
        title="{GLOSSARY.aiChat.help} (Ctrl+Shift+L)"
      >
        <Icon name="sparkles" size={13} class="ico-warn" />
        <span class="top-btn-text">{GLOSSARY.aiChat.label}</span>
        <kbd class="kbd-hint">Ctrl+Shift+L</kbd>
      </button>
    </div>
  </div>

  <div class="tab-stage">
    {#if activeTab === 'strategy'}
      <StrategyKpiView
        canManage={adminStatus?.can_manage ?? false}
        onRequestAdminLogin={() => openSettingsModal('github', true)}
        onNotify={notify}
        onOpenSpec={openSpecFromAssurance}
      />
    {:else if activeTab === 'discovery'}
      <DiscoveryTab
        initialView={activeView}
        initialItem={selectedItemKey}
        onRouteChange={(patch, replace) =>
          navigate(
            {
              tab: 'discovery',
              view: patch.view ?? activeView,
              item: patch.item ?? selectedItemKey,
            },
            replace,
          )}
        onNotify={notify}
        onOpenSpec={openSpecFromAssurance}
        onSendToIntake={(prompt) => {
          prefillIntakePrompt = prompt;
          navigate({ tab: 'intake', item: '', component: '', view: '', mode: '' });
        }}
        onApprovedProposal={(primaryKey) =>
          navigate({ tab: 'specs', item: primaryKey || '', component: '', view: '', mode: '' })}
        canManage={adminStatus?.can_manage ?? false}
        onRequestAdminLogin={() => openSettingsModal('github', true)}
      />
    {:else if activeTab === 'assurance'}
      <ProductAssuranceTab
        initialView={activeView}
        initialItem={selectedItemKey}
        onRouteChange={(patch, replace) =>
          navigate(
            {
              tab: 'assurance',
              view: patch.view ?? activeView,
              item: patch.item ?? selectedItemKey,
            },
            replace,
          )}
        onNotify={notify}
        onOpenSpec={openSpecFromAssurance}
        onOpenStrategy={() =>
          navigate({ tab: 'strategy', item: '', component: '', view: '', mode: '' })}
        canManage={adminStatus?.can_manage ?? false}
        onRequestAdminLogin={() => openSettingsModal('github', true)}
        onDetailOpenChange={(open) => (rightDetailOpen = open)}
      />
    {:else if activeTab === 'specs'}
      <SpecsRunnerTab
        initialComponent={selectedComponent}
        initialKey={selectedItemKey}
        initialView={activeView}
        initialMode={activeMode}
        onSelectItem={handleSelectSpecItem}
        onSubRouteChange={handleSpecSubRouteChange}
        onCreateNew={() => navigate({ tab: 'intake', item: '', component: '', view: '', mode: '' })}
        onCreateIssue={openIssueCreatorForSpec}
        onDirtyChange={(dirty) => (hasUnsavedSpecEdit = dirty)}
        onNotify={notify}
        onOpenLog={(title, text) => (logModal = { title, text })}
        canManage={adminStatus?.can_manage ?? false}
        onRequestAdminLogin={() => openSettingsModal('github', true)}
      />
    {:else if activeTab === 'matrix'}
      <TraceMatrixTab
        initialItem={selectedItemKey}
        initialComponent={selectedComponent}
        onRouteChange={(patch, replace) =>
          navigate(
            {
              tab: 'matrix',
              item: patch.item ?? selectedItemKey,
              component: patch.component ?? selectedComponent,
            },
            replace,
          )}
        onNotify={notify}
        onOpenSpec={openSpecFromAssurance}
        githubConfigured={health?.github_configured ?? false}
        onOpenGitHubSetup={() => (showGitHubModal = true)}
        onEnableGitHubMock={enableGitHubMockQuick}
        canManage={adminStatus?.can_manage ?? false}
        onRequestAdminLogin={() => openSettingsModal('github', true)}
        onDrawerOpenChange={(open) => (rightDetailOpen = open)}
      />
    {:else if activeTab === 'tasks'}
      <TasksReleasesTab
        initialView={activeView}
        onRouteChange={(patch, replace) =>
          navigate({ tab: 'tasks', view: patch.view ?? activeView }, replace)}
        onNotify={notify}
        onOpenSpec={openSpecFromAssurance}
        onSelectComponent={handleSelectComponent}
        onOpenGitHubSetup={() => openSettingsModal('github')}
        githubMockMode={health?.github_mock_mode ?? false}
        onHealthChanged={loadHealth}
        prefillSpecKey={prefillIssueSpecKey}
        onConsumedPrefill={() => (prefillIssueSpecKey = '')}
        canManage={adminStatus?.can_manage ?? false}
        onRequestAdminLogin={() => openSettingsModal('github', true)}
      />
    {:else if activeTab === 'intake'}
      <IntakeGrillTab
        initialMode={activeMode}
        onRouteChange={(patch, replace) =>
          navigate({ tab: 'intake', mode: patch.mode ?? activeMode }, replace, true)}
        onNotify={notify}
        onApproved={(primaryKey) =>
          navigate(
            { tab: 'specs', item: primaryKey || '', component: '', view: '', mode: '' },
            false,
            true,
          )}
        onOpenDiscovery={() => navigate({ tab: 'discovery', item: '', component: '', view: '', mode: '' })}
        onDirtyChange={(dirty) => (hasUnsavedIntakeEdit = dirty)}
        prefillPrompt={prefillIntakePrompt}
        onConsumedPrefill={() => (prefillIntakePrompt = '')}
      />
    {:else}
      <StatsTreemapTab
        onNotify={notify}
        onSelectComponent={handleSelectComponent}
      />
    {/if}
  </div>
</main>

{#if showAiChat}
  <AiChatPanel
    {activeTab}
    selectedKey={selectedItemKey}
    {health}
    overlay={viewportWidth <= 1366 || rightDetailOpen}
    onClose={() => (showAiChat = false)}
    onOpenCopilotSettings={() => openSettingsModal('copilot')}
    onNotify={notify}
  />
{/if}

{#if logModal}
  {@const activeLog = logModal}
  <Modal size="lg" ariaLabel={activeLog.title} onClose={() => (logModal = null)}>
    {#snippet header()}
      <div style="display:flex;align-items:center;gap:10px;min-width:0;">
        <h3 class="mt-0 mb-0" style="font-size: var(--text-base);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">{activeLog.title}</h3>
        <button
          type="button"
          class="btn ghost small"
          onclick={() => {
            navigator.clipboard?.writeText(activeLog.text);
            notify('ログをコピーしました', 'success');
          }}
        >
          <Icon name="file-code" size={13} />
          ログをコピー
        </button>
      </div>
    {/snippet}
    <pre class="log-view">{activeLog.text}</pre>
  </Modal>
{/if}

{#if showGitHubModal}
  <GitHubSetupModal
    {health}
    initialTab={githubModalTab}
    initialFocusAdmin={focusAdminLogin}
    onClose={() => {
      showGitHubModal = false;
      focusAdminLogin = false;
      loadHealth();
    }}
    onNotify={notify}
    onRefreshHealth={loadHealth}
    onSyncNow={syncGithub}
  />
{/if}

{#if showCommandPalette}
  <CommandPalette
    onClose={() => (showCommandPalette = false)}
    onSelectItem={openSpecFromAssurance}
    onSelectTab={(tab) => navigate({ tab, item: '', component: '' })}
    onRunAction={runPaletteAction}
  />
{/if}

{#if toast}
  <div class="toast toast-{toastTone}" role="status" aria-live="polite" data-testid="app-snackbar" data-toast-tone={toastTone}>
    <span class="toast-icon" aria-hidden="true">
      <Icon
        name={toastTone === 'error' ? 'alert-triangle' : toastTone === 'success' ? 'check-circle' : 'info'}
        size={15}
      />
    </span>
    <span class="toast-msg">{toast}</span>
    <button type="button" class="toast-close" onclick={dismissToast} aria-label="通知を閉じる">
      <Icon name="x" size={13} />
    </button>
  </div>
{/if}

<style>
  aside.sidebar {
    background: var(--bg-elev);
    border-right: 1px solid var(--border);
    padding: 12px 8px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex-shrink: 0;
    overflow: hidden;
    transition: width 160ms var(--ease-out);
  }
  aside.sidebar.resizing {
    transition: none;
    user-select: none;
  }
  aside.sidebar.collapsed {
    padding: 12px 8px;
    align-items: center;
  }
  .brand {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 4px 4px 12px;
    border-bottom: 1px solid var(--border);
    margin-bottom: 4px;
    width: 100%;
    min-width: 0;
  }
  aside.sidebar.collapsed .brand {
    justify-content: center;
    padding: 4px 0 12px;
  }
  .brand-ident {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    overflow: hidden;
  }
  .brand-text {
    min-width: 0;
    overflow: hidden;
  }
  .brand-name {
    font-weight: 700;
    font-size: var(--text-md);
    letter-spacing: -0.01em;
    line-height: 1.15;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .brand-sub {
    font-size: var(--text-xs);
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
    gap: 12px;
    width: 100%;
  }
  .nav-group {
    display: flex;
    flex-direction: column;
    gap: 2px;
    width: 100%;
  }
  .nav-group-label {
    font-size: var(--text-xs);
    font-weight: 500;
    color: var(--text-dim);
    padding: 0 10px 4px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nav-btn {
    position: relative;
    display: flex;
    align-items: center;
    gap: 10px;
    background: transparent;
    border: 1px solid transparent;
    color: var(--text-sec);
    text-align: left;
    padding: 8px 10px;
    min-height: 36px;
    border-radius: var(--r-sm);
    cursor: pointer;
    font-family: inherit;
    font-size: var(--text-sm);
    font-weight: 500;
    min-width: 0;
    transition:
      background-color 140ms var(--ease-out),
      color 140ms var(--ease-out),
      border-color 140ms var(--ease-out);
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
    background: rgba(238, 240, 245, 0.04);
    color: var(--text);
  }
  .nav-btn:focus-visible {
    outline: 2px solid var(--blue);
    outline-offset: -2px;
  }
  .nav-btn.active {
    background: var(--panel-2);
    color: var(--text);
    border-color: transparent;
    font-weight: 600;
  }
  .nav-btn.active::before {
    content: '';
    position: absolute;
    left: 0;
    top: 8px;
    bottom: 8px;
    width: 2px;
    border-radius: 0 2px 2px 0;
    background: var(--amber);
  }
  .sidebar-footer {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    gap: 6px;
    border-top: 1px solid var(--border);
    padding: 10px 2px 2px;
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
  .footer-status-strip {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    padding: 2px 6px;
    min-width: 0;
  }
  .footer-health {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    color: var(--muted);
    white-space: nowrap;
  }
  .footer-ai-pill {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    max-width: 132px;
    padding: 2px 7px;
    border: none;
    border-radius: 999px;
    background: transparent;
    color: var(--muted);
    font-family: inherit;
    font-size: var(--text-xs);
    cursor: pointer;
    min-width: 0;
  }
  .footer-ai-pill:hover {
    background: rgba(237, 237, 239, 0.06);
    color: var(--text);
  }
  .footer-ai-text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .footer-action-row {
    display: flex;
    align-items: center;
    gap: 4px;
    width: 100%;
  }
  .footer-settings-btn {
    flex: 1;
    justify-content: flex-start;
    padding: 6px 8px;
    color: var(--text-sec);
  }
  .admin-authed-icon {
    background: rgba(76, 195, 138, 0.08);
  }
  .icon-only {
    width: 28px;
    height: 28px;
    padding: 0;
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
    height: 100dvh;
    padding: 12px 24px 16px;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
  main.resizing-panel {
    user-select: none;
  }
  .tab-stage {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
  .ai-dot {
    width: 6px;
    height: 6px;
    border-radius: 999px;
    flex-shrink: 0;
  }
  .ai-dot.online {
    background: var(--green);
  }
  .ai-dot.warn {
    background: var(--amber);
  }
  .history-right {
    margin-left: auto;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }
  .ai-toggle-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .ai-btn-active {
    background: var(--panel-2);
    border-color: var(--border-strong);
    color: var(--text);
  }
  .kbd-hint {
    font-family: var(--mono);
    font-size: var(--text-xs);
    padding: 2px 5px;
    border-radius: 4px;
    background: var(--bg-elev);
    border: 1px solid var(--border-strong);
    box-shadow: inset 0 -1px 0 rgba(255, 255, 255, 0.06);
    color: var(--muted);
  }
  @media (max-width: 720px) {
    .kbd-hint {
      display: none;
    }
  }
  .mobile-menu-btn {
    display: none;
    padding: 5px 7px;
  }
  .mobile-sidebar-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(5, 8, 15, 0.68);
    backdrop-filter: blur(2px);
    z-index: 60;
  }
  .history-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-bottom: 8px;
    margin-bottom: 10px;
    border-bottom: 1px solid var(--border);
    flex-shrink: 0;
    min-width: 0;
  }
  @media (max-width: 900px) {
    .mobile-menu-btn {
      display: inline-flex;
    }
    aside.sidebar {
      position: fixed;
      top: 0;
      bottom: 0;
      left: 0;
      width: min(264px, 84vw) !important;
      z-index: 65;
      transform: translateX(-105%);
      transition: transform 180ms var(--ease-out);
      box-shadow: 16px 0 40px rgba(0, 0, 0, 0.6);
    }
    aside.sidebar.mobile-open {
      transform: translateX(0);
    }
    main {
      width: 100%;
      height: auto;
      min-height: 100dvh;
      overflow-y: auto;
      padding: 10px 12px 20px;
    }
    .tab-stage {
      overflow: visible;
      flex: none;
    }
    .history-bar {
      gap: 6px;
    }
  }
  @media (max-width: 560px) {
    .top-btn-text {
      display: none;
    }
  }
  .history-controls {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .breadcrumb {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    color: var(--muted);
    min-width: 0;
    overflow: hidden;
  }
  .crumb-current {
    color: var(--text);
    font-weight: 600;
    white-space: nowrap;
  }
  .crumb-tag {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 1px 6px;
    font-family: var(--sans);
    font-size: var(--text-xs);
    color: var(--text);
    font-variant-numeric: tabular-nums;
  }
  .crumb-key {
    color: var(--blue);
    font-family: var(--mono);
    font-weight: 600;
    font-size: var(--text-xs);
  }
  .toast {
    position: fixed;
    bottom: 24px;
    right: 24px;
    display: flex;
    align-items: center;
    gap: 10px;
    max-width: min(440px, calc(100vw - 32px));
    background: var(--panel-2);
    border: 1px solid var(--border-strong);
    border-left: 3px solid var(--blue);
    color: var(--text);
    padding: 10px 12px 10px 14px;
    border-radius: var(--r-md);
    z-index: 80;
    font-size: var(--text-sm);
    line-height: 1.45;
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.5);
    animation: toast-in 180ms var(--ease-out);
  }
  .toast-success {
    border-left-color: var(--green);
    border-color: rgba(63, 185, 80, 0.32);
    border-left-width: 3px;
  }
  .toast-error {
    border-left-color: var(--red);
    border-color: rgba(248, 81, 73, 0.38);
    border-left-width: 3px;
  }
  .toast-info {
    border-left-color: var(--blue);
    border-color: rgba(88, 166, 255, 0.32);
    border-left-width: 3px;
  }
  .toast-icon {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
  }
  .toast-success .toast-icon {
    color: var(--green);
  }
  .toast-error .toast-icon {
    color: var(--red);
  }
  .toast-info .toast-icon {
    color: var(--blue);
  }
  .toast-msg {
    flex: 1;
    min-width: 0;
    word-break: break-word;
  }
  .toast-close {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: transparent;
    border: none;
    color: var(--muted);
    padding: 4px;
    border-radius: 5px;
    cursor: pointer;
    flex-shrink: 0;
    transition: color 0.12s ease, background-color 0.12s ease;
  }
  .toast-close:hover {
    color: var(--text);
    background: rgba(255, 255, 255, 0.08);
  }
  @keyframes toast-in {
    from {
      opacity: 0;
      transform: translateY(8px) scale(0.98);
    }
    to {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
  }
  .admin-entry-btn {
    margin-top: 2px;
    font-size: var(--text-xs);
    justify-content: center;
  }
  .admin-active-btn {
    border-color: rgba(63, 185, 80, 0.45);
    color: var(--green);
  }
</style>
