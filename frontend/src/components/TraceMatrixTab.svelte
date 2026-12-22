<script lang="ts">
  // @relation(SPEC-015)
  // @relation(SPEC-017)
  import { apiFetch, type AssuranceReport, type SpecAssurance, type TraceMatrixRow } from '../lib/api';
  import {
    ciStatusJa,
    featureLabel,
    structuralStatusJa,
    verdictClass,
    verdictIcon,
    verdictJa,
  } from '../lib/features';
  import { focusTrap } from '../lib/focusTrap';
  import { GLOSSARY } from '../lib/glossary';
  import type { NotifyFn } from '../lib/toast';
  import DarkSelect from './DarkSelect.svelte';
  import EvidencePanel from './EvidencePanel.svelte';
  import SpecMetaStrip from './SpecMetaStrip.svelte';
  import {
    INITIAL_MATRIX_FILTER,
    extractFeatureOptions,
    extractReqOptions,
    filterMatrixRows,
    hasActiveMatrixFilter,
    parseMatrixDetails,
    resolveRowCIStatus,
    resolveRowVerdict,
    type MatrixCIFilter,
    type MatrixDriftFilter,
    type MatrixPRFilter,
    type MatrixVerdictFilter,
  } from '../lib/matrixFilter';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    initialItem?: string;
    initialComponent?: string;
    onRouteChange?: (patch: { item?: string; component?: string }, replace?: boolean) => void;
    onNotify: NotifyFn;
    onOpenSpec?: (key: string) => void;
    githubConfigured?: boolean;
    onOpenGitHubSetup?: () => void;
    onEnableGitHubMock?: () => void;
    canManage?: boolean;
    onRequestAdminLogin?: () => void;
    onDrawerOpenChange?: (open: boolean) => void;
  }
  let {
    initialItem = '',
    initialComponent = '',
    onRouteChange,
    onNotify,
    onOpenSpec,
    githubConfigured = false,
    onOpenGitHubSetup,
    onEnableGitHubMock,
    canManage = false,
    onRequestAdminLogin,
    onDrawerOpenChange,
  }: Props = $props();

  let rows = $state<TraceMatrixRow[]>([]);
  let specAssuranceMap = $state<Record<string, SpecAssurance>>({});
  let selectedSpecKey = $state('');
  let selectedRow = $derived<TraceMatrixRow | null>(
    selectedSpecKey ? (rows.find((r) => r.spec_key === selectedSpecKey) ?? null) : null,
  );

  function openRowDrawer(row: TraceMatrixRow) {
    if (selectedSpecKey === row.spec_key) return;
    selectedSpecKey = row.spec_key;
    onRouteChange?.({ item: row.spec_key, component: componentFilter });
  }

  function closeRowDrawer() {
    if (!selectedSpecKey) return;
    selectedSpecKey = '';
    onRouteChange?.({ item: '', component: componentFilter });
  }

  // @relation(SPEC-020) Draggable column widths with localStorage persistence
  type MatrixColKey = 'spec' | 'req' | 'feature' | 'pr' | 'structural' | 'behavioral' | 'semantic' | 'overall';
  const DEFAULT_COL_WIDTHS: Record<MatrixColKey, number> = {
    spec: 196,
    req: 82,
    feature: 124,
    pr: 68,
    structural: 96,
    behavioral: 92,
    semantic: 88,
    overall: 194,
  };
  const COL_STORAGE_KEY = 'demiurge.matrixColWidths.v3';

  function loadColWidths(): Record<MatrixColKey, number> {
    try {
      const raw = localStorage.getItem(COL_STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        return { ...DEFAULT_COL_WIDTHS, ...parsed };
      }
    } catch {
      // ignore storage errors
    }
    return { ...DEFAULT_COL_WIDTHS };
  }

  let colWidths = $state<Record<MatrixColKey, number>>(loadColWidths());
  let tableScrollEl = $state<HTMLDivElement | null>(null);
  let autoExpandedSpecCol = false;
  $effect(() => {
    const el = tableScrollEl;
    if (!el || autoExpandedSpecCol) return;
    let hasSaved = false;
    try {
      hasSaved = !!localStorage.getItem(COL_STORAGE_KEY);
    } catch {
      hasSaved = false;
    }
    if (hasSaved) {
      autoExpandedSpecCol = true;
      return;
    }
    const baseTotal =
      colWidths.spec +
      colWidths.req +
      colWidths.feature +
      colWidths.pr +
      colWidths.structural +
      colWidths.behavioral +
      colWidths.semantic +
      colWidths.overall;
    const avail = el.clientWidth;
    if (avail > baseTotal + 24) {
      autoExpandedSpecCol = true;
      colWidths = { ...colWidths, spec: colWidths.spec + (avail - baseTotal - 2) };
    }
  });

  function resolveDisplayVerdict(
    row: TraceMatrixRow,
    ci: string,
    rawVerdict: string,
  ): string {
    if (
      rawVerdict === 'consistent' &&
      row.latest_check?.checked_sha === 'local' &&
      ci === 'unknown'
    ) {
      return 'static_ok';
    }
    return rawVerdict;
  }
  let resizingCol = $state<MatrixColKey | null>(null);
  let resizeStartX = 0;
  let resizeStartW = 0;

  function startColResize(col: MatrixColKey, e: PointerEvent) {
    e.preventDefault();
    e.stopPropagation();
    resizingCol = col;
    resizeStartX = e.clientX;
    resizeStartW = colWidths[col];
    const target = e.currentTarget as HTMLElement | null;
    target?.setPointerCapture?.(e.pointerId);
    const onMove = (ev: PointerEvent) => {
      const next = Math.max(80, Math.min(720, Math.round(resizeStartW + (ev.clientX - resizeStartX))));
      colWidths = { ...colWidths, [col]: next };
    };
    const onUp = () => {
      resizingCol = null;
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      try {
        localStorage.setItem(COL_STORAGE_KEY, JSON.stringify(colWidths));
      } catch {
        // ignore storage errors
      }
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  }


  // Multi-condition filter state (SPEC-015)
  let keyword = $state(INITIAL_MATRIX_FILTER.keyword);
  let reqKeyFilter = $state(INITIAL_MATRIX_FILTER.reqKey);
  let componentFilter = $state('');
  let verdictFilter = $state<MatrixVerdictFilter>(INITIAL_MATRIX_FILTER.verdict);
  let ciFilter = $state<MatrixCIFilter>(INITIAL_MATRIX_FILTER.ciStatus);
  let prFilter = $state<MatrixPRFilter>(INITIAL_MATRIX_FILTER.prFilter);
  let driftFilter = $state<MatrixDriftFilter>(INITIAL_MATRIX_FILTER.driftFilter ?? '');
  let mobileFiltersOpen = $state(false);
  let showAdvancedFilters = $state(false);
  let advancedFilterCount = $derived(
    [reqKeyFilter, ciFilter, prFilter, driftFilter].filter(Boolean).length,
  );
  let activeFilterCount = $derived(
    [keyword.trim(), reqKeyFilter, componentFilter, verdictFilter, ciFilter, prFilter, driftFilter].filter(Boolean).length,
  );

  $effect(() => {
    const incomingItem = initialItem || '';
    if (selectedSpecKey !== incomingItem) {
      selectedSpecKey = incomingItem;
    }
    const incomingComp = initialComponent || '';
    if (componentFilter !== incomingComp) {
      componentFilter = incomingComp;
    }
  });

  $effect(() => {
    onDrawerOpenChange?.(Boolean(selectedRow));
    return () => onDrawerOpenChange?.(false);
  });

  $effect(() => {
    void githubConfigured;
    loadMatrix();
  });

  export async function loadMatrix() {
    try {
      const [matrixData, assuranceData] = await Promise.all([
        apiFetch<TraceMatrixRow[]>('/api/matrix'),
        apiFetch<AssuranceReport>('/api/assurance').catch(() => null),
      ]);
      rows = matrixData;
      if (assuranceData) {
        const nextMap: Record<string, SpecAssurance> = {};
        for (const st of assuranceData.stories || []) {
          for (const rq of st.requirements || []) {
            for (const sp of rq.specs || []) nextMap[sp.spec.key] = sp;
          }
        }
        for (const rq of assuranceData.direct_requirements || []) {
          for (const sp of rq.specs || []) nextMap[sp.spec.key] = sp;
        }
        for (const sp of assuranceData.unlinked_specs || []) nextMap[sp.spec.key] = sp;
        specAssuranceMap = nextMap;
      }
    } catch (e) {
      onNotify('マトリクス取得失敗: ' + (e as Error).message, 'error');
    }
  }

  function resetFilters() {
    keyword = '';
    reqKeyFilter = '';
    componentFilter = '';
    if (initialComponent) {
      onRouteChange?.({ item: selectedSpecKey, component: '' });
    }
    verdictFilter = '';
    ciFilter = '';
    prFilter = '';
    driftFilter = '';
  }

  let reqOptions = $derived(extractReqOptions(rows));
  let featureOptions = $derived(extractFeatureOptions(rows));
  let activeFilter = $derived(
    hasActiveMatrixFilter({
      keyword,
      reqKey: reqKeyFilter,
      component: componentFilter,
      verdict: verdictFilter,
      ciStatus: ciFilter,
      prFilter,
      driftFilter,
    }),
  );
  let filteredRows = $derived(
    filterMatrixRows(rows, {
      keyword,
      reqKey: reqKeyFilter,
      component: componentFilter,
      verdict: verdictFilter,
      ciStatus: ciFilter,
      prFilter,
      driftFilter,
    }),
  );

  let drawerDetails = $derived(selectedRow ? parseMatrixDetails(selectedRow) : {});
  let drawerVerdict = $derived(selectedRow ? resolveRowVerdict(selectedRow) : 'unverified');
  let drawerCI = $derived(selectedRow ? resolveRowCIStatus(selectedRow) : 'unknown');
  let drawerAssurance = $derived(selectedRow ? specAssuranceMap[selectedRow.spec_key] || null : null);

</script>

<div class="matrix-shell">
<div class="header matrix-header">
  <div class="matrix-header-left">
    <h2>
      <Icon name="git-branch" size={20} class="ico-muted" />
      {GLOSSARY.navMatrix.label}
      <HelpTooltip text={GLOSSARY.navMatrix.help} label="関連マトリクスの説明" align="left" />
    </h2>
    <span class="badge neutral count-badge" data-testid="matrix-count-badge">
      表示 {filteredRows.length} / {rows.length} 件
    </span>
  </div>
  <button class="btn secondary small" onclick={loadMatrix}>
    <Icon name="refresh" size={14} />
    更新
  </button>
</div>

<!-- Multi-condition filter bar (SPEC-015) -->
<div class="card matrix-filter-bar" role="region" aria-label="関連マトリクス絞り込み">
  <div class="matrix-filter-meta">
    <button
      type="button"
      class="btn secondary small filter-collapse-btn"
      data-testid="matrix-filter-toggle-btn"
      aria-expanded={mobileFiltersOpen}
      onclick={() => (mobileFiltersOpen = !mobileFiltersOpen)}
    >
      <Icon name="sliders" size={13} />
      フィルタ{activeFilterCount > 0 ? ` (${activeFilterCount})` : ''}
    </button>
  </div>
  <div class="matrix-filter-grid" class:mobile-open={mobileFiltersOpen}>
    <div class="matrix-primary-filters">
      <div class="search-wrap">
        <Icon name="search" size={14} class="search-ico" />
        <input
          type="text"
          bind:value={keyword}
          placeholder="キーワード検索 (SPEC / REQ / タイトル / 機能領域)"
          aria-label="キーワード検索"
        />
      </div>
      <DarkSelect
        bind:value={componentFilter}
        onchange={(v) => onRouteChange?.({ item: selectedSpecKey, component: v })}
        ariaLabel="機能領域絞り込み"
        testId="matrix-feature-filter"
        options={[
          { value: '', label: 'すべての機能領域' },
          ...featureOptions.map((opt) => ({ value: opt.id, label: opt.label })),
        ]}
      />
      <DarkSelect
        bind:value={verdictFilter}
        ariaLabel="総合判定フィルタ"
        options={[
          { value: '', label: 'すべての総合判定' },
          { value: 'consistent', label: '整合済 / 静的OK' },
          { value: 'warning', label: '要確認' },
          { value: 'inconsistent', label: '不整合' },
          { value: 'unverified', label: '未検証' },
        ]}
      />
      <button
        type="button"
        class="btn {showAdvancedFilters || advancedFilterCount > 0 ? 'secondary' : 'ghost'} small adv-filter-btn"
        data-testid="matrix-advanced-filter-btn"
        aria-expanded={showAdvancedFilters || advancedFilterCount > 0}
        onclick={() => (showAdvancedFilters = !showAdvancedFilters)}
      >
        <Icon name="sliders" size={13} />
        詳細フィルタ{advancedFilterCount > 0 ? ` (${advancedFilterCount})` : ''}
      </button>
      <button
        type="button"
        class="btn ghost small"
        onclick={resetFilters}
        disabled={!activeFilter}
      >
        <Icon name="rotate-ccw" size={13} />
        条件リセット
      </button>
    </div>
    {#if showAdvancedFilters || advancedFilterCount > 0 || mobileFiltersOpen}
      <div class="matrix-secondary-filters">
        <DarkSelect
          bind:value={reqKeyFilter}
          ariaLabel="要件絞り込み"
          options={[
            { value: '', label: 'すべての要件 (REQ)' },
            ...reqOptions.map((opt) => ({
              value: opt.key,
              label: `${opt.key}${opt.title ? ` — ${opt.title}` : ''}`,
            })),
            { value: '__unlinked__', label: 'REQ 未接続' },
          ]}
        />
        <DarkSelect
          bind:value={ciFilter}
          ariaLabel="テスト検証ステータスフィルタ"
          options={[
            { value: '', label: 'すべてのテスト検証' },
            { value: 'success', label: 'PASS' },
            { value: 'failure', label: 'FAIL' },
            { value: 'pending', label: '実行中' },
            { value: 'unknown', label: '未実行' },
          ]}
        />
        <DarkSelect
          bind:value={prFilter}
          ariaLabel="PR有無フィルタ"
          options={[
            { value: '', label: 'PR: すべて' },
            { value: 'has_pr', label: 'PR あり' },
            { value: 'local_only', label: 'ローカルのみ' },
          ]}
        />
        <DarkSelect
          bind:value={driftFilter}
          ariaLabel="仕様ドリフトフィルタ"
          testId="matrix-drift-filter"
          options={[
            { value: '', label: 'ドリフト: すべて' },
            { value: 'warning', label: 'ドリフト疑いのみ' },
            { value: 'ok', label: 'ドリフトなし' },
          ]}
        />
      </div>
    {/if}
  </div>
</div>

{#if !githubConfigured && onOpenGitHubSetup}
  <div class="gh-local-notice" role="status">
    <span class="gh-local-notice-text">
      <Icon name="git-branch" size={14} class="ico-muted" />
      GitHub 未連携のためローカル検証結果のみ表示しています。PR / CI 結果を紐づけるには設定を行ってください。
    </span>
    <div style="display:flex;align-items:center;gap:6px;flex-shrink:0;">
      {#if onEnableGitHubMock}
        <button
          type="button"
          class="btn secondary small"
          data-testid="matrix-enable-github-mock-btn"
          disabled={!canManage}
          title={canManage ? 'GitHub モックモードを有効にして PR/AI 照合を試します' : 'モックモードの切替には管理者ログインが必要です'}
          onclick={onEnableGitHubMock}
        >
          <Icon name="flask" size={13} />
          モックで PR/AI 照合を試す
        </button>
      {/if}
      {#if !canManage && onRequestAdminLogin}
        <button
          type="button"
          class="btn ghost small"
          data-testid="matrix-admin-login-btn"
          onclick={onRequestAdminLogin}
        >
          <Icon name="shield-check" size={13} class="ico-muted" />
          管理者ログイン
        </button>
      {/if}
      <button type="button" class="btn ghost small" onclick={onOpenGitHubSetup}>
        <Icon name="sliders" size={13} />
        {GLOSSARY.githubSetup.label}
      </button>
    </div>
  </div>
{/if}

<!-- Desktop / Mid-width Table with horizontal scroll + sticky key column -->
<div class="card table-card desktop-table-card">
  <div class="table-scroll" bind:this={tableScrollEl}>
    <table class="matrix-table" style="width: {colWidths.spec + colWidths.req + colWidths.feature + colWidths.pr + colWidths.structural + colWidths.behavioral + colWidths.semantic + colWidths.overall}px">
      <colgroup>
        <col style="width: {colWidths.spec}px" />
        <col style="width: {colWidths.req}px" />
        <col style="width: {colWidths.feature}px" />
        <col style="width: {colWidths.pr}px" />
        <col style="width: {colWidths.structural}px" />
        <col style="width: {colWidths.behavioral}px" />
        <col style="width: {colWidths.semantic}px" />
        <col style="width: {colWidths.overall}px" />
      </colgroup>
      <thead>
        <tr>
          <th class="sticky-col resizable-th">
            仕様 (SPEC)
            <span
              class="col-resizer"
              class:active={resizingCol === 'spec'}
              data-testid="col-resizer-spec"
              role="separator"
              aria-orientation="vertical"
              aria-label="仕様列の幅を調整"
              onpointerdown={(e) => startColResize('spec', e)}
            ></span>
          </th>
          <th class="resizable-th">
            要件 (REQ)
            <span class="col-resizer" class:active={resizingCol === 'req'} role="separator" aria-orientation="vertical" onpointerdown={(e) => startColResize('req', e)}></span>
          </th>
          <th class="resizable-th">
            機能領域
            <span class="col-resizer" class:active={resizingCol === 'feature'} role="separator" aria-orientation="vertical" onpointerdown={(e) => startColResize('feature', e)}></span>
          </th>
          <th class="resizable-th">
            PR
            <span class="col-resizer" class:active={resizingCol === 'pr'} role="separator" aria-orientation="vertical" onpointerdown={(e) => startColResize('pr', e)}></span>
          </th>
          <th class="resizable-th">
            {GLOSSARY.stageStructural.label}
            <span class="col-resizer" class:active={resizingCol === 'structural'} role="separator" aria-orientation="vertical" onpointerdown={(e) => startColResize('structural', e)}></span>
          </th>
          <th class="resizable-th">
            {GLOSSARY.stageBehavioral.label}
            <span class="col-resizer" class:active={resizingCol === 'behavioral'} role="separator" aria-orientation="vertical" onpointerdown={(e) => startColResize('behavioral', e)}></span>
          </th>
          <th class="resizable-th">
            {GLOSSARY.stageSemantic.label}
            <span class="col-resizer" class:active={resizingCol === 'semantic'} role="separator" aria-orientation="vertical" onpointerdown={(e) => startColResize('semantic', e)}></span>
          </th>
          <th class="sticky-col-right resizable-th" data-testid="matrix-th-overall">
            {GLOSSARY.overallVerdict.label}
            <span class="col-resizer" class:active={resizingCol === 'overall'} role="separator" aria-orientation="vertical" onpointerdown={(e) => startColResize('overall', e)}></span>
          </th>
        </tr>
      </thead>
      <tbody>
        {#if rows.length === 0}
          <tr><td colspan="8" class="muted">仕様がありません。</td></tr>
        {:else if filteredRows.length === 0}
          <tr><td colspan="8" class="muted">現在のフィルタ条件に一致する仕様はありません。</td></tr>
        {:else}
          {#each filteredRows as r (r.spec_key)}
            {@const det = parseMatrixDetails(r)}
            {@const ci = resolveRowCIStatus(r)}
            {@const sem = det.semantic}
            {@const v = resolveDisplayVerdict(r, ci, resolveRowVerdict(r))}
            <tr class="clickable" onclick={() => openRowDrawer(r)}>
              <td class="sticky-col spec-cell">
                {#if onOpenSpec}
                  <button
                    type="button"
                    class="btn ghost small spec-link-btn"
                    onclick={(e) => {
                      e.stopPropagation();
                      onOpenSpec(r.spec_key);
                    }}
                  >
                    <strong>{r.spec_key}</strong>
                    <span class="spec-title-text">{r.spec_title}</span>
                  </button>
                {:else}
                  <strong>{r.spec_key}</strong>
                  <span class="spec-title-text">{r.spec_title}</span>
                {/if}
              </td>
              <td>{#if r.req_key}<code>{r.req_key}</code>{:else}<span class="empty-cell">—</span>{/if}</td>
              <td>{#if r.component}<span class="badge neutral">{featureLabel(r.component)}</span>{:else}<span class="empty-cell">—</span>{/if}</td>
              <td>
                {#if r.pr_number}
                  <a class="pr-link" href={r.pr_url} target="_blank" rel="noreferrer" onclick={(e) => e.stopPropagation()}>
                    <Icon name="git-pull-request" size={13} />
                    #{r.pr_number}
                  </a>
                {:else}
                  <span class="empty-cell" title="ローカルのみ">—</span>
                {/if}
              </td>
              <td>
                {#if det.structural}
                  <span class="status-cell {det.structural.status === 'ok' ? 'ico-ok' : 'ico-warn'}">
                    <Icon name={det.structural.status === 'ok' ? 'check-circle' : 'alert-triangle'} size={14} />
                    {structuralStatusJa(det.structural.status)}
                  </span>
                {:else}
                  <span class="empty-cell">—</span>
                {/if}
              </td>
              <td>
                {#if ci === 'success'}
                  <span class="status-cell ico-ok"><Icon name="check-circle" size={14} /> {ciStatusJa(ci)}</span>
                {:else if ci === 'failure'}
                  <span class="status-cell ico-ng"><Icon name="x-circle" size={14} /> {ciStatusJa(ci)}</span>
                {:else if ci === 'pending'}
                  <span class="status-cell ico-warn"><Icon name="clock" size={14} /> {ciStatusJa(ci)}</span>
                {:else}
                  <span class="empty-cell">—</span>
                {/if}
              </td>
              <td>
                {#if sem && sem.verdict !== 'unverified'}
                  <span class="badge {verdictClass(sem.verdict)}">
                    {verdictJa(sem.verdict)}
                  </span>
                {:else}
                  <span class="empty-cell">—</span>
                {/if}
              </td>
              <td class="sticky-col-right" data-testid="matrix-td-overall-{r.spec_key}">
                <div class="overall-cell">
                  <span class="badge {v === 'static_ok' ? 'info' : verdictClass(v)}">
                    <Icon name={v === 'static_ok' ? 'circle-dot' : verdictIcon(v)} size={12} />
                    {verdictJa(v)}
                  </span>
                  {#if r.drift?.status === 'warning'}
                    <span
                      class="badge warn drift-pill"
                      data-testid="matrix-drift-badge-{r.spec_key}"
                      title={r.drift.reasons?.join(' / ') || '仕様ドリフト疑い'}
                    >
                      <Icon name="alert-triangle" size={11} />
                      ドリフト
                    </span>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</div>

<!-- Narrow-screen Responsive Card Layout (<= 860px) -->
<div class="matrix-cards" aria-label="関連マトリクスカード一覧">
  {#if rows.length === 0}
    <div class="card muted">仕様がありません。</div>
  {:else if filteredRows.length === 0}
    <div class="card muted">現在のフィルタ条件に一致する仕様はありません。</div>
  {:else}
    {#each filteredRows as r (r.spec_key)}
      {@const det = parseMatrixDetails(r)}
      {@const ci = resolveRowCIStatus(r)}
      {@const sem = det.semantic}
      {@const v = resolveRowVerdict(r)}
      <div
        class="card matrix-card"
        role="button"
        tabindex="0"
        onclick={() => openRowDrawer(r)}
        onkeydown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            openRowDrawer(r);
          }
        }}
      >
        <div class="matrix-card-head">
          <div class="matrix-card-keys">
            <strong>{r.spec_key}</strong>
            {#if r.req_key}
              <code class="req-pill">{r.req_key}</code>
            {/if}
            {#if r.component}
              <span class="badge neutral">{featureLabel(r.component)}</span>
            {/if}
            {#if r.drift?.status === 'warning'}
              <span class="badge warn drift-pill" title={r.drift.reasons?.join(' / ') || '仕様ドリフト疑い'}>
                <Icon name="alert-triangle" size={11} />
                ドリフト疑い
              </span>
            {/if}
          </div>
          <span class="badge {v === 'consistent' ? 'ok' : v === 'inconsistent' ? 'ng' : v === 'warning' ? 'warn' : 'neutral'}">
            {v === 'consistent' ? '整合済' : v === 'inconsistent' ? '不整合' : v === 'warning' ? '要確認' : '未検証'}
          </span>
        </div>
        <div class="matrix-card-title">{r.spec_title}</div>
        <div class="matrix-card-grid">
          <div class="mc-item">
            <span class="mc-lbl">PR</span>
            {#if r.pr_number}
              <a class="pr-link" href={r.pr_url} target="_blank" rel="noreferrer" onclick={(e) => e.stopPropagation()}>
                #{r.pr_number}
              </a>
            {:else}
              <span class="muted">ローカル</span>
            {/if}
          </div>
          <div class="mc-item">
            <span class="mc-lbl">{GLOSSARY.stageStructural.label}</span>
            <span>{structuralStatusJa(det.structural?.status)}</span>
          </div>
          <div class="mc-item">
            <span class="mc-lbl">{GLOSSARY.stageBehavioral.label}</span>
            <span>{ciStatusJa(ci)}</span>
          </div>
          <div class="mc-item">
            <span class="mc-lbl">{GLOSSARY.stageSemantic.label}</span>
            <span>{sem ? verdictJa(sem.verdict) : '未実行'}</span>
          </div>
        </div>
        {#if onOpenSpec}
          <div class="matrix-card-foot">
            <button
              type="button"
              class="btn ghost small"
              onclick={(e) => {
                e.stopPropagation();
                onOpenSpec(r.spec_key);
              }}
            >
              <Icon name="external-link" size={12} />
              仕様詳細を開く
            </button>
          </div>
        {/if}
      </div>
    {/each}
  {/if}
</div>

</div>

{#if selectedRow}
  {@const drawerDisplayV = resolveDisplayVerdict(selectedRow, drawerCI, drawerVerdict)}
  {@const implFiles = drawerDetails.structural?.impl_files || []}
  {@const testFiles = drawerDetails.structural?.test_files || []}
  {@const implList = drawerAssurance?.implementations || []}
  {@const testList = drawerAssurance?.tests || []}
  {@const implTotal = implList.length > 0 ? implList.length : implFiles.length}
  {@const testTotal = testList.length > 0 ? testList.length : testFiles.length}
  <div class="drawer-backdrop" role="presentation" onclick={closeRowDrawer}></div>
  <div class="drawer" role="dialog" aria-modal="true" aria-label="{selectedRow.spec_key} 整合性検証詳細" data-testid="matrix-detail-drawer" use:focusTrap={{ onEscape: closeRowDrawer }}>
    <div class="drawer-header">
      <div class="drawer-title-group">
        <span class="drawer-key-chip">{selectedRow.spec_key}</span>
        <span class="badge {drawerDisplayV === 'static_ok' ? 'info' : verdictClass(drawerDisplayV)}" data-testid="drawer-verdict-badge">
          <Icon name={drawerDisplayV === 'static_ok' ? 'circle-dot' : verdictIcon(drawerDisplayV)} size={12} />
          {verdictJa(drawerDisplayV)}
        </span>
        <h3 class="drawer-heading">整合性検証詳細</h3>
      </div>
      <div class="drawer-header-actions">
        {#if onOpenSpec}
          <button
            type="button"
            class="btn secondary small"
            data-testid="drawer-open-spec-btn"
            onclick={() => {
              const k = selectedRow?.spec_key;
              selectedSpecKey = '';
              if (k) onOpenSpec(k);
            }}
          >
            <Icon name="external-link" size={13} />
            仕様詳細を開く
          </button>
        {/if}
        <button type="button" class="btn ghost small icon-only-btn" aria-label="閉じる" onclick={closeRowDrawer}>
          <Icon name="x" size={15} />
        </button>
      </div>
    </div>

    <div class="drawer-body">
      <!-- Hero summary card -->
      <section class="drawer-hero">
        <div class="drawer-spec-title">{selectedRow.spec_title}</div>
        <div data-testid="drawer-feature-label">
          <SpecMetaStrip
            itemType="spec"
            status={drawerAssurance?.spec.status}
            component={selectedRow.component}
            reqKey={selectedRow.req_key}
            verdict={drawerVerdict}
            prNumber={selectedRow.pr_number}
            prUrl={selectedRow.pr_url}
            checkedSha={selectedRow.latest_check?.checked_sha}
            showExecutionEnv={true}
            onSelectReq={onOpenSpec ? (k) => { selectedSpecKey = ''; onOpenSpec(k); } : undefined}
          />
        </div>

        <!-- 3-stage KPI strip -->
        <div class="drawer-kpi-row">
          <div class="drawer-kpi">
            <span class="drawer-kpi-lbl">{GLOSSARY.stageStructural.label}</span>
            <div class="drawer-kpi-val {drawerDetails.structural ? (drawerDetails.structural.status === 'ok' ? 'ico-ok' : 'ico-warn') : 'muted'}">
              <Icon name={drawerDetails.structural ? (drawerDetails.structural.status === 'ok' ? 'check-circle' : 'alert-triangle') : 'circle-dot'} size={14} />
              {structuralStatusJa(drawerDetails.structural?.status)}
            </div>
            <span class="drawer-kpi-sub">{GLOSSARY.implEvidence.label} {implTotal}件</span>
          </div>
          <div class="drawer-kpi">
            <span class="drawer-kpi-lbl">{GLOSSARY.stageBehavioral.label}</span>
            <div class="drawer-kpi-val {drawerCI === 'success' ? 'ico-ok' : drawerCI === 'failure' ? 'ico-ng' : drawerCI === 'pending' ? 'ico-warn' : 'muted'}">
              <Icon name={drawerCI === 'success' ? 'check-circle' : drawerCI === 'failure' ? 'x-circle' : drawerCI === 'pending' ? 'clock' : 'circle-dot'} size={14} />
              {ciStatusJa(drawerCI)}
            </div>
            <span class="drawer-kpi-sub">{GLOSSARY.testEvidence.label} {testTotal}件</span>
          </div>
          <div class="drawer-kpi">
            <span class="drawer-kpi-lbl">{GLOSSARY.stageSemantic.label}</span>
            <div class="drawer-kpi-val {drawerDetails.semantic ? (drawerDetails.semantic.verdict === 'consistent' ? 'ico-ok' : drawerDetails.semantic.verdict === 'inconsistent' ? 'ico-ng' : 'ico-warn') : 'muted'}">
              <Icon name={drawerDetails.semantic ? verdictIcon(drawerDetails.semantic.verdict) : 'circle-dot'} size={14} />
              {drawerDetails.semantic ? verdictJa(drawerDetails.semantic.verdict) : '未実行'}
            </div>
            <span class="drawer-kpi-sub">{drawerDetails.semantic ? `${drawerDetails.semantic.ac_checks?.length || 0}件の受け入れ条件を照合` : 'PR/AI検証時に実行'}</span>
          </div>
        </div>
      </section>

      {#if !selectedRow.latest_check}
        <div class="stage-card stage-neutral">
          <div class="stage-empty">この仕様に紐づく検証結果はまだありません。</div>
        </div>
      {:else}
        <!-- Stage 1: Structural -->
        <section
          class="stage-card {drawerDetails.structural ? (drawerDetails.structural.status === 'ok' ? 'stage-ok' : 'stage-warn') : 'stage-neutral'}"
          data-testid="drawer-stage-structural"
        >
          <div class="stage-head">
            <div class="stage-title">
              <Icon name="code" size={15} class="ico-muted" />
              <span>{GLOSSARY.stageStructural.label}</span>
              <HelpTooltip text={GLOSSARY.stageStructural.help} label="構造検証の説明" align="left" />
            </div>
            <span class="badge {drawerDetails.structural ? (drawerDetails.structural.status === 'ok' ? 'ok' : 'warn') : 'neutral'}">
              {structuralStatusJa(drawerDetails.structural?.status)}
            </span>
          </div>

          {#if drawerDetails.structural}
            <div class="stage-summary">{drawerDetails.structural.summary}</div>
            <EvidencePanel
              mode="impl"
              layout="stack"
              implementations={implList}
              tests={[]}
              fallbackImplFiles={implFiles}
            />
          {:else}
            <div class="stage-empty">構造検証データがありません。</div>
          {/if}
        </section>

        <!-- Stage 2: Behavioral -->
        <section
          class="stage-card {drawerCI === 'success' ? 'stage-ok' : drawerCI === 'failure' ? 'stage-ng' : drawerCI === 'pending' ? 'stage-warn' : 'stage-neutral'}"
          data-testid="drawer-stage-behavioral"
        >
          <div class="stage-head">
            <div class="stage-title">
              <Icon name="flask" size={15} class="ico-muted" />
              <span>{GLOSSARY.stageBehavioral.label}</span>
              <HelpTooltip text={GLOSSARY.stageBehavioral.help} label="テスト検証の説明" align="left" />
            </div>
            <span class="badge {drawerCI === 'success' ? 'ok' : drawerCI === 'failure' ? 'ng' : drawerCI === 'pending' ? 'warn' : 'neutral'}">
              {ciStatusJa(drawerCI)}
            </span>
          </div>

          {#if drawerDetails.behavioral || testTotal > 0}
            {#if drawerDetails.behavioral?.summary}
              <div class="stage-summary">{drawerDetails.behavioral.summary}</div>
            {/if}
            <EvidencePanel
              mode="test"
              layout="stack"
              implementations={[]}
              tests={testList}
              fallbackTestFiles={testFiles}
            />
            {#if drawerDetails.behavioral?.checks?.length}
              <ul class="check-run-list">
                {#each drawerDetails.behavioral.checks as c (c.name)}
                  {@const st = (c.conclusion || c.status || '').toLowerCase()}
                  <li class="check-run-row">
                    <span class="check-run-name">
                      <Icon
                        name={st === 'success' || st === 'pass' ? 'check-circle' : st === 'failure' || st === 'fail' ? 'x-circle' : 'clock'}
                        size={13}
                        class={st === 'success' || st === 'pass' ? 'ico-ok' : st === 'failure' || st === 'fail' ? 'ico-ng' : 'ico-warn'}
                      />
                      {c.name}
                    </span>
                    <span class="badge {st === 'success' || st === 'pass' ? 'ok' : st === 'failure' || st === 'fail' ? 'ng' : 'warn'}">
                      {ciStatusJa(st)}
                    </span>
                  </li>
                {/each}
              </ul>
            {/if}
          {:else}
            <div class="stage-empty">テスト保証または CI の実行結果がありません。</div>
          {/if}
        </section>

        <!-- Stage 3: Semantic -->
        <section
          class="stage-card {drawerDetails.semantic ? `stage-${verdictClass(drawerDetails.semantic.verdict)}` : 'stage-neutral'}"
          data-testid="drawer-stage-semantic"
        >
          <div class="stage-head">
            <div class="stage-title">
              <Icon name="sparkles" size={15} class="ico-muted" />
              <span>{GLOSSARY.stageSemantic.label}</span>
              <HelpTooltip text={GLOSSARY.stageSemantic.help} label="AI照合の説明" align="left" />
            </div>
            <span class="badge {drawerDetails.semantic ? verdictClass(drawerDetails.semantic.verdict) : 'neutral'}">
              {drawerDetails.semantic ? verdictJa(drawerDetails.semantic.verdict) : '未実行'}
            </span>
          </div>

          {#if drawerDetails.semantic}
            {#if drawerDetails.semantic.ac_checks?.length}
              <div class="ac-check-list">
                {#each drawerDetails.semantic.ac_checks as ac (ac.ac_id)}
                  <div class="ac-check-card">
                    <div class="ac-check-head">
                      <code class="ac-id-pill">{ac.ac_id}</code>
                      <span class="badge {ac.status === 'pass' ? 'ok' : 'ng'}">
                        {ac.status === 'pass' ? 'PASS' : 'FAIL'}
                      </span>
                    </div>
                    <div class="ac-check-reason">{ac.reason}</div>
                    <div class="ac-check-meta">
                      <span>根拠: <code>{ac.file}:{ac.line || 0}</code></span>
                      {#if ac.test_func}
                        <span>テスト: <code>{ac.test_func}</code></span>
                      {/if}
                    </div>
                  </div>
                {/each}
              </div>
            {:else}
              <div class="stage-empty">受け入れ条件ごとの詳細照合はありません。</div>
            {/if}

            {#if drawerDetails.semantic.undocumented_changes?.length}
              <div class="undoc-box">
                <div class="undoc-title">
                  <Icon name="alert-triangle" size={14} class="ico-warn" />
                  仕様未記載の変更検知（逆方向チェック）
                </div>
                <ul class="undoc-list">
                  {#each drawerDetails.semantic.undocumented_changes as u, idx (idx)}
                    <li>{u}</li>
                  {/each}
                </ul>
              </div>
            {/if}
          {:else}
            <div class="stage-empty">
              ローカル静的・テスト検証のみ完了しています。GitHub PR 連携または AI 検証を実行すると、受け入れ条件（AC）単位のコード根拠照合がここに表示されます。
            </div>
          {/if}
        </section>
      {/if}

      {#if selectedRow.drift?.status === 'warning'}
        <section class="stage-card stage-warn" data-testid="drawer-stage-drift">
          <div class="stage-head">
            <div class="stage-title">
              <Icon name="alert-triangle" size={15} class="ico-warn" />
              <span>仕様ドリフト検知</span>
            </div>
            <span class="badge warn">ドリフト疑い</span>
          </div>
          {#if selectedRow.drift.reasons?.length}
            <ul class="undoc-list">
              {#each selectedRow.drift.reasons as reason, idx (idx)}
                <li>{reason}</li>
              {/each}
            </ul>
          {/if}
          {#if selectedRow.drift.drifted_files?.length}
            <div class="drift-drawer-files">
              <span class="muted">仕様更新後に変更された実装コード:</span>
              {#each selectedRow.drift.drifted_files as f (f)}
                <code>{f}</code>
              {/each}
            </div>
          {/if}
        </section>
      {/if}
    </div>
  </div>
{/if}

<style>
  .matrix-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    width: 100%;
    overflow: hidden;
  }
  .matrix-header {
    margin-bottom: 8px;
    padding-bottom: 6px;
    flex-shrink: 0;
  }
  .matrix-header-left {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    min-width: 0;
  }
  .matrix-filter-bar {
    display: flex;
    flex-direction: column;
    gap: 6px;
    background: transparent;
    border: none;
    border-bottom: 1px solid var(--border);
    border-radius: 0;
    padding: 0 0 10px 0;
    margin-bottom: 10px;
    flex-shrink: 0;
    min-width: 0;
  }
  .filter-meta-left {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .filter-collapse-btn {
    display: none;
  }
  .matrix-filter-grid {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
  }
  .matrix-primary-filters {
    display: grid;
    grid-template-columns: minmax(180px, 1.8fr) minmax(136px, 1fr) minmax(136px, 1fr) auto auto;
    gap: 8px;
    align-items: center;
    min-width: 0;
  }
  .matrix-secondary-filters {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 8px;
    align-items: center;
    padding-top: 4px;
    min-width: 0;
  }
  .matrix-primary-filters > *,
  .matrix-secondary-filters > * {
    min-width: 0;
    max-width: 100%;
  }
  @media (max-width: 1120px) {
    .matrix-primary-filters {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .matrix-primary-filters .search-wrap {
      grid-column: 1 / -1;
    }
    .matrix-secondary-filters {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @media (max-width: 640px) {
    .matrix-primary-filters,
    .matrix-secondary-filters {
      grid-template-columns: 1fr;
    }
  }
  .matrix-filter-meta {
    display: none;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .count-badge {
    font-family: var(--sans);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .table-card {
    flex: 1;
    min-height: 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    padding: 0;
    margin-bottom: 0;
    overflow: hidden;
  }
  .table-scroll {
    flex: 1;
    min-height: 0;
    width: 100%;
    overflow: auto;
  }
  .matrix-table {
    table-layout: fixed;
    border-collapse: separate;
    border-spacing: 0;
  }
  .matrix-table thead th {
    position: sticky;
    top: 0;
    z-index: 2;
    background: var(--bg-elev);
  }
  .table-card th,
  .table-card td {
    padding: 8px 10px;
    white-space: nowrap;
    box-sizing: border-box;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .empty-cell {
    color: var(--muted);
    opacity: 0.65;
    user-select: none;
  }
  .table-card .sticky-col {
    position: sticky;
    left: 0;
    z-index: 2;
    background: var(--panel);
    box-shadow: 2px 0 8px rgba(0, 0, 0, 0.24);
  }
  .table-card thead .sticky-col {
    z-index: 4;
    background: var(--bg-elev);
  }
  .table-card .sticky-col-right {
    position: sticky;
    right: 0;
    z-index: 3;
    background: var(--panel);
    border-left: 1px solid var(--border-strong);
    box-shadow: -8px 0 12px -6px rgba(0, 0, 0, 0.72);
    text-overflow: clip;
  }
  .table-card thead .sticky-col-right {
    z-index: 4;
    background: var(--bg-elev);
  }
  tbody tr.clickable:hover td {
    background: var(--panel-hover);
    cursor: pointer;
  }
  tbody tr.clickable:hover .sticky-col,
  tbody tr.clickable:hover .sticky-col-right {
    background: var(--panel-hover);
  }
  .spec-cell {
    white-space: normal;
  }
  .spec-link-btn {
    padding: 3px 6px;
    text-align: left;
    justify-content: flex-start;
    display: inline-flex;
    align-items: baseline;
    gap: 6px;
    max-width: 100%;
    width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    background: transparent;
    border-color: transparent;
  }
  .spec-link-btn:hover:not(:disabled) {
    background: var(--panel-2);
    border-color: var(--border-strong);
  }
  .spec-title-text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .status-cell {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .pr-link {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .matrix-cards {
    display: none;
    flex-direction: column;
    gap: 10px;
    margin-bottom: 14px;
  }
  .matrix-card {
    display: flex;
    flex-direction: column;
    gap: 8px;
    cursor: pointer;
    margin-bottom: 0;
  }
  .matrix-card:hover {
    border-color: var(--border-strong);
  }
  .matrix-card-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .matrix-card-keys {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .req-pill {
    font-size: var(--text-xs);
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .matrix-card-title {
    font-size: var(--text-sm);
    line-height: 1.45;
    color: var(--text);
  }
  .matrix-card-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px 10px;
    padding-top: 6px;
    border-top: 1px solid var(--border);
    font-size: var(--text-xs);
  }
  .mc-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 6px;
  }
  .mc-lbl {
    color: var(--muted);
    font-size: var(--text-xs);
  }
  .matrix-card-foot {
    display: flex;
    justify-content: flex-end;
    padding-top: 4px;
  }
  @media (max-width: 860px) {
    .matrix-shell {
      overflow: visible;
      flex: none;
    }
    .matrix-filter-meta {
      display: flex;
    }
    .filter-collapse-btn {
      display: inline-flex;
    }
    .matrix-filter-grid:not(.mobile-open) {
      display: none;
    }
    .desktop-table-card {
      display: none;
    }
    .matrix-cards {
      display: flex;
    }
  }
  .gh-local-notice {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
    flex-shrink: 0;
    min-width: 0;
    padding: 7px 12px;
    margin-bottom: 10px;
    border-radius: 8px;
    background: rgba(88, 166, 255, 0.06);
    border: 1px solid rgba(88, 166, 255, 0.2);
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .gh-local-notice-text {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .drawer-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(5, 8, 13, 0.64);
    backdrop-filter: blur(2px);
    z-index: 40;
  }
  .drawer {
    position: fixed;
    top: 0;
    right: 0;
    width: min(600px, 94vw);
    height: 100dvh;
    background: var(--panel);
    border-left: 1px solid var(--border-strong);
    box-shadow: -12px 0 36px rgba(0, 0, 0, 0.45);
    z-index: 50;
    display: flex;
    flex-direction: column;
  }
  .drawer-header {
    padding: 14px 18px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-elev);
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    flex-shrink: 0;
  }
  .drawer-title-group {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    flex-wrap: wrap;
  }
  .drawer-key-chip {
    font-family: var(--mono);
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--accent);
    background: rgba(240, 180, 41, 0.12);
    border: 1px solid rgba(240, 180, 41, 0.35);
    padding: 2px 8px;
    border-radius: 6px;
  }
  .drawer-heading {
    margin: 0;
    font-size: var(--text-base);
    font-weight: 600;
    color: var(--text);
  }
  .drawer-header-actions {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }
  .icon-only-btn {
    padding: 5px 7px;
  }
  .drawer-body {
    padding: 16px 18px 24px;
    overflow-y: auto;
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .drawer-hero {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 14px 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .drawer-spec-title {
    font-size: var(--text-base);
    font-weight: 600;
    line-height: 1.45;
    color: var(--text);
  }
  .drawer-kpi-row {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    padding-top: 10px;
    border-top: 1px solid var(--border);
  }
  .drawer-kpi {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }
  .drawer-kpi-lbl {
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .drawer-kpi-val {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--text-sm);
    font-weight: 700;
  }
  .drawer-kpi-sub {
    font-size: var(--text-xs);
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .stage-card {
    background: var(--bg);
    border: 1px solid var(--border);
    border-left: 3px solid var(--border-strong);
    border-radius: 10px;
    padding: 13px 15px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .stage-card.stage-ok {
    border-left-color: var(--ok);
  }
  .stage-card.stage-warn {
    border-left-color: var(--warn);
  }
  .stage-card.stage-ng {
    border-left-color: var(--ng);
  }
  .stage-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .stage-title {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text);
  }
  .stage-summary {
    font-size: var(--text-sm);
    color: var(--text);
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 8px 10px;
    line-height: 1.5;
  }
  .stage-empty {
    font-size: var(--text-xs);
    color: var(--muted);
    line-height: 1.55;
  }
  .stage-empty-inline {
    font-size: var(--text-xs);
    color: var(--muted);
    padding: 4px 0;
  }
  .evidence-group {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .evidence-group-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--muted);
  }
  .evidence-count {
    font-family: var(--sans);
    font-size: var(--text-xs);
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    color: var(--text);
    font-variant-numeric: tabular-nums;
  }
  .file-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .file-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 10px;
    border-radius: 6px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    min-width: 0;
  }
  .file-row :global(.file-row-ico) {
    color: var(--info);
    flex-shrink: 0;
  }
  .file-row :global(.file-row-ico-test) {
    color: var(--ok);
  }
  .file-path {
    font-family: var(--mono);
    font-size: var(--text-xs);
    color: var(--text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .check-run-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .check-run-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    padding: 7px 10px;
    border-radius: 7px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    font-size: var(--text-xs);
  }
  .check-run-name {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ac-check-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .ac-check-card {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .ac-check-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .ac-id-pill {
    font-family: var(--mono);
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--accent);
  }
  .ac-check-reason {
    font-size: var(--text-sm);
    line-height: 1.5;
    color: var(--text);
  }
  .ac-check-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .ac-check-meta code {
    font-family: var(--mono);
    color: var(--text);
  }
  .undoc-box {
    background: rgba(210, 153, 34, 0.08);
    border: 1px solid rgba(210, 153, 34, 0.3);
    border-radius: 8px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .undoc-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--warn);
  }
  .undoc-list {
    margin: 0;
    padding-left: 18px;
    font-size: var(--text-xs);
    line-height: 1.5;
    color: var(--text);
  }
  .overall-cell {
    display: inline-flex;
    flex-wrap: nowrap;
    align-items: center;
    gap: 5px;
    white-space: nowrap;
  }
  .drift-pill {
    display: inline-flex;
    align-items: center;
    gap: 3px;
  }
  .drift-drawer-files {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    margin-top: 6px;
  }
  .drift-drawer-files code {
    font-family: var(--mono);
    background: var(--bg-elev);
    border: 1px solid var(--border);
    padding: 1px 6px;
    border-radius: 4px;
  }
  @media (max-width: 560px) {
    .drawer-kpi-row {
      grid-template-columns: 1fr;
    }
  }
</style>
