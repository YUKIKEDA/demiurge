import { hasBasis } from '../domain/basis';
/**
 * @fileoverview Multi-Entity Cross-Type Tree Explorer (`Q178` 5 UX levels, `Q212` multi-axis trees, `Q263` layer checkboxes)
 * and Direct/Indirect Path Traceability Matrix (`Q264` with full path chain inspector).
 */

import React, { useMemo, useState } from 'react';
import { Alert, Card, Checkbox, Segmented, Space, Tag, Tooltip, Tree } from 'antd';
import type { TreeDataNode } from 'antd';
import { OUTCOME_LABELS, VERIFICATION_LABELS } from '../domain/invariants';
import { useDemiurge } from '../domain/store';

type TreeLayerKey = 'goal' | 'need' | 'ux_story' | 'capability' | 'spec' | 'design' | 'verification';

export const CrossEntityTreeView: React.FC<{ page?: string }> = ({ page }) => {
  const store = useDemiurge();
  const [treeAxis, setTreeAxis] = useState<
    'value_cross' | 'ux_five_levels' | 'stakeholder' | 'capability_fr'
  >(
    page === 'stakeholders_roles'
      ? 'stakeholder'
      : page === 'capabilities_fr'
        ? 'capability_fr'
        : page === 'ux_five_levels'
          ? 'ux_five_levels'
          : 'value_cross',
  );
  const [enabledLayers, setEnabledLayers] = useState<TreeLayerKey[]>([
    'goal',
    'need',
    'spec',
    'verification',
  ]);

  const realSpecs = useMemo(() => store.filteredSpecs.filter((s) => !s.isSimulated), [store.filteredSpecs]);

  const treeData: TreeDataNode[] = useMemo(() => {
    if (treeAxis === 'ux_five_levels') {
      // Q178 5-Level UX Hierarchy: Lv.1 Journey -> Lv.2 UseCase(Need) -> Lv.3 Story -> Lv.4 Flow Step -> Lv.5 Behavior & AC
      return store.journey.map((st) => {
        const stSpecs = realSpecs.filter((sp) => st.specIds.includes(sp.id));
        const stNeeds = Array.from(new Set(stSpecs.map((s) => s.needId)))
          .map((nid) => store.needs.find((n) => n.id === nid))
          .filter(Boolean);
        return {
          key: `j:${st.index}`,
          title: `[Lv.1 ジャーニー工程 ${st.index}] ${st.name} — ${st.scenario}`,
          children: stNeeds.map((nd) => ({
            key: `need:${nd!.id}:${st.index}`,
            title: `[Lv.2 ユースケース] ${nd!.id} ${nd!.name}`,
            children: [
              {
                key: `story:${nd!.id}:${st.index}`,
                title: `[Lv.3 ストーリー] ${nd!.stakeholder}として、「${nd!.pain}」を解決し「${nd!.successCriterion}」を達成したい`,
                children: stSpecs
                  .filter((sp) => sp.needId === nd!.id)
                  .map((sp) => ({
                    key: `spec:${sp.id}`,
                    title: `[Lv.4 フロー手順 ${sp.stepIndex}] ${sp.id}@${sp.revision} ${sp.title} (${sp.userAction})`,
                    children: [
                      {
                        key: `ac:${sp.id}`,
                        isLeaf: true,
                        title: `[Lv.5 振る舞い・AC] ${VERIFICATION_LABELS[sp.verification].symbol} ${sp.systemBehavior} ／ 確認: ${sp.acceptanceTest}`,
                      },
                    ],
                  })),
              },
            ],
          })),
        };
      });
    }

    if (treeAxis === 'stakeholder') {
      // Q212 User-Role Tree
      const roles = Array.from(new Set(store.needs.map((n) => n.stakeholder)));
      return roles.map((role) => {
        const rNeeds = store.needs.filter((n) => n.stakeholder === role);
        return {
          key: `role:${role}`,
          title: `利用者: ${role} (${rNeeds.length}要望)`,
          children: rNeeds.map((nd) => ({
            key: `need:${nd.id}`,
            title: `${nd.id} ${nd.name} — 課題: ${nd.pain}`,
            children: realSpecs
              .filter((sp) => sp.needId === nd.id)
              .map((sp) => ({
                key: `spec:${sp.id}`,
                isLeaf: true,
                title: `${VERIFICATION_LABELS[sp.verification].symbol} ${sp.id} ${sp.title} (${OUTCOME_LABELS[sp.outcome].label})`,
              })),
          })),
        };
      });
    }

    if (treeAxis === 'capability_fr') {
      return store.capabilities.map((cap) => {
        const cSpecs = realSpecs.filter((sp) => hasBasis(sp.basisRef, cap.id));
        return {
          key: `cap:${cap.id}`,
          title: `${cap.id}: ${cap.title} (${cSpecs.length}仕様)`,
          children: cSpecs.map((sp) => ({
            key: `spec:${sp.id}:${cap.id}`,
            isLeaf: true,
            title: `${VERIFICATION_LABELS[sp.verification].symbol} ${sp.id} ${sp.title} ／ ${sp.userAction}（${sp.needId}）`,
          })),
        };
      });
    }

    // Q263 Multi-entity cross-type dynamic layer tree
    const buildSpecLeaf = (sp: (typeof realSpecs)[number]): TreeDataNode => {
      const subChildren: TreeDataNode[] = [];
      if (enabledLayers.includes('design')) {
        subChildren.push({
          key: `dsn:${sp.id}`,
          isLeaf: true,
          title: `[設計・実装] ${sp.designModule} :: ${sp.implSymbol}`,
        });
      }
      if (enabledLayers.includes('verification')) {
        subChildren.push({
          key: `ver:${sp.id}`,
          isLeaf: true,
          title: `[受入条件・検証] ${VERIFICATION_LABELS[sp.verification].symbol} ${VERIFICATION_LABELS[sp.verification].label} ／ ${OUTCOME_LABELS[sp.outcome].label} — ${sp.acceptanceTest}`,
        });
      }
      return {
        key: `spec:${sp.id}`,
        isLeaf: subChildren.length === 0,
        title: `[仕様] ${VERIFICATION_LABELS[sp.verification].symbol} ${sp.id}@${sp.revision} ${sp.userAction}`,
        children: subChildren,
      };
    };

    return store.goals.map((g) => {
      const gSpecs = realSpecs.filter((s) => s.goalId === g.id);
      const passed = gSpecs.filter((s) => s.verification === 'passed').length;
      const gNeeds = store.needs.filter((n) => n.goalId === g.id);

      const needNodes: TreeDataNode[] = gNeeds.map((nd) => {
        const nSpecs = gSpecs.filter((s) => s.needId === nd.id);
        const specNodes = enabledLayers.includes('spec') ? nSpecs.map(buildSpecLeaf) : [];
        return {
          key: `need:${nd.id}`,
          title: `[提供価値・要望] ${nd.id} ${nd.name} (適合 ${nSpecs.filter((x) => x.verification === 'passed').length}/${nSpecs.length})`,
          children: enabledLayers.includes('ux_story')
            ? [
                {
                  key: `uxs:${nd.id}`,
                  title: `[体験ストーリー] ${nd.stakeholder}: ${nd.pain}`,
                  children: specNodes,
                },
              ]
            : specNodes,
        };
      });

      return {
        key: `goal:${g.id}`,
        title: `[ゴール] ${g.id} ${g.title} — 適合 ${passed}/${gSpecs.length}`,
        children: enabledLayers.includes('need') ? needNodes : gSpecs.map(buildSpecLeaf),
      };
    });
  }, [enabledLayers, realSpecs, store.capabilities, store.goals, store.journey, store.needs, treeAxis]);

  return (
    <div className="demi-tree-view-root" aria-label="多対象横断ツリービュー (Q178 / Q263)">
      <div className="demi-tree-toolbar">
        <Space wrap size={10}>
          <Segmented
            size="small"
            value={treeAxis}
            onChange={(v) => setTreeAxis(v as typeof treeAxis)}
            options={[
              { label: 'ゴールからたどる', value: 'value_cross' },
              { label: '体験を5段階でたどる', value: 'ux_five_levels' },
              { label: '利用者別', value: 'stakeholder' },
              { label: '機能・非機能体系別', value: 'capability_fr' },
            ]}
          />

          {treeAxis === 'value_cross' && (
            <Checkbox.Group
              value={enabledLayers}
              onChange={(vals) => setEnabledLayers(vals as TreeLayerKey[])}
              options={[
                { label: '提供価値・要望', value: 'need' },
                { label: '体験ストーリー', value: 'ux_story' },
                { label: '仕様', value: 'spec' },
                { label: '設計・実装', value: 'design' },
                { label: '受入条件・検証', value: 'verification' },
              ]}
            />
          )}
        </Space>
      </div>

      <div className="demi-tree-body" tabIndex={0}>
        <p>
          {treeAxis === 'ux_five_levels'
            ? '工程を開いて、利用場面・ストーリー・操作・受入条件の順にたどります。'
            : treeAxis === 'capability_fr'
              ? '同じ仕様が複数の要件に関係する場合、要件ごとに表示します。'
              : treeAxis === 'value_cross'
                ? 'ゴールから関連する要望と仕様をたどります。適合数は表示中の仕様数に対する件数です。'
                : '利用者別に困りごとと関連仕様を確認します。'}
        </p>
        <Tree
          key={treeAxis}
          showLine
          titleRender={(node) => {
            const raw = String(node.title);
            const parts = raw.match(/^\[([^\]]+)\] (.*)$/s);
            return parts ? (
              <>
                <span className="branch-kind">{parts[1]}</span>
                {parts[2]}
              </>
            ) : (
              raw
            );
          }}
          defaultExpandAll={treeAxis === 'stakeholder'}
          defaultExpandedKeys={['goal:G1', 'need:N01', 'spec:SP-01a', 'j:1', 'cap:FR-01']}
          treeData={treeData}
          onSelect={(keys) => {
            const raw = String(keys[0] ?? '');
            const [prefix, id] = raw.split(':');
            if (prefix === 'cap') store.selectEntity('capability', id);
            else if (prefix === 'goal' || prefix === 'need' || prefix === 'spec') {
              store.selectEntity(prefix, id);
            } else if (prefix === 'ac' || prefix === 'ver' || prefix === 'dsn') {
              store.selectEntity('spec', id);
            }
          }}
        />
      </div>
    </div>
  );
};

export const TraceMatrixView: React.FC<{ constraints: boolean }> = ({ constraints }) => {
  const store = useDemiurge();
  const [matrixMode, setMatrixMode] = useState<'fr_vs_need' | 'constraint_vs_need' | 'decision_vs_need'>(
    constraints ? 'constraint_vs_need' : 'fr_vs_need',
  );
  const [inspectedCell, setInspectedCell] = useState<{
    rowTitle: string;
    colTitle: string;
    relKind: string;
    pathChain: string[];
    outcomeNote: string;
  } | null>(null);

  const realSpecs = useMemo(() => store.filteredSpecs.filter((s) => !s.isSimulated), [store.filteredSpecs]);

  const { rows, cols, getCell } = useMemo(() => {
    const colNeeds = store.needs.filter((n) => realSpecs.some((x) => x.needId === n.id));

    if (matrixMode === 'constraint_vs_need') {
      return {
        rows: store.constraints.map((c) => ({ id: c.id, label: `${c.id}: ${c.title}` })),
        cols: colNeeds.map((n) => ({ id: n.id, label: n.id, full: `${n.id} ${n.name}` })),
        getCell: (cId: string, nId: string) => {
          const c = store.constraints.find((x) => x.id === cId)!;
          const nSpecs = realSpecs.filter((s) => s.needId === nId);
          if (c.needIds.includes(nId)) {
            return {
              glyph: '●',
              tone: 'direct',
              relKind: c.ruleText,
              pathChain: [c.id, nId],
              outcomeNote: nSpecs
                .map(
                  (x) =>
                    x.id +
                    ' ' +
                    x.userAction +
                    '（' +
                    VERIFICATION_LABELS[x.verification].label +
                    ' ／ ' +
                    OUTCOME_LABELS[x.outcome].label +
                    '）',
                )
                .join('、'),
            };
          }
          // Check indirect via shared Q decision
          const decNums = new Set(c.decisionNums.map((num) => `Q${num}`));
          const indirectSpecs = nSpecs.filter((s) => s.relatedDecisionIds.some((q) => decNums.has(q)));
          if (indirectSpecs.length > 0) {
            return {
              glyph: '◎',
              tone: 'indirect',
              relKind: '意思決定(Q)経由の間接関係',
              pathChain: [
                c.id,
                indirectSpecs[0].relatedDecisionIds.find((q) => decNums.has(q))!,
                indirectSpecs[0].id,
                nId,
              ],
              outcomeNote: '共通の判断根拠を経由して間接的に関連',
            };
          }
          return null;
        },
      };
    }

    if (matrixMode === 'decision_vs_need') {
      const keyDecs = store.decisions.filter((d) =>
        [16, 43, 55, 166, 201, 211, 236, 251, 281, 291, 300, 313, 321, 365, 378].includes(d.num),
      );
      return {
        rows: keyDecs.map((d) => ({ id: d.id, label: `${d.id}: ${d.topic}` })),
        cols: colNeeds.map((n) => ({ id: n.id, label: n.id, full: `${n.id} ${n.name}` })),
        getCell: (qId: string, nId: string) => {
          const dec = store.decisions.find((d) => d.id === qId)!;
          const nSpecs = realSpecs.filter((s) => s.needId === nId);
          const directHit = nSpecs.find((s) => dec.directRefs.includes(s.id));
          if (directHit) {
            return {
              glyph: '●',
              tone: 'direct',
              relKind: '製品定義の直接参照 (確認済)',
              pathChain: [dec.id, directHit.id, nId, directHit.goalId],
              outcomeNote: `${directHit.id} の成果状態: ${OUTCOME_LABELS[directHit.outcome].label}`,
            };
          }
          const candHit =
            nSpecs.find((s) => dec.candidateRefs.includes(s.id)) || dec.relatedNeeds.includes(nId);
          if (candHit) {
            return {
              glyph: '◇',
              tone: 'candidate',
              relKind: 'AI推定・関連候補 (正式承認前)',
              pathChain: [dec.id, '(候補照合)', nId],
              outcomeNote: 'Q166以降の候補対応（未確認をゼロにせず推定として区別 Q262/Q264）',
            };
          }
          return null;
        },
      };
    }

    // Default: FR/NFR Capability vs Need (N01-N28)
    return {
      rows: store.capabilities.map((cap) => ({ id: cap.id, label: `${cap.id}: ${cap.title}` })),
      cols: colNeeds.map((n) => ({ id: n.id, label: n.id, full: `${n.id} ${n.name}` })),
      getCell: (capId: string, nId: string) => {
        const nSpecs = realSpecs.filter((s) => s.needId === nId && hasBasis(s.basisRef, capId));
        if (nSpecs.length > 0) {
          const anyFail = nSpecs.some((s) => s.verification === 'failed');
          const anyShortfall = nSpecs.some((s) => s.outcome === 'shortfall');
          return {
            glyph: anyFail ? '×' : '●',
            tone: anyFail ? 'fail' : 'direct',
            relKind: `直接実現 (${nSpecs.length}仕様)`,
            pathChain: [
              nSpecs[0].goalId,
              nId,
              capId,
              ...nSpecs.map((s) => `${s.id} [${VERIFICATION_LABELS[s.verification].symbol}]`),
            ],
            outcomeNote: anyShortfall
              ? '仕様との経路は接続済だが利用者成果は未達（Q264: 経路到達≠成果達成）'
              : '経路と検証条件を確認可能',
          };
        }
        return null;
      },
    };
  }, [matrixMode, realSpecs, store.capabilities, store.constraints, store.decisions, store.needs]);

  return (
    <div className="demi-matrix-root" aria-label="直接・間接経路マトリクス (Q264)">
      {constraints && (
        <details open style={{ padding: 10, maxHeight: '32%', overflow: 'auto', flexShrink: 0 }}>
          <summary>複数の要望に共通するルールと適用先</summary>
          {store.constraints.map((c) => (
            <details key={c.id}>
              <summary>
                {c.id}　{c.title}（{c.needIds.length}要望）
              </summary>
              {c.ruleText}
              <p>
                {c.needIds.map((n) => (
                  <button className="record-link" key={n} onClick={() => store.selectEntity('need', n)}>
                    {n} {store.needs.find((x) => x.id === n)?.name}
                  </button>
                ))}
              </p>
            </details>
          ))}
        </details>
      )}
      <div className="demi-tree-toolbar">
        <Space wrap size={10}>
          <Segmented
            size="small"
            value={matrixMode}
            onChange={(v) => {
              setInspectedCell(null);
              setMatrixMode(v as typeof matrixMode);
            }}
            options={[
              { label: '機能要件 (FR/NFR) × 要望', value: 'fr_vs_need' },
              { label: '横断制約 (C01〜06) × 要望', value: 'constraint_vs_need' },
              { label: '主要意思決定 (Q) × 要望', value: 'decision_vs_need' },
            ]}
          />
          <Tag color="blue">● 直接関係 (確認済)</Tag>
          <Tag color="cyan">◎ 間接経路 (クリックで経路展開)</Tag>
          <Tag color="purple">◇ 推定・関連候補 (未確認)</Tag>
          <Tag color="error">× 不適合仕様を含む経路</Tag>
        </Space>
      </div>

      {inspectedCell && (
        <Alert
          type="info"
          showIcon
          closable
          onClose={() => setInspectedCell(null)}
          style={{ margin: '0 10px 8px' }}
          message={`${inspectedCell.rowTitle} × ${inspectedCell.colTitle} — ${inspectedCell.relKind}`}
          description={
            <div>
              <div>
                <strong>関連経路　</strong> {inspectedCell.pathChain.join(' → ')}
              </div>
              <div>
                <strong>関連情報　</strong> {inspectedCell.outcomeNote}
              </div>
            </div>
          }
        />
      )}

      <div className="demi-matrix-scroll" tabIndex={0}>
        <table className="demi-matrix-table">
          <thead>
            <tr>
              <th className="demi-matrix-corner">行 ＼ 要望（{cols.length}件）</th>
              {cols.map((c) => (
                <th key={c.id} title={c.full}>
                  <button
                    type="button"
                    className="demi-matrix-colbtn"
                    onClick={() => store.selectEntity('need', c.id)}
                  >
                    {c.id}
                    <br />
                    {store.needs.find((n) => n.id === c.id)?.name}
                  </button>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.id}>
                <td className="demi-matrix-rowhead">{r.label}</td>
                {cols.map((c) => {
                  const cell = getCell(r.id, c.id);
                  if (!cell) {
                    return (
                      <td key={c.id} className="demi-matrix-empty">
                        －
                      </td>
                    );
                  }
                  return (
                    <td key={c.id} className={`demi-matrix-cell tone-${cell.tone}`}>
                      <Tooltip title={`${cell.relKind}: ${cell.pathChain.join(' → ')}`}>
                        <button
                          type="button"
                          className="demi-matrix-hit"
                          aria-label={r.label + ' ／ ' + c.full + ' ／ ' + cell.relKind}
                          aria-pressed={
                            inspectedCell?.rowTitle === r.label && inspectedCell.colTitle === c.full
                          }
                          onClick={() => {
                            store.selectEntity('need', c.id, false);
                            setInspectedCell({
                              rowTitle: r.label,
                              colTitle: c.full,
                              relKind: cell.relKind,
                              pathChain: cell.pathChain,
                              outcomeNote: cell.outcomeNote,
                            });
                          }}
                        >
                          {cell.glyph}
                        </button>
                      </Tooltip>
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
};

import { Model } from './Models';
export const SystemDataOwnershipCard: React.FC = () => (
  <div className="demi-doc-scroll" style={{ padding: 12 }}>
    <Model data />
    <Card size="small" title="情報の種類ごとの正本分担アーキテクチャ (Q72-C / Q121 / Q122)">
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 12 }}>
        <Card size="small" title="1. Demiurge (SQLite SSOT)">
          目的・期待成果（G1〜G6）、要望（N01〜N28）、外部仕様（SP-01a〜SP-28c）、意思決定（Q1〜Q389）、変更提案と承認記録、条件別検証記録・ベースラインを正本保持。ポータブルJSON/Markdown出力に対応（Q87）。
        </Card>
        <Card size="small" title="2. Git リポジトリ">
          ソースコード、自動テストコード、OpenAPI契約、DBマイグレーションを正本保持。余分な二重仕様ドキュメントを人間が手管理しない（Q23/Q72）。
        </Card>
        <Card size="small" title="3. CI / Runner / 外部Coding Agent">
          テスト実行ログ、ビルド結果、配備記録を生成し Demiurge API / MCP 経由で証跡登録。本格的なコード編集は
          Visual Studio / Claude Code / Codex に委任（Q166）。
        </Card>
      </div>
    </Card>
  </div>
);
