<script lang="ts">
  import { onMount } from 'svelte';
  import {
    apiFetch,
    type AssuranceReport,
    type AssuranceSnapshot,
    type AssuranceTrendsResponse,
    type NextBestAction,
    type ReqAssurance,
    type SpecAssurance,
  } from '../lib/api';
  import { parseSSEJson, readSSEStream } from '../lib/sse';
  import type { NotifyFn } from '../lib/toast';
  import { formatDurationMS } from '../lib/ears';
  import { featureLabel } from '../lib/features';
  import { renderMarkdown } from '../lib/markdown';
  import AssuranceGraph from './AssuranceGraph.svelte';
  import EarsCardList from './EarsCardList.svelte';
  import EvidencePanel from './EvidencePanel.svelte';
  import { GLOSSARY } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    onNotify: NotifyFn;
    onOpenSpec: (key: string) => void;
  }

  let { onNotify, onOpenSpec }: Props = $props();

  interface LiveProgressEvent {
    type: string;
    action?: string;
    package?: string;
    test?: string;
    duration_ms?: number;
    message?: string;
    passed?: number;
    failed?: number;
    skipped?: number;
    total?: number;
  }

  let report = $state<AssuranceReport | null>(null);
  let trends = $state<AssuranceTrendsResponse | null>(null);
  let loading = $state(true);
  let runningLive = $state(false);
  let liveAbort: AbortController | null = null;
  let liveStreamStatus = $state('');
  let liveStreamCounts = $state({ passed: 0, failed: 0, skipped: 0, total: 0 });
  let liveStreamLogs = $state<string[]>([]);

  $effect(() => {
    return () => {
      liveAbort?.abort();
      liveAbort = null;
    };
  });
  let viewMode = $state<'graph' | 'list'>('graph');
  let statusFilter = $state<'all' | 'verified' | 'static_ok' | 'warning' | 'failed' | 'drift'>('all');
  let searchText = $state('');
  let charterExpanded = $state(false);
  let expandedSpecs = $state<Record<string, boolean>>({});
  let initializedExpand = false;

  onMount(() => {
    loadAssurance(false);
  });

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
    if (!hasIssue && allSpecs.length > 0) {
      next[allSpecs[0].spec.key] = true;
    }
    expandedSpecs = next;
  }

  async function loadAssurance(silent = false) {
    if (!silent) loading = true;
    try {
      const [data, trendData] = await Promise.all([
        apiFetch<AssuranceReport>('/api/assurance'),
        apiFetch<AssuranceTrendsResponse>('/api/assurance/trends?limit=24').catch(() => null),
      ]);
      report = data;
      if (trendData) trends = trendData;
      initDefaultExpansion(data);
    } catch (e) {
      if (!silent) onNotify('Assurance 取得失敗: ' + (e as Error).message, 'error');
    } finally {
      if (!silent) loading = false;
    }
  }

  function cancelLiveVerify() {
    liveAbort?.abort();
  }

  async function runLiveVerify() {
    if (runningLive) return;
    runningLive = true;
    liveStreamStatus = '静的スキャンと go test -json を開始しています...';
    liveStreamCounts = { passed: 0, failed: 0, skipped: 0, total: 0 };
    liveStreamLogs = [];

    const controller = new AbortController();
    liveAbort = controller;

    try {
      const res = await fetch('/api/assurance/verify/stream', {
        method: 'POST',
        headers: { Accept: 'text/event-stream' },
        signal: controller.signal,
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error((data as { error?: string }).error || `HTTP ${res.status}`);
      }

      let finalReport: AssuranceReport | null = null;
      let streamErr: string | null = null;

      await readSSEStream(res, (ev) => {
        if (ev.event === 'progress') {
          const p = parseSSEJson<LiveProgressEvent>(ev.data);
          if (!p) return;
          if (p.message) {
            liveStreamStatus = p.message;
          }
          if (p.type === 'test' && p.test) {
            liveStreamCounts = {
              passed: p.passed ?? liveStreamCounts.passed,
              failed: p.failed ?? liveStreamCounts.failed,
              skipped: p.skipped ?? liveStreamCounts.skipped,
              total: p.total ?? liveStreamCounts.total,
            };
            const tag = (p.action || 'run').toUpperCase();
            const dur = p.duration_ms !== undefined ? ` (${formatDurationMS(p.duration_ms)})` : '';
            const line = `[${tag}] ${p.test}${dur}`;
            liveStreamLogs = [...liveStreamLogs.slice(-5), line];
            liveStreamStatus = `${p.test} — ${tag}`;
          }
        } else if (ev.event === 'done') {
          const rep = parseSSEJson<AssuranceReport>(ev.data);
          if (rep) {
            finalReport = rep;
            report = rep;
          }
        } else if (ev.event === 'error') {
          const errPayload = parseSSEJson<{ error?: string }>(ev.data);
          streamErr = errPayload?.error || 'テスト実行ストリームエラー';
        }
      });

      if (streamErr) {
        throw new Error(streamErr);
      }
      if (finalReport) {
        trends = await apiFetch<AssuranceTrendsResponse>('/api/assurance/trends?limit=24').catch(() => trends);
        const rep = finalReport as AssuranceReport;
        const s = rep.summary;
        onNotify(
          `テスト再実行完了 (${formatDurationMS(rep.live_run_duration_ms)}): ${s.live_tests_passed}/${s.live_tests_total} PASS`,
          'success',
        );
      } else {
        await loadAssurance(true);
      }
    } catch (e) {
      const err = e as Error;
      if (err.name === 'AbortError' || controller.signal.aborted) {
        onNotify('テスト再実行を中断しました', 'info');
      } else {
        onNotify('テスト再実行エラー: ' + err.message, 'error');
      }
    } finally {
      if (liveAbort === controller) {
        liveAbort = null;
      }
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

  function statusIcon(status: string): { name: IconName; cls: string } {
    switch (status) {
      case 'verified':
        return { name: 'check-circle', cls: 'ico-ok' };
      case 'failed':
        return { name: 'x-circle', cls: 'ico-ng' };
      case 'warning':
        return { name: 'alert-triangle', cls: 'ico-warn' };
      default:
        return { name: 'circle-dot', cls: 'ico-muted' };
    }
  }

  function pct(num: number, den: number): number {
    if (den <= 0) return 0;
    return Math.min(100, Math.max(0, (num / den) * 100));
  }

  function specMatches(sp: SpecAssurance, reqKey: string, reqTitle: string, q: string): boolean {
    if (statusFilter === 'drift') {
      if (sp.drift?.status !== 'warning') return false;
    } else if (statusFilter !== 'all' && sp.assurance_status !== statusFilter) {
      return false;
    }
    if (!q) return true;
    return (
      sp.spec.key.toLowerCase().includes(q) ||
      sp.spec.title.toLowerCase().includes(q) ||
      reqKey.toLowerCase().includes(q) ||
      reqTitle.toLowerCase().includes(q) ||
      sp.spec.component.toLowerCase().includes(q)
    );
  }

  function testMetric(sp: SpecAssurance): { text: string; cls: string } {
    if (sp.tests.length === 0) return { text: '0', cls: 'ico-warn' };
    const passed = sp.tests.filter((t) => t.status === 'pass').length;
    const failed = sp.tests.filter((t) => t.status === 'fail').length;
    if (failed > 0) return { text: `FAIL ${failed}/${sp.tests.length}`, cls: 'ico-ng' };
    if (sp.ac_coverage?.partial_coverage) {
      return {
        text: `部分カバー (${sp.ac_coverage.verified_test_ac}/${sp.ac_coverage.total_ac} AC)`,
        cls: 'ico-warn',
      };
    }
    if (passed === sp.tests.length) {
      const totalMS = sp.tests.reduce((acc, t) => acc + (t.duration_ms || 0), 0);
      return { text: `${passed}/${sp.tests.length} · ${formatDurationMS(totalMS)}`, cls: 'ico-ok' };
    }
    return { text: `${sp.tests.length}件`, cls: 'ico-muted' };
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

  // @relation(SPEC-020) List view mirrors the 6-layer graph: STORY -> REQ -> SPEC
  let filteredStories = $derived.by(() => {
    if (!report?.stories) return [];
    const q = searchText.trim().toLowerCase();
    return report.stories
      .map((st) => {
        const storySelfMatch =
          !q ||
          st.story.key.toLowerCase().includes(q) ||
          st.story.title.toLowerCase().includes(q) ||
          (st.story.component || '').toLowerCase().includes(q);
        const reqs = st.requirements
          .map((rq) => ({
            ...rq,
            specs: rq.specs.filter((sp) =>
              storySelfMatch && statusFilter === 'all'
                ? true
                : specMatches(sp, rq.req.key, rq.req.title, q),
            ),
          }))
          .filter((rq) => rq.specs.length > 0 || (storySelfMatch && statusFilter === 'all' && !q));
        return { ...st, requirements: reqs };
      })
      .filter((st) => st.requirements.length > 0 || (statusFilter === 'all' && !q));
  });

  let filteredDirectReqs = $derived.by(() => {
    if (!report?.direct_requirements) return [];
    const q = searchText.trim().toLowerCase();
    return report.direct_requirements
      .map((rq) => ({
        ...rq,
        specs: rq.specs.filter((sp) => specMatches(sp, rq.req.key, rq.req.title, q)),
      }))
      .filter((rq) => rq.specs.length > 0 || (statusFilter === 'all' && !q));
  });

  interface SparkPoint {
    x: number;
    y: number;
    snap: AssuranceSnapshot;
  }

  let sparkPoints = $derived.by((): SparkPoint[] => {
    const snaps = trends?.snapshots ?? [];
    if (snaps.length === 0) return [];
    const w = 240;
    const h = 54;
    const padX = 8;
    const padY = 6;
    const scores = snaps.map((s) => s.assurance_score);
    const minScore = Math.max(0, Math.min(...scores) - 5);
    const maxScore = Math.min(100, Math.max(...scores, minScore + 10));
    const span = Math.max(1, maxScore - minScore);
    return snaps.map((snap, i) => {
      const x = snaps.length === 1 ? w / 2 : padX + (i / (snaps.length - 1)) * (w - padX * 2);
      const norm = (snap.assurance_score - minScore) / span;
      const y = h - padY - norm * (h - padY * 2);
      return { x: Number(x.toFixed(1)), y: Number(y.toFixed(1)), snap };
    });
  });

  let sparkPolyline = $derived(sparkPoints.map((p) => `${p.x},${p.y}`).join(' '));
  let sparkArea = $derived.by(() => {
    if (sparkPoints.length < 2) return '';
    const first = sparkPoints[0];
    const last = sparkPoints[sparkPoints.length - 1];
    return `${first.x},54 ${sparkPolyline} ${last.x},54`;
  });

  let nextActions = $derived<NextBestAction[]>(
    report?.next_best_actions ?? trends?.next_best_actions ?? [],
  );
  let isHealthy = $derived<boolean>(
    Boolean(report?.healthy ?? trends?.healthy ?? false),
  );

  function formatDelta(d: number): string {
    if (d > 0) return `+${d.toFixed(1)}pt`;
    if (d < 0) return `${d.toFixed(1)}pt`;
    return '±0.0pt';
  }

  function shortDate(iso: string): string {
    if (!iso) return '';
    return iso.slice(5, 16).replace('T', ' ');
  }
</script>

<div class="assurance-shell">
<div class="header assurance-header">
  <div>
    <h2>
      <Icon name="shield-check" size={20} class="ico-ok" />
      {GLOSSARY.navAssurance.label}
      <HelpTooltip text={GLOSSARY.navAssurance.help} label="品質ダッシュボードの説明" align="left" />
    </h2>
    <div class="muted subtitle">
      {GLOSSARY.sixLayerChain.label} (<code>go test -json</code>)
    </div>
  </div>
  <div class="row-actions" style="margin-top:0;">
    <button class="btn secondary" onclick={() => loadAssurance(false)} disabled={loading || runningLive}>
      <Icon name="refresh" size={14} class={loading ? 'spin' : ''} />
      再読込
    </button>
    <button class="btn" onclick={runLiveVerify} disabled={runningLive || report?.live_run_status === 'running'}>
      {#if runningLive || report?.live_run_status === 'running'}
        <Icon name="loader" size={14} class="spin" />
        go test -json 実行中...
      {:else}
        <Icon name="play" size={14} />
        {GLOSSARY.rerunTests.label}
      {/if}
    </button>
    <HelpTooltip text={GLOSSARY.rerunTests.help} label="テスト再実行の説明" align="right" />
  </div>
</div>

{#if runningLive}
  <div class="live-stream-panel" data-testid="live-verify-stream-panel">
    <div class="live-stream-head">
      <div class="live-stream-title">
        <Icon name="loader" size={14} class="spin" />
        <span>{liveStreamStatus || 'テストを実行中...'}</span>
      </div>
      <div class="live-stream-metrics">
        <span class="badge ok">PASS {liveStreamCounts.passed}</span>
        {#if liveStreamCounts.failed > 0}
          <span class="badge ng">FAIL {liveStreamCounts.failed}</span>
        {/if}
        {#if liveStreamCounts.skipped > 0}
          <span class="badge neutral">SKIP {liveStreamCounts.skipped}</span>
        {/if}
        <button type="button" class="btn ghost small" onclick={cancelLiveVerify} data-testid="live-verify-cancel-btn">
          <Icon name="ban" size={12} />
          中断
        </button>
      </div>
    </div>
    {#if liveStreamLogs.length > 0}
      <div class="live-stream-log">
        {#each liveStreamLogs as line, idx (idx)}
          <div class="live-stream-line">{line}</div>
        {/each}
      </div>
    {/if}
  </div>
{/if}

{#if loading && !report}
  <div class="card muted loading-row">
    <Icon name="loader" size={16} class="spin" />
    {GLOSSARY.productCharter.label}と品質保証チェーンを読み込み中...
  </div>
{:else if report}
  <!-- Layer 1: Compact Collapsible Product Charter -->
  <section class="charter-card">
    <div class="charter-top">
      <div class="charter-ident">
        <div class="charter-title-row">
          <Icon name="compass" size={18} class="ico-muted" />
          <h1 class="charter-name">{report.product.name}</h1>
          {#if report.product.version}
            <span class="badge neutral">v{report.product.version}</span>
          {/if}
          <span class="badge {report.product.loaded ? 'neutral' : 'warn'}">
            {report.product.loaded ? report.product.source_file : 'product.md 未配置'}
          </span>
          <HelpTooltip text={GLOSSARY.productCharter.help} label="プロダクト方針の説明" align="left" />
        </div>
        {#if report.product.purpose}
          <p class="purpose-text" class:expanded={charterExpanded}>{report.product.purpose}</p>
        {:else if report.product.tagline}
          <p class="purpose-text muted">{report.product.tagline}</p>
        {/if}
      </div>
      <div class="charter-actions">
        <button class="btn ghost small" onclick={() => (charterExpanded = !charterExpanded)}>
          <Icon name={charterExpanded ? 'chevron-down' : 'chevron-right'} size={14} />
          {charterExpanded ? `${GLOSSARY.productCharter.label}を閉じる` : `${GLOSSARY.productCharter.label}（対象ユーザー・設計原則・非目標）`}
        </button>
        {#if report.product.repo_url}
          <a class="btn ghost small" href={report.product.repo_url} target="_blank" rel="noreferrer">
            <Icon name="external-link" size={13} />
            Repository
          </a>
        {/if}
      </div>
    </div>

    {#if charterExpanded}
      <div class="charter-grid">
        <div class="charter-col">
          <div class="box-label"><Icon name="users" size={13} /> 対象ユーザー</div>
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
          <div class="box-label"><Icon name="layers" size={13} /> 設計原則</div>
          <ul class="bullet-list">
            {#each report.product.principles as pr, i (i)}
              <li>{pr}</li>
            {/each}
          </ul>
        </div>

        <div class="charter-col">
          <div class="box-label"><Icon name="ban" size={13} /> 非目標</div>
          <ul class="bullet-list">
            {#each report.product.non_goals as ng, i (i)}
              <li>{ng}</li>
            {/each}
          </ul>
        </div>
      </div>
    {/if}
  </section>

  <!-- Mechanical Assurance KPI Strip with Icons & Progress Bars -->
  <section class="kpi-strip">
    <div class="kpi-tile">
      <div class="kpi-head">
        <span class="kpi-lbl">{GLOSSARY.assuranceScore.label} <HelpTooltip text={GLOSSARY.assuranceScore.help} label="品質保証スコアの説明" align="left" /></span>
        <Icon name="shield-check" size={15} class={report.summary.assurance_score >= 95 ? 'ico-ok' : 'ico-warn'} />
      </div>
      <div
        class="kpi-num"
        style="color: {report.summary.assurance_score >= 95 ? 'var(--green)' : report.summary.assurance_score >= 70 ? 'var(--amber)' : 'var(--red)'}"
      >
        {report.summary.assurance_score.toFixed(1)}%
      </div>
      <div class="progress-track">
        <div
          class="progress-fill"
          style="width:{report.summary.assurance_score}%; background:{report.summary.assurance_score >= 95 ? 'var(--green)' : report.summary.assurance_score >= 70 ? 'var(--amber)' : 'var(--red)'};"
        ></div>
      </div>
      <div class="kpi-sub">
        ストーリー {report.summary.total_stories} · 要件 {report.summary.total_reqs} · 仕様 {report.summary.total_specs} · ADR {report.summary.total_adrs}
      </div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-head">
        <span class="kpi-lbl">{GLOSSARY.ruleCompliance.label} <HelpTooltip text={GLOSSARY.ruleCompliance.help} label="記述ルール準拠の説明" /></span>
        <Icon
          name={report.summary.ears_valid_specs === report.summary.total_specs ? 'check-circle' : 'x-circle'}
          size={15}
          class={report.summary.ears_valid_specs === report.summary.total_specs ? 'ico-ok' : 'ico-ng'}
        />
      </div>
      <div class="kpi-num">
        {report.summary.ears_valid_specs} <span class="kpi-den">/ {report.summary.total_specs}</span>
      </div>
      <div class="progress-track">
        <div
          class="progress-fill"
          style="width:{pct(report.summary.ears_valid_specs, report.summary.total_specs)}%; background:{report.summary.ears_valid_specs === report.summary.total_specs ? 'var(--green)' : 'var(--red)'};"
        ></div>
      </div>
      <div class="kpi-sub">構造化フィールド＋曖昧語ゼロ</div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-head">
        <span class="kpi-lbl">{GLOSSARY.implCoverage.label} <HelpTooltip text={GLOSSARY.implCoverage.help} label="実装カバレッジの説明" /></span>
        <Icon name="code" size={15} class="ico-muted" />
      </div>
      <div class="kpi-num">
        {report.summary.impl_covered} <span class="kpi-den">/ {report.summary.total_specs}</span>
      </div>
      <div class="progress-track">
        <div
          class="progress-fill"
          style="width:{pct(report.summary.impl_covered, report.summary.total_specs)}%; background:{report.summary.impl_covered === report.summary.total_specs ? 'var(--blue)' : 'var(--amber)'};"
        ></div>
      </div>
      <div class="kpi-sub">@relation 実装シンボル抽出済</div>
    </div>

    <div class="kpi-tile">
      <div class="kpi-head">
        <span class="kpi-lbl">{GLOSSARY.testAssurance.label} <HelpTooltip text={GLOSSARY.testAssurance.help} label="テスト実測保証の説明" align="right" /></span>
        <Icon
          name={report.live_run_status === 'running' ? 'loader' : 'flask'}
          size={15}
          class={report.live_run_status === 'running' ? 'ico-warn spin' : report.summary.live_tests_failed > 0 ? 'ico-ng' : report.summary.live_tests_passed > 0 ? 'ico-ok' : 'ico-muted'}
        />
      </div>
      <div class="kpi-num">
        {report.summary.live_tests_passed} <span class="kpi-den">/ {report.summary.live_tests_total}</span>
      </div>
      <div class="progress-track">
        <div
          class="progress-fill"
          style="width:{pct(report.summary.live_tests_passed, report.summary.live_tests_total)}%; background:{report.summary.live_tests_failed > 0 ? 'var(--red)' : 'var(--green)'};"
        ></div>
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

  <!-- Time-Series Score Trend & Top 3 High-ROI Next Best Actions (Issue #26) -->
  <section class="trends-actions-grid" data-testid="assurance-trends-actions">
    <div class="insight-card trend-card">
      <div class="insight-head">
        <span class="insight-title">
          <Icon name="bar-chart" size={14} class="ico-muted" />
          品質保証スコア推移
        </span>
        <div class="trend-meta">
          {#if trends && trends.snapshots.length >= 2}
            <span
              class="delta-pill {trends.delta > 0 ? 'up' : trends.delta < 0 ? 'down' : 'flat'}"
              title="直近スナップショットとの差分"
            >
              {formatDelta(trends.delta)}
            </span>
          {/if}
          <span class="muted tiny-txt">{trends?.snapshots.length ?? 0} 件記録</span>
        </div>
      </div>

      {#if sparkPoints.length >= 2}
        <div class="spark-wrap">
          <svg viewBox="0 0 240 54" class="spark-svg" role="img" aria-label="品質保証スコア時系列グラフ">
            <polygon points={sparkArea} class="spark-area" />
            <polyline points={sparkPolyline} class="spark-line" />
            {#each sparkPoints as pt (pt.snap.id)}
              <circle cx={pt.x} cy={pt.y} r="3" class="spark-dot">
                <title>{pt.snap.assurance_score.toFixed(1)}% ({pt.snap.commit_sha || 'local'} · {shortDate(pt.snap.recorded_at)})</title>
              </circle>
            {/each}
          </svg>
          <div class="spark-foot">
            <span class="muted tiny-txt">
              最古: {sparkPoints[0].snap.assurance_score.toFixed(1)}% ({sparkPoints[0].snap.commit_sha ? sparkPoints[0].snap.commit_sha.slice(0, 7) : shortDate(sparkPoints[0].snap.recorded_at)})
            </span>
            <span class="muted tiny-txt">
              最新: <strong>{sparkPoints[sparkPoints.length - 1].snap.assurance_score.toFixed(1)}%</strong> ({sparkPoints[sparkPoints.length - 1].snap.commit_sha ? sparkPoints[sparkPoints.length - 1].snap.commit_sha.slice(0, 7) : shortDate(sparkPoints[sparkPoints.length - 1].snap.recorded_at)})
            </span>
          </div>
        </div>
      {:else if sparkPoints.length === 1}
        <div class="trend-empty muted">
          初回スナップショット（{sparkPoints[0].snap.assurance_score.toFixed(1)}%）を記録済です。次回のテスト再実行または <code>-self-check</code> で推移グラフが表示されます。
        </div>
      {:else}
        <div class="trend-empty muted">
          テスト再実行または <code>-self-check</code> を実行すると、コミットごとの品質スコア推移が自動で蓄積されます。
        </div>
      {/if}
    </div>

    <div class="insight-card actions-card">
      <div class="insight-head">
        <span class="insight-title">
          <Icon name="zap" size={14} class={isHealthy ? 'ico-ok' : 'ico-warn'} />
          高 ROI「次の一手」改善アクション
        </span>
        <span class="muted tiny-txt">{isHealthy ? '100% 達成' : `Top ${nextActions.length}`}</span>
      </div>

      {#if isHealthy && nextActions.length === 0}
        <div class="healthy-banner" data-testid="assurance-healthy-banner">
          <Icon name="check-circle" size={16} class="ico-ok" />
          <div>
            <strong>全仕様 100% 品質保証を達成中</strong>
            <div class="muted tiny-txt">優先対応が必要な未カバー・EARS 違反・失敗テストはありません。</div>
          </div>
        </div>
      {:else if nextActions.length === 0}
        <div class="trend-empty muted">改善候補となる仕様がまだ登録されていません。</div>
      {:else}
        <div class="action-list">
          {#each nextActions as act (act.spec_key + ':' + act.category)}
            <button
              type="button"
              class="action-item"
              data-testid="next-best-action"
              onclick={() => onOpenSpec(act.spec_key)}
            >
              <span class="rank-badge">#{act.rank}</span>
              <div class="action-body">
                <div class="action-top">
                  <code class="action-key">{act.spec_key}</code>
                  <span class="action-title">{act.title}</span>
                  <span class="impact-pill">+{act.impact_points.toFixed(1)}pt</span>
                  {#if act.unlocks_full_req}
                    <span class="unlock-pill">REQ 100%</span>
                  {/if}
                </div>
                <div class="action-reason muted">{act.reason}</div>
              </div>
              <Icon name="arrow-right" size={13} class="ico-muted action-arrow" />
            </button>
          {/each}
        </div>
      {/if}
    </div>
  </section>

  {#if report.orphan_keys.length > 0}
    <div class="orphan-alert">
      <Icon name="alert-triangle" size={15} />
      <span><strong>孤立 @relation タグ検出:</strong> {report.orphan_keys.join(', ')}（対応する仕様が未登録です）</span>
    </div>
  {/if}

  {#if (report.summary.drift_warning_specs ?? 0) > 0}
    <div class="drift-alert" role="status" data-testid="assurance-drift-banner">
      <div class="drift-alert-left">
        <Icon name="alert-triangle" size={15} class="ico-warn" />
        <span>
          <strong>仕様ドリフト疑い ({report.summary.drift_warning_specs}件):</strong>
          仕様更新以降に実装コードのみが複数回更新された、または未記載変更が未解消の仕様があります。
        </span>
      </div>
      <button
        type="button"
        class="btn ghost small"
        onclick={() => {
          statusFilter = statusFilter === 'drift' ? 'all' : 'drift';
          viewMode = 'list';
        }}
      >
        {statusFilter === 'drift' ? 'すべて表示' : 'ドリフト疑いを絞り込む'}
      </button>
    </div>
  {/if}

  <!-- Filter & Expand Controls -->
  <div class="chain-toolbar">
    <div class="search-wrap toolbar-search">
      <Icon name="search" size={14} class="search-ico" />
      <input
        type="text"
        bind:value={searchText}
        placeholder="STORY / REQ / SPEC キー・タイトル・機能領域で絞り込み"
      />
    </div>
    <div class="toolbar-right">
      <div class="segmented">
        {#each [
          { id: 'all', label: 'すべて' },
          { id: 'verified', label: '整合済' },
          { id: 'static_ok', label: '静的OK' },
          { id: 'warning', label: '要確認' },
          { id: 'failed', label: '不整合' },
          {
            id: 'drift',
            label:
              (report.summary.drift_warning_specs ?? 0) > 0
                ? `ドリフト疑い (${report.summary.drift_warning_specs})`
                : 'ドリフト疑い',
          },
        ] as opt (opt.id)}
          <button
            class="seg-btn {statusFilter === opt.id ? 'active' : ''}"
            onclick={() => (statusFilter = opt.id as typeof statusFilter)}
          >
            {opt.label}
          </button>
        {/each}
      </div>
      <div class="segmented" role="tablist" aria-label="表示切替">
        <button
          class="seg-btn seg-icon {viewMode === 'graph' ? 'active' : ''}"
          onclick={() => (viewMode = 'graph')}
        >
          <Icon name="network" size={13} />
          全体グラフ
        </button>
        <button
          class="seg-btn seg-icon {viewMode === 'list' ? 'active' : ''}"
          onclick={() => (viewMode = 'list')}
        >
          <Icon name="list" size={13} />
          リスト
        </button>
      </div>
      {#if viewMode === 'list'}
        <div class="expand-controls">
          <button class="btn ghost small" onclick={() => setAllExpanded(true)}>
            <Icon name="chevrons-up-down" size={13} />
            展開
          </button>
          <button class="btn ghost small" onclick={() => setAllExpanded(false)}>折りたたむ</button>
        </div>
      {/if}
    </div>
  </div>

  <!-- End-to-End Assurance Chain: Bird's-Eye Node Graph OR Flat List -->
  {#if filteredReqs.length === 0 && filteredUnlinked.length === 0}
    <div class="card muted">条件に一致する要件・仕様はありません。</div>
  {:else if viewMode === 'graph'}
    <AssuranceGraph
      {report}
      requirements={filteredReqs}
      unlinkedSpecs={filteredUnlinked}
      {onOpenSpec}
    />
  {:else}
    {#snippet renderReqGroup(rq: ReqAssurance)}
      {@const rqIcon = statusIcon(rq.health_status)}
      <section class="req-group">
        <div class="req-header">
          <div class="req-title-block">
            <Icon name="target" size={15} class="ico-muted" />
            <span class="req-key">{rq.req.key}</span>
            <h3 class="req-title">{rq.req.title}</h3>
            {#if rq.req.component}
              <span class="meta-tag">{featureLabel(rq.req.component)}</span>
            {/if}
          </div>
          <div class="req-meta-right">
            {#each rq.adrs as adr (adr.key)}
              <button class="adr-chip" onclick={() => onOpenSpec(adr.key)} title={adr.title}>
                <Icon name="scale" size={12} />
                {adr.key}
              </button>
            {/each}
            <div class="req-progress" title="{rq.passed_specs}/{rq.total_specs} 件の仕様が整合済">
              <div class="progress-track req-bar">
                <div
                  class="progress-fill"
                  style="width:{pct(rq.passed_specs, rq.total_specs)}%; background:{rq.health_status === 'failed' ? 'var(--red)' : rq.health_status === 'warning' ? 'var(--amber)' : 'var(--green)'};"
                ></div>
              </div>
              <span class="req-ratio">
                <Icon name={rqIcon.name} size={13} class={rqIcon.cls} />
                {rq.passed_specs}/{rq.total_specs}
              </span>
            </div>
          </div>
        </div>

        {#if rq.req.body_md}
          <div class="req-desc">
            {@html renderMarkdown(rq.req.body_md.replace(/^##\s*背景・目的\s*/m, '').trim())}
          </div>
        {/if}

        <div class="spec-list">
          {#each rq.specs as sp (sp.spec.key)}
            {@const isOpen = !!expandedSpecs[sp.spec.key]}
            {@const spIcon = statusIcon(sp.assurance_status)}
            {@const tm = testMetric(sp)}
            <div class="spec-row-wrap" class:open={isOpen}>
              <div class="spec-row">
                <button class="spec-toggle" onclick={() => toggleSpec(sp.spec.key)} aria-expanded={isOpen}>
                  <Icon name={isOpen ? 'chevron-down' : 'chevron-right'} size={14} class="ico-muted" />
                  <Icon name={spIcon.name} size={15} class={spIcon.cls} />
                  <span class="spec-key-text">{sp.spec.key}</span>
                  <span class="spec-title">{sp.spec.title}</span>
                  {#if sp.spec.component}
                    <span class="meta-tag">{featureLabel(sp.spec.component)}</span>
                  {/if}
                </button>
                <div class="spec-row-right">
                  <span class="metric-chip" title="受け入れ条件数">
                    <Icon name="file-code" size={13} class={sp.ears.valid ? 'ico-muted' : 'ico-ng'} />
                    {sp.ears.clauses.length}
                  </span>
                  <span class="metric-chip" title="実装証跡数">
                    <Icon name="code" size={13} class={sp.implementations.length > 0 ? 'ico-muted' : 'ico-warn'} />
                    {sp.implementations.length}
                  </span>
                  <span class="metric-chip {tm.cls}" title="テスト保証の結果">
                    <Icon name="flask" size={13} />
                    {tm.text}
                  </span>
                  {#if sp.drift?.status === 'warning'}
                    <span
                      class="badge warn drift-badge"
                      data-testid="spec-drift-badge-{sp.spec.key}"
                      title={sp.drift.reasons?.join(' / ') || '仕様ドリフト疑い'}
                    >
                      <Icon name="alert-triangle" size={11} />
                      ドリフト疑い{sp.drift.impl_commits_since_spec > 0 ? ` (${sp.drift.impl_commits_since_spec}件)` : ''}
                    </span>
                  {/if}
                  {#if sp.latest_pr_check}
                    <span
                      class="badge {sp.latest_pr_check.verdict === 'consistent' ? 'ok' : sp.latest_pr_check.verdict === 'inconsistent' ? 'ng' : 'warn'}"
                    >
                      <Icon name="git-pull-request" size={11} />
                      #{sp.latest_pr_check.pr_number}
                    </span>
                  {/if}
                  <button class="btn ghost small" onclick={() => onOpenSpec(sp.spec.key)} title="仕様一覧で開く">
                    <Icon name="external-link" size={12} />
                    詳細
                  </button>
                </div>
              </div>

              {#if isOpen}
                <div class="spec-drawer">
                  {#if sp.drift?.status === 'warning'}
                    <div class="drift-detail-box" data-testid="spec-drift-detail-{sp.spec.key}">
                      <div class="drift-detail-head">
                        <Icon name="alert-triangle" size={14} class="ico-warn" />
                        <strong>仕様ドリフト疑い</strong>
                        {#if sp.drift.impl_commits_since_spec > 0}
                          <span class="badge warn">実装先行 +{sp.drift.impl_commits_since_spec} コミット</span>
                        {/if}
                      </div>
                      {#if sp.drift.reasons?.length}
                        <ul class="drift-reason-list">
                          {#each sp.drift.reasons as reason, idx (idx)}
                            <li>{reason}</li>
                          {/each}
                        </ul>
                      {/if}
                      {#if sp.drift.drifted_files?.length}
                        <div class="drift-files-row">
                          <span class="muted">先行変更コード:</span>
                          {#each sp.drift.drifted_files as f (f)}
                            <code>{f}</code>
                          {/each}
                        </div>
                      {/if}
                    </div>
                  {/if}
                  <EarsCardList lint={sp.ears} acCoverage={sp.ac_coverage} compact={true} />
                  <EvidencePanel implementations={sp.implementations} tests={sp.tests} />
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </section>
    {/snippet}

    <div class="list-scroll-area" data-testid="assurance-list-view">
    {#each filteredStories as st (st.story.key)}
      {@const stIcon = statusIcon(st.health_status)}
      <section class="story-group" data-testid="story-group-{st.story.key}">
        <div class="story-header">
          <div class="story-title-block">
            <Icon name="users" size={16} class="ico-warn" />
            <span class="story-key">{st.story.key}</span>
            <h3 class="story-title">{st.story.title}</h3>

          </div>
          <div class="req-meta-right">
            <div class="req-progress" title="{st.passed_specs}/{st.total_specs} 件の仕様が整合済">
              <div class="progress-track req-bar">
                <div
                  class="progress-fill"
                  style="width:{pct(st.passed_specs, st.total_specs)}%; background:{st.health_status === 'failed' ? 'var(--red)' : st.health_status === 'warning' ? 'var(--amber)' : 'var(--green)'};"
                ></div>
              </div>
              <span class="req-ratio">
                <Icon name={stIcon.name} size={13} class={stIcon.cls} />
                {st.passed_specs}/{st.total_specs}
              </span>
            </div>
            <button class="btn ghost small" onclick={() => onOpenSpec(st.story.key)} title="ストーリー詳細を開く">
              <Icon name="external-link" size={12} />
              詳細
            </button>
          </div>
        </div>
        <div class="story-reqs">
          {#each st.requirements as rq (rq.req.key)}
            {@render renderReqGroup(rq)}
          {/each}
        </div>
      </section>
    {/each}

    {#each filteredDirectReqs as rq (rq.req.key)}
      {@render renderReqGroup(rq)}
    {/each}

    {#if filteredUnlinked.length > 0}
      <section class="req-group unlinked-group">
        <div class="req-header">
          <div class="req-title-block">
            <Icon name="alert-triangle" size={15} class="ico-warn" />
            <span class="req-key">UNLINKED</span>
            <h3 class="req-title">REQ 未接続の仕様 ({filteredUnlinked.length}件)</h3>
          </div>
          <span class="badge warn">REQ リンク未設定</span>
        </div>
        <div class="spec-list">
          {#each filteredUnlinked as sp (sp.spec.key)}
            {@const isOpen = !!expandedSpecs[sp.spec.key]}
            {@const spIcon = statusIcon(sp.assurance_status)}
            {@const tm = testMetric(sp)}
            <div class="spec-row-wrap" class:open={isOpen}>
              <div class="spec-row">
                <button class="spec-toggle" onclick={() => toggleSpec(sp.spec.key)} aria-expanded={isOpen}>
                  <Icon name={isOpen ? 'chevron-down' : 'chevron-right'} size={14} class="ico-muted" />
                  <Icon name={spIcon.name} size={15} class={spIcon.cls} />
                  <span class="spec-key-text">{sp.spec.key}</span>
                  <span class="spec-title">{sp.spec.title}</span>
                </button>
                <div class="spec-row-right">
                  <span class="metric-chip"><Icon name="file-code" size={13} /> {sp.ears.clauses.length}</span>
                  <span class="metric-chip"><Icon name="code" size={13} /> {sp.implementations.length}</span>
                  <span class="metric-chip {tm.cls}"><Icon name="flask" size={13} /> {tm.text}</span>
                  {#if sp.drift?.status === 'warning'}
                    <span
                      class="badge warn drift-badge"
                      title={sp.drift.reasons?.join(' / ') || '仕様ドリフト疑い'}
                    >
                      <Icon name="alert-triangle" size={11} />
                      ドリフト疑い
                    </span>
                  {/if}
                  <button class="btn ghost small" onclick={() => onOpenSpec(sp.spec.key)}>
                    <Icon name="external-link" size={12} />
                    詳細
                  </button>
                </div>
              </div>
              {#if isOpen}
                <div class="spec-drawer">
                  <EarsCardList lint={sp.ears} acCoverage={sp.ac_coverage} compact={true} />
                  <EvidencePanel implementations={sp.implementations} tests={sp.tests} />
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </section>
    {/if}
    </div>
  {/if}
{/if}
</div>

<style>
  .assurance-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }
  .assurance-header {
    margin-bottom: 12px;
    padding-bottom: 8px;
    flex-shrink: 0;
  }
  .list-scroll-area {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .subtitle {
    font-size: 12px;
    margin-top: 3px;
  }
  .loading-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .charter-card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    padding: 10px 16px;
    margin-bottom: 12px;
    flex-shrink: 0;
  }
  .charter-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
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
    font-size: 16px;
    font-weight: 600;
  }
  .charter-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .purpose-text {
    margin: 4px 0 0;
    font-size: 13px;
    line-height: 1.5;
    color: var(--text-sec);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .purpose-text.expanded {
    white-space: normal;
  }
  .box-label {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
    margin-bottom: 8px;
  }
  .charter-grid {
    display: grid;
    grid-template-columns: 1.2fr 1fr 1fr;
    gap: 12px;
    margin-top: 12px;
    padding-top: 12px;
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
    border-radius: var(--r-sm);
    padding: 12px 16px;
  }
  .persona-list,
  .bullet-list {
    margin: 0;
    padding-left: 16px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
    line-height: 1.5;
  }
  .persona-list li {
    display: flex;
    flex-direction: column;
    gap: 2px;
    list-style: none;
    margin-left: -16px;
    padding-bottom: 6px;
    border-bottom: 1px solid var(--border);
  }
  .persona-list li:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }
  .persona-list strong {
    color: var(--text);
    font-size: 13px;
  }
  .persona-list span {
    color: var(--muted);
    font-size: 12px;
  }
  .bullet-list li {
    color: var(--text-sec);
  }
  .small-txt {
    font-size: 12px;
    margin: 0;
  }

  .kpi-strip {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 12px;
    margin-bottom: 12px;
    flex-shrink: 0;
  }
  @media (max-width: 960px) {
    .kpi-strip {
      grid-template-columns: repeat(2, 1fr);
    }
  }
  .kpi-tile {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    padding: 10px 14px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .kpi-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .kpi-lbl {
    font-size: 12px;
    font-weight: 500;
    color: var(--muted);
  }
  .kpi-num {
    font-size: 24px;
    font-weight: 600;
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  .kpi-den {
    font-size: 14px;
    font-weight: 500;
    color: var(--muted);
  }
  .kpi-sub {
    font-size: 11px;
    color: var(--muted);
  }

  .orphan-alert {
    display: flex;
    align-items: center;
    gap: 8px;
    background: rgba(248, 81, 73, 0.1);
    border: 1px solid rgba(248, 81, 73, 0.32);
    color: #ffa198;
    padding: 10px 14px;
    border-radius: 7px;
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
  .toolbar-search {
    max-width: 360px;
  }
  .toolbar-right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .segmented {
    display: inline-flex;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 2px;
    gap: 2px;
  }
  .seg-btn {
    background: transparent;
    color: var(--muted);
    border: none;
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .seg-btn:hover {
    color: var(--text);
  }
  .seg-btn.active {
    background: var(--panel-2);
    color: var(--text);
  }
  .seg-icon {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .expand-controls {
    display: flex;
    gap: 6px;
  }

  /* Flat Hairline REQ Group + SPEC List Rows */
  .req-group {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 8px;
    margin-bottom: 14px;
    overflow: hidden;
  }
  .unlinked-group {
    border-color: rgba(245, 158, 11, 0.35);
  }
  .req-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
    background: rgba(255, 255, 255, 0.015);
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
    color: var(--text);
  }
  .req-title {
    margin: 0;
    font-size: 14.5px;
    font-weight: 600;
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
    gap: 8px;
    flex-wrap: wrap;
  }
  .adr-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-family: var(--mono);
    font-size: 11px;
    font-weight: 600;
    background: var(--bg);
    color: var(--text-sec);
    border: 1px solid var(--border);
    padding: 2px 8px;
    border-radius: var(--r-sm);
    cursor: pointer;
  }
  .adr-chip:hover {
    border-color: var(--border-strong);
  }
  .req-progress {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .req-bar {
    width: 56px;
  }
  .req-ratio {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-family: var(--mono);
    font-size: 12px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .req-desc {
    padding: 0 16px 12px;
    font-size: 13px;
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
    border-radius: 4px;
    font-size: 12px;
    color: var(--text-sec);
  }

  .spec-list {
    display: flex;
    flex-direction: column;
  }
  .spec-row-wrap {
    border-top: 1px solid var(--border);
  }
  .spec-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 10px 16px;
    transition: background-color 140ms var(--ease-out);
    flex-wrap: wrap;
  }
  .spec-row:hover {
    background: rgba(238, 240, 245, 0.03);
  }
  .spec-row-wrap.open > .spec-row {
    background: var(--panel-2);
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
  .spec-key-text {
    font-family: var(--mono);
    font-size: 12.5px;
    font-weight: 700;
    color: var(--text);
  }
  .spec-title {
    font-weight: 500;
    font-size: 13.5px;
  }
  .spec-row-right {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }
  .metric-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-family: var(--mono);
    font-size: 12px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .metric-chip.ico-ok {
    color: var(--green);
  }
  .metric-chip.ico-ng {
    color: var(--red);
  }
  .metric-chip.ico-warn {
    color: var(--amber);
  }
  .spec-drawer {
    padding: 14px 18px 16px 38px;
    background: var(--bg);
    border-top: 1px solid var(--border);
  }
  .story-group {
    background: var(--bg-elev);
    border: 1px solid var(--border-strong);
    border-left: 3px solid var(--amber);
    border-radius: 9px;
    margin-bottom: 16px;
    overflow: hidden;
  }
  .story-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
    background: rgba(245, 158, 11, 0.06);
    border-bottom: 1px solid var(--border);
    flex-wrap: wrap;
  }
  .story-title-block {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    min-width: 0;
  }
  .story-key {
    font-family: var(--mono);
    font-size: 12px;
    font-weight: 700;
    color: var(--amber);
  }
  .story-title {
    margin: 0;
    font-size: 14.5px;
    font-weight: 700;
    color: var(--text);
  }
  .story-reqs {
    padding: 12px 14px 2px;
  }
  .drift-alert {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    background: rgba(245, 158, 11, 0.09);
    border: 1px solid rgba(245, 158, 11, 0.35);
    border-radius: 8px;
    padding: 10px 14px;
    margin-bottom: 12px;
    font-size: 13px;
  }
  .drift-alert-left {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .drift-badge {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .drift-detail-box {
    background: rgba(245, 158, 11, 0.08);
    border: 1px solid rgba(245, 158, 11, 0.32);
    border-radius: 8px;
    padding: 10px 12px;
    margin-bottom: 12px;
    font-size: 12.5px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .drift-detail-head {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .drift-reason-list {
    margin: 0;
    padding-left: 18px;
    line-height: 1.5;
  }
  .drift-files-row {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    font-size: 11.5px;
  }
  .drift-files-row code {
    font-family: var(--mono);
    background: var(--bg-elev);
    border: 1px solid var(--border);
    padding: 1px 6px;
    border-radius: 4px;
  }

  .live-stream-panel {
    margin: 0 0 12px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--panel);
    border: 1px solid rgba(245, 158, 11, 0.4);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .live-stream-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .live-stream-title {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: 12.5px;
    font-weight: 600;
  }
  .live-stream-metrics {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .live-stream-log {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--muted);
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--r-sm);
    padding: 6px 8px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .live-stream-line {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .trends-actions-grid {
    display: grid;
    grid-template-columns: minmax(260px, 1fr) minmax(320px, 1.45fr);
    gap: 10px;
    margin-bottom: 10px;
  }
  .insight-card {
    background: var(--surface, var(--card-bg, #111827));
    border: 1px solid var(--border, #263042);
    border-radius: 10px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
  }
  .insight-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .insight-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 700;
  }
  .trend-meta {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .tiny-txt {
    font-size: 11px;
  }
  .delta-pill {
    font-size: 11px;
    font-weight: 700;
    padding: 1px 6px;
    border-radius: 999px;
  }
  .delta-pill.up {
    background: rgba(16, 185, 129, 0.16);
    color: var(--green, #10b981);
  }
  .delta-pill.down {
    background: rgba(239, 68, 68, 0.16);
    color: var(--red, #ef4444);
  }
  .delta-pill.flat {
    background: rgba(148, 163, 184, 0.16);
    color: var(--muted, #94a3b8);
  }
  .spark-wrap {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .spark-svg {
    width: 100%;
    height: 54px;
    display: block;
    overflow: visible;
  }
  .spark-area {
    fill: rgba(59, 130, 246, 0.14);
  }
  .spark-line {
    fill: none;
    stroke: var(--blue, #3b82f6);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .spark-dot {
    fill: var(--blue, #3b82f6);
    stroke: var(--surface, #0f172a);
    stroke-width: 1.5;
  }
  .spark-foot {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .trend-empty {
    font-size: 12px;
    line-height: 1.45;
    padding: 6px 2px;
  }
  .healthy-banner {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border-radius: 8px;
    background: rgba(16, 185, 129, 0.1);
    border: 1px solid rgba(16, 185, 129, 0.25);
    font-size: 12px;
  }
  .action-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .action-item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    text-align: left;
    padding: 7px 9px;
    border-radius: 8px;
    border: 1px solid var(--border, #263042);
    background: transparent;
    color: inherit;
    cursor: pointer;
    transition: border-color 0.15s ease, background 0.15s ease;
  }
  .action-item:hover {
    border-color: var(--blue, #3b82f6);
    background: rgba(59, 130, 246, 0.08);
  }
  .rank-badge {
    font-size: 11px;
    font-weight: 800;
    color: var(--amber, #f59e0b);
    flex-shrink: 0;
    width: 20px;
  }
  .action-body {
    flex: 1;
    min-width: 0;
  }
  .action-top {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    font-size: 12px;
  }
  .action-key {
    font-size: 11px;
    font-weight: 700;
  }
  .action-title {
    font-weight: 600;
  }
  .impact-pill {
    font-size: 10px;
    font-weight: 700;
    padding: 1px 5px;
    border-radius: 999px;
    background: rgba(16, 185, 129, 0.15);
    color: var(--green, #10b981);
  }
  .unlock-pill {
    font-size: 10px;
    font-weight: 700;
    padding: 1px 5px;
    border-radius: 999px;
    background: rgba(59, 130, 246, 0.16);
    color: var(--blue, #3b82f6);
  }
  .action-reason {
    font-size: 11px;
    margin-top: 2px;
    line-height: 1.35;
  }
  :global(.action-arrow) {
    flex-shrink: 0;
  }
  @media (max-width: 860px) {
    .trends-actions-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
