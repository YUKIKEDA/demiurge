import { Popover } from 'antd';
/**
 * @fileoverview Region ⑤ Transverse Collapsible Bottom Auxiliary Panel (Q236, Q241),
 * Region ⑥ Status Bar (Q236), Command/Natural-Language Search Modal (Ctrl+K, Q200/Q335),
 * and Workspace Entrance Modal (Q246).
 */

import React, { useMemo, useState } from 'react';
import { Badge, Button, Card, Empty, Input, Modal, Space, Table, Tag } from 'antd';
import {
  AlertOutlined,
  BellOutlined,
  CompassOutlined,
  DownOutlined,
  ExperimentOutlined,
  FolderOpenOutlined,
  PlusCircleOutlined,
  RobotOutlined,
  UpOutlined,
} from '@ant-design/icons';
import {
  computeSeparatedFourRates,
  DESIGN_LINK_LABELS,
  OUTCOME_LABELS,
  PROVENANCE_LABELS,
  VERIFICATION_LABELS,
} from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { EntityKind } from '../domain/types';
import { AccessibleTabs } from './AccessibleTabs';

export const BottomAuxPanel: React.FC = () => {
  const store = useDemiurge();

  const realSpecs = useMemo(() => store.activeSpecs.filter((s) => !s.isSimulated), [store.activeSpecs]);
  const rates = useMemo(() => computeSeparatedFourRates(realSpecs), [realSpecs]);

  const [query, setQuery] = useState('');
  const [height, setHeight] = useState(
    () => Number(localStorage.getItem('aux.height')) || Math.round(innerHeight * 0.34),
  );
  function resize(n: number) {
    const h = Math.max(134, Math.min(Math.round(innerHeight * 0.65), n));
    setHeight(h);
    localStorage.setItem('aux.height', String(h));
  }
  const issues = useMemo(() => {
    const rows: {
      key: string;
      severity: '高 (提供阻止)' | '高' | '中';
      targetId: string;
      kind: EntityKind;
      category: string;
      detail: string;
    }[] = [];

    for (const s of realSpecs) {
      if (s.verification === 'failed' || (s.isBlocker && s.verification !== 'passed')) {
        rows.push({
          key: `fail-${s.id}`,
          severity: s.isBlocker ? '高 (提供阻止)' : '高',
          targetId: s.id,
          kind: 'spec',
          category: '仕様不適合・未検証ブロッカー',
          detail: `${s.title}: ${VERIFICATION_LABELS[s.verification].label}（設計状態: ${DESIGN_LINK_LABELS[s.designLink].label}）`,
        });
      }
      if (s.designLink !== 'linked') {
        rows.push({
          key: `dsn-${s.id}`,
          severity: '中',
          targetId: s.id,
          kind: 'spec',
          category: '設計未接続・乖離 (E01独立監視)',
          detail: `${s.title}: ${DESIGN_LINK_LABELS[s.designLink].label} — 試験結果とは別軸で計上`,
        });
      }
      if (s.verification === 'passed' && s.outcome === 'shortfall') {
        rows.push({
          key: `out-${s.id}`,
          severity: '中',
          targetId: s.id,
          kind: 'spec',
          category: '仕様適合・利用者成果未達',
          detail: `${s.title}: 検証は適合済だが、要望 ${s.needId} の利用者成果が未達`,
        });
      }
      if (s.verification === 'passed' && PROVENANCE_LABELS[s.provenance].needsReview) {
        rows.push({
          key: `prv-${s.id}`,
          severity: '中',
          targetId: s.id,
          kind: 'spec',
          category: '成立経緯未確認 (Q55)',
          detail: `${s.title}: ${PROVENANCE_LABELS[s.provenance].label}`,
        });
      }
    }
    return rows;
  }, [realSpecs]);

  const draftSpecs = useMemo(
    () => realSpecs.filter((s) => s.consensus === 'draft' || s.revision > 1),
    [realSpecs],
  );

  return (
    <section
      className={`demi-bottom-aux ${store.bottomAuxOpen ? 'is-open' : 'is-collapsed'}`}
      style={store.bottomAuxOpen ? { height, maxHeight: '65vh', position: 'relative' } : undefined}
      aria-label="下部横断補助パネル (Q241)"
    >
      {store.bottomAuxOpen && (
        <div
          className="aux-size"
          role="separator"
          aria-label="下部パネルの高さ"
          aria-valuenow={height}
          aria-valuemin={134}
          aria-valuemax={Math.round(innerHeight * 0.65)}
          tabIndex={0}
          onPointerDown={(e) => e.currentTarget.setPointerCapture(e.pointerId)}
          onPointerMove={(e) => {
            if (e.currentTarget.hasPointerCapture(e.pointerId))
              resize(e.currentTarget.parentElement!.getBoundingClientRect().bottom - e.clientY);
          }}
          onKeyDown={(e) => {
            if (['ArrowUp', 'ArrowDown'].includes(e.key)) {
              e.preventDefault();
              resize(height + (e.key === 'ArrowUp' ? 24 : -24));
            }
          }}
        />
      )}
      <div className="demi-aux-header">
        {store.bottomAuxOpen && store.bottomAuxTab === 'issues' && (
          <input
            type="search"
            aria-label="問題を絞り込む"
            placeholder="問題を絞り込む"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        )}
        <div className="demi-aux-tabstrip">
          {(
            [
              ['issues', `問題一覧 (${issues.length})`],
              ['analysis', '7軸分析サマリ'],
              ['changes', `変更・下書き (${draftSpecs.length + store.proposals.length})`],
              ['ai_jobs', `AIの活動 (${store.aiLogs.length})`],
              ['runs', `検証証跡 (${store.evidence.length})`],
              ['notes', `指摘・メモ (${store.annotations.length})`],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              className={`demi-aux-tab-btn ${store.bottomAuxOpen && store.bottomAuxTab === key ? 'is-active' : ''}`}
              onClick={() => {
                if (store.bottomAuxOpen && store.bottomAuxTab === key) {
                  store.setBottomAuxOpen(false);
                } else {
                  store.setBottomAuxTab(key);
                  store.setBottomAuxOpen(true);
                }
              }}
            >
              {label}
            </button>
          ))}
        </div>
        <div className="dock-actions">
          {store.selectedId && (
            <Button type="link" onClick={() => store.setRightInspectorOpen(true)}>
              {store.selectedId} の詳細
            </Button>
          )}
          <Popover trigger="click" placement="topRight" content={<StatusBarFooter />}>
            <Button type="text">
              <Badge status={rates.canRelease ? 'success' : 'error'} />
              <span>{rates.canRelease ? '提供可' : '提供阻止 ' + rates.releaseBlockerCount + '件'}</span>
              <span>状態・保存</span>
            </Button>
          </Popover>
          <Button
            type="text"
            size="small"
            icon={store.bottomAuxOpen ? <DownOutlined /> : <UpOutlined />}
            onClick={() => store.setBottomAuxOpen(!store.bottomAuxOpen)}
          >
            {store.bottomAuxOpen ? 'パネルを閉じる' : '横断パネルを開く'}
          </Button>
        </div>
      </div>

      {store.bottomAuxOpen && (
        <div className="demi-aux-body">
          {store.bottomAuxTab === 'issues' && (
            <Table
              size="small"
              pagination={false}
              scroll={{ y: Math.max(60, height - 105) }}
              dataSource={issues.filter((x) =>
                Object.values(x).join(' ').toLowerCase().includes(query.toLowerCase()),
              )}
              onRow={(rec) => ({
                onClick: () => store.selectEntity(rec.kind, rec.targetId),
                style: { cursor: 'pointer' },
              })}
              columns={[
                {
                  title: '重要度',
                  dataIndex: 'severity',
                  sorter: (a, b) =>
                    ['高 (提供阻止)', '高', '中'].indexOf(a.severity) -
                    ['高 (提供阻止)', '高', '中'].indexOf(b.severity),
                  width: 120,
                  render: (v: string) => (
                    <Tag color={v.includes('提供阻止') ? 'error' : v === '高' ? 'volcano' : 'warning'}>
                      {v}
                    </Tag>
                  ),
                },
                {
                  title: '対象',
                  dataIndex: 'targetId',
                  sorter: (a, b) => a.targetId.localeCompare(b.targetId),
                  width: 110,
                  render: (v: string) => <strong>{v}</strong>,
                },
                { title: '分類', dataIndex: 'category', width: 210 },
                { title: '内容 (クリックで中央ビューと連動)', dataIndex: 'detail' },
              ]}
            />
          )}

          {store.bottomAuxTab === 'analysis' && (
            <div className="demi-aux-metrics-row">
              <Tag color={rates.canRelease ? 'success' : 'error'}>
                提供判定:{' '}
                {rates.canRelease ? '提供可能' : `提供不可 (阻止ブロッカー ${rates.releaseBlockerCount}件)`}
              </Tag>
              <Tag color="blue">実行率: {rates.executionRate}%</Tag>
              <Tag color="cyan">判定可能率: {rates.determinableRate}%</Tag>
              <Tag color="green">判定済合格率: {rates.determinedPassRate}%</Tag>
              <Tag color="geekblue">
                全件適合率: {rates.fullComplianceRate}% ({rates.passed}/{rates.total})
              </Tag>
              <Tag color="warning">適合・成果未達: {rates.passedButOutcomeShortfall}件</Tag>
              <Tag color="gold">設計未接続/乖離: {rates.designUnlinkedCount}件</Tag>
              <Button
                size="small"
                type="link"
                onClick={() => store.openSitemapPage('analysis', 'analysis_seven')}
              >
                開発状況の概要をタブで開く →
              </Button>
            </div>
          )}

          {store.bottomAuxTab === 'changes' && (
            <Table
              size="small"
              pagination={false}
              scroll={{ y: Math.max(60, height - 105) }}
              dataSource={[
                ...store.proposals.map((p) => ({
                  key: p.id,
                  id: p.id,
                  kindLabel: `変更提案 (${p.kanbanStage})`,
                  summary: `${p.title} — 変更項目 ${p.deltas.length}件`,
                  onOpen: () => store.openSitemapPage('change_activity', 'change_proposals'),
                })),
                ...draftSpecs.map((s) => ({
                  key: s.id,
                  id: `${s.id}@${s.revision}`,
                  kindLabel: '直接編集下書き (Q209)',
                  summary: `${s.title}: ${s.systemBehavior.slice(0, 72)}`,
                  onOpen: () => store.selectEntity('spec', s.id),
                })),
              ]}
              onRow={(rec) => ({ onClick: rec.onOpen, style: { cursor: 'pointer' } })}
              columns={[
                { title: '識別子', dataIndex: 'id', width: 110, render: (v: string) => <strong>{v}</strong> },
                { title: '種別', dataIndex: 'kindLabel', width: 160 },
                { title: '変更概要', dataIndex: 'summary' },
              ]}
            />
          )}

          {store.bottomAuxTab === 'ai_jobs' && (
            <Table
              size="small"
              pagination={false}
              scroll={{ y: Math.max(60, height - 105) }}
              dataSource={store.aiLogs.map((a) => ({ ...a, key: a.id }))}
              columns={[
                { title: '時刻', dataIndex: 'timestamp', width: 70 },
                {
                  title: '状態',
                  dataIndex: 'status',
                  width: 96,
                  render: (v: string) => <Tag color={v === '完了' ? 'success' : 'processing'}>{v}</Tag>,
                },
                { title: '作業内容 (Q234)', dataIndex: 'title', width: 290 },
                { title: '結果・検出要約', dataIndex: 'summary' },
              ]}
            />
          )}

          {store.bottomAuxTab === 'runs' && (
            <Table
              size="small"
              pagination={false}
              scroll={{ y: Math.max(60, height - 105) }}
              dataSource={store.evidence.map((ev) => ({ ...ev, key: ev.id }))}
              onRow={(ev) => ({
                onClick: () => store.selectEntity('evidence', ev.id),
                style: { cursor: 'pointer' },
              })}
              columns={[
                { title: '証跡ID', dataIndex: 'id', width: 80, render: (v: string) => <strong>{v}</strong> },
                { title: '対象条件', dataIndex: 'criterionId', width: 95 },
                { title: '判定', dataIndex: 'verdictLabel', width: 130 },
                { title: '観測事実', dataIndex: 'observation' },
              ]}
            />
          )}

          {store.bottomAuxTab === 'notes' && (
            <Table
              size="small"
              pagination={false}
              scroll={{ y: Math.max(60, height - 105) }}
              dataSource={store.annotations.map((an) => ({ ...an, key: an.id }))}
              onRow={(an) => ({
                onClick: () => store.selectEntity(an.targetKind, an.targetId),
                style: { cursor: 'pointer' },
              })}
              columns={[
                {
                  title: '種別',
                  dataIndex: 'annotationType',
                  width: 100,
                  render: (v: string) => <Tag>{v}</Tag>,
                },
                {
                  title: '対象',
                  dataIndex: 'targetId',
                  sorter: (a, b) => a.targetId.localeCompare(b.targetId),
                  width: 110,
                  render: (v: string) => <strong>{v}</strong>,
                },
                { title: '記録内容 (Q283)', dataIndex: 'text' },
                { title: '記録日時', dataIndex: 'createdAt', width: 135 },
              ]}
            />
          )}
        </div>
      )}
    </section>
  );
};

export const StatusBarFooter: React.FC = () => {
  const store = useDemiurge();
  const realSpecs = useMemo(() => store.activeSpecs.filter((s) => !s.isSimulated), [store.activeSpecs]);
  const rates = useMemo(() => computeSeparatedFourRates(realSpecs), [realSpecs]);

  const editionText =
    store.editionMode === 'published'
      ? '公開版 v0.1'
      : store.editionMode === 'agreed'
        ? '最新合意版'
        : '仮想変更プレビュー中 (Q321)';

  return (
    <footer className="demi-statusbar" aria-label="ステータスバー (Q236)">
      <div className="demi-status-left">
        <span>
          <strong>{editionText}</strong>
        </span>
        <span className="demi-status-sep">│</span>
        <span>
          選択中: <strong>{store.selectedId || 'なし'}</strong>
        </span>
        <span className="demi-status-sep">│</span>
        <span>
          表示: <strong>{store.filteredSpecs.length}</strong> / {store.activeSpecs.length}仕様
          {store.scaleTestMode ? ' (規模試験データ含)' : ' (6ゴール・28要望)'}
        </span>
        <span className="demi-status-sep">│</span>
        <span>
          仕様適合: 全件 <strong>{rates.fullComplianceRate}%</strong> ({rates.passed}/{rates.total}) / 判定済{' '}
          <strong>{rates.determinedPassRate}%</strong>
        </span>
        <span className="demi-status-sep">│</span>
        <span>
          利用者成果(別軸): 適合・成果未達 <strong>{rates.passedButOutcomeShortfall}件</strong>
        </span>
      </div>

      <div className="demi-status-right">
        <Badge
          status={rates.canRelease ? 'success' : 'error'}
          text={rates.canRelease ? '提供ゲート通過' : `提供阻止 ${rates.releaseBlockerCount}件`}
        />
        <span className="demi-status-sep">│</span>
        <span>
          <BellOutlined /> 保存同期済
        </span>
      </div>
    </footer>
  );
};

export const CommandSearchModal: React.FC = () => {
  const store = useDemiurge();
  const [q, setQ] = useState('');

  const results = useMemo(() => {
    const term = q.trim().toLowerCase();
    const items: {
      key: string;
      kind: EntityKind;
      id: string;
      badge: string;
      title: string;
      sub: string;
      onPick: () => void;
    }[] = [];

    for (const s of store.activeSpecs.filter((x) => !x.isSimulated)) {
      const hay =
        `${s.id} ${s.needId} ${s.title} ${s.needName} ${s.stakeholder} ${s.userAction} ${s.systemBehavior}`.toLowerCase();
      if (!term || hay.includes(term)) {
        items.push({
          key: `sp-${s.id}`,
          kind: 'spec',
          id: s.id,
          badge: `仕様 ${VERIFICATION_LABELS[s.verification].symbol} / ${OUTCOME_LABELS[s.outcome].label}`,
          title: `${s.id}@${s.revision} ${s.title}`,
          sub: `${s.goalId} > ${s.needId} ${s.needName} — ${s.systemBehavior.slice(0, 68)}`,
          onPick: () => {
            store.selectEntity('spec', s.id);
            store.setCommandModalOpen(false);
          },
        });
      }
      if (items.length >= 18 && !term) break;
    }

    for (const d of store.decisions) {
      const hay = `${d.id} ${d.title} ${d.topic} ${d.background} ${d.originKind}`.toLowerCase();
      if (
        term ? hay.includes(term) : [166, 201, 211, 236, 251, 281, 291, 300, 313, 365, 378].includes(d.num)
      ) {
        items.push({
          key: `dec-${d.id}`,
          kind: 'decision',
          id: d.id,
          badge: `判断 (${d.originKind}${d.aaDiagram ? '・AA図付' : ''})`,
          title: `${d.id}: ${d.title}`,
          sub: d.topic,
          onPick: () => {
            store.selectEntity('decision', d.id);
            store.openSitemapPage('discussion_decision', 'grilling_workspace');
            store.setCommandModalOpen(false);
          },
        });
      }
      if (items.length >= 40) break;
    }

    return items.slice(0, 32);
  }, [q, store]);

  return (
    <Modal
      open={store.commandModalOpen}
      onCancel={() => store.setCommandModalOpen(false)}
      footer={null}
      width={720}
      title="統合検索・自然文逆引き・コマンド移動 (Q200 / Q335)"
    >
      <Input.Search
        autoFocus
        size="middle"
        allowClear
        placeholder="専門語彙がなくても検索可能 (例: 引き継ぎ、ロック30分、Q236、Excel、成果未達、E01)..."
        value={q}
        onChange={(e) => setQ(e.target.value)}
        style={{ marginBottom: 10 }}
      />
      {results.length === 0 ? (
        <Empty description="該当する仕様・要望・判断が見つかりません" />
      ) : (
        <div className="demi-cmd-results">
          {results.map((r) => (
            <button key={r.key} type="button" className="demi-cmd-item" onClick={r.onPick}>
              <div className="demi-cmd-item-top">
                <strong>{r.title}</strong>
                <Tag>{r.badge}</Tag>
              </div>
              <div className="demi-cmd-item-sub">{r.sub}</div>
            </button>
          ))}
        </div>
      )}
    </Modal>
  );
};

export const WorkspaceWelcomeModal: React.FC = () => {
  const store = useDemiurge();

  return (
    <Modal
      open={store.workspaceWelcomeOpen}
      onCancel={() => store.setWorkspaceWelcomeOpen(false)}
      footer={null}
      width={760}
      title="Demiurge ワークスペース入口 (Q246 AA準拠)"
    >
      <p style={{ marginTop: 0 }}>
        プロダクトの目的からユーザー体験、機能、品質、利用者成果までを一元的に理解し、次の意思決定につなげます。
      </p>

      <AccessibleTabs
        items={[
          {
            key: 'open',
            label: 'プロダクトを開く・構想する',
            children: (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 10 }}>
                <Card
                  size="small"
                  hoverable
                  onClick={() => {
                    store.openSitemapPage('overview', 'product_map');
                    store.setWorkspaceWelcomeOpen(false);
                  }}
                >
                  <Space direction="vertical" size={4}>
                    <strong>
                      <CompassOutlined /> Demiurge (自己開発正本)
                    </strong>
                    <span>6ゴール・28要望・65仕様・Q1〜Q389判断台帳（AA原図223件同梱）</span>
                  </Space>
                </Card>
                <Card
                  size="small"
                  hoverable
                  onClick={() => {
                    store.openSitemapPage('discussion_decision', 'hypothesis_modeling');
                    store.setWorkspaceWelcomeOpen(false);
                  }}
                >
                  <Space direction="vertical" size={4}>
                    <strong>
                      <PlusCircleOutlined /> 新しい要望・仮説を構想する
                    </strong>
                    <span>未整理の課題からノードを作成し既存方針（Q166等）と照合します</span>
                  </Space>
                </Card>
                <Card
                  size="small"
                  hoverable
                  onClick={() => {
                    store.openSitemapPage('admin', 'import_export');
                    store.setWorkspaceWelcomeOpen(false);
                  }}
                >
                  <Space direction="vertical" size={4}>
                    <strong>
                      <FolderOpenOutlined /> 既存資料・Excelを取り込む
                    </strong>
                    <span>JSON正本またはExcel/TSVデータから仕様を取り込みます</span>
                  </Space>
                </Card>
              </div>
            ),
          },
          {
            key: 'capabilities',
            label: 'Demiurgeでできること (Q244)',
            children: (
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                <Card size="small" title="1. プロダクトを理解する">
                  列×接続線の総合マップ、ハイブリッド概要、体験価値7レーンフロー、仮想ステップ再生で全体像を掴みます。
                </Card>
                <Card size="small" title="2. 問題と乖離を発見する">
                  4指標分離ゲート、CHANGE-001条件別検証、反例E01監視、仕様適合と成果未達のギャップを特定します。
                </Card>
                <Card size="small" title="3. 議論して方向性を決める">
                  Grilling
                  3カラム画面で保留論点Q365〜Q371を深掘りし、変更提案を製品全体へ仮想適用して比較します。
                </Card>
                <Card size="small" title="4. 意図を失わずAIへ引き継ぐ">
                  変更するもの・維持するもの・変更禁止事項と委任範囲を指定して外部Coding Agentへ引き継ぎます。
                </Card>
              </div>
            ),
          },
        ]}
      />

      <div style={{ marginTop: 12, display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
        <Button
          icon={<AlertOutlined />}
          onClick={() => {
            store.openSitemapPage('quality_outcome', 'quality_gates');
            store.setWorkspaceWelcomeOpen(false);
          }}
        >
          品質ゲートを見る
        </Button>
        <Button
          icon={<RobotOutlined />}
          onClick={() => {
            store.openSitemapPage('discussion_decision', 'grilling_workspace');
            store.setWorkspaceWelcomeOpen(false);
          }}
        >
          Grillingを再開 (Q365〜)
        </Button>
        <Button
          type="primary"
          icon={<ExperimentOutlined />}
          onClick={() => store.setWorkspaceWelcomeOpen(false)}
        >
          現在のワークスペースに戻る
        </Button>
      </div>
    </Modal>
  );
};
