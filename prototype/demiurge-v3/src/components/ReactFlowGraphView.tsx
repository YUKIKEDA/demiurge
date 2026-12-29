import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview Genuine React Flow v13 (`@xyflow/react`) + Dagre v3 (`@dagrejs/dagre`) Node Graph View.
 * Realizes Q187, Q214-C (Dagre auto-layout + persistent manual node drag positioning),
 * Q258 (anti-spaghetti upstream/downstream focus path highlighting),
 * Q259 (3-tier Semantic Zoom LOD custom node cards), and Q265/Q338 (unstructured hypothesis modeling & Q166 conflict guard).
 */

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Background,
  Controls,
  Handle,
  MarkerType,
  MiniMap,
  Position,
  ReactFlow,
  useEdgesState,
  useNodesState,
  useViewport,
} from '@xyflow/react';
import type { Connection, Edge, Node, NodeProps } from '@xyflow/react';
import dagre from '@dagrejs/dagre';
import { Alert, Button, Input, Modal, Segmented, Space, Tag } from 'antd';
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons';
import {
  computeNeedSixStage,
  OUTCOME_LABELS,
  SIX_STAGE_META,
  VERIFICATION_LABELS,
} from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { EntityKind, SixStageStatus } from '../domain/types';

interface DemiNodeData extends Record<string, unknown> {
  entityKind: EntityKind | 'hypothesis';
  entityId: string;
  badge: string;
  title: string;
  subtitle: string;
  detailLine: string;
  metricsLine: string;
  six?: SixStageStatus;
  borderTone: string;
  bgTone: string;
  isFocused: boolean;
  conflictWarning?: string | null;
}

/** Custom 3-Tier Semantic Zoom LOD Node Component (Q259 AA). */
const DemiurgeLodNode: React.FC<NodeProps<Node<DemiNodeData>>> = ({ data }) => {
  const { zoom } = useViewport();
  const tier = zoom < 0.75 ? 1 : zoom <= 1.15 ? 2 : 3;

  return (
    <div
      className={`demi-rf-node tier-${tier} ${data.isFocused ? 'is-rf-focused' : ''}`}
      style={{
        borderColor: data.borderTone,
        backgroundColor: data.bgTone,
        opacity: 1,
      }}
    >
      <Handle type="target" position={Position.Left} />
      {tier === 1 ? (
        <div className="demi-rf-t1">
          <strong>{data.entityId}</strong>
          <span>{data.title.slice(0, 14)}</span>
          <span className="demi-rf-mini">{data.metricsLine}</span>
        </div>
      ) : tier === 2 ? (
        <div className="demi-rf-t2">
          <div className="demi-rf-head">
            <span className="demi-rf-id">{data.entityId}</span>
            <span className="demi-rf-badge">{data.badge}</span>
          </div>
          <div className="demi-rf-title">{data.title}</div>
          <div className="demi-rf-sub">{data.metricsLine}</div>
        </div>
      ) : (
        <div className="demi-rf-t3">
          <div className="demi-rf-head">
            <span className="demi-rf-id">{data.entityId}</span>
            <span className="demi-rf-badge">{data.badge}</span>
          </div>
          <div className="demi-rf-title">{data.title}</div>
          <div className="demi-rf-sub">{data.subtitle}</div>
          <div className="demi-rf-detail">{data.detailLine}</div>
          {data.six && (
            <div className="demi-rf-six">
              {(['definition', 'design', 'implementation', 'verification', 'release', 'outcome'] as const).map((k) => (
                <span
                  key={k}
                  style={{
                    backgroundColor: SIX_STAGE_META[data.six![k]].bg,
                    color: SIX_STAGE_META[data.six![k]].fg,
                    padding: '1px 4px',
                    borderRadius: 3,
                    fontSize:'var(--atlas-size)',
                    fontWeight: 700,
                  }}
                >
                  {SIX_STAGE_META[data.six![k]].glyph}
                </span>
              ))}
            </div>
          )}
        </div>
      )}
      {data.conflictWarning && <div className="demi-rf-conflict">! Q166非スコープ衝突</div>}
      <Handle type="source" position={Position.Right} />
    </div>
  );
};

const nodeTypes = { demiLod: DemiurgeLodNode };

function applyDagreLayout(
  rawNodes: Node<DemiNodeData>[],
  rawEdges: Edge[],
  direction: 'LR' | 'TB',
  savedPositions: Record<string, { x: number; y: number }>
): Node<DemiNodeData>[] {
  const g = new dagre.graphlib.Graph();
  g.setDefaultEdgeLabel(() => ({}));
  g.setGraph({
    rankdir: direction,
    nodesep: direction === 'LR' ? 26 : 36,
    ranksep: direction === 'LR' ? 95 : 80,
  });

  for (const n of rawNodes) {
    g.setNode(n.id, { width: 220, height: 92 });
  }
  for (const e of rawEdges) {
    g.setEdge(e.source, e.target);
  }
  dagre.layout(g);

  return rawNodes.map((n) => {
    const manual = savedPositions[n.id];
    if (manual) {
      return { ...n, position: manual };
    }
    const pos = g.node(n.id);
    return {
      ...n,
      position: {
        x: (pos?.x ?? 0) - 110,
        y: (pos?.y ?? 0) - 46,
      },
    };
  });
}

export const ReactFlowGraphView: React.FC<{modules?:boolean}> = ({modules}) => {
  const store = useDemiurge();
  const [direction, setDirection] = useState<'LR' | 'TB'>('LR');
  const [graphScopeGoal, setGraphScopeGoal] = useState<string>('FOCUSED');
  const [customEdges, setCustomEdges] = useState<Edge[]>([]);

  const [hypModalOpen, setHypModalOpen] = useState(false);
  const [hypTitle, setHypTitle] = useState('');
  const [hypNote, setHypNote] = useState('');
  const [lastCreatedConflict, setLastCreatedConflict] = useState<string | null>(null);

  // Determine focused goal so graph stays crisp and readable while allowing full-product expansion
  const activeGoalId = useMemo(() => {
    if (graphScopeGoal !== 'FOCUSED') return graphScopeGoal;
    if (store.selectedKind === 'goal') return store.selectedId||'G4';
    if (store.selectedKind === 'need') {
      return store.needs.find((n) => n.id === store.selectedId)?.goalId ?? 'G4';
    }
    if (store.selectedKind === 'spec') {
      return store.activeSpecs.find((s) => s.id === store.selectedId)?.goalId ?? 'G4';
    }
    return 'G4';
  }, [graphScopeGoal, store.activeSpecs, store.needs, store.selectedId, store.selectedKind]);

  const { computedNodes, computedEdges } = useMemo(() => {
    const isDark = store.themeMode === 'dark';
    const baseBg = isDark ? '#1e293b' : '#ffffff';

    const targetGoals =
      activeGoalId === 'ALL' ? store.goals : store.goals.filter((g) => g.id === activeGoalId);
    const goalIdSet = new Set(targetGoals.map((g) => g.id));
    const targetNeeds = store.needs.filter((n) => goalIdSet.has(n.goalId));
    const needIdSet = new Set(targetNeeds.map((n) => n.id));
    const targetSpecs = store.activeSpecs
      .filter((s) => !s.isSimulated && needIdSet.has(s.needId))
      .slice(0, activeGoalId === 'ALL' ? 32 : 24);

    // Highlighted upstream/downstream set for Q258 anti-spaghetti focus
    const focusSet = new Set<string>([store.selectedId]);
    if (store.selectedKind === 'spec') {
      const sp = store.activeSpecs.find((s) => s.id === store.selectedId);
      if (sp) {
        focusSet.add(sp.needId);
        focusSet.add(sp.goalId);
        sp.relatedDecisionIds.slice(0, 2).forEach((q) => focusSet.add(q));
      }
    } else if (store.selectedKind === 'need') {
      const nd = store.needs.find((n) => n.id === store.selectedId);
      if (nd) {
        focusSet.add(nd.goalId);
        nd.specIds.forEach((sid) => focusSet.add(sid));
      }
    } else if (store.selectedKind === 'goal') {
      targetNeeds.filter((n) => n.goalId === store.selectedId).forEach((n) => {
        focusSet.add(n.id);
        n.specIds.forEach((sid) => focusSet.add(sid));
      });
    }

    const rawNodes: Node<DemiNodeData>[] = [];
    const rawEdges: Edge[] = [];

    for (const g of targetGoals) {
      const gSpecs = store.activeSpecs.filter((s) => !s.isSimulated && s.goalId === g.id);
      const passed = gSpecs.filter((s) => s.verification === 'passed').length;
      rawNodes.push({
        id: g.id,
        type: 'demiLod',
        position: { x: 0, y: 0 },
        data: {
          entityKind: 'goal',
          entityId: g.id,
          badge: 'ゴール',
          title: g.title,
          subtitle: g.outcomeQuestion,
          detailLine: `配下要望 ${g.needIds.length}件`,
          metricsLine: `適合 ${passed}/${gSpecs.length}`,
          borderTone: '#2563eb',
          bgTone: baseBg,
          isFocused: focusSet.size <= 1 || focusSet.has(g.id),
        },
      });
    }

    for (const nd of targetNeeds) {
      const nSpecs = store.activeSpecs.filter((s) => !s.isSimulated && s.needId === nd.id);
      const six = computeNeedSixStage(nSpecs);
      rawNodes.push({
        id: nd.id,
        type: 'demiLod',
        position: { x: 0, y: 0 },
        data: {
          entityKind: 'need',
          entityId: nd.id,
          badge: `要望 (${nd.stakeholder})`,
          title: nd.name,
          subtitle: nd.pain,
          detailLine: `成功基準: ${nd.successCriterion.slice(0, 40)}`,
          metricsLine: `仕様 ${nSpecs.length}件 / ${nd.basisRef}`,
          six,
          borderTone: '#0284c7',
          bgTone: baseBg,
          isFocused: focusSet.size <= 1 || focusSet.has(nd.id),
        },
      });
      const isEdgeActive = focusSet.has(nd.goalId) && focusSet.has(nd.id);
      rawEdges.push({
        id: `e-${nd.goalId}-${nd.id}`,
        source: nd.goalId,
        target: nd.id,
        markerEnd: { type: MarkerType.ArrowClosed },
        style: {
          stroke: isEdgeActive ? '#2563eb' : '#94a3b8',
          strokeWidth: isEdgeActive ? 2.4 : 1.1,
          opacity: isEdgeActive ? 1 : 0.35,
        },
      });
    }

    for (const sp of targetSpecs) {
      const vm = VERIFICATION_LABELS[sp.verification];
      const om = OUTCOME_LABELS[sp.outcome];
      const tone =
        sp.verification === 'failed'
          ? '#dc2626'
          : sp.outcome === 'shortfall'
            ? '#d97706'
            : '#16a34a';
      rawNodes.push({
        id: sp.id,
        type: 'demiLod',
        position: { x: 0, y: 0 },
        data: {
          entityKind: 'spec',
          entityId: `${sp.id}@${sp.revision}`,
          badge: `${vm.symbol} ${vm.label}`,
          title: sp.title,
          subtitle: `${sp.userAction} → ${sp.systemBehavior.slice(0, 44)}`,
          detailLine: `実装: ${sp.implSymbol}`,
          metricsLine: `${om.symbol} ${om.label}`,
          borderTone: tone,
          bgTone: baseBg,
          isFocused: focusSet.size <= 1 || focusSet.has(sp.id),
        },
      });
      const isEdgeActive = focusSet.has(sp.needId) && focusSet.has(sp.id);
      rawEdges.push({
        id: `e-${sp.needId}-${sp.id}`,
        source: sp.needId,
        target: sp.id,
        markerEnd: { type: MarkerType.ArrowClosed },
        style: {
          stroke: isEdgeActive ? tone : '#94a3b8',
          strokeWidth: isEdgeActive ? 2.4 : 1.1,
          opacity: isEdgeActive ? 1 : 0.35,
        },
      });
    }

    // Unstructured Hypothesis / Problem Nodes (Q265)
    for (const hyp of store.hypotheses) {
      rawNodes.push({
        id: hyp.id,
        type: 'demiLod',
        position: hyp.position,
        data: {
          entityKind: 'hypothesis',
          entityId: hyp.id,
          badge: '仮説・未整理課題 (Q265)',
          title: hyp.title,
          subtitle: hyp.rawNote,
          detailLine: `照合判断: ${hyp.matchedDecisionIds.join(', ')}`,
          metricsLine: `候補接続: ${hyp.matchedNeedIds.join(', ')}`,
          borderTone: hyp.nonScopeConflict ? '#dc2626' : '#7c3aed',
          bgTone: isDark ? '#2e1065' : '#f5f3ff',
          isFocused: true,
          conflictWarning: hyp.nonScopeConflict,
        },
      });
      for (const nid of hyp.matchedNeedIds) {
        if (needIdSet.has(nid)) {
          rawEdges.push({
            id: `e-${hyp.id}-${nid}`,
            source: hyp.id,
            target: nid,
            animated: true,
            label: 'AI照合候補',
            style: { stroke: hyp.nonScopeConflict ? '#dc2626' : '#7c3aed', strokeDasharray: '5 3', strokeWidth: 2 },
          });
        }
      }
    }

    if(modules){
      for(const sp of targetSpecs){
        if(!sp.designModule)continue
        const moduleKey='module-'+sp.designModule
        if(!rawNodes.some(n=>n.id===moduleKey)){
          const base=rawNodes.find(n=>n.id===sp.id)!
          rawNodes.push({...base,id:moduleKey,data:{...base.data,badge:'実装参照',title:sp.designModule.split('/').pop()||sp.designModule,subtitle:sp.designModule,detailLine:sp.implSymbol,metricsLine:'実装参照',borderTone:'#128070'}})
        }
        rawEdges.push({id:sp.id+'-impl',source:sp.id,target:moduleKey,label:'実装参照',style:{stroke:'#128070'}})
      }
    }
    const laidOut = applyDagreLayout(rawNodes, rawEdges, direction, store.nodePositions);
    return {
      computedNodes: laidOut,
      computedEdges: [...rawEdges, ...customEdges],
    };
  }, [
    modules,activeGoalId,
    customEdges,
    direction,
    store.activeSpecs,
    store.goals,
    store.hypotheses,
    store.needs,
    store.nodePositions,
    store.selectedId,
    store.selectedKind,
    store.themeMode,
  ]);

  const [nodes, setNodes, onNodesChange] = useNodesState(computedNodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState(computedEdges);

  useEffect(() => {
    setNodes(computedNodes);
  }, [computedNodes, setNodes]);

  useEffect(() => {
    setEdges(computedEdges);
  }, [computedEdges, setEdges]);

  const onConnect = useCallback((connection: Connection) => {
    if (!connection.source || !connection.target) return;
    setCustomEdges((prev) => [
      ...prev,
      {
        id: `manual-${connection.source}-${connection.target}-${Date.now()}`,
        source: connection.source!,
        target: connection.target!,
        label: '手動関連候補',
        animated: true,
        style: { stroke: '#0284c7', strokeWidth: 2 },
      },
    ]);
  }, []);

  return (
    <div className="demi-rf-root" aria-label="React Flow ハイブリッド・ノードグラフ">
      <div className="demi-rf-toolbar">
        <Space wrap size={8}>
          <Tag color="purple">{modules?'コンポーネントと仕様の接続（例）':'提案・仮説と既存要望の照合'}</Tag>

          <LabeledSelect ariaLabel="項目を選択"
            size="small"
            value={graphScopeGoal}
            onChange={(v) => setGraphScopeGoal(v)}
            style={{ width: 205 }}
            aria-label="ノードグラフ表示範囲"
            options={[
              { value: 'FOCUSED', label: `選択中ゴール周辺 (${activeGoalId})` },
              { value: 'ALL', label: '全6ゴール横断マップ' },
              ...store.goals.map((g) => ({ value: g.id, label: `${g.id}: ${g.title.slice(0, 11)}…` })),
            ]}
          />

          <Segmented
            size="small"
            value={direction}
            onChange={(v) => setDirection(v as 'LR' | 'TB')}
            options={[
              { label: '左→右 (目的→仕様 Q257-A)', value: 'LR' },
              { label: '上→下 (抽象→具体 Q257-B)', value: 'TB' },
            ]}
          />

          <Button size="small" type="primary" icon={<PlusOutlined />} onClick={() => setHypModalOpen(true)}>
            未整理の課題・仮説ノード追加 (Q265)
          </Button>

          <Button
            size="small"
            icon={<ReloadOutlined />}
            disabled={Object.keys(store.nodePositions).length === 0}
            onClick={store.resetNodePositions}
          >
            手動配置を自動整列に戻す
          </Button>
        </Space>

        <span className="demi-rf-hint">
          マウスホイールで倍率を変えるとノード粒度が3段階（領域集約 / 構造一覧 / 詳細6段階カード）に変化します
        </span>
      </div>

      {lastCreatedConflict && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setLastCreatedConflict(null)}
          message={lastCreatedConflict}
          action={
            <Button
              size="small"
              danger
              onClick={() => {
                store.selectEntity('decision', 'Q166');
                store.openSitemapPage('discussion_decision', 'grilling_workspace');
              }}
            >
              Q166 の却下経緯を確認
            </Button>
          }
        />
      )}

      <div className="demi-rf-canvas">
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          onConnect={onConnect}
          onNodeClick={(_e, node) => {
            const rawId = node.id.startsWith('module-')?node.data.entityId.split('@')[0]:node.id;
            const kind = node.data.entityKind;
            if (kind === 'goal' || kind === 'need' || kind === 'spec') {
              store.selectEntity(kind, rawId);
            }
          }}
          onNodeDragStop={(_e, node) => {
            store.saveNodePosition(node.id, node.position);
          }}
          fitView
          minZoom={0.45}
          maxZoom={1.75}
        >
          <Background gap={18} size={1} />
          <MiniMap pannable zoomable />
          <Controls />
        </ReactFlow>
      </div>

      <Modal
        open={hypModalOpen}
        onCancel={() => setHypModalOpen(false)}
        title="未整理の課題・仮説からノードを作成し既存情報と自動照合 (Q265 / Q338)"
        onOk={() => {
          if (!hypTitle.trim()) return;
          const created = store.addHypothesisNode(hypTitle, hypNote);
          setLastCreatedConflict(created.nonScopeConflict);
          if (created.matchedGoalId) {
            setGraphScopeGoal(created.matchedGoalId);
          }
          setHypTitle('');
          setHypNote('');
          setHypModalOpen(false);
        }}
        okText="仮説ノードを追加して既存要望・判断と照合"
        cancelText="キャンセル"
      >
        <Space direction="vertical" style={{ width: '100%' }} size={8}>
          <p style={{ margin: 0, fontSize:'var(--atlas-size)' }}>
            正式な分類先が決まっていなくても仮説ノードとして配置でき、関連するゴール・要望・過去の判断（Q166非スコープ衝突を含む）を自動検出します。
          </p>
          <Input
            placeholder="仮説・課題のタイトル (例: コードエディタ内蔵IDE化 / 引き継ぎ時の未検証警告)..."
            aria-label="仮説タイトル"
            value={hypTitle}
            onChange={(e) => setHypTitle(e.target.value)}
          />
          <Input.TextArea
            rows={3}
            placeholder="背景メモ・解決したい痛み..."
            aria-label="仮説メモ"
            value={hypNote}
            onChange={(e) => setHypNote(e.target.value)}
          />
        </Space>
      </Modal>
    </div>
  );
};
