/**
 * @fileoverview Pure domain invariants, 4-rate verification math (Q291),
 * 6-stage realization matrix (Q370), completeness & E01 independence checks,
 * Q287/Q288 decision completion guards, Q307 premise-change detector,
 * Q321 virtual edition projection, and Q297/Q298 analysis computations.
 */

import type {
  BaselineSnapshotItem,
  ChangeProposalItem,
  DecisionItem,
  DesignLinkStatus,
  GoalItem,
  NeedItem,
  OutcomeStatus,
  PriorityWeights,
  ProductEditionMode,
  ProvenanceKind,
  SixStageStatus,
  SixStageSymbol,
  SpecItem,
  VerificationStatus,
} from './types';

/** Display metadata for verification status with non-color-dependent symbols. */
export const VERIFICATION_LABELS: Record<
  VerificationStatus,
  { symbol: string; label: string; tagColor: 'success' | 'error' | 'default' | 'warning' | 'processing' }
> = {
  passed: { symbol: '✓', label: '適合 (合格)', tagColor: 'success' },
  failed: { symbol: '×', label: '不適合', tagColor: 'error' },
  unverified: { symbol: '○', label: '未検証', tagColor: 'default' },
  error: { symbol: '!', label: '実行エラー', tagColor: 'warning' },
  reverify: { symbol: '↻', label: '再検証待ち', tagColor: 'processing' },
};

/** Display metadata for user outcome status (independent from verification). */
export const OUTCOME_LABELS: Record<
  OutcomeStatus,
  { symbol: string; label: string; tagColor: 'success' | 'warning' | 'default' }
> = {
  achieved: { symbol: '★', label: '成果達成', tagColor: 'success' },
  shortfall: { symbol: '▲', label: '成果未達', tagColor: 'warning' },
  unmeasured: { symbol: '？', label: '成果未評価', tagColor: 'default' },
};

/** Display metadata for design link status (independent from verification per E01). */
export const DESIGN_LINK_LABELS: Record<
  DesignLinkStatus,
  { symbol: string; label: string; tagColor: 'blue' | 'warning' | 'error' }
> = {
  linked: { symbol: '●', label: '設計接続済', tagColor: 'blue' },
  unlinked: { symbol: '◇', label: '設計未接続', tagColor: 'warning' },
  drift: { symbol: '≠', label: '設計乖離あり', tagColor: 'error' },
};

/** Display metadata for provenance kind per Q55. */
export const PROVENANCE_LABELS: Record<
  ProvenanceKind,
  { symbol: string; label: string; needsReview: boolean }
> = {
  intentional: { symbol: '✓', label: '意図して実現', needsReview: false },
  retroactive_approved: { symbol: '◎', label: '既存実装を追認', needsReview: false },
  coincidental_unverified: { symbol: '？', label: '偶然一致・経緯未確認', needsReview: true },
  posthoc_adjusted: { symbol: '△', label: '後付け整合・要監査', needsReview: true },
  hypothesis: { symbol: '◇', label: '仮説段階', needsReview: true },
};

/** Display metadata for 6-stage realization symbols per Q370. */
export const SIX_STAGE_META: Record<
  SixStageSymbol,
  { glyph: string; label: string; bg: string; fg: string }
> = {
  ok: { glyph: '✓', label: '完了・確認済', bg: '#e6f4ea', fg: '#137333' },
  partial: { glyph: '△', label: '一部・再確認要', bg: '#fef7e0', fg: '#a86200' },
  fail: { glyph: '×', label: '不適合・未達', bg: '#fce8e6', fg: '#c5221f' },
  unknown: { glyph: '?', label: '未評価・経緯不明', bg: '#e8f0fe', fg: '#1967d2' },
  na: { glyph: '－', label: '未着手', bg: '#f1f3f4', fg: '#5f6368' },
};

/** Four separated verification rates defined in Q291 + release gate blocker summary (Q292). */
export interface SeparatedFourRates {
  total: number;
  passed: number;
  failed: number;
  unverified: number;
  error: number;
  reverify: number;
  /** (passed + failed + error) / total */
  executionRate: number;
  /** (passed + failed) / total */
  determinableRate: number;
  /** passed / (passed + failed) */
  determinedPassRate: number;
  /** passed / total */
  fullComplianceRate: number;
  /** Specs that passed verification yet failed to achieve user outcome (Q11/Q16/Q285). */
  passedButOutcomeShortfall: number;
  /** Specs that passed verification yet have unverified provenance (Q55). */
  passedButProvenanceUnverified: number;
  /** Specs with unlinked/drifted design (E01: counted independently without hiding test failures!). */
  designUnlinkedCount: number;
  /** Critical blockers preventing release regardless of high pass percentage (Q292). */
  releaseBlockerCount: number;
  canRelease: boolean;
}

/**
 * Computes Q291's 4 distinct verification rates and Q292/E01 independent counters.
 * Verified against Q291 benchmark: Passed=70, Failed=10, Unverified=15, Error=5 -> 85%, 80%, 87.5%, 70%.
 */
export function computeSeparatedFourRates(specs: SpecItem[]): SeparatedFourRates {
  const total = specs.length;
  if (total === 0) {
    return {
      total: 0,
      passed: 0,
      failed: 0,
      unverified: 0,
      error: 0,
      reverify: 0,
      executionRate: 0,
      determinableRate: 0,
      determinedPassRate: 0,
      fullComplianceRate: 0,
      passedButOutcomeShortfall: 0,
      passedButProvenanceUnverified: 0,
      designUnlinkedCount: 0,
      releaseBlockerCount: 0,
      canRelease: false,
    };
  }

  let passed = 0;
  let failed = 0;
  let unverified = 0;
  let error = 0;
  let reverify = 0;
  let passedButOutcomeShortfall = 0;
  let passedButProvenanceUnverified = 0;
  let designUnlinkedCount = 0;
  let releaseBlockerCount = 0;

  for (const s of specs) {
    if (s.verification === 'passed') passed += 1;
    else if (s.verification === 'failed') failed += 1;
    else if (s.verification === 'unverified') unverified += 1;
    else if (s.verification === 'error') error += 1;
    else if (s.verification === 'reverify') reverify += 1;

    if (s.verification === 'passed' && s.outcome === 'shortfall') {
      passedButOutcomeShortfall += 1;
    }
    if (s.verification === 'passed' && PROVENANCE_LABELS[s.provenance].needsReview) {
      passedButProvenanceUnverified += 1;
    }
    if (s.designLink !== 'linked') {
      designUnlinkedCount += 1;
    }
    if (s.isBlocker && s.verification !== 'passed') {
      releaseBlockerCount += 1;
    }
  }

  const executed = passed + failed + error;
  const determinable = passed + failed;

  const round1 = (v: number) => Math.round(v * 10) / 10;

  return {
    total,
    passed,
    failed,
    unverified,
    error,
    reverify,
    executionRate: round1((executed / total) * 100),
    determinableRate: round1((determinable / total) * 100),
    determinedPassRate: determinable > 0 ? round1((passed / determinable) * 100) : 0,
    fullComplianceRate: round1((passed / total) * 100),
    passedButOutcomeShortfall,
    passedButProvenanceUnverified,
    designUnlinkedCount,
    releaseBlockerCount,
    canRelease: releaseBlockerCount === 0 && failed === 0,
  };
}

/**
 * Computes 7-slot information completeness percentage for a Specification per Q173.
 * Slots: stakeholder, requirementText, userAction, systemBehavior, acceptanceTest, designModule, relatedDecisionIds.
 */
export function computeSpecCompleteness(spec: SpecItem): { percent: number; missingSlots: string[] } {
  const checks: [string, boolean][] = [
    ['対象利用者', Boolean(spec.stakeholder.trim())],
    ['上位要件', Boolean(spec.requirementText.trim())],
    ['利用者操作', Boolean(spec.userAction.trim())],
    ['仕様・システム応答', Boolean(spec.systemBehavior.trim())],
    ['受入確認条件', Boolean(spec.acceptanceTest.trim())],
    ['設計・実装接続', spec.designLink === 'linked' && Boolean(spec.designModule.trim())],
    ['判断根拠(Qリンク)', spec.relatedDecisionIds.length > 0],
  ];
  const missingSlots = checks.filter(([, ok]) => !ok).map(([name]) => name);
  const filled = checks.length - missingSlots.length;
  return {
    percent: Math.round((filled / checks.length) * 100),
    missingSlots,
  };
}

/**
 * Computes the 6-stage realization row (`定義・設計・実装・検証・提供・成果`) per Q370 for a SpecItem.
 */
export function computeSpecSixStage(spec: SpecItem): SixStageStatus {
  const definition: SixStageSymbol =
    spec.consensus === 'explicit_agreed' || spec.consensus === 'comprehensive_agreed'
      ? 'ok'
      : spec.consensus === 'draft'
        ? 'partial'
        : 'unknown';

  const design: SixStageSymbol =
    spec.designLink === 'linked' ? 'ok' : spec.designLink === 'drift' ? 'partial' : 'na';

  const implementation: SixStageSymbol =
    spec.designLink === 'unlinked'
      ? 'na'
      : spec.provenance === 'hypothesis'
        ? 'partial'
        : 'ok';

  const verification: SixStageSymbol =
    spec.verification === 'passed'
      ? PROVENANCE_LABELS[spec.provenance].needsReview
        ? 'unknown'
        : 'ok'
      : spec.verification === 'failed'
        ? 'fail'
        : spec.verification === 'reverify' || spec.verification === 'error'
          ? 'partial'
          : 'na';

  const release: SixStageSymbol =
    spec.acceptedByHuman && spec.verification === 'passed'
      ? 'ok'
      : spec.verification === 'passed'
        ? 'partial'
        : 'na';

  const outcome: SixStageSymbol =
    spec.outcome === 'achieved' ? 'ok' : spec.outcome === 'shortfall' ? 'fail' : 'unknown';

  return { definition, design, implementation, verification, release, outcome };
}

/**
 * Aggregates 6-stage realization row (`定義・設計・実装・検証・提供・成果`) across a Need's specs per Q370.
 */
export function computeNeedSixStage(specs: SpecItem[]): SixStageStatus {
  if (specs.length === 0) {
    return { definition: 'na', design: 'na', implementation: 'na', verification: 'na', release: 'na', outcome: 'na' };
  }
  const rows = specs.map(computeSpecSixStage);
  const fold = (key: keyof SixStageStatus): SixStageSymbol => {
    const vals = rows.map((r) => r[key]);
    if (vals.includes('fail')) return 'fail';
    if (vals.every((v) => v === 'ok')) return 'ok';
    if (vals.includes('unknown')) return 'unknown';
    if (vals.includes('ok') || vals.includes('partial')) return 'partial';
    return 'na';
  };
  return {
    definition: fold('definition'),
    design: fold('design'),
    implementation: fold('implementation'),
    verification: fold('verification'),
    release: fold('release'),
    outcome: fold('outcome'),
  };
}

/**
 * Evaluates Q287/Q288 completion guard on a Grilling decision.
 * A decision is ONLY complete if every sub-item is either `reflected` or explicitly `non_scope` with rationale.
 */
export function evaluateDecisionCompletion(decision: DecisionItem): {
  isComplete: boolean;
  reflectedCount: number;
  totalSubItems: number;
  statusLabel: '反映完了' | '一部未反映' | '評価保留' | '未反映';
  blockerSummary: string;
} {
  if (decision.resolutionState === 'pending') {
    return {
      isComplete: false,
      reflectedCount: 0,
      totalSubItems: decision.subItems.length,
      statusLabel: '評価保留',
      blockerSummary: '発案者による本番採否・評価が保留されています（Q365〜Q371）',
    };
  }
  const total = decision.subItems.length;
  if (total === 0) {
    const hasDirect = decision.directRefs.length > 0;
    return {
      isComplete: hasDirect,
      reflectedCount: hasDirect ? 1 : 0,
      totalSubItems: 1,
      statusLabel: hasDirect ? '反映完了' : '未反映',
      blockerSummary: hasDirect ? '' : '製品定義への直接参照またはサブ項目照合が未登録です',
    };
  }

  const doneItems = decision.subItems.filter(
    (sub) =>
      sub.status === 'reflected' ||
      (sub.status === 'non_scope' && sub.rationale.trim().length > 0)
  );
  const isComplete = doneItems.length === total;
  const remaining = decision.subItems.filter((sub) => !doneItems.includes(sub));

  return {
    isComplete,
    reflectedCount: doneItems.length,
    totalSubItems: total,
    statusLabel: isComplete ? '反映完了' : doneItems.length > 0 ? '一部未反映' : '未反映',
    blockerSummary: isComplete
      ? ''
      : `未完了サブ項目 ${remaining.length}件: ${remaining.map((r) => r.label).join(' / ')}`,
  };
}

/**
 * Projects specifications under the selected ProductEditionMode per Q321.
 * Virtual editions apply unapproved proposal deltas as `draft` + `reverify` and `acceptedByHuman: false`,
 * guaranteeing proposed features are NEVER mistakenly marked as passed or released!
 */
export function projectSpecsForEdition(
  baseSpecs: SpecItem[],
  edition: ProductEditionMode,
  proposals: ChangeProposalItem[]
): SpecItem[] {
  if (edition === 'published') {
    return baseSpecs;
  }
  if (edition === 'agreed') {
    return baseSpecs.map((s) =>
      s.consensus === 'draft'
        ? { ...s, consensus: 'comprehensive_agreed' }
        : s
    );
  }

  const targetProposal =
    edition === 'virtual_cr_b'
      ? proposals[1] ?? proposals[0]
      : proposals[0];

  if (!targetProposal) return baseSpecs;

  const deltaBySpec = new Map<string, string>();
  for (const d of targetProposal.deltas) {
    deltaBySpec.set(d.specId, d.afterText);
  }

  return baseSpecs.map((s) => {
    const nextText = deltaBySpec.get(s.id);
    if (!nextText) return s;
    return {
      ...s,
      systemBehavior: nextText,
      consensus: 'draft',
      verification: s.verification === 'passed' ? 'reverify' : s.verification,
      acceptedByHuman: false,
    };
  });
}

/**
 * Computes Q297 strategic improvement priority scores while keeping human decisions separate.
 */
export function computeImprovementPriorities(
  specs: SpecItem[],
  weights: PriorityWeights
): {
  specId: string;
  needId: string;
  goalId: string;
  title: string;
  score: number;
  reasons: string[];
}[] {
  return specs
    .filter((s) => !s.isSimulated)
    .map((s) => {
      const reasons: string[] = [];
      let valuePart = 0;
      let urgencyPart = 0;
      let easePart = 0;
      let uncertaintyPart = 0;

      if (s.outcome === 'shortfall') {
        valuePart += 10;
        reasons.push('仕様適合に対して利用者成果が未達');
      } else if (s.outcome === 'unmeasured') {
        valuePart += 5;
      }

      if (s.verification === 'failed' || s.isBlocker) {
        urgencyPart += 12;
        if (s.verification === 'failed') reasons.push('検証で不適合が発生');
        if (s.isBlocker && s.verification !== 'passed') reasons.push('提供阻止ブロッカー');
      } else if (s.verification === 'reverify' || s.verification === 'error') {
        urgencyPart += 7;
        reasons.push('版変更後の再検証待ち');
      }

      if (s.designLink === 'linked') {
        easePart += 6;
      } else {
        uncertaintyPart += 8;
        reasons.push('設計参照が未接続または乖離');
      }

      if (PROVENANCE_LABELS[s.provenance].needsReview) {
        uncertaintyPart += 9;
        reasons.push('成立経緯が未確認（偶然一致/仮説）');
      }

      const raw =
        valuePart * weights.value +
        urgencyPart * weights.urgency +
        easePart * weights.ease +
        uncertaintyPart * weights.uncertainty;

      return {
        specId: s.id,
        needId: s.needId,
        goalId: s.goalId,
        title: s.title,
        score: Math.min(99, Math.round(raw / 1.6)),
        reasons: reasons.length > 0 ? reasons : ['定常監視対象'],
      };
    })
    .sort((a, b) => b.score - a.score || a.specId.localeCompare(b.specId));
}

/**
 * Computes point-in-time difference between a saved BaselineSnapshotItem and current specs (Q298/Q346).
 */
export function computeBaselineDiff(baseline: BaselineSnapshotItem, currentSpecs: SpecItem[]) {
  const realSpecs = currentSpecs.filter((s) => !s.isSimulated);
  const addedSpecIds: string[] = [];
  const changedSpecs: {
    specId: string;
    title: string;
    revBefore: number;
    revAfter: number;
    verBefore: VerificationStatus;
    verAfter: VerificationStatus;
    outcomeBefore: OutcomeStatus;
    outcomeAfter: OutcomeStatus;
    behaviorChanged: boolean;
  }[] = [];

  for (const s of realSpecs) {
    const prev = baseline.specStates[s.id];
    if (!prev) {
      addedSpecIds.push(s.id);
      continue;
    }
    const behaviorChanged = prev.systemBehavior !== s.systemBehavior;
    if (
      (prev.title !== undefined && prev.title !== s.title) ||
      (prev.userAction !== undefined && prev.userAction !== s.userAction) ||
      (prev.acceptanceTest !== undefined && prev.acceptanceTest !== s.acceptanceTest) ||
      prev.revision !== s.revision ||
      prev.verification !== s.verification ||
      prev.outcome !== s.outcome ||
      behaviorChanged
    ) {
      changedSpecs.push({
        specId: s.id,
        title: s.title,
        revBefore: prev.revision,
        revAfter: s.revision,
        verBefore: prev.verification,
        verAfter: s.verification,
        outcomeBefore: prev.outcome,
        outcomeAfter: s.outcome,
        behaviorChanged,
      });
    }
  }

  const currentIds = new Set(realSpecs.map((s) => s.id));
  const archivedSpecIds = Object.keys(baseline.specStates).filter((id) => !currentIds.has(id));

  return {
    baselineId: baseline.id,
    baselineName: baseline.name,
    addedSpecIds,
    archivedSpecIds,
    changedSpecs,
  };
}

/**
 * Matches an unstructured hypothesis or user request against existing Goals, Needs, and Decisions,
 * flagging Q166 non-scope conflicts when IDE / code-editing features are proposed (Q265, Q338).
 */
export function matchHypothesisToSsot(
  text: string,
  goals: GoalItem[],
  needs: NeedItem[],
  decisions: DecisionItem[]
): {
  matchedGoalId: string;
  matchedNeedIds: string[];
  matchedDecisionIds: string[];
  nonScopeConflict: string | null;
} {
  const norm = text.toLowerCase();
  const ideKeywords = ['ide', 'コードエディタ', 'ソースコード編集', 'デバッガ', 'シンタックスハイライト', 'コンパイラ内蔵'];
  const hitIde = ideKeywords.find((kw) => norm.includes(kw));

  const nonScopeConflict = hitIde
    ? `Q166・Q197 非スコープ衝突警告: 「${hitIde}」に関する提案は Q166（DemiurgeはIDEではなく共通理解と意思決定支援を主目的とし、本格的なコード編集はVisual StudioやClaude Code等の外部環境に委ねる）と衝突します。`
    : null;

  const tokens = text
    .split(/[\s、。・,./()「」]+/)
    .map((t) => t.trim())
    .filter((t) => t.length >= 2);

  const scoredNeeds = needs
    .map((n) => {
      const hay = `${n.name} ${n.pain} ${n.successCriterion} ${n.requirementSummary}`;
      const score = tokens.reduce((acc, tk) => (hay.includes(tk) ? acc + 2 : acc), 0);
      return { id: n.id, goalId: n.goalId, score };
    })
    .filter((x) => x.score > 0)
    .sort((a, b) => b.score - a.score);

  const matchedNeedIds = scoredNeeds.slice(0, 3).map((x) => x.id);
  const matchedGoalId = scoredNeeds[0]?.goalId ?? goals[0]?.id ?? 'G1';

  const scoredDecisions = decisions
    .filter((d) => !d.id.startsWith('SIM'))
    .map((d) => {
      const hay = `${d.title} ${d.topic} ${d.background}`;
      const score = tokens.reduce((acc, tk) => (hay.includes(tk) ? acc + 1 : acc), 0);
      return { id: d.id, score };
    })
    .filter((x) => x.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, 4)
    .map((x) => x.id);

  if (nonScopeConflict && !scoredDecisions.includes('Q166')) {
    scoredDecisions.unshift('Q166');
  }

  return {
    matchedGoalId,
    matchedNeedIds: matchedNeedIds.length > 0 ? matchedNeedIds : ['N01'],
    matchedDecisionIds: scoredDecisions.length > 0 ? scoredDecisions : ['Q166', 'Q265'],
    nonScopeConflict,
  };
}

/**
 * Classifies downstream impacts into 4 buckets when a foundational premise/decision is changed (Q307).
 */
export function detectPremiseChangeImpact(decisionId: string): {
  oldPremise: string;
  newDirection: string;
  reconsiderRequired: string[];
  partialAdjust: string[];
  stillValid: string[];
  newlyMissing: string[];
} {
  if (decisionId === 'Q166') {
    return {
      oldPremise: 'Q166初案: プロダクト開発のための統合開発環境（IDE）',
      newDirection: 'Q166再定義: 人間とAIの共通理解と次の意思決定を支援する製品（コード編集は外部IDEへ委任）',
      reconsiderRequired: ['初期起動画面と総合ビューの主役 (Q246/Q251)', 'ナビゲーション11領域の優先配置 (Q198/Q236)', 'AIの主役割（コード生成より整理・矛盾検出を優先 Q221）'],
      partialAdjust: ['開発活動・変更管理の粒度 (N15/Q314)', '外部Coding Agentへの委任境界 (Q327)'],
      stillValid: ['条件別検証と旧版流用防止 (Q43/CHANGE-001)', '設計切断と不適合の独立保持 (E01/SP-19c)', '仕様適合と利用者成果の分離管理 (Q11/Q16)'],
      newlyMissing: ['プロダクト原則・非スコープの明示管理 (Q167/Q173)', '初見参加者の理解時間・経路評価 (Q295/Q332)'],
    };
  }
  return {
    oldPremise: `${decisionId} の既存合意方針`,
    newDirection: `${decisionId} の前提条件変更シミュレーション`,
    reconsiderRequired: [`${decisionId} を直接参照する仕様の受入条件`, '関連するユーザーフロー手順の整合性'],
    partialAdjust: ['影響範囲マトリクスおよび変更提案の維持事項 (Q318)'],
    stillValid: ['変更対象外のゴール成功基準 (G1〜G6)', '既存の反例・証跡ログ (E01〜E06)'],
    newlyMissing: ['前提変更後の人間による初見確認記録 (Q295)'],
  };
}
