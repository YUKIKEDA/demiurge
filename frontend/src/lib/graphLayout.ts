// @relation(SPEC-014)
import type { AssuranceReport, ReqAssurance, SpecAssurance, StoryAssurance } from './api';
import { formatDurationMS } from './ears';

export type GraphLayer = 'product' | 'story' | 'req' | 'spec' | 'impl' | 'test';
export type NodeHealth = 'ok' | 'warn' | 'ng' | 'muted';

export interface FeatureTag {
  id: string;
  label: string;
}

export interface FeatureSummary {
  id: string;
  label: string;
  specCount: number;
}

export const FEATURE_LABEL_MAP: Record<string, string> = {
  verify: '品質検証・自動保証',
  db: '仕様検索・トレース',
  ai: 'AI対話・ドラフト',
  'web-ui': 'UI・可視化',
  ui: 'UI・操作性',
  config: '設定・運用基盤',
  github: 'GitHub連携',
  ops: '運用・デプロイ',
  runner: '自動実装ランナー',
};

export function featureLabel(component?: string): string {
  const key = (component || '').trim().toLowerCase();
  if (!key) return '共通機能';
  return FEATURE_LABEL_MAP[key] ?? component!.trim();
}

export interface GraphNode {
  id: string;
  layer: GraphLayer;
  x: number;
  y: number;
  w: number;
  h: number;
  key: string;
  title: string;
  fullTitle: string;
  subtitle: string;
  status: NodeHealth;
  missing?: boolean;
  refKey?: string;
  evidenceIndex?: number;
  feature?: string;
  featureLabel?: string;
  features?: FeatureTag[];
}

export interface GraphEdge {
  id: string;
  from: string;
  to: string;
  path: string;
  status: NodeHealth;
  direct?: boolean;
}

export interface GraphColumn {
  layer: GraphLayer;
  label: string;
  sublabel: string;
  x: number;
  w: number;
}

export interface AssuranceGraphModel {
  nodes: GraphNode[];
  edges: GraphEdge[];
  columns: GraphColumn[];
  features: FeatureSummary[];
  width: number;
  height: number;
}

const COL_W = {
  product: 230,
  story: 256,
  req: 248,
  spec: 262,
  impl: 236,
  test: 236,
} as const;

const COL_GAP = 60;
const PAD_X = 24;
const HEADER_H = 54;
const PAD_BOTTOM = 28;
const LEAF_H = 52;
const LEAF_GAP = 10;
const SPEC_H = 66;
const SPEC_GAP = 14;
const REQ_GAP = 22;
const STORY_GAP = 28;

function clip(s: string, max: number): string {
  const clean = s.replace(/\s+/g, ' ').trim();
  if (clean.length <= max) return clean;
  return clean.slice(0, max - 1) + '…';
}

function mapAssuranceHealth(status: string): NodeHealth {
  switch (status) {
    case 'verified':
      return 'ok';
    case 'failed':
      return 'ng';
    case 'warning':
      return 'warn';
    default:
      return 'muted';
  }
}

function bezierPath(from: GraphNode, to: GraphNode): string {
  const x1 = from.x + from.w;
  const y1 = from.y + from.h / 2;
  const x2 = to.x;
  const y2 = to.y + to.h / 2;
  const dx = Math.max(24, (x2 - x1) * 0.5);
  return `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`;
}

interface ReqGroupInput {
  id: string;
  key: string;
  title: string;
  subtitle: string;
  status: NodeHealth;
  missing?: boolean;
  refKey?: string;
  component?: string;
  specs: SpecAssurance[];
}

interface StoryClusterInput {
  story?: StoryAssurance;
  groups: ReqGroupInput[];
}

function toReqGroup(rq: ReqAssurance): ReqGroupInput {
  const comp = rq.req.component || rq.specs[0]?.spec.component || '';
  return {
    id: `req:${rq.req.key}`,
    key: rq.req.key,
    title: rq.req.title,
    subtitle: `${rq.passed_specs}/${rq.total_specs} SPEC`,
    status: mapAssuranceHealth(rq.health_status),
    refKey: rq.req.key,
    component: comp,
    specs: rq.specs,
  };
}

/**
 * Builds the unified hybrid 6-layer assurance graph model:
 * Product Goal -> User Story -> Requirements -> Specifications -> Realization -> Verification
 * (with non-functional / operational REQs linked directly from Product Goal).
 */
export function buildAssuranceGraph(
  report: AssuranceReport,
  reqs: ReqAssurance[],
  unlinkedSpecs: SpecAssurance[],
  storiesInput?: StoryAssurance[],
  directReqsInput?: ReqAssurance[],
): AssuranceGraphModel {
  const showProduct = true;
  const showStory = true;
  const showImplAndTest = true;

  const activeLayers: { layer: GraphLayer; label: string; sublabel: string }[] = [];
  let colNum = 1;
  if (showProduct) {
    activeLayers.push({
      layer: 'product',
      label: `${colNum++}. Product Goal`,
      sublabel: '目的・達成したいこと',
    });
  }
  if (showStory) {
    activeLayers.push({
      layer: 'story',
      label: `${colNum++}. User Story`,
      sublabel: '利用フロー・ペルソナ',
    });
  }
  activeLayers.push({
    layer: 'req',
    label: `${colNum++}. Requirements`,
    sublabel: '要件・ユーザー価値',
  });
  activeLayers.push({ layer: 'spec', label: `${colNum++}. Specifications`, sublabel: '外部仕様' });
  if (showImplAndTest) {
    activeLayers.push({
      layer: 'impl',
      label: `${colNum++}. Realization`,
      sublabel: '実装コード (AST)',
    });
    activeLayers.push({
      layer: 'test',
      label: `${colNum++}. Verification`,
      sublabel: '保証テスト (実測)',
    });
  }

  const colX = {} as Record<GraphLayer, number>;
  const columns: GraphColumn[] = [];
  let curX = PAD_X;
  for (const l of activeLayers) {
    const w = COL_W[l.layer];
    colX[l.layer] = curX;
    columns.push({
      layer: l.layer,
      label: l.label,
      sublabel: l.sublabel,
      x: curX,
      w,
    });
    curX += w + COL_GAP;
  }

  const nodes: GraphNode[] = [];
  const edges: GraphEdge[] = [];
  const nodeById = new Map<string, GraphNode>();

  const addNode = (n: GraphNode) => {
    nodes.push(n);
    nodeById.set(n.id, n);
  };

  const addEdge = (fromId: string, toId: string, status: NodeHealth, direct = false) => {
    const f = nodeById.get(fromId);
    const t = nodeById.get(toId);
    if (!f || !t) return;
    edges.push({
      id: `${fromId}->${toId}`,
      from: fromId,
      to: toId,
      path: bezierPath(f, t),
      status,
      direct,
    });
  };

  // Build ordered clusters: Story-backed REQs first, then Direct REQs (e.g. non-functional REQ-004), then Unlinked SPECs.
  const clusters: StoryClusterInput[] = [];
  const visibleReqByKey = new Map<string, ReqAssurance>();
  for (const rq of reqs) {
    visibleReqByKey.set(rq.req.key, rq);
  }

  const storiesSource = storiesInput ?? report.stories ?? [];
  const placedReqKeys = new Set<string>();

  if (showStory && storiesSource.length > 0) {
    for (const st of storiesSource) {
      const childGroups: ReqGroupInput[] = [];
      for (const rq of st.requirements) {
        const filtered = visibleReqByKey.get(rq.req.key);
        if (filtered && !placedReqKeys.has(filtered.req.key)) {
          placedReqKeys.add(filtered.req.key);
          childGroups.push(toReqGroup(filtered));
        }
      }
      if (childGroups.length > 0) {
        clusters.push({ story: st, groups: childGroups });
      }
    }
  }

  const directGroups: ReqGroupInput[] = [];
  const directSource = directReqsInput ?? reqs;
  for (const rq of directSource) {
    if (!placedReqKeys.has(rq.req.key) && visibleReqByKey.has(rq.req.key)) {
      placedReqKeys.add(rq.req.key);
      directGroups.push(toReqGroup(visibleReqByKey.get(rq.req.key)!));
    }
  }
  // Ensure any remaining visible REQs not yet placed are included
  for (const rq of reqs) {
    if (!placedReqKeys.has(rq.req.key)) {
      placedReqKeys.add(rq.req.key);
      directGroups.push(toReqGroup(rq));
    }
  }
  if (unlinkedSpecs.length > 0) {
    directGroups.push({
      id: 'req:UNLINKED',
      key: 'UNLINKED',
      title: 'REQ 未接続の仕様',
      subtitle: `${unlinkedSpecs.length} SPEC`,
      status: 'warn',
      missing: true,
      specs: unlinkedSpecs,
    });
  }
  if (directGroups.length > 0) {
    clusters.push({ groups: directGroups });
  }

  let cursorY = HEADER_H;
  const storyNodeIds: string[] = [];
  const directReqNodeIds: string[] = [];

  for (let cIdx = 0; cIdx < clusters.length; cIdx++) {
    const cluster = clusters[cIdx];
    const clusterStartY = cursorY;
    const clusterReqIds: string[] = [];

    for (let gIdx = 0; gIdx < cluster.groups.length; gIdx++) {
      const grp = cluster.groups[gIdx];
      const groupStartY = cursorY;
      const specNodeIds: string[] = [];

      if (grp.specs.length === 0) {
        cursorY += LEAF_H;
      } else {
        for (let sIdx = 0; sIdx < grp.specs.length; sIdx++) {
          const sp = grp.specs[sIdx];
          const specStartY = cursorY;
          const implCount = Math.max(1, sp.implementations.length);
          const testCount = Math.max(1, sp.tests.length);
          const rows = showImplAndTest ? Math.max(implCount, testCount) : 1;
          const blockH = showImplAndTest ? rows * LEAF_H + (rows - 1) * LEAF_GAP : SPEC_H;

          const specId = `spec:${sp.spec.key}`;
          const specHealth = mapAssuranceHealth(sp.assurance_status);
          const specY = specStartY + (blockH - SPEC_H) / 2;
          const specComp = (sp.spec.component || grp.component || '').trim().toLowerCase();
          addNode({
            id: specId,
            layer: 'spec',
            x: colX.spec,
            y: specY,
            w: COL_W.spec,
            h: SPEC_H,
            key: sp.spec.key,
            title: clip(sp.spec.title, 26),
            fullTitle: sp.spec.title,
            subtitle: `受け入れ条件 ${sp.ears.clauses.length}件`,
            status: specHealth,
            refKey: sp.spec.key,
            feature: specComp || undefined,
            featureLabel: specComp ? featureLabel(specComp) : undefined,
          });
          specNodeIds.push(specId);

          if (showImplAndTest) {
            const implIds: string[] = [];
            const implTotalH = implCount * LEAF_H + (implCount - 1) * LEAF_GAP;
            const implOffsetY = specStartY + (blockH - implTotalH) / 2;
            if (sp.implementations.length === 0) {
              const id = `impl:${sp.spec.key}:missing`;
              addNode({
                id,
                layer: 'impl',
                x: colX.impl,
                y: implOffsetY,
                w: COL_W.impl,
                h: LEAF_H,
                key: '実装未検出',
                title: '@relation 未配置',
                fullTitle: `${sp.spec.key} の実装コードに @relation が見つかりません`,
                subtitle: sp.spec.key,
                status: 'warn',
                missing: true,
                refKey: sp.spec.key,
              });
              implIds.push(id);
              addEdge(specId, id, 'warn');
            } else {
              sp.implementations.forEach((im, idx) => {
                const id = `impl:${sp.spec.key}:${idx}`;
                addNode({
                  id,
                  layer: 'impl',
                  x: colX.impl,
                  y: implOffsetY + idx * (LEAF_H + LEAF_GAP),
                  w: COL_W.impl,
                  h: LEAF_H,
                  key: clip(im.symbol, 26),
                  title: clip(`${im.file}:${im.line}`, 30),
                  fullTitle: `${im.symbol} (${im.file}:${im.line})`,
                  subtitle: im.package || 'implementation',
                  status: 'ok',
                  refKey: sp.spec.key,
                  evidenceIndex: idx,
                });
                implIds.push(id);
                addEdge(specId, id, 'ok');
              });
            }

            const testTotalH = testCount * LEAF_H + (testCount - 1) * LEAF_GAP;
            const testOffsetY = specStartY + (blockH - testTotalH) / 2;
            if (sp.tests.length === 0) {
              const id = `test:${sp.spec.key}:missing`;
              addNode({
                id,
                layer: 'test',
                x: colX.test,
                y: testOffsetY,
                w: COL_W.test,
                h: LEAF_H,
                key: 'テスト未検出',
                title: '@relation テストなし',
                fullTitle: `${sp.spec.key} の保証テストが見つかりません`,
                subtitle: sp.spec.key,
                status: 'warn',
                missing: true,
                refKey: sp.spec.key,
              });
              for (const iid of implIds) addEdge(iid, id, 'warn');
            } else {
              sp.tests.forEach((ts, idx) => {
                const id = `test:${sp.spec.key}:${idx}`;
                const tHealth: NodeHealth =
                  ts.status === 'pass'
                    ? 'ok'
                    : ts.status === 'fail'
                      ? 'ng'
                      : ts.status === 'skip'
                        ? 'warn'
                        : 'muted';
                const statusText =
                  ts.status === 'pass'
                    ? `PASS · ${formatDurationMS(ts.duration_ms)}`
                    : ts.status === 'fail'
                      ? `FAIL · ${formatDurationMS(ts.duration_ms)}`
                      : ts.status === 'skip'
                        ? 'SKIP'
                        : '未実行';
                addNode({
                  id,
                  layer: 'test',
                  x: colX.test,
                  y: testOffsetY + idx * (LEAF_H + LEAF_GAP),
                  w: COL_W.test,
                  h: LEAF_H,
                  key: clip(ts.symbol, 25),
                  title: statusText,
                  fullTitle: `${ts.symbol} (${ts.file}:${ts.line}) — ${statusText}`,
                  subtitle: clip(`${ts.file}:${ts.line}`, 30),
                  status: tHealth,
                  refKey: sp.spec.key,
                  evidenceIndex: idx,
                });
                for (const iid of implIds) addEdge(iid, id, tHealth);
              });
            }
          }

          cursorY += blockH;
          if (sIdx < grp.specs.length - 1) {
            cursorY += SPEC_GAP;
          }
        }
      }

      const groupH = cursorY - groupStartY;
      const reqH = 70;
      const reqY = groupStartY + (groupH - reqH) / 2;
      const reqFeatSet = new Map<string, string>();
      if (grp.component) {
        const k = grp.component.trim().toLowerCase();
        if (k) reqFeatSet.set(k, featureLabel(k));
      }
      for (const sp of grp.specs) {
        const k = (sp.spec.component || '').trim().toLowerCase();
        if (k) reqFeatSet.set(k, featureLabel(k));
      }
      const reqFeatures: FeatureTag[] = Array.from(reqFeatSet.entries()).map(([id, label]) => ({ id, label }));
      addNode({
        id: grp.id,
        layer: 'req',
        x: colX.req,
        y: reqY,
        w: COL_W.req,
        h: reqH,
        key: grp.key,
        title: clip(grp.title, 24),
        fullTitle: grp.title,
        subtitle: grp.subtitle,
        status: grp.status,
        missing: grp.missing,
        refKey: grp.refKey,
        feature: reqFeatures[0]?.id,
        featureLabel: reqFeatures[0]?.label,
        features: reqFeatures,
      });
      clusterReqIds.push(grp.id);

      for (const sid of specNodeIds) {
        const sNode = nodeById.get(sid);
        addEdge(grp.id, sid, sNode ? sNode.status : grp.status);
      }

      if (gIdx < cluster.groups.length - 1) {
        cursorY += REQ_GAP;
      }
    }

    if (showStory && cluster.story) {
      const clusterH = cursorY - clusterStartY;
      const storyH = 82;
      const storyY = clusterStartY + (clusterH - storyH) / 2;
      const storyId = `story:${cluster.story.story.key}`;
      const storyHealth = mapAssuranceHealth(cluster.story.health_status);
      const storyFeatMap = new Map<string, string>();
      for (const g of cluster.groups) {
        if (g.component) {
          const k = g.component.trim().toLowerCase();
          if (k) storyFeatMap.set(k, featureLabel(k));
        }
        for (const sp of g.specs) {
          const k = (sp.spec.component || '').trim().toLowerCase();
          if (k) storyFeatMap.set(k, featureLabel(k));
        }
      }
      const storyFeatures: FeatureTag[] = Array.from(storyFeatMap.entries()).map(([id, label]) => ({ id, label }));
      addNode({
        id: storyId,
        layer: 'story',
        x: colX.story,
        y: storyY,
        w: COL_W.story,
        h: storyH,
        key: cluster.story.story.key,
        title: clip(cluster.story.story.title, 24),
        fullTitle: cluster.story.story.title,
        subtitle: `${cluster.groups.length} REQ · ${cluster.story.passed_specs}/${cluster.story.total_specs} SPEC`,
        status: storyHealth,
        refKey: cluster.story.story.key,
        features: storyFeatures,
      });
      storyNodeIds.push(storyId);
      for (const rid of clusterReqIds) {
        const rNode = nodeById.get(rid);
        addEdge(storyId, rid, rNode ? rNode.status : storyHealth);
      }
    } else {
      for (const rid of clusterReqIds) {
        directReqNodeIds.push(rid);
      }
    }

    if (cIdx < clusters.length - 1) {
      cursorY += STORY_GAP;
    }
  }

  const contentBottom = Math.max(HEADER_H + 140, cursorY);

  if (showProduct) {
    const productH = 96;
    const productY = HEADER_H + (contentBottom - HEADER_H - productH) / 2;
    const prodHealth: NodeHealth =
      report.summary.live_tests_failed > 0
        ? 'ng'
        : report.summary.assurance_score >= 95
          ? 'ok'
          : report.summary.assurance_score > 0
            ? 'warn'
            : 'muted';

    addNode({
      id: 'product',
      layer: 'product',
      x: colX.product,
      y: productY,
      w: COL_W.product,
      h: productH,
      key: report.product.name || 'Product',
      title: clip(report.product.purpose || report.product.tagline || 'プロダクト方針', 34),
      fullTitle: report.product.purpose || report.product.tagline || report.product.name,
      subtitle: `Score ${report.summary.assurance_score.toFixed(0)}% · ${report.summary.total_stories} STORY · ${report.summary.total_reqs} REQ · ${report.summary.total_specs} SPEC`,
      status: prodHealth,
    });

    for (const sid of storyNodeIds) {
      const sNode = nodeById.get(sid);
      addEdge('product', sid, sNode ? sNode.status : prodHealth);
    }
    for (const rid of directReqNodeIds) {
      const rNode = nodeById.get(rid);
      addEdge('product', rid, rNode ? rNode.status : prodHealth, true);
    }
  }

  const lastCol = columns[columns.length - 1];
  const width = lastCol ? lastCol.x + lastCol.w + PAD_X : 600;
  const height = contentBottom + PAD_BOTTOM;

  const featCounts = new Map<string, number>();
  for (const n of nodes) {
    if (n.layer === 'spec' && n.feature) {
      featCounts.set(n.feature, (featCounts.get(n.feature) ?? 0) + 1);
    }
  }
  const features: FeatureSummary[] = Array.from(featCounts.entries(), ([id, specCount]) => ({
    id,
    label: featureLabel(id),
    specCount,
  }));
  // oxlint-disable-next-line unicorn/no-array-sort
  features.sort((a, b) => b.specCount - a.specCount || a.label.localeCompare(b.label, 'ja'));

  return { nodes, edges, columns, features, width, height };
}

/**
 * Collects all nodes and edges across all 6 layers that belong to or realize a given feature/component.
 */
export function collectFeatureLineage(
  featureId: string,
  nodes: GraphNode[],
  edges: GraphEdge[],
): { nodeIds: Set<string>; edgeIds: Set<string> } {
  const nodeIds = new Set<string>();
  const edgeIds = new Set<string>();
  const seedIds = nodes
    .filter((n) => (n.layer === 'spec' || n.layer === 'req') && (n.feature === featureId || n.features?.some((f) => f.id === featureId)))
    .map((n) => n.id);
  for (const sid of seedIds) {
    const sub = collectLineage(sid, edges);
    for (const id of sub.nodeIds) nodeIds.add(id);
    for (const eid of sub.edgeIds) edgeIds.add(eid);
  }
  return { nodeIds, edgeIds };
}

export function collectLineage(
  startNodeId: string,
  edges: GraphEdge[],
): { nodeIds: Set<string>; edgeIds: Set<string> } {
  const nodeIds = new Set<string>([startNodeId]);
  const edgeIds = new Set<string>();

  // Walk upstream (to Product Goal)
  const upQueue = [startNodeId];
  while (upQueue.length > 0) {
    const cur = upQueue.shift()!;
    for (const e of edges) {
      if (e.to === cur && !edgeIds.has(e.id)) {
        edgeIds.add(e.id);
        if (!nodeIds.has(e.from)) {
          nodeIds.add(e.from);
          upQueue.push(e.from);
        }
      }
    }
  }

  // Walk downstream (to Tests)
  const downQueue = [startNodeId];
  while (downQueue.length > 0) {
    const cur = downQueue.shift()!;
    for (const e of edges) {
      if (e.from === cur && !edgeIds.has(e.id)) {
        edgeIds.add(e.id);
        if (!nodeIds.has(e.to)) {
          nodeIds.add(e.to);
          downQueue.push(e.to);
        }
      }
    }
  }

  return { nodeIds, edgeIds };
}
