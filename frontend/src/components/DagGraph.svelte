<script lang="ts">
  import type { Item, ItemLink } from '../lib/api';

  interface Props {
    current: Item;
    links: ItemLink[];
    onSelectKey: (key: string) => void;
  }

  let { current, links, onSelectKey }: Props = $props();

  let parents = $derived(
    links.filter((l) => l.source_id === current.id).map((l) => ({ key: l.target_key, type: l.link_type }))
  );
  let children = $derived(
    links.filter((l) => l.target_id === current.id).map((l) => ({ key: l.source_key, type: l.link_type }))
  );

  let svgHeight = $derived(Math.max(130, Math.max(parents.length, children.length, 1) * 56 + 24));
  let centerY = $derived(svgHeight / 2);

  function nodeY(index: number, total: number): number {
    if (total <= 1) return centerY;
    const step = (svgHeight - 48) / (total - 1);
    return 24 + index * step;
  }
</script>

<div class="dag-box">
  <div class="dag-title">DAG 依存グラフ（クリックで遷移）</div>
  {#if parents.length === 0 && children.length === 0}
    <p class="muted" style="margin:6px 0 0; font-size:12px;">関連リンクなし</p>
  {:else}
    <svg width="100%" height={svgHeight} viewBox="0 0 640 {svgHeight}">
      <defs>
        <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
          <path d="M 0 0 L 10 5 L 0 10 z" fill="#7d8597" />
        </marker>
      </defs>

      {#each parents as p, i}
        {@const py = nodeY(i, parents.length)}
        <line x1="250" y1={centerY} x2="155" y2={py} stroke="#7d8597" stroke-width="1.5" marker-end="url(#arrow)" />
        <text x="200" y={(centerY + py) / 2 - 4} fill="#a6adbb" font-size="10" text-anchor="middle">{p.type}</text>
        <g class="node" role="button" tabindex="0" onclick={() => onSelectKey(p.key)} onkeydown={(e) => e.key === 'Enter' && onSelectKey(p.key)}>
          <rect x="20" y={py - 16} width="130" height="32" rx="6" fill="#121620" stroke="#58a6ff" stroke-width="1.5" />
          <text x="85" y={py + 4} fill="#eef0f5" font-size="12" font-weight="600" text-anchor="middle">{p.key}</text>
        </g>
      {/each}

      <g>
        <rect x="250" y={centerY - 18} width="140" height="36" rx="6" fill="#181d2a" stroke="#f59e0b" stroke-width="2" />
        <text x="320" y={centerY + 4} fill="#f59e0b" font-size="13" font-weight="700" text-anchor="middle">{current.key}</text>
      </g>

      {#each children as c, i}
        {@const cy = nodeY(i, children.length)}
        <line x1="490" y1={cy} x2="395" y2={centerY} stroke="#7d8597" stroke-width="1.5" marker-end="url(#arrow)" />
        <text x="442" y={(centerY + cy) / 2 - 4} fill="#a6adbb" font-size="10" text-anchor="middle">{c.type}</text>
        <g class="node" role="button" tabindex="0" onclick={() => onSelectKey(c.key)} onkeydown={(e) => e.key === 'Enter' && onSelectKey(c.key)}>
          <rect x="490" y={cy - 16} width="130" height="32" rx="6" fill="#121620" stroke="#4cc38a" stroke-width="1.5" />
          <text x="555" y={cy + 4} fill="#eef0f5" font-size="12" font-weight="600" text-anchor="middle">{c.key}</text>
        </g>
      {/each}
    </svg>
  {/if}
</div>

<style>
  .dag-box {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 10px 12px;
    margin-bottom: 12px;
  }
  .dag-title {
    font-size: 11px;
    color: var(--muted);
    font-weight: 600;
    margin-bottom: 4px;
  }
  .node {
    cursor: pointer;
  }
  .node rect {
    transition: fill 140ms var(--ease-out);
  }
  .node:hover rect {
    fill: #181d2a;
  }
</style>
