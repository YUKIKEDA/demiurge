import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview Specialized AA Document & Detail Sheets:
 *  1. ProductOverviewHybridView (`Q249-D` Hybrid Overview, `T05` Briefing, `Q254` 8-Step Guide, `Q255` Incomplete Info, Strategy/Non-Scope `Q166`)
 *  2. DecisionLedgerAuditView (`Q1〜Q378` Full Ledger with Verbatim AA Diagrams & `Q281/Q287/Q288` Sub-item Completion Audit)
 *  3. EntityDetailSevenTabSheet (`Q271` 7-Tab Entity Sheet + `Q284` Actionable Suggestions + `Q274` Vertical Purpose Lineage + `Q280` 4-Version Compare)
 *  4. DomainOverviewSheet (`Q238-D` Top-Level Domain Summary Sheet)
 *  5. AdminAndSettingsView (`Q244` All Features Directory, `Q87` JSON/TSV Import/Export, `Q109/Q313` HTTPS LLM API Settings)
 */

import React, { useMemo, useState } from 'react';
import { Alert, Button, Card, Descriptions, Input, message, Space, Steps, Table, Tag } from 'antd';
import { SITEMAP_DOMAINS } from '../domain/catalogLoader';
import {
  computeSeparatedFourRates,
  computeSpecCompleteness,
  computeSpecSixStage,
  DESIGN_LINK_LABELS,
  evaluateDecisionCompletion,
  PROVENANCE_LABELS,
  SIX_STAGE_META,
} from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { EntityKind, SitemapDomainId, SitemapPageId } from '../domain/types';
import { AccessibleTabs } from './AccessibleTabs';

export const ProductOverviewHybridView: React.FC<{ pageId?: SitemapPageId }> = () => {
  const store = useDemiurge();
  const specs = store.activeSpecs.filter((x) => !x.isSimulated);
  const rates = computeSeparatedFourRates(specs);
  const [expanded, toggle] = useState(() => sessionStorage.getItem('overview.goal') ?? '');
  React.useEffect(() => {
    sessionStorage.setItem('overview.goal', expanded);
  }, [expanded]);
  function explore(goal: string, shortfall = false) {
    store.setSearchQuery('');
    store.setGoalFilter(goal);
    store.setFocusFilter(shortfall ? 'passed_shortfall' : 'all');
    if (shortfall) store.openSitemapPage('capability_spec', 'specifications_list');
    else store.openSitemapPage('overview', 'product_map');
  }
  return (
    <div className="demi-doc-scroll">
      <article className="catalog-overview">
        <h1>
          Demiurge　<span className="overview-sub">プロダクトの存在目的</span>
        </h1>
        <p>作りたいものをAIと相談し、合意した仕様とテスト結果を一緒にたどれるのが Demiurge です。</p>
        <blockquote>
          たとえば「ログインに5回失敗したらロックし、30分後に解除する」という依頼。ロックのテストだけが通っても、解除を確かめるまで未検証の条件が残ります。担当が替わっても、次に何を試すかがわかります。
        </blockquote>
        <h2>どこから調べますか</h2>
        <p></p>
        <div className="overview-route">
          <Button onClick={() => store.openSitemapPage('experience', 'journey_eight')}>
            相談から引き継ぎまでの体験
          </Button>
          <Button onClick={() => explore('ALL')}>プロダクトマップを開く</Button>
          <Button onClick={() => store.openSitemapPage('quality_outcome', 'quality_gates')}>
            品質を確認
          </Button>
        </div>
        <div className="overview-total">
          <b>
            試作データ　{rates.passed} / {rates.total} 仕様が適合
          </b>
          <button className="record-link" onClick={() => explore('ALL', true)}>
            適合しても成果未達　{rates.passedButOutcomeShortfall}件を調べる →
          </button>
        </div>
        <p>
          仕様適合はテストで期待どおりに動いたこと、成果達成は利用者の課題が解決したことを示します。ゴールを開くと要望と仕様を確認できます。
        </p>
        <table className="overview-goals">
          <thead>
            <tr>
              <th>ゴールと成功条件</th>
              <th>要望</th>
              <th>仕様適合</th>
              <th>適合・成果未達</th>
            </tr>
          </thead>
          <tbody>
            {store.goals.map((g) => {
              const rows = specs.filter((x) => x.goalId === g.id);
              const metrics = computeSeparatedFourRates(rows);
              const open = expanded === g.id;
              return (
                <React.Fragment key={g.id}>
                  <tr>
                    <td>
                      <button
                        className="record-link"
                        aria-expanded={open}
                        onClick={() => toggle(open ? '' : g.id)}
                      >
                        {open ? '▾' : '▸'}　{g.id}　{g.title}
                      </button>
                      <div className="overview-sub">{g.outcomeQuestion}</div>
                    </td>
                    <td>
                      <button className="record-link" onClick={() => explore(g.id)}>
                        {g.needIds.length}件 ↗
                      </button>
                    </td>
                    <td>
                      {metrics.passed} / {rows.length}
                      <progress value={metrics.passed} max={rows.length || 1} />
                    </td>
                    <td>
                      {metrics.passedButOutcomeShortfall ? (
                        <button className="record-link" onClick={() => explore(g.id, true)}>
                          {metrics.passedButOutcomeShortfall}件 →
                        </button>
                      ) : (
                        '0件'
                      )}
                    </td>
                  </tr>
                  {open && (
                    <tr>
                      <td colSpan={4}>
                        <div className="overview-path overview-labels">
                          <b>利用者と課題</b>
                          <b>成功条件</b>
                          <b>操作と仕様</b>
                        </div>
                        {store.needs
                          .filter((n) => n.goalId === g.id)
                          .map((n) => (
                            <div className="overview-path" key={n.id}>
                              <div>
                                <button
                                  className="record-link"
                                  onClick={() => store.selectEntity('need', n.id)}
                                >
                                  {n.id}　{n.stakeholder}
                                </button>
                                <div>{n.pain}</div>
                              </div>
                              <div>{n.successCriterion}</div>
                              <div>
                                {rows
                                  .filter((r) => r.needId === n.id)
                                  .map((r) => (
                                    <button
                                      key={r.id}
                                      className="record-link"
                                      onClick={() => store.selectEntity('spec', r.id)}
                                    >
                                      {r.id}　{r.userAction}
                                    </button>
                                  ))}
                              </div>
                            </div>
                          ))}
                      </td>
                    </tr>
                  )}
                </React.Fragment>
              );
            })}
          </tbody>
        </table>
      </article>
    </div>
  );
};
export const DecisionLedgerAuditView: React.FC = () => {
  const store = useDemiurge();
  const [search, setSearch] = useState('');
  const [filterKind, setFilterKind] = useState<'ALL' | 'PENDING' | 'INCOMPLETE' | 'WITH_AA'>('ALL');

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return store.decisions
      .map((d) => ({ dec: d, audit: evaluateDecisionCompletion(d) }))
      .filter(({ dec, audit }) => {
        if (filterKind === 'PENDING' && dec.resolutionState !== 'pending') return false;
        if (filterKind === 'INCOMPLETE' && audit.isComplete) return false;
        if (filterKind === 'WITH_AA' && !dec.aaDiagram) return false;
        if (q) {
          const hay =
            `${dec.id} ${dec.title} ${dec.topic} ${dec.originKind} ${dec.directRefs.join(' ')} ${dec.candidateRefs.join(' ')}`.toLowerCase();
          if (!hay.includes(q)) return false;
        }
        return true;
      });
  }, [filterKind, search, store.decisions]);

  return (
    <div
      className="demi-doc-scroll"
      tabIndex={0}
      aria-label="Q1〜Q389 意思決定台帳とサブ項目反映監査 (Q281 / Q287 / Q288)"
    >
      <Card
        size="small"
        title="Q1〜Q389 意思決定台帳・AA原図逆引き・サブ項目反映完了監査 (Q281 / Q287 / Q288)"
        extra={
          <Space wrap>
            <LabeledSelect
              ariaLabel="項目を選択"
              size="small"
              value={filterKind}
              onChange={(v) => setFilterKind(v)}
              style={{ width: 210 }}
              options={[
                { value: 'ALL', label: `全意思決定 (${store.decisions.length}問)` },
                { value: 'PENDING', label: '評価保留のみ (Q365〜Q371)' },
                { value: 'INCOMPLETE', label: '一部未反映・残件あり (Q287)' },
                { value: 'WITH_AA', label: '原文AA図付きのみ (223問)' },
              ]}
            />
            <Input.Search
              size="small"
              allowClear
              placeholder="Q番号・見出し・SP番号で検索..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              style={{ width: 220 }}
            />
          </Space>
        }
      >
        <p>
          Q1〜378 は原文記録、Q379〜389
          は合意要旨です。反映は仕様への対応状況を示します。実装の動作と利用者成果は別途確認が必要です。
        </p>
        <Table
          size="small"
          pagination={{ pageSize: 14, showSizeChanger: false }}
          dataSource={rows.map((r) => ({ ...r.dec, audit: r.audit, key: r.dec.id }))}
          onRow={(rec) => ({
            onClick: () => store.selectEntity('decision', rec.id),
            onDoubleClick: () => {
              store.selectEntity('decision', rec.id);
              store.openSitemapPage('discussion_decision', 'grilling_workspace');
            },
            style: { cursor: 'pointer' },
          })}
          columns={[
            { title: '番号', dataIndex: 'id', width: 72, render: (v: string) => <strong>{v}</strong> },
            {
              title: '論点 (ダブルクリックでGrilling 3カラム・AA原図を開く)',
              dataIndex: 'title',
              render: (v: string, rec) => (
                <div>
                  <strong>{v}</strong>
                  {rec.aaDiagram && (
                    <Tag color="purple" style={{ marginLeft: 6 }}>
                      AA原図有
                    </Tag>
                  )}
                  <div style={{ fontSize: 'var(--atlas-size)', opacity: 0.78 }}>{rec.topic}</div>
                </div>
              ),
            },
            { title: '出所区分', dataIndex: 'originKind', width: 105 },
            {
              title: '関連仕様 (直接/候補)',
              key: 'refs',
              width: 175,
              render: (_, rec) => (
                <Space wrap size={2}>
                  {rec.directRefs.map((s) => (
                    <Tag color="blue" key={s}>
                      {s}
                    </Tag>
                  ))}
                  {rec.candidateRefs.map((s) => (
                    <Tag key={s}>候補:{s}</Tag>
                  ))}
                </Space>
              ),
            },
            {
              title: '仕様への反映 (Q287)',
              key: 'audit',
              width: 160,
              render: (_, rec) => (
                <Tag
                  color={
                    rec.audit.statusLabel === '反映完了'
                      ? 'success'
                      : rec.audit.statusLabel === '評価保留'
                        ? 'warning'
                        : 'processing'
                  }
                >
                  {rec.audit.statusLabel} ({rec.audit.reflectedCount}/{rec.audit.totalSubItems})
                </Tag>
              ),
            },
            {
              title: '操作',
              key: 'act',
              width: 115,
              render: (_, rec) => (
                <Button
                  size="small"
                  onClick={(e) => {
                    e.stopPropagation();
                    store.selectEntity('decision', rec.id);
                    store.openSitemapPage('discussion_decision', 'grilling_workspace');
                  }}
                >
                  議論・AA表示
                </Button>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
};

export const EntityDetailSevenTabSheet: React.FC<{ entityKind: EntityKind; entityId: string }> = ({
  entityKind,
  entityId,
}) => {
  const store = useDemiurge();

  const spec = entityKind === 'spec' ? store.activeSpecs.find((s) => s.id === entityId) : undefined;
  const need =
    entityKind === 'need'
      ? store.needs.find((n) => n.id === entityId)
      : spec
        ? store.needs.find((n) => n.id === spec.needId)
        : undefined;
  const goal =
    entityKind === 'goal'
      ? store.goals.find((g) => g.id === entityId)
      : need
        ? store.goals.find((g) => g.id === need.goalId)
        : undefined;
  const decision = entityKind === 'decision' ? store.decisions.find((d) => d.id === entityId) : undefined;

  // Build Q284 proactive warnings & recommended actions
  const proactiveAlerts: { level: '重要' | '注意' | '参考'; text: string }[] = [];
  if (spec) {
    if (spec.verification === 'failed') {
      proactiveAlerts.push({
        level: '重要',
        text: '条件別検証で不適合が記録されています。提供阻止要因となります。',
      });
    }
    if (spec.designLink !== 'linked') {
      proactiveAlerts.push({
        level: '重要',
        text: '設計・実装モジュールとの接続が未確認または乖離しています（E01独立監視）。',
      });
    }
    if (spec.outcome === 'shortfall') {
      proactiveAlerts.push({
        level: '注意',
        text: '仕様検証とは別に、利用者の期待成果（KPI/初見評価）が未達です。',
      });
    }
    if (PROVENANCE_LABELS[spec.provenance].needsReview) {
      proactiveAlerts.push({
        level: '注意',
        text: `成立経緯が「${PROVENANCE_LABELS[spec.provenance].label}」のため人間の意図追認が必要です（Q55）。`,
      });
    }
  }

  return (
    <div className="demi-doc-scroll" tabIndex={0} aria-label="個別情報の共通7タブ詳細画面 (Q271〜Q284)">
      {/* Q284 Proactive Issues & Next Actions Banner */}
      <Card
        size="small"
        title={`${entityId} — ${spec?.title ?? need?.name ?? goal?.title ?? decision?.title ?? entityId}`}
        extra={
          <Space>
            <Button size="small" onClick={() => store.setActiveRepresentation('graph')}>
              ノードグラフで周辺関係を見る
            </Button>
            <Button
              size="small"
              type="primary"
              onClick={() => store.openSitemapPage('discussion_decision', 'grilling_workspace')}
            >
              この対象についてGrilling
            </Button>
          </Space>
        }
      >
        {proactiveAlerts.length > 0 && (
          <div style={{ marginBottom: 10, display: 'flex', flexDirection: 'column', gap: 6 }}>
            <div className="demi-section-caption">確認が必要な事項と次の行動提案 (Q284 AA準拠)</div>
            {proactiveAlerts.map((a, idx) => (
              <Alert
                key={idx}
                type={a.level === '重要' ? 'error' : 'warning'}
                showIcon
                message={`${a.level}: ${a.text}`}
              />
            ))}
          </div>
        )}

        <AccessibleTabs
          size="small"
          items={[
            {
              key: '1-overview',
              label: '1. 概要・存在理由 (Q274)',
              children: (
                <Space direction="vertical" style={{ width: '100%' }} size={10}>
                  <Card size="small" title="なぜ存在するのか — 目的から仕様までの縦経路 (Q274 AA準拠)">
                    <Steps
                      direction="vertical"
                      size="small"
                      current={spec ? 4 : need ? 2 : 1}
                      items={[
                        {
                          title: 'プロダクトの存在目的',
                          description:
                            '人間の意図を検証可能なソフトウェアとして実現し共通理解と意思決定を支援する',
                        },
                        {
                          title: `ゴール (${goal?.id ?? '-'})`,
                          description: goal ? `${goal.title} ／ 基準: ${goal.outcomeQuestion}` : '未選択',
                        },
                        {
                          title: `利用者の課題・提供価値 (${need?.id ?? '-'})`,
                          description: need
                            ? `${need.stakeholder}: ${need.pain} → ${need.successCriterion}`
                            : 'ゴール全体',
                        },
                        {
                          title: `機能要件 (${spec?.basisRef ?? need?.basisRef ?? '-'})`,
                          description: spec?.requirementText ?? need?.requirementSummary ?? '-',
                        },
                        ...(spec
                          ? [
                              {
                                title: `仕様 (${spec.id}@${spec.revision})`,
                                description: `${spec.userAction} → ${spec.systemBehavior}`,
                              },
                            ]
                          : []),
                      ]}
                    />
                  </Card>
                </Space>
              ),
            },
            {
              key: '2-ux',
              label: '2. ユーザー体験',
              children: need ? (
                <Descriptions size="small" column={1} bordered>
                  <Descriptions.Item label="対象利用者">{need.stakeholder}</Descriptions.Item>
                  <Descriptions.Item label="開始前提">{need.precondition}</Descriptions.Item>
                  <Descriptions.Item label="フロー手順一覧">
                    {store.activeSpecs
                      .filter((s) => !s.isSimulated && s.needId === need.id)
                      .map((s) => `手順${s.stepIndex} (${s.id}): ${s.userAction} → ${s.systemBehavior}`)
                      .join(' ／ ')}
                  </Descriptions.Item>
                </Descriptions>
              ) : (
                <div>関連する要望・ユーザーフローを選択すると手順が表示されます。</div>
              ),
            },
            {
              key: '3-req-spec',
              label: '3. 要件・仕様・4版比較 (Q280)',
              children: spec ? (
                <Space direction="vertical" style={{ width: '100%' }} size={10}>
                  <Card size="small" title="現在の合意版 vs 変更案A/B vs 公開中製品の並列比較 (Q280 AA準拠)">
                    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 10 }}>
                      <Card size="small" title={`現在の合意版 (${spec.id}@${spec.revision})`}>
                        {spec.systemBehavior}
                      </Card>
                      <Card size="small" title="変更提案 CR-313 / CR-001 適用案">
                        {store.proposals.flatMap((p) => p.deltas).find((d) => d.specId === spec.id)
                          ?.afterText ?? '現在この仕様に対する未承認の変更提案はありません'}
                      </Card>
                      <Card size="small" title="初期ベースライン (公開版 v0.1)">
                        {store.baselines[0]?.specStates[spec.id]?.systemBehavior ?? spec.systemBehavior}
                      </Card>
                    </div>
                  </Card>
                </Space>
              ) : (
                <div>仕様（SP-*）を開くと4版並列比較が表示されます。</div>
              ),
            },
            {
              key: '4-design',
              label: '4. 設計・実装・意味別関連 (Q277)',
              children: spec ? (
                <Descriptions size="small" column={1} bordered>
                  <Descriptions.Item label="設計モジュール">{spec.designModule}</Descriptions.Item>
                  <Descriptions.Item label="実装シンボル">{spec.implSymbol}</Descriptions.Item>
                  <Descriptions.Item label="設計接続状態 (E01)">
                    {DESIGN_LINK_LABELS[spec.designLink].label}
                  </Descriptions.Item>
                  <Descriptions.Item label="適用される横断制約">
                    {spec.constraintIds.join(', ') || '全社共通制約'}
                  </Descriptions.Item>
                  <Descriptions.Item label="関連する意思決定">
                    {spec.relatedDecisionIds.join(', ')}
                  </Descriptions.Item>
                </Descriptions>
              ) : (
                <div>仕様単位の設計モジュール対応を表示します。</div>
              ),
            },
            {
              key: '5-quality',
              label: '5. 品質・証跡',
              children: spec ? (
                (() => {
                  const six = computeSpecSixStage(spec);
                  const comp = computeSpecCompleteness(spec);
                  return (
                    <Descriptions size="small" column={1} bordered>
                      <Descriptions.Item label="6段階状態 (Q370)">
                        定義:{SIX_STAGE_META[six.definition].glyph} ／ 設計:{SIX_STAGE_META[six.design].glyph}{' '}
                        ／ 実装:{SIX_STAGE_META[six.implementation].glyph} ／ 検証:
                        {SIX_STAGE_META[six.verification].glyph} ／ 提供:{SIX_STAGE_META[six.release].glyph}{' '}
                        ／ 成果:{SIX_STAGE_META[six.outcome].glyph}
                      </Descriptions.Item>
                      <Descriptions.Item label="受入確認条件 (AC)">{spec.acceptanceTest}</Descriptions.Item>
                      <Descriptions.Item label="記述充足度 (Q173)">{comp.percent}%</Descriptions.Item>
                    </Descriptions>
                  );
                })()
              ) : (
                <div>品質ゲート画面から全件の証跡を参照できます。</div>
              ),
            },
            {
              key: '6-outcome',
              label: '6. 成果評価',
              children: need ? (
                <Descriptions size="small" column={1} bordered>
                  <Descriptions.Item label="期待する成果基準">{need.successCriterion}</Descriptions.Item>
                  <Descriptions.Item label="成果の観測方法">{need.observationMethod}</Descriptions.Item>
                </Descriptions>
              ) : (
                <div>ゴール別の成果KPIを参照してください。</div>
              ),
            },
            {
              key: '7-history',
              label: '7. 履歴・原文AA',
              children: decision?.aaDiagram ? (
                <pre className="demi-aa-pre">{decision.aaDiagram}</pre>
              ) : (
                <div>前身系譜: {spec?.supersedesIds.join(', ') || '初版 (@1)'}</div>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
};

export const DomainOverviewSheet: React.FC<{ domainId: SitemapDomainId }> = ({ domainId }) => {
  const store = useDemiurge();
  const dom = SITEMAP_DOMAINS.find((d) => d.id === domainId) ?? SITEMAP_DOMAINS[0];

  return (
    <div className="demi-doc-scroll" tabIndex={0} aria-label={`${dom.label} 領域概要シート (Q238-D)`}>
      <Card size="small" title={`${dom.label} — 領域の概要と利用可能な機能一覧 (Q238-D AA準拠)`}>
        <p style={{ marginTop: 0 }}>{dom.purpose}</p>

        <div className="demi-section-caption">
          この領域に含まれる機能・定位置ページ ({dom.pages.length}件)
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, 1fr)', gap: 10, marginBottom: 14 }}>
          {dom.pages.map((pg) => (
            <Card key={pg.id} size="small" hoverable onClick={() => store.openSitemapPage(dom.id, pg.id)}>
              <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                <strong>{pg.label}</strong>
                <Tag color="blue">{pg.qRef}</Tag>
              </div>
              <div style={{ fontSize: 'var(--atlas-size)', opacity: 0.78, marginTop: 4 }}>
                初期表示: {pg.defaultMode ?? '専用ワークスペース'}
              </div>
            </Card>
          ))}
        </div>

        <div className="demi-section-caption">この領域でできること</div>
        <ul className="demi-compact-ul">
          {dom.capabilities.map((c) => (
            <li key={c}>{c}</li>
          ))}
        </ul>
      </Card>
    </div>
  );
};

export const AdminAndSettingsView: React.FC<{ pageId?: SitemapPageId }> = ({ pageId }) => {
  const store = useDemiurge();
  const [importText, setImportText] = useState('');

  return (
    <div className="demi-doc-scroll" tabIndex={0} aria-label="全機能一覧・入出力・AI設定">
      {pageId === 'all_features_guide' && (
        <Card size="small" title="Demiurgeでできること — 全11領域・機能一覧ディレクトリ (Q244 AA準拠)">
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 10 }}>
            {SITEMAP_DOMAINS.map((dom) => (
              <Card key={dom.id} size="small" title={dom.label}>
                <p style={{ fontSize: 'var(--atlas-size)', marginTop: 0 }}>{dom.purpose}</p>
                <Space direction="vertical" size={4} style={{ width: '100%' }}>
                  {dom.pages.map((pg) => (
                    <Button
                      key={pg.id}
                      size="small"
                      block
                      style={{ textAlign: 'left' }}
                      onClick={() => store.openSitemapPage(dom.id, pg.id)}
                    >
                      {pg.label} ({pg.qRef})
                    </Button>
                  ))}
                </Space>
              </Card>
            ))}
          </div>
        </Card>
      )}

      {pageId === 'import_export' && (
        <Card size="small" title="データの完全持ち出し（エクスポート）と取り込み (Q87 / Q211)">
          <Space direction="vertical" style={{ width: '100%' }} size={10}>
            <p style={{ margin: 0, fontSize: 'var(--atlas-size)' }}>
              ベンダーロックインを防ぎ、現在の全仕様・判断反映状態・派生論点・ベースラインをポータブルJSONとして入出力できます。
            </p>
            <Space>
              <Button
                type="primary"
                onClick={() => {
                  const json = store.exportWorkspaceJson();
                  setImportText(json);
                  message.success('現在のワークスペース正本JSONを出力欄に生成しました');
                }}
              >
                現在の正本JSONを書き出す
              </Button>
              <Button
                disabled={!importText.trim()}
                onClick={() => {
                  const ok = store.importWorkspaceJson(importText);
                  if (ok) message.success('JSONからワークスペース状態を復元しました');
                  else message.error('JSON形式が不正です');
                }}
              >
                貼り付けたJSONから復元
              </Button>
            </Space>
            <Input.TextArea
              rows={10}
              aria-label="正本JSON入出力テキスト"
              value={importText}
              onChange={(e) => setImportText(e.target.value)}
              placeholder="書き出しボタンを押すか、復元するJSONをここに貼り付けてください..."
            />
          </Space>
        </Card>
      )}

      {(pageId === 'ai_provider_settings' || (!pageId && pageId !== 'all_features_guide')) && (
        <Card
          size="small"
          title="公開HTTPS LLM API接続設定 (Q109 / Q313 — APIキーはメモリのみ保持し永続保存しない)"
        >
          <Space direction="vertical" style={{ width: '100%', maxWidth: 580 }} size={8}>
            <Alert
              type="info"
              showIcon
              message="未設定時は正本データに基づくオフライン決定論アナライザで動作します。公開HTTPSのOpenAI互換エンドポイントを設定すると実AI応答に切り替わります（キーはlocalStorageへ一切書き込まれません）。"
            />
            <label className="demi-field-label" htmlFor="cfg-llm-url">
              HTTPS エンドポイント URL (`https://...` のみ)
            </label>
            <Input
              id="cfg-llm-url"
              placeholder="https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
              value={store.llmSettings.endpointUrl}
              onChange={(e) => store.setLlmSettings({ ...store.llmSettings, endpointUrl: e.target.value })}
            />
            <label className="demi-field-label" htmlFor="cfg-llm-model">
              モデル名
            </label>
            <Input
              id="cfg-llm-model"
              value={store.llmSettings.modelName}
              onChange={(e) => store.setLlmSettings({ ...store.llmSettings, modelName: e.target.value })}
            />
            <label className="demi-field-label" htmlFor="cfg-llm-key">
              APIキー (セッションメモリ内のみ)
            </label>
            <Input.Password
              id="cfg-llm-key"
              placeholder="AIza... / sk-..."
              value={store.llmSettings.apiKeyInMemory}
              onChange={(e) => store.setLlmSettings({ ...store.llmSettings, apiKeyInMemory: e.target.value })}
            />
          </Space>
        </Card>
      )}
    </div>
  );
};
