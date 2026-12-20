// @relation(SPEC-014)
import type { AssuranceReport, ReqAssurance, SpecAssurance, StoryAssurance } from './api';
import { formatDurationMS } from './ears';
import { featureLabel } from './features';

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

export { featureLabel } from './features';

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
      label: `${colNum++}. プロダクト方針`,
      sublabel: '目的・設計原則',
    });
  }
  if (showStory) {
    activeLayers.push({
      layer: 'story',
      label: `${colNum++}. ユーザーストーリー`,
      sublabel: '対象ユーザー・価値',
    });
  }
  activeLayers.push({
    layer: 'req',
    label: `${colNum++}. 要件`,
    sublabel: '業務要件',
  });
  activeLayers.push({ layer: 'spec', label: `${colNum++}. 仕様`, sublabel: '受け入れ条件' });
  if (showImplAndTest) {
    activeLayers.push({
      layer: 'impl',
      label: `${colNum++}. 実装証跡`,
      sublabel: '実装シンボル・位置',
    });
    activeLayers.push({
      layer: 'test',
      label: `${colNum++}. テスト保証`,
      sublabel: '自動テスト実測',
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
  const edgeIdSet = new Set<string>();

  const addNode = (n: GraphNode) => {
    if (nodeById.has(n.id)) return;
    nodes.push(n);
    nodeById.set(n.id, n);
  };

  const addEdge = (fromId: string, toId: string, status: NodeHealth, direct = false) => {
    const id = `${fromId}->${toId}`;
    if (edgeIdSet.has(id)) return;
    const f = nodeById.get(fromId);
    const t = nodeById.get(toId);
    if (!f || !t) return;
    edgeIdSet.add(id);
    edges.push({
      id,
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
      key: '要件未接続',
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
  const placedSpecKeys = new Set<string>();

  for (let cIdx = 0; cIdx < clusters.length; cIdx++) {
    const cluster = clusters[cIdx];
    const clusterStartY = cursorY;
    const clusterReqIds: string[] = [];

    for (let gIdx = 0; gIdx < cluster.groups.length; gIdx++) {
      const grp = cluster.groups[gIdx];
      const groupStartY = cursorY;
      const specNodeIds: string[] = [];
      let placedAnySpecInGroup = false;

      for (let sIdx = 0; sIdx < grp.specs.length; sIdx++) {
        const sp = grp.specs[sIdx];
        const specId = `spec:${sp.spec.key}`;
        specNodeIds.push(specId);
        // 既に別REQから配置済みの共有SPECはエッジのみ張り、重複ノード生成を防ぐ (DAG対応)
        if (placedSpecKeys.has(sp.spec.key)) {
          continue;
        }
        placedSpecKeys.add(sp.spec.key);
        if (placedAnySpecInGroup) {
          cursorY += SPEC_GAP;
        }
        placedAnySpecInGroup = true;

        const specStartY = cursorY;
        const blockH = SPEC_H;
        const specHealth = mapAssuranceHealth(sp.assurance_status);
        const specY = specStartY;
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

        if (showImplAndTest) {
          const leafY = specStartY + (blockH - LEAF_H) / 2;
          let implNodeId: string;
          if (sp.implementations.length === 0) {
            implNodeId = `impl:${sp.spec.key}:missing`;
            addNode({
              id: implNodeId,
              layer: 'impl',
              x: colX.impl,
              y: leafY,
              w: COL_W.impl,
              h: LEAF_H,
              key: '実装未検出',
              title: '実装証跡なし',
              fullTitle: `${sp.spec.key} に紐づく実装コード証跡が見つかりません`,
              subtitle: sp.spec.key,
              status: 'warn',
              missing: true,
              refKey: sp.spec.key,
            });
            addEdge(specId, implNodeId, 'warn');
          } else {
            const first = sp.implementations[0];
            const count = sp.implementations.length;
            implNodeId = `impl:${sp.spec.key}:0`;
            const fileSet = new Set(sp.implementations.map((im) => im.file));
            addNode({
              id: implNodeId,
              layer: 'impl',
              x: colX.impl,
              y: leafY,
              w: COL_W.impl,
              h: LEAF_H,
              key: count === 1 ? clip(first.symbol, 26) : `実装 ${count}箇所`,
              title:
                count === 1
                  ? clip(`${first.file}:${first.line}`, 30)
                  : clip(`${first.symbol} ほか${count - 1}件`, 30),
              fullTitle:
                count === 1
                  ? `${first.symbol} (${first.file}:${first.line})`
                  : `${sp.spec.key}: 実装証跡 ${count}箇所（${fileSet.size}ファイル）`,
              subtitle: count === 1 ? first.package || 'implementation' : 'クリックで全一覧を表示',
              status: 'ok',
              refKey: sp.spec.key,
              evidenceIndex: 0,
            });
            addEdge(specId, implNodeId, 'ok');
          }

          if (sp.tests.length === 0) {
            const testNodeId = `test:${sp.spec.key}:missing`;
            addNode({
              id: testNodeId,
              layer: 'test',
              x: colX.test,
              y: leafY,
              w: COL_W.test,
              h: LEAF_H,
              key: 'テスト未検出',
              title: '保証テストなし',
              fullTitle: `${sp.spec.key} の保証テストが見つかりません`,
              subtitle: sp.spec.key,
              status: 'warn',
              missing: true,
              refKey: sp.spec.key,
            });
            addEdge(implNodeId, testNodeId, 'warn');
          } else {
            const count = sp.tests.length;
            const first = sp.tests[0];
            let passCount = 0;
            let failCount = 0;
            let skipCount = 0;
            let totalMs = 0;
            for (const ts of sp.tests) {
              if (ts.status === 'pass') passCount++;
              else if (ts.status === 'fail') failCount++;
              else if (ts.status === 'skip') skipCount++;
              totalMs += ts.duration_ms || 0;
            }
            const tHealth: NodeHealth =
              failCount > 0
                ? 'ng'
                : passCount === count
                  ? 'ok'
                  : passCount > 0
                    ? 'ok'
                    : skipCount > 0
                      ? 'warn'
                      : 'muted';
            const statusText =
              count === 1
                ? first.status === 'pass'
                  ? `PASS · ${formatDurationMS(first.duration_ms)}`
                  : first.status === 'fail'
                    ? `FAIL · ${formatDurationMS(first.duration_ms)}`
                    : first.status === 'skip'
                      ? 'SKIP'
                      : '未実行'
                : failCount > 0
                  ? `FAIL ${failCount}/${count} · ${formatDurationMS(totalMs)}`
                  : passCount > 0
                    ? `PASS ${passCount}/${count} · ${formatDurationMS(totalMs)}`
                    : skipCount > 0
                      ? `SKIP ${skipCount}/${count}`
                      : `未実行 ${count}件`;
            const testNodeId = `test:${sp.spec.key}:0`;
            addNode({
              id: testNodeId,
              layer: 'test',
              x: colX.test,
              y: leafY,
              w: COL_W.test,
              h: LEAF_H,
              key:
                count === 1
                  ? clip(first.symbol, 25)
                  : passCount > 0 || failCount > 0
                    ? `合格 ${passCount}/${count}件`
                    : `テスト ${count}件`,
              title: statusText,
              fullTitle:
                count === 1
                  ? `${first.symbol} (${first.file}:${first.line}) — ${statusText}`
                  : `${sp.spec.key}: テスト ${count}件（合格 ${passCount} / 失敗 ${failCount}）`,
              subtitle:
                count === 1 ? clip(`${first.file}:${first.line}`, 30) : 'クリックで全一覧を表示',
              status: tHealth,
              refKey: sp.spec.key,
              evidenceIndex: 0,
            });
            addEdge(implNodeId, testNodeId, tHealth);
          }
        }

        cursorY += blockH;
      }

      if (!placedAnySpecInGroup) {
        cursorY += LEAF_H;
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
      const reqFeatures: FeatureTag[] = Array.from(reqFeatSet.entries()).map(([id, label]) => ({
        id,
        label,
      }));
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
      const storyFeatures: FeatureTag[] = Array.from(storyFeatMap.entries()).map(([id, label]) => ({
        id,
        label,
      }));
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
    .filter(
      (n) =>
        (n.layer === 'spec' || n.layer === 'req') &&
        (n.feature === featureId || n.features?.some((f) => f.id === featureId)),
    )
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
