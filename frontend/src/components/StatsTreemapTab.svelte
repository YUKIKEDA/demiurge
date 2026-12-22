<script lang="ts">
  // @relation(SPEC-017)
  import { onMount } from 'svelte';
  import { apiFetch, type ComponentStat } from '../lib/api';
  import type { NotifyFn } from '../lib/toast';
  import { featureLabel } from '../lib/features';
  import { GLOSSARY } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    onNotify: NotifyFn;
    onSelectComponent: (comp: string) => void;
  }
  let { onNotify, onSelectComponent }: Props = $props();

  let stats = $state<ComponentStat[]>([]);
  let loading = $state(false);

  onMount(() => {
    void loadStats();
  });

  export async function loadStats() {
    loading = true;
    try {
      stats = (await apiFetch<ComponentStat[]>('/api/stats/components')) || [];
    } catch (e) {
      onNotify('カバレッジ分析データの取得に失敗しました: ' + (e as Error).message, 'error');
    } finally {
      loading = false;
    }
  }

  let totals = $derived.by(() => {
    let specs = 0;
    let ok = 0;
    let warn = 0;
    let ng = 0;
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
    <button type="button" class="btn secondary small" onclick={loadStats} disabled={loading}>
      <Icon name="refresh" size={14} class={loading ? 'spin' : ''} />
      更新
    </button>
  </div>

  <div class="pane-scroll">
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
          <p class="muted mb-0">{loading ? '読み込み中...' : 'データがありません。'}</p>
        {:else}
          {#each stats as s (s.component)}
            {@const checkedTotal = s.consistent + s.warning + s.inconsistent}
            <button
              type="button"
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
    background: var(--panel-2);
    border-radius: var(--r-md);
    padding: 12px 14px;
    cursor: pointer;
    min-width: 180px;
    min-height: 92px;
    display: flex;
    flex-direction: column;
    justify-content: flex-start;
    gap: 8px;
    border: 1px solid var(--border-strong);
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
    background: var(--panel-3);
    border-color: var(--border-control);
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
    background: rgba(255, 255, 255, 0.12);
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
    border-color: var(--border-strong);
  }
  .health-warn {
    border-color: rgba(226, 192, 120, 0.65);
    border-left: 3px solid var(--amber);
  }
  .health-ng {
    border-color: rgba(242, 114, 114, 0.65);
    border-left: 3px solid var(--red);
  }
  .health-none {
    border-color: var(--border-strong);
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
