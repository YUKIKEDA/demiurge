import { QualityPanel, HistoryPanel } from './ReviewPanels';
import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview Right Contextual Inspector & Docked AI Consultation Pane (Q239, Q240, Q39, Q283).
 * Implements the inspector (`詳細 | 関連 | 品質 | 履歴`) and separate AI panel with Pinning,
 * Main-Tab Promotion (`↗`), Specification 2-Way Split / Sibling Merge (Q39), and Inline Annotations (Q283).
 */

import React, { useMemo, useState } from 'react';
import { Alert, Button, Descriptions, Divider, Input, Modal, Space, Tag, Tooltip } from 'antd';
import {
  CloseOutlined,
  ExportOutlined,
  MergeCellsOutlined,
  PushpinFilled,
  PushpinOutlined,
  SendOutlined,
  SplitCellsOutlined,
  StarFilled,
  StarOutlined,
} from '@ant-design/icons';
import {
  computeSeparatedFourRates,
  computeSpecCompleteness,
  computeSpecSixStage,
  DESIGN_LINK_LABELS,
  evaluateDecisionCompletion,
  OUTCOME_LABELS,
  PROVENANCE_LABELS,
  SIX_STAGE_META,
  VERIFICATION_LABELS,
} from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type {
  DesignLinkStatus,
  FieldAnnotationItem,
  OutcomeStatus,
  ProvenanceKind,
  VerificationStatus,
} from '../domain/types';
import { AccessibleTabs } from './AccessibleTabs';

export const RightInspectorPane: React.FC = () => {
  const store = useDemiurge();

  const [splitModalOpen, setSplitModalOpen] = useState(false);
  const [partATitle, setPartATitle] = useState('');
  const [partABehavior, setPartABehavior] = useState('');
  const [partBTitle, setPartBTitle] = useState('');
  const [partBBehavior, setPartBBehavior] = useState('');

  const [mergeTargetId, setMergeTargetId] = useState<string>('');
  const [noteType, setNoteType] = useState<FieldAnnotationItem['annotationType']>('問題指摘');
  const [noteText, setNoteText] = useState('');

  const { selectedSpec, selectedNeed, selectedGoal, selectedDecision, isFavorited, headerTitle, kindLabel } =
    useSelection();
  const related = store.activeSpecs.filter(
    (x) =>
      !x.isSimulated &&
      (x.id === store.selectedId ||
        x.needId === store.selectedId ||
        x.goalId === store.selectedId ||
        x.relatedDecisionIds.includes(store.selectedId) ||
        x.basisRef.split(' ').includes(store.selectedId)),
  );
  const siblingSpecs = useMemo(
    () =>
      selectedSpec
        ? store.activeSpecs.filter(
            (s) => !s.isSimulated && s.needId === selectedSpec.needId && s.id !== selectedSpec.id,
          )
        : [],
    [selectedSpec, store.activeSpecs],
  );

  return (
    <aside className="demi-right-pane" aria-label="選択対象インスペクター (Q239)">
      <div className="demi-inspector-head">
        <div className="demi-inspector-title-wrap">
          <div className="demi-inspector-kind">{kindLabel}</div>
          <div className="demi-inspector-title">{headerTitle}</div>
        </div>
        <Space size={2}>
          <Tooltip title="お気に入りに追加・解除 (Q205)">
            <Button
              type="text"
              size="middle"
              aria-label="お気に入り切替"
              icon={isFavorited ? <StarFilled style={{ color: '#d97706' }} /> : <StarOutlined />}
              onClick={() =>
                store.toggleFavorite(
                  `${store.selectedId} ${headerTitle.slice(0, 12)}`,
                  store.selectedKind,
                  store.selectedId,
                )
              }
            />
          </Tooltip>
          <Tooltip title="詳細表示をピン固定して画面切替時も閉じない">
            <Button
              type={store.rightInspectorPinned ? 'primary' : 'text'}
              size="middle"
              aria-label="インスペクター固定"
              icon={store.rightInspectorPinned ? <PushpinFilled /> : <PushpinOutlined />}
              onClick={() => store.setRightInspectorPinned(!store.rightInspectorPinned)}
            />
          </Tooltip>
          <Tooltip title="メイン領域の独立7タブ詳細シートとして開く (Q271)">
            <Button
              type="text"
              size="middle"
              aria-label="メインタブで開く"
              icon={<ExportOutlined />}
              onClick={() => store.openEntityTab(store.selectedKind, store.selectedId)}
            >
              タブで開く
            </Button>
          </Tooltip>
          <Tooltip title="詳細ペインを閉じる (Q361)">
            <Button
              type="text"
              size="middle"
              aria-label="詳細ペインを閉じる"
              icon={<CloseOutlined />}
              onClick={() => {
                store.setRightInspectorPinned(false);
                store.setRightInspectorOpen(false);
              }}
            />
          </Tooltip>
        </Space>
      </div>

      <div className="demi-inspector-body">
        <AccessibleTabs
          size="middle"
          activeKey={store.rightInspectorTab}
          onChange={(k) => store.setRightInspectorTab(k as typeof store.rightInspectorTab)}
          items={[
            {
              key: 'detail',
              label: '詳細',
              children: (
                <div className="demi-insp-tab-scroll" tabIndex={0}>
                  {store.selectedKind === 'capability' &&
                    store.capabilities
                      .filter((c) => c.id === store.selectedId)
                      .map((c) => (
                        <section key={c.id}>
                          <h3>共有しているゴールと要望</h3>
                          {store.goals.map((g) => {
                            const linked = store.activeSpecs.filter(
                              (x) =>
                                !x.isSimulated && x.goalId === g.id && x.basisRef.split(/\s+/).includes(c.id),
                            );
                            if (!linked.length) return null;
                            return (
                              <div className="shared-path" key={g.id}>
                                <button
                                  className="record-link"
                                  onClick={() => store.selectEntity('goal', g.id)}
                                >
                                  {g.id}　{g.title}
                                </button>
                                <div>
                                  {[...new Set(linked.map((x) => x.needId))].map((n) => (
                                    <button
                                      key={n}
                                      className="record-link"
                                      onClick={() => store.selectEntity('need', n)}
                                    >
                                      → {n} {store.needs.find((x) => x.id === n)?.name}
                                    </button>
                                  ))}
                                </div>
                              </div>
                            );
                          })}
                          <h3>関連仕様　{c.specIds.length}件</h3>
                          {c.specIds.map((id) => (
                            <button
                              className="record-link cap-spec"
                              key={id}
                              onClick={() => store.selectEntity('spec', id)}
                            >
                              {id}　{store.activeSpecs.find((x) => x.id === id)?.title}
                            </button>
                          ))}
                        </section>
                      ))}
                  {selectedSpec && (
                    <>
                      <Descriptions size="middle" column={1} bordered>
                        <Descriptions.Item label="所属経路">
                          <a
                            href="#g"
                            onClick={(e) => {
                              e.preventDefault();
                              store.selectEntity('goal', selectedSpec.goalId);
                            }}
                          >
                            {selectedSpec.goalId}
                          </a>
                          {' > '}
                          <a
                            href="#n"
                            onClick={(e) => {
                              e.preventDefault();
                              store.selectEntity('need', selectedSpec.needId);
                            }}
                          >
                            {selectedSpec.needId} {selectedSpec.needName}
                          </a>
                        </Descriptions.Item>
                        <Descriptions.Item label="対象利用者">{selectedSpec.stakeholder}</Descriptions.Item>
                        <Descriptions.Item label="機能根拠">
                          {selectedSpec.basisRef.split(/\s+/).map((id) => (
                            <button
                              className="record-link"
                              key={id}
                              onClick={() => store.selectEntity('capability', id)}
                            >
                              {id}
                            </button>
                          ))}
                        </Descriptions.Item>
                      </Descriptions>

                      <div className="demi-field-edit-block">
                        <label className="demi-field-label" htmlFor="insp-spec-title">
                          手順・仕様名<span className="draft-info">編集すると下書きに保存</span>
                        </label>
                        <Input
                          id="insp-spec-title"
                          size="middle"
                          value={selectedSpec.title}
                          onChange={(e) => store.updateSpecFields(selectedSpec.id, { title: e.target.value })}
                        />
                        <label className="demi-field-label" htmlFor="insp-spec-act">
                          利用者操作
                        </label>
                        <Input
                          id="insp-spec-act"
                          size="middle"
                          value={selectedSpec.userAction}
                          onChange={(e) =>
                            store.updateSpecFields(selectedSpec.id, { userAction: e.target.value })
                          }
                        />
                        <label className="demi-field-label" htmlFor="insp-spec-beh">
                          仕様・期待応答
                        </label>
                        <Input.TextArea
                          id="insp-spec-beh"
                          autoSize={{ minRows: 3, maxRows: 8 }}
                          value={selectedSpec.systemBehavior}
                          onChange={(e) =>
                            store.updateSpecFields(selectedSpec.id, { systemBehavior: e.target.value })
                          }
                        />
                        <label className="demi-field-label" htmlFor="insp-spec-ac">
                          受入確認方法 (AC)
                        </label>
                        <Input.TextArea
                          id="insp-spec-ac"
                          autoSize={{ minRows: 2, maxRows: 8 }}
                          value={selectedSpec.acceptanceTest}
                          onChange={(e) =>
                            store.updateSpecFields(selectedSpec.id, { acceptanceTest: e.target.value })
                          }
                        />
                      </div>

                      {!selectedSpec.isSimulated && (
                        <div className="demi-split-merge-box">
                          <div className="demi-section-caption">仕様の分割・統合</div>
                          <Space wrap size={6}>
                            <Button
                              size="middle"
                              icon={<SplitCellsOutlined />}
                              onClick={() => {
                                setPartATitle(`${selectedSpec.title} (基本条件)`);
                                setPartABehavior(selectedSpec.systemBehavior);
                                setPartBTitle(`${selectedSpec.title} (境界・例外条件)`);
                                setPartBBehavior(`${selectedSpec.systemBehavior}（例外・境界検証を分離）`);
                                setSplitModalOpen(true);
                              }}
                            >
                              2仕様に分割
                            </Button>
                            {siblingSpecs.length > 0 && (
                              <>
                                <LabeledSelect
                                  ariaLabel="項目を選択"
                                  size="middle"
                                  placeholder="統合先を選択"
                                  style={{ width: 145 }}
                                  value={mergeTargetId || undefined}
                                  onChange={(v) => setMergeTargetId(v)}
                                  options={siblingSpecs.map((s) => ({ value: s.id, label: s.id }))}
                                />
                                <Button
                                  size="middle"
                                  icon={<MergeCellsOutlined />}
                                  disabled={!mergeTargetId}
                                  onClick={() => {
                                    store.mergeSpecifications(selectedSpec.id, mergeTargetId, '', '');
                                    setMergeTargetId('');
                                  }}
                                >
                                  統合
                                </Button>
                              </>
                            )}
                          </Space>
                        </div>
                      )}
                    </>
                  )}

                  {!selectedSpec && selectedNeed && (
                    <Descriptions size="middle" column={1} bordered>
                      <Descriptions.Item label="上位ゴール">
                        {selectedNeed.goalId} {selectedGoal?.title}
                      </Descriptions.Item>
                      <Descriptions.Item label="対象利用者">{selectedNeed.stakeholder}</Descriptions.Item>
                      <Descriptions.Item label="解決したい課題">{selectedNeed.pain}</Descriptions.Item>
                      <Descriptions.Item label="成功基準 (成果)">
                        {selectedNeed.successCriterion}
                      </Descriptions.Item>
                      <Descriptions.Item label="観測方法">{selectedNeed.observationMethod}</Descriptions.Item>
                      <Descriptions.Item label="要件要約">
                        {selectedNeed.requirementSummary}
                      </Descriptions.Item>
                    </Descriptions>
                  )}

                  {!selectedSpec && !selectedNeed && selectedGoal && (
                    <Descriptions size="middle" column={1} bordered>
                      <Descriptions.Item label="ゴールID">{selectedGoal.id}</Descriptions.Item>
                      <Descriptions.Item label="目的">{selectedGoal.title}</Descriptions.Item>
                      <Descriptions.Item label="成果判定の問い">
                        {selectedGoal.outcomeQuestion}
                      </Descriptions.Item>
                      <Descriptions.Item label="配下要望数">
                        {selectedGoal.needIds.length}件 ({selectedGoal.needIds.join(', ')})
                      </Descriptions.Item>
                    </Descriptions>
                  )}

                  {selectedDecision && (
                    <Descriptions size="middle" column={1} bordered>
                      <Descriptions.Item label="出所種別">
                        {selectedDecision.originKind} ({selectedDecision.range || '個別'})
                      </Descriptions.Item>
                      <Descriptions.Item label="質問見出し">{selectedDecision.title}</Descriptions.Item>
                      <Descriptions.Item label="要約・方針">{selectedDecision.topic}</Descriptions.Item>
                      <Descriptions.Item label="背景">
                        {selectedDecision.background || selectedDecision.promptExcerpt}
                      </Descriptions.Item>
                      <Descriptions.Item label="残課題">
                        {selectedDecision.remainingIssue || 'なし'}
                      </Descriptions.Item>
                    </Descriptions>
                  )}

                  <Divider style={{ margin: '10px 0' }} />
                  <div className="demi-section-caption">問題・質問・メモを記録</div>
                  <Space.Compact style={{ width: '100%', marginBottom: 6 }}>
                    <LabeledSelect
                      ariaLabel="項目を選択"
                      size="middle"
                      value={noteType}
                      onChange={(v) => setNoteType(v)}
                      style={{ minWidth: 112 }}
                      options={[
                        { value: '問題指摘', label: '問題指摘' },
                        { value: '質問', label: '質問' },
                        { value: '改善提案', label: '改善提案' },
                        { value: 'メモ', label: 'メモ' },
                      ]}
                    />
                    <Input
                      size="middle"
                      placeholder="気づいた矛盾や確認事項..."
                      value={noteText}
                      onChange={(e) => setNoteText(e.target.value)}
                    />
                    <Button
                      size="middle"
                      type="primary"
                      disabled={!noteText.trim()}
                      onClick={() => {
                        store.addAnnotation(store.selectedKind, store.selectedId, noteType, noteText);
                        setNoteText('');
                        store.setBottomAuxTab('notes');
                        store.setBottomAuxOpen(true);
                      }}
                    >
                      記録
                    </Button>
                  </Space.Compact>
                </div>
              ),
            },
            {
              key: 'relations',
              label: '関連',
              children: (
                <div className="demi-insp-tab-scroll" tabIndex={0}>
                  <div className="demi-section-caption">存在理由・上位目的</div>
                  {selectedGoal && (
                    <div className="demi-rel-chip-list">
                      <Button size="middle" onClick={() => store.selectEntity('goal', selectedGoal.id)}>
                        {selectedGoal.id}: {selectedGoal.title}
                      </Button>
                      {selectedNeed && (
                        <Button size="middle" onClick={() => store.selectEntity('need', selectedNeed.id)}>
                          {selectedNeed.id}: {selectedNeed.name}
                        </Button>
                      )}
                    </div>
                  )}

                  {selectedNeed && (
                    <>
                      <div className="demi-section-caption" style={{ marginTop: 10 }}>
                        構成する仕様・ユーザーフロー手順 ({selectedNeed.specIds.length}件)
                      </div>
                      <div className="demi-rel-chip-list">
                        {store.activeSpecs
                          .filter((s) => !s.isSimulated && s.needId === selectedNeed.id)
                          .map((sp) => (
                            <Button
                              key={sp.id}
                              size="middle"
                              type={sp.id === store.selectedId ? 'primary' : 'default'}
                              onClick={() => store.selectEntity('spec', sp.id)}
                            >
                              {VERIFICATION_LABELS[sp.verification].symbol} {sp.id}: {sp.title}
                            </Button>
                          ))}
                      </div>
                    </>
                  )}

                  {selectedSpec && (
                    <>
                      <div className="demi-section-caption" style={{ marginTop: 10 }}>
                        関連する意思決定 ({selectedSpec.relatedDecisionIds.length}件)
                      </div>
                      <Space wrap size={4}>
                        {selectedSpec.relatedDecisionIds.map((qid) => (
                          <Button
                            key={qid}
                            size="middle"
                            onClick={() => {
                              store.selectEntity('decision', qid);
                              store.openSitemapPage('discussion_decision', 'grilling_workspace');
                            }}
                          >
                            {qid}
                          </Button>
                        ))}
                      </Space>
                      <div className="demi-section-caption" style={{ marginTop: 10 }}>
                        設計・実装モジュール参照
                      </div>
                      <Tag color="blue">
                        {selectedSpec.designModule} :: {selectedSpec.implSymbol}
                      </Tag>
                    </>
                  )}
                </div>
              ),
            },
            {
              key: 'quality',
              label: '品質',
              children: (
                <div className="demi-insp-tab-scroll" tabIndex={0}>
                  {selectedSpec ? (
                    <>
                      {(() => {
                        const six = computeSpecSixStage(selectedSpec);
                        const comp = computeSpecCompleteness(selectedSpec);
                        return (
                          <>
                            <div className="demi-section-caption">6段階実現状況</div>
                            <div className="demi-six-mini-grid">
                              {(
                                [
                                  ['定義', six.definition],
                                  ['設計', six.design],
                                  ['実装', six.implementation],
                                  ['検証', six.verification],
                                  ['提供', six.release],
                                  ['成果', six.outcome],
                                ] as const
                              ).map(([lbl, sym]) => (
                                <div
                                  key={lbl}
                                  className="demi-six-mini-cell"
                                  style={{
                                    backgroundColor: SIX_STAGE_META[sym].bg,
                                    color: SIX_STAGE_META[sym].fg,
                                  }}
                                >
                                  <span>{lbl}</span>
                                  <strong>{SIX_STAGE_META[sym].glyph}</strong>
                                </div>
                              ))}
                            </div>

                            <div className="demi-section-caption" style={{ marginTop: 10 }}>
                              7軸独立評価の更新 (E01: 設計切断と試験失敗を独立保持)
                            </div>
                            <div className="demi-field-edit-block">
                              <label className="demi-field-label" htmlFor="insp-ver">
                                条件別検証状態
                              </label>
                              <LabeledSelect
                                ariaLabel="項目を選択"
                                id="insp-ver"
                                size="middle"
                                style={{ width: '100%' }}
                                value={selectedSpec.verification}
                                onChange={(v: VerificationStatus) =>
                                  store.updateSpecFields(selectedSpec.id, { verification: v }, false)
                                }
                                options={Object.entries(VERIFICATION_LABELS).map(([k, m]) => ({
                                  value: k,
                                  label: `${m.symbol} ${m.label}`,
                                }))}
                              />

                              <label className="demi-field-label" htmlFor="insp-dsn">
                                設計・実装接続状態 (E01独立軸)
                              </label>
                              <LabeledSelect
                                ariaLabel="項目を選択"
                                id="insp-dsn"
                                size="middle"
                                style={{ width: '100%' }}
                                value={selectedSpec.designLink}
                                onChange={(v: DesignLinkStatus) =>
                                  store.updateSpecFields(selectedSpec.id, { designLink: v }, false)
                                }
                                options={Object.entries(DESIGN_LINK_LABELS).map(([k, m]) => ({
                                  value: k,
                                  label: `${m.symbol} ${m.label}`,
                                }))}
                              />

                              <label className="demi-field-label" htmlFor="insp-prv">
                                成立経緯
                              </label>
                              <LabeledSelect
                                ariaLabel="項目を選択"
                                id="insp-prv"
                                size="middle"
                                style={{ width: '100%' }}
                                value={selectedSpec.provenance}
                                onChange={(v: ProvenanceKind) =>
                                  store.updateSpecFields(selectedSpec.id, { provenance: v }, false)
                                }
                                options={Object.entries(PROVENANCE_LABELS).map(([k, m]) => ({
                                  value: k,
                                  label: `${m.symbol} ${m.label}`,
                                }))}
                              />

                              <label className="demi-field-label" htmlFor="insp-out">
                                利用者の成果達成 (仕様適合とは別軸)
                              </label>
                              <LabeledSelect
                                ariaLabel="項目を選択"
                                id="insp-out"
                                size="middle"
                                style={{ width: '100%' }}
                                value={selectedSpec.outcome}
                                onChange={(v: OutcomeStatus) =>
                                  store.updateSpecFields(selectedSpec.id, { outcome: v }, false)
                                }
                                options={Object.entries(OUTCOME_LABELS).map(([k, m]) => ({
                                  value: k,
                                  label: `${m.symbol} ${m.label}`,
                                }))}
                              />
                            </div>

                            <Alert
                              style={{ marginTop: 8 }}
                              type={comp.percent === 100 ? 'success' : 'warning'}
                              showIcon
                              message={`情報記述充足度 (Q173): ${comp.percent}%`}
                              description={
                                comp.missingSlots.length > 0
                                  ? `不足スロット: ${comp.missingSlots.join('・')}`
                                  : '7スロットすべて記述済です'
                              }
                            />
                          </>
                        );
                      })()}
                    </>
                  ) : (
                    <QualityPanel key={store.selectedId} specs={related} />
                  )}
                </div>
              ),
            },
            {
              key: 'history',
              label: '履歴',
              children: (
                <div className="demi-insp-tab-scroll" tabIndex={0}>
                  {selectedSpec ? (
                    <>
                      <Descriptions size="middle" column={1} bordered>
                        <Descriptions.Item label="現在リビジョン">@{selectedSpec.revision}</Descriptions.Item>
                        <Descriptions.Item label="合意状態">{selectedSpec.consensus}</Descriptions.Item>
                        <Descriptions.Item label="前身・分割統合系譜">
                          {selectedSpec.supersedesIds.length > 0
                            ? selectedSpec.supersedesIds.join(', ')
                            : '初版 (@1)'}
                        </Descriptions.Item>
                      </Descriptions>
                      <HistoryPanel key={selectedSpec.id} specs={[selectedSpec]} />
                    </>
                  ) : (
                    <div>
                      <HistoryPanel key={store.selectedId} specs={related} />
                      <h4>関連する判断</h4>
                      {[...new Set(related.flatMap((x) => x.relatedDecisionIds))].map((q) => (
                        <button
                          key={q}
                          className="record-link"
                          onClick={() => store.selectEntity('decision', q)}
                        >
                          {q}
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              ),
            },
          ]}
        />
      </div>

      <Modal
        open={splitModalOpen}
        onCancel={() => setSplitModalOpen(false)}
        title={`仕様 ${selectedSpec?.id} の2分割（系譜 supersedesIds 自動保持 — Q39）`}
        onOk={() => {
          if (selectedSpec) {
            store.splitSpecification(selectedSpec.id, partATitle, partABehavior, partBTitle, partBBehavior);
          }
          setSplitModalOpen(false);
        }}
        okText="2仕様に分割して再検証待ちへ設定"
        cancelText="キャンセル"
      >
        <Space direction="vertical" style={{ width: '100%' }} size={8}>
          <div>
            <strong>分割仕様A（既存ID改訂）</strong>
            <Input
              value={partATitle}
              onChange={(e) => setPartATitle(e.target.value)}
              style={{ marginTop: 4 }}
            />
            <Input.TextArea
              autoSize={{ minRows: 2, maxRows: 8 }}
              value={partABehavior}
              onChange={(e) => setPartABehavior(e.target.value)}
              style={{ marginTop: 4 }}
            />
          </div>
          <div>
            <strong>分割仕様B（新規派生ID）</strong>
            <Input
              value={partBTitle}
              onChange={(e) => setPartBTitle(e.target.value)}
              style={{ marginTop: 4 }}
            />
            <Input.TextArea
              autoSize={{ minRows: 2, maxRows: 8 }}
              value={partBBehavior}
              onChange={(e) => setPartBBehavior(e.target.value)}
              style={{ marginTop: 4 }}
            />
          </div>
        </Space>
      </Modal>
    </aside>
  );
};

function useSelection() {
  const store = useDemiurge();
  const selectedSpec = useMemo(
    () =>
      store.selectedKind === 'spec' ? store.activeSpecs.find((s) => s.id === store.selectedId) : undefined,
    [store.activeSpecs, store.selectedId, store.selectedKind],
  );

  const selectedNeed = useMemo(() => {
    if (store.selectedKind === 'need') return store.needs.find((n) => n.id === store.selectedId);
    if (selectedSpec) return store.needs.find((n) => n.id === selectedSpec.needId);
    return undefined;
  }, [selectedSpec, store.needs, store.selectedId, store.selectedKind]);

  const selectedGoal = useMemo(() => {
    if (store.selectedKind === 'goal') return store.goals.find((g) => g.id === store.selectedId);
    if (selectedNeed) return store.goals.find((g) => g.id === selectedNeed.goalId);
    return undefined;
  }, [selectedNeed, store.goals, store.selectedId, store.selectedKind]);

  const selectedDecision = useMemo(
    () =>
      store.selectedKind === 'decision' ? store.decisions.find((d) => d.id === store.selectedId) : undefined,
    [store.decisions, store.selectedId, store.selectedKind],
  );

  const isFavorited = store.favorites.some((f) => f.kind === store.selectedKind && f.id === store.selectedId);

  const headerTitle =
    selectedSpec?.title ??
    selectedNeed?.name ??
    selectedGoal?.title ??
    selectedDecision?.title ??
    store.capabilities.find((c) => c.id === store.selectedId)?.title ??
    store.selectedId;

  const kindLabel =
    store.selectedKind === 'spec'
      ? `仕様 (${selectedSpec ? `${selectedSpec.id}@${selectedSpec.revision}` : store.selectedId})`
      : store.selectedKind === 'need'
        ? `要望・提供価値 (${store.selectedId})`
        : store.selectedKind === 'goal'
          ? `ゴール (${store.selectedId})`
          : store.selectedKind === 'decision'
            ? `意思決定 (${store.selectedId})`
            : store.selectedKind === 'capability'
              ? '要件 (' + store.selectedId + ')'
              : `${store.selectedKind} (${store.selectedId})`;

  return { selectedSpec, selectedNeed, selectedGoal, selectedDecision, isFavorited, headerTitle, kindLabel };
}
export function AiPanel() {
  const store = useDemiurge();
  const { selectedSpec, selectedNeed, selectedDecision, headerTitle, kindLabel } = useSelection();
  const [viewport, setViewport] = useState(window.innerWidth);
  React.useEffect(() => {
    const resize = () => setViewport(window.innerWidth);
    window.addEventListener('resize', resize);
    return () => window.removeEventListener('resize', resize);
  }, []);
  const [preferred, setPreferred] = useState(() => Number(localStorage.getItem('demi.aiWidth')) || 420);
  const dragStart = React.useRef(0);
  const maxWidth =
    viewport <= 1200
      ? Math.min(780, viewport - 8)
      : Math.max(320, viewport - (store.rightInspectorOpen ? 820 : 560));
  const minWidth = Math.min(310, maxWidth);
  const width = Math.min(maxWidth, Math.max(minWidth, preferred));
  function resizeTo(next: number) {
    const size = Math.min(maxWidth, Math.max(minWidth, Math.round(next)));
    setPreferred(size);
    localStorage.setItem('demi.aiWidth', String(size));
  }
  type Turn = { role: 'user' | 'ai'; text: string };
  type Conversation = { draft: string; turns: Turn[] };
  const [sessions, change] = useState<Record<string, Conversation>>({});
  const subject = store.selectedId ? kindLabel + '　' + headerTitle : '製品全体　Demiurge';
  const remote = !!(store.llmSettings.apiKeyInMemory && store.llmSettings.endpointUrl.startsWith('https://'));
  const key = JSON.stringify([
    store.editionMode,
    store.selectedKind,
    store.selectedId,
    selectedSpec?.revision,
    remote ? [store.llmSettings.endpointUrl, store.llmSettings.modelName] : 'local',
  ]);
  const empty: Conversation = { draft: '', turns: [] };
  const { draft: aiInput, turns: aiThread } = sessions[key] ?? empty;
  function update(fn: (old: Conversation) => Conversation) {
    change((all) => ({ ...all, [key]: fn(all[key] ?? empty) }));
  }
  function setAiInput(draft: string) {
    update((prev) => ({ ...prev, draft }));
  }
  function setAiThread(fn: (old: Turn[]) => Turn[]) {
    update((prev) => ({ ...prev, turns: fn(prev.turns) }));
  }
  const [aiBusy, setAiBusy] = useState(false);

  const sendContextualAiQuery = async (promptText: string, preset = false) => {
    const clean = promptText.trim();
    if (!clean || aiBusy) return;
    setAiThread((prev) => [...prev, { role: 'user', text: clean }]);
    if (!preset) setAiInput('');

    // Optional live CORS HTTPS LLM call if user configured an HTTPS endpoint & key
    if (store.llmSettings.endpointUrl.startsWith('https://') && store.llmSettings.apiKeyInMemory) {
      setAiBusy(true);
      try {
        const res = await fetch(store.llmSettings.endpointUrl, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${store.llmSettings.apiKeyInMemory}`,
          },
          body: JSON.stringify({
            model: store.llmSettings.modelName,
            messages: [
              {
                role: 'system',
                content: `あなたはDemiurgeの設計監査AIです。現在の選択対象は ${subject}（${store.editionMode}）です。Q166（IDEは非スコープ）、CHANGE-001（条件別検証）、E01（設計切断と失敗の独立管理）を厳守して日本語で簡潔に回答してください。`,
              },
              ...aiThread.map((m) => ({ role: m.role === 'ai' ? 'assistant' : 'user', content: m.text })),
              { role: 'user', content: clean },
            ],
          }),
        });
        const data = (await res.json()) as { choices?: { message?: { content?: string } }[] };
        const reply = data.choices?.[0]?.message?.content;
        if (reply) {
          setAiThread((prev) => [...prev, { role: 'ai', text: reply }]);
          setAiBusy(false);
          return;
        }
      } catch {
        // fallback to deterministic SSOT responder below
      }
      setAiBusy(false);
    }

    if (remote) {
      setAiThread((old) => [
        ...old,
        { role: 'ai', text: '外部AIから応答を取得できませんでした。接続設定をご確認ください。' },
      ]);
      return;
    }
    // Deterministic SSOT contextual responder (transparently labeled)
    const lower = clean.toLowerCase();
    let response = '正本コンテキスト照合　' + (store.selectedId || '製品全体') + '\n';
    if (lower.includes('ide') || lower.includes('コード編集')) {
      response +=
        'Q166・Q197 非スコープ方針により、本格的なソースコード編集はVisual StudioやClaude Code等の外部環境に委ねます。Demiurge側では目的・仕様・検証証跡の追跡に集中してください。';
    } else if (selectedSpec) {
      const comp = computeSpecCompleteness(selectedSpec);
      response += /不足|乖離|検証|証拠|根拠/.test(lower)
        ? '仕様適合　' +
          VERIFICATION_LABELS[selectedSpec.verification].label +
          '\n利用者成果　' +
          OUTCOME_LABELS[selectedSpec.outcome].label +
          '\n記述充足度　' +
          comp.percent +
          '%\n\n受入条件　' +
          selectedSpec.acceptanceTest
        : selectedSpec.goalId +
          '　' +
          (store.goals.find((g) => g.id === selectedSpec.goalId)?.title ?? '') +
          '\n' +
          selectedSpec.needId +
          '　' +
          selectedSpec.needName +
          '\n\n' +
          (selectedNeed?.pain ?? '') +
          '\n' +
          selectedSpec.systemBehavior +
          '\n\n関連判断　' +
          selectedSpec.relatedDecisionIds.join('、');
    } else if (selectedNeed) {
      const nSpecs = store.activeSpecs.filter((s) => !s.isSimulated && s.needId === selectedNeed.id);
      response += `対象利用者「${selectedNeed.stakeholder}」の課題「${selectedNeed.pain}」を解決するための要望です。配下に ${nSpecs.length}件の仕様手順があり、成功基準は「${selectedNeed.successCriterion}」です。`;
    } else if (selectedDecision) {
      const ev = evaluateDecisionCompletion(selectedDecision);
      response += `${selectedDecision.id}（${selectedDecision.originKind}）の反映判定は「${ev.statusLabel}」（完了サブ項目 ${ev.reflectedCount}/${ev.totalSubItems}）です。${ev.blockerSummary || '関連仕様との整合が確認されています。'}`;
    } else {
      const specs = store.activeSpecs.filter(
        (x) =>
          !x.isSimulated &&
          (!store.selectedId ||
            x.goalId === store.selectedId ||
            x.basisRef.split(/\s+/).includes(store.selectedId)),
      );
      const rates = computeSeparatedFourRates(specs);
      response += specs.length
        ? (headerTitle || 'Demiurge') +
          ' の対象仕様 ' +
          rates.total +
          '件中、適合 ' +
          rates.passed +
          '件、適合しても成果未達 ' +
          rates.passedButOutcomeShortfall +
          '件です。'
        : 'この対象に対応する仕様を特定できません。要望か仕様を選択してください。';
    }
    setAiThread((prev) => [...prev, { role: 'ai', text: response }]);
  };
  const log = React.useRef<HTMLDivElement>(null);
  React.useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight;
  }, [aiThread, store.aiOpen]);
  return (
    <aside style={{ width }} className="ai-panel" hidden={!store.aiOpen} aria-label="AI相談">
      <div
        className="ai-grip"
        tabIndex={0}
        role="separator"
        aria-label="AI相談の幅"
        aria-orientation="vertical"
        aria-valuemin={minWidth}
        aria-valuemax={maxWidth}
        aria-valuenow={width}
        onPointerDown={(e) => {
          e.preventDefault();
          dragStart.current = width + e.clientX;
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerMove={(e) => {
          if (e.currentTarget.hasPointerCapture(e.pointerId)) resizeTo(dragStart.current - e.clientX);
        }}
        onDoubleClick={() => resizeTo(420)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
            e.preventDefault();
            resizeTo(width + (e.key === 'ArrowLeft' ? 20 : -20));
          }
        }}
      />
      <header>
        <strong>AI相談</strong>
        <Button
          type="text"
          disabled={aiBusy}
          onClick={() => {
            store.setConsultation(
              aiInput || aiThread.length
                ? [
                    subject,
                    ...aiThread.map((m) => (m.role === 'user' ? '質問　' : '回答　') + m.text),
                    aiInput && '未送信の下書き　' + aiInput,
                  ]
                    .filter(Boolean)
                    .join('\n\n')
                : '',
            );
            store.setAiOpen(false);
            store.openSitemapPage('discussion_decision', 'grilling_workspace');
          }}
        >
          Grilling を開く
        </Button>
        <Button
          onClick={() => store.setAiOpen(false)}
          aria-label="AI相談を閉じる"
          icon={<CloseOutlined />}
          type="text"
        />
      </header>
      <div className="demi-insp-tab-scroll" tabIndex={0}>
        <div className="demi-section-caption">
          {subject}
          <div className="chat-scope">
            {remote ? '外部送信　対象名・版とこの会話の履歴' : 'ローカル照合'}　／　対象別に下書きを保持
          </div>
          {aiThread.length > 0 && (
            <Button size="small" disabled={aiBusy} onClick={() => setAiThread(() => [])}>
              履歴をクリア
            </Button>
          )}
        </div>
        <div className="demi-ai-chatbox" role="log" ref={log}>
          {aiThread.length === 0 ? (
            <div className="demi-ai-empty">
              {store.llmSettings.apiKeyInMemory
                ? '接続設定あり。この対象の過去の発言も送信します。'
                : 'ローカル試作モード。選択対象の記録から定型回答を表示します。'}
            </div>
          ) : (
            aiThread.map((m, idx) => (
              <div key={idx} className={`demi-ai-msg is-${m.role}`}>
                <strong>{m.role === 'user' ? 'あなた' : 'Demiurge AI'}</strong>
                <div>{m.text}</div>
              </div>
            ))
          )}
        </div>

        <Space wrap size={4} style={{ marginBottom: 8 }}>
          <Button
            size="middle"
            onClick={() => sendContextualAiQuery('この対象の存在理由と上位ゴールを説明して', true)}
          >
            存在理由を調査
          </Button>
          <Button
            size="middle"
            onClick={() => sendContextualAiQuery('仕様と検証・成果の乖離や不足点を確認して', true)}
          >
            不足・乖離を点検
          </Button>
        </Space>
        {selectedSpec && (
          <div className="source-path">
            <span>根拠</span>
            <Button type="link" onClick={() => store.selectEntity('goal', selectedSpec.goalId)}>
              {selectedSpec.goalId}
            </Button>
            ›
            <Button type="link" onClick={() => store.selectEntity('need', selectedSpec.needId)}>
              {selectedSpec.needId}
            </Button>
            ›
            <Button type="link" onClick={() => store.selectEntity('spec', selectedSpec.id)}>
              {selectedSpec.id} 受入条件
            </Button>
          </div>
        )}
        <div className="composer">
          <Input.TextArea
            autoSize={{ minRows: 2, maxRows: 6 }}
            variant="borderless"
            placeholder={(store.selectedId || '製品全体') + ' について質問…'}
            value={aiInput}
            disabled={aiBusy}
            onChange={(e) => setAiInput(e.target.value)}
            onPressEnter={(e) => {
              if (!e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                sendContextualAiQuery(aiInput);
              }
            }}
          />
          <Button
            size="middle"
            type="primary"
            loading={aiBusy}
            icon={<SendOutlined />}
            aria-label="AIへ送信"
            onClick={() => sendContextualAiQuery(aiInput)}
          />
        </div>
      </div>
    </aside>
  );
}
