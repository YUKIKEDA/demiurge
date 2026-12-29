import { SystemDiagram } from './SystemDiagram';
import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview Synchronized Experience Flow & 4-Diagram View faithful to Q215, Q266, Q267, and Q378 AAs:
 *  1. 体験価値7レーン重ね合わせフロー表 (Q266 AA: 目的 / 操作 / システム応答 / 提供価値 / 関連機能 / 課題 / 検証状況)
 *  2. 仮想ステップ体験プレイヤー (Q267 AA: Step k/N walkthrough with persona, displayed info, actions, exceptions)
 *  3. ユーザージャーニー8工程図 (journey.txt / Q378)
 *  4. 条件判定分岐フローチャート (Q378)
 *  5. アクター間分岐シーケンス図 (Q215 / Q378)
 *  6. システム構成・アーキテクチャ図 (Q378)
 */

import React, { useMemo, useState } from 'react';
import { Button, Card, Segmented, Space, Steps, Tag } from 'antd';
import { StepBackwardOutlined, StepForwardOutlined } from '@ant-design/icons';
import { DESIGN_LINK_LABELS, OUTCOME_LABELS, VERIFICATION_LABELS } from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { SitemapPageId } from '../domain/types';

export const ExperienceFlowDiagramsView: React.FC<{ forcedMode?: SitemapPageId }> = ({ forcedMode }) => {
  const store = useDemiurge();

  const initialSubMode =
    forcedMode === 'ux_step_player'
      ? 'step_player'
      : forcedMode === 'journey_eight'
        ? 'journey'
        : forcedMode === 'system_architecture'
          ? 'architecture'
          : 'seven_lanes';

  const modeKey = forcedMode ?? 'flow';
  type DiagramMode = 'seven_lanes' | 'step_player' | 'flowchart' | 'sequence' | 'journey' | 'architecture';
  const [subMode, setSubMode] = useState<DiagramMode>(
    () => (store.diagramChoices.get(modeKey) as DiagramMode) ?? initialSubMode,
  );

  // Resolve active Need from current selection
  const activeNeed = useMemo(() => {
    if (store.selectedKind === 'need') {
      return store.needs.find((n) => n.id === store.selectedId) ?? store.needs[14];
    }
    if (store.selectedKind === 'spec') {
      const sp = store.activeSpecs.find((s) => s.id === store.selectedId);
      if (sp) return store.needs.find((n) => n.id === sp.needId) ?? store.needs[14];
    }
    return store.needs.find((n) => n.id === 'N15') ?? store.needs[0];
  }, [store.activeSpecs, store.needs, store.selectedId, store.selectedKind]);

  const needSpecs = useMemo(
    () =>
      store.activeSpecs
        .filter((s) => !s.isSimulated && s.needId === activeNeed.id)
        .sort((a, b) => a.stepIndex - b.stepIndex),
    [activeNeed.id, store.activeSpecs],
  );

  const [playerIdx, setPlayerIdx] = useState(0);
  const clampedIdx = Math.min(playerIdx, Math.max(0, needSpecs.length - 1));
  const currentStepSpec = needSpecs[clampedIdx] ?? needSpecs[0];

  const parentGoal = useMemo(
    () => store.goals.find((g) => g.id === activeNeed.goalId),
    [activeNeed.goalId, store.goals],
  );

  const architectureBoxes = [
    {
      layer: '利用者・外部エージェント層',
      nodes: [
        {
          id: 'WEB-UI',
          title: 'Demiurge Web ワークスペース (React + Ant Design 6)',
          module: 'frontend/src',
          specId: 'SP-05a',
        },
        {
          id: 'CLI-MCP',
          title: 'demi CLI / MCP Server (外部AI引き継ぎ境界)',
          module: 'internal/context/handoff_builder.go',
          specId: 'SP-15b',
        },
      ],
    },
    {
      layer: 'Demiurge ドメイン・不変条件コア層 (Go)',
      nodes: [
        {
          id: 'DISCOVERY',
          title: '意図抽出・Grilling整理サービス',
          module: 'internal/discovery/intent_service.go',
          specId: 'SP-01a',
        },
        {
          id: 'TRACE',
          title: '多観点射影・影響範囲トレーサビリティ',
          module: 'frontend/src/explore/ProductMap.tsx',
          specId: 'SP-07b',
        },
        {
          id: 'CHANGE',
          title: '変更提案・版改訂・旧承認失効ガード',
          module: 'internal/change/revision_guard.go',
          specId: 'SP-11a',
        },
        {
          id: 'ASSURANCE',
          title: '条件別適合審査・反例E01独立集計エンジン',
          module: 'internal/assurance/criterion_judge.go',
          specId: 'SP-19b',
        },
      ],
    },
    {
      layer: '正本永続化・外部連携層 (Q72-C 正本分担)',
      nodes: [
        {
          id: 'SQLITE',
          title: 'SQLite 正本DB + ポータブルJSON/MD出力 (Q87)',
          module: 'internal/platform/storage_export.go',
          specId: 'SP-24a',
        },
        {
          id: 'GIT-CI',
          title: 'Git (コード・テスト正本) / CI証跡ログ / 外部IDE (Q166)',
          module: 'internal/assurance/criterion_judge.go',
          specId: 'SP-14a',
        },
      ],
    },
  ];

  return (
    <div className="demi-flow-root" aria-label="体験価値7レーンと連動4種図表ビュー">
      <div className="demi-flow-toolbar">
        <Space wrap size={8}>
          <Segmented
            size="small"
            value={subMode}
            onChange={(v) => {
              store.diagramChoices.set(modeKey, String(v));
              setSubMode(v as DiagramMode);
            }}
            options={[
              { label: '1. 体験価値フロー (Q266)', value: 'seven_lanes' },
              { label: '2. 仮想ステップ体験再生 (Q267)', value: 'step_player' },
              { label: '3. フローチャート (Q378)', value: 'flowchart' },
              { label: '4. 分岐シーケンス図 (Q215)', value: 'sequence' },
              { label: '5. ジャーニー8工程 (Q378)', value: 'journey' },
              { label: '6. システム構成図 (Q378)', value: 'architecture' },
            ]}
          />

          {subMode !== 'journey' && subMode !== 'architecture' && (
            <LabeledSelect
              ariaLabel="対象要望フロー選択"
              size="small"
              value={activeNeed.id}
              onChange={(nid) => {
                setPlayerIdx(0);
                store.selectEntity('need', nid, false);
              }}
              style={{ width: 255 }}
              aria-label="対象要望フロー選択"
              options={store.needs.map((n) => ({
                value: n.id,
                label: `${n.id}: ${n.name} (${n.stakeholder})`,
              }))}
            />
          )}
        </Space>
      </div>

      {/* 1. Q266 7-Lane Experience Value Overlay Matrix */}
      {subMode === 'seven_lanes' && (
        <div className="demi-flow-stage" tabIndex={0}>
          <div className="demi-stage-head">
            <h2>
              {activeNeed.id} {activeNeed.name} — 体験価値7レーン重ね合わせフロー
            </h2>
            <p>左から順に操作と応答をたどります。各手順から受入条件と実装先を確認できます。</p>
          </div>
          <section className="demi-seven-lane-table story38">
            <p>
              <b>① ユーザー目的　{activeNeed.stakeholder}</b>　{activeNeed.pain}
            </p>
            <p>
              <b>④ 成功条件</b>　{activeNeed.successCriterion}
            </p>
            <div>
              {needSpecs.map((sp, i) => (
                <article key={sp.id}>
                  <button className="record-link" onClick={() => store.selectEntity('spec', sp.id)}>
                    {i + 1}　{sp.id}　{sp.userAction}
                  </button>
                  <p>
                    <b>② 操作 → ③ 応答</b>
                  </p>
                  {sp.systemBehavior}
                  <details open>
                    <summary>⑤ 関連機能・実装</summary>
                    {sp.basisRef}
                    <br />
                    {sp.designLink === 'linked'
                      ? sp.designModule + ' / ' + sp.implSymbol
                      : DESIGN_LINK_LABELS[sp.designLink].label}
                  </details>
                  <details open>
                    <summary>⑥ 確認条件</summary>
                    {sp.acceptanceTest}
                  </details>
                  <b>⑦ 検証状況・成果達成</b>
                  <p>
                    {VERIFICATION_LABELS[sp.verification].label} ／ {OUTCOME_LABELS[sp.outcome].label}
                  </p>
                </article>
              ))}
            </div>
          </section>
        </div>
      )}

      {/* 2. Q267 Interactive Virtual UX Step Player */}
      {subMode === 'step_player' && currentStepSpec && (
        <div className="demi-flow-stage" tabIndex={0}>
          <div className="demi-stage-head">
            <h2>
              仮想ステップ体験ウォークスルー — {activeNeed.id} {activeNeed.name}
            </h2>
            <p>
              利用者の視点でフローを1ステップずつ再生し、表示情報・可能な操作・例外分岐・裏側の仕様と検証証跡を同時に確かめます。
            </p>
          </div>

          <Steps
            size="small"
            current={clampedIdx}
            onChange={(idx) => {
              setPlayerIdx(idx);
            }}
            items={needSpecs.map((sp, i) => ({
              title: `ステップ ${i + 1}: ${sp.id}`,
              description: sp.userAction,
            }))}
            style={{ marginBottom: 14 }}
          />

          <Card
            size="small"
            title={`現在のステップ ${clampedIdx + 1} / ${needSpecs.length} — ${currentStepSpec.id}@${currentStepSpec.revision} ${currentStepSpec.userAction}`}
            extra={
              <Space>
                <Button
                  size="small"
                  icon={<StepBackwardOutlined />}
                  disabled={clampedIdx <= 0}
                  onClick={() => {
                    const next = clampedIdx - 1;
                    setPlayerIdx(next);
                  }}
                >
                  前の手順
                </Button>
                <Button
                  size="small"
                  type="primary"
                  icon={<StepForwardOutlined />}
                  disabled={clampedIdx >= needSpecs.length - 1}
                  onClick={() => {
                    const next = clampedIdx + 1;
                    setPlayerIdx(next);
                  }}
                >
                  次の手順へ進む
                </Button>
              </Space>
            }
          >
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
              <div>
                <div>
                  <strong>体験するユーザー:</strong> {currentStepSpec.stakeholder}
                </div>
                <div style={{ marginTop: 6 }}>
                  <strong>達成したい目的:</strong> {parentGoal?.title} ／ {activeNeed.successCriterion}
                </div>
                <div style={{ marginTop: 6 }}>
                  <strong>開始時の前提状態:</strong> {activeNeed.precondition}
                </div>
                <div style={{ marginTop: 6 }}>
                  <strong>このステップでの利用者操作:</strong> {currentStepSpec.userAction}
                </div>
                <div style={{ marginTop: 6 }}>
                  <strong>画面に提示される応答・情報:</strong> {currentStepSpec.systemBehavior}
                </div>
              </div>
              <div>
                <div>
                  <strong>検査すべき例外・境界シナリオ (AC):</strong> {currentStepSpec.acceptanceTest}
                </div>
                <div style={{ marginTop: 6 }}>
                  <strong>関連仕様・判断根拠:</strong>{' '}
                  {currentStepSpec.relatedDecisionIds.map((q) => (
                    <Tag
                      key={q}
                      style={{ cursor: 'pointer' }}
                      onClick={() => {
                        store.selectEntity('decision', q);
                        store.openSitemapPage('discussion_decision', 'grilling_workspace');
                      }}
                    >
                      {q}
                    </Tag>
                  ))}
                </div>
                <div style={{ marginTop: 8 }}>
                  <Tag color={VERIFICATION_LABELS[currentStepSpec.verification].tagColor}>
                    検証: {VERIFICATION_LABELS[currentStepSpec.verification].symbol}{' '}
                    {VERIFICATION_LABELS[currentStepSpec.verification].label}
                  </Tag>
                  <Tag color={OUTCOME_LABELS[currentStepSpec.outcome].tagColor}>
                    成果: {OUTCOME_LABELS[currentStepSpec.outcome].symbol}{' '}
                    {OUTCOME_LABELS[currentStepSpec.outcome].label}
                  </Tag>
                </div>
                <div style={{ marginTop: 10 }}>
                  <Button size="small" onClick={() => store.openEntityTab('spec', currentStepSpec.id)}>
                    {currentStepSpec.id} の7タブ詳細シートを開く ↗
                  </Button>
                </div>
              </div>
            </div>
          </Card>
        </div>
      )}

      {/* 3. Q378 Condition-Branching Flowchart */}
      {subMode === 'flowchart' && (
        <div className="demi-flow-stage" tabIndex={0}>
          <div className="demi-stage-head">
            <h2>
              手順・検証判定分岐フローチャート (Q378) — {activeNeed.id} {activeNeed.name}
            </h2>
            <p>
              各手順の受入条件を確かめた後、検証結果に応じて次の確認先を選びます。枠線で現在の分岐を示します。
            </p>
          </div>
          <div className="flow-path decision38">
            <b>開始</b>
            {needSpecs.map((sp, i) => (
              <div key={sp.id}>
                ↓
                <button
                  aria-pressed={sp.id === store.selectedId}
                  onClick={() => store.selectEntity('spec', sp.id)}
                >
                  <span>
                    <b>
                      {i + 1}　{sp.id}　{sp.userAction}
                    </b>
                    {sp.acceptanceTest}
                  </span>
                  <strong>{VERIFICATION_LABELS[sp.verification].label}</strong>
                </button>
              </div>
            ))}
            ↓
            <div className="diamond">
              全手順が
              <br />
              適合？
            </div>
            <section>
              {[true, false].map((pass) => (
                <aside
                  key={String(pass)}
                  aria-current={
                    needSpecs.length > 0 && needSpecs.every((x) => x.verification === 'passed') === pass
                  }
                >
                  <b>{pass ? 'はい' : 'いいえ'} ↓</b>
                  <p>{pass ? '利用者の成果を確認' : '未検証・不適合の手順を確認'}</p>
                  {needSpecs
                    .filter((x) => (x.verification === 'passed') === pass)
                    .map((x) => (
                      <div key={x.id}>
                        {x.id}　
                        {pass ? OUTCOME_LABELS[x.outcome].label : VERIFICATION_LABELS[x.verification].label}
                      </div>
                    ))}
                  <hr />
                  {pass ? '評価を記録して終了' : '修正・再検証後に該当手順へ戻る ↺'}
                </aside>
              ))}
            </section>
          </div>
        </div>
      )}
      {subMode === 'sequence' && (
        <div className="demi-flow-stage" tabIndex={0}>
          <div className="demi-stage-head">
            <h2>アクター間・検証エンジン分岐シーケンス図 (Q215 / Q378) — {activeNeed.id}</h2>
            <p>
              利用者（{activeNeed.stakeholder}）・Demiurge
              UI/SSOT・条件別検証エンジン間の操作と期待応答を時系列で表現します。
            </p>
          </div>
          <div className="seq">
            <header>
              <b>利用者</b>
              <b>Demiurge</b>
              <b>条件別検証</b>
            </header>
            {needSpecs.map((sp) => (
              <button
                key={sp.id}
                aria-pressed={sp.id === store.selectedId}
                onClick={() => store.selectEntity('spec', sp.id)}
              >
                <span>
                  {sp.id}　{sp.userAction}
                </span>
                <span>受入条件を照合　{VERIFICATION_LABELS[sp.verification].label}</span>
                <span>{sp.systemBehavior}</span>
              </button>
            ))}
          </div>
        </div>
      )}
      {subMode === 'journey' && <Journey />}
      {subMode === 'architecture' && <SystemDiagram layers={architectureBoxes} />}
    </div>
  );
};

const perspective = [
  ['依頼者', 'どの判定を信じていいのか', '誤判定の具体例を残す', 2],
  ['QA', '以前のテストで十分か', '条件ごとの違いを並べる', 3],
  ['承認者', '緩和を見逃していないか', '旧版との差を示す', 2],
  ['AI・開発者', 'どこまで変更してよいか', '許可範囲を引き継ぐ', 4],
  ['QA', '解除条件の証拠がない', '未確認の条件を分ける', 1],
  ['レビュー担当', '失敗の影響はどこまでか', '影響先から証跡に戻す', 3],
  ['受入責任者', '実際に判別できるか', '初見の人に確認する', 4],
  ['後任者', '判断の根拠を復元できるか', '復元後の記録を照合する', 3],
] as const;
function Journey() {
  const s = useDemiurge();
  const stages = s.journey;
  const y = (i: number) => 106 - 18 * perspective[i][3];
  function lane(label: string, render: (stage: (typeof stages)[number], i: number) => React.ReactNode) {
    return (
      <tr>
        <th scope="row">{label}</th>
        {stages.map((st, i) => (
          <td key={st.index}>{render(st, i)}</td>
        ))}
      </tr>
    );
  }
  return (
    <div className="demi-flow-stage journey-stage">
      <div className="demi-stage-head">
        <h2>「検証済み」を信頼できるようにする</h2>
        <p>
          CHANGE-001　依頼者から後任者までの体験　／　心情・安心度・改善案は仮説。安心度は 1（不安）〜
          5（安心）。折れ線は各工程の担当者の安心度を結んでいます。工程によって担当者が変わります。
        </p>
      </div>
      <div className="journey-scroll" tabIndex={0}>
        <table aria-label="ユーザージャーニー">
          <thead>
            <tr>
              <th>工程</th>
              {stages.map((st) => (
                <th key={st.index} scope="col">
                  {st.index}　{st.name}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {lane('担当', (_, i) => (
              <strong>{perspective[i][0]}</strong>
            ))}
            {lane('行動', (st) => st.scenario)}
            {lane('心の声', (_, i) => perspective[i][1])}
            <tr>
              <th scope="row">
                安心度
                <br />
                仮説
              </th>
              {stages.map((st, i) => (
                <td className="trend" key={st.index}>
                  <svg viewBox="0 0 100 110" preserveAspectRatio="none" aria-hidden="true">
                    <path
                      d={`M0 ${(y(Math.max(0, i - 1)) + y(i)) / 2} L50 ${y(i)} L100 ${(y(i) + y(Math.min(stages.length - 1, i + 1))) / 2}`}
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="3"
                      vectorEffect="non-scaling-stroke"
                    />
                  </svg>
                  <strong style={{ top: y(i) }}>{perspective[i][3]}</strong>
                </td>
              ))}
            </tr>
            {lane('停止条件', (st) => st.stopCondition)}
            {lane('改善案', (_, i) => perspective[i][2])}
            {lane('記録', (st) => st.recordedArtifact)}
            {lane('関連仕様', (st) => (
              <>
                {st.specIds.map((id) => (
                  <button
                    className="record-link"
                    aria-pressed={id === s.selectedId}
                    key={id}
                    onClick={() => s.selectEntity('spec', id)}
                  >
                    {id}
                  </button>
                ))}
              </>
            ))}
            {lane('仕様適合', (st) => {
              const specs = s.activeSpecs.filter((x) => st.specIds.includes(x.id) && !x.isSimulated);
              return specs.filter((x) => x.verification === 'passed').length + ' / ' + specs.length;
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
