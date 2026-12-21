<script lang="ts">
  // @relation(SPEC-017)
  import { onMount, untrack } from 'svelte';
  import {
    apiFetch,
    type ACCoverageSummary,
    type AssuranceReport,
    type CodeEvidence,
    type EARSSpecLint,
    type ImplJob,
    type Item,
    type ItemDetailResponse,
    type ItemImpactResponse,
    type ItemLink,
    type ItemRevision,
    type RollbackItemResponse,
  } from '../lib/api';
  import { confirmDiscardIfDirty, handleBeforeUnloadGuard, isItemEditDirty } from '../lib/editGuard';
  import { renderMarkdown } from '../lib/markdown';
  import { parseSSEJson, readSSEStream } from '../lib/sse';
  import DagGraph from './DagGraph.svelte';
  import EarsCardList from './EarsCardList.svelte';
  import EvidencePanel from './EvidencePanel.svelte';
  import SpecMetaStrip from './SpecMetaStrip.svelte';
  import ImpactAnalysisPanel from './ImpactAnalysisPanel.svelte';
  import RevisionHistoryPanel from './RevisionHistoryPanel.svelte';
  import SpecsExportModal from './SpecsExportModal.svelte';
  import { FEATURE_CATALOG, ITEM_TYPE_JA, STATUS_JA, featureLabel } from '../lib/features';
  import { GLOSSARY, jobModeJa, jobStatusJa, linkTypeJa } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import DarkSelect from './DarkSelect.svelte';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    initialComponent?: string;
    initialKey?: string;
    initialView?: string;
    initialMode?: string;
    onSelectItem?: (key: string) => void;
    onSubRouteChange?: (patch: { view?: string; mode?: string }, replace?: boolean) => void;
    onCreateNew?: () => void;
    onCreateIssue?: (key: string) => void;
    onDirtyChange?: (dirty: boolean) => void;
    onNotify: NotifyFn;
    onOpenLog: (title: string, log: string) => void;
    canManage?: boolean;
    onRequestAdminLogin?: () => void;
  }

  let {
    initialComponent = '',
    initialKey = '',
    initialView = '',
    initialMode = '',
    onSelectItem,
    onSubRouteChange,
    onCreateNew,
    onCreateIssue,
    onDirtyChange,
    onNotify,
    onOpenLog,
    canManage = false,
    onRequestAdminLogin,
  }: Props = $props();

  const AC_TEMPLATE = `## 受け入れ条件

### AC-1 (Event-driven)
- **事前条件:** （トリガーとなるイベントや条件を記述）
- **対象:** （振る舞いの主体コンポーネントを記述）
- **事後条件:** （検証可能な具体的な結果・振る舞いを記述）`;

  let items = $state<Item[]>([]);
  // @relation(SPEC-020) Hierarchical STORY -> REQ -> SPEC tree in SpecsRunnerTab
  let assuranceTree = $state<AssuranceReport | null>(null);
  let preferTree = $state(true);
  let collapsedNodes = $state<Record<string, boolean>>({});


  function toggleTreeNode(key: string, e: MouseEvent) {
    e.stopPropagation();
    collapsedNodes = { ...collapsedNodes, [key]: !collapsedNodes[key] };
  }

  let adrItems = $derived(items.filter((it) => it.item_type === 'adr'));
  let taskItems = $derived(items.filter((it) => it.item_type === 'task'));
  let jobs = $state<ImplJob[]>([]);
  let jobsExpanded = $state(false);
  let exportModalOpen = $state(false);
  let searchQuery = $state('');
  let filterType = $state('');
  let filterStatus = $state('');
  let filterComponent = $state('');
  let searchDebounceTimer: number | undefined;
  function scheduleSearchLoad() {
    if (searchDebounceTimer) window.clearTimeout(searchDebounceTimer);
    searchDebounceTimer = window.setTimeout(() => {
      void loadItems();
    }, 220);
  }
  function clearFilters() {
    searchQuery = '';
    filterType = '';
    filterStatus = '';
    filterComponent = '';
    if (searchDebounceTimer) window.clearTimeout(searchDebounceTimer);
    void loadItems();
  }
  let hasActiveFilter = $derived(
    Boolean(searchQuery.trim() || filterType || filterStatus || filterComponent.trim()),
  );
  let isTreeView = $derived(preferTree && !hasActiveFilter && assuranceTree !== null);


  let selectedItem = $state<Item | null>(null);
  let selectedLinks = $state<ItemLink[]>([]);
  let selectedEARS = $state<EARSSpecLint | null>(null);
  let selectedACCoverage = $state<ACCoverageSummary | null>(null);
  let selectedImpls = $state<CodeEvidence[]>([]);
  let selectedTests = $state<CodeEvidence[]>([]);

  let selectedSpecAssurance = $derived.by(() => {
    if (!selectedItem || selectedItem.item_type !== 'spec' || !assuranceTree) return null;
    for (const st of assuranceTree.stories || []) {
      for (const rq of st.requirements || []) {
        const hit = rq.specs.find((sp) => sp.spec.key === selectedItem?.key);
        if (hit) return hit;
      }
    }
    for (const rq of assuranceTree.direct_requirements || []) {
      const hit = rq.specs.find((sp) => sp.spec.key === selectedItem?.key);
      if (hit) return hit;
    }
    return (assuranceTree.unlinked_specs || []).find((sp) => sp.spec.key === selectedItem?.key) || null;
  });

  let selectedParentReqKey = $derived.by(() => {
    if (!selectedItem || selectedItem.item_type !== 'spec') return null;
    const link = selectedLinks.find(
      (l) => l.source_key === selectedItem?.key && l.link_type === 'derives_from' && l.target_key.startsWith('REQ-'),
    );
    return link?.target_key || null;
  });

  let editMode = $state(false);
  let editTitle = $state('');
  let editBody = $state('');
  let editStatus = $state('');
  let editComponent = $state('');
  let editChangeNote = $state('');
  let liveLintPreview = $state<EARSSpecLint | null>(null);
  let promptPreview = $state('');
  let runnerRunning = $state(false);
  let runnerStreamLines = $state<string[]>([]);
  let runnerAbort: AbortController | null = null;
  type DetailSubTab = 'content' | 'dag' | 'impact' | 'history';
  function toDetailSubTab(v?: string): DetailSubTab {
    return v === 'dag' || v === 'impact' || v === 'history' ? v : 'content';
  }
  let detailSubTab = $state<DetailSubTab>('content');

  function setPreferTreeMode(nextTree: boolean) {
    if (preferTree === nextTree) return;
    preferTree = nextTree;
    onSubRouteChange?.({
      mode: nextTree ? '' : 'flat',
      view: detailSubTab === 'content' ? '' : detailSubTab,
    });
  }

  $effect(() => {
    const nextTree = initialMode !== 'flat';
    if (preferTree !== nextTree) {
      preferTree = nextTree;
    }
  });

  $effect(() => {
    const nextTab = toDetailSubTab(initialView);
    if (detailSubTab !== nextTab) {
      detailSubTab = nextTab;
      if (selectedItem) {
        if (nextTab === 'impact') void loadImpact(selectedItem.key);
        else if (nextTab === 'history') void loadRevisions(selectedItem.key);
      }
    }
  });
  let impactData = $state<ItemImpactResponse | null>(null);
  let impactLoading = $state(false);
  let revisions = $state<ItemRevision[]>([]);
  let revisionsLoading = $state(false);
  let rollingBackRevision = $state(false);

  let deletingLinkId = $state<number | null>(null);
  let editLintTimer: number | undefined;
  let editLintSeq = 0;
  let lastLoadedKey = '';
  let lastLoadedComp = '';
  let initialized = false;
  let jobsPollTimer: number | undefined;
  let hadActiveJobs = false;

  function stopJobsPolling() {
    if (jobsPollTimer !== undefined) {
      clearInterval(jobsPollTimer);
      jobsPollTimer = undefined;
    }
  }

  function syncJobsPolling(list: ImplJob[]) {
    const hasActive = list.some((j) => j.status === 'queued' || j.status === 'running');
    if (hasActive) {
      hadActiveJobs = true;
      if (jobsPollTimer === undefined) {
        jobsPollTimer = window.setInterval(() => {
          void loadJobs();
        }, 2000);
      }
    } else {
      stopJobsPolling();
      if (hadActiveJobs) {
        hadActiveJobs = false;
        void loadItems();
        void loadTree();
      }
    }
  }

  // @relation(SPEC-012) Unsaved edit dirty-state tracking and beforeunload guard
  let isDirty = $derived(
    isItemEditDirty(editMode, selectedItem, {
      title: editTitle,
      body_md: editBody,
      status: editStatus,
      component: editComponent,
    }),
  );

  function onDirtyBeforeUnload(e: BeforeUnloadEvent) {
    handleBeforeUnloadGuard(true, e);
  }

  function toggleEditMode() {
    if (editMode) {
      if (!confirmDiscardIfDirty(isDirty)) {
        return;
      }
      if (selectedItem) {
        editTitle = selectedItem.title;
        editBody = selectedItem.body_md;
        editStatus = selectedItem.status;
        editComponent = selectedItem.component;
      }
      editMode = false;
      return;
    }
    detailSubTab = 'content';
    editMode = true;
    scheduleEditLint();
  }

  $effect(() => {
    const dirty = isDirty;
    onDirtyChange?.(dirty);
    if (!dirty) {
      return () => {
        onDirtyChange?.(false);
      };
    }
    window.addEventListener('beforeunload', onDirtyBeforeUnload);
    return () => {
      window.removeEventListener('beforeunload', onDirtyBeforeUnload);
      onDirtyChange?.(false);
    };
  });

  onMount(() => {
    return () => {
      clearTimeout(editLintTimer);
      runnerAbort?.abort();
      runnerAbort = null;
      stopJobsPolling();
    };
  });

  $effect(() => {
    const comp = initialComponent;
    const key = initialKey;
    untrack(() => {
      const compChanged = comp !== lastLoadedComp;
      if (!initialized) {
        filterComponent = comp;
        lastLoadedComp = comp;
        initialized = true;
        void loadItems();
        void loadJobs();
        void loadTree();
      } else if (compChanged) {
        filterComponent = comp;
        lastLoadedComp = comp;
        void loadItems();
      }
      if (key && key !== lastLoadedKey) {
        lastLoadedKey = key;
        void selectItem(key, false, true);
      } else if (!key && lastLoadedKey) {
        lastLoadedKey = '';
        selectedItem = null;
        selectedLinks = [];
        selectedEARS = null;
        selectedACCoverage = null;
        selectedImpls = [];
        selectedTests = [];
        detailSubTab = 'content';
        impactData = null;
        revisions = [];
        editMode = false;
      }
    });
  });

  async function loadTree() {
    try {
      assuranceTree = await apiFetch<AssuranceReport>('/api/assurance');
    } catch {
      // Fallback to flat list if assurance endpoint unavailable
    }
  }

  function typeIcon(t: string): IconName {
    switch (t) {
      case 'story':
        return 'users';
      case 'req':
        return 'target';
      case 'spec':
        return 'file-code';
      case 'adr':
        return 'scale';
      default:
        return 'check-square';
    }
  }

  export async function loadItems() {
    try {
      if (searchQuery.trim()) {
        items = await apiFetch<Item[]>(`/api/items/search?q=${encodeURIComponent(searchQuery.trim())}`);
      } else {
        const p = new URLSearchParams();
        if (filterType) p.set('type', filterType);
        if (filterStatus) p.set('status', filterStatus);
        if (filterComponent.trim()) p.set('component', filterComponent.trim());
        items = await apiFetch<Item[]>(`/api/items?${p.toString()}`);
      }
    } catch (e) {
      onNotify('一覧取得エラー: ' + (e as Error).message, 'error');
    }
  }

  export async function loadJobs() {
    try {
      const list = await apiFetch<ImplJob[]>('/api/runner/jobs');
      jobs = list;
      syncJobsPolling(list);
    } catch {
      /* noop */
    }
  }

  async function selectItem(key: string, pushHistory = true, force = false) {
    if (!force && selectedItem?.key === key && editMode) {
      return;
    }
    if (!force && selectedItem?.key !== key && !confirmDiscardIfDirty(isDirty)) {
      return;
    }
    lastLoadedKey = key;
    if (pushHistory) {
      onSelectItem?.(key);
    }
    try {
      const res = await apiFetch<ItemDetailResponse>(`/api/items/${encodeURIComponent(key)}`);
      selectedItem = res.item;
      selectedLinks = res.links || [];
      selectedEARS = res.ears || null;
      selectedACCoverage = res.ac_coverage || null;
      selectedImpls = res.implementations || [];
      selectedTests = res.tests || [];
      editMode = false;
      promptPreview = '';
      editTitle = res.item.title;
      editBody = res.item.body_md;
      editStatus = res.item.status;
      editComponent = res.item.component;
      editChangeNote = '';
      liveLintPreview = res.ears || null;
      if (detailSubTab === 'impact') {
        void loadImpact(res.item.key);
      } else {
        impactData = null;
      }
      if (detailSubTab === 'history') {
        void loadRevisions(res.item.key);
      } else {
        revisions = [];
      }
    } catch (e) {
      onNotify('詳細取得エラー: ' + (e as Error).message, 'error');
    }
  }

  function scheduleEditLint() {
    if (!selectedItem || selectedItem.item_type !== 'spec') return;
    clearTimeout(editLintTimer);
    const seq = ++editLintSeq;
    const specKey = selectedItem.key;
    const body = editBody;
    editLintTimer = window.setTimeout(async () => {
      try {
        const res = await apiFetch<EARSSpecLint>('/api/ears/lint', {
          method: 'POST',
          body: JSON.stringify({ spec_key: specKey, body_md: body }),
        });
        if (seq === editLintSeq) liveLintPreview = res;
      } catch {
        /* noop */
      }
    }, 220);
  }



  function insertTemplateForEdit() {
    editBody = editBody.trim() ? `${editBody.trimEnd()}\n\n${AC_TEMPLATE}` : AC_TEMPLATE;
    scheduleEditLint();
  }

  async function saveEdit() {
    if (!selectedItem) return;
    try {
      const updated = await apiFetch<Item>(`/api/items/${encodeURIComponent(selectedItem.key)}`, {
        method: 'PUT',
        body: JSON.stringify({
          title: editTitle,
          body_md: editBody,
          status: editStatus,
          component: editComponent,
          change_note: editChangeNote.trim() || 'UIから更新',
        }),
      });
      onNotify(`${updated.key} を更新しました`, 'success');
      await selectItem(updated.key, false, true);
      loadItems();
      loadTree();
    } catch (e) {
      onNotify('更新エラー: ' + (e as Error).message, 'error');
    }
  }

  async function loadRevisions(key: string) {
    revisionsLoading = true;
    try {
      revisions = await apiFetch<ItemRevision[]>(`/api/items/${encodeURIComponent(key)}/revisions`);
    } catch (e) {
      onNotify('リビジョン履歴取得エラー: ' + (e as Error).message, 'error');
    } finally {
      revisionsLoading = false;
    }
  }

  function selectDetailSubTab(next: DetailSubTab) {
    if (detailSubTab === next) return;
    detailSubTab = next;
    onSubRouteChange?.({
      view: next === 'content' ? '' : next,
      mode: preferTree ? '' : 'flat',
    });
    if (!selectedItem) return;
    if (next === 'impact') {
      void loadImpact(selectedItem.key);
    } else if (next === 'history') {
      void loadRevisions(selectedItem.key);
    }
  }

  async function rollbackRevision(version: number, changeNote: string) {
    if (!selectedItem) return;
    rollingBackRevision = true;
    try {
      const res = await apiFetch<RollbackItemResponse>(
        `/api/items/${encodeURIComponent(selectedItem.key)}/revisions/${version}/rollback`,
        {
          method: 'POST',
          body: JSON.stringify({ change_note: changeNote }),
        },
      );
      onNotify(`${res.item.key} を v${res.restored_from_version} へ復元しました（新リビジョン v${res.new_version}）`, 'success');
      await selectItem(res.item.key, false, true);
      loadItems();
      loadTree();
    } catch (e) {
      onNotify('ロールバックエラー: ' + (e as Error).message, 'error');
    } finally {
      rollingBackRevision = false;
    }
  }

  async function deleteSelected() {
    if (!selectedItem || !confirm(`${selectedItem.key} を削除しますか？`)) return;
    try {
      await apiFetch(`/api/items/${encodeURIComponent(selectedItem.key)}`, { method: 'DELETE' });
      onNotify(`${selectedItem.key} を削除しました`, 'success');
      lastLoadedKey = '';
      selectedItem = null;
      selectedEARS = null;
      selectedACCoverage = null;
      editMode = false;
      loadItems();
      loadTree();
    } catch (e) {
      onNotify('削除エラー: ' + (e as Error).message, 'error');
    }
  }



  // @relation(SPEC-002)
  async function deleteLink(link: ItemLink) {
    if (!selectedItem) return;
    if (!confirm(`リンク「${link.source_key} → ${link.target_key}（${linkTypeJa(link.link_type)}）」を解除しますか？`)) {
      return;
    }
    deletingLinkId = link.id;
    try {
      await apiFetch(`/api/links/${link.id}`, { method: 'DELETE' });
      onNotify(`リンク (${link.source_key} → ${link.target_key}) を解除しました`, 'success');
      if (editMode) {
        selectedLinks = selectedLinks.filter((l) => l.id !== link.id);
      } else {
        await selectItem(selectedItem.key, false, true);
      }
      loadTree();
    } catch (e) {
      onNotify('リンク解除エラー: ' + (e as Error).message, 'error');
    } finally {
      deletingLinkId = null;
    }
  }

  async function startRunner(mode: 'local' | 'github') {
    if (!selectedItem || runnerRunning) return;
    runnerRunning = true;
    runnerStreamLines = [`[${mode}] 実装ジョブを開始しています...`];
    const controller = new AbortController();
    runnerAbort = controller;

    try {
      const res = await fetch('/api/runner/start/stream', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
        body: JSON.stringify({ spec_key: selectedItem.key, mode }),
        signal: controller.signal,
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error((data as { error?: string }).error || `HTTP ${res.status}`);
      }

      let finishedJob: ImplJob | null = null;
      let streamErr: string | null = null;

      await readSSEStream(res, (ev) => {
        if (ev.event === 'status' || ev.event === 'log') {
          const msg = parseSSEJson<{ message?: string }>(ev.data);
          if (msg?.message) {
            runnerStreamLines = [...runnerStreamLines.slice(-7), msg.message];
          }
        } else if (ev.event === 'done') {
          const job = parseSSEJson<ImplJob>(ev.data);
          if (job) {
            finishedJob = job;
          }
        } else if (ev.event === 'error') {
          const errPayload = parseSSEJson<{ error?: string }>(ev.data);
          streamErr = errPayload?.error || '実装ジョブエラー';
        }
      });

      if (streamErr) {
        throw new Error(streamErr);
      }
      const statusText = jobStatusJa(finishedJob ? (finishedJob as ImplJob).status : 'succeeded');
      onNotify(`実装ジョブ完了（${jobModeJa(mode)}）: ${statusText}`, 'success');
      jobsExpanded = true;
      await loadJobs();
      void loadItems();
    } catch (e) {
      const err = e as Error;
      if (err.name === 'AbortError' || controller.signal.aborted) {
        onNotify('実装ジョブを中断しました', 'info');
      } else {
        onNotify('実装ジョブエラー: ' + err.message, 'error');
      }
    } finally {
      if (runnerAbort === controller) {
        runnerAbort = null;
      }
      runnerRunning = false;
    }
  }

  async function cancelRunnerJob(jobId: string) {
    try {
      await apiFetch(`/api/runner/jobs/${encodeURIComponent(jobId)}/cancel`, { method: 'POST' });
      onNotify('実装ジョブのキャンセルを要求しました', 'info');
      await loadJobs();
    } catch (e) {
      onNotify('ジョブキャンセルエラー: ' + (e as Error).message, 'error');
    }
  }

  async function loadImpact(key: string) {
    impactLoading = true;
    try {
      impactData = await apiFetch<ItemImpactResponse>(`/api/items/${encodeURIComponent(key)}/impact`);
    } catch (e) {
      onNotify('影響範囲取得エラー: ' + (e as Error).message, 'error');
    } finally {
      impactLoading = false;
    }
  }


  async function loadPromptPreview() {
    if (!selectedItem) return;
    try {
      const r = await apiFetch<{ prompt: string }>(`/api/runner/prompt/${encodeURIComponent(selectedItem.key)}`);
      promptPreview = r.prompt;
    } catch (e) {
      onNotify('プロンプト取得失敗: ' + (e as Error).message, 'error');
    }
  }
</script>

<div class="specs-shell">
  <div class="header specs-header">
    <h2>
      <Icon name="file-code" size={20} class="ico-muted" />
      {GLOSSARY.navSpecs.label}
      <HelpTooltip text={GLOSSARY.navSpecs.help} label="仕様一覧の説明" align="left" />
    </h2>
    <div class="specs-header-actions">
      <button
        type="button"
        class="btn ghost small"
        onclick={() => (exportModalOpen = true)}
        data-testid="specs-export-btn"
        title={GLOSSARY.gitopsSync.help}
      >
        <Icon name="git-branch" size={14} />
        GitOps 同期
      </button>
      <HelpTooltip text={GLOSSARY.gitopsSync.help} label="GitOps同期の説明" align="right" />
      <button
        class="btn {selectedItem ? 'secondary' : 'primary'}"
        onclick={() => onCreateNew?.()}
        data-testid="specs-new-item-btn"
      >
        <Icon name="plus" size={14} />
        新規作成
      </button>
    </div>
  </div>

  <div class="card filter-bar">
    <div class="search-wrap">
      <Icon name="search" size={14} class="search-ico" />
      <input
        type="text"
        bind:value={searchQuery}
        placeholder="キーワード・IDで検索 (例: リトライ / SPEC-001)"
        oninput={scheduleSearchLoad}
        onkeydown={(e) => e.key === 'Enter' && loadItems()}
      />
    </div>
    <DarkSelect
      bind:value={filterType}
      onchange={loadItems}
      ariaLabel="種別フィルタ"
      options={[
        { value: '', label: '全種別' },
        ...Object.entries(ITEM_TYPE_JA).map(([value, label]) => ({ value, label })),
      ]}
    />
    <DarkSelect
      bind:value={filterStatus}
      onchange={loadItems}
      ariaLabel="ステータスフィルタ"
      options={[
        { value: '', label: '全ステータス' },
        { value: 'draft', label: STATUS_JA.draft },
        { value: 'approved', label: STATUS_JA.approved },
        { value: 'in_progress', label: STATUS_JA.in_progress },
        { value: 'done', label: STATUS_JA.done },
      ]}
    />
    <DarkSelect
      bind:value={filterComponent}
      onchange={loadItems}
      ariaLabel="機能領域フィルタ"
      testId="specs-feature-filter"
      options={[
        { value: '', label: 'すべての機能領域' },
        ...FEATURE_CATALOG.map((fc) => ({ value: fc.id, label: fc.label })),
      ]}
    />
    {#if hasActiveFilter}
      <button type="button" class="btn ghost small" onclick={clearFilters}>
        <Icon name="rotate-ccw" size={14} />
        クリア
      </button>
    {/if}
  </div>

  <div class="split-layout">
    <div class="list-pane">
      <div class="list-head">
        <span class="list-head-title">
          {isTreeView ? '仕様ツリー (階層)' : 'アイテム一覧'}
          <span class="badge neutral">{items.length}</span>
        </span>
        <div class="list-view-toggle" role="group" aria-label="一覧表示形式">
          <button
            type="button"
            class="lv-btn {preferTree && !hasActiveFilter ? 'active' : ''}"
            disabled={hasActiveFilter}
            title={hasActiveFilter ? '検索・フィルタ中はフラット表示になります' : 'STORY → REQ → SPEC 階層表示'}
            onclick={() => setPreferTreeMode(true)}
          >
            階層
          </button>
          <button
            type="button"
            class="lv-btn {!preferTree || hasActiveFilter ? 'active' : ''}"
            onclick={() => setPreferTreeMode(false)}
          >
            フラット
          </button>
        </div>
      </div>
      {#if items.length === 0}
        <p class="muted empty-pad">条件に一致するアイテムがありません。</p>
      {:else if isTreeView && assuranceTree}
        <div class="list-body tree-body" data-testid="specs-hierarchy-tree">
          {#each assuranceTree.stories as st (st.story.key)}
            {@const stCollapsed = !!collapsedNodes[st.story.key]}
            <div class="tree-group" data-testid="tree-story-{st.story.key}">
              <div
                class="tree-row tree-lvl-0 {selectedItem?.key === st.story.key ? 'selected' : ''}"
                role="button"
                tabindex="0"
                onclick={() => selectItem(st.story.key)}
                onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && selectItem(st.story.key)}
              >
                <button
                  type="button"
                  class="tree-chev"
                  aria-label={stCollapsed ? '展開' : '折りたたみ'}
                  onclick={(e) => toggleTreeNode(st.story.key, e)}
                >
                  <Icon name={stCollapsed ? 'chevron-right' : 'chevron-down'} size={13} />
                </button>
                <Icon name="users" size={13} class="ico-muted" />
                <div class="tree-text">
                  <div class="tree-key-line">
                    <span class="item-key">{st.story.key}</span>
                    <span class="item-comp">{st.requirements.length} REQ</span>
                  </div>
                  <div class="tree-title">{st.story.title}</div>
                </div>
              </div>

              {#if !stCollapsed}
                {#each st.requirements as rq (`${st.story.key}:${rq.req.key}`)}
                  {@const rqNodeId = `${st.story.key}:${rq.req.key}`}
                  {@const rqCollapsed = !!collapsedNodes[rqNodeId]}
                  <div
                    class="tree-row tree-lvl-1 {selectedItem?.key === rq.req.key ? 'selected' : ''}"
                    role="button"
                    tabindex="0"
                    onclick={() => selectItem(rq.req.key)}
                    onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && selectItem(rq.req.key)}
                  >
                    <button
                      type="button"
                      class="tree-chev"
                      aria-label={rqCollapsed ? '展開' : '折りたたみ'}
                      onclick={(e) => toggleTreeNode(rqNodeId, e)}
                    >
                      <Icon name={rqCollapsed ? 'chevron-right' : 'chevron-down'} size={12} />
                    </button>
                    <Icon name="target" size={12} class="ico-muted" />
                    <div class="tree-text">
                      <div class="tree-key-line">
                        <span class="item-key">{rq.req.key}</span>
                        <span class="item-comp">{featureLabel(rq.req.component)} · {rq.specs.length} SPEC</span>
                      </div>
                      <div class="tree-title">{rq.req.title}</div>
                    </div>
                  </div>

                  {#if !rqCollapsed}
                    {#each rq.specs as sp (`${st.story.key}:${rq.req.key}:${sp.spec.key}`)}
                      <button
                        type="button"
                        class="tree-row tree-lvl-2 {selectedItem?.key === sp.spec.key ? 'selected' : ''}"
                        onclick={() => selectItem(sp.spec.key)}
                      >
                        <Icon name="file-code" size={12} class="ico-muted" />
                        <div class="tree-text">
                          <div class="tree-key-line">
                            <span class="item-key">{sp.spec.key}</span>
                            <span class="item-comp">{featureLabel(sp.spec.component)}</span>
                          </div>
                          <div class="tree-title">{sp.spec.title}</div>
                        </div>
                      </button>
                    {/each}
                  {/if}
                {/each}
              {/if}
            </div>
          {/each}

          {#if assuranceTree.direct_requirements && assuranceTree.direct_requirements.length > 0}
            <div class="tree-section-label">Story未紐付け要件 (REQ)</div>
            {#each assuranceTree.direct_requirements as rq (rq.req.key)}
              <button
                type="button"
                class="tree-row tree-lvl-1 {selectedItem?.key === rq.req.key ? 'selected' : ''}"
                onclick={() => selectItem(rq.req.key)}
              >
                <Icon name="target" size={12} class="ico-muted" />
                <div class="tree-text">
                  <div class="tree-key-line"><span class="item-key">{rq.req.key}</span></div>
                  <div class="tree-title">{rq.req.title}</div>
                </div>
              </button>
              {#each rq.specs as sp (`direct:${rq.req.key}:${sp.spec.key}`)}
                <button
                  type="button"
                  class="tree-row tree-lvl-2 {selectedItem?.key === sp.spec.key ? 'selected' : ''}"
                  onclick={() => selectItem(sp.spec.key)}
                >
                  <Icon name="file-code" size={12} class="ico-muted" />
                  <div class="tree-text">
                    <div class="tree-key-line"><span class="item-key">{sp.spec.key}</span></div>
                    <div class="tree-title">{sp.spec.title}</div>
                  </div>
                </button>
              {/each}
            {/each}
          {/if}

          {#if assuranceTree.unlinked_specs && assuranceTree.unlinked_specs.length > 0}
            <div class="tree-section-label">未紐付け仕様 (SPEC)</div>
            {#each assuranceTree.unlinked_specs as sp (sp.spec.key)}
              <button
                type="button"
                class="tree-row tree-lvl-1 {selectedItem?.key === sp.spec.key ? 'selected' : ''}"
                onclick={() => selectItem(sp.spec.key)}
              >
                <Icon name="alert-triangle" size={12} class="ico-warn" />
                <div class="tree-text">
                  <div class="tree-key-line"><span class="item-key">{sp.spec.key}</span></div>
                  <div class="tree-title">{sp.spec.title}</div>
                </div>
              </button>
            {/each}
          {/if}

          {#if adrItems.length > 0}
            <div class="tree-section-label">アーキテクチャ決定記録 (ADR · {adrItems.length})</div>
            {#each adrItems as adr (adr.key)}
              <button
                type="button"
                class="tree-row tree-lvl-1 {selectedItem?.key === adr.key ? 'selected' : ''}"
                onclick={() => selectItem(adr.key)}
              >
                <Icon name="scale" size={12} class="ico-muted" />
                <div class="tree-text">
                  <div class="tree-key-line">
                    <span class="item-key">{adr.key}</span>
                    <span class="item-comp">{featureLabel(adr.component)}</span>
                  </div>
                  <div class="tree-title">{adr.title}</div>
                </div>
              </button>
            {/each}
          {/if}

          {#if taskItems.length > 0}
            <div class="tree-section-label">タスク ({taskItems.length})</div>
            {#each taskItems as tk (tk.key)}
              <button
                type="button"
                class="tree-row tree-lvl-1 {selectedItem?.key === tk.key ? 'selected' : ''}"
                onclick={() => selectItem(tk.key)}
              >
                <Icon name="check-circle" size={12} class="ico-muted" />
                <div class="tree-text">
                  <div class="tree-key-line"><span class="item-key">{tk.key}</span></div>
                  <div class="tree-title">{tk.title}</div>
                </div>
              </button>
            {/each}
          {/if}
        </div>
      {:else}
        <div class="list-body">
          {#each items as it (it.key)}
            <button class="item-row {selectedItem?.key === it.key ? 'selected' : ''}" onclick={() => selectItem(it.key)}>
              <div class="item-row-top">
                <span class="item-key-wrap">
                  <Icon name={typeIcon(it.item_type)} size={13} class="ico-muted" />
                  <span class="item-key">{it.key}</span>
                </span>
                <span class="item-comp">{featureLabel(it.component)}</span>
              </div>
              <div class="item-title">{it.title}</div>
            </button>
          {/each}
        </div>
      {/if}
    </div>

    <div class="card detail-pane">
      {#if !selectedItem}
        <div class="empty-detail">
          <div class="empty-detail-inner">
            <h4 class="mt-0 mb-0">仕様・証跡・実装のワークスペース</h4>
            <p class="muted mt-0 mb-0">左のツリーからストーリー・要件・仕様を選ぶと、受け入れ条件・依存グラフ・影響範囲・実装ランナーを操作できます。</p>
            {#if assuranceTree}
              <div class="empty-stats">
                <span><strong>{assuranceTree.summary.total_stories}</strong> STORY</span>
                <span><strong>{assuranceTree.summary.total_reqs}</strong> REQ</span>
                <span><strong>{assuranceTree.summary.total_specs}</strong> SPEC</span>
              </div>
            {/if}
            <ol class="empty-steps">
              <li><strong>確認・編集</strong><span>仕様本文・受け入れ条件・記述ルールを検証する</span></li>
              <li><strong>影響範囲を確認</strong><span>依存グラフと変更影響範囲を事前に検査する</span></li>
              <li><strong>実装を進める</strong><span>手元の AI エージェントまたは GitHub Issue で実装する</span></li>
            </ol>
            <div class="empty-actions">
              {#if assuranceTree?.stories?.[0]}
                <button type="button" class="btn secondary small" onclick={() => selectItem(assuranceTree!.stories![0].story.key)}>
                  {assuranceTree.stories[0].story.key} を開く
                </button>
              {/if}
              <button type="button" class="btn ghost small" onclick={() => onCreateNew?.()}>
                <Icon name="plus" size={13} />
                新規作成
              </button>
            </div>
          </div>
        </div>
      {:else}
        <div class="item-row-top">
          <h3 class="mt-0 mb-0 detail-title">
            <Icon name={typeIcon(selectedItem.item_type)} size={17} class="ico-muted" />
            <span class="item-key">{selectedItem.key}</span>
            <span>{selectedItem.title}</span>
            {#if isDirty}
              <span class="badge warn" data-testid="unsaved-badge">未保存</span>
            {/if}
          </h3>
          <div class="row-actions" style="margin-top:0;">
            {#if editMode && selectedItem.item_type === 'spec'}
              <button class="btn ghost small" onclick={insertTemplateForEdit}>
                <Icon name="file-plus" size={13} />
                テンプレート挿入
              </button>
            {/if}
            {#if !editMode && onCreateIssue && (selectedItem.item_type === 'spec' || selectedItem.item_type === 'story' || selectedItem.item_type === 'req')}
              <button
                type="button"
                class="btn secondary small"
                data-testid="spec-create-issue-btn"
                disabled={!canManage}
                title={canManage ? 'この項目から GitHub Issue を起票します' : 'Issue の起票には管理者ログインが必要です'}
                onclick={() => selectedItem && onCreateIssue(selectedItem.key)}
              >
                <Icon name="git-branch" size={13} />
                Issue 起票
              </button>
            {/if}
            <button
              type="button"
              class="btn secondary small"
              onclick={toggleEditMode}
            >
              <Icon name={editMode ? 'eye' : 'pencil'} size={13} />
              {editMode ? 'プレビュー' : '編集'}
            </button>
            {#if !editMode}
              <button
                class="btn ghost small danger-ghost-btn"
                data-testid="spec-delete-btn"
                disabled={!canManage}
                title={canManage ? 'このアイテムを削除します' : 'アイテムの削除には管理者ログインが必要です'}
                onclick={deleteSelected}
              >
                <Icon name="trash" size={13} />
                削除
              </button>
            {/if}
          </div>
        </div>
        <div class="detail-meta-strip" data-testid="detail-meta-strip">
          <SpecMetaStrip
            itemType={selectedItem.item_type}
            status={selectedItem.status}
            component={selectedItem.component}
            reqKey={selectedParentReqKey}
            verdict={selectedSpecAssurance?.assurance_status}
            prNumber={selectedSpecAssurance?.latest_pr_check?.pr_number}
            showExecutionEnv={selectedItem.item_type === 'spec' && !!selectedSpecAssurance}
            onSelectReq={selectItem}
          />
        </div>

        <div class="detail-subtabs" role="tablist" aria-label="仕様詳細サブタブ" data-testid="spec-detail-subtabs">
          <button
            type="button"
            role="tab"
            aria-selected={detailSubTab === 'content'}
            class="detail-subtab {detailSubTab === 'content' ? 'active' : ''}"
            data-testid="spec-subtab-content"
            onclick={() => selectDetailSubTab('content')}
          >
            <Icon name="file-code" size={13} />
            仕様本文・受入条件
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={detailSubTab === 'dag'}
            class="detail-subtab {detailSubTab === 'dag' ? 'active' : ''}"
            data-testid="spec-subtab-dag"
            onclick={() => selectDetailSubTab('dag')}
          >
            <Icon name="git-branch" size={13} />
            依存グラフ ({selectedLinks.length})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={detailSubTab === 'impact'}
            class="detail-subtab {detailSubTab === 'impact' ? 'active' : ''}"
            data-testid="spec-subtab-impact"
            onclick={() => selectDetailSubTab('impact')}
          >
            <Icon name="network" size={13} />
            影響範囲
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={detailSubTab === 'history'}
            class="detail-subtab {detailSubTab === 'history' ? 'active' : ''}"
            data-testid="spec-subtab-history"
            onclick={() => selectDetailSubTab('history')}
          >
            <Icon name="clock" size={13} />
            変更履歴
          </button>
        </div>

        {#if detailSubTab === 'dag'}
          <DagGraph current={selectedItem} links={selectedLinks} onSelectKey={selectItem} onDeleteLink={deleteLink} {deletingLinkId} />
        {:else if detailSubTab === 'history'}
          <RevisionHistoryPanel
            itemKey={selectedItem.key}
            {revisions}
            loading={revisionsLoading}
            rollingBack={rollingBackRevision}
            hasUnsavedChanges={isDirty}
            onClose={() => selectDetailSubTab('content')}
            onRollback={rollbackRevision}
          />
        {:else if detailSubTab === 'impact'}
          <ImpactAnalysisPanel
            impact={impactData}
            loading={impactLoading}
            onClose={() => selectDetailSubTab('content')}
            onRefresh={() => selectedItem && loadImpact(selectedItem.key)}
            onSelectKey={selectItem}
          />
        {:else}
          {#if editMode}
          <div class="edit-meta-grid">
            <label class="edit-field-group edit-title-span">
              <span class="edit-field-label">タイトル</span>
              <input type="text" bind:value={editTitle} placeholder="タイトル" aria-label="タイトル" />
            </label>
            <label class="edit-field-group">
              <span class="edit-field-label">機能領域</span>
              <DarkSelect
                size="sm"
                bind:value={editComponent}
                ariaLabel="機能領域"
                options={[
                  { value: '', label: '機能領域を選択' },
                  ...FEATURE_CATALOG.map((fc) => ({ value: fc.id, label: fc.label })),
                  ...(editComponent && !FEATURE_CATALOG.some((fc) => fc.id === editComponent)
                    ? [{ value: editComponent, label: featureLabel(editComponent) }]
                    : []),
                ]}
              />
            </label>
            <label class="edit-field-group">
              <span class="edit-field-label">ステータス</span>
              <DarkSelect
                size="sm"
                bind:value={editStatus}
                ariaLabel="状態"
                options={Object.entries(STATUS_JA).map(([val, lbl]) => ({ value: val, label: lbl }))}
              />
            </label>
          </div>
          <div class="md-split mt-8">
            <textarea bind:value={editBody} oninput={scheduleEditLint} style="min-height:220px;"></textarea>
            {#if selectedItem.item_type === 'spec' && liveLintPreview}
              <div class="lint-pane">
                <EarsCardList lint={liveLintPreview} compact={true} />
              </div>
            {:else}
              <div class="md-rendered">{@html renderMarkdown(editBody)}</div>
            {/if}
          </div>
          <div class="row-actions">
            <input
              type="text"
              bind:value={editChangeNote}
              placeholder="変更メモ（例: 受け入れ条件を追記）"
              aria-label="変更メモ"
              style="flex:1; min-width:200px;"
              data-testid="edit-change-note-input"
            />
            <button class="btn" onclick={saveEdit}>
              <Icon name="check-circle" size={14} />
              変更を保存（リビジョン記録）
            </button>
          </div>
          {:else if selectedItem.item_type === 'spec' && selectedEARS}
            <EarsCardList lint={selectedEARS} acCoverage={selectedACCoverage ?? selectedSpecAssurance?.ac_coverage} />
            <EvidencePanel implementations={selectedImpls} tests={selectedTests} />
          {:else}
            <div class="md-rendered">{@html renderMarkdown(selectedItem.body_md)}</div>
          {/if}

          {#if selectedItem.item_type === 'spec' && !editMode}
          <div class="impl-actions-section">
            <div class="impl-actions-head">
              <strong>この仕様をもとに実装を進める</strong>
              <span class="muted impl-actions-help">
                手元のPCで直接実装するか、GitHub Issue を起票して AI エージェントへ実装を依頼できます。
              </span>
            </div>
            <div class="row-actions" style="margin-top:6px;">
              <button
                type="button"
                class="btn"
                data-testid="runner-start-local-btn"
                disabled={!canManage || runnerRunning}
                onclick={() => startRunner('local')}
                title={canManage
                  ? 'このPC上のAIエージェントで実装ブランチ作成・コード生成・テスト実行まで行います'
                  : '自動実装ランナーの実行には管理者ログインが必要です'}
              >
                <Icon name="terminal" size={14} />
                このマシンで自動実装
              </button>
              <button
                type="button"
                class="btn secondary"
                data-testid="runner-start-github-btn"
                disabled={!canManage || runnerRunning}
                onclick={() => startRunner('github')}
                title={canManage
                  ? 'GitHub に Issue を起票し、Copilot Coding Agent 等へ実装を割り当てます'
                  : '自動実装ランナーの実行には管理者ログインが必要です'}
              >
                <Icon name="git-pull-request" size={14} />
                GitHub Issue を起票して実装依頼
              </button>
              <button
                type="button"
                class="btn ghost"
                onclick={loadPromptPreview}
                title="AI に渡す実装指示プロンプトの全文を確認・コピーします"
                data-testid="prompt-preview-btn"
              >
                <Icon name="code" size={14} />
                実装プロンプトを確認
              </button>
              {#if !canManage && onRequestAdminLogin}
                <button
                  type="button"
                  class="btn ghost small"
                  data-testid="specs-admin-login-btn"
                  onclick={onRequestAdminLogin}
                  title="削除や実装ランナーを実行するには管理者ログインが必要です"
                >
                  <Icon name="shield-check" size={13} class="ico-muted" />
                  管理者ログイン
                </button>
              {/if}
            </div>
            {#if runnerRunning && runnerStreamLines.length > 0}
              <div class="runner-stream-box" data-testid="runner-stream-box">
                <div class="runner-stream-head">
                  <Icon name="loader" size={12} class="spin" />
                  <span>実装ジョブ実行ログ（リアルタイム）</span>
                </div>
                {#each runnerStreamLines as line, idx (idx)}
                  <div class="runner-stream-line">{line}</div>
                {/each}
              </div>
            {/if}
          </div>
          {/if}
        {/if}

        {#if promptPreview}
          <div class="prompt-preview-card" data-testid="prompt-preview-box">
            <div class="prompt-preview-head">
              <h4 class="mt-0 mb-0">生成された実装プロンプト</h4>
              <div class="prompt-preview-actions">
                <button
                  type="button"
                  class="btn ghost small"
                  onclick={() => {
                    navigator.clipboard?.writeText(promptPreview);
                    onNotify('実装プロンプトをコピーしました', 'success');
                  }}
                >
                  <Icon name="file-code" size={12} />
                  コピー
                </button>
                <button type="button" class="btn ghost small" onclick={() => (promptPreview = '')}>
                  <Icon name="x" size={12} />
                  閉じる
                </button>
              </div>
            </div>
            <pre class="log-view prompt-preview-pre">{promptPreview}</pre>
          </div>
        {/if}
      {/if}
    </div>
  </div>

  <!-- Collapsible bottom drawer for implementation job history (SPEC-017): hidden when 0 jobs -->
  {#if jobs.length > 0}
  <div class="jobs-drawer" class:expanded={jobsExpanded}>
    <button
      type="button"
      class="jobs-drawer-toggle"
      aria-expanded={jobsExpanded}
      onclick={() => (jobsExpanded = !jobsExpanded)}
    >
      <span class="jobs-drawer-title">
        <Icon name={jobsExpanded ? 'chevron-down' : 'chevron-right'} size={14} class="ico-muted" />
        <Icon name="terminal" size={14} class="ico-muted" />
        実装ジョブ履歴
        <span class="badge neutral">{jobs.length}</span>
      </span>
      <span class="muted jobs-drawer-hint">{jobsExpanded ? '折りたたむ' : '展開'}</span>
    </button>
    {#if jobsExpanded}
      <div class="jobs-table-wrap">
        <table>
          <thead>
            <tr>
              <th>仕様</th>
              <th>方式</th>
              <th>ステータス</th>
              <th>ブランチ / リンク</th>
              <th>実行者</th>
              <th>詳細</th>
            </tr>
          </thead>
          <tbody>
            {#if jobs.length === 0}
              <tr><td colspan="6" class="muted">まだ実行履歴はありません。</td></tr>
            {:else}
              {#each jobs as j (j.id)}
                <tr>
                  <td><code>{j.item_key}</code></td>
                  <td>{jobModeJa(j.mode)}</td>
                  <td>
                    <span class="badge {j.status === 'succeeded' ? 'ok' : j.status === 'failed' ? 'ng' : 'warn'}">{jobStatusJa(j.status)}</span>
                  </td>
                  <td>
                    {#if j.pr_url}
                      <a href={j.pr_url} target="_blank" rel="noreferrer">PR</a>
                    {:else if j.issue_url}
                      <a href={j.issue_url} target="_blank" rel="noreferrer">Issue</a>
                    {:else}
                      {j.branch_name || '-'}
                    {/if}
                  </td>
                  <td>{j.started_by}</td>
                  <td>
                    <button class="btn ghost small" onclick={() => onOpenLog(`${j.item_key} 実装ジョブログ`, j.log_text)}>
                      <Icon name="terminal" size={12} />
                      ログ
                    </button>
                    {#if j.status === 'queued' || j.status === 'running'}
                      <button
                        type="button"
                        class="btn ghost small"
                        data-testid="runner-cancel-btn"
                        disabled={!canManage}
                        title={canManage ? '実行中の実装ジョブを停止します' : 'ジョブの停止には管理者ログインが必要です'}
                        onclick={() => cancelRunnerJob(j.id)}
                      >
                        停止
                      </button>
                    {/if}
                  </td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
  {/if}
</div>

<SpecsExportModal
  open={exportModalOpen}
  onClose={() => (exportModalOpen = false)}
  {onNotify}
  onSynced={() => {
    loadItems();
    loadTree();
  }}
/>

<style>
  .specs-header-actions {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .specs-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    width: 100%;
    overflow: hidden;
  }
  .specs-header {
    margin-bottom: 12px;
    padding-bottom: 8px;
    flex-shrink: 0;
  }
  .filter-bar {
    display: grid;
    grid-template-columns: minmax(150px, 1.8fr) repeat(3, minmax(0, 1fr)) auto;
    gap: 8px;
    align-items: center;
    background: transparent;
    border: none;
    border-bottom: 1px solid var(--border);
    border-radius: 0;
    padding: 0 0 10px 0;
    margin-bottom: 12px;
    flex-shrink: 0;
    min-width: 0;
  }
  .filter-bar > * {
    min-width: 0;
  }
  @media (max-width: 1120px) {
    .filter-bar {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .filter-bar .search-wrap {
      grid-column: 1 / -1;
    }
  }
  .split-layout {
    display: grid;
    grid-template-columns: minmax(240px, 300px) minmax(0, 1fr);
    gap: 12px;
    align-items: stretch;
    flex: 1;
    min-height: 0;
    min-width: 0;
    overflow: hidden;
  }
  .list-pane {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
    height: 100%;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .list-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 14px;
    border-bottom: 1px solid var(--border);
    font-size: var(--text-sm);
    font-weight: 700;
    flex-shrink: 0;
  }
  .list-body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }
  .detail-pane {
    height: 100%;
    min-height: 0;
    min-width: 0;
    margin-bottom: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
  }
  .empty-pad {
    padding: 14px;
    margin: 0;
  }
  .item-row {
    width: 100%;
    text-align: left;
    background: transparent;
    border: none;
    border-bottom: 1px solid var(--border);
    padding: 10px 14px;
    cursor: pointer;
    color: var(--text);
    transition: background-color 140ms var(--ease-out);
  }
  .item-row:last-child {
    border-bottom: none;
  }
  .item-row:hover {
    background: rgba(238, 240, 245, 0.04);
  }
  .item-row.selected {
    background: var(--panel-2);
    box-shadow: inset 3px 0 0 var(--amber);
  }
  .item-row-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .item-key-wrap {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .item-key {
    font-weight: 700;
    color: var(--text);
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
  .item-comp {
    font-family: var(--sans);
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .item-title {
    margin-top: 4px;
    font-size: var(--text-sm);
    font-weight: 500;
    color: var(--text-sec);
  }
  .detail-title {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .empty-detail {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 1;
    padding: 36px 24px;
  }
  .empty-detail-inner {
    display: flex;
    flex-direction: column;
    gap: 14px;
    max-width: 480px;
    width: 100%;
  }
  .empty-detail-inner h4 {
    font-size: var(--text-md);
    color: var(--text);
  }
  .empty-detail-inner p {
    font-size: var(--text-sm);
    line-height: 1.6;
  }
  .empty-stats {
    display: flex;
    gap: 16px;
    padding: 10px 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .empty-stats strong {
    font-size: var(--text-base);
    color: var(--text);
    margin-right: 4px;
  }
  .empty-steps {
    margin: 0;
    padding-left: 20px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    font-size: var(--text-sm);
  }
  .empty-steps li {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .empty-steps li span {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .empty-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .edit-meta-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px 10px;
    margin-bottom: 8px;
  }
  .edit-title-span {
    grid-column: 1 / -1;
  }
  .danger-ghost-btn {
    color: var(--red);
    margin-left: 4px;
  }
  .danger-ghost-btn:hover:not(:disabled) {
    background: rgba(242, 114, 114, 0.12);
    color: var(--red);
  }
  .edit-field-group {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .edit-field-label {
    font-size: var(--text-xs);
    font-weight: 500;
    color: var(--muted);
  }
  .md-split {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .lint-pane {
    max-height: 320px;
    overflow-y: auto;
  }
  .jobs-drawer {
    flex-shrink: 0;
    margin-top: 10px;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
  }
  .jobs-drawer-toggle {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 12px;
    background: transparent;
    border: none;
    color: var(--text);
    cursor: pointer;
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .jobs-drawer-toggle:hover {
    background: rgba(255, 255, 255, 0.03);
  }
  .jobs-drawer-title {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .jobs-drawer-hint {
    font-size: var(--text-xs);
    font-weight: 400;
  }
  .jobs-table-wrap {
    border-top: 1px solid var(--border);
    max-height: 200px;
    overflow: auto;
    padding: 4px 12px 10px;
  }
  @media (max-width: 860px) {
    .specs-shell {
      overflow: visible;
      flex: none;
    }
    .split-layout {
      grid-template-columns: 1fr;
      overflow: visible;
      flex: none;
    }
    .list-pane {
      height: auto;
      max-height: 42vh;
    }
    .detail-pane {
      height: auto;
      overflow: visible;
    }
  }
  .list-head-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .list-view-toggle {
    display: inline-flex;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 5px;
    padding: 1px;
    gap: 1px;
  }
  .lv-btn {
    background: transparent;
    border: none;
    color: var(--muted);
    font-size: var(--text-xs);
    font-weight: 600;
    padding: 2px 7px;
    border-radius: 4px;
    cursor: pointer;
  }
  .lv-btn.active {
    background: var(--panel-2);
    color: var(--text);
  }
  .lv-btn:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
  .tree-body {
    padding: 4px 0;
  }
  .tree-group {
    border-bottom: 1px solid var(--border);
    padding-bottom: 4px;
    margin-bottom: 4px;
  }
  .tree-group:last-child {
    border-bottom: none;
  }
  .tree-row {
    width: 100%;
    display: flex;
    align-items: flex-start;
    gap: 6px;
    text-align: left;
    background: transparent;
    border: none;
    color: var(--text);
    cursor: pointer;
    padding: 8px 10px;
    transition: background-color 140ms var(--ease-out);
  }
  .tree-row:hover {
    background: rgba(238, 240, 245, 0.04);
  }
  .tree-row.selected {
    background: var(--panel-2);
    box-shadow: inset 3px 0 0 var(--amber);
  }
  .tree-lvl-0 {
    padding-left: 8px;
  }
  .tree-lvl-1 {
    padding-left: 16px;
    margin-left: 12px;
    border-left: 1px solid var(--border);
  }
  .tree-lvl-2 {
    padding-left: 14px;
    margin-left: 28px;
    border-left: 1px solid var(--border);
  }
  .tree-chev {
    background: transparent;
    border: none;
    color: var(--muted);
    padding: 1px;
    margin-top: 1px;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
  .tree-chev:hover {
    color: var(--text);
  }
  .tree-text {
    flex: 1;
    min-width: 0;
  }
  .tree-key-line {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }
  .tree-title {
    margin-top: 2px;
    font-size: var(--text-xs);
    line-height: 1.4;
    color: var(--text-sec);
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .tree-section-label {
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--muted);
    padding: 8px 12px 4px;
    border-top: 1px solid var(--border);
    margin-top: 4px;
  }
  .impl-actions-section {
    border-top: 1px solid var(--border);
    padding-top: 12px;
    margin-top: 14px;
    flex-shrink: 0;
  }
  .impl-actions-head {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: var(--text-sm);
  }
  .impl-actions-help {
    font-size: var(--text-xs);
  }
  .prompt-preview-card {
    margin-top: 12px;
    padding: 10px 12px;
    border: 1px solid var(--border-strong);
    border-radius: 7px;
    background: var(--bg);
    flex-shrink: 0;
  }
  .prompt-preview-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 8px;
  }
  .prompt-preview-actions {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .detail-subtabs {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-wrap: wrap;
    padding: 3px;
    margin-bottom: 10px;
    border-radius: 7px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .detail-subtab {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 5px 10px;
    border: none;
    border-radius: 5px;
    background: transparent;
    color: var(--muted);
    font-size: var(--text-xs);
    font-weight: 600;
    cursor: pointer;
  }
  .detail-subtab:hover {
    color: var(--text);
  }
  .detail-subtab.active {
    background: var(--panel-2);
    color: var(--text);
    box-shadow: inset 0 0 0 1px var(--border-strong);
  }
  .detail-meta-strip {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    margin: 8px 0 12px;
  }
  .prompt-preview-pre {
    min-height: 220px;
    max-height: 420px;
    overflow-y: auto;
    white-space: pre-wrap;
    word-break: break-word;
    margin: 0;
  }

  .runner-stream-box {
    margin-top: 8px;
    padding: 8px 10px;
    border-radius: var(--r-sm);
    background: var(--bg);
    border: 1px solid rgba(245, 158, 11, 0.4);
    font-family: var(--mono);
    font-size: var(--text-xs);
    color: var(--muted);
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .runner-stream-head {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--text);
    font-family: var(--sans);
    font-size: var(--text-xs);
    font-weight: 600;
    margin-bottom: 2px;
  }
  .runner-stream-line {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
