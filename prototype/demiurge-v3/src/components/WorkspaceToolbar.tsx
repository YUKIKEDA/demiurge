import { SITEMAP_DOMAINS } from '../domain/catalogLoader';
/**
 * @fileoverview Region ③ Multi-Document Tabs (Q151, Q236, Q362) and
 * Region ④ Separated Target / Viewpoint Lens / Representation Mode / Scope Toolbar (Q201, Q236, Q251).
 */

import React from 'react';
import { Button, Dropdown, Input, Select, Space, Tooltip } from 'antd';
import {
  ApartmentOutlined,
  AppstoreOutlined,
  BorderInnerOutlined,
  BranchesOutlined,
  CloseOutlined,
  EyeOutlined,
  PlusOutlined,
  SplitCellsOutlined,
  ProfileOutlined,
  TableOutlined,
} from '@ant-design/icons';
import { useDemiurge, type FocusFilterKind } from '../domain/store';
import type { RepresentationMode, SitemapPageId, ViewLens } from '../domain/types';
import { LabeledSelect } from './LabeledSelect';

export const EXPLORATORY_PAGES: SitemapPageId[] = [
  'product_map',
  'goals_criteria',
  'needs_values',
  'stakeholders_roles',
  'flow_seven_lanes',
  'ux_five_levels',
  'journey_eight',
  'specifications_list',
  'capabilities_fr',
  'constraints_rules',
  'acceptance_criteria',
  'system_architecture',
  'module_mapping',
  'traceability_reverse',
  'hypothesis_modeling',
];

export const WorkspaceToolbar: React.FC = () => {
  const store = useDemiurge();

  const showExploratoryBar =
    store.activeTab.kind === 'sitemap_page' &&
    store.activeTab.pageId !== undefined &&
    EXPLORATORY_PAGES.includes(store.activeTab.pageId);

  const name = (t: typeof store.activeTab) => t.title.replace(/\s*\(Q[^)]*\)/g, '');
  const split = (key: string) => {
    store.setSecondaryTabKey(key);
    store.setSplitViewEnabled(true);
    store.setRightInspectorOpen(false);
  };
  const others = store.tabs.filter((t) => t.key !== store.activeTabKey);
  const list = React.useRef<HTMLDivElement>(null);
  React.useLayoutEffect(() => {
    const bar = list.current,
      tab = bar?.querySelector<HTMLElement>('[aria-current=page]');
    if (bar && tab) {
      const x = tab.getBoundingClientRect().left - bar.getBoundingClientRect().left;
      if (x < 0 || x + tab.offsetWidth > bar.clientWidth)
        bar.scrollBy(x < 0 ? x : x + tab.offsetWidth - bar.clientWidth, 0);
    }
  }, [store.activeTabKey, store.rightInspectorOpen, store.splitViewEnabled]);
  return (
    <div className="demi-workspace-top">
      <div className="demi-doc-tabbar">
        <div
          className="demi-doc-tablist"
          ref={list}
          role="toolbar"
          aria-label="開いている作業タブ"
          onWheel={(e) => {
            if (e.deltaY) e.currentTarget.scrollLeft += e.deltaY;
          }}
        >
          {store.tabs.map((t, i) => {
            const active = t.key === store.activeTabKey;
            const right = store.splitViewEnabled && t.key === store.secondaryTabKey;
            const close = () => store.closeTab(t.key);
            return (
              <Dropdown
                key={t.key}
                trigger={['contextMenu']}
                menu={{
                  items: [
                    {
                      key: 'split',
                      label: '右側に並べる',
                      disabled: active || right,
                      onClick: () => split(t.key),
                    },
                    {
                      key: 'close',
                      label: 'タブを閉じる',
                      disabled: store.tabs.length === 1,
                      onClick: close,
                    },
                  ],
                }}
              >
                <div
                  className={'doc-unit ' + (active ? 'current' : right ? 'paired' : '')}
                  role="presentation"
                  onAuxClick={(e) => {
                    if (e.button === 1) close();
                  }}
                >
                  <button
                    type="button"
                    aria-current={active ? 'page' : undefined}
                    tabIndex={active ? 0 : -1}
                    className="demi-doc-tab"
                    title={name(t)}
                    onClick={() => store.activateTab(t.key)}
                    onKeyDown={(e) => {
                      if (e.key === 'Delete') close();
                      if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
                        const j =
                          (i + (e.key === 'ArrowRight' ? 1 : -1) + store.tabs.length) % store.tabs.length;
                        store.activateTab(store.tabs[j].key);
                        list.current?.querySelectorAll<HTMLButtonElement>('.demi-doc-tab')[j].focus();
                      }
                    }}
                  >
                    {right && <SplitCellsOutlined />}
                    <span>{name(t)}</span>
                  </button>
                  {store.tabs.length > 1 && (
                    <button
                      className="tab-close"
                      type="button"
                      title="閉じる"
                      aria-label={name(t) + ' を閉じる'}
                      onClick={close}
                    >
                      <CloseOutlined />
                    </button>
                  )}
                </div>
              </Dropdown>
            );
          })}
        </div>
        <Space size={4} className="demi-doc-tab-actions">
          {store.splitViewEnabled ? (
            <Button onClick={() => store.setSplitViewEnabled(false)}>左右表示を終了</Button>
          ) : (
            <Dropdown
              disabled={!others.length}
              trigger={['click']}
              menu={{
                items: [
                  {
                    type: 'group',
                    key: 'right',
                    label: '右に並べるタブを選択',
                    children: others.map((t) => ({
                      key: t.key,
                      label: name(t),
                      onClick: () => split(t.key),
                    })),
                  },
                ],
              }}
            >
              <Button icon={<SplitCellsOutlined />} title="開いている別のタブと左右に並べる">
                左右に並べる
              </Button>
            </Dropdown>
          )}
          <Tooltip title="選択中の対象を新しい詳細タブとして開く (Q362)">
            <Button
              size="middle"
              type="text"
              aria-label="詳細タブ追加"
              disabled={!store.selectedId}
              icon={<PlusOutlined />}
              onClick={() => store.openEntityTab(store.selectedKind, store.selectedId)}
            ></Button>
          </Tooltip>
          <Button
            size="middle"
            type={store.rightInspectorOpen ? 'primary' : 'default'}
            icon={<EyeOutlined />}
            onClick={() => store.setRightInspectorOpen(!store.rightInspectorOpen)}
          >
            {store.rightInspectorOpen ? '右詳細を閉じる' : '右詳細を開く'}
          </Button>
        </Space>
      </div>

      {/* Region ④ Separated Lens × Representation × Scope Toolbar (Q201, Q236, Q251) */}
      {showExploratoryBar && (
        <div className="demi-view-toolbar" role="toolbar" aria-label="観点・表示形式・範囲切替ツールバー">
          <div className="demi-toolbar-group">
            <span className="demi-toolbar-caption">観点</span>
            <Select
              popupMatchSelectWidth={false}
              style={{ width: 135 }}
              size="middle"
              value={store.activeLens}
              onChange={(v) => {
                const lens = v as ViewLens;
                const target = (
                  {
                    value: 'product_map',
                    experience: 'journey_eight',
                    system: 'system_architecture',
                    quality: 'quality_gates',
                    capability: 'capabilities_fr',
                  } as const
                )[lens];
                const domain = SITEMAP_DOMAINS.find((d) => d.pages.some((p) => p.id === target));
                if (domain) store.openSitemapPage(domain.id, target);
              }}
              options={[
                { label: '提供価値', value: 'value' },
                { label: 'ユーザー体験', value: 'experience' },
                { label: '機能体系', value: 'capability' },
                { label: 'システム構成', value: 'system' },
                { label: '品質・成果', value: 'quality' },
              ]}
            />
          </div>

          <div className="demi-toolbar-group">
            <span className="demi-toolbar-caption">表示形式</span>
            <Select
              popupMatchSelectWidth={false}
              style={{ width: 135 }}
              size="middle"
              value={store.activeRepresentation}
              onChange={(v) => store.setActiveRepresentation(v as RepresentationMode)}
              options={[
                { label: '総合マップ', value: 'map', icon: <AppstoreOutlined /> },
                { label: '一覧表', value: 'grid', icon: <TableOutlined /> },
                { label: '横断ツリー', value: 'tree', icon: <ProfileOutlined /> },
                { label: 'マトリクス', value: 'matrix', icon: <BorderInnerOutlined /> },
                { label: 'ノード図', value: 'graph', icon: <ApartmentOutlined /> },
                { label: 'フロー・4図', value: 'flow', icon: <BranchesOutlined /> },
              ]}
            />
          </div>

          <div className="demi-toolbar-group demi-toolbar-filters">
            <LabeledSelect
              size="middle"
              ariaLabel="対象ゴール範囲フィルタ"
              value={store.goalFilter}
              onChange={(v) => store.setGoalFilter(v as string)}
              style={{ width: 136 }}
              options={[
                { value: 'ALL', label: '全ゴール (6)' },
                ...store.goals.map((g) => ({ value: g.id, label: `${g.id}: ${g.title}` })),
              ]}
            />

            <LabeledSelect
              size="middle"
              ariaLabel="着目状態フィルタ"
              value={store.focusFilter}
              onChange={(v) => store.setFocusFilter(v as FocusFilterKind)}
              style={{ width: 188 }}
              options={[
                { value: 'all', label: `すべて (${store.activeSpecs.length}仕様)` },
                { value: 'passed_shortfall', label: '▲ 仕様適合・成果未達' },
                { value: 'failed_blocker', label: '× 提供を阻む不適合' },
                { value: 'unverified_reverify', label: '↻ 未検証・再検証待ち' },
                { value: 'provenance_unverified', label: '？ 合格・成立経緯未確認' },
                { value: 'design_unlinked', label: '◇ 設計未接続・乖離 (E01)' },
              ]}
            />

            <Input.Search
              size="middle"
              allowClear
              placeholder="ID・語句で絞込"
              value={store.searchQuery}
              onChange={(e) => store.setSearchQuery(e.target.value)}
              style={{ width: 188 }}
              aria-label="仕様クイック絞り込み"
            />
          </div>
        </div>
      )}
    </div>
  );
};
