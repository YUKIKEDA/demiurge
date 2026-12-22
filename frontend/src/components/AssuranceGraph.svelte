<script lang="ts">
  // @relation(SPEC-013)
  // @relation(SPEC-014)
  import { untrack } from 'svelte';
  import { GLOSSARY, testExecStatusJa } from '../lib/glossary';
  import type { AssuranceReport, CodeEvidence, ReqAssurance, SpecAssurance, StoryAssurance } from '../lib/api';
  import { formatDurationMS } from '../lib/ears';
  import {
    buildAssuranceGraph,
    collectFeatureLineage,
    collectLineage,
    type GraphLayer,
    type GraphNode,
    type NodeHealth,
  } from '../lib/graphLayout';
  import {
    INSPECTOR_DEFAULT_WIDTH,
    INSPECTOR_MAX_WIDTH,
    INSPECTOR_MIN_WIDTH,
    clampInspectorWidth,
    computeNodeTypography,
    projectBezierPath,
    projectRectToScreen,
    shouldWheelZoom,
    type ScreenRect,
  } from '../lib/graphViewport';
  import { renderMarkdown } from '../lib/markdown';
  import EarsCardList from './EarsCardList.svelte';
  import EvidencePanel from './EvidencePanel.svelte';
  import SpecMetaStrip from './SpecMetaStrip.svelte';
  import { layerLabelJa } from '../lib/features';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    report: AssuranceReport;
    requirements: ReqAssurance[];
    unlinkedSpecs: SpecAssurance[];
    selectedNodeId?: string | null;
    onSelectNodeId?: (id: string | null) => void;
    onOpenSpec: (key: string) => void;
    onInspectorOpenChange?: (open: boolean) => void;
  }

  const STORAGE_INSPECTOR_WIDTH = 'demi.inspector.width';

  function loadInspectorWidth(): number {
    try {
      const raw = window.localStorage.getItem(STORAGE_INSPECTOR_WIDTH);
      if (raw !== null) return clampInspectorWidth(Number(raw));
    } catch {
      // Ignore storage access errors
    }
    return INSPECTOR_DEFAULT_WIDTH;
  }

  let {
    report,
    requirements,
    unlinkedSpecs,
    selectedNodeId = undefined,
    onSelectNodeId,
    onOpenSpec,
    onInspectorOpenChange,
  }: Props = $props();

  let graph = $derived(
    buildAssuranceGraph(report, requirements, unlinkedSpecs, report.stories, report.direct_requirements),
  );

  let hoveredId = $state<string | null>(null);
  let selectedId = $state<string | null>(null);
  let selectedFeature = $state<string>('');

  // Right inspector collapse & drag resize state
  let inspectorWidth = $state(loadInspectorWidth());
  let inspectorCollapsed = $state(false);

  function setSelection(next: string | null, notifyParent = true) {
    if (selectedId === next) return;
    selectedId = next;
    inspectorCollapsed = false;
    if (notifyParent) {
      onSelectNodeId?.(next);
    }
  }

  $effect(() => {
    if (selectedNodeId === undefined) return;
    const incoming = selectedNodeId || null;
    if (incoming !== selectedId) {
      selectedId = incoming;
      inspectorCollapsed = false;
    }
  });

  $effect(() => {
    const isOpen = Boolean(selectedId) && !inspectorCollapsed;
    onInspectorOpenChange?.(isOpen);
    return () => onInspectorOpenChange?.(false);
  });
  let resizingInspector = $state(false);
  let graphBodyEl = $state<HTMLDivElement | null>(null);
  let inspResizeStartX = 0;
  let inspResizeStartWidth = INSPECTOR_DEFAULT_WIDTH;
  let inspResizePointerId: number | null = null;

  // Maximize mode state
  let isMaximized = $state(false);

  // Viewport transform (pan + zoom) — projected to integer CSS pixels without CSS scale()
  const MIN_ZOOM = 0.25;
  const MAX_ZOOM = 2.2;
  const DRAG_THRESHOLD_PX = 5;

  let containerEl = $state<HTMLDivElement | null>(null);
  let viewportW = $state(1440);
  let viewportH = $state(900);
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

  $effect(() => {
    try {
      window.localStorage.setItem(STORAGE_INSPECTOR_WIDTH, String(inspectorWidth));
    } catch {
      // Ignore storage errors
    }
  });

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

  function toggleMaximize() {
    isMaximized = !isMaximized;
    window.requestAnimationFrame(() => {
      fitToView();
    });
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

  // Exit maximized mode or clear node selection on Escape anywhere in window
  $effect(() => {
    if (!isMaximized && !selectedId) return;
    const onWinKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || document.querySelector('[role="dialog"]')) return;
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (!isMaximized && (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT')) return;
      if (isMaximized) {
        e.preventDefault();
        isMaximized = false;
        window.requestAnimationFrame(() => fitToView());
      } else if (selectedId) {
        e.preventDefault();
        setSelection(null);
      }
    };
    window.addEventListener('keydown', onWinKeyDown);
    return () => window.removeEventListener('keydown', onWinKeyDown);
  });

  function handleWheel(e: WheelEvent) {
    if ((e.target as HTMLElement | null)?.closest('.graph-controls')) return;
    if (!shouldWheelZoom(e, isMaximized)) return;
    e.preventDefault();
    // @relation(SPEC-020) Normalize wheel delta so 1 notch adjusts zoom by ~6-8% for fine control
    const clampedDelta = Math.max(-100, Math.min(100, e.deltaY));
    const intensity = e.ctrlKey || e.metaKey ? 0.00075 : 0.00065;
    const factor = Math.exp(-clampedDelta * intensity);
    zoomAroundPoint(zoom * factor, e.clientX, e.clientY);
  }

  // Track viewport size for node/edge culling
  $effect(() => {
    const el = containerEl;
    if (!el) return;
    const syncSize = () => {
      if (el.clientWidth > 0) viewportW = el.clientWidth;
      if (el.clientHeight > 0) viewportH = el.clientHeight;
    };
    syncSize();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(syncSize);
    ro.observe(el);
    return () => ro.disconnect();
  });

  // Attach non-passive wheel listener so Ctrl/Cmd+wheel, pinch, and maximized wheel zoom cleanly
  $effect(() => {
    const el = containerEl;
    if (!el) return;
    el.addEventListener('wheel', handleWheel, { passive: false });
    return () => el.removeEventListener('wheel', handleWheel);
  });

  function onPointerDown(e: PointerEvent) {
    // Allow left-click or middle-click drag from anywhere inside viewport (including starting on nodes)
    if (e.button !== 0 && e.button !== 1) return;
    if ((e.target as HTMLElement)?.closest('.graph-controls, .inspector, .inspector-resizer')) return;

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

  function onViewportClick(e: MouseEvent) {
    if (suppressNextClick) {
      suppressNextClick = false;
      return;
    }
    if ((e.target as HTMLElement | null)?.closest('.g-node, .graph-controls, .inspector, .inspector-resizer')) {
      return;
    }
    if (selectedId !== null) {
      setSelection(null);
    }
  }

  function featureDotColor(raw?: string): string {
    switch ((raw || '').trim().toLowerCase()) {
      case 'verify':
      case 'assurance':
      case 'github':
        return '#4cc38a';
      case 'ui':
      case 'web-ui':
        return '#6eb2f7';
      case 'ai':
        return '#f59e0b';
      case 'db':
      case 'specs':
        return '#5eead4';
      default:
        return '#94a3b8';
    }
  }

  function onNodeClick(node: GraphNode) {
    if (suppressNextClick) {
      suppressNextClick = false;
      return;
    }
    if (selectedId === node.id) {
      setSelection(null);
    } else {
      const openingInspector = !selectedId;
      setSelection(node.id);
      if (openingInspector && containerEl) {
        const viewW = containerEl.clientWidth;
        const projRight = panX + (node.x + node.w) * zoom;
        const targetInspW = inspectorCollapsed ? 36 : inspectorWidth;
        const safeRight = viewW - targetInspW - 24;
        if (projRight > safeRight && safeRight > 120) {
          panX = Math.round(panX - (projRight - safeRight));
        }
      }
    }
  }

  function onViewportKeyDown(e: KeyboardEvent) {
    if (e.key === '+' || e.key === '=') {
      e.preventDefault();
      zoomByStep(0.05);
    } else if (e.key === '-' || e.key === '_') {
      e.preventDefault();
      zoomByStep(-0.05);
    } else if (e.key === '0') {
      e.preventDefault();
      fitToView();
    } else if (e.key === 'Escape') {
      if (document.querySelector('[role="dialog"]')) return;
      if (!isMaximized && selectedId === null) return;
      e.preventDefault();
      e.stopPropagation();
      if (isMaximized) {
        isMaximized = false;
        window.requestAnimationFrame(() => fitToView());
      } else {
        setSelection(null);
      }
    }
  }

  // Right inspector drag resize handlers
  function onInspectorResizeDown(e: PointerEvent) {
    if (inspectorCollapsed || e.button !== 0) return;
    e.preventDefault();
    resizingInspector = true;
    inspResizePointerId = e.pointerId;
    inspResizeStartX = e.clientX;
    inspResizeStartWidth = inspectorWidth;
    try {
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    } catch {
      // Ignore
    }
  }

  function onInspectorResizeMove(e: PointerEvent) {
    if (!resizingInspector || inspResizePointerId !== e.pointerId) return;
    const dx = e.clientX - inspResizeStartX;
    inspectorWidth = clampInspectorWidth(inspResizeStartWidth - dx, graphBodyEl?.clientWidth);
  }

  function endInspectorResize(e?: PointerEvent) {
    if (!resizingInspector) return;
    if (e) {
      const target = e.currentTarget as HTMLElement | null;
      if (target?.hasPointerCapture(e.pointerId)) {
        try {
          target.releasePointerCapture(e.pointerId);
        } catch {
          // Ignore
        }
      }
    }
    resizingInspector = false;
    inspResizePointerId = null;
  }

  function onInspectorResizeKeyDown(e: KeyboardEvent) {
    if (inspectorCollapsed) return;
    if (e.key === 'ArrowLeft') {
      e.preventDefault();
      inspectorWidth = clampInspectorWidth(inspectorWidth + 20, graphBodyEl?.clientWidth);
    } else if (e.key === 'ArrowRight') {
      e.preventDefault();
      inspectorWidth = clampInspectorWidth(inspectorWidth - 20, graphBodyEl?.clientWidth);
    } else if (e.key === 'Home') {
      e.preventDefault();
      inspectorWidth = INSPECTOR_DEFAULT_WIDTH;
    }
  }

  let activeFocusId = $derived(hoveredId ?? selectedId);
  let lineage = $derived.by(() => {
    if (activeFocusId) return collectLineage(activeFocusId, graph.edges);
    if (selectedFeature) return collectFeatureLineage(selectedFeature, graph.nodes, graph.edges);
    return null;
  });

  let selectedNode = $derived<GraphNode | null>(
    selectedId ? (graph.nodes.find((n) => n.id === selectedId) ?? null) : null,
  );

  // Screen-space integer-pixel projection (zero CSS transform: scale() on HTML nodes)
  let typo = $derived(computeNodeTypography(zoom));
  let gridStepPx = $derived(Math.max(10, Math.round(20 * zoom)));

  let projectedColumns = $derived(
    graph.columns.map((col) => ({
      col,
      rect: projectRectToScreen(col.x, 10, col.w, 30, panX, panY, zoom),
    })),
  );

  const CULL_MARGIN_X = 240;
  const CULL_MARGIN_Y = 180;

  let projectedNodes = $derived(
    graph.nodes.map((node) => ({
      node,
      rect: projectRectToScreen(node.x, node.y, node.w, node.h, panX, panY, zoom),
    })),
  );

  let visibleNodes = $derived(
    projectedNodes.filter(({ node, rect }) => {
      if (node.id === selectedId) return true;
      return (
        rect.left + rect.width >= -CULL_MARGIN_X &&
        rect.left <= viewportW + CULL_MARGIN_X &&
        rect.top + rect.height >= -CULL_MARGIN_Y &&
        rect.top <= viewportH + CULL_MARGIN_Y
      );
    }),
  );

  let projectedEdges = $derived.by(() => {
    const rectMap = new Map<string, ScreenRect>();
    for (const pn of projectedNodes) rectMap.set(pn.node.id, pn.rect);
    return graph.edges
      .map((edge) => {
        const fromRect = rectMap.get(edge.from);
        const toRect = rectMap.get(edge.to);
        if (!fromRect || !toRect) return null;
        const minX = Math.min(fromRect.left, toRect.left);
        const maxX = Math.max(fromRect.left + fromRect.width, toRect.left + toRect.width);
        const minY = Math.min(fromRect.top, toRect.top);
        const maxY = Math.max(fromRect.top + fromRect.height, toRect.top + toRect.height);
        if (
          maxX < -CULL_MARGIN_X ||
          minX > viewportW + CULL_MARGIN_X ||
          maxY < -CULL_MARGIN_Y ||
          minY > viewportH + CULL_MARGIN_Y
        ) {
          return null;
        }
        return {
          edge,
          path: projectBezierPath(fromRect, toRect),
        };
      })
      .filter((item): item is { edge: (typeof graph.edges)[number]; path: string } => item !== null);
  });

  // Clear selection if selected node disappears after perspective switch
  $effect(() => {
    if (selectedId && !graph.nodes.some((n) => n.id === selectedId)) {
      setSelection(null, false);
    }
  });

  // Lookup maps for inspector
  let storyByKey = $derived.by(() => {
    const m = new Map<string, StoryAssurance>();
    for (const st of report.stories || []) m.set(st.story.key, st);
    return m;
  });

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
      case 'story':
        return 'users';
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
    if (!highlighted) return '#33363d';
    switch (status) {
      case 'ok':
        return '#4cc38a';
      case 'ng':
        return '#f27272';
      case 'warn':
        return '#e5a93c';
      default:
        return '#6eb2f7';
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

{#if isMaximized}
  <div class="graph-backdrop" role="presentation" onclick={toggleMaximize}></div>
{/if}

<div class="graph-shell" class:maximized={isMaximized}>
  <div class="graph-topbar">
    <div class="topbar-left">
      <div class="graph-legend" aria-label="ノード状態凡例">
        <span class="legend-item"><span class="legend-dot ok"></span>整合済</span>
        <span class="legend-item"><span class="legend-dot muted"></span>静的OK</span>
        <span class="legend-item"><span class="legend-dot warn"></span>要確認</span>
        <span class="legend-item"><span class="legend-dot ng"></span>不整合</span>
        <HelpTooltip
          text="ドラッグで移動・ホイールで拡縮・ノードクリックで系譜ハイライト＆詳細表示・Escで解除できます。"
          label="グラフ操作ヘルプ"
          align="left"
        />
      </div>
      {#if graph.features.length > 0}
        <span class="topbar-sep" aria-hidden="true"></span>
        <div class="feature-axis-inline" role="toolbar" aria-label="機能領域フィルタ" data-testid="graph-feature-filter">
          <button
            type="button"
            class="feature-chip {selectedFeature === '' ? 'active' : ''}"
            onclick={() => (selectedFeature = '')}
          >
            すべて
          </button>
          {#each graph.features as feat (feat.id)}
            <button
              type="button"
              class="feature-chip {selectedFeature === feat.id ? 'active' : ''}"
              onclick={() => (selectedFeature = selectedFeature === feat.id ? '' : feat.id)}
              title={`「${feat.label}」に関わるストーリー・要件・仕様・実装・テストをハイライト`}
              data-testid={`feature-chip-${feat.id}`}
            >
              <span>{feat.label}</span>
              <span class="feature-chip-cnt">{feat.specCount}</span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
    <div class="graph-controls">
      <button type="button" class="btn ghost small" onclick={() => zoomByStep(-0.05)} title="縮小">
        <Icon name="zoom-out" size={13} />
      </button>
      <span class="zoom-label">{Math.round(zoom * 100)}%</span>
      <button type="button" class="btn ghost small" onclick={() => zoomByStep(0.05)} title="拡大">
        <Icon name="zoom-in" size={13} />
      </button>
      <button type="button" class="btn ghost small" onclick={fitToView} title="全体を表示">
        <Icon name="scan" size={13} />
        全体表示
      </button>
      <button
        type="button"
        class="btn ghost small"
        onclick={toggleMaximize}
        title={isMaximized ? '通常表示に戻す' : 'グラフを最大化'}
        aria-pressed={isMaximized}
      >
        <Icon name={isMaximized ? 'minimize' : 'maximize'} size={13} />
        {isMaximized ? '元に戻す' : '最大化'}
      </button>
    </div>
  </div>

  <div
    class="graph-body"
    class:has-inspector={!!selectedNode}
    class:inspector-is-collapsed={!!selectedNode && inspectorCollapsed}
    class:resizing-inspector={resizingInspector}
    style={selectedNode && !inspectorCollapsed ? `--inspector-w: ${inspectorWidth}px;` : undefined}
    bind:this={graphBodyEl}
  >
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div
      class="graph-viewport"
      class:dragging
      role="application"
      aria-label="6層トレーサビリティ・ノードグラフ"
      tabindex="0"
      style="background-size: {gridStepPx}px {gridStepPx}px; background-position: {Math.round(panX)}px {Math.round(panY)}px;"
      bind:this={containerEl}
      onpointerdown={onPointerDown}
      onpointermove={onPointerMove}
      onpointerup={endDrag}
      onpointercancel={endDrag}
      onclick={onViewportClick}
      onkeydown={onViewportKeyDown}
    >
      <div
        class="graph-stage"
        data-zoom={zoom}
        data-pan-x={panX}
        data-pan-y={panY}
      >
        <!-- Edges SVG Layer (Screen-space native DPR vectors) -->
        <svg class="edges-svg" aria-hidden="true">
          {#each projectedEdges as pe (pe.edge.id)}
            {@const isHighlighted = !lineage || lineage.edgeIds.has(pe.edge.id)}
            {@const isFocusEdge = !!lineage && lineage.edgeIds.has(pe.edge.id)}
            <path
              d={pe.path}
              fill="none"
              stroke={edgeColor(pe.edge.status, isFocusEdge)}
              stroke-width={isFocusEdge ? Math.max(1.5, 2.2 * zoom) : Math.max(1, 1.4 * zoom)}
              stroke-opacity={isHighlighted ? (isFocusEdge ? 0.95 : 0.65) : 0.14}
              stroke-dasharray={pe.edge.status === 'warn' ? '5 4' : pe.edge.direct ? '6 3' : undefined}
            />
          {/each}
        </svg>

        <!-- Column Headers (Integer pixel placement, zero CSS scale) -->
        {#each projectedColumns as pc (pc.col.layer)}
          <div
            class="col-header"
            style="left:{pc.rect.left}px; top:{pc.rect.top}px; width:{typo.shortColumnHeader ? pc.rect.width + Math.round(44 * zoom) : pc.rect.width}px; padding:{typo.headerPadY}px {typo.shortColumnHeader ? 4 : typo.headerPadX}px; border-radius:{typo.headerRadiusPx}px;"
          >
            {#if !typo.shortColumnHeader}
              <Icon name={layerIcon(pc.col.layer)} size={typo.headerIconPx} class="ico-muted" />
            {/if}
            <span class="col-title" style="font-size:{typo.headerTitlePx}px;">{pc.col.label}</span>
            {#if typo.showColumnSublabel}
              <span class="col-sub" style="font-size:{typo.headerSubPx}px;">{pc.col.sublabel}</span>
            {/if}
          </div>
        {/each}

        <!-- Nodes HTML Layer (Integer pixel placement + native DPR typography, zero CSS scale) -->
        {#each visibleNodes as pn (pn.node.id)}
          {@const node = pn.node}
          {@const rect = pn.rect}
          {@const isHighlighted = !lineage || lineage.nodeIds.has(node.id)}
          {@const isSelected = selectedId === node.id}
          <button
            type="button"
            class="g-node layer-{node.layer} st-{node.status}"
            class:dim={!isHighlighted}
            class:selected={isSelected}
            class:missing={node.missing}
            style="left:{rect.left}px; top:{rect.top}px; width:{rect.width}px; height:{rect.height}px; padding:{typo.padY}px {typo.padRight}px {typo.padY}px {typo.padLeft}px; gap:{typo.gapPx}px; border-radius:{typo.radiusPx}px; border-left-width:{typo.borderLeftPx}px;"
            title={node.fullTitle}
            onmouseenter={() => (hoveredId = node.id)}
            onmouseleave={() => (hoveredId = null)}
            onclick={() => onNodeClick(node)}
            ondblclick={() => {
              setSelection(node.id);
              focusNode(node);
            }}
          >
            <div class="g-node-top">
              <span class="g-node-key" style="font-size:{typo.keyFontPx}px;">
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
                  size={typo.iconPx}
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
              {#if (node.layer === 'req' || node.layer === 'spec') && node.featureLabel}
                <span
                  class="g-feature-pill"
                  class:is-dot={typo.compactFeatureDot}
                  style={typo.compactFeatureDot ? `background:${featureDotColor(node.feature)};` : undefined}
                  data-testid="node-feature-pill"
                  title={`機能領域: ${node.featureLabel}`}
                  aria-label={`機能領域: ${node.featureLabel}`}
                >
                  {node.featureLabel}
                </span>
              {:else if node.layer === 'story' && node.features && node.features.length > 0 && !typo.showSubtitle}
                <span
                  class="g-feature-pill is-dot"
                  style={`background:${featureDotColor(node.features[0].id)};`}
                  data-testid="node-feature-pill"
                  title={`実現機能: ${node.features.map((f) => f.label).join(' / ')}`}
                  aria-label={`実現機能: ${node.features.map((f) => f.label).join(' / ')}`}
                >
                  {node.features[0].label}
                </span>
              {/if}
            </div>
            {#if typo.showTitle}
              <div class="g-node-title" style="font-size:{typo.titleFontPx}px;">{node.title}</div>
            {/if}
            {#if node.layer === 'story' && node.features && node.features.length > 0 && typo.showSubtitle}
              <div class="g-story-features" title={`実現機能: ${node.features.map((f) => f.label).join(' / ')}`}>
                {#each node.features.slice(0, 2) as ft (ft.id)}
                  <span class="g-feature-pill" data-testid="node-feature-pill">{ft.label}</span>
                {/each}
                {#if node.features.length > 2}
                  <span class="g-feature-more">+{node.features.length - 2}</span>
                {/if}
              </div>
            {:else if typo.showSubtitle && (node.layer === 'product' || node.layer === 'story' || node.layer === 'req' || node.layer === 'spec')}
              <div class="g-node-sub" style="font-size:{typo.subFontPx}px;">{node.subtitle}</div>
            {/if}
          </button>
        {/each}
      </div>
    </div>

    <!-- Docked Right-Side Node Inspector (collapsible + drag-resizable) -->
    {#if selectedNode}
      {#if inspectorCollapsed}
        <aside class="inspector inspector-collapsed" aria-label="折りたたまれたノード詳細インスペクタ">
          <button
            type="button"
            class="btn ghost small"
            onclick={() => (inspectorCollapsed = false)}
            title="インスペクタを展開"
            aria-label="インスペクタを展開"
          >
            <Icon name="panel-right-open" size={14} />
          </button>
          <span class="collapsed-key" title="{selectedNode.key}（Escまたは背景クリックで選択解除）">{selectedNode.key}</span>
        </aside>
      {:else}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
        <div
          class="inspector-resizer"
          class:active={resizingInspector}
          role="separator"
          aria-orientation="vertical"
          aria-label="インスペクタの幅を変更"
          aria-valuemin={INSPECTOR_MIN_WIDTH}
          aria-valuemax={INSPECTOR_MAX_WIDTH}
          aria-valuenow={inspectorWidth}
          tabindex="0"
          title="ドラッグで幅変更 · ダブルクリックでリセット"
          onpointerdown={onInspectorResizeDown}
          onpointermove={onInspectorResizeMove}
          onpointerup={endInspectorResize}
          onpointercancel={endInspectorResize}
          ondblclick={() => (inspectorWidth = INSPECTOR_DEFAULT_WIDTH)}
          onkeydown={onInspectorResizeKeyDown}
        ></div>

        <aside class="inspector" aria-label="ノード詳細インスペクタ">
          <div class="inspector-head">
            <div class="inspector-title">
              <Icon name={layerIcon(selectedNode.layer)} size={15} class="ico-muted" />
              <span class="badge neutral">{layerLabelJa(selectedNode.layer)}</span>
              <strong>{selectedNode.key}</strong>
            </div>
            <div class="row-actions inspector-header-actions" style="margin-top:0;">
              <button
                type="button"
                class="btn ghost small"
                onclick={() => focusNode(selectedNode!)}
                title="中央フォーカス（選択解除は Esc・同ノード再クリック・背景クリック）"
                aria-label="中央フォーカス"
              >
                <Icon name="target" size={12} />
              </button>
              <button
                type="button"
                class="btn ghost small"
                onclick={() => (inspectorCollapsed = true)}
                title="インスペクタを折りたたむ"
                aria-label="インスペクタを折りたたむ"
              >
                <Icon name="panel-right-close" size={13} />
              </button>
            </div>
          </div>

          <div class="inspector-body">
            {#if selectedNode.layer !== 'product'}
              <div class="insp-fulltitle">{selectedNode.fullTitle}</div>
            {/if}

            {#if selectedNode.refKey && (selectedNode.layer === 'story' || selectedNode.layer === 'spec' || selectedNode.layer === 'impl' || selectedNode.layer === 'test' || selectedNode.layer === 'req')}
              <div class="insp-actions">
                <button type="button" class="btn secondary small" onclick={() => onOpenSpec(selectedNode!.refKey!)}>
                  <Icon name="external-link" size={12} />
                  {GLOSSARY.navSpecs.label}で開く
                </button>
                <span class="insp-esc-hint muted">Esc / 背景クリックで解除</span>
              </div>
            {/if}

            {#if selectedNode.layer === 'product'}
              <p class="mt-0" style="font-size: var(--text-sm); line-height:1.6;">{report.product.purpose}</p>
              <div class="insp-stack">
                <div>
                  <div class="insp-label"><Icon name="users" size={13} /> 対象ユーザー</div>
                  <ul class="insp-list">
                    {#each report.product.personas as p, i (`${p.role}-${i}`)}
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
            {:else if selectedNode.layer === 'story' && selectedNode.refKey && storyByKey.get(selectedNode.refKey)}
              {@const st = storyByKey.get(selectedNode.refKey)!}
              <SpecMetaStrip itemType="story" status={st.story.status} verdict={st.health_status} />
              {#if st.story.body_md}
                <div class="md-rendered">
                  {@html renderMarkdown(st.story.body_md)}
                </div>
              {/if}
              <div class="insp-label mt-8"><Icon name="target" size={13} /> 紐づく要件 (REQ)</div>
              <div class="insp-spec-links">
                {#each st.requirements as rq (rq.req.key)}
                  <button
                    type="button"
                    class="btn ghost small"
                    onclick={() => {
                      setSelection(`req:${rq.req.key}`);
                    }}
                  >
                    <Icon name="target" size={12} />
                    {rq.req.key}: {rq.req.title}
                  </button>
                {/each}
              </div>
            {:else if selectedNode.layer === 'req' && selectedNode.refKey && reqByKey.get(selectedNode.refKey)}
              {@const rq = reqByKey.get(selectedNode.refKey)!}
              <SpecMetaStrip itemType="req" status={rq.req.status} component={rq.req.component} verdict={rq.health_status} />
              {#if rq.req.body_md}
                <div class="md-rendered">
                  {@html renderMarkdown(rq.req.body_md.replace(/^##\s*背景・目的\s*/m, '').trim())}
                </div>
              {/if}
              <div class="insp-label mt-8"><Icon name="file-code" size={13} /> 紐づく仕様</div>
              <div class="insp-spec-links">
                {#each rq.specs as sp (sp.spec.key)}
                  <button
                    type="button"
                    class="btn ghost small"
                    onclick={() => {
                      setSelection(`spec:${sp.spec.key}`);
                    }}
                  >
                    <Icon name="file-code" size={12} />
                    {sp.spec.key}: {sp.spec.title}
                  </button>
                {/each}
              </div>
            {:else if selectedNode.layer === 'spec' && selectedNode.refKey && specByKey.get(selectedNode.refKey)}
              {@const sp = specByKey.get(selectedNode.refKey)!}
              <SpecMetaStrip
                itemType="spec"
                status={sp.spec.status}
                component={sp.spec.component}
                verdict={sp.assurance_status}
                prNumber={sp.latest_pr_check?.pr_number}
                showExecutionEnv={true}
              />
              <EarsCardList lint={sp.ears} acCoverage={sp.ac_coverage} compact={true} />
              <EvidencePanel implementations={sp.implementations} tests={sp.tests} />
            {:else if (selectedNode.layer === 'impl' || selectedNode.layer === 'test') && selectedNode.refKey && specByKey.get(selectedNode.refKey)}
              {@const sp = specByKey.get(selectedNode.refKey)!}
              {@const isImpl = selectedNode.layer === 'impl'}
              {@const evList = isImpl ? sp.implementations : sp.tests}
              <SpecMetaStrip
                itemType="spec"
                status={sp.spec.status}
                component={sp.spec.component}
                verdict={sp.assurance_status}
                prNumber={sp.latest_pr_check?.pr_number}
                showExecutionEnv={true}
              />
              {#if evList.length === 1}
                {@const detail = getSelectedEvidence(selectedNode)}
                {#if detail}
                  <div class="ev-detail-meta">
                    <code>{detail.ev.symbol}</code>
                    <span class="muted">{detail.ev.file}:{detail.ev.line}</span>
                    {#if detail.ev.is_test}
                      <span class="badge {detail.ev.status === 'pass' ? 'ok' : detail.ev.status === 'fail' ? 'ng' : 'neutral'}">
                        {testExecStatusJa(detail.ev.status)}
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
                {/if}
              {:else if evList.length > 1}
                <div class="insp-label mt-8">
                  <Icon name={isImpl ? 'code' : 'flask'} size={13} />
                  {isImpl ? `実装証跡 (${evList.length}箇所)` : `テスト保証 (${evList.length}件)`}
                </div>
                <EvidencePanel
                  implementations={isImpl ? sp.implementations : []}
                  tests={isImpl ? [] : sp.tests}
                />
              {:else}
                <p class="muted mb-0">{selectedNode.fullTitle}</p>
              {/if}
            {:else}
              <p class="muted mb-0">{selectedNode.fullTitle}</p>
            {/if}
          </div>
        </aside>
      {/if}
    {/if}
  </div>
</div>

<style>
  .graph-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(6, 10, 16, 0.72);
    z-index: 44;
  }
  .graph-shell {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
    margin-bottom: 0;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .graph-shell.maximized {
    position: fixed;
    inset: 12px;
    z-index: 45;
    margin-bottom: 0;
    display: flex;
    flex-direction: column;
    box-shadow: 0 20px 56px rgba(0, 0, 0, 0.7);
    border-color: var(--border-strong);
  }
  .graph-topbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 6px 10px;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
    gap: 6px 10px;
    flex-wrap: wrap;
    flex-shrink: 0;
    min-width: 0;
  }
  .topbar-left {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px 8px;
    min-width: 0;
    flex: 1 1 560px;
  }
  .topbar-sep {
    width: 1px;
    height: 16px;
    background: var(--border-strong);
    flex-shrink: 0;
  }
  .graph-legend {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-xs);
    color: var(--muted);
    flex-shrink: 0;
    white-space: nowrap;
  }
  .legend-item {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .legend-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    flex-shrink: 0;
  }
  .legend-dot.ok {
    background: var(--green);
  }
  .legend-dot.muted {
    background: var(--blue);
  }
  .legend-dot.warn {
    background: var(--amber);
  }
  .legend-dot.ng {
    background: var(--red);
  }
  .graph-controls {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-shrink: 0;
    white-space: nowrap;
  }
  .zoom-label {
    font-family: var(--sans);
    font-size: var(--text-xs);
    color: var(--muted);
    min-width: 40px;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }
  .graph-body {
    display: grid;
    grid-template-columns: 1fr;
    flex: 1;
    min-height: 0;
  }
  @media (max-width: 860px) {
    .graph-shell {
      flex: none;
    }
    .graph-body {
      flex: none;
      height: 460px;
    }
  }
  .graph-shell.maximized .graph-body {
    flex: 1;
    height: auto;
    min-height: 0;
  }
  .graph-body.has-inspector {
    grid-template-columns: minmax(0, 1fr) 6px var(--inspector-w, 400px);
  }
  .graph-body.has-inspector.inspector-is-collapsed {
    grid-template-columns: minmax(0, 1fr) 36px;
  }
  .graph-body.resizing-inspector {
    user-select: none;
  }
  @media (max-width: 1080px) {
    .graph-body.has-inspector,
    .graph-body.has-inspector.inspector-is-collapsed {
      grid-template-columns: 1fr;
      height: auto;
    }
    .graph-body.has-inspector .graph-viewport {
      height: 440px;
    }
    .inspector-resizer {
      display: none;
    }
    .inspector {
      border-left: none;
      border-top: 1px solid var(--border);
      max-height: 420px;
    }
    .inspector.inspector-collapsed {
      flex-direction: row;
      justify-content: space-between;
      padding: 6px 10px;
    }
    .collapsed-key {
      writing-mode: horizontal-tb;
    }
  }
  .graph-viewport {
    position: relative;
    width: 100%;
    height: 100%;
    overflow: hidden;
    cursor: grab;
    touch-action: pan-y;
    background-color: var(--bg-elev);
    background-image: radial-gradient(rgba(139, 148, 158, 0.16) 1px, transparent 1px);
    user-select: none;
    outline: none;
  }
  .graph-shell.maximized .graph-viewport {
    touch-action: none;
  }
  .graph-viewport:focus-visible {
    box-shadow: inset 0 0 0 1px var(--blue);
  }
  .graph-viewport.dragging {
    cursor: grabbing;
  }
  .graph-stage {
    position: absolute;
    inset: 0;
    overflow: hidden;
  }
  .col-header {
    position: absolute;
    display: flex;
    align-items: center;
    gap: 5px;
    background: rgba(19, 25, 36, 0.92);
    border: 1px solid var(--border);
    pointer-events: none;
    overflow: hidden;
  }
  .col-title {
    font-weight: 700;
    color: var(--text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .col-sub {
    color: var(--muted);
    margin-left: auto;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .edges-svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
    overflow: visible;
  }
  .g-node {
    position: absolute;
    display: flex;
    flex-direction: column;
    justify-content: center;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-left-style: solid;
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
    background: var(--panel-2);
    border-color: var(--border-strong);
    border-left-color: var(--amber);
  }
  .g-node-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 4px;
    min-width: 0;
  }
  .g-node-key {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-family: var(--mono);
    font-weight: 700;
    color: var(--text);
    min-width: 0;
    line-height: 1.2;
  }
  .g-key-txt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .g-node-title {
    color: var(--text-sec);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    line-height: 1.25;
  }
  .g-node.layer-product .g-node-title {
    white-space: normal;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    line-height: 1.3;
  }
  .g-node-sub {
    font-family: var(--sans);
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    line-height: 1.2;
    font-variant-numeric: tabular-nums;
  }

  .inspector-resizer {
    position: relative;
    width: 6px;
    cursor: col-resize;
    background: var(--border);
    background-clip: content-box;
    padding: 0 2px;
    touch-action: none;
    outline: none;
    transition: background-color 0.12s ease;
  }
  .inspector-resizer:hover,
  .inspector-resizer:focus-visible,
  .inspector-resizer.active {
    background-color: var(--blue);
  }
  .inspector {
    background: var(--panel);
    border-left: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    overflow: hidden;
  }
  .inspector.inspector-collapsed {
    align-items: center;
    justify-content: space-between;
    padding: 8px 4px;
    gap: 8px;
  }
  .collapsed-key {
    writing-mode: vertical-rl;
    text-orientation: mixed;
    font-family: var(--mono);
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    max-height: 220px;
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
    font-size: var(--text-sm);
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
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text);
    margin-bottom: 10px;
    line-height: 1.45;
  }
  .insp-actions {
    margin-bottom: 12px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
  }
  .insp-esc-hint {
    font-size: var(--text-xs);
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
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--muted);
    margin-bottom: 6px;
  }
  .insp-list {
    margin: 0;
    padding-left: 16px;
    font-size: var(--text-xs);
    line-height: 1.55;
    color: var(--text-sec);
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
    font-size: var(--text-xs);
  }
  .feature-axis-inline {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px;
    min-width: 0;
  }
  .feature-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 7px;
    border-radius: var(--r-sm);
    border: 1px solid var(--border);
    background: var(--panel);
    color: var(--muted);
    font-size: var(--text-xs);
    font-weight: 500;
    cursor: pointer;
    white-space: nowrap;
    transition:
      background-color 140ms var(--ease-out),
      border-color 140ms var(--ease-out),
      color 140ms var(--ease-out);
  }
  .feature-chip:hover {
    color: var(--text);
    border-color: var(--border-strong);
  }
  .feature-chip.active {
    background: rgba(88, 166, 255, 0.14);
    border-color: var(--blue);
    color: var(--text);
  }
  .feature-chip-cnt {
    font-family: var(--sans);
    font-size: var(--text-xs);
    padding: 0 5px;
    border-radius: 4px;
    background: rgba(238, 240, 245, 0.08);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .feature-chip.active .feature-chip-cnt {
    background: rgba(88, 166, 255, 0.22);
    color: var(--blue);
  }
  .g-node-key {
    flex-shrink: 0;
  }
  .g-feature-pill {
    display: inline-flex;
    align-items: center;
    padding: 1px 5px;
    border-radius: 4px;
    font-size: var(--text-xs);
    font-weight: 600;
    line-height: 1.25;
    background: rgba(88, 166, 255, 0.12);
    border: 1px solid rgba(88, 166, 255, 0.32);
    color: #93c5fd;
    white-space: nowrap;
    max-width: 110px;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    flex-shrink: 1;
  }
  .g-feature-pill.is-dot {
    width: 7px;
    height: 7px;
    min-width: 7px;
    padding: 0;
    border-radius: 999px;
    border: none;
    color: transparent;
    overflow: hidden;
    flex-shrink: 0;
  }
  .g-story-features {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-wrap: nowrap;
    overflow: hidden;
    max-width: 100%;
  }
  .g-feature-more {
    font-size: var(--text-xs);
    color: var(--muted);
    font-weight: 600;
    flex-shrink: 0;
  }
</style>
