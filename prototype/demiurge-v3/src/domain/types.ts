/**
 * @fileoverview Canonical domain types and Ubiquitous Japanese glossary for Demiurge v3.
 * Covers the Q1-Q378 AA architecture: 11-domain sitemap, 6-region workspace shell,
 * 5 viewpoints, 6 visual representations, 6-stage realization matrix (Q370),
 * 7 independent assurance axes, 3-column Grilling workspace (Q300/Q341),
 * and 7-tab Change Proposal contract (Q316/Q318).
 */

/** Entity categories managed across Demiurge's SSOT. */
export type EntityKind = 'goal' | 'need' | 'spec' | 'decision' | 'capability' | 'constraint' | 'evidence' | 'proposal';

/** 5 perspectives agreed in Q171 and Q251. */
export type ViewLens = 'value' | 'experience' | 'capability' | 'system' | 'quality';

/** Visual representation modes separated from target selection per Q201 & Q251. */
export type RepresentationMode = 'map' | 'grid' | 'tree' | 'matrix' | 'graph' | 'flow';

/** 11 top-level sitemap domains from Round 18 (L12125) and Q198-D. */
export type SitemapDomainId =
  | 'overview'
  | 'strategy'
  | 'value'
  | 'experience'
  | 'capability_spec'
  | 'design_impl'
  | 'quality_outcome'
  | 'analysis'
  | 'discussion_decision'
  | 'change_activity'
  | 'admin';

/** Leaf page / sub-section identifier inside the 11-domain sitemap. */
export type SitemapPageId =
  | 'product_map'
  | 'product_overview'
  | 'current_briefing'
  | 'recent_changes'
  | 'vision_principles'
  | 'scope_nonscope'
  | 'roadmap'
  | 'stakeholders_roles'
  | 'needs_values'
  | 'goals_criteria'
  | 'ux_five_levels'
  | 'journey_eight'
  | 'flow_seven_lanes'
  | 'ux_step_player'
  | 'capabilities_fr'
  | 'specifications_list'
  | 'constraints_rules'
  | 'acceptance_criteria'
  | 'system_architecture'
  | 'module_mapping'
  | 'data_ownership'
  | 'quality_gates'
  | 'condition_verification'
  | 'outcome_kpis'
  | 'ux_first_time_eval'
  | 'analysis_seven'
  | 'traceability_reverse'
  | 'gaps_completeness'
  | 'priority_simulator'
  | 'grilling_workspace'
  | 'hypothesis_modeling'
  | 'decision_ledger'
  | 'change_proposals'
  | 'activity_kanban'
  | 'ai_delegation_handoff'
  | 'baselines_history'
  | 'all_features_guide'
  | 'import_export'
  | 'ai_provider_settings';

/** Product edition / virtual projection target per Q321. */
export type ProductEditionMode = 'published' | 'agreed' | 'virtual_cr_a' | 'virtual_cr_b' | 'compare_cr_a';

/** 6-stage realization cell symbol per Q370 (`✓`, `△`, `×`, `?`, `－`). */
export type SixStageSymbol = 'ok' | 'partial' | 'fail' | 'unknown' | 'na';

/** 6-stage realization record for a Need or Specification per Q370. */
export interface SixStageStatus {
  definition: SixStageSymbol;
  design: SixStageSymbol;
  implementation: SixStageSymbol;
  verification: SixStageSymbol;
  release: SixStageSymbol;
  outcome: SixStageSymbol;
}

/** Consensus status separating explicit agreement, comprehensive consent, draft, pending, and rejected (Q303). */
export type ConsensusStatus = 'explicit_agreed' | 'comprehensive_agreed' | 'draft' | 'pending' | 'rejected';

/** Provenance of how a specification/implementation relation was formed (Q55). */
export type ProvenanceKind = 'intentional' | 'retroactive_approved' | 'coincidental_unverified' | 'posthoc_adjusted' | 'hypothesis';

/** Design connection status separated from test results per counterexample E01 (AC-19c). */
export type DesignLinkStatus = 'linked' | 'unlinked' | 'drift';

/** Condition-level verification status per Q35, Q43, and Q291. */
export type VerificationStatus = 'passed' | 'failed' | 'unverified' | 'error' | 'reverify';

/** User outcome status separated from specification compliance per Q11, Q16, and Q294. */
export type OutcomeStatus = 'achieved' | 'shortfall' | 'unmeasured';

/** Human priority override separated from algorithmic priority score per Q297. */
export type HumanPriorityChoice = '最優先着手' | '次期対応' | '保留・様子見' | '未決定';

/** Top-level Product Goal (G1-G6). */
export interface GoalItem {
  id: string;
  title: string;
  outcomeQuestion: string;
  needIds: string[];
}

/** User Need / Value Proposition (N01-N28). */
export interface NeedItem {
  id: string;
  goalId: string;
  name: string;
  stakeholder: string;
  pain: string;
  successCriterion: string;
  observationMethod: string;
  precondition: string;
  requirementSummary: string;
  basisRef: string;
  specIds: string[];
}

/** Specification & User Flow Step (SP-01a..SP-28c, plus optional SIM-066..SIM-520 scale items). */
export interface SpecItem {
  id: string;
  needId: string;
  goalId: string;
  stepIndex: number;
  title: string;
  needName: string;
  stakeholder: string;
  userAction: string;
  systemBehavior: string;
  acceptanceTest: string;
  requirementText: string;
  basisRef: string;
  designModule: string;
  implSymbol: string;
  revision: number;
  consensus: ConsensusStatus;
  provenance: ProvenanceKind;
  designLink: DesignLinkStatus;
  verification: VerificationStatus;
  acceptedByHuman: boolean;
  outcome: OutcomeStatus;
  isBlocker: boolean;
  isSimulated: boolean;
  supersedesIds: string[];
  relatedDecisionIds: string[];
  constraintIds: string[];
}

/** Functional / Non-Functional Requirement reference (FR-01..08, NFR-01..09, UX). */
export interface CapabilityRef {
  id: string;
  title: string;
  category: 'FR' | 'NFR' | 'UX';
  specIds: string[];
}

/** Cross-cutting Product Constraint (C01-C06). */
export interface ConstraintItem {
  id: string;
  title: string;
  decisionNums: number[];
  needIds: string[];
  ruleText: string;
}

/** Customer Journey Stage (Stages 1-8 from journey.txt). */
export interface JourneyStage {
  index: number;
  name: string;
  specIds: string[];
  scenario: string;
  recordedArtifact: string;
  stopCondition: string;
}

/** Empirical Observation / Counterexample Record (E01-E06 from evidence.txt). */
export interface EvidenceItem {
  id: string;
  criterionId: string;
  verdictLabel: string;
  targetBuild: string;
  codeLocation: string;
  observation: string;
  reproductionNote: string;
}

/** Decomposed sub-item inside a Grilling decision for Q287/Q288 reflection auditing. */
export interface DecisionSubItem {
  id: string;
  label: string;
  targetSpecId: string;
  status: 'reflected' | 'partial' | 'unreflected' | 'non_scope' | 'undecided_metric';
  rationale: string;
}

/** Grilling Decision record (Q1-Q378) enriched with verbatim AA wireframes and original Q&A. */
export interface DecisionItem {
  id: string;
  num: number;
  title: string;
  topic: string;
  range: string;
  roundGroup: string;
  originKind: string;
  sourceDoc: string;
  background: string;
  directRefs: string[];
  constraintRefs: string[];
  candidateRefs: string[];
  relatedNeeds: string[];
  verifyTargetView: string;
  verifyAction: string;
  remainingIssue: string;
  promptExcerpt: string;
  options: string[];
  recommendation: string;
  aaDiagram: string;
  userReplyText: string;
  rejectedFirstDraft: {
    rejectedTitle: string;
    rejectedExcerpt: string;
  } | null;
  resolutionState: 'agreed' | 'pending' | 'reconsidering' | 'rejected';
  userSupplementNote: string;
  subItems: DecisionSubItem[];
}

/** Derived sub-topic branched during Grilling per Q308 / Q343. */
export interface DerivedTopicBranch {
  id: string;
  parentDecisionId: string;
  title: string;
  question: string;
  conclusion: string;
  status: 'open' | 'merged';
  createdAt: string;
}

/** Individual change item inside a Change Proposal for partial approval per Q322. */
export interface ProposalDeltaItem {
  id: string;
  specId: string;
  fieldLabel: string;
  beforeText: string;
  afterText: string;
  approved: boolean;
  dependsOnDeltaId?: string;
}

/** 9-stage change activity progress per Q325. */
export interface ChangeActivityProgress {
  purposeAgreed: boolean;
  uxReviewed: 'done' | 'in_progress' | 'todo';
  reqDetailed: 'done' | 'partial' | 'todo';
  specFinalized: 'done' | 'partial' | 'todo';
  designed: 'done' | 'unconfirmed';
  implemented: 'done' | 'partial' | 'unconfirmed';
  verified: 'done' | 'reverify' | 'unexecuted';
  released: boolean;
  outcomeEvaluated: boolean;
}

/** 7-tab Change Proposal contract per Q316, Q318, Q320, Q322, and Q325. */
export interface ChangeProposalItem {
  id: string;
  title: string;
  kanbanStage: '検討中' | '判断待ち' | '実現中' | '評価待ち';
  whyReason: string;
  whatGoal: string;
  successCondition: string;
  undecidedMatters: string[];
  relatedDecisionIds: string[];
  affectedNeedIds: string[];
  itemsToChange: string[];
  itemsToPreserve: string[];
  itemsForbiddenToChange: string[];
  alternativeBTitle: string;
  alternativeBSummary: string;
  statusQuoRisk: string;
  deltas: ProposalDeltaItem[];
  progress: ChangeActivityProgress;
}

/** Unstructured hypothesis / problem node created on the React Flow canvas per Q265 & Q338. */
export interface HypothesisNodeItem {
  id: string;
  title: string;
  rawNote: string;
  matchedGoalId: string;
  matchedNeedIds: string[];
  matchedDecisionIds: string[];
  nonScopeConflict: string | null;
  position: { x: number; y: number };
}

/** Quantitative + qualitative Outcome KPI record per Q294. */
export interface OutcomeKpiItem {
  id: string;
  goalId: string;
  metricName: string;
  beforeValue: string;
  currentValue: string;
  targetValue: string;
  specComplianceSummary: string;
  qualitativeObservation: string;
  status: OutcomeStatus;
}

/** UX First-Time Evaluation Scenario (12 tasks in Q347 + path comparison in Q295). */
export interface UxEvalScenarioItem {
  id: string;
  code: string;
  title: string;
  relatedNeedId: string;
  evaluatorType: 'human' | 'ai' | 'both';
  providedContext: ('url' | 'overview' | 'manual' | 'intent' | 'history' | 'steps')[];
  expectedPath: string[];
  observedPath: string[];
  lostContextPoint: string | null;
  aiMockCompleted: boolean;
  humanFirstTimeResult: 'achieved' | 'shortfall' | 'untested';
  observationNote: string;
}

/** Baseline Snapshot for point-in-time comparison per Q298 & Q346. */
export interface BaselineSnapshotItem {
  id: string;
  name: string;
  capturedAt: string;
  note: string;
  specStates: Record<
    string,
    {
      revision: number;
      title?: string;
      userAction?: string;
      acceptanceTest?: string;
      systemBehavior: string;
      verification: VerificationStatus;
      outcome: OutcomeStatus;
    }
  >;
}

/** Inline observation / issue / question attached to any artifact per Q283. */
export interface FieldAnnotationItem {
  id: string;
  targetKind: EntityKind;
  targetId: string;
  annotationType: 'メモ' | '質問' | '問題指摘' | '改善提案';
  text: string;
  createdAt: string;
}

/** AI background/interactive activity log item shown in Bottom Auxiliary Panel per Q234 & Q241. */
export interface AiActivityLogItem {
  id: string;
  timestamp: string;
  title: string;
  targetLabel: string;
  status: '完了' | '確認待ち' | '実行中';
  summary: string;
}

/** Multi-document workspace tab opened in Region ③ per Q151, Q236, and Q362. */
export interface WorkspaceTabItem {
  key: string;
  title: string;
  kind: 'sitemap_page' | 'domain_overview' | 'entity_detail';
  domainId: SitemapDomainId;
  pageId?: SitemapPageId;
  entityKind?: EntityKind;
  entityId?: string;
  representation?: RepresentationMode;
  lens?: ViewLens;
  pinned?: boolean;
}

/** Priority weight sliders for Q297 decision support. */
export interface PriorityWeights {
  value: number;
  urgency: number;
  ease: number;
  uncertainty: number;
}

/** Preset layout identifier per Q363. */
export type WorkspaceLayoutPreset =
  | 'overview_focus'
  | 'grid_edit'
  | 'graph_explore'
  | 'spec_review_split'
  | 'ux_design_split'
  | 'quality_audit'
  | 'grilling_3col';

/** Sitemap definition metadata for the 11-domain Left Navigation. */
export interface SitemapDomainMeta {
  id: SitemapDomainId;
  label: string;
  purpose: string;
  capabilities: string[];
  pages: {
    id: SitemapPageId;
    label: string;
    defaultMode?: RepresentationMode;
    defaultLens?: ViewLens;
    qRef: string;
  }[];
}
