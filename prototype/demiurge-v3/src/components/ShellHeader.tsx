/**
 * @fileoverview Region ① Workspace header and Region ② Context, Breadcrumb & Edition Bar.
 * Built with Ant Design 6 Dropdown, Breadcrumb, Select, Button, Tag, and Switch components.
 */

import React from 'react';
import { Alert, Modal, Input, Breadcrumb, Button, Dropdown, Space, Tag, Tooltip } from 'antd';
import mark from '../brand.svg';
import {
  MoonOutlined,
  SunOutlined,
  AppstoreOutlined,
  PlusOutlined,
  RobotOutlined,
  DownOutlined,
  ArrowLeftOutlined,
  ArrowRightOutlined,
  BulbOutlined,
  SettingOutlined,
  RedoOutlined,
  SearchOutlined,
  UndoOutlined,
} from '@ant-design/icons';
import { SITEMAP_DOMAINS } from '../domain/catalogLoader';
import { useDemiurge } from '../domain/store';
import type { ProductEditionMode, WorkspaceLayoutPreset } from '../domain/types';
import { LabeledSelect } from './LabeledSelect';

export const ShellHeader: React.FC = () => {
  const store = useDemiurge();

  const currentDomain = SITEMAP_DOMAINS.find((d) => d.id === store.activeTab.domainId) ?? SITEMAP_DOMAINS[0];
  const currentPage = currentDomain.pages.find((p) => p.id === store.activeTab.pageId);

  const [directory, showDirectory] = React.useState(false);
  const [query, search] = React.useState('');
  type Action = { key: string; label: string; onClick: () => void; danger?: boolean; disabled?: boolean };
  const menus: { label: string; items: (Action | { type: 'divider' })[] }[] = [
    {
      label: 'ファイル',
      items: [
        {
          key: 'welcome',
          label: 'ワークスペース入口を開く',
          onClick: () => store.setWorkspaceWelcomeOpen(true),
        },
        {
          key: 'imp_exp',
          label: 'JSON / TSV インポート・エクスポート',
          onClick: () => store.openSitemapPage('admin', 'import_export'),
        },
        { type: 'divider' },
        {
          key: 'reset',
          label: '初期データ状態へリセット',
          danger: true,
          onClick: () => store.resetWorkspaceToDefault(),
        },
      ],
    },
    {
      label: '編集',
      items: [
        { key: 'undo', label: '元に戻す (Ctrl+Z)', disabled: !store.canUndo, onClick: () => store.undo() },
        { key: 'redo', label: 'やり直す (Ctrl+Y)', disabled: !store.canRedo, onClick: () => store.redo() },
        { type: 'divider' },
        {
          key: 'open_detail',
          label: '選択対象を専用タブで開く',
          onClick: () => store.openEntityTab(store.selectedKind, store.selectedId),
        },
        {
          key: 'open_insp',
          label: '右インスペクターで編集・2分割/統合',
          onClick: () => store.setRightInspectorOpen(true),
        },
      ],
    },
    {
      label: '表示',
      items: [
        {
          key: 'rep_map',
          label: '表示形式: プロダクトマップ',
          onClick: () => store.setActiveRepresentation('map'),
        },
        { key: 'rep_grid', label: '表示形式: 一覧表', onClick: () => store.setActiveRepresentation('grid') },
        {
          key: 'rep_tree',
          label: '表示形式: 多対象横断ツリー',
          onClick: () => store.setActiveRepresentation('tree'),
        },
        {
          key: 'rep_matrix',
          label: '表示形式: 直接・間接マトリクス',
          onClick: () => store.setActiveRepresentation('matrix'),
        },
        {
          key: 'rep_graph',
          label: '表示形式: ノードグラフ',
          onClick: () => store.setActiveRepresentation('graph'),
        },
        {
          key: 'rep_flow',
          label: '表示形式: 体験価値7レーン・4図',
          onClick: () => store.setActiveRepresentation('flow'),
        },
        { type: 'divider' },
        {
          key: 'toggle_left',
          label: `左サイトマップペインを${store.leftPaneOpen ? '隠す' : '表示'}`,
          onClick: () => store.setLeftPaneOpen(!store.leftPaneOpen),
        },
        {
          key: 'toggle_right',
          label: `右詳細インスペクターを${store.rightInspectorOpen ? '隠す' : '表示'}`,
          onClick: () => store.setRightInspectorOpen(!store.rightInspectorOpen),
        },
        {
          key: 'toggle_bottom',
          label: `下部横断補助パネルを${store.bottomAuxOpen ? '隠す' : '表示'}`,
          onClick: () => store.setBottomAuxOpen(!store.bottomAuxOpen),
        },
        {
          key: 'toggle_split',
          label: `画面左右2分割を${store.splitViewEnabled ? '解除' : '有効化'}`,
          onClick: () => store.setSplitViewEnabled(!store.splitViewEnabled),
        },
      ],
    },
    {
      label: '移動',
      items: [
        {
          key: 'nav_back',
          label: '前の表示位置へ戻る',
          disabled: !store.canGoBack,
          onClick: () => store.navigateBack(),
        },
        {
          key: 'nav_fwd',
          label: '次の表示位置へ進む',
          disabled: !store.canGoForward,
          onClick: () => store.navigateForward(),
        },
        { type: 'divider' },
        {
          key: 'go_ov',
          label: 'プロダクト概要',
          onClick: () => store.openSitemapPage('overview', 'product_overview'),
        },
        {
          key: 'go_map',
          label: 'プロダクトマップ (総合ビュー)',
          onClick: () => store.openSitemapPage('overview', 'product_map'),
        },
        {
          key: 'go_search',
          label: '横断コマンド・自然文検索 (Ctrl+K)',
          onClick: () => store.setCommandModalOpen(true),
        },
      ],
    },
    {
      label: '作成',
      items: [
        {
          key: 'new_hyp',
          label: '未整理の課題・仮説ノードを作成',
          onClick: () => store.openSitemapPage('discussion_decision', 'hypothesis_modeling'),
        },
        {
          key: 'new_tsv',
          label: 'Excel / TSV から仕様を一括追加',
          onClick: () => store.openSitemapPage('capability_spec', 'specifications_list'),
        },
        {
          key: 'new_base',
          label: '現在の状態を新規ベースライン保存',
          onClick: () => store.openSitemapPage('change_activity', 'baselines_history'),
        },
      ],
    },
    {
      label: '分析',
      items: [
        {
          key: 'an_7',
          label: '7体系総合分析',
          onClick: () => store.openSitemapPage('analysis', 'analysis_seven'),
        },
        {
          key: 'an_trace',
          label: '上流・下流トレーサビリティマトリクス',
          onClick: () => store.openSitemapPage('analysis', 'traceability_reverse'),
        },
        {
          key: 'an_gap',
          label: '不足・矛盾・7スロット情報充足度',
          onClick: () => store.openSitemapPage('analysis', 'gaps_completeness'),
        },
        {
          key: 'an_prio',
          label: '改善優先度シミュレータ',
          onClick: () => store.openSitemapPage('analysis', 'priority_simulator'),
        },
        {
          key: 'an_diff',
          label: 'ベースライン時点間比較',
          onClick: () => store.openSitemapPage('overview', 'recent_changes'),
        },
      ],
    },
    {
      label: '変更',
      items: [
        {
          key: 'ch_prop',
          label: '変更提案 7タブ詳細・部分承認',
          onClick: () => store.openSitemapPage('change_activity', 'change_proposals'),
        },
        {
          key: 'ch_kanban',
          label: '開発活動カンバン・9段階進捗',
          onClick: () => store.openSitemapPage('change_activity', 'activity_kanban'),
        },
        {
          key: 'ch_preview',
          label: '変更案 CR-313 を製品全体へ仮想適用',
          onClick: () => store.setEditionMode('virtual_cr_a'),
        },
        {
          key: 'ch_handoff',
          label: '外部AIへの委任範囲設定・引き継ぎ出力',
          onClick: () => store.openSitemapPage('change_activity', 'ai_delegation_handoff'),
        },
      ],
    },
    {
      label: '検証',
      items: [
        {
          key: 'qa_gate',
          label: '品質ゲート・4指標分離・提供可否',
          onClick: () => store.openSitemapPage('quality_outcome', 'quality_gates'),
        },
        {
          key: 'qa_cond',
          label: 'CHANGE-001 条件別検証 & 反例E01ベンチ',
          onClick: () => store.openSitemapPage('quality_outcome', 'condition_verification'),
        },
        {
          key: 'qa_kpi',
          label: '定量・定性成果評価 KPI',
          onClick: () => store.openSitemapPage('quality_outcome', 'outcome_kpis'),
        },
        {
          key: 'qa_ux',
          label: '初見UX評価12課題・想定/実経路比較',
          onClick: () => store.openSitemapPage('quality_outcome', 'ux_first_time_eval'),
        },
      ],
    },
    {
      label: 'AI',
      items: [
        {
          key: 'ai_grill',
          label: 'Grilling 3カラム専用画面を開く',
          onClick: () => store.openSitemapPage('discussion_decision', 'grilling_workspace'),
        },
        {
          key: 'ai_pending',
          label: '評価保留キュー Q365〜Q371 の議論を再開',
          onClick: () => {
            store.selectEntity('decision', 'Q365');
            store.openSitemapPage('discussion_decision', 'grilling_workspace');
          },
        },
        {
          key: 'ai_dock',
          label: '選択対象を文脈に右ペインAI相談を開く',
          onClick: () => {
            store.setAiOpen(true);
          },
        },
        {
          key: 'ai_cfg',
          label: '公開HTTPS LLM API設定',
          onClick: () => store.openSitemapPage('admin', 'ai_provider_settings'),
        },
      ],
    },
    {
      label: 'ヘルプ',
      items: [
        {
          key: 'hp_all',
          label: 'Demiurgeでできること・全機能一覧',
          onClick: () => store.openSitemapPage('admin', 'all_features_guide'),
        },
        {
          key: 'hp_guide',
          label: '新規参加者向け 8ステップ製品理解ガイド',
          onClick: () => store.openSitemapPage('overview', 'product_overview'),
        },
        {
          key: 'hp_q281',
          label: 'Q1〜Q389 判断反映監査台帳',
          onClick: () => store.openSitemapPage('discussion_decision', 'decision_ledger'),
        },
      ],
    },
  ];

  const commands = menus
    .map((group) => ({
      label: group.label,
      actions: group.items.filter(
        (a): a is Action =>
          'key' in a && (group.label + ' ' + a.label).toLowerCase().includes(query.trim().toLowerCase()),
      ),
    }))
    .filter((group) => group.actions.length);
  const menuFor = (label: string) => menus.find((m) => m.label === label)?.items;
  const layoutPresetOptions: { value: WorkspaceLayoutPreset; label: string }[] = [
    { value: 'overview_focus', label: '配置: 全体把握' },
    { value: 'grid_edit', label: '配置: 一覧・大量編集' },
    { value: 'graph_explore', label: '配置: 関係探索' },
    { value: 'spec_review_split', label: '配置: 仕様レビュー (左右2分割)' },
    { value: 'ux_design_split', label: '配置: UX設計 (フロー×Grilling分割)' },
    { value: 'quality_audit', label: '配置: 品質調査 (詳細+下部問題一覧)' },
    { value: 'grilling_3col', label: '配置: Grilling (3カラム専用)' },
  ];

  const editionOptions: { value: ProductEditionMode; label: string }[] = [
    { value: 'published', label: '表示版: 公開版 v0.1 (正本)' },
    { value: 'agreed', label: '表示版: 最新合意版 (下書き統合)' },
    { value: 'virtual_cr_a', label: '仮想適用: 変更案 CR-313' },
    { value: 'virtual_cr_b', label: '仮想適用: 変更案 CR-001 (CHANGE-001)' },
    { value: 'compare_cr_a', label: '比較表示: 現在 vs CR-313' },
  ];

  return (
    <header className="demi-shell-header">
      {store.editionMode !== 'published' && (
        <Alert
          type="info"
          banner
          showIcon
          message={
            <span>
              <strong>製品全体への仮想変更プレビュー適用中</strong> —
              未承認の変更提案を全ビュー・図表・ベースライン比較に仮想投影しています（人間が部分承認するまで「適合済」「提供済」には昇格しません）。
            </span>
          }
          action={
            <Space size={6}>
              <Button
                size="middle"
                onClick={() => store.openSitemapPage('change_activity', 'change_proposals')}
              >
                7タブ承認画面へ
              </Button>
              <Button size="middle" type="primary" onClick={() => store.setEditionMode('published')}>
                公開版 v0.1 に戻す
              </Button>
            </Space>
          }
        />
      )}

      {store.staleTabWarning && (
        <Alert
          type="warning"
          banner
          showIcon
          message="別タブでの保存更新を検出したため、意図しない上書きを防ぐためこのタブからの自動保存を一時停止しています。"
        />
      )}

      <div className="demi-menubar" role="region" aria-label="ワークスペース">
        <div className="demi-brand-group">
          <button
            type="button"
            className="demi-wordmark"
            onClick={() => store.setWorkspaceWelcomeOpen(true)}
            title="ワークスペース入口を開く"
          >
            <img width="32" height="32" src={mark} alt="" />
            Demiurge
          </button>
          <LabeledSelect
            size="middle"
            ariaLabel="対象プロダクト選択"
            value="demiurge-self"
            style={{ width: 234 }}
            onChange={(val) => {
              if (val === 'open-welcome') store.setWorkspaceWelcomeOpen(true);
            }}
            options={[
              { value: 'demiurge-self', label: 'Demiurge（自己開発）' },
              { value: 'open-welcome', label: '＋ 別製品を開く・取込' },
            ]}
          />
        </div>
        <button
          className="workspace-search"
          aria-label="製品内を検索・移動 Ctrl K"
          onClick={() => store.setCommandModalOpen(true)}
        >
          <SearchOutlined />
          <span>製品内を検索・移動</span>
          <kbd>Ctrl K</kbd>
        </button>
        <nav className="workspace-actions" aria-label="よく使う操作">
          <Dropdown menu={{ items: menuFor('作成') }} trigger={['click']}>
            <Button type="primary" icon={<PlusOutlined />}>
              作成 <DownOutlined />
            </Button>
          </Dropdown>
          <Button
            type="text"
            aria-label="AI相談"
            aria-pressed={store.aiOpen}
            icon={<RobotOutlined />}
            onClick={() => store.setAiOpen(!store.aiOpen)}
          >
            AI相談
          </Button>
          <Button
            type="text"
            icon={<AppstoreOutlined />}
            onClick={() => {
              search('');
              showDirectory(true);
            }}
          >
            操作一覧
          </Button>
        </nav>
        <Modal
          className="action-directory"
          title="操作一覧"
          width={840}
          open={directory}
          onCancel={() => showDirectory(false)}
          footer={null}
          afterOpenChange={(v) => {
            if (v) document.getElementById('action-query')?.focus();
          }}
        >
          <Input
            id="action-query"
            aria-label="操作を検索"
            prefix={<SearchOutlined />}
            placeholder="例　検証、変更提案、インポート"
            value={query}
            onChange={(e) => search(e.target.value)}
            allowClear
          />
          <div className="action-results" key={query}>
            {commands.map((g) => (
              <section key={g.label}>
                <h3>{g.label}</h3>
                {g.actions.map((a) => (
                  <button
                    type="button"
                    key={a.key}
                    disabled={a.disabled}
                    className={a.danger ? 'danger' : ''}
                    onClick={() => {
                      showDirectory(false);
                      a.onClick();
                    }}
                  >
                    {a.label}
                  </button>
                ))}
              </section>
            ))}
            {!commands.length && <p>該当する操作がありません。</p>}
          </div>
        </Modal>
        <div className="demi-menubar-right">
          <Space size={6}>
            <Dropdown
              trigger={['click']}
              menu={{
                items: [
                  {
                    key: 'size',
                    type: 'group',
                    label: '文字サイズ',
                    children: ['コンパクト', '標準', 'ゆったり'].map((label, i) => ({
                      key: 'size' + i,
                      label: (i === store.fontLevel ? '✓　' : '　　') + label,
                      onClick: () => store.setFontLevel(i),
                    })),
                  },
                  { type: 'divider' },
                  {
                    key: 'ai',
                    label: 'AIプロバイダー設定',
                    onClick: () => store.openSitemapPage('admin', 'ai_provider_settings'),
                  },
                  {
                    key: 'io',
                    label: 'インポート・エクスポート',
                    onClick: () => store.openSitemapPage('admin', 'import_export'),
                  },
                ],
              }}
            >
              <Button type="text" aria-label="設定" title="設定" icon={<SettingOutlined />} />
            </Dropdown>
            <Tooltip title={store.themeMode === 'dark' ? 'ライトに切り替え' : 'ダークに切り替え'}>
              <Button
                type="text"
                role="switch"
                aria-checked={store.themeMode === 'dark'}
                aria-label="テーマ切替"
                icon={store.themeMode === 'dark' ? <SunOutlined /> : <MoonOutlined />}
                onClick={() => store.setThemeMode(store.themeMode === 'dark' ? 'light' : 'dark')}
              />
            </Tooltip>
          </Space>
        </div>
      </div>

      {/* Region ② Common Operation & Current Location Bar */}
      <div className="demi-contextbar" aria-label="現在位置と共通操作バー">
        <div className="demi-context-left">
          {' '}
          <Button
            type="text"
            size="middle"
            title={store.leftPaneOpen ? 'サイドバーを閉じる' : 'サイドバーを開く'}
            icon={
              <svg
                viewBox="0 0 24 24"
                width="21"
                height="21"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.7"
                aria-hidden="true"
              >
                <rect x="2.5" y="4" width="19" height="16" rx="3" />
                <path d="M9 4v16" />
                {store.leftPaneOpen && (
                  <rect x="4.5" y="6" width="3" height="12" fill="currentColor" opacity=".32" stroke="none" />
                )}
              </svg>
            }
            aria-expanded={store.leftPaneOpen}
            aria-label="左ナビゲーション開閉"
            onClick={() => store.setLeftPaneOpen(!store.leftPaneOpen)}
          />
          <Space size={4}>
            <Button
              size="middle"
              icon={<ArrowLeftOutlined />}
              title="閲覧履歴を戻る"
              aria-label="履歴を戻る"
              disabled={!store.canGoBack}
              onClick={store.navigateBack}
            />
            <Button
              size="middle"
              icon={<ArrowRightOutlined />}
              title="閲覧履歴を進む"
              aria-label="履歴を進む"
              disabled={!store.canGoForward}
              onClick={store.navigateForward}
            />
          </Space>
          <Breadcrumb
            className="demi-breadcrumb"
            items={[
              {
                title: (
                  <a
                    href="#domain"
                    onClick={(e) => {
                      e.preventDefault();
                      store.openDomainOverview(currentDomain.id);
                    }}
                  >
                    {currentDomain.label}
                  </a>
                ),
              },
              {
                title: currentPage ? currentPage.label : store.activeTab.title,
              },
              {
                title: (
                  <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                    {store.selectedId || '全体'}
                  </Tag>
                ),
              },
            ]}
          />
        </div>

        <div className="demi-context-right">
          {store.canUndo && (
            <Button
              icon={<UndoOutlined />}
              aria-label="編集を取り消す"
              title="編集を取り消す (Ctrl+Z)"
              onClick={store.undo}
            >
              元に戻す
            </Button>
          )}
          {store.canRedo && (
            <Button icon={<RedoOutlined />} aria-label="やり直す" onClick={store.redo}>
              やり直す
            </Button>
          )}
          <LabeledSelect
            size="middle"
            ariaLabel="表示対象版切替"
            value={store.editionMode}
            onChange={(val) => store.setEditionMode(val as ProductEditionMode)}
            options={editionOptions}
            style={{ width: 236 }}
          />

          <LabeledSelect
            size="middle"
            ariaLabel="用途別レイアウトプリセット"
            value={undefined as WorkspaceLayoutPreset | undefined}
            placeholder="画面配置を変更"

            style={{ width: 236 }}
            onChange={(val) => store.applyLayoutPreset(val as WorkspaceLayoutPreset)}
            options={layoutPresetOptions}
          />

          <Tooltip title="製品定義65仕様と規模試験520仕様を切り替えます。初期の判定と実装参照は説明用の例です。">
            <Button
              size="middle"
              type={store.scaleTestMode ? 'primary' : 'default'}
              icon={<BulbOutlined />}
              onClick={() => store.setScaleTestMode(!store.scaleTestMode)}
            >
              {store.scaleTestMode ? '規模試験: 520仕様' : '製品定義: 65仕様'}
            </Button>
          </Tooltip>
        </div>
      </div>
    </header>
  );
};
