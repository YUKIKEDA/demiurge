import type { AssuranceReport, ReqAssurance, SpecAssurance } from './api';
import { formatDurationMS } from './ears';

export type GraphLayer = 'product' | 'req' | 'spec' | 'impl' | 'test';
export type NodeHealth = 'ok' | 'warn' | 'ng' | 'muted';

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
}

export interface GraphEdge {
  id: string;
  from: string;
  to: string;
  path: string;
  status: NodeHealth;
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
  width: number;
  height: number;
}

const COL_W = {
  product: 224,
  req: 226,
  spec: 244,
  impl: 236,
  test: 236,
} as const;

const COL_GAP = 64;
const PAD_X = 24;
const HEADER_H = 54;
const PAD_BOTTOM = 28;
const LEAF_H = 52;
const LEAF_GAP = 10;
const SPEC_GAP = 14;
const REQ_GAP = 22;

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

export function buildAssuranceGraph(
  report: AssuranceReport,
  reqs: ReqAssurance[],
  unlinkedSpecs: SpecAssurance[],
): AssuranceGraphModel {
  const xProduct = PAD_X;
  const xReq = xProduct + COL_W.product + COL_GAP;
  const xSpec = xReq + COL_W.req + COL_GAP;
  const xImpl = xSpec + COL_W.spec + COL_GAP;
  const xTest = xImpl + COL_W.impl + COL_GAP;

  const columns: GraphColumn[] = [
    {
      layer: 'product',
      label: '1. Product Goal',
      sublabel: '目的・達成したいこと',
      x: xProduct,
      w: COL_W.product,
    },
    {
      layer: 'req',
      label: '2. Requirements',
      sublabel: '要件・ユーザー価値',
      x: xReq,
      w: COL_W.req,
    },
    {
      layer: 'spec',
      label: '3. Specifications',
      sublabel: 'EARS 外部仕様',
      x: xSpec,
      w: COL_W.spec,
    },
    {
      layer: 'impl',
      label: '4. Realization',
      sublabel: '実装コード (AST)',
      x: xImpl,
      w: COL_W.impl,
    },
    {
      layer: 'test',
      label: '5. Verification',
      sublabel: '保証テスト (実測)',
      x: xTest,
      w: COL_W.test,
    },
  ];

  const nodes: GraphNode[] = [];
  const edges: GraphEdge[] = [];
  const nodeById = new Map<string, GraphNode>();

  const addNode = (n: GraphNode) => {
    nodes.push(n);
    nodeById.set(n.id, n);
  };

  const addEdge = (fromId: string, toId: string, status: NodeHealth) => {
    const f = nodeById.get(fromId);
    const t = nodeById.get(toId);
    if (!f || !t) return;
    edges.push({
      id: `${fromId}->${toId}`,
      from: fromId,
      to: toId,
      path: bezierPath(f, t),
      status,
    });
  };

  interface ReqGroupInput {
    id: string;
    key: string;
    title: string;
    subtitle: string;
    status: NodeHealth;
    missing?: boolean;
    refKey?: string;
    specs: SpecAssurance[];
  }

  const groups: ReqGroupInput[] = reqs.map((rq) => ({
    id: `req:${rq.req.key}`,
    key: rq.req.key,
    title: rq.req.title,
    subtitle: `${rq.passed_specs}/${rq.total_specs} SPEC${rq.req.component ? ` · ${rq.req.component}` : ''}`,
    status: mapAssuranceHealth(rq.health_status),
    refKey: rq.req.key,
    specs: rq.specs,
  }));

  if (unlinkedSpecs.length > 0) {
    groups.push({
      id: 'req:UNLINKED',
      key: 'UNLINKED',
      title: 'REQ 未接続の仕様',
      subtitle: `${unlinkedSpecs.length} SPEC`,
      status: 'warn',
      missing: true,
      specs: unlinkedSpecs,
    });
  }

  let cursorY = HEADER_H;
  const reqNodeIds: string[] = [];

  for (const grp of groups) {
    const groupStartY = cursorY;
    const specNodeIds: string[] = [];

    if (grp.specs.length === 0) {
      const slotH = LEAF_H;
      cursorY += slotH;
    } else {
      for (let sIdx = 0; sIdx < grp.specs.length; sIdx++) {
        const sp = grp.specs[sIdx];
        const specStartY = cursorY;
        const implCount = Math.max(1, sp.implementations.length);
        const testCount = Math.max(1, sp.tests.length);
        const rows = Math.max(implCount, testCount);
        const blockH = rows * LEAF_H + (rows - 1) * LEAF_GAP;

        const specId = `spec:${sp.spec.key}`;
        const specHealth = mapAssuranceHealth(sp.assurance_status);
        const specH = 58;
        const specY = specStartY + (blockH - specH) / 2;
        addNode({
          id: specId,
          layer: 'spec',
          x: xSpec,
          y: specY,
          w: COL_W.spec,
          h: specH,
          key: sp.spec.key,
          title: clip(sp.spec.title, 20),
          fullTitle: sp.spec.title,
          subtitle: `EARS ${sp.ears.clauses.length}件${sp.spec.component ? ` · ${sp.spec.component}` : ''}`,
          status: specHealth,
          refKey: sp.spec.key,
        });
        specNodeIds.push(specId);

        // Implementation nodes (Column 4)
        const implIds: string[] = [];
        const implTotalH = implCount * LEAF_H + (implCount - 1) * LEAF_GAP;
        const implOffsetY = specStartY + (blockH - implTotalH) / 2;
        if (sp.implementations.length === 0) {
          const id = `impl:${sp.spec.key}:missing`;
          addNode({
            id,
            layer: 'impl',
            x: xImpl,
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
              x: xImpl,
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

        // Test nodes (Column 5)
        const testTotalH = testCount * LEAF_H + (testCount - 1) * LEAF_GAP;
        const testOffsetY = specStartY + (blockH - testTotalH) / 2;
        if (sp.tests.length === 0) {
          const id = `test:${sp.spec.key}:missing`;
          addNode({
            id,
            layer: 'test',
            x: xTest,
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
              x: xTest,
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

        cursorY += blockH;
        if (sIdx < grp.specs.length - 1) {
          cursorY += SPEC_GAP;
        }
      }
    }

    const groupH = cursorY - groupStartY;
    const reqH = 62;
    const reqY = groupStartY + (groupH - reqH) / 2;
    addNode({
      id: grp.id,
      layer: 'req',
      x: xReq,
      y: reqY,
      w: COL_W.req,
      h: reqH,
      key: grp.key,
      title: clip(grp.title, 18),
      fullTitle: grp.title,
      subtitle: grp.subtitle,
      status: grp.status,
      missing: grp.missing,
      refKey: grp.refKey,
    });
    reqNodeIds.push(grp.id);

    for (const sid of specNodeIds) {
      const sNode = nodeById.get(sid);
      addEdge(grp.id, sid, sNode ? sNode.status : grp.status);
    }

    cursorY += REQ_GAP;
  }

  const contentBottom = Math.max(HEADER_H + 140, cursorY - REQ_GAP);
  const productH = 92;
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
    x: xProduct,
    y: productY,
    w: COL_W.product,
    h: productH,
    key: report.product.name || 'Product',
    title: clip(report.product.purpose || report.product.tagline || 'Product Charter', 34),
    fullTitle: report.product.purpose || report.product.tagline || report.product.name,
    subtitle: `Score ${report.summary.assurance_score.toFixed(0)}% · ${report.summary.total_reqs} REQ · ${report.summary.total_specs} SPEC`,
    status: prodHealth,
  });

  for (const rid of reqNodeIds) {
    const rNode = nodeById.get(rid);
    addEdge('product', rid, rNode ? rNode.status : prodHealth);
  }

  const width = xTest + COL_W.test + PAD_X;
  const height = contentBottom + PAD_BOTTOM;

  return { nodes, edges, columns, width, height };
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
