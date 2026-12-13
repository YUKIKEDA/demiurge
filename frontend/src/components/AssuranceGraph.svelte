<script lang="ts">
  import type { AssuranceReport, CodeEvidence, ReqAssurance, SpecAssurance } from '../lib/api';
  import { formatDurationMS } from '../lib/ears';
  import {
    buildAssuranceGraph,
    collectLineage,
    type GraphLayer,
    type GraphNode,
    type NodeHealth,
  } from '../lib/graphLayout';
  import { renderMarkdown } from '../lib/markdown';
  import EarsCardList from './EarsCardList.svelte';
  import EvidencePanel from './EvidencePanel.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    report: AssuranceReport;
    requirements: ReqAssurance[];
    unlinkedSpecs: SpecAssurance[];
    onOpenSpec: (key: string) => void;
  }

  let { report, requirements, unlinkedSpecs, onOpenSpec }: Props = $props();

  let graph = $derived(buildAssuranceGraph(report, requirements, unlinkedSpecs));

  let hoveredId = $state<string | null>(null);
  let selectedId = $state<string | null>(null);

  // Viewport transform (pan + zoom)
  let containerEl = $state<HTMLDivElement | null>(null);
  let zoom = $state(0.85);
  let panX = $state(0);
  let panY = $state(0);
  let dragging = $state(false);
  let dragStartX = 0;
  let dragStartY = 0;
  let dragOriginX = 0;
  let dragOriginY = 0;

  function fitToView() {
    if (!containerEl) return;
    const rect = containerEl.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;
    const scaleX = (rect.width - 24) / graph.width;
    const scaleY = (rect.height - 24) / graph.height;
    const nextZoom = Math.min(1.0, Math.max(0.42, Math.min(scaleX, scaleY)));
    zoom = Math.round(nextZoom * 100) / 100;
    panX = Math.max(12, (rect.width - graph.width * zoom) / 2);
    panY = Math.max(12, (rect.height - graph.height * zoom) / 2);
  }

  $effect(() => {
    // Re-fit when container mounts or graph dimensions change significantly
    void graph.width;
    void graph.height;
    if (containerEl) {
      fitToView();
    }
  });

  function zoomBy(delta: number) {
    zoom = Math.min(1.6, Math.max(0.35, Math.round((zoom + delta) * 100) / 100));
  }

  function onWheel(e: WheelEvent) {
    if (!e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    const step = e.deltaY < 0 ? 0.08 : -0.08;
    zoomBy(step);
  }

  function onPointerDown(e: PointerEvent) {
    if ((e.target as HTMLElement)?.closest('.g-node, .graph-controls')) return;
    dragging = true;
    dragStartX = e.clientX;
    dragStartY = e.clientY;
    dragOriginX = panX;
    dragOriginY = panY;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }

  function onPointerMove(e: PointerEvent) {
    if (!dragging) return;
    panX = dragOriginX + (e.clientX - dragStartX);
    panY = dragOriginY + (e.clientY - dragStartY);
  }

  function onPointerUp() {
    dragging = false;
  }

  let activeFocusId = $derived(hoveredId ?? selectedId);
  let lineage = $derived(activeFocusId ? collectLineage(activeFocusId, graph.edges) : null);

  let selectedNode = $derived<GraphNode | null>(
    selectedId ? graph.nodes.find((n) => n.id === selectedId) ?? null : null,
  );

  // Lookup maps for inspector
  let reqByKey = $derived.by(() => {
    const m = new Map<string, ReqAssurance>();
    for (const rq of requirements) m.set(rq.req.key, rq);
    return m;
  });

  let specByKey = $derived.by(() => {
    const m = new Map<string, SpecAssurance>();
    for (const rq of requirements) {
      for (const sp of rq.specs) m.set(sp.spec.key, sp);
    }
    for (const sp of unlinkedSpecs) m.set(sp.spec.key, sp);
    return m;
  });

  function layerIcon(layer: GraphLayer): IconName {
    switch (layer) {
      case 'product':
        return 'compass';
      case 'req':
        return 'target';
      case 'spec':
        return 'file-code';
      case 'impl':
        return 'code';
      case 'test':
        return 'flask';
    }
  }

  function edgeColor(status: NodeHealth, highlighted: boolean): string {
    if (!highlighted) return '#303b4f';
    switch (status) {
      case 'ok':
        return '#3fb950';
      case 'ng':
        return '#f85149';
      case 'warn':
        return '#f59e0b';
      default:
        return '#58a6ff';
    }
  }

  function getSelectedEvidence(node: GraphNode): { spec: SpecAssurance; ev: CodeEvidence } | null {
    if (!node.refKey || node.evidenceIndex === undefined) return null;
    const sp = specByKey.get(node.refKey);
    if (!sp) return null;
    const list = node.layer === 'impl' ? sp.implementations : sp.tests;
    const ev = list[node.evidenceIndex];
    if (!ev) return null;
    return { spec: sp, ev };
  }
</script>

<div class="graph-shell">
  <div class="graph-topbar">
    <div class="graph-hint">
      <Icon name="network" size={14} class="ico-muted" />
      <span>ノードにホバーで <strong>Product Goal ↔ 検証テスト</strong> の全系統を強調、クリックで詳細を表示</span>
    </div>
    <div class="graph-controls">
      <button class="btn ghost small" onclick={() => zoomBy(-0.1)} title="縮小">
        <Icon name="zoom-out" size={13} />
      </button>
      <span class="zoom-label">{Math.round(zoom * 100)}%</span>
      <button class="btn ghost small" onclick={() => zoomBy(0.1)} title="拡大">
        <Icon name="zoom-in" size={13} />
      </button>
      <button class="btn ghost small" onclick={fitToView} title="全体を表示">
        <Icon name="maximize" size={13} />
        全体表示
      </button>
    </div>
  </div>

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="graph-viewport"
    class:dragging
    bind:this={containerEl}
    onwheel={onWheel}
    onpointerdown={onPointerDown}
    onpointermove={onPointerMove}
    onpointerup={onPointerUp}
    onpointercancel={onPointerUp}
  >
    <div class="graph-stage" style="transform: translate({panX}px, {panY}px) scale({zoom}); width:{graph.width}px; height:{graph.height}px;">
      <!-- Column Headers -->
      {#each graph.columns as col (col.layer)}
        <div class="col-header" style="left:{col.x}px; width:{col.w}px;">
          <Icon name={layerIcon(col.layer)} size={13} class="ico-muted" />
          <span class="col-title">{col.label}</span>
          <span class="col-sub">{col.sublabel}</span>
        </div>
      {/each}

      <!-- Edges SVG Layer -->
      <svg class="edges-svg" width={graph.width} height={graph.height} viewBox="0 0 {graph.width} {graph.height}">
        {#each graph.edges as edge (edge.id)}
          {@const isHighlighted = !lineage || lineage.edgeIds.has(edge.id)}
          {@const isFocusEdge = !!lineage && lineage.edgeIds.has(edge.id)}
          <path
            d={edge.path}
            fill="none"
            stroke={edgeColor(edge.status, isFocusEdge)}
            stroke-width={isFocusEdge ? 2.2 : 1.4}
            stroke-opacity={isHighlighted ? (isFocusEdge ? 0.95 : 0.65) : 0.14}
            stroke-dasharray={edge.status === 'warn' ? '5 4' : undefined}
          />
        {/each}
      </svg>

      <!-- Nodes HTML Layer (crisp native typography & Lucide icons) -->
      {#each graph.nodes as node (node.id)}
        {@const isHighlighted = !lineage || lineage.nodeIds.has(node.id)}
        {@const isSelected = selectedId === node.id}
        <button
          type="button"
          class="g-node layer-{node.layer} st-{node.status}"
          class:dim={!isHighlighted}
          class:selected={isSelected}
          class:missing={node.missing}
          style="left:{node.x}px; top:{node.y}px; width:{node.w}px; height:{node.h}px;"
          title={node.fullTitle}
          onmouseenter={() => (hoveredId = node.id)}
          onmouseleave={() => (hoveredId = null)}
          onclick={() => (selectedId = selectedId === node.id ? null : node.id)}
        >
          <div class="g-node-top">
            <span class="g-node-key">
              <Icon
                name={node.status === 'ok' ? (node.layer === 'test' ? 'check-circle' : layerIcon(node.layer)) : node.status === 'ng' ? 'x-circle' : node.status === 'warn' ? 'alert-triangle' : layerIcon(node.layer)}
                size={13}
                class={node.status === 'ok' ? 'ico-ok' : node.status === 'ng' ? 'ico-ng' : node.status === 'warn' ? 'ico-warn' : 'ico-muted'}
              />
              <span class="g-key-txt">{node.key}</span>
            </span>
          </div>
          <div class="g-node-title">{node.title}</div>
          {#if node.layer === 'product' || node.layer === 'req' || node.layer === 'spec'}
            <div class="g-node-sub">{node.subtitle}</div>
          {/if}
        </button>
      {/each}
    </div>
  </div>
</div>

<!-- Node Detail Inspector -->
{#if selectedNode}
  <section class="inspector">
    <div class="inspector-head">
      <div class="inspector-title">
        <Icon name={layerIcon(selectedNode.layer)} size={16} class="ico-muted" />
        <span class="badge neutral">{selectedNode.layer.toUpperCase()}</span>
        <strong>{selectedNode.key}</strong>
        {#if selectedNode.layer !== 'product'}
          <span class="muted">{selectedNode.fullTitle}</span>
        {/if}
      </div>
      <div class="row-actions" style="margin-top:0;">
        {#if selectedNode.refKey && (selectedNode.layer === 'spec' || selectedNode.layer === 'impl' || selectedNode.layer === 'test' || selectedNode.layer === 'req')}
          <button class="btn secondary small" onclick={() => onOpenSpec(selectedNode.refKey!)}>
            <Icon name="external-link" size={12} />
            Specs &amp; EARS で開く
          </button>
        {/if}
        <button class="btn ghost small" onclick={() => (selectedId = null)}>
          <Icon name="x" size={13} />
          閉じる
        </button>
      </div>
    </div>

    <div class="inspector-body">
      {#if selectedNode.layer === 'product'}
        <p class="mt-0" style="font-size:13.5px; line-height:1.6;">{report.product.purpose}</p>
        <div class="insp-grid-3">
          <div>
            <div class="insp-label"><Icon name="users" size={13} /> 対象ユーザー</div>
            <ul class="insp-list">
              {#each report.product.personas as p (p.role)}
                <li><strong>{p.role}:</strong> {p.goal}</li>
              {/each}
            </ul>
          </div>
          <div>
            <div class="insp-label"><Icon name="layers" size={13} /> 設計原則</div>
            <ul class="insp-list">
              {#each report.product.principles as pr, i (i)}
                <li>{pr}</li>
              {/each}
            </ul>
          </div>
          <div>
            <div class="insp-label"><Icon name="ban" size={13} /> 非目標</div>
            <ul class="insp-list">
              {#each report.product.non_goals as ng, i (i)}
                <li>{ng}</li>
              {/each}
            </ul>
          </div>
        </div>
      {:else if selectedNode.layer === 'req' && selectedNode.refKey && reqByKey.get(selectedNode.refKey)}
        {@const rq = reqByKey.get(selectedNode.refKey)!}
        {#if rq.req.body_md}
          <div class="md-rendered">
            {@html renderMarkdown(rq.req.body_md.replace(/^##\s*背景・目的\s*/m, '').trim())}
          </div>
        {/if}
        <div class="row-actions">
          {#each rq.specs as sp (sp.spec.key)}
            <button class="btn ghost small" onclick={() => (selectedId = `spec:${sp.spec.key}`)}>
              <Icon name="file-code" size={12} />
              {sp.spec.key}: {sp.spec.title}
            </button>
          {/each}
        </div>
      {:else if selectedNode.layer === 'spec' && selectedNode.refKey && specByKey.get(selectedNode.refKey)}
        {@const sp = specByKey.get(selectedNode.refKey)!}
        <EarsCardList lint={sp.ears} compact={true} />
        <EvidencePanel implementations={sp.implementations} tests={sp.tests} />
      {:else if (selectedNode.layer === 'impl' || selectedNode.layer === 'test') && getSelectedEvidence(selectedNode)}
        {@const detail = getSelectedEvidence(selectedNode)!}
        <div class="ev-detail-meta">
          <code>{detail.ev.symbol}</code>
          <span class="muted">{detail.ev.file}:{detail.ev.line}</span>
          {#if detail.ev.is_test}
            <span class="badge {detail.ev.status === 'pass' ? 'ok' : detail.ev.status === 'fail' ? 'ng' : 'neutral'}">
              {detail.ev.status?.toUpperCase() || 'NOT RUN'}
              {#if detail.ev.status === 'pass' || detail.ev.status === 'fail'}
                · {formatDurationMS(detail.ev.duration_ms)}
              {/if}
            </span>
          {/if}
        </div>
        <pre class="log-view mt-8">{detail.ev.snippet}</pre>
        {#if detail.ev.output}
          <pre class="log-view mt-8">{detail.ev.output}</pre>
        {/if}
      {:else}
        <p class="muted mb-0">{selectedNode.fullTitle}</p>
      {/if}
    </div>
  </section>
{/if}

<style>
  .graph-shell {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
    margin-bottom: 14px;
  }
  .graph-topbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 8px 14px;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
    gap: 10px;
    flex-wrap: wrap;
  }
  .graph-hint {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .graph-hint strong {
    color: var(--text);
  }
  .graph-controls {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .zoom-label {
    font-family: var(--mono);
    font-size: 11.5px;
    color: var(--muted);
    min-width: 38px;
    text-align: center;
  }
  .graph-viewport {
    position: relative;
    width: 100%;
    height: min(64vh, 660px);
    min-height: 440px;
    overflow: hidden;
    cursor: grab;
    background-color: var(--bg-elev);
    background-image: radial-gradient(rgba(139, 148, 158, 0.16) 1px, transparent 1px);
    background-size: 20px 20px;
    user-select: none;
  }
  .graph-viewport.dragging {
    cursor: grabbing;
  }
  .graph-stage {
    position: absolute;
    top: 0;
    left: 0;
    transform-origin: 0 0;
  }
  .col-header {
    position: absolute;
    top: 10px;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px;
    background: rgba(19, 25, 36, 0.9);
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .col-title {
    font-size: 11.5px;
    font-weight: 700;
    color: var(--text);
    white-space: nowrap;
  }
  .col-sub {
    font-size: 10.5px;
    color: var(--muted);
    margin-left: auto;
    white-space: nowrap;
  }
  .edges-svg {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }
  .g-node {
    position: absolute;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 2px;
    padding: 6px 10px 6px 12px;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-left-width: 3px;
    border-radius: 7px;
    color: var(--text);
    text-align: left;
    cursor: pointer;
    transition:
      opacity 0.15s ease,
      border-color 0.15s ease,
      background 0.15s ease,
      box-shadow 0.15s ease;
    overflow: hidden;
  }
  .g-node:hover {
    background: var(--panel-2);
    border-color: var(--blue);
  }
  .g-node.selected {
    background: var(--panel-2);
    border-color: var(--amber);
    box-shadow: 0 0 0 2px rgba(245, 158, 11, 0.25);
  }
  .g-node.dim {
    opacity: 0.22;
  }
  .g-node.missing {
    border-style: dashed;
    background: rgba(245, 158, 11, 0.06);
  }
  .g-node.st-ok {
    border-left-color: var(--green);
  }
  .g-node.st-ng {
    border-left-color: var(--red);
  }
  .g-node.st-warn {
    border-left-color: var(--amber);
  }
  .g-node.st-muted {
    border-left-color: var(--muted);
  }
  .g-node.layer-product {
    background: #162033;
    border-color: var(--border-strong);
    border-left-color: var(--amber);
  }
  .g-node-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }
  .g-node-key {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-family: var(--mono);
    font-size: 11.5px;
    font-weight: 700;
    color: var(--text);
    min-width: 0;
  }
  .g-key-txt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .g-node-title {
    font-size: 11.5px;
    color: #c9d1d9;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .g-node.layer-product .g-node-title {
    white-space: normal;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    line-height: 1.35;
  }
  .g-node-sub {
    font-family: var(--mono);
    font-size: 10.5px;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .inspector {
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-radius: 8px;
    margin-bottom: 16px;
    overflow: hidden;
  }
  .inspector-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 16px;
    border-bottom: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.02);
    gap: 10px;
    flex-wrap: wrap;
  }
  .inspector-title {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13.5px;
    flex-wrap: wrap;
  }
  .inspector-body {
    padding: 14px 16px;
  }
  .insp-grid-3 {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 14px;
  }
  @media (max-width: 1000px) {
    .insp-grid-3 {
      grid-template-columns: 1fr;
    }
  }
  .insp-label {
    display: flex;
    align-items: center;
    gap: 5px;
    font-size: 12px;
    font-weight: 700;
    color: var(--muted);
    margin-bottom: 6px;
  }
  .insp-list {
    margin: 0;
    padding-left: 16px;
    font-size: 12.5px;
    line-height: 1.55;
    color: #c9d1d9;
  }
  .ev-detail-meta {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    font-size: 12.5px;
  }
</style>
