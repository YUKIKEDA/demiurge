<script lang="ts">
  // @relation(SPEC-002)
  // @relation(SPEC-020)
  import type { Item, ItemLink } from '../lib/api';
  import { GLOSSARY, linkTypeJa } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';

  interface Props {
    current: Item;
    links: ItemLink[];
    onSelectKey: (key: string) => void;
    onDeleteLink?: (link: ItemLink) => void;
    deletingLinkId?: number | null;
  }

  let { current, links, onSelectKey, onDeleteLink, deletingLinkId = null }: Props = $props();

  let parents = $derived(
    links.filter((l) => l.source_id === current.id).map((l) => ({ key: l.target_key, type: l.link_type })),
  );
  let children = $derived(
    links.filter((l) => l.target_id === current.id).map((l) => ({ key: l.source_key, type: l.link_type })),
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
  <div class="dag-title">
    <span>{GLOSSARY.dependencyGraph.label}（クリックで遷移）</span>
    <HelpTooltip text={GLOSSARY.dependencyGraph.help} label="依存関係グラフの説明" align="left" />
  </div>
  {#if parents.length === 0 && children.length === 0}
    <p class="muted" style="margin:6px 0 0; font-size: var(--text-xs);">関連リンクなし</p>
  {:else}
    <svg width="100%" height={svgHeight} viewBox="0 0 640 {svgHeight}">
      <defs>
        <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
          <path d="M 0 0 L 10 5 L 0 10 z" fill="#949db3" />
        </marker>
      </defs>

      {#each parents as p, i (`p-${p.key}-${p.type}-${i}`)}
        {@const py = nodeY(i, parents.length)}
        <line x1="250" y1={centerY} x2="155" y2={py} stroke="#949db3" stroke-width="1.5" marker-end="url(#arrow)" />
        <text x="200" y={(centerY + py) / 2 - 4} fill="#a6adbb" font-size="12" text-anchor="middle">{linkTypeJa(p.type)}</text>
        <g
          class="node"
          role="button"
          tabindex="0"
          onclick={() => onSelectKey(p.key)}
          onkeydown={(e) => e.key === 'Enter' && onSelectKey(p.key)}
        >
          <rect x="20" y={py - 16} width="130" height="32" rx="6" fill="#121620" stroke="#58a6ff" stroke-width="1.5" />
          <text x="85" y={py + 4} fill="#eef0f5" font-size="12" font-weight="600" text-anchor="middle">{p.key}</text>
        </g>
      {/each}

      <g>
        <rect x="250" y={centerY - 18} width="140" height="36" rx="6" fill="#181d2a" stroke="#f59e0b" stroke-width="2" />
        <text x="320" y={centerY + 4} fill="#f59e0b" font-size="13" font-weight="700" text-anchor="middle">
          {current.key}
        </text>
      </g>

      {#each children as c, i (`c-${c.key}-${c.type}-${i}`)}
        {@const cy = nodeY(i, children.length)}
        <line x1="490" y1={cy} x2="395" y2={centerY} stroke="#949db3" stroke-width="1.5" marker-end="url(#arrow)" />
        <text x="442" y={(centerY + cy) / 2 - 4} fill="#a6adbb" font-size="12" text-anchor="middle">{linkTypeJa(c.type)}</text>
        <g
          class="node"
          role="button"
          tabindex="0"
          onclick={() => onSelectKey(c.key)}
          onkeydown={(e) => e.key === 'Enter' && onSelectKey(c.key)}
        >
          <rect x="490" y={cy - 16} width="130" height="32" rx="6" fill="#121620" stroke="#4cc38a" stroke-width="1.5" />
          <text x="555" y={cy + 4} fill="#eef0f5" font-size="12" font-weight="600" text-anchor="middle">{c.key}</text>
        </g>
      {/each}
    </svg>

    {#if links.length > 0 && onDeleteLink}
      <div class="dag-links-wrap" data-testid="item-links-list">
        <div class="dag-links-head">関連リンク一覧 ({links.length})</div>
        <div class="dag-links-rows">
          {#each links as lk (lk.id)}
            <div class="dag-link-row" data-testid="item-link-row-{lk.id}">
              <div class="dag-link-main">
                <button
                  type="button"
                  class="dag-link-key"
                  disabled={lk.source_key === current.key}
                  onclick={() => onSelectKey(lk.source_key)}
                >
                  {lk.source_key}
                </button>
                <span class="dag-link-arrow" aria-hidden="true">→</span>
                <span class="dag-link-type">{linkTypeJa(lk.link_type)}</span>
                <span class="dag-link-arrow" aria-hidden="true">→</span>
                <button
                  type="button"
                  class="dag-link-key"
                  disabled={lk.target_key === current.key}
                  onclick={() => onSelectKey(lk.target_key)}
                >
                  {lk.target_key}
                </button>
              </div>
              <button
                type="button"
                class="btn ghost small dag-link-del"
                data-testid="delete-link-btn-{lk.id}"
                disabled={deletingLinkId === lk.id}
                onclick={() => onDeleteLink(lk)}
              >
                {deletingLinkId === lk.id ? '解除中…' : '解除'}
              </button>
            </div>
          {/each}
        </div>
      </div>
    {/if}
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
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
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
  .dag-links-wrap {
    margin-top: 8px;
    padding-top: 8px;
    border-top: 1px solid var(--border);
  }
  .dag-links-head {
    font-size: var(--text-xs);
    color: var(--muted);
    font-weight: 600;
    margin-bottom: 6px;
  }
  .dag-links-rows {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .dag-link-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 4px 8px;
    border-radius: 4px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    font-size: var(--text-xs);
  }
  .dag-link-main {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    min-width: 0;
  }
  .dag-link-key {
    background: none;
    border: none;
    padding: 0;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--info);
    cursor: pointer;
  }
  .dag-link-key:hover:not(:disabled) {
    text-decoration: underline;
  }
  .dag-link-key:disabled {
    color: var(--text);
    cursor: default;
  }
  .dag-link-arrow {
    color: var(--muted);
    font-size: var(--text-xs);
  }
  .dag-link-type {
    font-family: var(--sans);
    font-size: var(--text-xs);
    color: var(--muted);
    background: rgba(255, 255, 255, 0.04);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 1px 5px;
    font-variant-numeric: tabular-nums;
  }
  .dag-link-del {
    padding: 2px 8px;
    font-size: var(--text-xs);
    color: var(--danger);
  }
  .dag-link-del:hover:not(:disabled) {
    background: rgba(248, 81, 73, 0.12);
    border-color: rgba(248, 81, 73, 0.35);
  }
</style>
