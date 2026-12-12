<script lang="ts">
  import { apiFetch, type ComponentStat } from '../lib/api';

  interface Props {
    onNotify: (msg: string) => void;
    onSelectComponent: (comp: string) => void;
  }
  let { onNotify, onSelectComponent }: Props = $props();

  let stats = $state<ComponentStat[]>([]);

  $effect(() => {
    loadStats();
  });

  export async function loadStats() {
    try {
      stats = await apiFetch<ComponentStat[]>('/api/stats/components');
    } catch (e) {
      onNotify('統計取得失敗: ' + (e as Error).message);
    }
  }

  let totals = $derived.by(() => {
    let specs = 0, ok = 0, warn = 0, ng = 0;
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
</script>

<div class="header">
  <h2>統計・コンポーネント別ツリーマップ</h2>
  <button class="btn secondary" onclick={loadStats}>更新</button>
</div>

<div class="kpi-row">
  <div class="kpi-card"><div class="muted">仕様数 (SPEC)</div><div class="kpi-val">{totals.specs}</div></div>
  <div class="kpi-card"><div class="muted">整合済</div><div class="kpi-val" style="color:var(--green)">{totals.ok}</div></div>
  <div class="kpi-card"><div class="muted">要確認 (Warning)</div><div class="kpi-val" style="color:var(--amber)">{totals.warn}</div></div>
  <div class="kpi-card"><div class="muted">不整合 (Inconsistent)</div><div class="kpi-val" style="color:var(--red)">{totals.ng}</div></div>
</div>

<div class="card">
  <h3 class="mt-0">コンポーネント別カバレッジ &amp; 整合性マップ</h3>
  <p class="muted mt-0">タイルの面積はアイテム数、色は整合性検証の健全性を表します。クリックで該当コンポーネントの仕様へ移動します。</p>
  <div class="treemap">
    {#if stats.length === 0}
      <p class="muted">データがありません。</p>
    {:else}
      {#each stats as s}
        <button
          class="tile {tileClass(s)}"
          style="flex-grow:{Math.max(1, s.total_items)};"
          onclick={() => onSelectComponent(s.component === '(未分類)' ? '' : s.component)}
        >
          <div>
            <strong>{s.component}</strong>
            <div class="muted" style="font-size:12px;">計 {s.total_items} 件 (REQ:{s.req_count} / SPEC:{s.spec_count})</div>
          </div>
          <div style="font-size:12px;">整合:{s.consistent} / 警告:{s.warning} / 不整合:{s.inconsistent}</div>
        </button>
      {/each}
    {/if}
  </div>
</div>

<style>
  .kpi-row { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; margin-bottom: 16px; }
  .kpi-card { background: var(--panel); border: 1px solid var(--border); border-radius: 8px; padding: 14px; }
  .kpi-val { font-size: 26px; font-weight: 700; margin-top: 4px; }
  .treemap { display: flex; flex-wrap: wrap; gap: 10px; min-height: 220px; }
  .tile {
    text-align: left;
    color: var(--text);
    border-radius: 8px;
    padding: 14px;
    cursor: pointer;
    min-width: 170px;
    min-height: 110px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    border: 1px solid rgba(255,255,255,.12);
    transition: transform .12s;
  }
  .tile:hover { transform: translateY(-2px); }
  .health-ok { background: rgba(34,197,94,.22); }
  .health-warn { background: rgba(230,154,0,.22); }
  .health-ng { background: rgba(239,68,68,.24); }
  .health-none { background: rgba(59,130,246,.16); }
</style>
