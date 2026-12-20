export interface HealthInfo {
  status: string;
  ai_provider: string;
  ai_configured?: boolean;
  ai_scope?: 'personal' | 'team' | 'mock';
  ai_login?: string;
  ai_reason?: string;
  github_configured: boolean;
  github_mock_mode?: boolean;
  github_token_set?: boolean;
  github_repo_count?: number;
  github_reason?: string;
  specs_dir?: string;
  specs_loaded?: boolean;
  repo_root?: string;
}

export interface ProductPersona {
  role: string;
  goal: string;
}

export interface ProductCharter {
  loaded: boolean;
  source_file: string;
  name: string;
  tagline: string;
  version: string;
  repo_url: string;
  purpose: string;
  personas: ProductPersona[];
  principles: string[];
  non_goals: string[];
  body_md: string;
}

export type EARSPattern =
  | 'ubiquitous'
  | 'event_driven'
  | 'state_driven'
  | 'unwanted_behavior'
  | 'optional_feature'
  | 'invalid';

export interface EARSLintIssue {
  code: string;
  severity: 'error' | 'warning';
  message: string;
}

export interface EARSClause {
  id: string;
  declared_type?: string;
  pattern: EARSPattern;
  precondition?: string;
  target?: string;
  postcondition?: string;
  valid: boolean;
  issues: EARSLintIssue[];
}

export interface EARSSpecLint {
  spec_key: string;
  clauses: EARSClause[];
  valid: boolean;
  error_count: number;
  warning_count: number;
  summary: string;
}

export interface CodeEvidence {
  spec_key: string;
  ac_id?: string;
  file: string;
  line: number;
  symbol: string;
  package?: string;
  start_line: number;
  snippet: string;
  is_test: boolean;
  status?: 'pass' | 'fail' | 'skip' | 'not_run';
  duration_ms?: number;
  output?: string;
  runner?: string;
}

export interface Item {
  id: string;
  key: string;
  item_type: 'need' | 'story' | 'req' | 'spec' | 'adr' | 'task';
  title: string;
  body_md: string;
  status: string;
  component: string;
  priority: number;
  created_by: string;
  approved_by?: string;
  created_at: string;
  updated_at: string;
}

export interface ItemRevision {
  id: number;
  item_id: string;
  version: number;
  title: string;
  body_md: string;
  status: string;
  changed_by: string;
  change_note: string;
  created_at: string;
}

export interface RollbackItemResponse {
  item: Item;
  restored_from_version: number;
  new_version: number;
}

export interface ItemLink {
  id: number;
  source_id: string;
  source_key: string;
  target_id: string;
  target_key: string;
  link_type: string;
  created_by: string;
}

export interface ConsistencyCheck {
  id: number;
  item_id: string;
  item_key?: string;
  pr_id: number;
  pr_number?: number;
  pr_url?: string;
  checked_sha: string;
  verdict: 'consistent' | 'warning' | 'inconsistent';
  summary: string;
  details_json: string;
  checked_at: string;
}

export interface ACCoverage {
  ac_id: string;
  impl_count: number;
  test_count: number;
  passed_tests: number;
  failed_tests: number;
  has_direct_tag: boolean;
  status: 'verified' | 'static_ok' | 'failed' | 'uncovered';
}

export interface ACCoverageSummary {
  total_ac: number;
  covered_impl_ac: number;
  covered_test_ac: number;
  verified_test_ac: number;
  uncovered_ac_ids: string[];
  has_ac_level_tags: boolean;
  partial_coverage: boolean;
  clauses: ACCoverage[];
}

export interface TracedImpactItem {
  item: Item;
  depth: number;
  via_link_type?: string;
}

export interface ImpactPR {
  id: number;
  owner?: string;
  repo?: string;
  pr_number: number;
  title: string;
  html_url: string;
  state: string;
  ci_status: string;
  linked_keys: string[];
}

export interface ImpactIssue {
  number: number;
  title: string;
  state: string;
  html_url: string;
  labels: string[];
  linked_keys: string[];
}

export interface ImpactSummary {
  affected_items: number;
  affected_specs: number;
  impl_files: number;
  test_functions: number;
  open_prs: number;
  total_prs: number;
  open_issues: number;
  total_issues: number;
}

export interface ItemImpactResponse {
  root: Item;
  downstream_items: TracedImpactItem[];
  implementations: CodeEvidence[];
  tests: CodeEvidence[];
  pull_requests: ImpactPR[];
  issues: ImpactIssue[];
  github_configured: boolean;
  summary: ImpactSummary;
}

export interface SpecSyncFile {
  key: string;
  item_type: string;
  title: string;
  rel_path: string;
  status: 'added' | 'modified' | 'unchanged' | 'disk_only';
  disk_content: string;
  db_content: string;
}

export interface SpecSyncSummary {
  added: number;
  modified: number;
  unchanged: number;
  disk_only: number;
}

export interface SpecsExportPlan {
  specs_dir: string;
  summary: SpecSyncSummary;
  files: SpecSyncFile[];
}

export interface SpecsExportResult {
  specs_dir: string;
  written_count: number;
  written_files: string[];
  skipped_count: number;
}

export interface SpecsPRResult {
  mode: 'git' | 'mock';
  written_files: string[];
  branch: string;
  base_branch: string;
  commit_sha: string;
  pr_number: number;
  pr_url: string;
  pr_title: string;
}

export interface ItemDetailResponse {
  item: Item;
  links: ItemLink[];
  checks: ConsistencyCheck[];
  ears?: EARSSpecLint;
  ac_coverage?: ACCoverageSummary;
  implementations?: CodeEvidence[];
  tests?: CodeEvidence[];
}

export interface SpecAssurance {
  spec: Item;
  req_keys: string[];
  adr_keys: string[];
  ears: EARSSpecLint;
  ac_coverage?: ACCoverageSummary;
  implementations: CodeEvidence[];
  tests: CodeEvidence[];
  latest_pr_check?: ConsistencyCheck;
  drift?: SpecDrift;
  assurance_status: 'verified' | 'static_ok' | 'warning' | 'failed';
}

export interface SpecDrift {
  status: 'ok' | 'warning' | 'unavailable';
  reasons?: string[];
  spec_file?: string;
  spec_last_updated_at?: string;
  impl_last_updated_at?: string;
  impl_commits_since_spec: number;
  drifted_files?: string[];
  undocumented_changes?: string[];
  git_available: boolean;
  shallow_clone?: boolean;
  note?: string;
}

export interface ReqAssurance {
  req: Item;
  story_keys?: string[];
  specs: SpecAssurance[];
  adrs: Item[];
  passed_specs: number;
  total_specs: number;
  health_status: 'verified' | 'static_ok' | 'warning' | 'failed';
}

export interface StoryAssurance {
  story: Item;
  requirements: ReqAssurance[];
  passed_specs: number;
  total_specs: number;
  health_status: 'verified' | 'static_ok' | 'warning' | 'failed';
}

export interface AssuranceSummary {
  total_stories: number;
  total_reqs: number;
  total_specs: number;
  total_adrs: number;
  ears_valid_specs: number;
  impl_covered: number;
  test_covered: number;
  live_tests_total: number;
  live_tests_passed: number;
  live_tests_failed: number;
  drift_warning_specs?: number;
  assurance_score: number;
}

export interface AssuranceReport {
  product: ProductCharter;
  summary: AssuranceSummary;
  stories: StoryAssurance[];
  direct_requirements: ReqAssurance[];
  requirements: ReqAssurance[];
  unlinked_specs: SpecAssurance[];
  orphan_keys: string[];
  repo_root: string;
  specs_dir: string;
  last_static_scan_at: string;
  last_live_run_at?: string;
  live_run_status: 'idle' | 'running' | 'passed' | 'failed' | 'unavailable';
  live_run_duration_ms: number;
  live_run_error?: string;
  runner_summaries?: RunnerRunSummary[];
  drift_git_available?: boolean;
  drift_note?: string;
  next_best_actions?: NextBestAction[];
  healthy?: boolean;
}

export interface RunnerRunSummary {
  name: string;
  kind: string;
  dir?: string;
  status: 'passed' | 'failed' | 'unavailable';
  total: number;
  passed: number;
  failed: number;
  skipped: number;
  duration_ms: number;
  error?: string;
}

export interface AssuranceSnapshot {
  id: number;
  commit_sha: string;
  source: string;
  assurance_score: number;
  ears_valid_specs: number;
  total_specs: number;
  impl_covered: number;
  test_covered: number;
  live_tests_total: number;
  live_tests_passed: number;
  live_tests_failed: number;
  recorded_at: string;
}

export interface NextBestAction {
  rank: number;
  spec_key: string;
  spec_title: string;
  category: 'live_test_fail' | 'missing_test' | 'missing_impl' | 'ears_violation' | string;
  impact_points: number;
  priority_score: number;
  title: string;
  reason: string;
  parent_req_keys?: string[];
  unlocks_full_req: boolean;
}

export interface AssuranceTrendsResponse {
  snapshots: AssuranceSnapshot[];
  latest_score: number;
  previous_score: number;
  delta: number;
  next_best_actions: NextBestAction[];
  healthy: boolean;
}

export interface GrillQuestion {
  id: string;
  category: string;
  question: string;
  options: string[];
  recommended: string;
}

export interface ConflictHint {
  existing_key: string;
  reason: string;
}

export interface TriageResponse {
  session: { id: string; phase: string; turn_count: number };
  triage: {
    suggested_type: string;
    component: string;
    summary: string;
    conflicts: ConflictHint[];
    questions: GrillQuestion[];
  };
  similar_items: Item[];
}

export interface DraftItem {
  temp_id: string;
  item_type: 'story' | 'req' | 'spec' | 'adr' | 'task';
  title: string;
  component: string;
  priority: number;
  body_md: string;
}

export interface DraftLink {
  from_temp_id: string;
  to_ref: string;
  link_type: string;
}

export interface DraftOutput {
  items: DraftItem[];
  links: DraftLink[];
}

export interface SemanticACCheck {
  ac_id: string;
  status: 'pass' | 'fail' | 'missing';
  file: string;
  line: number;
  test_func: string;
  reason: string;
}

export interface VerificationDetails {
  structural?: {
    status: string;
    summary: string;
    impl_files: string[];
    test_files: string[];
    orphan_keys?: string[];
  };
  behavioral?: {
    status: string;
    summary: string;
    checks: { name: string; status: string; conclusion: string }[];
  };
  semantic?: {
    verdict: string;
    summary: string;
    ac_checks: SemanticACCheck[];
    undocumented_changes: string[];
  };
}

export interface TraceMatrixRow {
  req_key: string;
  req_title: string;
  spec_id: string;
  spec_key: string;
  spec_title: string;
  component: string;
  status: string;
  pr_id?: number;
  pr_number?: number;
  pr_url?: string;
  ci_status?: string;
  latest_check?: ConsistencyCheck;
  drift?: SpecDrift;
}

export interface ComponentStat {
  component: string;
  total_items: number;
  req_count: number;
  spec_count: number;
  consistent: number;
  warning: number;
  inconsistent: number;
  unverified: number;
}

export interface GitHubRepo {
  id: number;
  owner: string;
  repo: string;
  default_branch: string;
  local_path: string;
}

export interface ImplJob {
  id: string;
  item_id: string;
  item_key: string;
  mode: 'local' | 'github';
  status: string;
  branch_name: string;
  pr_url: string;
  issue_url: string;
  log_text: string;
  started_by: string;
  created_at: string;
}

export async function apiFetch<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(opts.headers as Record<string, string> | undefined),
  };
  const res = await fetch(path, { ...opts, headers });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || `HTTP ${res.status}`);
  }
  return data as T;
}

// @relation(SPEC-023)
export interface AIProviderConfig {
  provider:
    | 'copilot-sdk'
    | 'anthropic'
    | 'claude-cli'
    | 'openai'
    | 'codex-cli'
    | 'gemini'
    | 'antigravity-cli'
    | 'gemini-cli'
    | 'cli'
    | 'http'
    | 'mock'
    | string;
  model: string;
  cli_path: string;
  cli_url: string;
  cli_cmd: string;
  api_url: string;
  token_set: boolean;
  active_name: string;
  configured: boolean;
  reason: string;
}

export interface AISessionStatus {
  connected: boolean;
  provider?: string;
  mode?: 'oauth' | 'pat' | 'api-key' | 'local-cli' | '';
  login?: string;
  model?: string;
  effective_scope: 'personal' | 'team' | 'mock';
  effective_provider: string;
  oauth_available: boolean;
  local_cli_detected: boolean;
  local_cli_path?: string;
  detected_clis?: Record<string, boolean>;
  team_configured: boolean;
  team_provider: string;
  team_reason?: string;
}

export interface AITestResponse {
  ok: boolean;
  provider: string;
  scope?: 'personal' | 'team' | 'mock';
  latency_ms: number;
  reply?: string;
  error?: string;
}

export interface AIChatMessage {
  role: 'user' | 'assistant';
  content: string;
}

export interface AIChatResponse {
  reply: string;
  provider: string;
  scope?: 'personal' | 'team' | 'mock';
  login?: string;
  context_label: string;
}

export interface AdminStatus {
  configured: boolean;
  bootstrap_token?: boolean;
  proxy_enabled?: boolean;
  authenticated: boolean;
  can_manage: boolean;
  role?: 'admin' | 'user';
  user?: string;
  auth_method?: 'none' | 'token' | 'proxy_sso';
}

export interface AvailableModel {
  id: string;
  name: string;
}

export interface AIModelsResponse {
  connected: boolean;
  scope: 'personal' | 'team' | 'mock';
  provider: string;
  models: AvailableModel[];
  note?: string;
  error?: string;
}

export interface LinkedSpecSummary {
  key: string;
  item_type: string;
  title: string;
  component: string;
  verdict?: string;
}

export interface IssueProjectBinding {
  project_id: string;
  project_title: string;
  item_id: string;
  status_field_id?: string;
  status_id?: string;
  status_name?: string;
}

export interface GitHubMilestoneRef {
  number: number;
  title: string;
  state: string;
  due_on?: string;
}

export interface GitHubWorkspaceIssue {
  number: number;
  node_id: string;
  title: string;
  body: string;
  state: string;
  state_reason?: string;
  html_url: string;
  labels: string[];
  assignees: string[];
  milestone?: GitHubMilestoneRef;
  comments: number;
  created_at: string;
  updated_at: string;
  linked_keys: string[];
  feature_component?: string;
  linked_specs: LinkedSpecSummary[];
  project_item?: IssueProjectBinding;
}

export interface GitHubMilestone {
  number: number;
  title: string;
  description: string;
  state: string;
  due_on?: string;
  planning_mode: 'time_boxed' | 'scope_boxed';
  open_issues: number;
  closed_issues: number;
  html_url: string;
  updated_at: string;
}

export interface MilestoneReadiness {
  milestone_number: number;
  title: string;
  description: string;
  state: string;
  due_on?: string;
  planning_mode: 'time_boxed' | 'scope_boxed';
  html_url: string;
  open_issues: number;
  closed_issues: number;
  total_issues: number;
  issue_completion_pct: number;
  linked_specs_total: number;
  linked_specs_passed: number;
  spec_pass_pct: number;
  linked_stories: LinkedSpecSummary[];
  linked_specs: LinkedSpecSummary[];
}

export interface GitHubRelease {
  id: number;
  tag_name: string;
  name: string;
  body: string;
  draft: boolean;
  prerelease: boolean;
  html_url: string;
  created_at: string;
  published_at?: string;
}

export interface GitHubProjectStatusOption {
  id: string;
  name: string;
}

export interface GitHubProjectV2Item {
  item_id: string;
  content_type: string;
  issue_number?: number;
  title: string;
  state?: string;
  url?: string;
  status_id?: string;
  status_name?: string;
  repo_owner?: string;
  repo_name?: string;
}

export interface GitHubProjectV2 {
  id: string;
  number: number;
  title: string;
  url: string;
  status_field_id?: string;
  status_options: GitHubProjectStatusOption[];
  items: GitHubProjectV2Item[];
}

export interface GitHubWorkspaceRepo {
  id: number;
  owner: string;
  repo: string;
  default_branch: string;
}

export interface GitHubWorkspaceOverview {
  configured: boolean;
  mock_mode?: boolean;
  reason?: string;
  repos: GitHubWorkspaceRepo[];
  active_repo?: GitHubWorkspaceRepo;
  issues: GitHubWorkspaceIssue[];
  milestones: GitHubMilestone[];
  releases: GitHubRelease[];
  projects: GitHubProjectV2[];
  projects_available: boolean;
  projects_reason?: string;
  readiness: MilestoneReadiness[];
}

export interface ReleaseNotesPreview {
  suggested_name: string;
  markdown: string;
  closed_count: number;
  open_count: number;
  spec_count: number;
}

export interface DiscoveryInsight {
  id: string;
  key: string;
  title: string;
  source_type: 'manual_voice' | 'auto_market_signal';
  insight_kind: 'pain_point' | 'opportunity' | 'competitor' | 'market_trend' | 'customer_voice';
  target_persona: string;
  evidence_source: string;
  competitor_name?: string;
  severity: number;
  summary_md: string;
  status: 'active' | 'addressed' | 'archived';
  created_by: string;
  created_at: string;
  updated_at: string;
  linked_stories?: string[];
}

export interface DiscoveryGapReport {
  unlinked_stories: Item[];
  unaddressed_high_priority_insights: DiscoveryInsight[];
}

export interface DiscoveryListResponse {
  insights: DiscoveryInsight[];
  gaps: DiscoveryGapReport;
  stories: Item[];
}

export interface DiscoverySyncDiffItem {
  key: string;
  title: string;
  file: string;
  sync_state: 'in_sync' | 'only_in_db' | 'only_in_git' | 'modified';
  details?: string;
}

export interface DiscoverySyncDiffReport {
  discovery_dir: string;
  items: DiscoverySyncDiffItem[];
  in_sync_count: number;
  dirty_count: number;
}

export interface ProductCharterDiff {
  source_file: string;
  has_changes: boolean;
  current_md: string;
  proposed_md: string;
  unified_diff: string;
  git_head_diff?: string;
}

export interface StrategyProgress {
  story_count: number;
  req_count: number;
  spec_count: number;
  ears_compliant_count: number;
  ears_compliance_pct: number;
  impl_evidenced_count: number;
  impl_coverage_pct: number;
  tests_passed: number;
  tests_total: number;
  test_pass_pct: number;
  verified_spec_count: number;
  overall_readiness_pct: number;
  has_story_gap: boolean;
  downstream_reqs: string[];
  downstream_specs: string[];
}

export interface StrategyTheme {
  id: string;
  key: string;
  title: string;
  objective: string;
  target_persona: string;
  kpi_name: string;
  kpi_target: string;
  kpi_current: string;
  kpi_unit: string;
  priority_score: number;
  timeframe: string;
  status: 'active' | 'achieved' | 'paused' | 'archived';
  linked_stories: string[];
  created_by: string;
  created_at: string;
  updated_at: string;
  progress: StrategyProgress;
}

export interface StrategyThemesResponse {
  themes: StrategyTheme[];
  unlinked_stories: Item[];
  all_stories: Item[];
}

export interface StrategySyncDiffEntry {
  key: string;
  title: string;
  status: 'in_sync' | 'only_in_db' | 'only_in_git' | 'modified';
  file?: string;
}

export interface StrategySyncDiffResponse {
  product_diff: ProductCharterDiff;
  themes: StrategySyncDiffEntry[];
}

export interface ReleaseDeferredItem {
  title: string;
  category: 'deferred' | 'wont';
  reason: string;
  spec_key?: string;
}

export interface ReleaseStrategy {
  id: string;
  repo_owner: string;
  repo_name: string;
  milestone_number: number;
  milestone_title: string;
  strategy_key: string;
  planning_mode: 'time_boxed' | 'scope_boxed';
  planning_rationale: string;
  deferred_items: ReleaseDeferredItem[];
  updated_by: string;
  created_at: string;
  updated_at: string;
}

export interface StrategySourceNode {
  key: string;
  title: string;
  source_kind: 'strategy_theme' | 'story';
  linked_stories: string[];
  linked_specs_count: number;
  linked_milestones: number[];
  missing_stories: boolean;
  missing_specs: boolean;
  missing_milestones: boolean;
}

export interface UnlinkedMilestoneGap {
  number: number;
  title: string;
  state: string;
  planning_mode: string;
  open_issues: number;
  closed_issues: number;
}

export interface StrategyCoverageSummary {
  total_strategies: number;
  unstarted_strategies: number;
  total_milestones: number;
  unlinked_milestones_count: number;
  deferred_items_count: number;
}

export interface StrategyCoverageDiagnostics {
  github_configured: boolean;
  mock_mode: boolean;
  repo_owner?: string;
  repo_name?: string;
  strategy_sources: StrategySourceNode[];
  unstarted_strategies: StrategySourceNode[];
  unlinked_milestones: UnlinkedMilestoneGap[];
  summary: StrategyCoverageSummary;
}

export interface EARSLintIssueSummary {
  code: string;
  severity: 'error' | 'warning' | string;
  message: string;
}

export interface EARSSpecValidation {
  spec_key: string;
  valid: boolean;
  error_count: number;
  warning_count: number;
  summary: string;
  issues: EARSLintIssueSummary[];
}

export interface NonGoalConflict {
  non_goal: string;
  reason: string;
  severity: 'warning' | 'conflict' | string;
}

export interface StrategyReviewProposal {
  action: 'keep' | 'update' | 'new' | string;
  theme_key: string;
  title: string;
  rationale: string;
  suggested_priority: number;
  non_goal_conflicts: NonGoalConflict[];
}

export interface UpstreamDraftItem {
  temp_id: string;
  item_type: 'story' | 'req' | 'spec' | 'adr' | string;
  title: string;
  component: string;
  priority: number;
  body_md: string;
  source_insight_ref?: string;
  ears_lint?: EARSSpecValidation;
}

export interface GitHubIssueProposal {
  title: string;
  body: string;
  labels: string[];
  linked_temp_id: string;
}

export interface UpstreamCascadeOutput {
  summary: string;
  strategy_proposal: StrategyReviewProposal;
  items: UpstreamDraftItem[];
  links: DraftLink[];
  github_issues: GitHubIssueProposal[];
}

export interface ProposalQueueItem {
  id: string;
  source_type: 'voice' | 'diagnosis' | 'manual' | string;
  source_ref: string;
  source_text: string;
  status: 'proposed' | 'approved' | 'deferred' | string;
  proposal_json: string;
  non_goal_conflicts_json: string;
  override_reason: string;
  defer_reason: string;
  approved_keys_json: string;
  created_by: string;
  reviewed_by: string;
  reviewed_at?: string;
  created_at: string;
  updated_at: string;
}

export interface UpstreamProposalResponse {
  queue_item: ProposalQueueItem;
  cascade: UpstreamCascadeOutput;
  non_goal_conflicts: NonGoalConflict[];
}

export interface UpstreamApproveResult {
  queue_item: ProposalQueueItem;
  created_items: Item[];
  temp_to_key: Record<string, string>;
  gitops_exported: boolean;
}

export interface MarketWatchlist {
  id: string;
  name: string;
  kind: 'competitor_repo' | 'product' | 'keyword' | string;
  target: string;
  interval_hours: number;
  enabled: boolean;
  last_run_at?: string;
  created_at: string;
  updated_at: string;
}

export interface MarketSignal {
  id: string;
  watchlist_id?: string;
  source_kind: 'market_signal' | 'customer_voice' | string;
  title: string;
  summary: string;
  source_url: string;
  dedupe_hash: string;
  captured_at: string;
  created_at: string;
}

export interface WatchlistRunResult {
  watchlist_id: string;
  watchlist_name: string;
  extracted_count: number;
  inserted_count: number;
  skipped_duplicates: number;
  signals: MarketSignal[];
}

export interface DiagnosisGap {
  id: string;
  title: string;
  description: string;
  severity: 'high' | 'medium' | 'low' | string;
  evidence_refs: string[];
  recommended_action: string;
  suggested_prompt: string;
}

export interface ValueDiagnosisReportRow {
  id: string;
  trigger_mode: 'manual' | 'scheduled' | string;
  summary: string;
  strengths_json: string;
  gaps_json: string;
  obsolescence_risks_json: string;
  non_goal_boundaries_json: string;
  signal_count: number;
  voice_count: number;
  created_by: string;
  created_at: string;
}

export interface ParsedDiagnosisReport {
  report: ValueDiagnosisReportRow;
  strengths: string[];
  gaps: DiagnosisGap[];
  obsolescence_risks: string[];
  non_goal_boundaries: string[];
}

export interface FlowStageMetric {
  stage_key: string;
  label: string;
  description: string;
  median_hours: number;
  p75_hours: number;
  sample_count: number;
  status: 'ok' | 'warn' | 'bottleneck' | string;
}

export interface FlowBottleneckItem {
  kind: 'issue' | 'pr' | string;
  ref: string;
  title: string;
  component: string;
  stage: string;
  stalled_days: number;
  reason: string;
  html_url?: string;
}

export interface ComponentFlowMetric {
  component: string;
  label: string;
  spec_count: number;
  avg_lead_hours: number;
  rework_count: number;
  ng_rate_pct: number;
  status: 'ok' | 'warn' | 'bottleneck' | string;
}

export interface FlowBottleneckReport {
  mock_mode: boolean;
  repo_full_name: string;
  stages: FlowStageMetric[];
  bottlenecks: FlowBottleneckItem[];
  by_component: ComponentFlowMetric[];
  quality_rework_summary: string;
  focus_stage: string;
  generated_at: string;
}
