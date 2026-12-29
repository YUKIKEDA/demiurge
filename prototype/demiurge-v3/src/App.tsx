/**
 * @fileoverview Main 6-Region Application Workspace Shell (`Q236` AA architecture) for Demiurge v3.
 */

import { SectionPage } from './components/SectionPages';
import React, { useEffect, useState } from 'react';
import { App as AntApp, ConfigProvider, Drawer, Splitter, theme } from 'antd';
import jaJP from 'antd/locale/ja_JP';
import '@xyflow/react/dist/style.css';
import { DemiurgeProvider, useDemiurge } from './domain/store';
import type { WorkspaceTabItem } from './domain/types';
import { LabeledSelect } from './components/LabeledSelect';
import { ShellHeader } from './components/ShellHeader';
import { LeftSitemapPane } from './components/LeftSitemapPane';
import { EXPLORATORY_PAGES, WorkspaceToolbar } from './components/WorkspaceToolbar';
import { ProductMapHybridView } from './components/ProductMapHybridView';
import { AgGridExplorerView } from './components/AgGridExplorerView';
import { Model } from './components/Models';
import { ReactFlowGraphView } from './components/ReactFlowGraphView';
import {
  CrossEntityTreeView,
  SystemDataOwnershipCard,
  TraceMatrixView,
} from './components/CrossEntityTreeAndMatrixView';
import { ExperienceFlowDiagramsView } from './components/ExperienceFlowDiagramsView';
import { GrillingThreeColWorkspace } from './components/GrillingThreeColWorkspace';
import { ChangeProposalSevenTabView } from './components/ChangeProposalSevenTabView';
import { AnalysisQualityOutcomeView } from './components/AnalysisQualityOutcomeView';
import {
  AdminAndSettingsView,
  DecisionLedgerAuditView,
  DomainOverviewSheet,
  EntityDetailSevenTabSheet,
  ProductOverviewHybridView,
} from './components/ProductOverviewAndSheets';
import { AiPanel, RightInspectorPane } from './components/RightInspectorPane';
import {
  BottomAuxPanel,
  CommandSearchModal,
  WorkspaceWelcomeModal,
} from './components/BottomAuxPanelAndStatus';

const TabContentRenderer: React.FC<{ tab: WorkspaceTabItem }> = ({ tab }) => {
  if (tab.kind === 'domain_overview') {
    return <DomainOverviewSheet domainId={tab.domainId} />;
  }
  if (tab.kind === 'entity_detail' && tab.entityKind && tab.entityId) {
    return <EntityDetailSevenTabSheet entityKind={tab.entityKind} entityId={tab.entityId} />;
  }

  const pageId = tab.pageId;

  if (
    pageId &&
    ([
      'current_briefing',
      'vision_principles',
      'scope_nonscope',
      'roadmap',
      'gaps_completeness',
      'recent_changes',
    ].includes(pageId) ||
      (pageId === 'goals_criteria' && tab.representation === 'tree') ||
      (['needs_values', 'acceptance_criteria'].includes(pageId) && tab.representation === 'grid'))
  )
    return <SectionPage page={pageId} />;
  if (pageId === 'grilling_workspace') return <GrillingThreeColWorkspace />;
  if (pageId === 'decision_ledger') return <DecisionLedgerAuditView />;
  if (pageId === 'change_proposals' || pageId === 'activity_kanban' || pageId === 'ai_delegation_handoff') {
    return <ChangeProposalSevenTabView initialPage={pageId} />;
  }
  if (
    pageId === 'quality_gates' ||
    pageId === 'condition_verification' ||
    pageId === 'outcome_kpis' ||
    pageId === 'ux_first_time_eval' ||
    pageId === 'analysis_seven' ||
    pageId === 'gaps_completeness' ||
    pageId === 'priority_simulator' ||
    pageId === 'recent_changes' ||
    pageId === 'baselines_history'
  ) {
    return <AnalysisQualityOutcomeView pageId={pageId} />;
  }
  if (
    pageId === 'product_overview' ||
    pageId === 'current_briefing' ||
    pageId === 'vision_principles' ||
    pageId === 'scope_nonscope' ||
    pageId === 'roadmap'
  ) {
    return <ProductOverviewHybridView pageId={pageId} />;
  }
  if (pageId === 'data_ownership') return <SystemDataOwnershipCard />;
  if (pageId === 'all_features_guide' || pageId === 'import_export' || pageId === 'ai_provider_settings') {
    return <AdminAndSettingsView pageId={pageId} />;
  }
  if (pageId === 'ux_step_player') return <ExperienceFlowDiagramsView forcedMode="ux_step_player" />;

  if (!pageId || EXPLORATORY_PAGES.includes(pageId)) {
    const mode = tab.representation ?? 'map';
    if (mode === 'grid') return <AgGridExplorerView />;
    if (mode === 'tree') return <CrossEntityTreeView page={pageId} />;
    if (mode === 'matrix') return <TraceMatrixView constraints={pageId === 'constraints_rules'} />;
    if (mode === 'graph') return pageId === 'module_mapping' ? <Model /> : <ReactFlowGraphView />;
    if (mode === 'flow') return <ExperienceFlowDiagramsView forcedMode={pageId} />;
    return <ProductMapHybridView />;
  }

  return <ProductMapHybridView />;
};

const InnerShell: React.FC = () => {
  const store = useDemiurge();
  const [widths, setWidths] = useState({ left: 245, right: 380 });
  const [isNarrow, setIsNarrow] = useState<boolean>(() =>
    typeof window !== 'undefined' ? window.innerWidth <= 860 : false,
  );

  useEffect(() => {
    if (window.innerWidth <= 860) {
      store.setLeftPaneOpen(false);
      store.setRightInspectorOpen(false);
    }
    const mobile = window.matchMedia('(max-width: 860px)');
    const onResize = () => {
      if (mobile.matches) {
        store.setLeftPaneOpen(false);
        store.setRightInspectorOpen(false);
      }
      setIsNarrow(mobile.matches);
    };
    mobile.addEventListener('change', onResize);
    return () => mobile.removeEventListener('change', onResize);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', store.themeMode);
  }, [store.themeMode]);

  const isDark = store.themeMode === 'dark';

  const secondaryTab =
    store.tabs.find((t) => t.key === store.secondaryTabKey && t.key !== store.activeTabKey) ??
    store.tabs.find((t) => t.key !== store.activeTabKey) ??
    store.activeTab;

  const renderMainStage = () =>
    store.splitViewEnabled && store.tabs.length > 1 ? (
      <Splitter style={{ height: '100%', width: '100%' }}>
        <Splitter.Panel defaultSize="52%" min="28%">
          <div className="demi-split-secondary">
            <div className="demi-split-head">
              <strong>左</strong>
              {store.activeTab.title.replace(/\s*\(Q[^)]*\)/g, '')}
            </div>
            <div className="demi-main-canvas">
              <TabContentRenderer key={store.activeTab.key} tab={store.activeTab} />
            </div>
          </div>
        </Splitter.Panel>
        <Splitter.Panel defaultSize="48%" min="28%">
          <div className="demi-split-secondary">
            <div className="demi-split-head">
              <strong>右</strong>
              <LabeledSelect
                size="small"
                ariaLabel="分割ペイン表示タブ選択"
                value={secondaryTab.key}
                onChange={(k) => store.setSecondaryTabKey(k as string)}
                style={{ width: 220 }}
                options={store.tabs
                  .filter((t) => t.key !== store.activeTabKey)
                  .map((t) => ({ value: t.key, label: t.title.replace(/\s*\(Q[^)]*\)/g, '') }))}
              />
              <button className="swap-tabs" onClick={() => store.activateTab(secondaryTab.key)}>
                左右を入れ替え
              </button>
            </div>
            <div className="demi-main-canvas">
              <TabContentRenderer key={secondaryTab.key} tab={secondaryTab} />
            </div>
          </div>
        </Splitter.Panel>
      </Splitter>
    ) : (
      <div className="demi-main-canvas">
        <TabContentRenderer key={store.activeTab.key} tab={store.activeTab} />
      </div>
    );

  return (
    <ConfigProvider
      locale={jaJP}
      button={{ autoInsertSpace: false }}
      theme={{
        algorithm: [isDark ? theme.darkAlgorithm : theme.defaultAlgorithm],
        token: {
          colorBgContainer: isDark ? '#1e293b' : '#ffffff',
          colorBgElevated: isDark ? '#1e293b' : '#ffffff',
          colorBgLayout: isDark ? '#0b1120' : '#f4f6f9',
          colorBorder: isDark ? '#334155' : '#cbd5e1',
          colorBorderSecondary: isDark ? '#334155' : '#e2e8f0',
          colorPrimary: isDark ? '#3b82f6' : '#1d4ed8',
          colorInfo: isDark ? '#3b82f6' : '#1d4ed8',
          colorLink: isDark ? '#93c5fd' : '#1d4ed8',
          colorText: isDark ? '#f1f5f9' : '#0f172a',
          colorTextSecondary: isDark ? '#cbd5e1' : '#334155',
          colorTextDescription: isDark ? '#cbd5e1' : '#334155',
          colorTextPlaceholder: isDark ? '#94a3b8' : '#475569',
          colorTextDisabled: isDark ? '#94a3b8' : '#475569',
          fontFamily: '"Inter", "Noto Sans JP", "Hiragino Kaku Gothic ProN", sans-serif',
          fontSize: [14, 15, 17][store.fontLevel],
          fontSizeSM: [13, 14, 16][store.fontLevel],
          controlHeight: 32,
          controlHeightSM: 28,
          borderRadius: 5,
        },
        components: {
          Breadcrumb: {
            itemColor: isDark ? '#cbd5e1' : '#334155',
            linkColor: isDark ? '#93c5fd' : '#1d4ed8',
            lastItemColor: isDark ? '#f8fafc' : '#0f172a',
            separatorColor: isDark ? '#94a3b8' : '#475569',
          },
          Button: {
            primaryColor: '#ffffff',
          },
        },
      }}
    >
      <AntApp>
        <div className={`demi-app-shell theme-${store.themeMode}`}>
          <ShellHeader />

          <div className="demi-body-area">
            <div className="workspace-host">
              {isNarrow ? (
                <>
                  <Drawer
                    placement="left"
                    width={290}
                    open={store.leftPaneOpen}
                    onClose={() => store.setLeftPaneOpen(false)}
                    title="サイトマップ"
                  >
                    <LeftSitemapPane />
                  </Drawer>
                  <main className="demi-center-shell">
                    <WorkspaceToolbar />
                    <div className="demi-center-split-host">{renderMainStage()}</div>
                  </main>
                  <Drawer
                    placement="right"
                    width={340}
                    open={store.rightInspectorOpen}
                    onClose={() => store.setRightInspectorOpen(false)}
                    styles={{ body: { padding: 0 } }}
                    title={null}
                    closable={false}
                  >
                    <RightInspectorPane />
                  </Drawer>
                </>
              ) : (
                <Splitter
                  style={{ height: '100%', width: '100%' }}
                  onResize={(sizes) =>
                    setWidths({
                      left: store.leftPaneOpen ? sizes[0] : widths.left,
                      right: store.rightInspectorOpen ? sizes[sizes.length - 1] : widths.right,
                    })
                  }
                >
                  {store.leftPaneOpen && (
                    <Splitter.Panel size={widths.left} min={195} max={360}>
                      <LeftSitemapPane />
                    </Splitter.Panel>
                  )}

                  <Splitter.Panel>
                    <main className="demi-center-shell">
                      <WorkspaceToolbar />

                      <div className="demi-center-split-host">{renderMainStage()}</div>
                    </main>
                  </Splitter.Panel>

                  {store.rightInspectorOpen && (
                    <Splitter.Panel size={widths.right} min={320} max={640}>
                      <RightInspectorPane />
                    </Splitter.Panel>
                  )}
                </Splitter>
              )}
            </div>

            <AiPanel />
          </div>
          <BottomAuxPanel />
          <CommandSearchModal />
          <WorkspaceWelcomeModal />
        </div>
      </AntApp>
    </ConfigProvider>
  );
};

export const App: React.FC = () => (
  <DemiurgeProvider>
    <InnerShell />
  </DemiurgeProvider>
);

export default App;
