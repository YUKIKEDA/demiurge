/**
 * @fileoverview Left Pane — 11-Domain Sitemap Navigation & Product Structure Switcher
 * faithful to Q198-D, Round 18 (L12125), Q205 (Favorites), Q237/Q360 (`ナビゲーション | 構成`),
 * and Q238-D (clicking a domain category opens its Domain Overview Sheet).
 */

import React, { useState } from 'react';
import { Badge, Button, Segmented, Tree, Tooltip } from 'antd';
import type { TreeDataNode } from 'antd';
import {
  ApartmentOutlined,
  AuditOutlined,
  BulbOutlined,
  CheckCircleOutlined,
  CompassOutlined,
  DownOutlined,
  ExperimentOutlined,
  FileTextOutlined,
  FundOutlined,
  RightOutlined,
  SettingOutlined,
  StarFilled,
  SwapOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { SITEMAP_DOMAINS } from '../domain/catalogLoader';
import { VERIFICATION_LABELS } from '../domain/invariants';
import { useDemiurge } from '../domain/store';
import type { SitemapDomainId } from '../domain/types';

const DOMAIN_ICONS: Record<SitemapDomainId, React.ReactNode> = {
  overview: <CompassOutlined />,
  strategy: <BulbOutlined />,
  value: <UserOutlined />,
  experience: <SwapOutlined />,
  capability_spec: <FileTextOutlined />,
  design_impl: <ApartmentOutlined />,
  quality_outcome: <CheckCircleOutlined />,
  analysis: <FundOutlined />,
  discussion_decision: <AuditOutlined />,
  change_activity: <ExperimentOutlined />,
  admin: <SettingOutlined />,
};

export const LeftSitemapPane: React.FC = () => {
  const store = useDemiurge();
  const [favoritesOpen, setFavoritesOpen] = useState(
    () => localStorage.getItem('demi.favorites') !== 'closed',
  );
  const [expandedDomains, setExpandedDomains] = useState<Record<string, boolean>>({
    overview: true,
    experience: true,
    capability_spec: true,
    quality_outcome: true,
    discussion_decision: true,
    change_activity: true,
  });

  const pendingDecisionsCount = store.decisions.filter((d) => d.resolutionState === 'pending').length;

  const toggleDomainExpand = (id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    setExpandedDomains((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  // Build Ant Design Tree nodes for "構成" (Product Structure: Goal -> Need -> Spec) per Q237 / Q360
  const structureTreeData: TreeDataNode[] = store.goals.map((g) => {
    const gNeeds = store.needs.filter((n) => n.goalId === g.id);
    return {
      key: `goal:${g.id}`,
      title: `${g.id} ${g.title}`,
      children: gNeeds.map((n) => {
        const nSpecs = store.activeSpecs.filter((s) => s.needId === n.id && !s.isSimulated);
        return {
          key: `need:${n.id}`,
          title: `${n.id} ${n.name} (${nSpecs.length})`,
          children: nSpecs.map((sp) => ({
            key: `spec:${sp.id}`,
            isLeaf: true,
            title: `${VERIFICATION_LABELS[sp.verification].symbol} ${sp.id}@${sp.revision} ${sp.title}`,
          })),
        };
      }),
    };
  });

  return (
    <aside className="demi-left-pane" aria-label="サイトマップとプロダクト構成ナビゲーション">
      <div className="demi-left-top">
        <Segmented
          block
          size="small"
          value={store.leftPaneMode}
          onChange={(val) => store.setLeftPaneMode(val as 'navigation' | 'structure')}
          options={[
            { label: '11領域ナビ', value: 'navigation' },
            { label: '製品構成ツリー', value: 'structure' },
          ]}
        />
      </div>

      {store.leftPaneMode === 'navigation' ? (
        <div className="demi-sitemap-scroll">
          {/* Favorites & Quick Resume */}
          <div className="demi-fav-section">
            <button
              className="fav-toggle"
              aria-expanded={favoritesOpen}
              onClick={() => {
                setFavoritesOpen(!favoritesOpen);
                localStorage.setItem('demi.favorites', favoritesOpen ? 'closed' : 'open');
              }}
            >
              <StarFilled style={{ color: '#d97706', marginRight: 4 }} />
              お気に入り・注目対象 <DownOutlined rotate={favoritesOpen ? 0 : -90} />
            </button>
            {favoritesOpen && (
              <div className="demi-fav-list">
                {store.favorites.map((fav) => (
                  <button
                    key={`${fav.kind}:${fav.id}`}
                    type="button"
                    className={`demi-fav-item ${store.selectedId === fav.id ? 'is-selected' : ''}`}
                    onClick={() => {
                      store.selectEntity(fav.kind, fav.id);
                      if (fav.kind === 'decision' && fav.id.startsWith('Q36')) {
                        store.openSitemapPage('discussion_decision', 'grilling_workspace');
                      }
                    }}
                  >
                    <span title={fav.label}>{fav.label.replace(/^Q\d+ /, '')}</span>
                  </button>
                ))}
              </div>
            )}
          </div>

          {/* 11-Domain Information Architecture Sitemap (Round 18 L12125 / Q238-D) */}
          <div className="demi-section-caption" style={{ marginTop: 8 }}>
            プロダクト情報体系 (11領域)
          </div>
          <div className="demi-domain-list">
            {SITEMAP_DOMAINS.map((dom) => {
              const isExpanded = Boolean(expandedDomains[dom.id]);
              const isDomainActive = store.activeTab.domainId === dom.id;
              return (
                <div key={dom.id} className="demi-domain-group">
                  <div className={`demi-domain-header ${isDomainActive ? 'is-domain-active' : ''}`}>
                    <button
                      type="button"
                      className="demi-domain-expand-btn"
                      aria-label={`${dom.label}の展開切替`}
                      onClick={(e) => toggleDomainExpand(dom.id, e)}
                    >
                      {isExpanded ? <DownOutlined /> : <RightOutlined />}
                    </button>
                    <Tooltip title="クリックでこの領域の概要と登録件数を開く (Q238-D)">
                      <button
                        type="button"
                        className="demi-domain-title-btn"
                        onClick={() => store.openDomainOverview(dom.id)}
                      >
                        <span className="demi-domain-icon">{DOMAIN_ICONS[dom.id]}</span>
                        <span>{dom.label}</span>
                        {dom.id === 'discussion_decision' && pendingDecisionsCount > 0 && (
                          <Badge
                            count={`保留${pendingDecisionsCount}`}
                            style={{
                              backgroundColor: '#b45309',
                              marginLeft: 6,
                              fontSize: 'var(--atlas-size)',
                            }}
                          />
                        )}
                      </button>
                    </Tooltip>
                  </div>

                  {isExpanded && (
                    <div className="demi-domain-pages">
                      {dom.pages.map((pg) => {
                        const isPageActive =
                          store.activeTab.kind === 'sitemap_page' && store.activeTab.pageId === pg.id;
                        return (
                          <button
                            key={pg.id}
                            type="button"
                            className={`demi-page-link ${isPageActive ? 'is-active' : ''}`}
                            onClick={(e) => store.openSitemapPage(dom.id, pg.id, e.ctrlKey || e.metaKey)}
                          >
                            <span className="demi-page-label" title={pg.qRef}>
                              {pg.label.replace(/\s*\(Q[^)]*\)/g, '')}
                            </span>
                          </button>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      ) : (
        <div className="demi-structure-scroll">
          <div className="demi-structure-hint">
            プロダクト自身の構成階層です。クリックで対象を選択し、ダブルクリックで7タブ詳細シートを開きます。
          </div>
          <Tree
            showLine
            defaultExpandedKeys={['goal:G1', 'goal:G2', 'goal:G4', 'goal:G5', 'need:N15', 'need:N19']}
            selectedKeys={[`${store.selectedKind}:${store.selectedId}`]}
            treeData={structureTreeData}
            onSelect={(keys) => {
              const first = String(keys[0] ?? '');
              const [kind, id] = first.split(':');
              if (kind && id && (kind === 'goal' || kind === 'need' || kind === 'spec')) {
                store.selectEntity(kind, id);
              }
            }}
            onDoubleClick={(_e, node) => {
              const [kind, id] = String(node.key).split(':');
              if (kind && id && (kind === 'goal' || kind === 'need' || kind === 'spec')) {
                store.openEntityTab(kind, id);
              }
            }}
          />
          <div style={{ padding: '8px 4px' }}>
            <Button
              size="small"
              block
              onClick={() => store.openEntityTab(store.selectedKind, store.selectedId)}
            >
              選択中 ({store.selectedId}) を専用タブで開く
            </Button>
          </div>
        </div>
      )}
    </aside>
  );
};
