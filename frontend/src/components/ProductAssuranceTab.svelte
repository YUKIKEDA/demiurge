<script lang="ts">
  import { apiFetch, type AssuranceReport, type SpecAssurance } from '../lib/api';
  import { assuranceBadgeClass, assuranceStatusLabel, formatDurationMS } from '../lib/ears';
  import { renderMarkdown } from '../lib/markdown';
  import EarsCardList from './EarsCardList.svelte';
  import EvidencePanel from './EvidencePanel.svelte';

  interface Props {
    onNotify: (msg: string) => void;
    onOpenSpec: (key: string) => void;
  }

  let { onNotify, onOpenSpec }: Props = $props();

  let report = $state<AssuranceReport | null>(null);
  let loading = $state(true);
  let runningLive = $state(false);
  let statusFilter = $state<'all' | 'verified' | 'static_ok' | 'warning' | 'failed'>('all');
  let searchText = $state('');
  let charterExpanded = $state(false);
  let expandedSpecs = $state<Record<string, boolean>>({});
  let initializedExpand = false;

  $effect(() => {
    loadAssurance(false);
  });

  // Auto-poll while background startup live verification is still running
  $effect(() => {
    if (report?.live_run_status !== 'running') return;
    const timer = window.setInterval(() => {
      loadAssurance(true);
    }, 1500);
    return () => clearInterval(timer);
  });

  function initDefaultExpansion(rep: AssuranceReport) {
    if (initializedExpand) return;
    initializedExpand = true;
    const next: Record<string, boolean> = {};
    let hasIssue = false;
    const allSpecs: SpecAssurance[] = [
      ...rep.requirements.flatMap((rq) => rq.specs),
      ...(rep.unlinked_specs || []),
    ];
    for (const sp of allSpecs) {
      if (sp.assurance_status === 'failed' || sp.assurance_status === 'warning') {
        next[sp.spec.key] = true;
        hasIssue = true;
      }
    }
    // If all SPECs are healthy, expand the first SPEC so the user sees EARS + evidence immediately
    if (!hasIssue && allSpecs.length > 0) {
      next[allSpecs[0].spec.key] = true;
    }
    expandedSpecs = next;
  }

  async function loadAssurance(silent = false) {
    if (!silent) loading = true;
    try {
      const data = await apiFetch<AssuranceReport>('/api/assurance');
      report = data;
      initDefaultExpansion(data);
    } catch (e) {
      if (!silent) onNotify('Assurance 取得失敗: ' + (e as Error).message);
    } finally {
      if (!silent) loading = false;
    }
  }

  async function runLiveVerify() {
    runningLive = true;
    try {
      report = await apiFetch<AssuranceReport>('/api/assurance/verify', { method: 'POST' });
      const s = report.summary;
      onNotify(
        `ライブ検証完了 (${formatDurationMS(report.live_run_duration_ms)}): テスト ${s.live_tests_passed}/${s.live_tests_total} PASS`,
      );
    } catch (e) {
      onNotify('ライブ検証エラー: ' + (e as Error).message);
    } finally {
      runningLive = false;
    }
  }

  function toggleSpec(key: string) {
    expandedSpecs = { ...expandedSpecs, [key]: !expandedSpecs[key] };
  }

  function setAllExpanded(open: boolean) {
    if (!report) return;
    const next: Record<string, boolean> = {};
    for (const rq of report.requirements) {
      for (const sp of rq.specs) next[sp.spec.key] = open;
    }
    for (const sp of report.unlinked_specs || []) {
      next[sp.spec.key] = open;
    }
    expandedSpecs = next;
  }

  function specMatches(sp: SpecAssurance, reqKey: string, reqTitle: string, q: string): boolean {
    if (statusFilter !== 'all' && sp.assurance_status !== statusFilter) return false;
    if (!q) return true;
    return (
      sp.spec.key.toLowerCase().includes(q) ||
      sp.spec.title.toLowerCase().includes(q) ||
      reqKey.toLowerCase().includes(q) ||
      reqTitle.toLowerCase().includes(q) ||
      sp.spec.component.toLowerCase().includes(q)
    );
  }

  function testSummaryText(sp: SpecAssurance): string {
    if (sp.tests.length === 0) return 'テスト 0';
    const passed = sp.tests.filter((t) => t.status === 'pass').length;
    const failed = sp.tests.filter((t) => t.status === 'fail').length;
    if (failed > 0) return `テスト FAIL ${failed}/${sp.tests.length}`;
    if (passed === sp.tests.length) {
      const totalMS = sp.tests.reduce((acc, t) => acc + (t.duration_ms || 0), 0);
      return `テスト PASS ${passed}/${sp.tests.length} (${formatDurationMS(totalMS)})`;
    }
    return `テスト ${sp.tests.length}件`;
  }

  let filteredReqs = $derived.by(() => {
    if (!report) return [];
    const q = searchText.trim().toLowerCase();
    return report.requirements
      .map((rq) => ({
        ...rq,
        specs: rq.specs.filter((sp) => specMatches(sp, rq.req.key, rq.req.title, q)),
      }))
      .filter((rq) => rq.specs.length > 0 || (statusFilter === 'all' && !q));
  });

  let filteredUnlinked = $derived.by(() => {
    if (!report?.unlinked_specs) return [];
    const q = searchText.trim().toLowerCase();
    return report.unlinked_specs.filter((sp) => specMatches(sp, '', '', q));
  });
</script>

<div class="header">
  <div>
    <h2>Product &amp; Assurance</h2>
    <div class="muted subtitle">
      Product Charter → REQ → EARS SPEC → 実装証跡 (AST) → テスト保証 (<code>go test -json</code>)
    </div>
  </div>
  <div class="row-actions" style="margin-top:0;">
    <button class="btn secondary" onclick={() => loadAssurance(false)} disabled={loading || runningLive}>再読込</button>
    <button class="btn" onclick={runLiveVerify} disabled={runningLive || report?.live_run_status === 'running'}>
      {runningLive || report?.live_run_status === 'running' ? 'go test -json 実行中...' : 'ライブ検証を実行'}
    </button>
  </div>
</div>

{#if loading && !report}
  <div class="card muted">Product Charter と品質保証チェーンを読み込み中...</div>
{:else if report}
  <!-- Layer 1: Compact Collapsible Product Charter -->
  <section class="charter-card">
    <div class="charter-top">
      <div class="charter-ident">
        <div class="charter-title-row">
          <h1 class="charter-name">{report.product.name}</h1>
          {#if report.product.version}
            <span class="badge neutral">v{report.product.version}</span>
          {/if}
          <span class="badge {report.product.loaded ? 'neutral' : 'warn'}">
            {report.product.loaded ? report.product.source_file : 'product.md 未配置'}
          </span>
        </div>
        {#if report.product.purpose}
          <p class="purpose-text">{report.product.purpose}</p>
        {:else if report.product.tagline}
          <p class="purpose-text muted">{report.product.tagline}</p>
        {/if}
      </div>
      <div class="charter-actions">
        <button class="btn ghost small" onclick={() => (charterExpanded = !charterExpanded)}>
          {charterExpanded ? '憲章を折りたたむ' : '対象ユーザー・設計原則・非目標'}
        </button>
        {#if report.product.repo_url}
          <a class="btn ghost small" href={report.product.repo_url} target="_blank" rel="noreferrer">
            Repository ↗
          </a>
        {/if}
      </div>
    </div>

    {#if charterExpanded}
      <div class="charter-grid">
        <div class="charter-col">
          <div class="box-label">対象ユーザー</div>
          {#if report.product.personas.length === 0}
            <p class="muted small-txt">未定義</p>
          {:else}
            <ul class="persona-list">
              {#each report.product.personas as p (p.role)}
                <li>
                  <strong>{p.role}</strong>
                  <span>{p.goal}</span>
                </li>
              {/each}
            </ul>
          {/if}
        </div>

        <div class="charter-col">
          <div class="box-label">設計原則</div>
          <ul class="bullet-list">
            {#each report.product.principles as pr, i (i)}
              <li>{pr}</li>
            {/each}
          </ul>
        </div>

        <div class="charter-col">
          <div class="box-label">非目標</div>
          <ul class="bullet-list">
            {#each report.product.non_goals as ng, i (i)}
              <li>{ng}</li>
            {/each}
          </ul>
        </div>
      </div>
    {/if}
  </section>

  <!-- Mechanical Assurance KPI Strip -->
  <section class="kpi-strip">
    <div class="kpi-tile">
      <div class="kpi-lbl">Assurance Score</div>
      <div
        class="kpi-num"
        style="color: {report.summary.assurance_score >= 95 ? 'var(--green)' : report.summary.assurance_score >= 70 ? 'var(--amber)' : 'var(--red)'}"
      >
        {report.summary.assurance_score.toFixed(1)}%
      </div>
      <div class="kpi-sub">
        REQ {report.summary.total_reqs} / SPEC {report.summary.total_specs} / ADR {report.summary.total_adrs}
      </div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-lbl">EARS 構文準拠</div>
      <div
        class="kpi-num"
        style="color: {report.summary.ears_valid_specs === report.summary.total_specs ? 'var(--green)' : 'var(--red)'}"
      >
        {report.summary.ears_valid_specs} / {report.summary.total_specs}
      </div>
      <div class="kpi-sub">構造化フィールド＋曖昧語ゼロ</div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-lbl">実装カバレッジ</div>
      <div
        class="kpi-num"
        style="color: {report.summary.impl_covered === report.summary.total_specs ? 'var(--text)' : 'var(--amber)'}"
      >
        {report.summary.impl_covered} / {report.summary.total_specs}
      </div>
      <div class="kpi-sub">@relation 実装シンボル抽出済</div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-lbl">ライブテスト保証</div>
      <div
        class="kpi-num"
        style="color: {report.summary.live_tests_failed > 0 ? 'var(--red)' : report.summary.live_tests_passed > 0 ? 'var(--green)' : 'var(--muted)'}"
      >
        {report.summary.live_tests_passed} / {report.summary.live_tests_total}
      </div>
      <div class="kpi-sub">
        {#if report.live_run_status === 'passed'}
          実測 PASS ({formatDurationMS(report.live_run_duration_ms)})
        {:else if report.live_run_status === 'failed'}
          FAIL {report.summary.live_tests_failed}件 ({formatDurationMS(report.live_run_duration_ms)})
        {:else if report.live_run_status === 'running'}
          go test -json 実行中...
        {:else if report.live_run_status === 'unavailable'}
          実行不可: {report.live_run_error || 'go未検出'}
        {:else}
          静的検証済（ライブ未実行）
        {/if}
      </div>
    </div>
  </section>

  {#if report.orphan_keys.length > 0}
    <div class="orphan-alert">
      <strong>孤立 @relation タグ検出:</strong> {report.orphan_keys.join(', ')}（対応する SPEC が未登録です）
    </div>
  {/if}

  <!-- Filter & Expand Controls -->
  <div class="chain-toolbar">
    <input
      type="text"
      bind:value={searchText}
      placeholder="REQ / SPEC キー・タイトル・コンポーネントで絞り込み..."
    />
    <div class="toolbar-right">
      <div class="filter-pills">
        {#each [
          { id: 'all', label: 'All' },
          { id: 'verified', label: 'Verified' },
          { id: 'static_ok', label: 'Static OK' },
          { id: 'warning', label: 'Warning' },
          { id: 'failed', label: 'Failed' },
        ] as opt (opt.id)}
          <button
            class="pill {statusFilter === opt.id ? 'active' : ''}"
            onclick={() => (statusFilter = opt.id as typeof statusFilter)}
          >
            {opt.label}
          </button>
        {/each}
      </div>
      <div class="expand-controls">
        <button class="btn ghost small" onclick={() => setAllExpanded(true)}>すべて展開</button>
        <button class="btn ghost small" onclick={() => setAllExpanded(false)}>折りたたむ</button>
      </div>
    </div>
  </div>

  <!-- End-to-End Assurance Chain -->
  {#if filteredReqs.length === 0 && filteredUnlinked.length === 0}
    <div class="card muted">条件に一致する要件・仕様はありません。</div>
  {:else}
    {#each filteredReqs as rq (rq.req.key)}
      <article class="req-section">
        <div class="req-header">
          <div class="req-title-block">
            <span class="req-key">{rq.req.key}</span>
            <h3 class="req-title">{rq.req.title}</h3>
            {#if rq.req.component}
              <span class="meta-tag">{rq.req.component}</span>
            {/if}
          </div>
          <div class="req-meta-right">
            {#each rq.adrs as adr (adr.key)}
              <button class="adr-chip" onclick={() => onOpenSpec(adr.key)} title={adr.title}>
                {adr.key}
              </button>
            {/each}
            <span class="badge {assuranceBadgeClass(rq.health_status)}">
              {assuranceStatusLabel(rq.health_status)} ({rq.passed_specs}/{rq.total_specs})
            </span>
          </div>
        </div>

        {#if rq.req.body_md}
          <div class="req-desc">
            {@html renderMarkdown(rq.req.body_md.replace(/^##\s*背景・目的\s*/m, '').trim())}
          </div>
        {/if}

        <div class="spec-stack">
          {#each rq.specs as sp (sp.spec.key)}
            {@const isOpen = !!expandedSpecs[sp.spec.key]}
            <div class="spec-card" class:open={isOpen}>
              <div class="spec-head">
                <button class="spec-toggle" onclick={() => toggleSpec(sp.spec.key)} aria-expanded={isOpen}>
                  <span class="chevron">{isOpen ? '▾' : '▸'}</span>
                  <span class="spec-key-text">{sp.spec.key}</span>
                  <span class="spec-title">{sp.spec.title}</span>
                  {#if sp.spec.component}
                    <span class="meta-tag">{sp.spec.component}</span>
                  {/if}
                </button>
                <div class="spec-head-right">
                  <span class="spec-metrics">
                    EARS {sp.ears.clauses.length}件 · 実装 {sp.implementations.length} · {testSummaryText(sp)}
                  </span>
                  {#if sp.latest_pr_check}
                    <span
                      class="badge {sp.latest_pr_check.verdict === 'consistent' ? 'ok' : sp.latest_pr_check.verdict === 'inconsistent' ? 'ng' : 'warn'}"
                    >
                      PR #{sp.latest_pr_check.pr_number}
                    </span>
                  {/if}
                  <span class="badge {assuranceBadgeClass(sp.assurance_status)}">
                    {assuranceStatusLabel(sp.assurance_status)}
                  </span>
                  <button class="btn ghost small" onclick={() => onOpenSpec(sp.spec.key)}>詳細</button>
                </div>
              </div>

              {#if isOpen}
                <div class="spec-body">
                  <EarsCardList lint={sp.ears} compact={true} />
                  <EvidencePanel implementations={sp.implementations} tests={sp.tests} />
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </article>
    {/each}

    {#if filteredUnlinked.length > 0}
      <article class="req-section unlinked-section">
        <div class="req-header">
          <div class="req-title-block">
            <span class="req-key">UNLINKED</span>
            <h3 class="req-title">REQ 未接続の仕様 ({filteredUnlinked.length}件)</h3>
          </div>
          <span class="badge warn">REQ リンク未設定</span>
        </div>
        <div class="spec-stack" style="margin-top:10px;">
          {#each filteredUnlinked as sp (sp.spec.key)}
            {@const isOpen = !!expandedSpecs[sp.spec.key]}
            <div class="spec-card" class:open={isOpen}>
              <div class="spec-head">
                <button class="spec-toggle" onclick={() => toggleSpec(sp.spec.key)} aria-expanded={isOpen}>
                  <span class="chevron">{isOpen ? '▾' : '▸'}</span>
                  <span class="spec-key-text">{sp.spec.key}</span>
                  <span class="spec-title">{sp.spec.title}</span>
                </button>
                <div class="spec-head-right">
                  <span class="spec-metrics">
                    EARS {sp.ears.clauses.length}件 · 実装 {sp.implementations.length} · {testSummaryText(sp)}
                  </span>
                  <span class="badge {assuranceBadgeClass(sp.assurance_status)}">
                    {assuranceStatusLabel(sp.assurance_status)}
                  </span>
                  <button class="btn ghost small" onclick={() => onOpenSpec(sp.spec.key)}>詳細</button>
                </div>
              </div>
              {#if isOpen}
                <div class="spec-body">
                  <EarsCardList lint={sp.ears} compact={true} />
                  <EvidencePanel implementations={sp.implementations} tests={sp.tests} />
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </article>
    {/if}
  {/if}
{/if}

<style>
  .subtitle {
    font-size: 12px;
    margin-top: 3px;
  }
  .charter-card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 16px 18px;
    margin-bottom: 14px;
  }
  .charter-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 14px;
    flex-wrap: wrap;
  }
  .charter-ident {
    flex: 1;
    min-width: 280px;
  }
  .charter-title-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .charter-name {
    margin: 0;
    font-size: 19px;
    letter-spacing: -0.01em;
  }
  .charter-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .purpose-text {
    margin: 6px 0 0;
    font-size: 13px;
    line-height: 1.6;
    color: #cbd5e1;
  }
  .box-label {
    font-size: 11.5px;
    font-weight: 700;
    color: var(--muted);
    margin-bottom: 6px;
  }
  .charter-grid {
    display: grid;
    grid-template-columns: 1.2fr 1fr 1fr;
    gap: 12px;
    margin-top: 14px;
    padding-top: 14px;
    border-top: 1px solid var(--border);
  }
  @media (max-width: 1150px) {
    .charter-grid {
      grid-template-columns: 1fr;
    }
  }
  .charter-col {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 12px 14px;
  }
  .persona-list,
  .bullet-list {
    margin: 0;
    padding-left: 16px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12.5px;
    line-height: 1.5;
  }
  .persona-list li {
    display: flex;
    flex-direction: column;
    gap: 1px;
    list-style: none;
    margin-left: -16px;
    padding-bottom: 5px;
    border-bottom: 1px solid rgba(38, 50, 70, 0.7);
  }
  .persona-list li:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }
  .persona-list strong {
    color: var(--text);
    font-size: 12.5px;
  }
  .persona-list span {
    color: var(--muted);
    font-size: 12px;
  }
  .bullet-list li {
    color: #cbd5e1;
  }
  .small-txt {
    font-size: 12px;
    margin: 0;
  }

  .kpi-strip {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 12px;
    margin-bottom: 14px;
  }
  @media (max-width: 960px) {
    .kpi-strip {
      grid-template-columns: repeat(2, 1fr);
    }
  }
  .kpi-tile {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 9px;
    padding: 13px 15px;
  }
  .kpi-lbl {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--muted);
  }
  .kpi-num {
    font-size: 24px;
    font-weight: 700;
    margin: 4px 0 2px;
    font-variant-numeric: tabular-nums;
  }
  .kpi-sub {
    font-size: 11.5px;
    color: var(--muted);
  }

  .orphan-alert {
    background: rgba(239, 68, 68, 0.12);
    border: 1px solid rgba(239, 68, 68, 0.35);
    color: #fecaca;
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 14px;
  }

  .chain-toolbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    margin-bottom: 14px;
    flex-wrap: wrap;
  }
  .chain-toolbar input {
    max-width: 380px;
  }
  .toolbar-right {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .filter-pills,
  .expand-controls {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .pill {
    background: var(--panel);
    color: var(--muted);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 5px 10px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .pill.active {
    background: var(--panel-2);
    color: var(--text);
    border-color: var(--border-strong);
  }

  .req-section {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 14px 16px;
    margin-bottom: 14px;
  }
  .unlinked-section {
    border-color: rgba(245, 158, 11, 0.35);
  }
  .req-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }
  .req-title-block {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .req-key {
    font-family: var(--mono);
    font-size: 12px;
    font-weight: 700;
    color: #cbd5e1;
    background: var(--bg);
    border: 1px solid var(--border-strong);
    padding: 2px 7px;
    border-radius: 5px;
  }
  .req-title {
    margin: 0;
    font-size: 15px;
  }
  .meta-tag {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--muted);
    background: var(--bg);
    border: 1px solid var(--border);
    padding: 1px 6px;
    border-radius: 4px;
  }
  .req-meta-right {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .adr-chip {
    font-family: var(--mono);
    font-size: 11px;
    font-weight: 600;
    background: var(--bg);
    color: #cbd5e1;
    border: 1px solid var(--border-strong);
    padding: 2px 8px;
    border-radius: 5px;
    cursor: pointer;
  }
  .adr-chip:hover {
    border-color: var(--muted);
  }
  .req-desc {
    margin: 8px 0 10px;
    font-size: 12.5px;
    color: var(--muted);
    line-height: 1.55;
  }
  .req-desc :global(p) {
    margin: 0 0 4px;
  }
  .req-desc :global(p:last-child) {
    margin-bottom: 0;
  }
  .req-desc :global(code) {
    background: var(--bg);
    border: 1px solid var(--border);
    padding: 0 4px;
    border-radius: 3px;
    font-size: 11.5px;
    color: #cbd5e1;
  }

  .spec-stack {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .spec-card {
    background: var(--panel-2);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px 12px;
  }
  .spec-card.open {
    border-color: var(--border-strong);
  }
  .spec-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .spec-toggle {
    display: flex;
    align-items: center;
    gap: 8px;
    background: transparent;
    border: none;
    color: var(--text);
    padding: 0;
    cursor: pointer;
    text-align: left;
    flex: 1;
    min-width: 240px;
    flex-wrap: wrap;
  }
  .chevron {
    color: var(--muted);
    font-size: 12px;
    width: 12px;
    flex-shrink: 0;
  }
  .spec-key-text {
    font-family: var(--mono);
    font-size: 12.5px;
    font-weight: 700;
    color: #e2e8f0;
  }
  .spec-title {
    font-weight: 600;
    font-size: 13.5px;
  }
  .spec-head-right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .spec-metrics {
    font-size: 12px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .spec-body {
    margin-top: 12px;
    padding-top: 12px;
    border-top: 1px solid var(--border);
  }
</style>
