<script lang="ts">
  // @relation(SPEC-017)
  import { onMount } from 'svelte';
  import {
    apiFetch,
    type ComponentStat,
    type FlowBottleneckReport,
    type StrategyCoverageDiagnostics,
  } from '../lib/api';
  import type { NotifyFn } from '../lib/toast';
  import { featureLabel } from '../lib/features';
  import { GLOSSARY } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    initialView?: string;
    onRouteChange?: (patch: { view?: string }, replace?: boolean) => void;
    onNotify: NotifyFn;
    onSelectComponent: (comp: string) => void;
    onOpenDiscovery?: () => void;
  }
  let {
    initialView = '',
    onRouteChange,
    onNotify,
    onSelectComponent,
    onOpenDiscovery,
  }: Props = $props();

  type SubView = 'coverage' | 'flow';
  let subView = $state<SubView>('coverage');

  function switchSubView(next: SubView) {
    if (subView === next) return;
    subView = next;
    onRouteChange?.({ view: next === 'flow' ? 'flow' : '' });
  }

  $effect(() => {
    const next: SubView = initialView === 'flow' ? 'flow' : 'coverage';
    if (subView !== next) {
      subView = next;
    }
  });

  let stats = $state<ComponentStat[]>([]);
  let diagnostics = $state<StrategyCoverageDiagnostics | null>(null);
  let flow = $state<FlowBottleneckReport | null>(null);

  onMount(() => {
    void loadStats();
  });

  export async function loadStats() {
    try {
      const [compStats, diag, fData] = await Promise.all([
        apiFetch<ComponentStat[]>('/api/stats/components'),
        apiFetch<StrategyCoverageDiagnostics>('/api/strategy/coverage-diagnostics').catch(
          () => null,
        ),
        apiFetch<FlowBottleneckReport>('/api/analytics/flow').catch(() => null),
      ]);
      stats = compStats;
      diagnostics = diag;
      flow = fData;
    } catch (e) {
      onNotify('統計取得失敗: ' + (e as Error).message, 'error');
    }
  }

  let totals = $derived.by(() => {
    let specs = 0,
      ok = 0,
      warn = 0,
      ng = 0;
    for (const s of stats) {
      specs += s.spec_count;
      ok += s.consistent;
      warn += s.warning;
      ng += s.inconsistent;
    }
    return { specs, ok, warn, ng };
  });

  function tileClass(s: ComponentStat): string {
    if (s.inconsistent > 0) return 'health-ng';
    if (s.warning > 0) return 'health-warn';
    if (s.consistent > 0) return 'health-ok';
    return 'health-none';
  }

  function pct(n: number, total: number): number {
    if (total <= 0) return 0;
    return Math.min(100, Math.max(0, (n / total) * 100));
  }
</script>

<div class="stats-shell">
  <div class="header stats-header">
    <h2>
      <Icon name="bar-chart" size={20} class="ico-muted" />
      {GLOSSARY.navStats.label}
      <HelpTooltip text={GLOSSARY.navStats.help} label="カバレッジ分析の説明" align="left" />
    </h2>
    <div class="subview-actions">
      <div class="mode-segmented" role="tablist" aria-label="分析表示切替">
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'coverage'}
          class="mode-seg-btn {subView === 'coverage' ? 'active' : ''}"
          onclick={() => switchSubView('coverage')}
          data-testid="coverage-subtab-btn"
        >
          カバレッジ・戦略ギャップ
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={subView === 'flow'}
          class="mode-seg-btn {subView === 'flow' ? 'active' : ''}"
          onclick={() => switchSubView('flow')}
          data-testid="flow-subtab-btn"
        >
          開発フロー・ボトルネック
        </button>
      </div>
      {#if onOpenDiscovery}
        <button
          type="button"
          class="btn ghost small"
          data-testid="stats-open-discovery-btn"
          onclick={onOpenDiscovery}
        >
          <Icon name="compass" size={13} />
          市場・価値診断へ
        </button>
      {/if}
      <button class="btn secondary small" onclick={loadStats}>
        <Icon name="refresh" size={14} />
        更新
      </button>
    </div>
  </div>

  <div class="pane-scroll">
    {#if subView === 'coverage'}
      <div class="kpi-row">
        <div class="kpi-card">
          <span class="kpi-lbl muted">仕様数</span>
          <span class="kpi-val">{totals.specs}</span>
        </div>
        <div class="kpi-card">
          <span class="kpi-lbl muted">整合済</span>
          <span class="kpi-val" style="color:var(--green)">{totals.ok}</span>
        </div>
        <div class="kpi-card">
          <span class="kpi-lbl muted">要確認</span>
          <span class="kpi-val" style="color:var(--amber)">{totals.warn}</span>
        </div>
        <div class="kpi-card">
          <span class="kpi-lbl muted">不整合</span>
          <span class="kpi-val" style="color:var(--red)">{totals.ng}</span>
        </div>
      </div>

      <div class="card">
        <h3 class="mt-0 section-h3">
          <Icon name="layers" size={15} class="ico-muted" />
          機能領域別カバレッジ &amp; 健全性
        </h3>
        <p class="muted mt-0" style="font-size: var(--text-sm);">
          タイルの幅はアイテム数、バーは整合性検証の比率を表します。クリックで該当する機能領域の仕様一覧へ移動します。
        </p>
        <div class="treemap">
          {#if stats.length === 0}
            <p class="muted mb-0">データがありません。</p>
          {:else}
            {#each stats as s (s.component)}
              {@const checkedTotal = s.consistent + s.warning + s.inconsistent}
              <button
                class="tile {tileClass(s)}"
                style="flex-grow:{Math.max(1, s.total_items)};"
                onclick={() => onSelectComponent(s.component === '(未分類)' ? '' : s.component)}
              >
                <div class="tile-top">
                  <span class="tile-name">
                    <Icon name="folder" size={14} class="ico-muted" />
                    {featureLabel(s.component)}
                  </span>
                  <span class="tile-count">{s.total_items}件</span>
                </div>
                <div class="tile-meta-row">
                  <span class="muted" style="font-size: var(--text-xs);">
                    REQ {s.req_count} · SPEC {s.spec_count}
                  </span>
                  {#if checkedTotal > 0}
                    <span class="tile-pct {s.inconsistent > 0 ? 'ico-ng' : s.warning > 0 ? 'ico-warn' : 'muted'}">
                      {Math.round((s.consistent / checkedTotal) * 100)}%
                    </span>
                  {/if}
                </div>
                <div class="tile-foot">
                  <div class="ratio-bar">
                    {#if checkedTotal > 0}
                      <div class="seg-ok" style="width:{pct(s.consistent, checkedTotal)}%"></div>
                      <div class="seg-warn" style="width:{pct(s.warning, checkedTotal)}%"></div>
                      <div class="seg-ng" style="width:{pct(s.inconsistent, checkedTotal)}%"></div>
                    {/if}
                  </div>
                  <div class="tile-metrics">
                    <span class="ico-ok"><Icon name="check-circle" size={12} /> {s.consistent}</span>
                    <span class="ico-warn"><Icon name="alert-triangle" size={12} /> {s.warning}</span>
                    <span class="ico-ng"><Icon name="x-circle" size={12} /> {s.inconsistent}</span>
                  </div>
                </div>
              </button>
            {/each}
          {/if}
        </div>
      </div>

      {#if diagnostics}
        {@const hasGapDetails =
          (diagnostics.github_configured && diagnostics.unlinked_milestones.length > 0) ||
          diagnostics.unstarted_strategies.length > 0}
        <div class="card compact-diag-card" data-testid="strategy-coverage-diagnostics">
          <div class="diag-head">
            <h3 class="mt-0 mb-0 section-h3">
              <Icon name="target" size={15} class="ico-muted" />
              戦略カバレッジ・ギャップ診断
              <HelpTooltip
                text="戦略テーマ／ユーザーストーリーから仕様・マイルストーンまでの接続漏れと、戦略未紐づけの野良マイルストーンを自動検出します。"
                label="戦略カバレッジ診断の説明"
                align="left"
              />
            </h3>
            <div class="diag-pills">
              <span class="badge neutral">対象戦略: {diagnostics.summary.total_strategies}件</span>
              <span class="badge {diagnostics.summary.unstarted_strategies > 0 ? 'warn' : 'ok'}">
                未着手ギャップ: {diagnostics.summary.unstarted_strategies}件
              </span>
              <span
                class="badge {diagnostics.summary.unlinked_milestones_count > 0 ? 'warn' : 'ok'}"
              >
                戦略未紐づけマイルストーン: {diagnostics.summary.unlinked_milestones_count}件
              </span>
            </div>
          </div>

          {#if hasGapDetails}
            <div class="diag-grid mt-8">
              {#if diagnostics.github_configured && diagnostics.unlinked_milestones.length > 0}
                <div class="diag-box">
                  <div class="diag-box-title">戦略未紐づけのマイルストーン</div>
                  <ul class="diag-list">
                    {#each diagnostics.unlinked_milestones as m (m.number)}
                      <li>
                        <span class="badge warn">#{m.number}</span>
                        <strong>{m.title}</strong>
                        <span class="muted">
                          ({m.planning_mode === 'time_boxed' ? '計画線先行' : '機能先行'})
                        </span>
                      </li>
                    {/each}
                  </ul>
                </div>
              {/if}
              {#if diagnostics.unstarted_strategies.length > 0}
                <div class="diag-box">
                  <div class="diag-box-title">仕様・マイルストーン未着手の戦略領域</div>
                  <ul class="diag-list">
                    {#each diagnostics.unstarted_strategies as st (st.key)}
                      <li>
                        <span class="badge neutral mono">{st.key}</span>
                        <strong>{st.title}</strong>
                        {#if st.missing_specs}
                          <span class="badge warn">仕様未定義</span>
                        {/if}
                        {#if st.missing_milestones}
                          <span class="badge warn">マイルストーン未紐づけ</span>
                        {/if}
                      </li>
                    {/each}
                  </ul>
                </div>
              {/if}
            </div>
          {:else}
            <p class="muted small-p mt-8">
              {diagnostics.github_configured
                ? '未着手の戦略ギャップおよび戦略未紐づけマイルストーンはありません。'
                : '未着手の戦略ギャップはありません（GitHub 連携またはモック有効時にマイルストーン整合も診断します）。'}
            </p>
          {/if}
        </div>
      {/if}
    {:else if flow}
      <div class="card" data-testid="flow-bottleneck-section">
        <div class="flow-head">
          <div>
            <h3 class="mt-0 mb-0 section-h3">
              <Icon name="clock" size={15} class="ico-muted" />
              開発フロー・ボトルネック分析
            </h3>
            <p class="muted mt-4 mb-0" style="font-size: var(--text-xs);">
              プロセス段階・機能領域単位のリードタイムと手戻り傾向（個人単位の査定指標は含みません）
            </p>
          </div>
          <div class="flow-badges">
            {#if flow.mock_mode}
              <span class="badge warn">モックデータ</span>
            {/if}
            {#if flow.focus_stage.includes('順調')}
              <span class="badge ok">{flow.focus_stage}</span>
            {:else}
              <span class="badge info">最重点ボトルネック: {flow.focus_stage}</span>
            {/if}
          </div>
        </div>

        <div class="stage-grid mt-12">
          {#each flow.stages as st (st.stage_key)}
            <div class="stage-card stage-{st.status}">
              <div class="stage-top">
                <strong>{st.label}</strong>
                <span
                  class="badge {st.status === 'bottleneck' ? 'ng' : st.status === 'warn' ? 'warn' : 'ok'}"
                >
                  {st.status === 'bottleneck' ? '滞留' : st.status === 'warn' ? '注意' : '順調'}
                </span>
              </div>
              <div class="muted" style="font-size:var(--text-xs);">{st.description}</div>
              <div class="stage-metrics">
                <span>中央値 <strong>{st.median_hours}h</strong></span>
                <span class="muted">P75: {st.p75_hours}h (n={st.sample_count})</span>
              </div>
            </div>
          {/each}
        </div>

        {#if flow.bottlenecks.length === 0}
          <div class="rework-insight mt-12">
            <Icon name="check-circle" size={13} class="ico-ok" />
            <span>現在 3日以上滞留している Issue / PR はありません。</span>
          </div>
        {:else}
          <div class="flow-subcard mt-12">
            <h4 class="mt-0 mb-8">現在のボトルネック Top 3</h4>
            <div class="bn-list">
              {#each flow.bottlenecks as bn (bn.ref)}
                <div class="bn-row">
                  <div class="bn-top">
                    <span class="badge {bn.kind === 'pr' ? 'warn' : 'info'}">{bn.ref}</span>
                    <span class="badge ng">滞留 {bn.stalled_days}日</span>
                    <span class="badge neutral">{featureLabel(bn.component)}</span>
                    <span class="badge neutral">{bn.stage}</span>
                  </div>
                  <div class="bn-title">
                    {#if bn.html_url}
                      <a href={bn.html_url} target="_blank" rel="noopener noreferrer">{bn.title}</a>
                    {:else}
                      {bn.title}
                    {/if}
                  </div>
                  <div class="muted" style="font-size: var(--text-xs);">{bn.reason}</div>
                </div>
              {/each}
            </div>
          </div>
        {/if}

        <div class="flow-subcard mt-12">
          <h4 class="mt-0 mb-8">機能領域別ボトルネック &amp; 手戻り分析</h4>
          <table class="flow-table">
            <thead>
              <tr>
                <th>機能領域</th>
                <th>仕様数</th>
                <th>平均リード</th>
                <th>手戻り</th>
                <th>検証NG率</th>
                <th>状態</th>
              </tr>
            </thead>
            <tbody>
              {#each flow.by_component as cm (cm.component)}
                <tr class="flow-tr" onclick={() => onSelectComponent(cm.component)}>
                  <td><strong>{cm.label}</strong></td>
                  <td>{cm.spec_count}</td>
                  <td>{cm.avg_lead_hours}h</td>
                  <td>{cm.rework_count}回</td>
                  <td>{cm.ng_rate_pct}%</td>
                  <td>
                    <span
                      class="badge {cm.status === 'bottleneck' ? 'ng' : cm.status === 'warn' ? 'warn' : 'ok'}"
                    >
                      {cm.status === 'bottleneck'
                        ? '要改善'
                        : cm.status === 'warn'
                          ? '注意'
                          : '良好'}
                    </span>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
          <div class="rework-insight mt-8">
            <Icon name="info" size={13} class="ico-blue" />
            <span>{flow.quality_rework_summary}</span>
          </div>
        </div>
      </div>
    {:else}
      <div class="card muted">フロー分析データを読み込み中です...</div>
    {/if}
  </div>
</div>

<style>
  .stats-shell {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    width: 100%;
    overflow: hidden;
  }
  .stats-header {
    margin-bottom: 10px;
    padding-bottom: 8px;
    flex-shrink: 0;
  }
  .pane-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .kpi-row {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px 24px;
    padding: 4px 0 10px;
    margin-bottom: 12px;
    border-bottom: 1px solid var(--border);
  }
  .kpi-card {
    display: inline-flex;
    align-items: baseline;
    gap: 8px;
    padding: 0;
    background: transparent;
    border: none;
    min-width: 0;
  }
  .kpi-lbl {
    font-size: var(--text-xs);
    font-weight: 500;
  }
  .kpi-val {
    font-size: var(--text-lg);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .section-h3 {
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .treemap {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .tile {
    text-align: left;
    color: var(--text);
    background: var(--bg);
    border-radius: var(--r-md);
    padding: 12px 14px;
    cursor: pointer;
    min-width: 180px;
    min-height: 92px;
    display: flex;
    flex-direction: column;
    justify-content: flex-start;
    gap: 8px;
    border: 1px solid var(--border);
    transition:
      border-color 140ms var(--ease-out),
      background-color 140ms var(--ease-out);
  }
  .tile-meta-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .tile-pct {
    font-size: var(--text-xs);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .tile:hover {
    background: var(--panel-2);
    border-color: var(--border-strong);
  }
  .tile-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .tile-name {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 700;
    font-size: var(--text-sm);
  }
  .tile-count {
    font-family: var(--sans);
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .tile-foot {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: auto;
  }
  .ratio-bar {
    display: flex;
    height: 5px;
    width: 100%;
    background: rgba(139, 148, 158, 0.16);
    border-radius: 999px;
    overflow: hidden;
  }
  .seg-ok {
    background: var(--green);
  }
  .seg-warn {
    background: var(--amber);
  }
  .seg-ng {
    background: var(--red);
  }
  .tile-metrics {
    display: flex;
    gap: 10px;
    font-family: var(--sans);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .tile-metrics span {
    display: inline-flex;
    align-items: center;
    gap: 3px;
  }
  .health-ok {
    border-color: var(--border);
  }
  .health-warn {
    border-color: rgba(226, 192, 120, 0.55);
    border-left: 3px solid var(--amber);
  }
  .health-ng {
    border-color: rgba(242, 114, 114, 0.55);
    border-left: 3px solid var(--red);
  }
  .health-none {
    border-color: var(--border);
  }
  .subview-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .mode-segmented {
    display: inline-flex;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 2px;
    gap: 2px;
  }
  .mode-seg-btn {
    border: none;
    background: transparent;
    color: var(--muted);
    padding: 4px 10px;
    border-radius: 4px;
    font-size: var(--text-xs);
    cursor: pointer;
  }
  .mode-seg-btn.active {
    background: var(--amber);
    color: #0b0d12;
    font-weight: 600;
  }
  .compact-diag-card {
    margin-top: 12px;
    margin-bottom: 0;
  }
  .diag-head {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
  }
  .diag-pills {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .diag-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    gap: 12px;
  }
  .diag-box {
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px 12px;
    background: rgba(255, 255, 255, 0.02);
  }
  .diag-box-title {
    font-size: var(--text-sm);
    font-weight: 700;
    margin-bottom: 6px;
  }
  .small-p {
    margin: 0;
    font-size: var(--text-xs);
  }
  .diag-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: var(--text-xs);
  }
  .diag-list li {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .flow-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
    flex-wrap: wrap;
  }
  .flow-badges {
    display: flex;
    gap: 6px;
    align-items: center;
    flex-wrap: wrap;
  }
  .stage-grid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 10px;
  }
  .stage-card {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px;
  }
  .stage-card.stage-bottleneck {
    border-color: color-mix(in srgb, var(--red) 60%, var(--border));
  }
  .stage-card.stage-warn {
    border-color: color-mix(in srgb, var(--amber) 60%, var(--border));
  }
  .stage-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 6px;
    margin-bottom: 4px;
    font-size: var(--text-sm);
  }
  .stage-metrics {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    margin-top: 8px;
    font-size: var(--text-xs);
  }
  .flow-subcard {
    background: rgba(255, 255, 255, 0.015);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 12px;
  }
  .bn-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .bn-row {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .bn-top {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .bn-title {
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .flow-table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--text-sm);
  }
  .flow-table th,
  .flow-table td {
    padding: 7px 8px;
    text-align: left;
    border-bottom: 1px solid var(--border);
  }
  .flow-tr {
    cursor: pointer;
  }
  .flow-tr:hover {
    background: var(--panel-hover);
  }
  .rework-insight {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px;
    border-radius: 6px;
    background: rgba(88, 166, 255, 0.06);
    border: 1px solid rgba(88, 166, 255, 0.18);
    font-size: var(--text-xs);
  }
  .mt-4 {
    margin-top: 4px;
  }
  .mt-8 {
    margin-top: 8px;
  }
  .mt-12 {
    margin-top: 12px;
  }
  .mb-8 {
    margin-bottom: 8px;
  }
  @media (max-width: 960px) {
    .stage-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @media (max-width: 860px) {
    .stats-shell {
      overflow: visible;
      flex: none;
    }
    .pane-scroll {
      overflow: visible;
      flex: none;
    }
  }
</style>
