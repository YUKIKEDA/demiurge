import {includeMapAgreements} from './mapAgreements';
/**
 * @fileoverview Centralized React 19 state management for Demiurge v3.
 * Provides Undo/Redo history, URL & browser history sync (`pushState`/`popstate`),
 * safe `localStorage` persistence with stale-tab overwrite protection,
 * multi-document tabs (Q236/Q362), split workspace panes (Q242), and Q361 inspector defaults.
 */

import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import {
  buildScaleTestSpecs,
  loadCanonicalDataset,
  SITEMAP_DOMAINS,
} from './catalogLoader';
import {
  matchHypothesisToSsot,
  projectSpecsForEdition,
} from './invariants';
import type {
  AiActivityLogItem,
  BaselineSnapshotItem,
  CapabilityRef,
  ChangeProposalItem,
  ConstraintItem,
  DecisionItem,
  DecisionSubItem,
  DerivedTopicBranch,
  DesignLinkStatus,
  EntityKind,
  EvidenceItem,
  FieldAnnotationItem,
  GoalItem,
  HumanPriorityChoice,
  HypothesisNodeItem,
  JourneyStage,
  NeedItem,
  OutcomeKpiItem,
  OutcomeStatus,
  PriorityWeights,
  ProductEditionMode,
  ProvenanceKind,
  RepresentationMode,
  SitemapDomainId,
  SitemapPageId,
  SpecItem,
  UxEvalScenarioItem,
  VerificationStatus,
  ViewLens,
  WorkspaceLayoutPreset,
  WorkspaceTabItem,
} from './types';

const STORAGE_KEY = 'demiurge_v3_workspace_state';
const STORAGE_VER_KEY = 'demiurge_v3_write_seq';

export type FocusFilterKind =
  | 'all'
  | 'passed_shortfall'
  | 'unverified_reverify'
  | 'failed_blocker'
  | 'provenance_unverified'
  | 'design_unlinked';

export interface LlmApiSettings {
  endpointUrl: string;
  modelName: string;
  apiKeyInMemory: string;
}

interface MutableDataSnapshot {
  specs: SpecItem[];
  decisions: DecisionItem[];
  proposals: ChangeProposalItem[];
  derivedBranches: DerivedTopicBranch[];
  hypotheses: HypothesisNodeItem[];
  annotations: FieldAnnotationItem[];
  baselines: BaselineSnapshotItem[];
  uxScenarios: UxEvalScenarioItem[];
  humanPriorities: Record<string, HumanPriorityChoice>;
  nodePositions: Record<string, { x: number; y: number }>;
  favorites: { label: string; kind: EntityKind; id: string }[];
}

export interface DemiurgeStoreValue {
  // Static & mutable domain entities
  goals: GoalItem[];
  needs: NeedItem[];
  canonicalSpecs: SpecItem[];
  activeSpecs: SpecItem[];
  filteredSpecs: SpecItem[];
  capabilities: CapabilityRef[];
  constraints: ConstraintItem[];
  journey: JourneyStage[];
  evidence: EvidenceItem[];
  decisions: DecisionItem[];
  proposals: ChangeProposalItem[];
  outcomeKpis: OutcomeKpiItem[];
  uxScenarios: UxEvalScenarioItem[];
  baselines: BaselineSnapshotItem[];
  derivedBranches: DerivedTopicBranch[];
  hypotheses: HypothesisNodeItem[];
  annotations: FieldAnnotationItem[];
  aiLogs: AiActivityLogItem[];
  humanPriorities: Record<string, HumanPriorityChoice>;
  priorityWeights: PriorityWeights;
  nodePositions: Record<string, { x: number; y: number }>;
  favorites: { label: string; kind: EntityKind; id: string }[];

  // Shell & layout state (Q236, Q241, Q242, Q361, Q363)
  themeMode: 'light' | 'dark';
  fontLevel:number;
  setFontLevel:(value:number)=>void;
  scaleTestMode: boolean;
  editionMode: ProductEditionMode;
  leftPaneOpen: boolean;
  leftPaneMode: 'navigation' | 'structure';
  diagramChoices: Map<string,string>;
  consultation:string;
  setConsultation:(v:string)=>void;
  pasteText:(changes:Map<string,Partial<Pick<SpecItem,'title'|'stakeholder'|'userAction'|'systemBehavior'>>>)=>void;
  aiOpen:boolean; setAiOpen:(open:boolean)=>void;
  rightInspectorOpen: boolean;
  rightInspectorPinned: boolean;
  rightInspectorTab: 'detail' | 'relations' | 'quality' | 'history';
  bottomAuxOpen: boolean;
  bottomAuxTab: 'issues' | 'analysis' | 'changes' | 'ai_jobs' | 'runs' | 'notes';
  splitViewEnabled: boolean;
  secondaryTabKey: string | null;

  // Multi-document tabs & active navigation
  tabs: WorkspaceTabItem[];
  activeTabKey: string;
  activeTab: WorkspaceTabItem;
  activeLens: ViewLens;
  activeRepresentation: RepresentationMode;
  goalFilter: string;
  focusFilter: FocusFilterKind;
  searchQuery: string;

  // Selection & history
  selectedKind: EntityKind;
  selectedId: string;
  canGoBack: boolean;
  canGoForward: boolean;
  canUndo: boolean;
  canRedo: boolean;
  staleTabWarning: boolean;

  // Modals
  commandModalOpen: boolean;
  workspaceWelcomeOpen: boolean;
  llmSettings: LlmApiSettings;

  // Navigation & shell actions
  setThemeMode: (mode: 'light' | 'dark') => void;
  setScaleTestMode: (enabled: boolean) => void;
  setEditionMode: (mode: ProductEditionMode) => void;
  setLeftPaneOpen: (open: boolean) => void;
  setLeftPaneMode: (mode: 'navigation' | 'structure') => void;
  setRightInspectorOpen: (open: boolean) => void;
  setRightInspectorPinned: (pinned: boolean) => void;
  setRightInspectorTab: (tab: 'detail' | 'relations' | 'quality' | 'history') => void;
  setBottomAuxOpen: (open: boolean) => void;
  setBottomAuxTab: (tab: 'issues' | 'analysis' | 'changes' | 'ai_jobs' | 'runs' | 'notes') => void;
  setSplitViewEnabled: (enabled: boolean) => void;
  setSecondaryTabKey: (key: string | null) => void;
  applyLayoutPreset: (preset: WorkspaceLayoutPreset) => void;

  openSitemapPage: (domainId: SitemapDomainId, pageId: SitemapPageId, inNewTab?: boolean) => void;
  openDomainOverview: (domainId: SitemapDomainId) => void;
  openEntityTab: (kind: EntityKind, id: string) => void;
  activateTab: (tabKey: string) => void;
  closeTab: (tabKey: string) => void;
  setActiveLens: (lens: ViewLens) => void;
  setActiveRepresentation: (mode: RepresentationMode) => void;
  setGoalFilter: (goalId: string) => void;
  setFocusFilter: (filter: FocusFilterKind) => void;
  setSearchQuery: (q: string) => void;
  selectEntity: (kind: EntityKind, id: string,inspect?:boolean) => void;
  navigateBack: () => void;
  navigateForward: () => void;
  setCommandModalOpen: (open: boolean) => void;
  setWorkspaceWelcomeOpen: (open: boolean) => void;
  setLlmSettings: (settings: LlmApiSettings) => void;

  // Domain mutation actions (all recorded on Undo/Redo stack)
  undo: () => void;
  redo: () => void;
  updateSpecFields: (
    specId: string,
    patch: Partial<
      Pick<
        SpecItem,
        | 'title'
        | 'stakeholder'
        | 'userAction'
        | 'systemBehavior'
        | 'acceptanceTest'
        | 'verification'
        | 'outcome'
        | 'designLink'
        | 'provenance'
        | 'acceptedByHuman'
      >
    >,
    asDraft?: boolean
  ) => void;
  bulkUpdateSpecs: (
    specIds: string[],
    patch: {
      verification?: VerificationStatus;
      outcome?: OutcomeStatus;
      designLink?: DesignLinkStatus;
      provenance?: ProvenanceKind;
      humanPriority?: HumanPriorityChoice;
    }
  ) => void;
  importTsvRows: (tsvText: string) => { updated: number; created: number };
  splitSpecification: (specId: string, partATitle: string, partABehavior: string, partBTitle: string, partBBehavior: string) => void;
  mergeSpecifications: (primarySpecId: string, secondarySpecId: string, mergedTitle: string, mergedBehavior: string) => void;
  answerGrillingDecision: (
    decisionId: string,
    action: 'agreed' | 'pending' | 'reconsidering' | 'rejected',
    supplementNote: string
  ) => void;
  batchAdoptDecisions: (decisionIds: string[]) => void;
  updateDecisionSubItem: (decisionId: string, subItemId: string, status: DecisionSubItem['status'], rationale: string) => void;
  createDerivedBranch: (parentDecisionId: string, title: string, question: string) => void;
  mergeDerivedBranch: (branchId: string, conclusion: string) => void;
  toggleProposalDeltaApproval: (proposalId: string, deltaId: string, approved: boolean) => void;
  applyApprovedProposalDeltas: (proposalId: string) => { appliedCount: number; blockedReason: string | null };
  addHypothesisNode: (title: string, rawNote: string) => HypothesisNodeItem;
  saveNodePosition: (nodeId: string, pos: { x: number; y: number }) => void;
  resetNodePositions: () => void;
  addAnnotation: (targetKind: EntityKind, targetId: string, annotationType: FieldAnnotationItem['annotationType'], text: string) => void;
  captureBaseline: (name: string, note: string) => void;
  updatePriorityWeights: (weights: PriorityWeights) => void;
  updateHumanPriority: (specId: string, choice: HumanPriorityChoice) => void;
  updateUxScenario: (
    scenarioId: string,
    patch: Partial<Pick<UxEvalScenarioItem, 'evaluatorType' | 'providedContext' | 'humanFirstTimeResult' | 'observationNote'>>
  ) => void;
  toggleFavorite: (label: string, kind: EntityKind, id: string) => void;
  exportWorkspaceJson: () => string;
  importWorkspaceJson: (jsonText: string) => boolean;
  resetWorkspaceToDefault: () => void;
}

const DemiurgeContext = createContext<DemiurgeStoreValue | null>(null);

/** Determines Q361-D recommended initial right-inspector visibility for a given page/mode. */

function findDomainAndPageFromUrl(): {
  domainId: SitemapDomainId;
  pageId: SitemapPageId;
  kind: EntityKind;
  id: string;
  mode?: RepresentationMode;
} {
  try {
    const params = new URLSearchParams(window.location.search);
    const pageParam = params.get('page') as SitemapPageId | null;
    const kindParam = (params.get('kind') as EntityKind | null) ?? 'need';
    const idParam = params.get('id') ?? '';
    const modeParam = params.get('mode') as RepresentationMode | null;
    if (pageParam) {
      for (const dom of SITEMAP_DOMAINS) {
        const hit = dom.pages.find((p) => p.id === pageParam);
        if (hit) {
          return {
            domainId: dom.id,
            pageId: hit.id,
            kind: !idParam && pageParam==='product_map' ? localStorage.getItem('atlas.kind') as EntityKind || kindParam : kindParam,
            id: idParam || (pageParam==='product_map' && localStorage.getItem('atlas.id')) || '',
            mode: modeParam ?? hit.defaultMode,
          };
        }
      }
    }
  } catch {
    // fallback below
  }
  return {
    domainId: 'overview',
    pageId:'product_overview',kind:'need',id:'',
  };
}

export const DemiurgeProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const initialDataset = useMemo(() => loadCanonicalDataset(), []);
  const urlInit = useMemo(() => findDomainAndPageFromUrl(), []);

  // Load persisted mutable state safely
  const loadInitialMutable = (): MutableDataSnapshot => {
    const fallback: MutableDataSnapshot = {
      specs: initialDataset.specs,
      decisions: includeMapAgreements(initialDataset.decisions),
      proposals: initialDataset.proposals,
      derivedBranches: [
        {
          id: 'BR-365-1',
          parentDecisionId: 'Q365',
          title: '総合ビュー初期表示での右詳細ペイン占有問題',
          question: '総合ビュー起動時に右詳細ペインを閉じて6列全体の横一覧性を優先するか（Q361-D連携）？',
          conclusion: '総合ビューと一覧表では初期状態で右ペインを閉じ、詳細要求時またはピン固定時のみ開く',
          status: 'open',
          createdAt: '19:02',
        },
      ],
      hypotheses: [
        {
          id: 'HYP-01',
          title: '担当交代時に過去の却下理由（非IDE方針）も自動添付したい',
          rawNote: '新しいAIセッションへ引き継ぐ際、採用した仕様だけでなくQ166で却下したIDE案の理由も渡したい',
          matchedGoalId: 'G4',
          matchedNeedIds: ['N15', 'N28'],
          matchedDecisionIds: ['Q56', 'Q166', 'Q313', 'Q327'],
          nonScopeConflict: null,
          position: { x: 40, y: 360 },
        },
      ],
      annotations: [
        {
          id: 'ANN-01',
          targetKind: 'spec',
          targetId: 'SP-19c',
          annotationType: '問題指摘',
          text: 'E01反例: 設計参照D-004を外してもT-011の不適合件数が減らないことを回帰監視する',
          createdAt: '2026-12-29 18:40',
        },
      ],
      baselines: [initialDataset.initialBaseline],
      uxScenarios: initialDataset.uxScenarios,
      humanPriorities: {
        'SP-19b': '最優先着手',
        'SP-19c': '最優先着手',
        'SP-05a': '次期対応',
      },
      nodePositions: {},
      favorites: [
        { label: 'N15 開発活動の引き継ぎ', kind: 'need', id: 'N15' },
        { label: 'SP-19b 未検証条件の分離', kind: 'spec', id: 'SP-19b' },
        { label: 'Q236 6領域画面レイアウトAA', kind: 'decision', id: 'Q236' },
        { label: 'Q365 総合ビュー評価保留論点', kind: 'decision', id: 'Q365' },
      ],
    };

    try {
      const raw = window.localStorage.getItem(STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw) as Partial<MutableDataSnapshot>;
        if (parsed.specs && Array.isArray(parsed.specs) && parsed.specs.length >= 60) {
          return { ...fallback, ...parsed, decisions:includeMapAgreements(parsed.decisions??fallback.decisions) };
        }
      }
    } catch {
      // Canvas or private mode storage restriction: run cleanly in-memory
    }
    return fallback;
  };

  const [mutable, setMutable] = useState<MutableDataSnapshot>(loadInitialMutable);
  const [undoStack, setUndoStack] = useState<MutableDataSnapshot[]>([]);
  const [redoStack, setRedoStack] = useState<MutableDataSnapshot[]>([]);
  const [staleTabWarning, setStaleTabWarning] = useState(false);
  const localWriteSeq = useRef<number>(0);

  // Shell & UI states
  const [themeMode, setThemeMode] = useState<'light' | 'dark'>('light');
  const [fontLevel,setFontLevel]=useState<number>(()=>{
    try {
      const n=Number(localStorage.getItem('demi.font')??JSON.parse(localStorage.getItem('atlas.view')||'{}').font)
      return [0,1,2].includes(n)?n:1
    }catch{return 1}
  })
  React.useLayoutEffect(()=>{
    localStorage.setItem('demi.font',String(fontLevel))
    document.documentElement.style.setProperty('--atlas-size',[13,14,16][fontLevel]+'px')
  },[fontLevel])
  const [scaleTestMode, setScaleTestMode] = useState(()=>localStorage.getItem('atlas.scale')==='true');
  const [editionMode, setEditionMode] = useState<ProductEditionMode>('published');
  const [leftPaneOpen, setLeftPaneOpen] = useState(true);
  const [leftPaneMode, setLeftPaneMode] = useState<'navigation' | 'structure'>('navigation');
  const [diagramChoices]=useState(()=>new Map<string,string>());
  const [consultation,setConsultation]=useState("");
  const [aiOpen,setAiOpen]=useState(false);
  const [rightInspectorOpen,setRightInspectorOpen]=useState(false);
  const [rightInspectorPinned, setRightInspectorPinned] = useState(false);
  const [rightInspectorTab, setRightInspectorTab] = useState<'detail' | 'relations' | 'quality' | 'history'>('detail');
  const [bottomAuxOpen, setBottomAuxOpen] = useState(false);
  const [bottomAuxTab, setBottomAuxTab] = useState<'issues' | 'analysis' | 'changes' | 'ai_jobs' | 'runs' | 'notes'>('issues');
  const [splitViewEnabled, setSplitViewEnabled] = useState(false);
  const [secondaryTabKey, setSecondaryTabKey] = useState<string | null>('tab-overview-doc');

  const [tabs, setTabs] = useState<WorkspaceTabItem[]>(() => ([
    {
      key: `tab-${urlInit.pageId}`,
      title:
        SITEMAP_DOMAINS.flatMap((d) => d.pages).find((p) => p.id === urlInit.pageId)?.label ??
        'プロダクトマップ (総合)',
      kind: 'sitemap_page',
      domainId: urlInit.domainId,
      pageId: urlInit.pageId,
      representation: urlInit.mode ?? 'map',
      lens: SITEMAP_DOMAINS.flatMap(d=>d.pages).find(p=>p.id===urlInit.pageId)?.defaultLens??'value',
    },
    {
      key:'tab-product_map',title:'プロダクトマップ',kind:'sitemap_page',domainId:'overview',pageId:'product_map',representation:'map',lens:'value'}, {key: 'tab-overview-doc',
      title: 'プロダクト概要 (Q249-D)',
      kind: 'sitemap_page',
      domainId: 'overview',
      pageId: 'product_overview',
      lens: 'value',
    },
    {
      key: 'tab-grilling-3col',
      title: '議論・Grilling (Q365〜)',
      kind: 'sitemap_page',
      domainId: 'discussion_decision',
      pageId: 'grilling_workspace',
    },
    {
      key: 'tab-cr-313',
      title: '変更提案 CR-313 (7タブ)',
      kind: 'sitemap_page',
      domainId: 'change_activity',
      pageId: 'change_proposals',
    },
  ] as WorkspaceTabItem[]).filter((t,i,a)=>a.findIndex(x=>x.pageId===t.pageId)===i));
  const [activeTabKey, setActiveTabKey] = useState<string>(`tab-${urlInit.pageId}`);

  const [goalFilter, setGoalFilter] = useState<string>(()=>(localStorage.getItem('atlas.goalFilter') as string)||'ALL');
  const [focusFilter, setFocusFilter] = useState<FocusFilterKind>(()=>(localStorage.getItem('atlas.focusFilter') as FocusFilterKind)||'all');
  const [searchQuery, setSearchQuery] = useState<string>(()=>(localStorage.getItem('atlas.searchQuery') as string)||'');
  useEffect(()=>{
    localStorage.setItem('atlas.scale',String(scaleTestMode))
    localStorage.setItem('atlas.goalFilter',goalFilter)
    localStorage.setItem('atlas.focusFilter',focusFilter)
    localStorage.setItem('atlas.searchQuery',searchQuery)
  },[goalFilter,focusFilter,searchQuery,scaleTestMode])
  const [selectedKind, setSelectedKind] = useState<EntityKind>(urlInit.kind);
  const [selectedId, setSelectedId] = useState<string>(urlInit.id);
  const [priorityWeights, setPriorityWeights] = useState<PriorityWeights>({
    value: 5,
    urgency: 5,
    ease: 2,
    uncertainty: 4,
  });

  const [commandModalOpen, setCommandModalOpen] = useState(false);
  const [workspaceWelcomeOpen, setWorkspaceWelcomeOpen] = useState(false);
  const [llmSettings, setLlmSettings] = useState<LlmApiSettings>({
    endpointUrl: '',
    modelName: 'gemini-2.5-flash',
    apiKeyInMemory: '',
  });

  // In-app Back/Forward navigation history
  interface NavHistoryEntry {
    tabKey: string;
    selectedKind: EntityKind;
    selectedId: string;
  }
  const [navHistory, setNavHistory] = useState<NavHistoryEntry[]>([
    { tabKey: `tab-${urlInit.pageId}`, selectedKind: urlInit.kind, selectedId: urlInit.id },
  ]);
  const [navCursor, setNavCursor] = useState<number>(0);

  const activeTab = useMemo(
    () => tabs.find((t) => t.key === activeTabKey) ?? tabs[0],
    [tabs, activeTabKey]
  );

  const activeLens: ViewLens = activeTab.lens ?? 'value';
  const activeRepresentation: RepresentationMode = activeTab.representation ?? 'map';

  // Sync URL query params cleanly without losing browser back/forward support
  const syncBrowserUrl = useCallback((pageId: SitemapPageId | undefined, kind: EntityKind, id: string, mode?: RepresentationMode) => {
    try {
      const url = new URL(window.location.href);
      if (pageId) url.searchParams.set('page', pageId);else url.searchParams.delete('page');
      url.searchParams.set('kind', kind);
      url.searchParams.set('id', id);
      if (mode) url.searchParams.set('mode', mode);else url.searchParams.delete('mode');
      window.history.pushState({ pageId, kind, id, mode }, '', url.toString());
    } catch {
      // ignore inside restricted iframe origins
    }
  }, []);

  useEffect(() => {
    const onPopState = () => {
      const next = findDomainAndPageFromUrl();
      setSelectedKind(next.kind);
      setSelectedId(next.id);
      const existing = tabs.find((t) => t.pageId === next.pageId);
      if (existing) {
        setActiveTabKey(existing.key);
      }
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, [tabs]);

  // Persist mutable state safely with stale-tab overwrite detection
  useEffect(() => {
    try {
      const currentRemoteSeq = Number(window.localStorage.getItem(STORAGE_VER_KEY) || '0');
      if (localWriteSeq.current === 0) {
        localWriteSeq.current = currentRemoteSeq;
      }
    } catch {
      // ignore
    }
    const onStorage = (e: StorageEvent) => {
      if (e.key === STORAGE_VER_KEY) {
        setStaleTabWarning(true);
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  const commitMutation = useCallback((updater: (prev: MutableDataSnapshot) => MutableDataSnapshot) => {
    setMutable((prev) => {
      const next = updater(prev);
      setUndoStack((u) => [...u.slice(-29), prev]);
      setRedoStack([]);
      if (!staleTabWarning) {
        try {
          localWriteSeq.current += 1;
          window.localStorage.setItem(STORAGE_VER_KEY, String(localWriteSeq.current));
          window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
        } catch {
          // ignore quota/sandbox errors
        }
      }
      return next;
    });
  }, [staleTabWarning]);

  const undo = useCallback(() => {
    setUndoStack((u) => {
      if (u.length === 0) return u;
      const previous = u[u.length - 1];
      setMutable((curr) => {
        setRedoStack((r) => [...r, curr]);
        return previous;
      });
      return u.slice(0, -1);
    });
  }, []);

  const redo = useCallback(() => {
    setRedoStack((r) => {
      if (r.length === 0) return r;
      const restored = r[r.length - 1];
      setMutable((curr) => {
        setUndoStack((u) => [...u, curr]);
        return restored;
      });
      return r.slice(0, -1);
    });
  }, []);

  // Global keyboard shortcuts: Ctrl+K (search), Ctrl+Z (undo), Ctrl+Y / Ctrl+Shift+Z (redo)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      const isEditingInput = tag === 'INPUT' || tag === 'TEXTAREA' || (e.target as HTMLElement | null)?.isContentEditable;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCommandModalOpen((v) => !v);
        return;
      }
      if (!isEditingInput && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z' && !e.shiftKey) {
        e.preventDefault();
        undo();
        return;
      }
      if (
        !isEditingInput &&
        (e.ctrlKey || e.metaKey) &&
        (e.key.toLowerCase() === 'y' || (e.key.toLowerCase() === 'z' && e.shiftKey))
      ) {
        e.preventDefault();
        redo();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [undo, redo]);

  // Compute edition-projected & scale-expanded specifications
  const activeSpecs = useMemo(() => {
    const projected = projectSpecsForEdition(mutable.specs, editionMode, mutable.proposals);
    return scaleTestMode ? buildScaleTestSpecs(projected) : projected;
  }, [mutable.specs, editionMode, mutable.proposals, scaleTestMode]);

  const filteredSpecs = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return activeSpecs.filter((s) => {
      if (goalFilter !== 'ALL' && s.goalId !== goalFilter) return false;
      if (focusFilter === 'passed_shortfall' && !(s.verification === 'passed' && s.outcome === 'shortfall')) {
        return false;
      }
      if (
        focusFilter === 'unverified_reverify' &&
        !(s.verification === 'unverified' || s.verification === 'reverify' || s.verification === 'error')
      ) {
        return false;
      }
      if (focusFilter === 'failed_blocker' && !(s.verification === 'failed' || (s.isBlocker && s.verification !== 'passed'))) {
        return false;
      }
      if (
        focusFilter === 'provenance_unverified' &&
        !(s.provenance === 'coincidental_unverified' || s.provenance === 'posthoc_adjusted' || s.provenance === 'hypothesis')
      ) {
        return false;
      }
      if (focusFilter === 'design_unlinked' && s.designLink === 'linked') {
        return false;
      }
      if (q) {
        const hay = `${s.id} ${s.needId} ${s.goalId} ${s.title} ${s.needName} ${s.stakeholder} ${s.userAction} ${s.systemBehavior} ${s.basisRef} ${s.relatedDecisionIds.join(' ')}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [activeSpecs, goalFilter, focusFilter, searchQuery]);

  const pushNavEntry = useCallback(
    (tabKey: string, kind: EntityKind, id: string) => {
      setNavHistory((prev) => {
        const sliced = prev.slice(0, navCursor + 1);
        const nextEntry = { tabKey, selectedKind: kind, selectedId: id };
        setNavCursor(sliced.length);
        return [...sliced, nextEntry];
      });
    },
    [navCursor]
  );

  const openSitemapPage = useCallback(
    (domainId: SitemapDomainId, pageId: SitemapPageId, inNewTab = false) => {
      const dom = SITEMAP_DOMAINS.find((d) => d.id === domainId);
      const pg = dom?.pages.find((p) => p.id === pageId);
      const label = pg?.label ?? pageId;
      const mode = pg?.defaultMode;
      const lens = pg?.defaultLens ?? activeLens;

      const existing = !inNewTab ? tabs.find((t) => t.kind === 'sitemap_page' && t.pageId === pageId) : undefined;
      let targetKey = existing?.key ?? `tab-${pageId}-${inNewTab ? Date.now() : 'main'}`;

      if (!existing) {
        const newTab: WorkspaceTabItem = {
          key: targetKey,
          title: label,
          kind: 'sitemap_page',
          domainId,
          pageId,
          representation: mode,
          lens,
        };
        setTabs((prev) => [...prev, newTab]);
      } else {
        if(mode&&existing.representation!==mode)setTabs(prev=>prev.map(t=>t.key===existing.key?{...t,representation:mode,lens}:t))
        targetKey = existing.key;
      }

      setActiveTabKey(targetKey);
      if (!rightInspectorPinned) {
        setRightInspectorOpen(false);
      }
      pushNavEntry(targetKey, selectedKind, selectedId);
      syncBrowserUrl(pageId, selectedKind, selectedId, mode);
    },
    [activeLens, activeRepresentation, pushNavEntry, rightInspectorPinned, selectedId, selectedKind, syncBrowserUrl, tabs]
  );

  const openDomainOverview = useCallback(
    (domainId: SitemapDomainId) => {
      const dom = SITEMAP_DOMAINS.find((d) => d.id === domainId);
      if (!dom) return;
      const key = `tab-domain-${domainId}`;
      if (!tabs.some((t) => t.key === key)) {
        setTabs((prev) => [
          ...prev,
          {
            key,
            title: `${dom.label}（領域概要）`,
            kind: 'domain_overview',
            domainId,
          },
        ]);
      }
      setActiveTabKey(key);
    },
    [tabs]
  );

  const openEntityTab = useCallback(
    (kind: EntityKind, id: string) => {
      const key = `tab-entity-${kind}-${id}`;
      const title = `${id} 詳細シート`;
      if (!tabs.some((t) => t.key === key)) {
        setTabs((prev) => [
          ...prev,
          {
            key,
            title,
            kind: 'entity_detail',
            domainId: activeTab.domainId,
            entityKind: kind,
            entityId: id,
          },
        ]);
      }
      setSelectedKind(kind);
      setSelectedId(id);
      setActiveTabKey(key);
      pushNavEntry(key, kind, id);
    },
    [activeTab.domainId, pushNavEntry, tabs]
  );

  // The two sides must never render the same tab.
  useEffect(()=>{
    if(!splitViewEnabled)return
    if(tabs.length<2){setSplitViewEnabled(false);return}
    if(!tabs.some(t=>t.key===secondaryTabKey&&t.key!==activeTabKey))
      setSecondaryTabKey(tabs.find(t=>t.key!==activeTabKey)!.key)
  },[activeTabKey,secondaryTabKey,tabs,splitViewEnabled])
  const activateTab = useCallback(
    (tabKey: string) => {
      const target = tabs.find((t) => t.key === tabKey);
      if (!target) return;
      if(splitViewEnabled&&tabKey===secondaryTabKey)setSecondaryTabKey(activeTabKey)
      setActiveTabKey(tabKey);
      const kind=target.entityKind??selectedKind, id=target.entityId??selectedId
      pushNavEntry(tabKey,kind,id)
      syncBrowserUrl(target.pageId,kind,id,target.representation)
      if (target.kind === 'entity_detail' && target.entityKind && target.entityId) {
        setSelectedKind(target.entityKind);
        setSelectedId(target.entityId);
      }
      if (!rightInspectorPinned) {
        setRightInspectorOpen(false);
      }
    },
    [rightInspectorPinned,tabs,splitViewEnabled,secondaryTabKey,activeTabKey,selectedKind,selectedId,pushNavEntry,syncBrowserUrl]
  );

  const closeTab=useCallback((key:string)=>{
    if(tabs.length<=1)return
    const i=tabs.findIndex(t=>t.key===key)
    if(i<0)return
    const remaining=tabs.filter(t=>t.key!==key)
    if(key===secondaryTabKey||tabs.length===2)setSplitViewEnabled(false)
    if(key===activeTabKey){
      const candidates=remaining.filter(t=>!splitViewEnabled||t.key!==secondaryTabKey)
      activateTab((candidates[Math.min(i,candidates.length-1)]??remaining[0]).key)
    }
    setTabs(remaining)
  },[tabs,activateTab,activeTabKey,secondaryTabKey,splitViewEnabled])

  const setActiveLens = useCallback(
    (lens: ViewLens) => {
      setTabs((prev) => prev.map((t) => (t.key === activeTabKey ? { ...t, lens } : t)));
    },
    [activeTabKey]
  );

  const setActiveRepresentation = useCallback(
    (mode: RepresentationMode) => {
      setTabs((prev) =>
        prev.map((t) => {
          if (t.key !== activeTabKey) return t;
          // Ensure representation switches show an exploratory page when triggered from a specialized doc page
          const exploratoryPages: SitemapPageId[] = [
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
          const nextPage: SitemapPageId =
            t.pageId && exploratoryPages.includes(t.pageId) ? t.pageId : 'product_map';
          return { ...t, kind: 'sitemap_page', pageId: nextPage, representation: mode };
        })
      );
      if (!rightInspectorPinned) {
        setRightInspectorOpen(false);
      }
      syncBrowserUrl(activeTab.pageId, selectedKind, selectedId, mode);
    },
    [activeTab.pageId, activeTabKey, rightInspectorPinned, selectedId, selectedKind, syncBrowserUrl]
  );

  const selectEntity = useCallback(
    (kind: EntityKind, id: string,inspect=true) => {
      setSelectedKind(kind);
      setSelectedId(id);
      if(inspect)setRightInspectorOpen(Boolean(id));
      if(id&&inspect) {
        setRightInspectorTab('detail');
        if (window.innerWidth<=1200) setAiOpen(false);
        if (window.innerWidth<=860) setLeftPaneOpen(false);
      }
      pushNavEntry(activeTabKey, kind, id);
      syncBrowserUrl(activeTab.pageId, kind, id, activeTab.representation);
    },
    [activeTab.pageId, activeTab.representation, activeTabKey, pushNavEntry, syncBrowserUrl]
  );

  const navigateBack = useCallback(() => {
    if (navCursor <= 0) return;
    const nextIdx = navCursor - 1;
    const entry = navHistory[nextIdx];
    setNavCursor(nextIdx);
    if (tabs.some((t) => t.key === entry.tabKey)) {
      setActiveTabKey(entry.tabKey);
    }
    setSelectedKind(entry.selectedKind);
    setSelectedId(entry.selectedId);
    const url=new URL(window.location.href);
    const tab=tabs.find(t=>t.key===entry.tabKey)
    if(tab?.pageId)url.searchParams.set('page',tab.pageId);else url.searchParams.delete('page')
    if(tab?.representation)url.searchParams.set('mode',tab.representation);else url.searchParams.delete('mode')
    url.searchParams.set('id',entry.selectedId);
    url.searchParams.set('kind',entry.selectedKind);
    window.history.replaceState(window.history.state,'',url);

  }, [navCursor, navHistory, tabs]);

  const navigateForward = useCallback(() => {
    if (navCursor >= navHistory.length - 1) return;
    const nextIdx = navCursor + 1;
    const entry = navHistory[nextIdx];
    setNavCursor(nextIdx);
    if (tabs.some((t) => t.key === entry.tabKey)) {
      setActiveTabKey(entry.tabKey);
    }
    setSelectedKind(entry.selectedKind);
    setSelectedId(entry.selectedId);
    const url=new URL(window.location.href);
    const tab=tabs.find(t=>t.key===entry.tabKey)
    if(tab?.pageId)url.searchParams.set('page',tab.pageId);else url.searchParams.delete('page')
    if(tab?.representation)url.searchParams.set('mode',tab.representation);else url.searchParams.delete('mode')
    url.searchParams.set('id',entry.selectedId);
    url.searchParams.set('kind',entry.selectedKind);
    window.history.replaceState(window.history.state,'',url);

  }, [navCursor, navHistory, tabs]);

  const applyLayoutPreset = useCallback(
    (preset: WorkspaceLayoutPreset) => {
      if (preset === 'overview_focus') {
        openSitemapPage('overview', 'product_map');
        setSplitViewEnabled(false);
        setRightInspectorOpen(false);
        setBottomAuxOpen(false);
      } else if (preset === 'grid_edit') {
        openSitemapPage('capability_spec', 'specifications_list');
        setSplitViewEnabled(false);
        setRightInspectorOpen(false);
        setBottomAuxOpen(false);
      } else if (preset === 'graph_explore') {
        openSitemapPage('design_impl', 'module_mapping');
        setSplitViewEnabled(false);
        setRightInspectorOpen(true);
      } else if (preset === 'spec_review_split') {
        openSitemapPage('capability_spec', 'specifications_list');
        setSecondaryTabKey('tab-cr-313');
        setSplitViewEnabled(true);
        setBottomAuxOpen(true);
        setBottomAuxTab('changes');
      } else if (preset === 'ux_design_split') {
        openSitemapPage('experience', 'flow_seven_lanes');
        setSecondaryTabKey('tab-grilling-3col');
        setSplitViewEnabled(true);
      } else if (preset === 'quality_audit') {
        openSitemapPage('quality_outcome', 'quality_gates');
        setSplitViewEnabled(false);
        setRightInspectorOpen(true);
        setBottomAuxOpen(true);
        setBottomAuxTab('issues');
      } else if (preset === 'grilling_3col') {
        openSitemapPage('discussion_decision', 'grilling_workspace');
        setSplitViewEnabled(false);
        setRightInspectorOpen(false);
      }
    },
    [openSitemapPage]
  );

  // Domain mutations
  const updateSpecFields: DemiurgeStoreValue['updateSpecFields'] = useCallback(
    (specId, patch, asDraft = true) => {
      commitMutation((prev) => {
        const nextSpecs = prev.specs.map((s) => {
          if (s.id !== specId) return s;
          const textEdited =
            (patch.title !== undefined && patch.title !== s.title) ||
            (patch.userAction !== undefined && patch.userAction !== s.userAction) ||
            (patch.systemBehavior !== undefined && patch.systemBehavior !== s.systemBehavior) ||
            (patch.acceptanceTest !== undefined && patch.acceptanceTest !== s.acceptanceTest);
          return {
            ...s,
            ...patch,
            consensus: textEdited && asDraft ? 'draft' : s.consensus,
            verification:
              patch.verification ?? (textEdited && s.verification === 'passed' ? 'reverify' : s.verification),
          };
        });
        return { ...prev, specs: nextSpecs };
      });
    },
    [commitMutation]
  );

  const pasteText: DemiurgeStoreValue['pasteText'] = changes => {
    commitMutation(prev=>({...prev,specs:prev.specs.map(spec=>{
      const patch=changes.get(spec.id);
      if(!patch || Object.entries(patch).every(([key,val])=>spec[key as keyof SpecItem]===val)) return spec;
      return {...spec,...patch, consensus:'draft' as const,
        verification:spec.verification==='passed'?'reverify' as const:spec.verification};
    })}));
  };

  const bulkUpdateSpecs: DemiurgeStoreValue['bulkUpdateSpecs'] = useCallback(
    (specIds, patch) => {
      const idSet = new Set(specIds);
      commitMutation((prev) => {
        const nextPriorities = { ...prev.humanPriorities };
        if (patch.humanPriority) {
          for (const id of specIds) {
            nextPriorities[id] = patch.humanPriority;
          }
        }
        const nextSpecs = prev.specs.map((s) => {
          if (!idSet.has(s.id)) return s;
          return {
            ...s,
            verification: patch.verification ?? s.verification,
            outcome: patch.outcome ?? s.outcome,
            designLink: patch.designLink ?? s.designLink,
            provenance: patch.provenance ?? s.provenance,
          };
        });
        return { ...prev, specs: nextSpecs, humanPriorities: nextPriorities };
      });
    },
    [commitMutation]
  );

  const importTsvRows = useCallback(
    (tsvText: string) => {
      const lines = tsvText
        .split(/\r?\n/)
        .map((l) => l.trim())
        .filter(Boolean);
      let updated = 0;
      let created = 0;

      commitMutation((prev) => {
        const nextSpecs = [...prev.specs];
        for (const line of lines) {
          const cols = line.split('\t');
          if (cols[0] === 'ID' || cols[0] === '仕様ID') continue;
          const [rawId, rawTitle, rawAction, rawBehavior] = cols;
          if (!rawId) continue;
          const existingIdx = nextSpecs.findIndex((s) => s.id === rawId.trim());
          if (existingIdx >= 0) {
            const cur = nextSpecs[existingIdx];
            nextSpecs[existingIdx] = {
              ...cur,
              title: rawTitle?.trim() || cur.title,
              userAction: rawAction?.trim() || cur.userAction,
              systemBehavior: rawBehavior?.trim() || cur.systemBehavior,
              consensus: 'draft',
              verification: cur.verification === 'passed' ? 'reverify' : cur.verification,
            };
            updated += 1;
          } else if (rawTitle?.trim()) {
            created += 1;
            nextSpecs.push({
              id: rawId.trim(),
              needId: 'N07',
              goalId: 'G2',
              stepIndex: nextSpecs.filter((x) => x.needId === 'N07').length + 1,
              title: rawTitle.trim(),
              needName: 'トレーサビリティ表とノード',
              stakeholder: '変更のレビュアー',
              userAction: rawAction?.trim() || 'TSVから一括登録された操作',
              systemBehavior: rawBehavior?.trim() || 'TSVから一括登録された期待応答（下書き）',
              acceptanceTest: '一括取込後に受入条件を確認する',
              requirementText: '一覧表との相互貼り付けによる下書き作成（Q211）',
              basisRef: 'FR-02',
              designModule: 'frontend/src/components/AgGridExplorerView.tsx',
              implSymbol: 'importTsvRows()',
              revision: 1,
              consensus: 'draft',
              provenance: 'intentional',
              designLink: 'linked',
              verification: 'unverified',
              acceptedByHuman: false,
              outcome: 'unmeasured',
              isBlocker: false,
              isSimulated: false,
              supersedesIds: [],
              relatedDecisionIds: ['Q209', 'Q211'],
              constraintIds: [],
            });
          }
        }
        return { ...prev, specs: nextSpecs };
      });

      return { updated, created };
    },
    [commitMutation]
  );

  const splitSpecification: DemiurgeStoreValue['splitSpecification'] = useCallback(
    (specId, partATitle, partABehavior, partBTitle, partBBehavior) => {
      commitMutation((prev) => {
        const target = prev.specs.find((s) => s.id === specId);
        if (!target) return prev;
        const newIdB = `${target.id}-2`;
        const updatedA: SpecItem = {
          ...target,
          title: partATitle.trim() || `${target.title} (前半)`,
          systemBehavior: partABehavior.trim() || target.systemBehavior,
          revision: target.revision + 1,
          consensus: 'draft',
          verification: 'reverify',
          supersedesIds: Array.from(new Set([...target.supersedesIds, `${target.id}@${target.revision}`])),
        };
        const createdB: SpecItem = {
          ...target,
          id: newIdB,
          stepIndex: target.stepIndex + 1,
          title: partBTitle.trim() || `${target.title} (後半分割)`,
          systemBehavior: partBBehavior.trim() || target.systemBehavior,
          revision: 1,
          consensus: 'draft',
          verification: 'unverified',
          acceptedByHuman: false,
          supersedesIds: [`${target.id}@${target.revision}`],
        };
        const idx = prev.specs.findIndex((s) => s.id === specId);
        const nextSpecs = [...prev.specs];
        nextSpecs.splice(idx, 1, updatedA, createdB);
        return { ...prev, specs: nextSpecs };
      });
    },
    [commitMutation]
  );

  const mergeSpecifications: DemiurgeStoreValue['mergeSpecifications'] = useCallback(
    (primarySpecId, secondarySpecId, mergedTitle, mergedBehavior) => {
      commitMutation((prev) => {
        const primary = prev.specs.find((s) => s.id === primarySpecId);
        const secondary = prev.specs.find((s) => s.id === secondarySpecId);
        if (!primary || !secondary || primary.id === secondary.id) return prev;
        const merged: SpecItem = {
          ...primary,
          title: mergedTitle.trim() || `${primary.title}・${secondary.title} 統合`,
          systemBehavior: mergedBehavior.trim() || `${primary.systemBehavior} / ${secondary.systemBehavior}`,
          revision: primary.revision + 1,
          consensus: 'draft',
          verification: 'reverify',
          relatedDecisionIds: Array.from(new Set([...primary.relatedDecisionIds, ...secondary.relatedDecisionIds])),
          supersedesIds: Array.from(
            new Set([
              ...primary.supersedesIds,
              `${primary.id}@${primary.revision}`,
              `${secondary.id}@${secondary.revision}`,
            ])
          ),
        };
        const nextSpecs = prev.specs
          .filter((s) => s.id !== secondarySpecId)
          .map((s) => (s.id === primarySpecId ? merged : s));
        return { ...prev, specs: nextSpecs };
      });
    },
    [commitMutation]
  );

  const answerGrillingDecision: DemiurgeStoreValue['answerGrillingDecision'] = useCallback(
    (decisionId, action, supplementNote) => {
      commitMutation((prev) => ({
        ...prev,
        decisions: prev.decisions.map((d) =>
          d.id === decisionId
            ? {
                ...d,
                resolutionState: action,
                userSupplementNote: supplementNote.trim() || d.userSupplementNote,
              }
            : d
        ),
      }));
    },
    [commitMutation]
  );

  const batchAdoptDecisions = useCallback(
    (decisionIds: string[]) => {
      const set = new Set(decisionIds);
      commitMutation((prev) => ({
        ...prev,
        decisions: prev.decisions.map((d) => (set.has(d.id) ? { ...d, resolutionState: 'agreed' } : d)),
      }));
    },
    [commitMutation]
  );

  const updateDecisionSubItem: DemiurgeStoreValue['updateDecisionSubItem'] = useCallback(
    (decisionId, subItemId, status, rationale) => {
      commitMutation((prev) => ({
        ...prev,
        decisions: prev.decisions.map((d) =>
          d.id !== decisionId
            ? d
            : {
                ...d,
                subItems: d.subItems.map((sub) =>
                  sub.id === subItemId ? { ...sub, status, rationale } : sub
                ),
              }
        ),
      }));
    },
    [commitMutation]
  );

  const createDerivedBranch: DemiurgeStoreValue['createDerivedBranch'] = useCallback(
    (parentDecisionId, title, question) => {
      commitMutation((prev) => ({
        ...prev,
        derivedBranches: [
          ...prev.derivedBranches,
          {
            id: `BR-${parentDecisionId}-${prev.derivedBranches.length + 1}`,
            parentDecisionId,
            title: title.trim(),
            question: question.trim(),
            conclusion: '',
            status: 'open',
            createdAt: new Date().toTimeString().slice(0, 5),
          },
        ],
      }));
    },
    [commitMutation]
  );

  const mergeDerivedBranch: DemiurgeStoreValue['mergeDerivedBranch'] = useCallback(
    (branchId, conclusion) => {
      commitMutation((prev) => {
        const br = prev.derivedBranches.find((b) => b.id === branchId);
        if (!br) return prev;
        return {
          ...prev,
          derivedBranches: prev.derivedBranches.map((b) =>
            b.id === branchId ? { ...b, conclusion: conclusion.trim(), status: 'merged' } : b
          ),
          decisions: prev.decisions.map((d) =>
            d.id === br.parentDecisionId
              ? {
                  ...d,
                  userSupplementNote: [d.userSupplementNote, `[派生論点 ${br.title} 統合結論]: ${conclusion.trim()}`]
                    .filter(Boolean)
                    .join(' / '),
                }
              : d
          ),
        };
      });
    },
    [commitMutation]
  );

  const toggleProposalDeltaApproval: DemiurgeStoreValue['toggleProposalDeltaApproval'] = useCallback(
    (proposalId, deltaId, approved) => {
      commitMutation((prev) => ({
        ...prev,
        proposals: prev.proposals.map((p) =>
          p.id !== proposalId
            ? p
            : {
                ...p,
                deltas: p.deltas.map((d) => (d.id === deltaId ? { ...d, approved } : d)),
              }
        ),
      }));
    },
    [commitMutation]
  );

  const applyApprovedProposalDeltas: DemiurgeStoreValue['applyApprovedProposalDeltas'] = useCallback(
    (proposalId) => {
      const prop = mutable.proposals.find((p) => p.id === proposalId);
      if (!prop) return { appliedCount: 0, blockedReason: '変更提案が見つかりません' };
      const approvedDeltas = prop.deltas.filter((d) => d.approved);
      if (approvedDeltas.length === 0) {
        return { appliedCount: 0, blockedReason: '承認対象の項目が1件も選択されていません（Q322）' };
      }
      // Dependency check per Q322
      for (const d of approvedDeltas) {
        if (d.dependsOnDeltaId) {
          const parent = prop.deltas.find((x) => x.id === d.dependsOnDeltaId);
          if (parent && !parent.approved) {
            return {
              appliedCount: 0,
              blockedReason: `依存関係エラー (Q322): 「${d.fieldLabel}」を採用するには前提となる「${parent.fieldLabel}」の同時承認が必要です`,
            };
          }
        }
      }

      commitMutation((prev) => {
        const deltaMap = new Map(approvedDeltas.map((d) => [d.specId, d.afterText]));
        const nextSpecs = prev.specs.map((s) => {
          const nextText = deltaMap.get(s.id);
          if (!nextText) return s;
          return {
            ...s,
            systemBehavior: nextText,
            revision: s.revision + 1,
            consensus: 'explicit_agreed' as const,
            verification: 'reverify' as const,
            acceptedByHuman: false,
          };
        });
        const nextProposals = prev.proposals.map((p) =>
          p.id === proposalId ? { ...p, kanbanStage: '実現中' as const } : p
        );
        return { ...prev, specs: nextSpecs, proposals: nextProposals };
      });
      setEditionMode('published');
      return { appliedCount: approvedDeltas.length, blockedReason: null };
    },
    [commitMutation, mutable.proposals]
  );

  const addHypothesisNode: DemiurgeStoreValue['addHypothesisNode'] = useCallback(
    (title, rawNote) => {
      const matched = matchHypothesisToSsot(
        `${title} ${rawNote}`,
        initialDataset.goals,
        initialDataset.needs,
        mutable.decisions
      );
      const created: HypothesisNodeItem = {
        id: `HYP-0${mutable.hypotheses.length + 1}`,
        title: title.trim(),
        rawNote: rawNote.trim(),
        ...matched,
        position: { x: 60 + mutable.hypotheses.length * 40, y: 420 },
      };
      commitMutation((prev) => ({
        ...prev,
        hypotheses: [...prev.hypotheses, created],
      }));
      return created;
    },
    [commitMutation, initialDataset.goals, initialDataset.needs, mutable.decisions, mutable.hypotheses.length]
  );

  const saveNodePosition = useCallback(
    (nodeId: string, pos: { x: number; y: number }) => {
      commitMutation((prev) => ({
        ...prev,
        nodePositions: { ...prev.nodePositions, [nodeId]: pos },
      }));
    },
    [commitMutation]
  );

  const resetNodePositions = useCallback(() => {
    commitMutation((prev) => ({ ...prev, nodePositions: {} }));
  }, [commitMutation]);

  const addAnnotation: DemiurgeStoreValue['addAnnotation'] = useCallback(
    (targetKind, targetId, annotationType, text) => {
      commitMutation((prev) => ({
        ...prev,
        annotations: [
          {
            id: `ANN-${Date.now().toString().slice(-5)}`,
            targetKind,
            targetId,
            annotationType,
            text: text.trim(),
            createdAt: new Date().toISOString().slice(0, 16).replace('T', ' '),
          },
          ...prev.annotations,
        ],
      }));
    },
    [commitMutation]
  );

  const captureBaseline = useCallback(
    (name: string, note: string) => {
      commitMutation((prev) => {
        const specStates: BaselineSnapshotItem['specStates'] = {};
        for (const s of prev.specs) {
          specStates[s.id] = {
            title:s.title, userAction:s.userAction, acceptanceTest:s.acceptanceTest,
      revision: s.revision,
            systemBehavior: s.systemBehavior,
            verification: s.verification,
            outcome: s.outcome,
          };
        }
        const snap: BaselineSnapshotItem = {
          id: `BASE-${prev.baselines.length + 1}`,
          name: name.trim(),
          capturedAt: new Date().toISOString().slice(0, 16).replace('T', ' '),
          note: note.trim(),
          specStates,
        };
        return { ...prev, baselines: [...prev.baselines, snap] };
      });
    },
    [commitMutation]
  );

  const updatePriorityWeights = useCallback((weights: PriorityWeights) => {
    setPriorityWeights(weights);
  }, []);

  const updateHumanPriority = useCallback(
    (specId: string, choice: HumanPriorityChoice) => {
      commitMutation((prev) => ({
        ...prev,
        humanPriorities: { ...prev.humanPriorities, [specId]: choice },
      }));
    },
    [commitMutation]
  );

  const updateUxScenario: DemiurgeStoreValue['updateUxScenario'] = useCallback(
    (scenarioId, patch) => {
      commitMutation((prev) => ({
        ...prev,
        uxScenarios: prev.uxScenarios.map((sc) => (sc.id === scenarioId ? { ...sc, ...patch } : sc)),
      }));
    },
    [commitMutation]
  );

  const toggleFavorite = useCallback(
    (label: string, kind: EntityKind, id: string) => {
      commitMutation((prev) => {
        const exists = prev.favorites.some((f) => f.kind === kind && f.id === id);
        return {
          ...prev,
          favorites: exists
            ? prev.favorites.filter((f) => !(f.kind === kind && f.id === id))
            : [...prev.favorites, { label, kind, id }],
        };
      });
    },
    [commitMutation]
  );

  const exportWorkspaceJson = useCallback(() => JSON.stringify(mutable, null, 2), [mutable]);

  const importWorkspaceJson = useCallback(
    (jsonText: string) => {
      try {
        const parsed = JSON.parse(jsonText) as Partial<MutableDataSnapshot>;
        if (!parsed.specs || !Array.isArray(parsed.specs)) return false;
        commitMutation((prev) => ({ ...prev, ...parsed, decisions:includeMapAgreements(parsed.decisions??prev.decisions) }));
        return true;
      } catch {
        return false;
      }
    },
    [commitMutation]
  );

  const resetWorkspaceToDefault = useCallback(() => {
    try {
      window.localStorage.removeItem(STORAGE_KEY);
    } catch {
      // ignore
    }
    setUndoStack([]);
    setRedoStack([]);
    setEditionMode('published');
    setScaleTestMode(false);
    setGoalFilter('ALL');
    setFocusFilter('all');
    setSearchQuery('');
    setMutable({
      specs: initialDataset.specs,
      decisions: includeMapAgreements(initialDataset.decisions),
      proposals: initialDataset.proposals,
      derivedBranches: [],
      hypotheses: [],
      annotations: [],
      baselines: [initialDataset.initialBaseline],
      uxScenarios: initialDataset.uxScenarios,
      humanPriorities: { 'SP-19b': '最優先着手', 'SP-19c': '最優先着手' },
      nodePositions: {},
      favorites: [
        { label: 'N15 開発活動の引き継ぎ', kind: 'need', id: 'N15' },
        { label: 'SP-19b 未検証条件の分離', kind: 'spec', id: 'SP-19b' },
      ],
    });
  }, [initialDataset]);

  const value: DemiurgeStoreValue = {
    goals: initialDataset.goals,
    needs: initialDataset.needs,
    canonicalSpecs: mutable.specs,
    activeSpecs,
    filteredSpecs,
    capabilities: initialDataset.capabilities,
    constraints: initialDataset.constraints,
    journey: initialDataset.journey,
    evidence: initialDataset.evidence,
    decisions: mutable.decisions,
    proposals: mutable.proposals,
    outcomeKpis: initialDataset.outcomeKpis,
    uxScenarios: mutable.uxScenarios,
    baselines: mutable.baselines,
    derivedBranches: mutable.derivedBranches,
    hypotheses: mutable.hypotheses,
    annotations: mutable.annotations,
    aiLogs: initialDataset.aiLogs,
    humanPriorities: mutable.humanPriorities,
    priorityWeights,
    nodePositions: mutable.nodePositions,
    favorites: mutable.favorites,

    themeMode,
    scaleTestMode,
    editionMode,
    leftPaneOpen,
    leftPaneMode,
    rightInspectorOpen,
    rightInspectorPinned,
    diagramChoices,consultation,setConsultation,pasteText,aiOpen,setAiOpen,rightInspectorTab,
    bottomAuxOpen,
    bottomAuxTab,
    fontLevel,setFontLevel,
    splitViewEnabled,
    secondaryTabKey,

    tabs,
    activeTabKey,
    activeTab,
    activeLens,
    activeRepresentation,
    goalFilter,
    focusFilter,
    searchQuery,

    selectedKind,
    selectedId,
    canGoBack: navCursor > 0,
    canGoForward: navCursor < navHistory.length - 1,
    canUndo: undoStack.length > 0,
    canRedo: redoStack.length > 0,
    staleTabWarning,

    commandModalOpen,
    workspaceWelcomeOpen,
    llmSettings,

    setThemeMode,
    setScaleTestMode,
    setEditionMode,
    setLeftPaneOpen,
    setLeftPaneMode,
    setRightInspectorOpen,
    setRightInspectorPinned,
    setRightInspectorTab,
    setBottomAuxOpen,
    setBottomAuxTab,
    setSplitViewEnabled,
    setSecondaryTabKey,
    applyLayoutPreset,

    openSitemapPage,
    openDomainOverview,
    openEntityTab,
    activateTab,
    closeTab,
    setActiveLens,
    setActiveRepresentation,
    setGoalFilter,
    setFocusFilter,
    setSearchQuery,
    selectEntity,
    navigateBack,
    navigateForward,
    setCommandModalOpen,
    setWorkspaceWelcomeOpen,
    setLlmSettings,

    undo,
    redo,
    updateSpecFields,
    bulkUpdateSpecs,
    importTsvRows,
    splitSpecification,
    mergeSpecifications,
    answerGrillingDecision,
    batchAdoptDecisions,
    updateDecisionSubItem,
    createDerivedBranch,
    mergeDerivedBranch,
    toggleProposalDeltaApproval,
    applyApprovedProposalDeltas,
    addHypothesisNode,
    saveNodePosition,
    resetNodePositions,
    addAnnotation,
    captureBaseline,
    updatePriorityWeights,
    updateHumanPriority,
    updateUxScenario,
    toggleFavorite,
    exportWorkspaceJson,
    importWorkspaceJson,
    resetWorkspaceToDefault,
  };

  return <DemiurgeContext.Provider value={value}>{children}</DemiurgeContext.Provider>;
};

export function useDemiurge(): DemiurgeStoreValue {
  const ctx = useContext(DemiurgeContext);
  if (!ctx) throw new Error('useDemiurge must be used inside DemiurgeProvider');
  return ctx;
}
