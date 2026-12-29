import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview Dedicated 3-Column Grilling Workspace faithful to Q300, Q302-Q313, and Q341 AAs.
 * Uses Ant Design 6 `<Splitter>` with 3 live columns:
 *  - Left Column (`検討・議論の構成`): Round tree (Rounds 1-24), Pending Queue (`Q365〜Q371`), and Derived Sub-Topics (`Q308/Q343`)
 *  - Center Column (`AIとの議論`): Verbatim Question + Verbatim Original AA Diagram (`aaDiagram`), Q309 Decision Brief,
 *    Supplement input, `[推奨案を採用] [修正して採用] [保留] [再検討] [却下]`, Batch Multi-Q Checklist (`Q302`),
 *    Premise-Change 4-Bucket Detector (`Q307`), Multi-Perspective Review (`Q310`), and Natural-Language Dialogue
 *  - Right Column (`プロダクトへの反映`): `[変更案 (Q304)] [決定台帳] [未決・サブ項目完了ガード (Q287/Q288)]`
 */

import React, { useMemo, useState } from 'react';
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Divider,
  Input,
  message,
  Modal,
    Space,
  Splitter,
    Tag,
} from 'antd';
import {
  BranchesOutlined,
  CheckCircleOutlined,
  ClockCircleOutlined,
  ExperimentOutlined,
  SendOutlined,
} from '@ant-design/icons';
import {
  detectPremiseChangeImpact,
  evaluateDecisionCompletion,
} from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { DecisionSubItem } from '../domain/types';
import { AccessibleTabs } from './AccessibleTabs';

export const GrillingThreeColWorkspace: React.FC = () => {
  const store = useDemiurge();

  const activeDecision = useMemo(() => {
    if (store.selectedKind === 'decision') {
      const hit = store.decisions.find((d) => d.id === store.selectedId);
      if (hit) return hit;
    }
    return store.decisions.find((d) => d.id === 'Q365') ?? store.decisions[0];
  }, [store.decisions, store.selectedId, store.selectedKind]);

  const [leftFilter, setLeftFilter] = useState<'pending_first' | 'all_rounds' | 'with_aa'>('pending_first');
  const [qSearch, setQSearch] = useState('');
  const [supplementInput, setSupplementInput] = useState('');
  const [chatInput, setChatInput] = useState('');
  const [chatHistory, setChatHistory] = useState<{ qId: string; speaker: 'user' | 'ai'; text: string }[]>([]);

  const [batchModalOpen, setBatchModalOpen] = useState(false);
  const [batchCheckedIds, setBatchCheckedIds] = useState<string[]>(['Q365', 'Q369', 'Q370']);

  const [branchModalOpen, setBranchModalOpen] = useState(false);
  const [branchTitle, setBranchTitle] = useState('');
  const [branchQuestion, setBranchQuestion] = useState('');
  const [mergeConclusions, setMergeConclusions] = useState<Record<string, string>>({});

  const [reviewModalOpen, setReviewModalOpen] = useState(false);
  const [reviewLenses, setReviewLenses] = useState<string[]>([
    'プロダクト目的との整合性',
    '初見ユーザーの理解しやすさ',
    '品質保証・反例耐性',
    '批判的な検討',
  ]);
  const [reviewReport, setReviewReport] = useState<string[] | null>(null);
  const [showPremiseImpact, setShowPremiseImpact] = useState(false);

  const pendingDecisions = useMemo(
    () => store.decisions.filter((d) => d.resolutionState === 'pending'),
    [store.decisions]
  );

  const groupedRounds = useMemo(() => {
    const term = qSearch.trim().toLowerCase();
    const filtered = store.decisions.filter((d) => {
      if (leftFilter === 'with_aa' && !d.aaDiagram) return false;
      if (term) {
        const hay = `${d.id} ${d.title} ${d.topic} ${d.background}`.toLowerCase();
        if (!hay.includes(term)) return false;
      }
      return true;
    });

    const map = new Map<string, typeof filtered>();
    for (const d of filtered) {
      const list = map.get(d.roundGroup) ?? [];
      list.push(d);
      map.set(d.roundGroup, list);
    }
    return Array.from(map.entries());
  }, [leftFilter, qSearch, store.decisions]);

  const activeBranches = useMemo(
    () => store.derivedBranches.filter((b) => b.parentDecisionId === activeDecision.id),
    [activeDecision.id, store.derivedBranches]
  );

  const completionAudit = useMemo(
    () => evaluateDecisionCompletion(activeDecision),
    [activeDecision]
  );

  const premiseImpact = useMemo(
    () => detectPremiseChangeImpact(activeDecision.id),
    [activeDecision.id]
  );

  const handleNaturalReply = () => {
    const text = chatInput.trim();
    if (!text) return;
    setChatInput('');
    // Q302: strictly scoped to activeDecision.id — never pollutes sibling questions!
    store.answerGrillingDecision(activeDecision.id, activeDecision.resolutionState, text);
    setChatHistory((prev) => [
      ...prev,
      { qId: activeDecision.id, speaker: 'user', text },
      {
        qId: activeDecision.id,
        speaker: 'ai',
        text: `[${activeDecision.id} 単独割当完了 (Q302)]: 他の質問へ無断配分せず、${activeDecision.id} の補足意向として記録しました。右ペイン「プロダクトへの反映」に関連仕様（${[...activeDecision.directRefs, ...activeDecision.candidateRefs].join(', ') || 'SP-28a'}）への変更候補を抽出しています。`,
      },
    ]);
  };

  const runIndependentReview = () => {
    const findings: string[] = [];
    if (reviewLenses.includes('プロダクト目的との整合性')) {
      findings.push(`[目的整合]: ${activeDecision.id} は Q166（共通理解と意思決定支援を主目的としIDE化しない原則）と整合しています。`);
    }
    if (reviewLenses.includes('初見ユーザーの理解しやすさ')) {
      findings.push(`[初見理解]: Q350/Q361 の指摘を踏まえ、文字過多を避け初期詳細ペインの閉鎖と図表連動を併用する必要があります。`);
    }
    if (reviewLenses.includes('品質保証・反例耐性')) {
      findings.push(`[品質反例]: Q303 に従い、方針への同意だけで具体的な性能基準値や受入合格を自動確定させないガードが必要です。`);
    }
    if (reviewLenses.includes('批判的な検討')) {
      findings.push(`[批判的検討]: 残課題「${activeDecision.remainingIssue || '実利用者による初見操作確認'}」が解消するまで、AI試験のみで完了認定すべきではありません（Q295）。`);
    }
    setReviewReport(findings);
  };

  return (
    <div className="demi-grilling-root" aria-label="Grilling 3カラム専用ワークスペース (Q300 / Q341)">
      <Splitter style={{ height: '100%' }}>
        {/* Column 1: 検討・議論の構成 (Q300 / Q341 Left Column) */}
        <Splitter.Panel defaultSize="25%" min="18%" max="36%">
          <div className="demi-grill-col">
            <div className="demi-grill-col-head">
              <strong>検討・議論の構成 (Q299/Q300)</strong>
              <LabeledSelect ariaLabel="項目を選択"
                size="small"
                value={leftFilter}
                onChange={(v) => setLeftFilter(v)}
                style={{ width: '100%', marginTop: 6 }}
                options={[
                  { value: 'pending_first', label: `保留キュー優先 + 全${store.decisions.length}問 (保留 ${pendingDecisions.length})` },
                  { value: 'with_aa', label: 'AA原図付き質問のみ表示 (223問)' },
                  { value: 'all_rounds', label: 'Round 1〜24 時系列一覧' },
                ]}
              />
              <Input.Search
                size="small"
                allowClear
                placeholder="Q番号・論点・AA検索..."
                value={qSearch}
                onChange={(e) => setQSearch(e.target.value)}
                style={{ marginTop: 6 }}
              />
            </div>

            <div className="demi-grill-col-scroll" tabIndex={0}>
              {leftFilter === 'pending_first' && pendingDecisions.length > 0 && (
                <div className="demi-pending-box">
                  <div className="demi-section-caption">
                    <ClockCircleOutlined style={{ color: '#b45309', marginRight: 4 }} />
                    未回答・評価保留キュー (Round 22-C)
                  </div>
                  {pendingDecisions.map((pd) => (
                    <button
                      key={pd.id}
                      type="button"
                      className={`demi-q-tree-btn is-pending ${activeDecision.id === pd.id ? 'is-active' : ''}`}
                      onClick={() => store.selectEntity('decision', pd.id)}
                    >
                      <span>？ <strong>{pd.id}</strong> {pd.title}</span>
                      {pd.aaDiagram && <Tag color="purple" style={{ marginInlineEnd: 0 }}>AA</Tag>}
                    </button>
                  ))}
                  <Button
                    size="small"
                    block
                    style={{ marginTop: 6 }}
                    onClick={() => setBatchModalOpen(true)}
                  >
                    保留論点の一括採用チェック (Q302)
                  </Button>
                </div>
              )}

              {groupedRounds.map(([roundTitle, list]) => (
                <div key={roundTitle} className="demi-round-block">
                  <div className="demi-round-heading">{roundTitle}</div>
                  {list.map((d) => {
                    const mark =
                      d.resolutionState === 'agreed'
                        ? '✓'
                        : d.resolutionState === 'pending'
                          ? '？'
                          : d.resolutionState === 'reconsidering'
                            ? '↻'
                            : '×';
                    return (
                      <button
                        key={d.id}
                        type="button"
                        className={`demi-q-tree-btn ${activeDecision.id === d.id ? 'is-active' : ''}`}
                        onClick={() => store.selectEntity('decision', d.id)}
                      >
                        <span className="demi-q-tree-txt">
                          {mark} <strong>{d.id}</strong> {d.title}
                        </span>
                        {d.aaDiagram && <span className="demi-aa-mini-tag">AA</span>}
                      </button>
                    );
                  })}
                </div>
              ))}
            </div>
          </div>
        </Splitter.Panel>

        {/* Column 2: AIとの議論 (Q300 / Q302 / Q309 / Q341 Center Column) */}
        <Splitter.Panel defaultSize="45%" min="32%">
          <div className="demi-grill-col">
            <div className="demi-grill-col-head demi-grill-center-head">
              <div>
                <Space size={6} wrap>
                  <Tag color="blue">{activeDecision.id}</Tag>
                  <Tag>{activeDecision.originKind}</Tag>
                  <Tag color={activeDecision.resolutionState === 'agreed' ? 'success' : 'warning'}>
                    {activeDecision.resolutionState === 'agreed'
                      ? '✓ 合意済'
                      : activeDecision.resolutionState === 'pending'
                        ? '？ 評価保留'
                        : activeDecision.resolutionState === 'reconsidering'
                          ? '↻ 再検討中'
                          : '× 却下'}
                  </Tag>
                  {activeDecision.range && <span style={{ fontSize:'var(--atlas-size)', opacity: 0.75 }}>範囲: {activeDecision.range}</span>}
                </Space>
                <h2 className="demi-grill-qtitle">{activeDecision.title}</h2>
              </div>
              <Space size={4} wrap>
                <Button size="small" icon={<BranchesOutlined />} onClick={() => setBranchModalOpen(true)}>
                  派生論点を分岐 (Q308)
                </Button>
                <Button size="small" icon={<ExperimentOutlined />} onClick={() => setReviewModalOpen(true)}>
                  独立レビュー (Q310)
                </Button>
                <Button size="small" onClick={() => setShowPremiseImpact(!showPremiseImpact)}>
                  前提変更影響 (Q307)
                </Button>
              </Space>
            </div>

            <div className="demi-grill-col-scroll" tabIndex={0}>
              {store.consultation && <div className="discussion-source">
                <strong>AI相談からの引き継ぎ</strong>
                <div style={{whiteSpace:'pre-wrap',maxHeight:200,overflow:'auto',overflowWrap:'anywhere'}}>{store.consultation}</div>
                <Button onClick={()=>{setBranchTitle('相談　'+store.consultation.split('\n')[0]);setBranchQuestion(store.consultation);setBranchModalOpen(true)}}>{activeDecision.id} の派生論点にする</Button>
                <Button type="text" onClick={()=>store.setConsultation('')}>閉じる</Button>
              </div>}
              {/* Rejected First Draft Banner for Q166..Q175 */}
              {activeDecision.rejectedFirstDraft && (
                <Alert
                  type="warning"
                  showIcon
                  style={{ marginBottom: 10 }}
                  message={`初案却下・方向転換の記録: 旧題「${activeDecision.rejectedFirstDraft.rejectedTitle}」`}
                  description={`${activeDecision.rejectedFirstDraft.rejectedExcerpt} → 発案者の指摘により非IDE・共通理解中心へ再定義されました。`}
                />
              )}

              {/* Q307 Premise-Change 4-Bucket Detector */}
              {showPremiseImpact && (
                <Card size="small" title={`前提変更の影響4区分検査 (Q307 AA準拠) — ${activeDecision.id}`} style={{ marginBottom: 10 }}>
                  <div style={{ fontSize:'var(--atlas-size)', marginBottom: 6 }}>
                    <strong>旧前提:</strong> {premiseImpact.oldPremise} → <strong>新方針:</strong> {premiseImpact.newDirection}
                  </div>
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8, fontSize:'var(--atlas-size)' }}>
                    <div>
                      <Tag color="error">再検討が必要</Tag>
                      <ul style={{ margin: '4px 0', paddingLeft: 18 }}>
                        {premiseImpact.reconsiderRequired.map((x) => <li key={x}>{x}</li>)}
                      </ul>
                    </div>
                    <div>
                      <Tag color="warning">一部の調整が必要</Tag>
                      <ul style={{ margin: '4px 0', paddingLeft: 18 }}>
                        {premiseImpact.partialAdjust.map((x) => <li key={x}>{x}</li>)}
                      </ul>
                    </div>
                    <div>
                      <Tag color="success">引き続き有効 (維持)</Tag>
                      <ul style={{ margin: '4px 0', paddingLeft: 18 }}>
                        {premiseImpact.stillValid.map((x) => <li key={x}>{x}</li>)}
                      </ul>
                    </div>
                    <div>
                      <Tag color="processing">新たに不足する情報</Tag>
                      <ul style={{ margin: '4px 0', paddingLeft: 18 }}>
                        {premiseImpact.newlyMissing.map((x) => <li key={x}>{x}</li>)}
                      </ul>
                    </div>
                  </div>
                </Card>
              )}

              {/* Q309 Decision Context & Original AA Wireframe */}
              <Card size="small" title="判断材料・原文抜粋・推奨根拠 (Q309)" style={{ marginBottom: 10 }}>
                <p style={{ margin: '0 0 8px', fontSize:'var(--atlas-size)' }}>
                  {activeDecision.promptExcerpt || activeDecision.background || activeDecision.topic}
                </p>

                {activeDecision.options.length > 0 && (
                  <div style={{ marginBottom: 8 }}>
                    <div className="demi-section-caption">検討された選択肢</div>
                    {activeDecision.options.map((opt) => (
                      <div key={opt} className="demi-grill-option-row">{opt}</div>
                    ))}
                  </div>
                )}

                {activeDecision.recommendation && (
                  <div className="demi-grill-rec-box">
                    <strong>AI推奨・提案:</strong> {activeDecision.recommendation}
                  </div>
                )}

                {activeDecision.aaDiagram && (
                  <div style={{ marginTop: 8 }}>
                    <div className="demi-section-caption">Grilling 原文 AA・構造図 (`Q1-378.md` 原図)</div>
                    <pre className="demi-aa-pre">{activeDecision.aaDiagram}</pre>
                  </div>
                )}

                {activeDecision.userReplyText && (
                  <div className="demi-user-reply-verbatim">
                    <strong>当時の発案者回答原文:</strong> {activeDecision.userReplyText}
                  </div>
                )}
              </Card>

              {/* Derived Sub-Topic Branches (Q308 / Q343) */}
              {activeBranches.length > 0 && (
                <Card size="small" title={`派生論点 (${activeBranches.length}件 — Q308/Q343)`} style={{ marginBottom: 10 }}>
                  {activeBranches.map((br) => (
                    <div key={br.id} className="demi-branch-item">
                      <div>
                        <Badge status={br.status === 'merged' ? 'success' : 'processing'} />
                        <strong>{br.title}</strong> — {br.question}
                      </div>
                      {br.status === 'open' ? (
                        <Space.Compact style={{ width: '100%', marginTop: 6 }}>
                          <Input
                            size="small"
                            placeholder="派生論点の結論を入力して元の議論へ統合復帰..."
                            value={mergeConclusions[br.id] ?? br.conclusion}
                            onChange={(e) =>
                              setMergeConclusions((prev) => ({ ...prev, [br.id]: e.target.value }))
                            }
                          />
                          <Button
                            size="small"
                            type="primary"
                            onClick={() => {
                              const concl = (mergeConclusions[br.id] ?? br.conclusion).trim();
                              if (!concl) return;
                              store.mergeDerivedBranch(br.id, concl);
                              message.success(`派生論点「${br.title}」の結論を親論点 ${activeDecision.id} に統合復帰しました`);
                            }}
                          >
                            親論点へ統合復帰
                          </Button>
                        </Space.Compact>
                      ) : (
                        <div style={{ fontSize:'var(--atlas-size)', color: '#15803d', marginTop: 4 }}>
                          ✓ 親論点へ統合済結論: {br.conclusion}
                        </div>
                      )}
                    </div>
                  ))}
                </Card>
              )}

              {/* Q302 Individual Question Decision Action Card */}
              <Card size="small" title={`${activeDecision.id} への個別判断と補足条件 (Q302: 他質問へ無断配分しない)`}>
                <Input
                  size="small"
                  placeholder="補足・条件 (例: 自動配置後も手動調整した座標を維持すること)..."
                  aria-label="質問への補足・条件"
                  value={supplementInput}
                  onChange={(e) => setSupplementInput(e.target.value)}
                  style={{ marginBottom: 8 }}
                />
                {activeDecision.userSupplementNote && (
                  <div style={{ fontSize:'var(--atlas-size)', marginBottom: 8, color: '#1d4ed8' }}>
                    記録済み補足: {activeDecision.userSupplementNote}
                  </div>
                )}
                <Space wrap size={6}>
                  <Button
                    size="small"
                    type="primary"
                    icon={<CheckCircleOutlined />}
                    onClick={() => {
                      store.answerGrillingDecision(activeDecision.id, 'agreed', supplementInput);
                      setSupplementInput('');
                      message.success(`${activeDecision.id} を採用・合意として記録しました`);
                    }}
                  >
                    推奨案を採用
                  </Button>
                  <Button
                    size="small"
                    onClick={() => {
                      store.answerGrillingDecision(
                        activeDecision.id,
                        'agreed',
                        supplementInput || '人間による条件修正付き採用'
                      );
                      setSupplementInput('');
                      message.success(`${activeDecision.id} を条件修正付きで採用しました`);
                    }}
                  >
                    修正して採用
                  </Button>
                  <Button
                    size="small"
                    onClick={() => {
                      store.answerGrillingDecision(activeDecision.id, 'pending', supplementInput);
                      message.info(`${activeDecision.id} を評価保留に設定しました`);
                    }}
                  >
                    保留
                  </Button>
                  <Button
                    size="small"
                    onClick={() => {
                      store.answerGrillingDecision(activeDecision.id, 'reconsidering', supplementInput);
                    }}
                  >
                    再検討
                  </Button>
                  <Button
                    size="small"
                    danger
                    onClick={() => {
                      store.answerGrillingDecision(activeDecision.id, 'rejected', supplementInput);
                    }}
                  >
                    却下
                  </Button>
                </Space>
              </Card>

              {/* Scoped dialogue log */}
              {chatHistory.filter((c) => c.qId === activeDecision.id).length > 0 && (
                <div style={{ marginTop: 10 }}>
                  {chatHistory
                    .filter((c) => c.qId === activeDecision.id)
                    .map((c, idx) => (
                      <div key={idx} className={`demi-ai-msg is-${c.speaker}`}>
                        <strong>{c.speaker === 'user' ? '発案者' : 'Grilling AI'}:</strong> {c.text}
                      </div>
                    ))}
                </div>
              )}
            </div>

            <div className="demi-grill-chat-input">
              <Space.Compact style={{ width: '100%' }}>
                <Input
                  placeholder={`${activeDecision.id} への自由回答・質問・新しい条件を入力...`}
                  aria-label="Grilling対話入力"
                  value={chatInput}
                  onChange={(e) => setChatInput(e.target.value)}
                  onPressEnter={handleNaturalReply}
                />
                <Button type="primary" icon={<SendOutlined />} onClick={handleNaturalReply}>
                  回答を記録
                </Button>
              </Space.Compact>
            </div>
          </div>
        </Splitter.Panel>

        {/* Column 3: プロダクトへの反映 (Q300 / Q304 / Q287 / Q341 Right Column) */}
        <Splitter.Panel defaultSize="30%" min="22%">
          <div className="demi-grill-col">
            <div className="demi-grill-col-head">
              <strong>プロダクトへのリアルタイム反映 (Q226/Q304)</strong>
            </div>
            <div className="demi-grill-col-scroll" tabIndex={0}>
              <AccessibleTabs
                size="small"
                items={[
                  {
                    key: 'impact',
                    label: '変更案・反映先',
                    children: (
                      <Space direction="vertical" style={{ width: '100%' }} size={8}>
                        <div>
                          <div className="demi-section-caption">▼ 今回の決定・方針要約</div>
                          <div className="demi-reflect-box">
                            ✓ {activeDecision.topic}
                            {activeDecision.userSupplementNote && (
                              <div style={{ marginTop: 4, color: '#1d4ed8' }}>
                                ＋ 追加条件: {activeDecision.userSupplementNote}
                              </div>
                            )}
                          </div>
                        </div>

                        <div>
                          <div className="demi-section-caption">▼ 既存仕様への直接参照・関連候補</div>
                          <Space wrap size={4}>
                            {activeDecision.directRefs.map((sid) => (
                              <Button
                                key={sid}
                                size="small"
                                type="primary"
                                ghost
                                onClick={() => store.selectEntity('spec', sid)}
                              >
                                直接: {sid}
                              </Button>
                            ))}
                            {activeDecision.candidateRefs.map((sid) => (
                              <Button
                                key={sid}
                                size="small"
                                onClick={() => store.selectEntity('spec', sid)}
                              >
                                候補: {sid}
                              </Button>
                            ))}
                            {activeDecision.relatedNeeds.map((nid) => (
                              <Tag key={nid} color="cyan">{nid}</Tag>
                            ))}
                          </Space>
                        </div>

                        <div>
                          <div className="demi-section-caption">▼ 確認先・確認操作の案</div>
                          <div style={{ fontSize:'var(--atlas-size)' }}>
                            画面: <strong>{activeDecision.verifyTargetView || '総合ビュー'}</strong> ／ 操作: {activeDecision.verifyAction || '対象仕様との整合確認'}
                          </div>
                        </div>

                        <Divider style={{ margin: '6px 0' }} />
                        <Space wrap size={6}>
                          <Button
                            size="small"
                            type="primary"
                            onClick={() => store.setEditionMode('virtual_cr_a')}
                          >
                            製品全体へ仮想適用プレビュー (Q321)
                          </Button>
                          <Button
                            size="small"
                            onClick={() => store.openSitemapPage('change_activity', 'change_proposals')}
                          >
                            全変更案を確認 (7タブ)
                          </Button>
                        </Space>
                      </Space>
                    ),
                  },
                  {
                    key: 'subitems',
                    label: `反映完了監査 (${completionAudit.reflectedCount}/${completionAudit.totalSubItems})`,
                    children: (
                      <Space direction="vertical" style={{ width: '100%' }} size={8}>
                        <Alert
                          type={completionAudit.isComplete ? 'success' : 'warning'}
                          showIcon
                          message={`Q287/Q288 判定: ${completionAudit.statusLabel}`}
                          description={
                            completionAudit.blockerSummary ||
                            '全サブ項目の仕様反映または対象外理由（Q288）が確認されています。'
                          }
                        />

                        {activeDecision.subItems.map((sub) => (
                          <Card key={sub.id} size="small" title={sub.label}>
                            <Space direction="vertical" style={{ width: '100%' }} size={4}>
                              <div style={{ fontSize:'var(--atlas-size)' }}>対象仕様: <strong>{sub.targetSpecId}</strong></div>
                              <LabeledSelect
                                size="small"
                                style={{ width: '100%' }}
                                ariaLabel={`${sub.id}の反映状態`}
                                value={sub.status}
                                onChange={(st: DecisionSubItem['status']) =>
                                  store.updateDecisionSubItem(activeDecision.id, sub.id, st, sub.rationale)
                                }
                                options={[
                                  { value: 'reflected', label: '✓ 仕様・画面へ反映済' },
                                  { value: 'partial', label: '△ 一部反映 (残件あり)' },
                                  { value: 'unreflected', label: '○ 未反映・本人評価待ち' },
                                  { value: 'undecided_metric', label: '？ 具体基準値が未決定 (Q303)' },
                                  { value: 'non_scope', label: '－ 対象外 (Q288理由必須)' },
                                ]}
                              />
                              <Input
                                size="small"
                                value={sub.rationale}
                                aria-label={`${sub.id}の根拠・対象外理由`}
                                placeholder="反映内容または対象外とした理由 (Q288)..."
                                onChange={(e) =>
                                  store.updateDecisionSubItem(activeDecision.id, sub.id, sub.status, e.target.value)
                                }
                              />
                            </Space>
                          </Card>
                        ))}
                      </Space>
                    ),
                  },
                  {
                    key: 'terminate',
                    label: '終了整理 (Q311/Q312)',
                    children: (
                      <div style={{ fontSize:'var(--atlas-size)', display: 'flex', flexDirection: 'column', gap: 6 }}>
                        <div><strong>1. 合意済判断:</strong> {store.decisions.filter((d) => d.resolutionState === 'agreed').length}件</div>
                        <div><strong>2. 評価保留 (試用検証待ち Q311):</strong> {pendingDecisions.length}件（試用待ちを合意済へ自動昇格させません）</div>
                        <div><strong>3. 派生論点:</strong> {store.derivedBranches.length}件（未統合 {store.derivedBranches.filter((b) => b.status === 'open').length}件）</div>
                        <div><strong>4. 未決・残課題:</strong> {activeDecision.remainingIssue || '本人による実対話確認'}</div>
                      </div>
                    ),
                  },
                ]}
              />
            </div>
          </div>
        </Splitter.Panel>
      </Splitter>

      {/* Q302 Batch Multi-Question Adoption Modal */}
      <Modal
        open={batchModalOpen}
        onCancel={() => setBatchModalOpen(false)}
        title="複数質問の推奨案を選択して一括採用 (Q302 AA準拠)"
        onOk={() => {
          store.batchAdoptDecisions(batchCheckedIds);
          message.success(`${batchCheckedIds.length}件の保留論点を合意済へ更新しました`);
          setBatchModalOpen(false);
        }}
        okText="選択した推奨案を一括採用"
        cancelText="キャンセル"
      >
        <Checkbox.Group
          style={{ display: 'flex', flexDirection: 'column', gap: 8 }}
          value={batchCheckedIds}
          onChange={(vals) => setBatchCheckedIds(vals as string[])}
          options={pendingDecisions.map((d) => ({
            value: d.id,
            label: `${d.id}: ${d.title}`,
          }))}
        />
      </Modal>

      {/* Q308 Derived Sub-Topic Branch Modal */}
      <Modal
        open={branchModalOpen}
        onCancel={() => setBranchModalOpen(false)}
        title={`${activeDecision.id} から派生論点を分岐 (Q308 / Q343)`}
        onOk={() => {
          if (!branchTitle.trim()) return;
          store.createDerivedBranch(activeDecision.id, branchTitle, branchQuestion || branchTitle);
          setBranchTitle('');
          setBranchQuestion('');
          setBranchModalOpen(false);
        }}
        okText="派生論点を作成"
        cancelText="キャンセル"
      >
        <Space direction="vertical" style={{ width: '100%' }} size={8}>
          <Input
            placeholder="派生論点のタイトル (例: 機密情報のクリップボード持ち出し制御)..."
            aria-label="派生論点タイトル"
            value={branchTitle}
            onChange={(e) => setBranchTitle(e.target.value)}
          />
          <Input.TextArea
            rows={3}
            placeholder="確認したい具体的な問い..."
            aria-label="派生論点の問い"
            value={branchQuestion}
            onChange={(e) => setBranchQuestion(e.target.value)}
          />
        </Space>
      </Modal>

      {/* Q310 Independent Multi-Perspective Review Modal */}
      <Modal
        open={reviewModalOpen}
        onCancel={() => setReviewModalOpen(false)}
        title={`異なる立場からの独立レビュー実行 (Q310 AA準拠) — ${activeDecision.id}`}
        onOk={runIndependentReview}
        okText="独立してレビューを実施"
        cancelText="閉じる"
      >
        <Checkbox.Group
          style={{ display: 'flex', flexDirection: 'column', gap: 6, marginBottom: 12 }}
          value={reviewLenses}
          onChange={(vals) => setReviewLenses(vals as string[])}
          options={[
            'プロダクト目的との整合性',
            '初見ユーザーの理解しやすさ',
            '品質保証・反例耐性',
            '批判的な検討',
          ]}
        />
        {reviewReport && (
          <Alert
            type="info"
            showIcon
            message="独立レビュー結果"
            description={
              <ul style={{ margin: 0, paddingLeft: 18 }}>
                {reviewReport.map((line) => <li key={line}>{line}</li>)}
              </ul>
            }
          />
        )}
      </Modal>
    </div>
  );
};
