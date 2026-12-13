<script lang="ts">
  import { untrack } from 'svelte';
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
  const MIN_ZOOM = 0.25;
  const MAX_ZOOM = 2.2;
  const DRAG_THRESHOLD_PX = 5;

  let containerEl = $state<HTMLDivElement | null>(null);
  let zoom = $state(0.8);
  let panX = $state(12);
  let panY = $state(12);
  let dragging = $state(false);

  // Non-reactive pointer tracking state
  let pointerActive = false;
  let activePointerId: number | null = null;
  let dragStartX = 0;
  let dragStartY = 0;
  let dragOriginX = 0;
  let dragOriginY = 0;
  let suppressNextClick = false;
  let lastFitSignature = '';

  function clampZoom(z: number): number {
    return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, Math.round(z * 1000) / 1000));
  }

  function fitToView() {
    if (!containerEl) return;
    const rect = containerEl.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;
    const scaleX = (rect.width - 32) / graph.width;
    const scaleY = (rect.height - 32) / graph.height;
    const fittedZoom = clampZoom(Math.min(1.0, Math.max(0.32, Math.min(scaleX, scaleY))));
    zoom = fittedZoom;
    panX = Math.round((rect.width - graph.width * fittedZoom) / 2);
    panY = Math.round(Math.max(16, (rect.height - graph.height * fittedZoom) / 2));
  }

  function zoomAroundPoint(nextZoomRaw: number, clientX: number, clientY: number) {
    if (!containerEl) {
      zoom = clampZoom(nextZoomRaw);
      return;
    }
    const rect = containerEl.getBoundingClientRect();
    const cursorX = clientX - rect.left;
    const cursorY = clientY - rect.top;
    const nextZoom = clampZoom(nextZoomRaw);
    if (nextZoom === zoom) return;

    const worldX = (cursorX - panX) / zoom;
    const worldY = (cursorY - panY) / zoom;
    panX = Math.round(cursorX - worldX * nextZoom);
    panY = Math.round(cursorY - worldY * nextZoom);
    zoom = nextZoom;
  }

  function zoomByStep(delta: number) {
    if (!containerEl) {
      zoom = clampZoom(zoom + delta);
      return;
    }
    const rect = containerEl.getBoundingClientRect();
    zoomAroundPoint(zoom + delta, rect.left + rect.width / 2, rect.top + rect.height / 2);
  }

  function focusNode(node: GraphNode) {
    if (!containerEl) return;
    const rect = containerEl.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;
    const targetZoom = clampZoom(Math.max(zoom, 0.95));
    const cx = node.x + node.w / 2;
    const cy = node.y + node.h / 2;
    zoom = targetZoom;
    panX = Math.round(rect.width / 2 - cx * targetZoom);
    panY = Math.round(rect.height / 2 - cy * targetZoom);
  }

  // Initial & dimension-change auto-fit (strictly untracked so zoom/pan changes NEVER re-trigger fitToView)
  $effect(() => {
    const el = containerEl;
    const sig = `${graph.width}x${graph.height}`;
    if (!el) return;

    if (lastFitSignature !== sig) {
      lastFitSignature = sig;
      untrack(() => fitToView());
    }
  });

  function handleWheel(e: WheelEvent) {
    e.preventDefault();
    // Normalize trackpad pinch / mouse wheel delta smoothly
    const intensity = e.ctrlKey ? 0.006 : 0.0018;
    const factor = Math.exp(-e.deltaY * intensity);
    zoomAroundPoint(zoom * factor, e.clientX, e.clientY);
  }

  // Attach non-passive wheel listener so wheel zoom never scrolls the page or triggers passive warnings
  $effect(() => {
    const el = containerEl;
    if (!el) return;
    el.addEventListener('wheel', handleWheel, { passive: false });
    return () => el.removeEventListener('wheel', handleWheel);
  });

  function onPointerDown(e: PointerEvent) {
    // Allow left-click or middle-click drag from anywhere inside viewport (including starting on nodes)
    if (e.button !== 0 && e.button !== 1) return;
    if ((e.target as HTMLElement)?.closest('.graph-controls, .inspector')) return;

    pointerActive = true;
    activePointerId = e.pointerId;
    dragStartX = e.clientX;
    dragStartY = e.clientY;
    dragOriginX = panX;
    dragOriginY = panY;
    suppressNextClick = false;
  }

  function onPointerMove(e: PointerEvent) {
    if (!pointerActive || activePointerId !== e.pointerId) return;
    const dx = e.clientX - dragStartX;
    const dy = e.clientY - dragStartY;

    if (!dragging) {
      if (Math.hypot(dx, dy) < DRAG_THRESHOLD_PX) return;
      dragging = true;
      suppressNextClick = true;
      try {
        containerEl?.setPointerCapture(e.pointerId);
      } catch {
        // Ignore if pointer capture is unavailable in synthetic events
      }
    }

    panX = Math.round(dragOriginX + dx);
    panY = Math.round(dragOriginY + dy);
  }

  function endDrag(e?: PointerEvent) {
    if (!pointerActive) return;
    if (dragging && e && containerEl?.hasPointerCapture(e.pointerId)) {
      try {
        containerEl.releasePointerCapture(e.pointerId);
      } catch {
        // Ignore
      }
    }
    pointerActive = false;
    activePointerId = null;
    dragging = false;
  }

  function onNodeClick(node: GraphNode) {
    if (suppressNextClick) {
      suppressNextClick = false;
      return;
    }
    selectedId = selectedId === node.id ? null : node.id;
  }

  function onViewportKeyDown(e: KeyboardEvent) {
    if (e.key === '+' || e.key === '=') {
      e.preventDefault();
      zoomByStep(0.15);
    } else if (e.key === '-' || e.key === '_') {
      e.preventDefault();
      zoomByStep(-0.15);
    } else if (e.key === '0') {
      e.preventDefault();
      fitToView();
    } else if (e.key === 'Escape') {
      selectedId = null;
    }
  }

  let activeFocusId = $derived(hoveredId ?? selectedId);
  let lineage = $derived(activeFocusId ? collectLineage(activeFocusId, graph.edges) : null);

  let selectedNode = $derived<GraphNode | null>(
    selectedId ? (graph.nodes.find((n) => n.id === selectedId) ?? null) : null,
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
      <span>ドラッグで移動 · ホイールで拡大縮小 · クリックで詳細 · ダブルクリックで中央フォーカス</span>
    </div>
    <div class="graph-controls">
      <button type="button" class="btn ghost small" onclick={() => zoomByStep(-0.15)} title="縮小">
        <Icon name="zoom-out" size={13} />
      </button>
      <span class="zoom-label">{Math.round(zoom * 100)}%</span>
      <button type="button" class="btn ghost small" onclick={() => zoomByStep(0.15)} title="拡大">
        <Icon name="zoom-in" size={13} />
      </button>
      <button type="button" class="btn ghost small" onclick={fitToView} title="全体を表示">
        <Icon name="maximize" size={13} />
        全体表示
      </button>
    </div>
  </div>

  <div class="graph-body" class:has-inspector={!!selectedNode}>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div
      class="graph-viewport"
      class:dragging
      role="application"
      aria-label="5層トレーサビリティ・ノードグラフ"
      tabindex="0"
      bind:this={containerEl}
      onpointerdown={onPointerDown}
      onpointermove={onPointerMove}
      onpointerup={endDrag}
      onpointercancel={endDrag}
      onkeydown={onViewportKeyDown}
    >
      <div
        class="graph-stage"
        style="transform: translate({panX}px, {panY}px) scale({zoom}); width:{graph.width}px; height:{graph.height}px;"
      >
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

        <!-- Nodes HTML Layer -->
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
            onclick={() => onNodeClick(node)}
            ondblclick={() => {
              selectedId = node.id;
              focusNode(node);
            }}
          >
            <div class="g-node-top">
              <span class="g-node-key">
                <Icon
                  name={node.status === 'ok'
                    ? node.layer === 'test'
                      ? 'check-circle'
                      : layerIcon(node.layer)
                    : node.status === 'ng'
                      ? 'x-circle'
                      : node.status === 'warn'
                        ? 'alert-triangle'
                        : layerIcon(node.layer)}
                  size={13}
                  class={node.status === 'ok'
                    ? 'ico-ok'
                    : node.status === 'ng'
                      ? 'ico-ng'
                      : node.status === 'warn'
                        ? 'ico-warn'
                        : 'ico-muted'}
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

    <!-- Docked Right-Side Node Inspector (visible immediately without scrolling) -->
    {#if selectedNode}
      <aside class="inspector" aria-label="ノード詳細インスペクタ">
        <div class="inspector-head">
          <div class="inspector-title">
            <Icon name={layerIcon(selectedNode.layer)} size={15} class="ico-muted" />
            <span class="badge neutral">{selectedNode.layer.toUpperCase()}</span>
            <strong>{selectedNode.key}</strong>
          </div>
          <div class="row-actions" style="margin-top:0;">
            <button
              type="button"
              class="btn ghost small"
              onclick={() => focusNode(selectedNode!)}
              title="このノードを中央に表示"
            >
              <Icon name="target" size={12} />
            </button>
            <button type="button" class="btn ghost small" onclick={() => (selectedId = null)} title="閉じる">
              <Icon name="x" size={13} />
            </button>
          </div>
        </div>

        <div class="inspector-body">
          {#if selectedNode.layer !== 'product'}
            <div class="insp-fulltitle">{selectedNode.fullTitle}</div>
          {/if}

          {#if selectedNode.refKey && (selectedNode.layer === 'spec' || selectedNode.layer === 'impl' || selectedNode.layer === 'test' || selectedNode.layer === 'req')}
            <div class="insp-actions">
              <button type="button" class="btn secondary small" onclick={() => onOpenSpec(selectedNode!.refKey!)}>
                <Icon name="external-link" size={12} />
                Specs &amp; EARS で開く
              </button>
            </div>
          {/if}

          {#if selectedNode.layer === 'product'}
            <p class="mt-0" style="font-size:13px; line-height:1.6;">{report.product.purpose}</p>
            <div class="insp-stack">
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
            <div class="insp-label mt-8"><Icon name="file-code" size={13} /> 紐づく SPEC</div>
            <div class="insp-spec-links">
              {#each rq.specs as sp (sp.spec.key)}
                <button
                  type="button"
                  class="btn ghost small"
                  onclick={() => {
                    selectedId = `spec:${sp.spec.key}`;
                  }}
                >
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
      </aside>
    {/if}
  </div>
</div>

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
  .graph-controls {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .zoom-label {
    font-family: var(--mono);
    font-size: 11.5px;
    color: var(--muted);
    min-width: 40px;
    text-align: center;
  }
  .graph-body {
    display: grid;
    grid-template-columns: 1fr;
    height: min(68vh, 680px);
    min-height: 460px;
  }
  .graph-body.has-inspector {
    grid-template-columns: minmax(0, 1fr) 400px;
  }
  @media (max-width: 1080px) {
    .graph-body.has-inspector {
      grid-template-columns: 1fr;
      height: auto;
    }
    .graph-body.has-inspector .graph-viewport {
      height: 440px;
    }
    .inspector {
      border-left: none;
      border-top: 1px solid var(--border);
      max-height: 420px;
    }
  }
  .graph-viewport {
    position: relative;
    width: 100%;
    height: 100%;
    overflow: hidden;
    cursor: grab;
    touch-action: none;
    background-color: var(--bg-elev);
    background-image: radial-gradient(rgba(139, 148, 158, 0.16) 1px, transparent 1px);
    background-size: 20px 20px;
    user-select: none;
    outline: none;
  }
  .graph-viewport:focus-visible {
    box-shadow: inset 0 0 0 1px var(--blue);
  }
  .graph-viewport.dragging {
    cursor: grabbing;
  }
  .graph-stage {
    position: absolute;
    top: 0;
    left: 0;
    transform-origin: 0 0;
    will-change: transform;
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
    pointer-events: none;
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
    border-left: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: hidden;
  }
  .inspector-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 14px;
    border-bottom: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.02);
    gap: 8px;
    flex-shrink: 0;
  }
  .inspector-title {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    min-width: 0;
    overflow: hidden;
  }
  .inspector-body {
    padding: 12px 14px;
    overflow-y: auto;
    flex: 1;
    min-height: 0;
  }
  .insp-fulltitle {
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
    margin-bottom: 10px;
    line-height: 1.45;
  }
  .insp-actions {
    margin-bottom: 12px;
  }
  .insp-stack {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .insp-label {
    display: flex;
    align-items: center;
    gap: 5px;
    font-size: 11.5px;
    font-weight: 700;
    color: var(--muted);
    margin-bottom: 6px;
  }
  .insp-list {
    margin: 0;
    padding-left: 16px;
    font-size: 12px;
    line-height: 1.55;
    color: #c9d1d9;
  }
  .insp-spec-links {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
  }
  .ev-detail-meta {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    font-size: 12px;
  }
</style>
