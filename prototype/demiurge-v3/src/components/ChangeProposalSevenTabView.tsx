import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview Change Proposal 7-Tab Review, 9-Stage Activity Kanban, and External AI Delegation View.
 * Faithful to Q316 (7-tab proposal detail), Q318 (3-bucket change/preserve/forbidden contract),
 * Q320 (parallel alternatives + status quo), Q321 (product-wide virtual preview),
 * Q322 (partial checkbox approval with dependency check), Q325/Q326 (9-stage progress & Kanban),
 * and Q327 / N15 (External AI Delegation with scope checkboxes & conversation-free structured handoff).
 */

import React, { useMemo, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Descriptions,
  Input,
  message,
  Segmented,
    Space,
  Steps,
    Tag,
} from 'antd';
import {
  CheckOutlined,
  CopyOutlined,
  EyeOutlined,
  RobotOutlined,
} from '@ant-design/icons';
import { useDemiurge } from '../domain/store';
import type { SitemapPageId } from '../domain/types';
import { AccessibleTabs } from './AccessibleTabs';

export const ChangeProposalSevenTabView: React.FC<{ initialPage?: SitemapPageId }> = ({ initialPage }) => {
  const store = useDemiurge();

  const [topView, setTopView] = useState<'proposal_7tab' | 'kanban_9stage' | 'ai_delegation'>(
    initialPage === 'activity_kanban'
      ? 'kanban_9stage'
      : initialPage === 'ai_delegation_handoff'
        ? 'ai_delegation'
        : 'proposal_7tab'
  );
  const [activeProposalId, setActiveProposalId] = useState<string>(store.proposals[0]?.id ?? 'CR-313');
  const [approvalError, setApprovalError] = useState<string | null>(null);

  // Q327 External AI Delegation Permissions
  const [allowedScopes, setAllowedScopes] = useState<string[]>([
    '既存コードと設計参照の調査',
    '実装計画と設計差分の作成',
    '承認済み範囲の実装',
    '条件別テストの作成・実行',
  ]);
  const [forbiddenOverrides] = useState<string[]>([
    '合意済み仕様や受入期待値の無断緩和（Q327）',
    '人間が手編集した下書きの無断上書き（Q306）',
    '外部への機密情報送信・本番公開（Q64/Q109）',
  ]);
  const [selectedAgent, setSelectedAgent] = useState<string>('Claude Code (ローカルCLI / MCP)');
  const [extraHandoffInstruction, setExtraHandoffInstruction] = useState<string>('');

  const proposal = useMemo(
    () => store.proposals.find((p) => p.id === activeProposalId) ?? store.proposals[0],
    [activeProposalId, store.proposals]
  );

  const pendingQs = useMemo(
    () => store.decisions.filter((d) => d.resolutionState === 'pending'),
    [store.decisions]
  );

  const structuredHandoffMarkdown = useMemo(() => {
    if (!proposal) return '';
    return [
      `# Demiurge 開発活動引き継ぎ・実現依頼パッケージ (${proposal.id} / N15・Q327準拠)`,
      `- 担当エージェント: ${selectedAgent}`,
      `- 対象プロダクト: Demiurge (6ゴール・28要望・65仕様 / 正本版 v0.1)`,
      '',
      `## 1. 作業目的と成功条件 (会話履歴不要で復元された意図)`,
      `- **なぜ変更するのか**: ${proposal.whyReason}`,
      `- **何を実現するのか**: ${proposal.whatGoal}`,
      `- **成功条件**: ${proposal.successCondition}`,
      '',
      `## 2. 変更範囲・維持事項・禁止事項の3区分契約 (Q318)`,
      `### 今回変更するもの`,
      ...proposal.itemsToChange.map((x) => `- [変更] ${x}`),
      `### 今回維持するもの (回帰確認対象)`,
      ...proposal.itemsToPreserve.map((x) => `- [維持] ${x}`),
      `### 変更を許可していないもの (絶対制約)`,
      ...proposal.itemsForbiddenToChange.map((x) => `- [禁止] ${x}`),
      ...forbiddenOverrides.map((x) => `- [禁止] ${x}`),
      '',
      `## 3. 過去に検討して却下された考え方 (再提案防止 — Q166/Q329)`,
      `- **Q166 初案「プロダクト開発のためのIDE」は却下済**: 本格的なコード編集は外部IDE・Coding Agentの責務であり、Demiurge内部をコードエディタ化しないこと。`,
      `- **旧E03反例（1テスト成功の全AC配分）および旧E01反例（設計未接続による失敗件数隠蔽）は禁止**。`,
      '',
      `## 4. 今回の委任許可範囲 (Q324/Q327)`,
      ...allowedScopes.map((s) => `- [許可] ${s}`),
      '',
      `## 5. 未決・評価保留事項 (勝手に確定せず質問として戻すこと — Q303)`,
      ...proposal.undecidedMatters.map((u) => `- [未決] ${u}`),
      ...pendingQs.map((pq) => `- [評価保留 ${pq.id}] ${pq.title}`),
      extraHandoffInstruction.trim() ? `\n## 6. 追加指示\n- ${extraHandoffInstruction.trim()}` : '',
    ]
      .filter(Boolean)
      .join('\n');
  }, [allowedScopes, extraHandoffInstruction, forbiddenOverrides, pendingQs, proposal, selectedAgent]);

  if (!proposal) return null;

  return (
    <div className="demi-proposal-root" aria-label="変更提案7タブ・活動管理・AI委任ワークスペース">
      <div className="demi-flow-toolbar">
        <Space wrap size={8}>
          <Segmented
            size="small"
            value={topView}
            onChange={(v) => setTopView(v as typeof topView)}
            options={[
              { label: '変更提案 7タブ詳細・部分承認 (Q316/Q322)', value: 'proposal_7tab' },
              { label: '開発活動カンバン・9段階進捗 (Q325/Q326)', value: 'kanban_9stage' },
              { label: '外部AIへの実現依頼・引き継ぎ (Q327/N15)', value: 'ai_delegation' },
            ]}
          />

          <LabeledSelect ariaLabel="項目を選択"
            size="small"
            value={proposal.id}
            onChange={(id) => {
              setActiveProposalId(id);
              setApprovalError(null);
            }}
            style={{ width: 320 }}
            aria-label="対象変更提案の選択"
            options={store.proposals.map((p) => ({
              value: p.id,
              label: `${p.id} [${p.kanbanStage}]: ${p.title.slice(0, 22)}…`,
            }))}
          />
        </Space>
      </div>

      {topView === 'proposal_7tab' && (
        <div className="demi-proposal-body" tabIndex={0}>
          <div className="demi-proposal-banner">
            <div>
              <Space size={6}>
                <Tag color="blue">{proposal.id}</Tag>
                <Tag color="processing">{proposal.kanbanStage}</Tag>
              </Space>
              <h2 style={{ margin: '4px 0 0', fontSize: 16 }}>{proposal.title}</h2>
            </div>
            <Space wrap size={6}>
              <Button
                size="small"
                icon={<EyeOutlined />}
                type={store.editionMode === 'virtual_cr_a' ? 'primary' : 'default'}
                onClick={() =>
                  store.setEditionMode(
                    proposal.id === 'CR-001' ? 'virtual_cr_b' : 'virtual_cr_a'
                  )
                }
              >
                変更後を製品全体で仮想確認 (Q321)
              </Button>
              <Button
                size="small"
                icon={<RobotOutlined />}
                onClick={() => setTopView('ai_delegation')}
              >
                外部AIへ実現を依頼 (Q327)
              </Button>
            </Space>
          </div>

          {approvalError && (
            <Alert
              type="error"
              showIcon
              closable
              onClose={() => setApprovalError(null)}
              style={{ marginBottom: 10 }}
              message={approvalError}
            />
          )}

          {/* Q316 Exact 7-Tab Proposal Structure */}
          <AccessibleTabs
            size="small"
            items={[
              {
                key: 'overview',
                label: '1. 概要 (Q316)',
                children: (
                  <Space direction="vertical" style={{ width: '100%' }} size={10}>
                    <Descriptions size="small" column={1} bordered>
                      <Descriptions.Item label="なぜ変更するのか">{proposal.whyReason}</Descriptions.Item>
                      <Descriptions.Item label="何を実現するのか">{proposal.whatGoal}</Descriptions.Item>
                      <Descriptions.Item label="何をもって成功とするのか">{proposal.successCondition}</Descriptions.Item>
                      <Descriptions.Item label="何が未決定なのか (Q316)">
                        {proposal.undecidedMatters.join(' ／ ')}
                      </Descriptions.Item>
                    </Descriptions>

                    {/* Q318 3-Bucket Contract: Change / Preserve / Forbidden */}
                    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 10 }}>
                      <Card size="small" title="＋ 今回変更するもの (Q318)">
                        <ul className="demi-compact-ul">
                          {proposal.itemsToChange.map((x) => <li key={x}>{x}</li>)}
                        </ul>
                      </Card>
                      <Card size="small" title="＝ 今回維持するもの (回帰保護)">
                        <ul className="demi-compact-ul">
                          {proposal.itemsToPreserve.map((x) => <li key={x}>{x}</li>)}
                        </ul>
                      </Card>
                      <Card size="small" title="× 変更を許可していないもの (禁止)">
                        <ul className="demi-compact-ul">
                          {proposal.itemsForbiddenToChange.map((x) => <li key={x}>{x}</li>)}
                        </ul>
                      </Card>
                    </div>
                  </Space>
                ),
              },
              {
                key: 'deltas',
                label: `2. 変更内容・部分承認 (${proposal.deltas.length}件 Q322)`,
                children: (
                  <Space direction="vertical" style={{ width: '100%' }} size={10}>
                    <Alert
                      type="info"
                      showIcon
                      message="Q322 項目単位の部分承認と依存検査"
                      description="採用する変更項目のみにチェックを入れて承認できます。前提項目を外して矛盾が生じる場合は確定前に警告します。承認された仕様は @revision+1 に進み、既存の合格状態は自動的に「再検証待ち」へ遷移します（Q35）。"
                    />
                    {proposal.deltas.map((dlt) => (
                      <Card
                        key={dlt.id}
                        size="small"
                        title={
                          <Checkbox
                            checked={dlt.approved}
                            onChange={(e) =>
                              store.toggleProposalDeltaApproval(proposal.id, dlt.id, e.target.checked)
                            }
                          >
                            <strong>{dlt.fieldLabel}</strong>
                            {dlt.dependsOnDeltaId && (
                              <Tag color="purple" style={{ marginLeft: 8 }}>前提依存: {dlt.dependsOnDeltaId}</Tag>
                            )}
                          </Checkbox>
                        }
                        extra={
                          <Button size="small" onClick={() => store.selectEntity('spec', dlt.specId)}>
                            {dlt.specId} を開く
                          </Button>
                        }
                      >
                        <div className="demi-diff-pair">
                          <div className="demi-diff-before">
                            <strong>変更前 (現行):</strong> {dlt.beforeText}
                          </div>
                          <div className="demi-diff-after">
                            <strong>変更後 (提案):</strong> {dlt.afterText}
                          </div>
                        </div>
                      </Card>
                    ))}
                    <div>
                      <Button
                        type="primary"
                        icon={<CheckOutlined />}
                        onClick={() => {
                          const res = store.applyApprovedProposalDeltas(proposal.id);
                          if (res.blockedReason) {
                            setApprovalError(res.blockedReason);
                          } else {
                            setApprovalError(null);
                            message.success(`${res.appliedCount}件の変更を正式承認し、対象仕様を新リビジョン（再検証待ち）へ更新しました`);
                          }
                        }}
                      >
                        チェックした変更項目を部分承認して新リビジョン確定
                      </Button>
                    </div>
                  </Space>
                ),
              },
              {
                key: 'impact',
                label: '3. 影響範囲 (Q319)',
                children: (
                  <Descriptions size="small" column={1} bordered>
                    <Descriptions.Item label="直接更新される仕様">
                      {proposal.deltas.map((d) => d.specId).join(', ')}
                    </Descriptions.Item>
                    <Descriptions.Item label="影響を受ける利用者要望 (Needs)">
                      {proposal.affectedNeedIds.map((nid) => (
                        <Button
                          key={nid}
                          size="small"
                          style={{ marginRight: 6 }}
                          onClick={() => store.selectEntity('need', nid)}
                        >
                          {nid}
                        </Button>
                      ))}
                    </Descriptions.Item>
                    <Descriptions.Item label="根拠および再確認対象の意思決定">
                      {proposal.relatedDecisionIds.map((qid) => (
                        <Button
                          key={qid}
                          size="small"
                          style={{ marginRight: 6 }}
                          onClick={() => {
                            store.selectEntity('decision', qid);
                            store.openSitemapPage('discussion_decision', 'grilling_workspace');
                          }}
                        >
                          {qid}
                        </Button>
                      ))}
                    </Descriptions.Item>
                  </Descriptions>
                ),
              },
              {
                key: 'alternatives',
                label: '4. 代替案比較 (3案並列 Q320)',
                children: (
                  <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 10 }}>
                    <Card size="small" title="推奨案A (本提案)" extra={<Tag color="blue">推奨</Tag>}>
                      <p style={{ fontSize:'var(--atlas-size)' }}>{proposal.whatGoal}</p>
                      <div style={{ fontSize:'var(--atlas-size)' }}><strong>成功基準:</strong> {proposal.successCondition}</div>
                    </Card>
                    <Card size="small" title={proposal.alternativeBTitle} extra={<Tag>代替案B</Tag>}>
                      <p style={{ fontSize:'var(--atlas-size)' }}>{proposal.alternativeBSummary}</p>
                    </Card>
                    <Card size="small" title="案C: 現状維持 (変更しない)" extra={<Tag color="warning">比較基準</Tag>}>
                      <p style={{ fontSize:'var(--atlas-size)' }}><strong>残存する課題:</strong> {proposal.statusQuoRisk}</p>
                    </Card>
                  </div>
                ),
              },
              {
                key: 'discussion',
                label: '5. 議論リンク',
                children: (
                  <div>
                    <p style={{ fontSize:'var(--atlas-size)' }}>この変更提案を形成した Grilling 議論へ直接戻れます。</p>
                    <Space wrap>
                      {proposal.relatedDecisionIds.map((qid) => (
                        <Button
                          key={qid}
                          onClick={() => {
                            store.selectEntity('decision', qid);
                            store.openSitemapPage('discussion_decision', 'grilling_workspace');
                          }}
                        >
                          {qid} のGrilling議論を開く
                        </Button>
                      ))}
                    </Space>
                  </div>
                ),
              },
              {
                key: 'progress',
                label: '6. 実現状況 (9段階 Q325)',
                children: (
                  <Steps
                    size="small"
                    current={5}
                    items={[
                      { title: '目的合意', description: proposal.progress.purposeAgreed ? '✓ 合意済' : '未了' },
                      { title: '体験検討', description: proposal.progress.uxReviewed },
                      { title: '要件具体化', description: proposal.progress.reqDetailed },
                      { title: '仕様確定', description: proposal.progress.specFinalized },
                      { title: '設計・実装', description: proposal.progress.implemented },
                      { title: '条件別検証', description: proposal.progress.verified },
                      { title: '提供・成果評価', description: proposal.progress.outcomeEvaluated ? '評価済' : '実運用評価待ち (Q328)' },
                    ]}
                  />
                ),
              },
              {
                key: 'history',
                label: '7. 経緯の再現 (Q329)',
                children: (
                  <Descriptions size="small" column={1} bordered>
                    <Descriptions.Item label="現在の方針に至った経緯">
                      初期試作の開発活動偏重 → 初見での全体像・操作所在不明の指摘 → Q166での非IDE再定義 → Q236〜Q370のAA骨格策定 → Q378での専用業務部品・4図統合。
                    </Descriptions.Item>
                    <Descriptions.Item label="再検討する条件">
                      外部IDEやMCP連携だけでは解決できない課題が実運用で実証され、かつ製品の主目的（共通理解と意思決定支援）を損なわないことが確認された場合。
                    </Descriptions.Item>
                  </Descriptions>
                ),
              },
            ]}
          />
        </div>
      )}

      {topView === 'kanban_9stage' && (
        <div className="demi-proposal-body" tabIndex={0}>
          <h2 style={{ marginTop: 0, fontSize: 16 }}>開発・検討活動カンバン (Q326 AA準拠: 検討中 / 判断待ち / 実現中 / 評価待ち)</h2>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 10 }}>
            {(['検討中', '判断待ち', '実現中', '評価待ち'] as const).map((stage) => (
              <Card key={stage} size="small" title={stage}>
                {stage === '検討中' && (
                  <Card
                    size="small"
                    hoverable
                    onClick={() => store.openSitemapPage('discussion_decision', 'grilling_workspace')}
                  >
                    <strong>Round 22-C 保留論点 (Q365〜Q371)</strong>
                    <div style={{ fontSize:'var(--atlas-size)', marginTop: 4 }}>総合ビューの初期粒度・列×接続線評価</div>
                  </Card>
                )}
                {store.proposals
                  .filter((p) => p.kanbanStage === stage)
                  .map((p) => (
                    <Card
                      key={p.id}
                      size="small"
                      hoverable
                      style={{ marginBottom: 8 }}
                      onClick={() => {
                        setActiveProposalId(p.id);
                        setTopView('proposal_7tab');
                      }}
                    >
                      <Tag color="blue">{p.id}</Tag>
                      <div style={{ fontWeight: 700, marginTop: 4 }}>{p.title}</div>
                      <div style={{ fontSize:'var(--atlas-size)', opacity: 0.8, marginTop: 4 }}>変更項目 {p.deltas.length}件</div>
                    </Card>
                  ))}
                {stage === '評価待ち' && (
                  <Card
                    size="small"
                    hoverable
                    onClick={() => store.openSitemapPage('quality_outcome', 'ux_first_time_eval')}
                  >
                    <strong>Q347 初見UX評価 12課題</strong>
                    <div style={{ fontSize:'var(--atlas-size)', marginTop: 4 }}>AI完遂済・人間本人による初見評価待ち</div>
                  </Card>
                )}
              </Card>
            ))}
          </div>
        </div>
      )}

      {topView === 'ai_delegation' && (
        <div className="demi-proposal-body" tabIndex={0}>
          <h2 style={{ marginTop: 0, fontSize: 16 }}>
            外部Coding Agentへの実現依頼・会話履歴不要の構造化引き継ぎ生成 (Q327 AA / N15 / SP-15b)
          </h2>
          <div style={{ display: 'grid', gridTemplateColumns: '340px 1fr', gap: 12 }}>
            <Card size="small" title="委任範囲と担当AIの指定 (Q324 / Q327)">
              <Space direction="vertical" style={{ width: '100%' }} size={8}>
                <div>
                  <div className="demi-section-caption">担当エージェント</div>
                  <LabeledSelect ariaLabel="項目を選択"
                    size="small"
                    style={{ width: '100%' }}
                    value={selectedAgent}
                    onChange={(v) => setSelectedAgent(v)}
                    options={[
                      { value: 'Claude Code (ローカルCLI / MCP)', label: 'Claude Code (ローカルCLI / MCP)' },
                      { value: 'Codex CLI (ローカル作業ツリー)', label: 'Codex CLI (ローカル作業ツリー)' },
                      { value: 'Gemini Coding Agent', label: 'Gemini Coding Agent' },
                    ]}
                  />
                </div>

                <div>
                  <div className="demi-section-caption">許可する委任範囲 (Q327)</div>
                  <Checkbox.Group
                    style={{ display: 'flex', flexDirection: 'column', gap: 6 }}
                    value={allowedScopes}
                    onChange={(vals) => setAllowedScopes(vals as string[])}
                    options={[
                      '既存コードと設計参照の調査',
                      '実装計画と設計差分の作成',
                      '承認済み範囲の実装',
                      '条件別テストの作成・実行',
                    ]}
                  />
                </div>

                <div>
                  <div className="demi-section-caption">追加の個別指示 (任意)</div>
                  <Input.TextArea
                    rows={2}
                    placeholder="対象ブランチ名や重点確認ファイル..."
                    value={extraHandoffInstruction}
                    onChange={(e) => setExtraHandoffInstruction(e.target.value)}
                  />
                </div>

                <Button
                  type="primary"
                  block
                  icon={<CopyOutlined />}
                  onClick={() => {
                    try {
                      navigator.clipboard.writeText(structuredHandoffMarkdown);
                    } catch {
                      const ta = document.createElement('textarea');
                      ta.value = structuredHandoffMarkdown;
                      document.body.appendChild(ta);
                      ta.select();
                      document.execCommand('copy');
                      document.body.removeChild(ta);
                    }
                    message.success('構造化引き継ぎパッケージをクリップボードへコピーしました');
                  }}
                >
                  引き継ぎ文書をコピーして外部AIへ渡す
                </Button>
              </Space>
            </Card>

            <Card size="small" title="生成された構造化引き継ぎパッケージ (チャット履歴ゼロで目的・却下理由・禁止範囲を復元)">
              <pre className="demi-handoff-pre">{structuredHandoffMarkdown}</pre>
            </Card>
          </div>
        </div>
      )}
    </div>
  );
};
