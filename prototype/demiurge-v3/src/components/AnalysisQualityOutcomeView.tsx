import type { DesignLinkStatus, VerificationStatus, OutcomeStatus } from '../domain/types';
import { Records } from './Records';
import { SITEMAP_DOMAINS } from '../domain/catalogLoader';
import { LabeledSelect } from './LabeledSelect';
/**
 * @fileoverview 7-Category Analysis, Quality Gate (Q291/Q292), CHANGE-001 & Counterexample E01 Workbench,
 * Outcome KPIs (Q294), UX First-Time Evaluation Configurator & Path-Loop Comparison (Q295/Q347),
 * Priority Simulator (Q297), and Baseline Point-in-Time Diff (Q298/Q346).
 */

import React, { useMemo, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Input,
  message,
  Radio,
  Segmented,
  Slider,
  Space,
  Statistic,
  Table,
  Tag,
} from 'antd';
import {
  computeSpecCompleteness,
  computeBaselineDiff,
  computeImprovementPriorities,
  computeSeparatedFourRates,
  DESIGN_LINK_LABELS,
  evaluateDecisionCompletion,
  OUTCOME_LABELS,
  VERIFICATION_LABELS,
} from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { HumanPriorityChoice, SitemapPageId, UxEvalScenarioItem } from '../domain/types';

const CHANGE_001_CASES = [
  {
    id: 'AC-01',
    title: 'AC-01: 条件A（5回失敗ロック）のみ検証成功、条件B（30分解除）未実行',
    condA: 'PASS (S@2検証済)',
    condB: '未検証 (UNVERIFIED)',
    legacyVerdict: '旧751877c (E03): 仕様全体 PASS (1テスト成功を全ACへ誤配分)',
    nextVerdict: 'Demiurge v3: 条件B「未検証」のため仕様全体は未完了（提供阻止）',
  },
  {
    id: 'AC-02',
    title: 'AC-02: 旧版 S@1（10分解除）の検証PASSのみ存在し S@2（30分）へ改訂',
    condA: 'PASS (無変更条件は維持)',
    condB: 'S@1 PASS → S@2「再検証待ち」',
    legacyVerdict: '旧版流用リスク: 旧リビジョンのPASSが残り合格と誤認',
    nextVerdict: 'Demiurge v3: 版不一致を検出し条件Bのみ「↻ 再検証待ち」へ遷移',
  },
  {
    id: 'AC-03',
    title: 'AC-03: 条件Bの実測が10分で解除され期待値（30分）と不一致',
    condA: 'PASS',
    condB: 'FAIL (10分で解除観測)',
    legacyVerdict: '集計率99%に埋没する懸念',
    nextVerdict: 'Demiurge v3: 「× 不適合」および提供阻止ブロッカーとして最上位警告 (Q292)',
  },
  {
    id: 'AC-04',
    title: 'AC-04: 検証環境の時刻モック障害により試験が途中異常終了',
    condA: 'PASS',
    condB: 'ERROR (実行エラー)',
    legacyVerdict: '未検証または不適合と混同',
    nextVerdict: 'Demiurge v3: 実行率には含め判定可能率から除外する4指標分離 (Q291)',
  },
  {
    id: 'AC-05',
    title: 'AC-05: 失敗中の仕様から設計参照（D-004）を切り離した瞬間 (反例E01)',
    condA: 'FAIL',
    condB: '設計参照 切断',
    legacyVerdict: '旧Trace (E01): 失敗件数が59→58へ減少し、失敗フィルタから消失',
    nextVerdict: 'Demiurge v3: 設計未接続と試験不適合を独立列で保持し失敗件数を減らさない',
  },
  {
    id: 'AC-06',
    title: 'AC-06: 技術テストは全条件PASSしたが、初見評価者が画面から解除条件を見抜けない',
    condA: 'PASS',
    condB: 'PASS (技術仕様適合)',
    legacyVerdict: 'テスト100%成功＝目的達成と誤認',
    nextVerdict: 'Demiurge v3: 仕様適合は合格、利用者成果は「▲ 成果未達」として独立計上 (Q11/Q16)',
  },
  {
    id: 'AC-07',
    title: 'AC-07: 既存コードとテストが両方AI生成で偶然一致（成立経緯不明 Q45/Q55）',
    condA: 'PASS (AI同時生成)',
    condB: 'PASS (AI同時生成)',
    legacyVerdict: '無条件で検証済み認定',
    nextVerdict: 'Demiurge v3: 「？ 合格・経緯未確認」として人間による意図追認まで分離表示',
  },
];

export const AnalysisQualityOutcomeView: React.FC<{ pageId?: SitemapPageId }> = ({ pageId }) => {
  const store = useDemiurge();

  const routes = {
    gates_4rates: 'quality_gates',
    change001_e01: 'condition_verification',
    kpis: 'outcome_kpis',
    ux_eval: 'ux_first_time_eval',
    seven_analysis: 'analysis_seven',
    priority: 'priority_simulator',
    baseline_diff: 'baselines_history',
  } as const;
  const section = Object.entries(routes).find(([, page]) => page === pageId)?.[0] ?? 'gates_4rates';
  const [activeCaseId, setActiveCaseId] = useState('AC-01');
  const [selectedBaselineId, setSelectedBaselineId] = useState(store.baselines[0]?.id ?? 'BASE-V01');
  const [newBaselineName, setNewBaselineName] = useState('');
  const [selectedScenarioId, setSelectedScenarioId] = useState('UX-02');

  const realSpecs = useMemo(() => store.activeSpecs.filter((s) => !s.isSimulated), [store.activeSpecs]);
  const rates = useMemo(() => computeSeparatedFourRates(realSpecs), [realSpecs]);

  const sp19c = useMemo(() => realSpecs.find((s) => s.id === 'SP-19c') ?? realSpecs[0], [realSpecs]);

  const activeCase = CHANGE_001_CASES.find((c) => c.id === activeCaseId) ?? CHANGE_001_CASES[0];

  const [scope, choose] = useState('');
  const pending = realSpecs.filter(
    (x) => x.verification !== 'passed' || x.outcome === 'shortfall' || x.designLink !== 'linked',
  );
  const priorityRows = useMemo(
    () => computeImprovementPriorities(realSpecs, store.priorityWeights),
    [realSpecs, store.priorityWeights],
  );

  const activeBaseline = useMemo(
    () => store.baselines.find((b) => b.id === selectedBaselineId) ?? store.baselines[0],
    [selectedBaselineId, store.baselines],
  );

  const baselineDiff = useMemo(
    () => (activeBaseline ? computeBaselineDiff(activeBaseline, realSpecs) : null),
    [activeBaseline, realSpecs],
  );

  const activeUxScenario = useMemo(
    () => store.uxScenarios.find((u) => u.id === selectedScenarioId) ?? store.uxScenarios[0],
    [selectedScenarioId, store.uxScenarios],
  );

  const decisionSummary = useMemo(() => {
    let complete = 0;
    let partial = 0;
    let pending = 0;
    for (const d of store.decisions) {
      const ev = evaluateDecisionCompletion(d);
      if (ev.statusLabel === '反映完了') complete += 1;
      else if (ev.statusLabel === '評価保留') pending += 1;
      else partial += 1;
    }
    return { complete, partial, pending };
  }, [store.decisions]);

  return (
    <div className="demi-quality-root" aria-label="品質ゲート・開発状況・成果・UX評価ワークスペース">
      <div className="demi-flow-toolbar">
        <Segmented
          size="small"
          value={section}
          onChange={(v) => {
            const id = routes[v as keyof typeof routes];
            const d = SITEMAP_DOMAINS.find((d) => d.pages.some((p) => p.id === id));
            if (d) store.openSitemapPage(d.id, id);
          }}
          options={[
            { label: '品質ゲート・4指標', value: 'gates_4rates' },
            { label: '条件別の検証例（CHANGE-001・E01）', value: 'change001_e01' },
            { label: '利用者の成果', value: 'kpis' },
            { label: '初見の操作経路', value: 'ux_eval' },
            { label: '開発状況の概要', value: 'seven_analysis' },
            { label: '改善の優先度', value: 'priority' },
            { label: '保存時点の比較', value: 'baseline_diff' },
          ]}
        />
      </div>

      <div className="demi-quality-body" tabIndex={0}>
        {/* 1. Q95 / Q291 / Q292 Release Blocker Gate & 4 Separated Rates */}
        {section === 'gates_4rates' && (
          <Space direction="vertical" style={{ width: '100%' }} size={12}>
            <Alert
              type={rates.canRelease ? 'success' : 'error'}
              showIcon
              message={
                rates.canRelease
                  ? 'リリース提供条件を満たしています'
                  : `提供不可　 提供を阻む問題 ${rates.releaseBlockerCount}件・仕様不適合 ${rates.failed}件を検出中`
              }
              description="実行した割合、合否を判定できた割合、判定できた中での適合率、全仕様での適合率を示します。利用者の成果は下の一覧で確認できます。"
            />

            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 10 }}>
              <Card size="small">
                <Statistic title="① 実行率 (Q291: 実行済/全数)" value={rates.executionRate} suffix="%" />
                <div style={{ fontSize: 'var(--atlas-size)', opacity: 0.78 }}>
                  ({rates.passed + rates.failed + rates.error} / {rates.total}件 — 実行エラー含・未検証除外)
                </div>
              </Card>
              <Card size="small">
                <Statistic title="② 判定可能率 (合否確定/全数)" value={rates.determinableRate} suffix="%" />
                <div style={{ fontSize: 'var(--atlas-size)', opacity: 0.78 }}>
                  ({rates.passed + rates.failed} / {rates.total}件 — エラー {rates.error}件・再検証{' '}
                  {rates.reverify}件除外)
                </div>
              </Card>
              <Card size="small">
                <Statistic
                  title="③ 判定済合格率 (合格/判定可能)"
                  value={rates.determinedPassRate}
                  suffix="%"
                />
                <div style={{ fontSize: 'var(--atlas-size)', opacity: 0.78 }}>
                  ({rates.passed} / {rates.passed + rates.failed}件 — 未検証を分母から除いた参考値)
                </div>
              </Card>
              <Card size="small">
                <Statistic title="④ 全件適合率 (合格/全仕様)" value={rates.fullComplianceRate} suffix="%" />
                <div style={{ fontSize: 'var(--atlas-size)', opacity: 0.78 }}>
                  ({rates.passed} / {rates.total}件 — 未検証を合格扱いしない厳密値)
                </div>
              </Card>
            </div>

            <Card size="small" title="確認が必要な仕様（未検証・再検証・不適合・設計の不足・成果未達）">
              <div className="quality38">
                <nav>
                  <button className="record-link" onClick={() => choose('')}>
                    全件（{pending.length}）
                  </button>
                  {store.goals.map((g) => (
                    <details key={g.id}>
                      <summary>
                        {g.id}　{g.title}
                      </summary>
                      {store.needs
                        .filter((n) => n.goalId === g.id)
                        .map((n) => (
                          <button
                            className="record-link"
                            aria-pressed={scope === n.id}
                            key={n.id}
                            onClick={() => choose(n.id)}
                          >
                            {n.id} {n.name}（{pending.filter((x) => x.needId === n.id).length}）
                          </button>
                        ))}
                    </details>
                  ))}
                </nav>
                <div style={{ minWidth: 0 }}>
                  <Records
                    columns={['仕様', '操作', '検証状態', '設計接続', '利用者成果']}
                    rows={pending
                      .filter((x) => !scope || x.needId === scope)
                      .map((x) => [
                        <button className="record-link" onClick={() => store.selectEntity('spec', x.id)}>
                          {x.id}@{x.revision} {x.title}
                        </button>,
                        x.userAction,
                        ...[
                          VERIFICATION_LABELS[x.verification],
                          DESIGN_LINK_LABELS[x.designLink],
                          OUTCOME_LABELS[x.outcome],
                        ].map((m) => (
                          <Tag color={m.tagColor}>
                            {m.symbol} {m.label}
                          </Tag>
                        )),
                      ])}
                  />
                </div>
              </div>
            </Card>
          </Space>
        )}

        {/* 2. CHANGE-001 Condition-Level Verification & Counterexample E01 Live Workbench */}
        {section === 'change001_e01' && (
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
            <Card size="small" title="ログインのロックと解除を別々に検証する">
              <p>条件を切り替えて、旧版で見落とした未検証や失敗を確認します。表示は試験例です。</p>
              <LabeledSelect
                ariaLabel="項目を選択"
                size="small"
                style={{ width: '100%', marginBottom: 10 }}
                value={activeCaseId}
                onChange={(v) => setActiveCaseId(v)}
                options={CHANGE_001_CASES.map((c) => ({ value: c.id, label: c.title }))}
              />
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8, marginBottom: 10 }}>
                <Card size="small" title={activeCaseId === 'AC-05' ? '試験結果' : '条件A　5回失敗でロック'}>
                  <strong>{activeCase.condA}</strong>
                </Card>
                <Card
                  size="small"
                  title={activeCaseId === 'AC-05' ? '設計との関連' : '条件B　30分後に自動解除（旧版は10分）'}
                >
                  <strong>{activeCase.condB}</strong>
                </Card>
              </div>
              <Alert type="error" showIcon message={activeCase.legacyVerdict} style={{ marginBottom: 8 }} />
              <Alert type="info" showIcon message={activeCase.nextVerdict} />
            </Card>

            <Card size="small" title="設計との関連を外しても失敗が残るか（E01）">
              <p style={{ fontSize: 'var(--atlas-size)', marginTop: 0 }}>
                旧試作 <code>Demiurge-Trace.html (f088fde0)</code>{' '}
                では、失敗中の仕様から設計参照を外すと「設計未接続」に上書きされて失敗件数が 59→58
                に減ってしまいました。下のスイッチで <code>SP-19c</code>{' '}
                の設計参照を切り離しても、全体の不適合件数（現在 <strong>{rates.failed}件</strong>
                ）が減らないことを確認できます。
              </p>

              <Space direction="vertical" style={{ width: '100%' }} size={8}>
                <div>
                  <strong>
                    対象仕様: {sp19c.id} — {sp19c.title}
                  </strong>
                </div>
                <Space wrap>
                  <span>設計接続状態:</span>
                  <Segmented
                    size="small"
                    value={sp19c.designLink}
                    onChange={(v) =>
                      store.updateSpecFields(sp19c.id, { designLink: v as DesignLinkStatus }, false)
                    }
                    options={[
                      { label: '● 設計接続済', value: 'linked' },
                      { label: '◇ 設計未接続 (D-004切断)', value: 'unlinked' },
                      { label: '≠ 設計乖離', value: 'drift' },
                    ]}
                  />
                </Space>
                <Space wrap>
                  <span>試験結果状態:</span>
                  <Segmented
                    size="small"
                    value={sp19c.verification}
                    onChange={(v) =>
                      store.updateSpecFields(sp19c.id, { verification: v as VerificationStatus }, false)
                    }
                    options={[
                      { label: '× 不適合 (T-011失敗)', value: 'failed' },
                      { label: '↻ 再検証待ち', value: 'reverify' },
                      { label: '✓ 適合', value: 'passed' },
                    ]}
                  />
                </Space>

                <Alert
                  type="info"
                  showIcon
                  message={`現在の独立集計 → 試験不適合: ${rates.failed}件 ／ 設計未接続・乖離: ${rates.designUnlinkedCount}件`}
                  description="設計参照を「未接続」に切り替えても、試験不適合カウントと不適合フィルタの両方に SP-19c が残り続けます。"
                />
              </Space>
            </Card>
          </div>
        )}

        {/* 3. Q11 / Q16 / Q294 Quantitative + Qualitative Outcome KPIs */}
        {section === 'kpis' && (
          <Card
            size="small"
            title="仕様適合と分離された利用者成果 KPI（定量計測＋定性観察 — Q10 / Q54 / Q294 AA準拠）"
          >
            <p>実運用の成果は未確認です。下表には試作データとAIによる評価が含まれます。</p>
            {store.goals
              .filter((g) => !store.outcomeKpis.some((k) => k.goalId === g.id))
              .map((g) => (
                <Button key={g.id} onClick={() => store.selectEntity('goal', g.id)}>
                  {g.id}　指標未設定
                </Button>
              ))}
            <Table
              size="small"
              pagination={false}
              dataSource={store.outcomeKpis.map((k) => ({ ...k, key: k.id }))}
              columns={[
                {
                  title: 'ゴール',
                  dataIndex: 'goalId',
                  width: 70,
                  render: (v: string) => <strong>{v}</strong>,
                },
                { title: '成果指標 (KPI)', dataIndex: 'metricName', width: 220 },
                { title: '導入前', dataIndex: 'beforeValue', width: 150 },
                { title: '試作の参考値', dataIndex: 'currentValue', width: 170 },
                { title: '目標基準', dataIndex: 'targetValue', width: 150 },
                { title: '仕様適合状況', dataIndex: 'specComplianceSummary', width: 145 },
                {
                  title: '成果判定',
                  dataIndex: 'status',
                  width: 115,
                  render: (st: OutcomeStatus) => (
                    <Tag color={OUTCOME_LABELS[st].tagColor}>
                      {OUTCOME_LABELS[st].symbol} {OUTCOME_LABELS[st].label}
                    </Tag>
                  ),
                },
                { title: '定性観察・根拠 (Q294)', dataIndex: 'qualitativeObservation' },
              ]}
            />
          </Card>
        )}

        {/* 4. Q295 / Q347 UX First-Time Evaluation Configurator & Expected vs Observed Path Loop */}
        {section === 'ux_eval' && (
          <div style={{ display: 'grid', gridTemplateColumns: '360px 1fr', gap: 12 }}>
            <Card size="small" title="初めて使う人の評価条件">
              <p>記入例です。人が迷った場所とAIがたどった経路を分けて記録します。</p>
              <Space direction="vertical" style={{ width: '100%' }} size={10}>
                <div>
                  <div className="demi-section-caption">評価課題を選択 (Q347 全12課題)</div>
                  <LabeledSelect
                    ariaLabel="項目を選択"
                    size="small"
                    style={{ width: '100%' }}
                    value={activeUxScenario.id}
                    onChange={(v) => setSelectedScenarioId(v)}
                    options={store.uxScenarios.map((u) => ({
                      value: u.id,
                      label: `${u.code}: ${u.title.slice(0, 20)}…`,
                    }))}
                  />
                </div>

                <div>
                  <div className="demi-section-caption">評価者種別 (AIの完遂で人間の達成を代替しない)</div>
                  <Radio.Group
                    size="small"
                    value={activeUxScenario.evaluatorType}
                    onChange={(e) =>
                      store.updateUxScenario(activeUxScenario.id, { evaluatorType: e.target.value })
                    }
                    options={[
                      { label: '人間 (初見)', value: 'human' },
                      { label: 'AIエージェント', value: 'ai' },
                      { label: '両方分離記録', value: 'both' },
                    ]}
                  />
                </div>

                <div>
                  <div className="demi-section-caption">評価者に渡す事前情報 (初見評価ではURLのみ)</div>
                  <Checkbox.Group
                    style={{ display: 'flex', flexDirection: 'column', gap: 4 }}
                    value={activeUxScenario.providedContext}
                    onChange={(vals) =>
                      store.updateUxScenario(activeUxScenario.id, {
                        providedContext: vals as UxEvalScenarioItem['providedContext'],
                      })
                    }
                    options={[
                      { label: '操作対象の画面 (URL)', value: 'url' },
                      { label: 'プロダクト概要説明', value: 'overview' },
                      { label: '操作マニュアル', value: 'manual' },
                      { label: '設計意図・過去の会話', value: 'history' },
                      { label: '正解となる操作手順', value: 'steps' },
                    ]}
                  />
                </div>

                <div>
                  <div className="demi-section-caption">人間本人による初見評価判定</div>
                  <LabeledSelect
                    ariaLabel="項目を選択"
                    size="small"
                    style={{ width: '100%' }}
                    value={activeUxScenario.humanFirstTimeResult}
                    onChange={(val) =>
                      store.updateUxScenario(activeUxScenario.id, { humanFirstTimeResult: val })
                    }
                    options={[
                      { value: 'untested', label: '？ 人間初見未評価 (AI完遂のみ)' },
                      { value: 'shortfall', label: '▲ 迷い・対象喪失あり (未達)' },
                      { value: 'achieved', label: '★ 誘導なしで目的達成' },
                    ]}
                  />
                </div>
              </Space>
            </Card>

            <Card size="small" title={`${activeUxScenario.code} — 想定した手順と操作例の比較`}>
              <p style={{ marginTop: 0, fontWeight: 600 }}>{activeUxScenario.title}</p>

              <div className="demi-path-compare-box">
                <div>
                  <Tag color="blue">想定経路</Tag> {activeUxScenario.expectedPath.join('  →  ')}
                </div>
                <div style={{ marginTop: 8 }}>
                  <Tag color={activeUxScenario.lostContextPoint ? 'warning' : 'success'}>操作例</Tag>{' '}
                  {activeUxScenario.observedPath.join('  →  ')}
                </div>
                {activeUxScenario.lostContextPoint && (
                  <Alert
                    style={{ marginTop: 8 }}
                    type="warning"
                    showIcon
                    message={`経路離脱・対象喪失ポイント検出: ${activeUxScenario.lostContextPoint}`}
                  />
                )}
              </div>

              <Table
                size="small"
                style={{ marginTop: 10 }}
                pagination={{ pageSize: 6, showSizeChanger: false }}
                dataSource={store.uxScenarios.map((u) => ({ ...u, key: u.id }))}
                onRow={(u) => ({
                  onClick: () => setSelectedScenarioId(u.id),
                  style: { cursor: 'pointer' },
                })}
                columns={[
                  {
                    title: '課題',
                    dataIndex: 'code',
                    width: 110,
                    render: (v: string) => <strong>{v}</strong>,
                  },
                  { title: '評価目的', dataIndex: 'title' },
                  {
                    title: 'AI自動操作',
                    dataIndex: 'aiMockCompleted',
                    width: 105,
                    render: (v: boolean) => (
                      <Tag color={v ? 'processing' : 'default'}>{v ? '完遂済' : '未実行'}</Tag>
                    ),
                  },
                  {
                    title: '人間初見評価',
                    dataIndex: 'humanFirstTimeResult',
                    width: 135,
                    render: (v: UxEvalScenarioItem['humanFirstTimeResult']) =>
                      v === 'achieved' ? (
                        <Tag color="success">★ 達成</Tag>
                      ) : v === 'shortfall' ? (
                        <Tag color="warning">▲ 未達</Tag>
                      ) : (
                        <Tag>？ 本人未実施</Tag>
                      ),
                  },
                ]}
              />
            </Card>
          </div>
        )}

        {/* 5. Q285 / Q286 7-Category Comprehensive Analysis & Q173 Completeness */}
        {section === 'seven_analysis' && (
          <Space direction="vertical" style={{ width: '100%' }} size={12}>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 10 }}>
              <Card size="small" title="1. 目的と範囲">
                <div>
                  ゴール数: <strong>6</strong> ／ 要望: <strong>28</strong>
                </div>
                <div>
                  範囲外の可能性がある仮説　{' '}
                  <strong>{store.hypotheses.filter((h) => h.nonScopeConflict).length}件</strong>
                </div>
              </Card>
              <Card size="small" title="2. 判断反映状況 (Q281/Q287)">
                <div>
                  仕様への反映完了（動作・成果は別評価）: <strong>{decisionSummary.complete}問</strong>
                </div>
                <div>
                  一部未反映: <strong>{decisionSummary.partial}問</strong> ／ 保留:{' '}
                  <strong>{decisionSummary.pending}問</strong>
                </div>
              </Card>
              <Card size="small" title="3. 品質・成立経緯 (Q55/E01)">
                <div>
                  全件適合率: <strong>{rates.fullComplianceRate}%</strong>
                </div>
                <div>
                  経緯未確認合格: <strong>{rates.passedButProvenanceUnverified}件</strong> ／ 設計未接続:{' '}
                  <strong>{rates.designUnlinkedCount}件</strong>
                </div>
              </Card>
              <Card size="small" title="4. 体験・利用者成果 (Q294)">
                <div>
                  適合・成果未達: <strong>{rates.passedButOutcomeShortfall}件</strong>
                </div>
                <div>
                  初見評価の達成例　{' '}
                  <strong>
                    {store.uxScenarios.filter((u) => u.humanFirstTimeResult === 'achieved').length}/12課題
                  </strong>
                </div>
              </Card>
              <Card size="small" title="5. 実装との対応">
                設計に接続済み　{realSpecs.filter((x) => x.designLink === 'linked').length} /{' '}
                {realSpecs.length}件<br />
                設計と乖離　{realSpecs.filter((x) => x.designLink === 'drift').length}件
              </Card>
              <Card size="small" title="6. 情報の不足">
                記述7項目のどれかが不足　
                {realSpecs.filter((x) => computeSpecCompleteness(x).percent < 100).length}件
              </Card>
              <Card size="small" title="7. 受入判断">
                人が受け入れた仕様　{realSpecs.filter((x) => x.acceptedByHuman).length} / {realSpecs.length}件
              </Card>
            </div>

            <button
              className="record-link"
              onClick={() => store.openSitemapPage('analysis', 'gaps_completeness')}
            >
              不足している記述と成果未達の一覧を開く →
            </button>
          </Space>
        )}

        {/* 6. Q297 Improvement Priority Simulator vs Human Final Decision */}
        {section === 'priority' && (
          <Card size="small" title="改善順の判断支援 — 戦略重みによる推奨順位と人間の最終決定の分離 (Q297)">
            <div
              style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 16, marginBottom: 12 }}
            >
              {(
                [
                  ['value', '提供価値・成果未達重視'],
                  ['urgency', '不適合・提供阻止緊急度'],
                  ['ease', '設計接続・着手容易性'],
                  ['uncertainty', '経緯不明・不確実性解消'],
                ] as const
              ).map(([key, label]) => (
                <div key={key}>
                  <div style={{ fontSize: 'var(--atlas-size)', fontWeight: 600 }}>
                    {label}: {store.priorityWeights[key]}
                  </div>
                  <Slider
                    min={1}
                    max={5}
                    value={store.priorityWeights[key]}
                    onChange={(val) => store.updatePriorityWeights({ ...store.priorityWeights, [key]: val })}
                  />
                </div>
              ))}
            </div>

            <Table
              size="small"
              pagination={{ pageSize: 8, showSizeChanger: false }}
              dataSource={priorityRows.slice(0, 20).map((r, i) => ({ ...r, key: r.specId, rank: i + 1 }))}
              onRow={(r) => ({
                onClick: () => store.selectEntity('spec', r.specId),
                style: { cursor: 'pointer' },
              })}
              columns={[
                {
                  title: '推奨順',
                  dataIndex: 'rank',
                  width: 70,
                  render: (v: number) => <strong>#{v}</strong>,
                },
                {
                  title: '仕様ID',
                  dataIndex: 'specId',
                  width: 90,
                  render: (v: string) => <strong>{v}</strong>,
                },
                { title: '仕様名', dataIndex: 'title', width: 220 },
                {
                  title: '優先指数',
                  dataIndex: 'score',
                  width: 85,
                  render: (v: number) => <Tag color="blue">{v}</Tag>,
                },
                {
                  title: '順位算出の理由 (Q297)',
                  dataIndex: 'reasons',
                  render: (arr: string[]) => arr.join(' ／ '),
                },
                {
                  title: '人間の最終決定 (独立保持)',
                  key: 'human',
                  width: 165,
                  render: (_, r) => (
                    <div onClick={(e) => e.stopPropagation()}>
                      <LabeledSelect
                        size="small"
                        style={{ width: '100%' }}
                        ariaLabel={`${r.specId}の人間の優先度決定`}
                        value={store.humanPriorities[r.specId] ?? '未決定'}
                        onChange={(val: HumanPriorityChoice) => store.updateHumanPriority(r.specId, val)}
                        options={['最優先着手', '次期対応', '保留・様子見', '未決定'].map((x) => ({
                          value: x,
                          label: x,
                        }))}
                      />
                    </div>
                  ),
                },
              ]}
            />
          </Card>
        )}

        {/* 7. Q298 / Q346 Baseline Point-in-Time Diff */}
        {section === 'baseline_diff' && (
          <Card size="small" title="ベースライン時点間の変化追跡 (Q298 / Q346)">
            <Space wrap style={{ marginBottom: 12 }}>
              <span>比較基準ベースライン:</span>
              <LabeledSelect
                ariaLabel="項目を選択"
                size="small"
                style={{ width: 280 }}
                value={selectedBaselineId}
                onChange={(v) => setSelectedBaselineId(v)}
                options={store.baselines.map((b) => ({
                  value: b.id,
                  label: `${b.name} (${b.capturedAt})`,
                }))}
              />
              <Input
                size="small"
                placeholder="新規ベースライン名 (例: v0.2 承認前)..."
                aria-label="新規ベースライン名称"
                style={{ width: 220 }}
                value={newBaselineName}
                onChange={(e) => setNewBaselineName(e.target.value)}
              />
              <Button
                size="small"
                type="primary"
                disabled={!newBaselineName.trim()}
                onClick={() => {
                  store.captureBaseline(newBaselineName, '手動スナップショット固定');
                  message.success(`ベースライン「${newBaselineName}」を保存しました`);
                  setNewBaselineName('');
                }}
              >
                現在をベースライン保存
              </Button>
            </Space>

            {baselineDiff && (
              <>
                <Space wrap style={{ marginBottom: 10 }}>
                  <Tag color="blue">変更された仕様: {baselineDiff.changedSpecs.length}件</Tag>
                  <Tag color="success">新規追加・分割仕様: {baselineDiff.addedSpecIds.length}件</Tag>
                  <Tag>統合アーカイブ仕様: {baselineDiff.archivedSpecIds.length}件</Tag>
                </Space>

                {baselineDiff.changedSpecs.length === 0 && baselineDiff.addedSpecIds.length === 0 ? (
                  <Alert
                    type="info"
                    showIcon
                    message={`基準「${baselineDiff.baselineName}」からの仕様差分はありません。`}
                    description="上部バーで「仮想適用: 変更案 CR-313 (Q321)」に切り替えるか、AG Grid一覧表でのセル直接編集・仕様の2分割を行うと、ここに時点間の差分がリアルタイム表示されます。"
                  />
                ) : (
                  <Table
                    size="small"
                    pagination={false}
                    dataSource={[
                      ...baselineDiff.addedSpecIds.map((id) => ({
                        key: `add-${id}`,
                        specId: id,
                        title: 'この期間に新規追加・分割された仕様',
                        revChange: '新規 @1',
                        verChange: '新規追加',
                        outChange: '未評価',
                      })),
                      ...baselineDiff.changedSpecs.map((ch) => ({
                        key: ch.specId,
                        specId: ch.specId,
                        title: ch.title,
                        revChange: `@${ch.revBefore} → @${ch.revAfter}${ch.behaviorChanged ? ' (本文改訂)' : ''}`,
                        verChange: `${VERIFICATION_LABELS[ch.verBefore].label} → ${VERIFICATION_LABELS[ch.verAfter].label}`,
                        outChange: `${OUTCOME_LABELS[ch.outcomeBefore].label} → ${OUTCOME_LABELS[ch.outcomeAfter].label}`,
                      })),
                    ]}
                    onRow={(r) => ({
                      onClick: () => store.selectEntity('spec', r.specId),
                      style: { cursor: 'pointer' },
                    })}
                    columns={[
                      {
                        title: '仕様ID',
                        dataIndex: 'specId',
                        width: 100,
                        render: (v: string) => <strong>{v}</strong>,
                      },
                      { title: '対象仕様', dataIndex: 'title' },
                      { title: 'リビジョン・記述変化', dataIndex: 'revChange', width: 170 },
                      { title: '検証状態の変化', dataIndex: 'verChange', width: 210 },
                      { title: '成果状態の変化', dataIndex: 'outChange', width: 190 },
                    ]}
                  />
                )}
              </>
            )}
          </Card>
        )}
      </div>
    </div>
  );
};
