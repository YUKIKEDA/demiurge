<script lang="ts">
  import { apiFetch, type AssuranceReport } from '../lib/api';
  import { assuranceBadgeClass, assuranceStatusLabel, formatDurationMS } from '../lib/ears';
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

  $effect(() => {
    loadAssurance();
  });

  async function loadAssurance() {
    loading = true;
    try {
      report = await apiFetch<AssuranceReport>('/api/assurance');
    } catch (e) {
      onNotify('Assurance 取得失敗: ' + (e as Error).message);
    } finally {
      loading = false;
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

  let filteredReqs = $derived.by(() => {
    if (!report) return [];
    const q = searchText.trim().toLowerCase();
    return report.requirements
      .map((rq) => {
        const specs = rq.specs.filter((sp) => {
          if (statusFilter !== 'all' && sp.assurance_status !== statusFilter) return false;
          if (!q) return true;
          return (
            sp.spec.key.toLowerCase().includes(q) ||
            sp.spec.title.toLowerCase().includes(q) ||
            rq.req.key.toLowerCase().includes(q) ||
            rq.req.title.toLowerCase().includes(q) ||
            sp.spec.component.toLowerCase().includes(q)
          );
        });
        return { ...rq, specs };
      })
      .filter((rq) => rq.specs.length > 0 || (statusFilter === 'all' && !q));
  });
</script>

<div class="header">
  <div>
    <h2>Product &amp; Assurance</h2>
    <div class="muted subtitle">
      Product Charter → REQ → Strict EARS SPEC → Realization (AST) → Guarantee (<code>go test -json</code>)
    </div>
  </div>
  <div class="row-actions" style="margin-top:0;">
    <button class="btn secondary" onclick={loadAssurance} disabled={loading || runningLive}>再読込</button>
    <button class="btn" onclick={runLiveVerify} disabled={runningLive}>
      {runningLive ? 'go test -json 実行中...' : 'ライブ検証を実行 (go test -json)'}
    </button>
  </div>
</div>

{#if loading && !report}
  <div class="card muted">Product Charter と品質保証チェーンを読み込み中...</div>
{:else if report}
  <!-- Layer 1: Product Charter -->
  <section class="charter-card">
    <div class="charter-top">
      <div>
        <div class="charter-title-row">
          <span class="charter-eyebrow">PRODUCT CHARTER</span>
          {#if report.product.version}
            <span class="badge info">v{report.product.version}</span>
          {/if}
          <span class="badge {report.product.loaded ? 'ok' : 'warn'}">
            {report.product.loaded ? report.product.source_file : 'product.md 未配置'}
          </span>
        </div>
        <h1 class="charter-name">{report.product.name}</h1>
        <p class="charter-tagline">{report.product.tagline}</p>
      </div>
      {#if report.product.repo_url}
        <a class="btn secondary small" href={report.product.repo_url} target="_blank" rel="noreferrer">
          Repository ↗
        </a>
      {/if}
    </div>

    {#if report.product.purpose}
      <div class="purpose-box">
        <div class="box-label">何のためのソフトウェアか (Purpose)</div>
        <p class="purpose-text">{report.product.purpose}</p>
      </div>
    {/if}

    <div class="charter-grid">
      <div class="charter-col">
        <div class="box-label">誰のためのソフトウェアか (Target Personas)</div>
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
        <div class="box-label">設計原則 (Principles)</div>
        <ul class="bullet-list">
          {#each report.product.principles as pr, i (i)}
            <li>{pr}</li>
          {/each}
        </ul>
      </div>

      <div class="charter-col non-goals">
        <div class="box-label">非目標 (Non-Goals)</div>
        <ul class="bullet-list">
          {#each report.product.non_goals as ng, i (i)}
            <li>{ng}</li>
          {/each}
        </ul>
      </div>
    </div>
  </section>

  <!-- Mechanical Assurance KPI Strip -->
  <section class="kpi-strip">
    <div class="kpi-tile">
      <div class="kpi-lbl">Assurance Score</div>
      <div class="kpi-num" style="color: {report.summary.assurance_score >= 95 ? 'var(--green)' : 'var(--amber)'}">
        {report.summary.assurance_score.toFixed(1)}%
      </div>
      <div class="kpi-sub">REQ {report.summary.total_reqs} / SPEC {report.summary.total_specs} / ADR {report.summary.total_adrs}</div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-lbl">Strict EARS Compliance</div>
      <div class="kpi-num" style="color: {report.summary.ears_valid_specs === report.summary.total_specs ? 'var(--green)' : 'var(--red)'}">
        {report.summary.ears_valid_specs} / {report.summary.total_specs}
      </div>
      <div class="kpi-sub">正式構文＋曖昧語ゼロ</div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-lbl">Realization (Impl AST)</div>
      <div class="kpi-num" style="color: {report.summary.impl_covered === report.summary.total_specs ? 'var(--cyan)' : 'var(--amber)'}">
        {report.summary.impl_covered} / {report.summary.total_specs}
      </div>
      <div class="kpi-sub">@relation 実装シンボル抽出済</div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-lbl">Guarantee (Live Tests)</div>
      <div class="kpi-num" style="color: {report.summary.live_tests_failed > 0 ? 'var(--red)' : report.summary.live_tests_passed > 0 ? 'var(--green)' : 'var(--muted)'}">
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

  <!-- Filter Bar -->
  <div class="chain-toolbar">
    <input
      type="text"
      bind:value={searchText}
      placeholder="REQ / SPEC キー・タイトル・コンポーネントで絞り込み..."
    />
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
  </div>

  <!-- End-to-End Assurance Chain: REQ -> EARS SPEC -> Impl -> Test -->
  {#if filteredReqs.length === 0}
    <div class="card muted">条件に一致する要件・仕様はありません。</div>
  {:else}
    {#each filteredReqs as rq (rq.req.key)}
      <article class="req-section">
        <div class="req-header">
          <div class="req-title-block">
            <span class="req-key">{rq.req.key}</span>
            <h3 class="req-title">{rq.req.title}</h3>
            {#if rq.req.component}
              <span class="badge neutral">{rq.req.component}</span>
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
          <p class="req-desc">{rq.req.body_md.replace(/^##\s*背景・目的\s*/m, '').trim()}</p>
        {/if}

        <div class="spec-stack">
          {#each rq.specs as sp (sp.spec.key)}
            <div class="spec-card">
              <div class="spec-head">
                <div class="spec-head-left">
                  <button class="spec-key-btn" onclick={() => onOpenSpec(sp.spec.key)}>
                    {sp.spec.key}
                  </button>
                  <span class="spec-title">{sp.spec.title}</span>
                  {#if sp.spec.component}
                    <span class="badge neutral">{sp.spec.component}</span>
                  {/if}
                </div>
                <div class="spec-head-right">
                  {#if sp.latest_pr_check}
                    <span class="badge {sp.latest_pr_check.verdict === 'consistent' ? 'ok' : sp.latest_pr_check.verdict === 'inconsistent' ? 'ng' : 'warn'}">
                      PR #{sp.latest_pr_check.pr_number}: {sp.latest_pr_check.verdict}
                    </span>
                  {/if}
                  <span class="badge {assuranceBadgeClass(sp.assurance_status)}">
                    {assuranceStatusLabel(sp.assurance_status)}
                  </span>
                </div>
              </div>

              <EarsCardList lint={sp.ears} compact={true} />
              <EvidencePanel implementations={sp.implementations} tests={sp.tests} />
            </div>
          {/each}
        </div>
      </article>
    {/each}
  {/if}
{/if}

<style>
  .subtitle {
    font-size: 12px;
    margin-top: 3px;
  }
  .charter-card {
    background: linear-gradient(145deg, #131e33 0%, #0f172a 100%);
    border: 1px solid var(--border-strong);
    border-radius: 12px;
    padding: 20px 22px;
    margin-bottom: 16px;
  }
  .charter-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    flex-wrap: wrap;
  }
  .charter-title-row {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
  }
  .charter-eyebrow {
    font-size: 11px;
    font-weight: 800;
    letter-spacing: 0.1em;
    color: var(--amber);
  }
  .charter-name {
    margin: 0;
    font-size: 24px;
    letter-spacing: -0.02em;
  }
  .charter-tagline {
    margin: 4px 0 0;
    color: var(--muted);
    font-size: 13px;
  }
  .purpose-box {
    margin-top: 14px;
    padding: 12px 14px;
    background: rgba(59, 130, 246, 0.08);
    border: 1px solid rgba(59, 130, 246, 0.25);
    border-radius: 8px;
  }
  .box-label {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: #93c5fd;
    margin-bottom: 6px;
  }
  .purpose-text {
    margin: 0;
    font-size: 13.5px;
    line-height: 1.65;
  }
  .charter-grid {
    display: grid;
    grid-template-columns: 1.2fr 1fr 1fr;
    gap: 12px;
    margin-top: 14px;
  }
  @media (max-width: 1150px) {
    .charter-grid {
      grid-template-columns: 1fr;
    }
  }
  .charter-col {
    background: rgba(11, 17, 32, 0.65);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 12px 14px;
  }
  .charter-col.non-goals .box-label {
    color: #fca5a5;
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
    border-bottom: 1px dashed rgba(51, 65, 85, 0.6);
  }
  .persona-list li:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }
  .persona-list strong {
    color: #e2e8f0;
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
    margin-bottom: 16px;
  }
  @media (max-width: 960px) {
    .kpi-strip {
      grid-template-columns: repeat(2, 1fr);
    }
  }
  .kpi-tile {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 14px 16px;
  }
  .kpi-lbl {
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--muted);
  }
  .kpi-num {
    font-size: 26px;
    font-weight: 800;
    margin: 4px 0 2px;
    font-variant-numeric: tabular-nums;
  }
  .kpi-sub {
    font-size: 12px;
    color: var(--muted);
  }

  .orphan-alert {
    background: rgba(239, 68, 68, 0.14);
    border: 1px solid rgba(239, 68, 68, 0.4);
    color: #fecaca;
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 16px;
  }

  .chain-toolbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    margin-bottom: 14px;
    flex-wrap: wrap;
  }
  .chain-toolbar input {
    max-width: 420px;
  }
  .filter-pills {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .pill {
    background: var(--panel);
    color: var(--muted);
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 5px 12px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .pill.active {
    background: rgba(245, 158, 11, 0.18);
    color: #fcd34d;
    border-color: rgba(245, 158, 11, 0.45);
  }

  .req-section {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 16px 18px;
    margin-bottom: 16px;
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
    font-weight: 800;
    background: rgba(59, 130, 246, 0.18);
    color: #93c5fd;
    padding: 3px 8px;
    border-radius: 5px;
    border: 1px solid rgba(59, 130, 246, 0.35);
  }
  .req-title {
    margin: 0;
    font-size: 16px;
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
    background: rgba(167, 139, 250, 0.15);
    color: #c4b5fd;
    border: 1px solid rgba(167, 139, 250, 0.35);
    padding: 2px 8px;
    border-radius: 999px;
    cursor: pointer;
  }
  .adr-chip:hover {
    background: rgba(167, 139, 250, 0.25);
  }
  .req-desc {
    margin: 8px 0 12px;
    font-size: 13px;
    color: var(--muted);
    line-height: 1.55;
  }

  .spec-stack {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .spec-card {
    background: var(--panel-2);
    border: 1px solid var(--border-strong);
    border-radius: 8px;
    padding: 14px;
  }
  .spec-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    margin-bottom: 10px;
    flex-wrap: wrap;
  }
  .spec-head-left,
  .spec-head-right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .spec-key-btn {
    font-family: var(--mono);
    font-size: 12px;
    font-weight: 800;
    background: rgba(245, 158, 11, 0.15);
    color: #fcd34d;
    border: 1px solid rgba(245, 158, 11, 0.38);
    padding: 3px 8px;
    border-radius: 5px;
    cursor: pointer;
  }
  .spec-key-btn:hover {
    background: rgba(245, 158, 11, 0.28);
  }
  .spec-title {
    font-weight: 600;
    font-size: 14px;
  }
</style>
