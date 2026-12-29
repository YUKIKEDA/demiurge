import { hasBasis } from '../domain/basis';
/**
 * @fileoverview Hydrates Demiurge's complete canonical dataset from `demiurgeCatalog.json`
 * (6 goals, 28 needs, 65 specifications + optional 455 scale-test specifications,
 * 18 FR/NFR capabilities, 6 cross-constraints, 8 journey stages, 6 evidence records,
 * and all 378 Grilling decisions enriched with verbatim AA diagrams, options, and replies).
 */

import rawData from '../data/demiurgeCatalog.json';
import type {
  AiActivityLogItem,
  BaselineSnapshotItem,
  CapabilityRef,
  ChangeProposalItem,
  ConstraintItem,
  DecisionItem,
  DecisionSubItem,
  EvidenceItem,
  GoalItem,
  JourneyStage,
  NeedItem,
  OutcomeKpiItem,
  ProvenanceKind,
  SitemapDomainMeta,
  SpecItem,
  UxEvalScenarioItem,
  VerificationStatus,
} from './types';

/** Complete 11-domain sitemap from Q1-378.md Round 18 (L12125) and Q198-D. */
export const SITEMAP_DOMAINS: SitemapDomainMeta[] = [
  {
    id: 'overview',
    label: '概要',
    purpose: '製品の存在目的、全体構造、現在地と直近の変化を初見で把握します。',
    capabilities: ['列構造×接続線の総合プロダクトマップ探索', 'ハイブリッド型プロダクト概要の閲覧', '当初目的と現在地KPIの対照ブリーフィング'],
    pages: [
      { id: 'product_overview', label: 'プロダクト概要', qRef: 'Q249-D' },
      { id: 'product_map', label: 'プロダクトマップ (総合)', defaultMode: 'map', defaultLens: 'value', qRef: 'Q251/Q369' },
      { id: 'current_briefing', label: '現在の状況・現在地', qRef: 'T05/Q169' },
      { id: 'recent_changes', label: '最近の変更・時点比較', qRef: 'Q298/Q346' },
    ],
  },
  {
    id: 'strategy',
    label: '方向性・戦略',
    purpose: 'なぜこの製品が存在し、何を守り、何をあえて作らないか（非スコープ）を明示します。',
    capabilities: ['ビジョン・設計原則の確認', 'Q166 IDE非スコープ方針の監査', 'Phase 0〜Phase 9 ロードマップの確認'],
    pages: [
      { id: 'vision_principles', label: 'ビジョン・設計原則', qRef: 'Q167/Q168' },
      { id: 'scope_nonscope', label: 'スコープ・非スコープ', qRef: 'Q166/Q173' },
      { id: 'roadmap', label: '開発ロードマップ', qRef: 'Q136〜Q147' },
    ],
  },
  {
    id: 'value',
    label: 'ユーザー・提供価値',
    purpose: '誰のどのような痛みを解決し、何をもって成功とするか（6ゴール・28要望）を管理します。',
    capabilities: ['利用者役割別の課題確認', '28要望の成功基準・観測方法の編集', 'ゴール別の仕様適合と成果達成の比較'],
    pages: [
      { id: 'goals_criteria', label: 'ゴール・成功条件 (G1〜G6)', defaultMode: 'tree', defaultLens: 'value', qRef: 'Q10/Q168' },
      { id: 'needs_values', label: '課題・要望・提供価値 (N01〜N28)', defaultMode: 'grid', defaultLens: 'value', qRef: 'Q18/Q260' },
      { id: 'stakeholders_roles', label: 'ユーザー・ステークホルダー', defaultMode: 'tree', defaultLens: 'value', qRef: 'Q212' },
    ],
  },
  {
    id: 'experience',
    label: 'ユーザー体験',
    purpose: 'ジャーニーから個別振る舞いまでの5段階階層と、7レーン体験価値フロー・仮想再生を扱います。',
    capabilities: ['体験5段階（ジャーニー→ユースケース→ストーリー→フロー→振る舞い）展開', '7レーン体験価値重ね合わせフロー確認', '1ステップずつの仮想体験再生'],
    pages: [
      { id: 'flow_seven_lanes', label: '体験価値7レーン・フロー図', defaultMode: 'flow', defaultLens: 'experience', qRef: 'Q266/Q378' },
      { id: 'ux_step_player', label: '仮想ステップ体験再生', defaultMode: 'flow', defaultLens: 'experience', qRef: 'Q267' },
      { id: 'ux_five_levels', label: '体験5段階ツリー', defaultMode: 'tree', defaultLens: 'experience', qRef: 'Q178/Q263' },
      { id: 'journey_eight', label: 'カスタマージャーニー (8工程)', defaultMode: 'flow', defaultLens: 'experience', qRef: 'Q178/Q378' },
    ],
  },
  {
    id: 'capability_spec',
    label: '機能・仕様',
    purpose: '機能体系（FR/NFR）、65仕様（規模試験520仕様）、横断制約、受入条件を一覧・編集・分割します。',
    capabilities: ['AG Grid によるExcel級一括編集・動的関連列追加・TSV入出力', '仕様の2分割・統合と版系譜保持', '要件×仕様マトリクス照合'],
    pages: [
      { id: 'specifications_list', label: '仕様一覧 (AG Grid)', defaultMode: 'grid', defaultLens: 'capability', qRef: 'Q211/Q260' },
      { id: 'capabilities_fr', label: '機能体系・要件 (FR/NFR)', defaultMode: 'tree', defaultLens: 'capability', qRef: 'Q18/Q174' },
      { id: 'constraints_rules', label: '業務ルール・横断制約 (C01〜C06)', defaultMode: 'matrix', defaultLens: 'capability', qRef: 'Q22/Q264' },
      { id: 'acceptance_criteria', label: '受入条件 (AC)', defaultMode: 'grid', defaultLens: 'quality', qRef: 'Q43/Q290' },
    ],
  },
  {
    id: 'design_impl',
    label: '設計・実装',
    purpose: 'システム構成図、実装シンボルとの接続状態（E01独立管理）、情報種別ごとの正本分担を確認します。',
    capabilities: ['アーキテクチャ構成図から関連仕様への逆引き', 'React Flow + Dagre による3段LOD構造グラフ', 'Demiurge/Git/CIの正本分担確認'],
    pages: [
      { id: 'system_architecture', label: 'アーキテクチャ・構成図', defaultMode: 'flow', defaultLens: 'system', qRef: 'Q378' },
      { id: 'module_mapping', label: 'コンポーネント・実装接続', defaultMode: 'graph', defaultLens: 'system', qRef: 'Q48/E01' },
      { id: 'data_ownership', label: 'データモデル・正本分担', qRef: 'Q72/Q122' },
    ],
  },
  {
    id: 'quality_outcome',
    label: '品質・成果',
    purpose: '4指標分離の品質ゲート、条件別検証（CHANGE-001）、反例E01、定量/定性KPI、初見UX評価を分離審査します。',
    capabilities: ['99.9%合格でも重大不適合1件で提供阻止する品質ゲート', 'CHANGE-001 条件別検証と反例E01の独立性検証', '初見UX評価12課題と想定/実経路ループ比較'],
    pages: [
      { id: 'quality_gates', defaultLens:'quality', label: '品質ゲート・4指標分離', qRef: 'Q291/Q292' },
      { id: 'condition_verification', label: '検証結果・証跡 (CHANGE-001/E01)', qRef: 'Q43/E01' },
      { id: 'outcome_kpis', label: '利用実績・成果評価 (KPI)', qRef: 'Q11/Q294' },
      { id: 'ux_first_time_eval', label: '初見UX評価・経路比較 (12課題)', qRef: 'Q295/Q347' },
    ],
  },
  {
    id: 'analysis',
    label: '分析',
    purpose: '開発状況の確認、上流・下流トレーサビリティ、情報充足度、改善優先度試算を行います。',
    capabilities: ['開発状況の概要', '直接・間接経路マトリクスとReact Flow追跡', '戦略重みスライダーと人間の決定を分離した優先度試算'],
    pages: [
      { id: 'analysis_seven', label: '開発状況の概要', qRef: 'Q285/Q286' },
      { id: 'traceability_reverse', label: 'トレーサビリティ・逆引き', defaultMode: 'matrix', defaultLens: 'quality', qRef: 'Q264/Q289' },
      { id: 'gaps_completeness', label: '不足・矛盾・情報の充足状況', qRef: 'Q173/Q296' },
      { id: 'priority_simulator', label: '改善優先度シミュレータ', qRef: 'Q297' },
    ],
  },
  {
    id: 'discussion_decision',
    label: '検討・意思決定',
    purpose: 'Demiurge上でGrillingを継続し、未整理の仮説モデリングとQ1〜Q389判断台帳のサブ項目反映を監査します。',
    capabilities: ['Grilling 3カラム専用画面（検討構成｜議論・AA原図｜リアルタイム反映）', '保留論点Q365〜Q371への回答割当と派生分岐', 'Q1〜Q389判断台帳とサブ項目完了ガード監査'],
    pages: [
      { id: 'grilling_workspace', label: '議論・Grilling (3カラム専用画面)', qRef: 'Q300/Q313/Q341' },
      { id: 'decision_ledger', label: '意思決定台帳・反映監査 (Q1〜Q389)', qRef: 'Q281/Q287/Q288' },
      { id: 'hypothesis_modeling', label: '提案・仮説モデリング', defaultMode: 'graph', defaultLens: 'value', qRef: 'Q265/Q338' },
    ],
  },
  {
    id: 'change_activity',
    label: '変更・活動',
    purpose: '変更提案の7タブ審査、維持事項・禁止事項の明示、製品全体への仮想適用、外部AIへの委任引き継ぎを管理します。',
    capabilities: ['変更提案7タブ詳細と部分承認', '変更するもの・維持するもの・変更禁止の3区分契約', '委任範囲チェック付き外部AI実現依頼・構造化引き継ぎ出力'],
    pages: [
      { id: 'change_proposals', label: '変更提案・7タブレビュー', qRef: 'Q316/Q318/Q322' },
      { id: 'activity_kanban', label: '開発活動・9段階進捗カンバン', qRef: 'Q325/Q326' },
      { id: 'ai_delegation_handoff', label: '外部AIへの委任・引き継ぎ (N15)', qRef: 'Q327/SP-15b' },
      { id: 'baselines_history', label: 'ベースライン・変更履歴', qRef: 'Q33/Q298' },
    ],
  },
  {
    id: 'admin',
    label: '管理',
    purpose: '初見向け全機能ガイド、JSON/TSVデータの持ち出し・取り込み、AIプロバイダー設定を管理します。',
    capabilities: ['「Demiurgeでできること」全機能一覧と起動入口', '正本JSON/TSVのインポート・エクスポート', '公開HTTPS LLM API接続設定（キーはメモリのみ保持）'],
    pages: [
      { id: 'all_features_guide', label: '全機能一覧・理解ガイド', qRef: 'Q244/Q254' },
      { id: 'import_export', label: 'インポート・エクスポート', qRef: 'Q87/Q211' },
      { id: 'ai_provider_settings', label: 'AIプロバイダー設定', qRef: 'Q109/Q313' },
    ],
  },
];

function inferRoundGroup(num: number): string {
  if (num <= 55) return 'Round 1〜5: 基本構想・ドメイン・品質原則 (Q1〜Q55)';
  if (num <= 102) return 'Round 6〜8: AI協働・正本分担・初期UX (Q56〜Q102)';
  if (num <= 147) return 'Round 9〜11: 運用・技術構成・Phase 0確定 (Q103〜Q147)';
  if (num <= 165) return 'Round 12〜13: 初期試作と全体接続への反省 (Q148〜Q165)';
  if (num <= 207) return 'Round 14〜18: 非IDE再定義・5観点・11領域IA (Q166〜Q207)';
  if (num <= 245) return 'Round 19〜21-A: Excel級操作・AI連動・6領域画面骨格 (Q208〜Q245)';
  if (num <= 284) return 'Round 21-B〜21-D: 概要・5表示・個別詳細7タブ・判断追跡 (Q246〜Q284)';
  if (num <= 313) return 'Round 21-E〜21-F: 7軸分析・4指標・自己Grilling 3カラム (Q285〜Q313)';
  if (num <= 348) return 'Round 21-G〜21-H: 変更提案7タブ・仮想全体適用・UX12課題 (Q314〜Q348)';
  if (num <= 364) return 'Round 22-A〜22-B: 視覚密度・一覧性・初期詳細閉鎖 (Q349〜Q364)';
  if (num <= 371) return 'Round 22-C: 評価保留キュー・列×接続線ハイブリッド (Q365〜Q371)';
  return 'Round 23〜24: デザインシステム刷新・Ant Design & 4図活用 (Q372〜Q378)';
}

function buildKeySubItems(num: number, directRefs: string[], candidateRefs: string[]): DecisionSubItem[] {
  const landmarkSubItems: Record<number, DecisionSubItem[]> = {
    166: [
      { id: 'Q166-1', label: '共通理解と意思決定支援を製品の主目的に据える', targetSpecId: 'SP-05a', status: 'reflected', rationale: 'プロダクト概要・総合ビューで目的→価値→体験→仕様→成果を一貫表示' },
      { id: 'Q166-2', label: '本格的なコード編集（IDE機能）を明示的に非スコープ化する', targetSpecId: 'N/A', status: 'non_scope', rationale: '実装編集はVisual Studio・Claude Code・Codex等の外部開発環境へ委任（Q288非スコープ理由記録済）' },
      { id: 'Q166-3', label: '新規提案時にIDE化など非スコープ方針との衝突を自動警告する', targetSpecId: 'SP-01a', status: 'reflected', rationale: '仮説ノード作成・AI相談時にQ166非スコープ衝突警告を提示' },
    ],
    211: [
      { id: 'Q211-1', label: 'AG Grid によるセル直接編集と変更案下書き自動生成', targetSpecId: 'SP-07a', status: 'reflected', rationale: 'AG Grid Community v37 のインライン編集と下書き連動を実装' },
      { id: 'Q211-2', label: '複数行選択・一括変更・動的関連列追加 (Q260)', targetSpecId: 'SP-07b', status: 'reflected', rationale: 'チェック選択一括更新と関連列ポップオーバーを実装' },
      { id: 'Q211-3', label: 'Excel/TSV 相互コピー＆ペーストと Undo/Redo', targetSpecId: 'SP-07c', status: 'reflected', rationale: 'TSV一括貼付モーダル・TSVコピー・Ctrl+Z/Y履歴を実装' },
      { id: 'Q211-4', label: '10万件規模での応答性能目標値と実利用者ストレス評価', targetSpecId: 'SP-07a', status: 'undecided_metric', rationale: 'Q303に従い包括合意から性能数値を勝手に確定せず、実利用評価待ちとして分離保持' },
    ],
    236: [
      { id: 'Q236-1', label: '①メニューバー・②現在位置バー・③複数タブ・④対象/表示分離ツールバー', targetSpecId: 'SP-08b', status: 'reflected', rationale: '6領域骨格とAnt Design Menu/Breadcrumb/Tabs/Segmentedで実装' },
      { id: 'Q236-2', label: '⑤下部横断補助パネル（問題・分析・変更・AI活動）と⑥ステータスバー', targetSpecId: 'SP-09a', status: 'reflected', rationale: 'Ant Design縦Splitterによる開閉式下部ドックを実装' },
      { id: 'Q236-3', label: '別ブラウザウィンドウへのタブ分離（マルチウィンドウ同期）', targetSpecId: 'SP-09a', status: 'partial', rationale: '画面内2分割は実装済、別ウィンドウ間リアルタイム同期は次期課題' },
    ],
    281: [
      { id: 'Q281-1', label: 'Q1〜Q378 全判断の原文・AA図・関連仕様・残課題の逆引き台帳', targetSpecId: 'SP-28a', status: 'reflected', rationale: 'Q1-378.jsonlとQ1-378.csvを統合し全378問の原文・AA図を収録' },
      { id: 'Q281-2', label: 'リンク有無ではなくサブ項目単位の差分と未反映残件で完了判定 (Q287)', targetSpecId: 'SP-28a', status: 'reflected', rationale: 'evaluateDecisionCompletionにより一部反映での完了誤認を防止' },
      { id: 'Q281-3', label: '発案者本人による実運用での達成認定', targetSpecId: 'SP-28c', status: 'unreflected', rationale: 'AI自己検証のみでは本人達成認定を代替しない（Q295不変条件）' },
    ],
    313: [
      { id: 'Q313-1', label: '過去のGrilling原文と却下理由（Q166等）を欠落補作せず取り込む', targetSpecId: 'SP-28a', status: 'reflected', rationale: '初案却下履歴と範囲要約・評価保留を区別して保持' },
      { id: 'Q313-2', label: 'Grilling 3カラム画面で保留論点（Q365〜Q371）へ質問単位で回答・分岐する', targetSpecId: 'SP-15b', status: 'reflected', rationale: 'Q300/Q341の3カラム構成と派生分岐・統合復帰を実装' },
      { id: 'Q313-3', label: '実LLMモデルを接続した複数セッション間の継続対話実証', targetSpecId: 'SP-15b', status: 'partial', rationale: '公開HTTPS API接続枠を実装済、本人キーでの実対話評価待ち' },
    ],
    378: [
      { id: 'Q378-1', label: 'Ant Design・AG Grid・React Flow等の専用業務部品への全面刷新', targetSpecId: 'SP-08b', status: 'reflected', rationale: 'React 19 + Ant Design 6 + AG Grid 37 + React Flow 13 + Dagre 3へ全面刷新' },
      { id: 'Q378-2', label: '文章偏重を改めフロー・シーケンス・構成・ジャーニー・7レーン図を連動活用', targetSpecId: 'SP-05b', status: 'reflected', rationale: '同一SSOT選択を共有する連動図表群と列×接続線マップを実装' },
    ],
  };

  if (landmarkSubItems[num]) {
    return landmarkSubItems[num];
  }
  const refs = [...directRefs, ...candidateRefs];
  if (refs.length === 0) {
    return [
      {
        id: `Q${num}-1`,
        label: `Q${num} の方針を製品定義または非スコープ根拠へ紐付ける`,
        targetSpecId: 'SP-28a',
        status: num >= 365 && num <= 371 ? 'unreflected' : 'partial',
        rationale: num >= 166 ? 'Q166以降の範囲要約・候補から個別仕様への正式承認待ち' : '横断方針として記録済',
      },
    ];
  }
  return refs.slice(0, 3).map((refId, idx) => ({
    id: `Q${num}-${idx + 1}`,
    label: `${refId} への方針反映と受入条件の整合確認`,
    targetSpecId: refId,
    status: directRefs.includes(refId) ? 'reflected' : 'partial',
    rationale: directRefs.includes(refId) ? '製品定義v0.1で直接参照確認済' : '関連候補（正式反映・本人承認待ち）',
  }));
}

/** Deterministic initial assignment of 7 assurance axes grounded in Phase 0 evidence (CHANGE-001, E01-E06). */
function deriveInitialSpecStatuses(
  specId: string,
  needId: string,
  idx: number
): {
  verification: VerificationStatus;
  outcome: 'achieved' | 'shortfall' | 'unmeasured';
  designLink: 'linked' | 'unlinked' | 'drift';
  provenance: ProvenanceKind;
  acceptedByHuman: boolean;
  isBlocker: boolean;
} {
  // Canonical counterexamples and CHANGE-001 cases from docs.zip
  if (specId === 'SP-19a') {
    return { verification: 'failed', outcome: 'shortfall', designLink: 'linked', provenance: 'intentional', acceptedByHuman: false, isBlocker: true };
  }
  if (specId === 'SP-19b') {
    return { verification: 'reverify', outcome: 'shortfall', designLink: 'linked', provenance: 'intentional', acceptedByHuman: false, isBlocker: true };
  }
  if (specId === 'SP-19c') {
    // E01 counterexample target: design disconnected AND verification failed simultaneously!
    return { verification: 'failed', outcome: 'shortfall', designLink: 'unlinked', provenance: 'intentional', acceptedByHuman: false, isBlocker: true };
  }
  if (specId === 'SP-08b' || specId === 'SP-21b') {
    return { verification: 'failed', outcome: 'shortfall', designLink: 'drift', provenance: 'intentional', acceptedByHuman: false, isBlocker: true };
  }
  if (specId === 'SP-02b') {
    // Q55 coincidental pass needing provenance review
    return { verification: 'passed', outcome: 'unmeasured', designLink: 'linked', provenance: 'coincidental_unverified', acceptedByHuman: false, isBlocker: false };
  }
  if (['SP-05a', 'SP-07a', 'SP-07b', 'SP-15a', 'SP-15b', 'SP-22b', 'SP-28a'].includes(specId)) {
    // Passed spec compliance, but user outcome is still shortfall (Q11/Q16/Q285 core demonstration!)
    return { verification: 'passed', outcome: 'shortfall', designLink: 'linked', provenance: 'intentional', acceptedByHuman: true, isBlocker: false };
  }
  if (specId === 'SP-24c') {
    return { verification: 'error', outcome: 'unmeasured', designLink: 'linked', provenance: 'retroactive_approved', acceptedByHuman: false, isBlocker: false };
  }

  const mod = idx % 5;
  if (mod === 0 || mod === 1) {
    return {
      verification: 'passed',
      outcome: needId <= 'N14' ? 'achieved' : 'unmeasured',
      designLink: 'linked',
      provenance: 'intentional',
      acceptedByHuman: true,
      isBlocker: false,
    };
  }
  if (mod === 2) {
    return {
      verification: 'unverified',
      outcome: 'unmeasured',
      designLink: 'linked',
      provenance: 'intentional',
      acceptedByHuman: false,
      isBlocker: ['N11', 'N16', 'N20'].includes(needId),
    };
  }
  if (mod === 3) {
    return {
      verification: 'reverify',
      outcome: 'unmeasured',
      designLink: 'linked',
      provenance: 'retroactive_approved',
      acceptedByHuman: false,
      isBlocker: false,
    };
  }
  return {
    verification: 'unverified',
    outcome: 'unmeasured',
    designLink: 'unlinked',
    provenance: 'hypothesis',
    acceptedByHuman: false,
    isBlocker: false,
  };
}

export interface LoadedDemiurgeDataset {
  goals: GoalItem[];
  needs: NeedItem[];
  specs: SpecItem[];
  capabilities: CapabilityRef[];
  constraints: ConstraintItem[];
  journey: JourneyStage[];
  evidence: EvidenceItem[];
  decisions: DecisionItem[];
  proposals: ChangeProposalItem[];
  outcomeKpis: OutcomeKpiItem[];
  uxScenarios: UxEvalScenarioItem[];
  initialBaseline: BaselineSnapshotItem;
  aiLogs: AiActivityLogItem[];
}

/** Loads and links all canonical entities from `demiurgeCatalog.json`. */
export function loadCanonicalDataset(): LoadedDemiurgeDataset {
  const replyByTurn = rawData.replyByTurn as Record<string, string>;

  // 1. Constraints C01..C06
  const constraints: ConstraintItem[] = Object.entries(rawData.limits).map(([id, arr]) => {
    const [title, qNumsStr, needsStr, ruleText] = arr as [string, string, string, string];
    return {
      id,
      title,
      decisionNums: qNumsStr
        .split(/\s+/)
        .map((n) => Number(n))
        .filter((n) => !Number.isNaN(n)),
      needIds: needsStr.split(/\s+/).filter(Boolean),
      ruleText: id==='C05'?'構造化文章とMarkdownの往復で参照と版を保つ。初期案はSvelte 5。Phase 1 試作はQ378に基づきReactとAnt Designを使用。':ruleText,
    };
  });

  // 2. Decisions Q1..Q378
  const decisions: DecisionItem[] = rawData.decisions.map((d) => {
    const isPending = d.num >= 365 && d.num <= 371;
    return {
      id: d.id,
      num: d.num,
      title: d.title,
      topic: d.topic,
      range: d.range,
      roundGroup: inferRoundGroup(d.num),
      originKind: d.originKind,
      sourceDoc: d.sourceDoc,
      background: d.background,
      directRefs: d.directRefs,
      constraintRefs: d.constraintRefs,
      candidateRefs: d.candidateRefs,
      relatedNeeds: d.relatedNeeds,
      verifyTargetView: d.verifyTargetView,
      verifyAction: d.verifyAction,
      remainingIssue: d.remainingIssue,
      promptExcerpt: d.promptExcerpt,
      options: d.options,
      recommendation: d.recommendation,
      aaDiagram: d.aaDiagram,
      userReplyText: d.replyTurn ? replyByTurn[d.replyTurn] ?? '' : '',
      rejectedFirstDraft: d.rejectedFirstDraft,
      resolutionState: isPending ? 'pending' : 'agreed',
      userSupplementNote: '',
      subItems: buildKeySubItems(d.num, d.directRefs, d.candidateRefs),
    };
  });

  // Map specId -> decisionIds
  const decisionsBySpec = new Map<string, string[]>();
  for (const dec of decisions) {
    for (const spId of [...dec.directRefs, ...dec.candidateRefs]) {
      const list = decisionsBySpec.get(spId) ?? [];
      if (!list.includes(dec.id)) list.push(dec.id);
      decisionsBySpec.set(spId, list);
    }
  }

  // 3. Needs & Specs
  const needMap = new Map<string, NeedItem>();
  const stepCounterByNeed = new Map<string, number>();

  const DESIGN_MODULES: Record<string, [string, string]> = {
    G1: ['internal/discovery/intent_service.go', 'ExtractIntentCandidates()'],
    G2: ['frontend/src/explore/ProductMap.tsx', 'projectMultiLensGraph()'],
    G3: ['internal/change/revision_guard.go', 'InvalidateStaleApprovals()'],
    G4: ['internal/context/handoff_builder.go', 'BuildStructuredHandoff()'],
    G5: ['internal/assurance/criterion_judge.go', 'EvaluateConditionEvidence()'],
    G6: ['internal/platform/storage_export.go', 'ExportPortableBundle()'],
  };

  const specs: SpecItem[] = rawData.catalog.map((row, idx) => {
    const stepIdx = (stepCounterByNeed.get(row.n) ?? 0) + 1;
    stepCounterByNeed.set(row.n, stepIdx);

    if (!needMap.has(row.n)) {
      needMap.set(row.n, {
        id: row.n,
        goalId: row.g,
        name: row.name,
        stakeholder: row.who,
        pain: row.want,
        successCriterion: row.win,
        observationMethod: row.how,
        precondition: row.start,
        requirementSummary: row.req,
        basisRef: row.basis,
        specIds: [],
      });
    }
    needMap.get(row.n)!.specIds.push(row.id);

    const st = deriveInitialSpecStatuses(row.id, row.n, idx);
    const [modPath, sym] = DESIGN_MODULES[row.g] ?? ['internal/core/service.go', 'Execute()'];
    const cIds = constraints.filter((c) => c.needIds.includes(row.n)).map((c) => c.id);
    const relQs = decisionsBySpec.get(row.id) ?? ['Q18', 'Q43'];

    return {
      id: row.id,
      needId: row.n,
      goalId: row.g,
      stepIndex: stepIdx,
      title: row.title,
      needName: row.name,
      stakeholder: row.who,
      userAction: row.act,
      systemBehavior: row.spec,
      acceptanceTest: row.test,
      requirementText: row.req,
      basisRef: row.basis,
      designModule: modPath,
      implSymbol: sym,
      revision: 1,
      consensus: 'explicit_agreed',
      provenance: st.provenance,
      designLink: st.designLink,
      verification: st.verification,
      acceptedByHuman: st.acceptedByHuman,
      outcome: st.outcome,
      isBlocker: st.isBlocker,
      isSimulated: false,
      supersedesIds: [],
      relatedDecisionIds: relQs,
      constraintIds: cIds,
    };
  });

  const needs = Array.from(needMap.values()).sort((a, b) => a.id.localeCompare(b.id));

  // 4. Goals G1..G6
  const goals: GoalItem[] = Object.entries(rawData.goals).map(([id, pair]) => {
    const [title, outcomeQuestion] = pair as [string, string];
    return {
      id,
      title,
      outcomeQuestion,
      needIds: needs.filter((n) => n.goalId === id).map((n) => n.id),
    };
  });

  // 5. Capabilities FR/NFR/UX
  const capabilities: CapabilityRef[] = Object.entries(rawData.refs).map(([id, title]) => ({
    id,
    title: title as string,
    category: id.startsWith('NFR') ? 'NFR' : id.startsWith('FR') ? 'FR' : 'UX',
    specIds: specs.filter((s) => hasBasis(s.basisRef, id)).map((s) => s.id),
  }));

  // 6. Journey Stages 1..8
  const journey: JourneyStage[] = rawData.journey.map((arr, i) => {
    const [name, shortIds, scenario, recordedArtifact, stopCondition] = arr as [string, string, string, string, string];
    const specIds = shortIds
      .split(/\s+/)
      .filter(Boolean)
      .map((sid) => (sid.startsWith('SP-') ? sid : `SP-${sid}`));
    return {
      index: i + 1,
      name,
      specIds,
      scenario,
      recordedArtifact,
      stopCondition,
    };
  });

  // 7. Evidence E01..E06
  const evidence: EvidenceItem[] = rawData.evidence.map((arr) => {
    const [id, criterionId, verdictLabel, targetBuild, codeLocation, observation, reproductionNote] = arr as string[];
    return {
      id,
      criterionId,
      verdictLabel,
      targetBuild,
      codeLocation,
      observation,
      reproductionNote,
    };
  });

  // 8. Change Proposals (Q316 7-tab & Q318 3-bucket invariants)
  const proposals: ChangeProposalItem[] = [
    {
      id: 'CR-313',
      title: 'AA原図準拠の6領域ワークスペースと自己Grilling継続機能の統合',
      kanbanStage: '判断待ち',
      whyReason: '過去の議論（Q1〜Q378・AA原図）と製品画面が分離しており、決定事項のサブ項目単位の反映状況や変更後の製品全体像をその場で検証できなかったため。',
      whatGoal: '11領域サイトマップ、列×接続線ハイブリッド総合ビュー、AG Grid一覧、React Flowノード図、およびGrilling 3カラム専用画面を単一SSOTで連動させる。',
      successCondition: '過去の会話履歴を渡さない初見担当者が、Q166却下理由・Q281未反映残件・CHANGE-001条件別不足を自力で特定し、Q365〜Q371の議論を再開できる。',
      undecidedMatters: ['10万件規模でのAG Grid応答基準値（Q303により未確定保持）', '複数ウィンドウ間のリアルタイム排他ロック方式'],
      relatedDecisionIds: ['Q166', 'Q201', 'Q236', 'Q251', 'Q281', 'Q287', 'Q300', 'Q313', 'Q321', 'Q378'],
      affectedNeedIds: ['N05', 'N07', 'N08', 'N15', 'N28'],
      itemsToChange: [
        'SP-05a: 総合ビューを列構造×接続線ハイブリッド＋6段階実現マトリクス（Q369/Q370）へ更新',
        'SP-08b: 左11領域ナビゲーションと中央ツールバーの表示形式切替を明確に分離（Q201/Q236）',
        'SP-28a: Q1〜Q378原文・AA図とサブ項目別反映完了ガードを連結（Q281/Q287）',
      ],
      itemsToPreserve: [
        'AG Grid によるセル編集・複数選択・TSV相互貼付（Q211）',
        'React Flow + Dagre による自動配置と手動座標調整の両立（Q214-C）',
        '設計切断とテスト不適合の独立保持（E01 / SP-19c）',
      ],
      itemsForbiddenToChange: [
        '必須受入条件が未検証のまま補足証拠だけで合格にする判定緩和（Q43/Q290）',
        '方針の包括合意から性能数値や個別仕様承認への無断昇格（Q303/Q323）',
        '本格的なソースコード編集IDE機能の組み込み（Q166非スコープ原則）',
      ],
      alternativeBTitle: '案B: 既存の単一一覧＋右ドロワー構成を維持し、外部Markdown台帳で補完する',
      alternativeBSummary: '画面改修コストは最小だが、管理対象と表示形式の混在が残りQ236/Q300のAA体験を満たせない。',
      statusQuoRisk: '現状維持では「どの判断がどこに反映され何が未反映か（Q281）」を画面上で証明できず、AI交代時に同じ誤解が再発する。',
      deltas: [
        {
          id: 'DLT-05a',
          specId: 'SP-05a',
          fieldLabel: '仕様・システム応答 (SP-05a)',
          beforeText: specs.find((s) => s.id === 'SP-05a')?.systemBehavior ?? '',
          afterText: '目的・提供価値・体験・機能・仕様・検証・成果を列構造と接続線で同期表示し、定義〜成果の6段階状態を独立表示する（未検証と不適合を分離）',
          approved: true,
        },
        {
          id: 'DLT-08b',
          specId: 'SP-08b',
          fieldLabel: '仕様・システム応答 (SP-08b)',
          beforeText: specs.find((s) => s.id === 'SP-08b')?.systemBehavior ?? '',
          afterText: '11領域サイトマップの対象選択と5表示形式（一覧・ツリー・マトリクス・ノード・フロー）を分離し、切替時も選択対象・版・絞込を維持する',
          approved: true,
          dependsOnDeltaId: 'DLT-05a',
        },
        {
          id: 'DLT-28a',
          specId: 'SP-28a',
          fieldLabel: '仕様・システム応答 (SP-28a)',
          beforeText: specs.find((s) => s.id === 'SP-28a')?.systemBehavior ?? '',
          afterText: 'Q1〜Q378の出所・原文AA図・サブ項目別の反映差分を検査し、一部反映では完了にせず未反映残件を列挙する',
          approved: false,
        },
      ],
      progress: {
        purposeAgreed: true,
        uxReviewed: 'in_progress',
        reqDetailed: 'done',
        specFinalized: 'partial',
        designed: 'done',
        implemented: 'partial',
        verified: 'reverify',
        released: false,
        outcomeEvaluated: false,
      },
    },
    {
      id: 'CR-001',
      title: 'CHANGE-001: 認証失敗ロック解除時間を10分から30分へ延長し条件別再検証を徹底',
      kanbanStage: '実現中',
      whyReason: '総当たり攻撃耐性を高めるためロック時間を延長する際、旧版S@1（10分）の検証PASSが新版S@2（30分）へ誤流用されるのを防ぐ（E03反例対策）。',
      whatGoal: '条件A（5回失敗でロック）と条件B（30分後に自動解除）の検証証跡をAC単位で分離し、変更された条件Bのみ再検証待ちへ遷移させる。',
      successCondition: 'S@1の証跡しか存在しない状態でS@2全体が合格にならず、初見のQA担当者が条件Bの未検証を即座に指摘できる。',
      undecidedMatters: ['ロック解除通知メール送信条件の管理者例外ルール'],
      relatedDecisionIds: ['Q32', 'Q35', 'Q43', 'Q53', 'Q290', 'Q291'],
      affectedNeedIds: ['N11', 'N13', 'N19', 'N21'],
      itemsToChange: [
        'SP-19a: 仕様全体の1テストPASS全AC配分（旧E03挙動）を禁止し、AC単位の直接証跡を必須化',
        'SP-19b: 版更新時に影響ACの旧証跡を「再検証待ち」へ遷移させ、未実施・スキップ・エラー・不一致を分離',
      ],
      itemsToPreserve: [
        '変更されていない条件A（5回連続失敗でロック）の既存テスト定義との追跡関係',
        'SP-19c の設計未接続と試験失敗の独立集計ルール（E01対策）',
      ],
      itemsForbiddenToChange: [
        '過去のベースライン確定記録（S@1時点の実行証跡ログ）の遡及書き換え（Q134不変条件）',
      ],
      alternativeBTitle: '案B: 仕様単位で一括再テスト必須とし全ACを未検証へリセットする',
      alternativeBSummary: '安全側ではあるが、大規模仕様で無変更条件まで毎回無効化され検証コストが増大する。',
      statusQuoRisk: '旧版証跡の流用により、30分解除が未検証のまま本番出荷される重大リスクがある。',
      deltas: [
        {
          id: 'DLT-19a',
          specId: 'SP-19a',
          fieldLabel: '仕様・システム応答 (SP-19a)',
          beforeText: specs.find((s) => s.id === 'SP-19a')?.systemBehavior ?? '',
          afterText: 'AC単位で検証方法・対象版・実行結果・証跡を分離記録し、1件の仕様テスト成功を未検証ACへ配分しない（CHANGE-001）',
          approved: true,
        },
        {
          id: 'DLT-19b',
          specId: 'SP-19b',
          fieldLabel: '仕様・システム応答 (SP-19b)',
          beforeText: specs.find((s) => s.id === 'SP-19b')?.systemBehavior ?? '',
          afterText: 'S@1→S@2改訂時に変更条件の旧証跡を「再検証待ち」とし、未実施・スキップ・実行エラー・不一致の4状態を明示分離する',
          approved: true,
        },
      ],
      progress: {
        purposeAgreed: true,
        uxReviewed: 'done',
        reqDetailed: 'done',
        specFinalized: 'done',
        designed: 'done',
        implemented: 'done',
        verified: 'reverify',
        released: false,
        outcomeEvaluated: false,
      },
    },
  ];

  // 9. Outcome KPIs (Q10, Q54, Q294)
  const outcomeKpis: OutcomeKpiItem[] = [
    {
      id: 'KPI-01',
      goalId: 'G1',
      metricName: '着手前の意図誤読・手戻り発生率',
      beforeValue: '38% (口頭・単発チャット依頼)',
      currentValue: '14% (試作段階・本人実運用前)',
      targetValue: '5%以下',
      specComplianceSummary: 'G1関連 5/13仕様が適合',
      qualitativeObservation: '背景からの候補抽出は機能するが、Q303の包括合意と個別確定の境界表示を実対話で検証中。',
      status: 'shortfall',
    },
    {
      id: 'KPI-02',
      goalId: 'G2',
      metricName: '初見参加者の製品全体像・該当仕様到達時間 (Q10/Q332)',
      beforeValue: '平均 12分40秒 (旧画面: 所在不明)',
      currentValue: '平均 2分50秒 (AI初見3名計測 / 人間未実施)',
      targetValue: '人間初見で 3分00秒以内',
      specComplianceSummary: 'G2関連 8/14仕様が適合',
      qualitativeObservation: 'AIエージェントは完遂したが、Q295に従い人間本人の初見評価が完了するまで成果達成にしない。',
      status: 'shortfall',
    },
    {
      id: 'KPI-03',
      goalId: 'G4',
      metricName: 'AIエージェント交代時の前提再説明回数 (N15)',
      beforeValue: '平均 4.5回 / セッション交代',
      currentValue: '0.8回 (構造化引き継ぎパッケージ利用時)',
      targetValue: '0回 (会話履歴なしで目的・却下理由・禁止範囲を継承)',
      specComplianceSummary: 'N15関連 2/3仕様が適合',
      qualitativeObservation: 'Q166却下理由と変更禁止条件の引き継ぎを確認済。実運用での長期継続評価が残課題。',
      status: 'unmeasured',
    },
    {
      id: 'KPI-04',
      goalId: 'G5',
      metricName: '旧版証跡流用・未検証条件の見逃し件数 (CHANGE-001/E01)',
      beforeValue: '見逃し発生 (旧E01で失敗59→58減少、旧E03で全AC自動PASS)',
      currentValue: '0件 (4指標分離＋設計切断独立集計)',
      targetValue: '0件 (必須条件100%直接証跡)',
      specComplianceSummary: 'SP-19a..c 反例回帰テスト定義済（本番接続前）',
      qualitativeObservation: '画面上の分離表示と反例検証ベンチは成立。Goバックエンド実試験との自動連携が残る。',
      status: 'shortfall',
    },
  ];

  // 10. 12 UX Evaluation Scenarios (Q295 + Q347)
  const uxScenarios: UxEvalScenarioItem[] = [
    {
      id: 'UX-01',
      code: '01 初見理解',
      title: '事前説明なしで何のための製品か・何を作らないか（Q166）を説明できる',
      relatedNeedId: 'N05',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['プロダクト概要 (Q249-D)', 'スコープ・非スコープ (Q166)', 'プロダクトマップ'],
      observedPath: ['プロダクトマップ', 'プロダクト概要 (Q249-D)', 'スコープ・非スコープ (Q166)'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: '初見AIは概要と非スコープを特定完了。発案者本人の評価待ち。',
    },
    {
      id: 'UX-02',
      code: '02 目的から品質',
      title: 'ゴールG5から条件別検証（SP-19b）と証跡（E01/E03）まで迷わず辿れる',
      relatedNeedId: 'N19',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['プロダクトマップ (G5)', 'N19 条件ごとの仕様適合', 'SP-19b 詳細', '品質ゲート・CHANGE-001'],
      observedPath: ['プロダクトマップ (G5)', 'N19 条件ごとの仕様適合', '品質ゲート (旧版では選択対象リセット)', 'SP-19b 再選択'],
      lostContextPoint: '旧試作では仕様から品質画面へ移動すると選択対象が外れた（v3では選択維持を強制）',
      aiMockCompleted: true,
      humanFirstTimeResult: 'shortfall',
      observationNote: 'Q295の経路ループ検出例。v3で画面遷移時の選択ID保持を修正済。',
    },
    {
      id: 'UX-03',
      code: '03 数百件探索',
      title: '520仕様の規模試験データから「仕様適合かつ成果未達」を即座に絞り込める',
      relatedNeedId: 'N07',
      evaluatorType: 'ai',
      providedContext: ['url'],
      expectedPath: ['規模試験520仕様切替', '一覧表 (AG Grid)', '着目フィルタ: 適合・成果未達', '対象仕様の根拠確認'],
      observedPath: ['規模試験520仕様切替', '一覧表 (AG Grid)', '着目フィルタ: 適合・成果未達', '対象仕様の根拠確認'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: 'AG Grid仮想スクロールにより520行でも遅延なくフィルタ・復帰を確認。',
    },
    {
      id: 'UX-04',
      code: '04 五表示往復',
      title: '一覧表・ツリー・マトリクス・ノードグラフ・フロー図を選択維持のまま往復できる',
      relatedNeedId: 'N08',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['一覧表 (SP-15b)', 'マトリクス', 'ノードグラフ', '体験価値7レーンフロー', '総合マップ'],
      observedPath: ['一覧表 (SP-15b)', 'マトリクス', 'ノードグラフ', '体験価値7レーンフロー', '総合マップ'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: '④ツールバーの表示形式セグメント切替で同一ID・版・フィルタを維持。',
    },
    {
      id: 'UX-05',
      code: '05 実装から逆引き',
      title: 'システム構成・実装モジュールから上位の要望と過去の意思決定（Q）へ逆引きできる',
      relatedNeedId: 'N05',
      evaluatorType: 'ai',
      providedContext: ['url'],
      expectedPath: ['設計・実装 (構成図)', 'handoff_builder.go', 'SP-15b', 'N15 / G4', 'Q56・Q313'],
      observedPath: ['設計・実装 (構成図)', 'handoff_builder.go', 'SP-15b', 'N15 / G4', 'Q56・Q313'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: '構成図ノードおよび右インスペクター「関連」タブから上流目的へ逆引き可能。',
    },
    {
      id: 'UX-06',
      code: '06 不足情報の発見',
      title: '7スロット情報充足度と設計未接続（E01）から記述欠落箇所を特定できる',
      relatedNeedId: 'N21',
      evaluatorType: 'ai',
      providedContext: ['url'],
      expectedPath: ['分析: 不足・矛盾・情報充足状況', '下部補助パネル: 問題一覧', 'SP-19c 詳細'],
      observedPath: ['分析: 不足・矛盾・情報充足状況', '下部補助パネル: 問題一覧', 'SP-19c 詳細'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: '設計未接続を試験失敗と別列で集計し隠蔽を防止。',
    },
    {
      id: 'UX-07',
      code: '07 非スコープ矛盾検出',
      title: '「コードエディタ内蔵」等の仮説追加時にQ166非スコープ衝突を検出できる',
      relatedNeedId: 'N01',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['提案・仮説モデリング', '仮説入力', 'Q166衝突警告確認', 'Q166判断詳細へ移動'],
      observedPath: ['提案・仮説モデリング', '仮説入力', 'Q166衝突警告確認', 'Q166判断詳細へ移動'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: 'matchHypothesisToSsotでQ166/Q197との衝突を即時警告。',
    },
    {
      id: 'UX-08',
      code: '08 Grilling対話反映',
      title: '保留論点Q365〜Q371へ個別回答・派生分岐し、他質問を汚染せず反映案を確認できる',
      relatedNeedId: 'N02',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['議論・Grilling (3カラム)', 'Q365選択', '補足付き回答・派生分岐', '右カラム反映案確認'],
      observedPath: ['議論・Grilling (3カラム)', 'Q365選択', '補足付き回答・派生分岐', '右カラム反映案確認'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: 'Q300/Q341の3カラムAA構造で質問単位の回答割当を分離。',
    },
    {
      id: 'UX-09',
      code: '09 Excel級直接編集',
      title: 'AG Gridでの直接編集・TSV一括貼付から変更案下書きが作られUndoできる',
      relatedNeedId: 'N07',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['仕様一覧 (AG Grid)', 'セル直接編集 / TSV貼付', '下書き状態確認', 'Ctrl+Zで復元'],
      observedPath: ['仕様一覧 (AG Grid)', 'セル直接編集 / TSV貼付', '下書き状態確認', 'Ctrl+Zで復元'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: 'AG Grid編集イベントとUndo/Redo履歴スタックが連動。',
    },
    {
      id: 'UX-10',
      code: '10 AI交代・引き継ぎ再開',
      title: '会話履歴を持たない別AIへ目的・維持事項・委任範囲付きの引き継ぎ文書を渡せる',
      relatedNeedId: 'N15',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['外部AIへの委任・引き継ぎ (Q327)', '委任範囲チェック選択', '構造化引き継ぎ出力'],
      observedPath: ['外部AIへの委任・引き継ぎ (Q327)', '委任範囲チェック選択', '構造化引き継ぎ出力'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: '委任許可範囲と禁止範囲を明示した構造化パッケージを生成。',
    },
    {
      id: 'UX-11',
      code: '11 仮想適用と部分承認',
      title: '変更案を製品全体へ仮想適用（Q321）して確認後、項目単位で部分承認（Q322）できる',
      relatedNeedId: 'N11',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['表示対象版: 変更案A仮想適用', '総合マップ・時点比較で確認', '変更提案7タブで部分承認'],
      observedPath: ['表示対象版: 変更案A仮想適用', '総合マップ・時点比較で確認', '変更提案7タブで部分承認'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: '仮想適用中は合格済・提供済へ誤昇格させない保護を確認。',
    },
    {
      id: 'UX-12',
      code: '12 適合と成果の分離',
      title: '仕様テスト合格と利用者成果の未達を混同せず次の改善優先度を判断できる',
      relatedNeedId: 'N22',
      evaluatorType: 'both',
      providedContext: ['url'],
      expectedPath: ['品質ゲート・4指標', '成果評価KPI', '改善優先度シミュレータ (Q297)'],
      observedPath: ['品質ゲート・4指標', '成果評価KPI', '改善優先度シミュレータ (Q297)'],
      lostContextPoint: null,
      aiMockCompleted: true,
      humanFirstTimeResult: 'untested',
      observationNote: '全画面・フッターで仕様適合率と成果未達件数を並記。',
    },
  ];

  // 11. Initial Baseline Snapshot (Phase 0 v0.1)
  const specStates: BaselineSnapshotItem['specStates'] = {};
  for (const s of specs) {
    specStates[s.id] = {
      title:s.title, userAction:s.userAction, acceptanceTest:s.acceptanceTest,
      revision: s.revision,
      systemBehavior: s.systemBehavior,
      verification: s.verification,
      outcome: s.outcome,
    };
  }
  const initialBaseline: BaselineSnapshotItem = {
    id: 'BASE-V01',
    name: '製品定義 v0.1 初期ベースライン',
    capturedAt: '2026-12-29 10:00',
    note: 'Phase 0 合意および Q1〜Q378 原文統合時点の初期基準スナップショット',
    specStates,
  };

  // 12. AI Activity Logs (Q234 / Q241)
  const aiLogs: AiActivityLogItem[] = [
    {
      id: 'ACT-01',
      timestamp: '19:05',
      title: 'Q1〜Q378 原文・AA原図（223図）と仕様65件の静的整合性検査',
      targetLabel: 'N28 / SP-28a',
      status: '完了',
      summary: '評価保留7件（Q365〜Q371）、一部未反映の判断サブ項目、および反例E01対象（SP-19c）を抽出しました。',
    },
    {
      id: 'ACT-02',
      timestamp: '19:08',
      title: '変更提案 CR-313（6領域骨格・Grilling 3カラム統合）の影響範囲解析',
      targetLabel: 'CR-313 / N05・N08・N28',
      status: '確認待ち',
      summary: '3仕様の改訂候補と維持すべき既存機能3項目を抽出。人間による部分承認待ちです。',
    },
    {
      id: 'ACT-03',
      timestamp: '19:10',
      title: 'CHANGE-001（ロック解除30分変更）に伴う旧証跡の有効性監査',
      targetLabel: 'SP-19a・SP-19b',
      status: '完了',
      summary: 'S@1（10分）の検証証跡をS@2（30分）で「再検証待ち」へ分離し、旧E03の全AC自動合格を阻止しました。',
    },
  ];

  return {
    goals,
    needs,
    specs,
    capabilities,
    constraints,
    journey,
    evidence,
    decisions,
    proposals,
    outcomeKpis,
    uxScenarios,
    initialBaseline,
    aiLogs,
  };
}

/**
 * Generates 455 deterministic scale-test specifications (7 boundary conditions × 65 canonical specs = 520 total)
 * strictly flagged with `isSimulated: true` so real product achievements are never polluted (Round 22-C).
 */
export function buildScaleTestSpecs(canonicalSpecs: SpecItem[]): SpecItem[] {
  const CONDITIONS = [
    '権限変更競合時',
    '複数人同時編集時',
    '大量データ(1万件)時',
    'ネットワーク遮断時',
    '旧版データ読込時',
    'AI応答タイムアウト時',
    '監査ログ欠損検知時',
  ];
  const generated: SpecItem[] = [];
  let seq = 66;
  for (const base of canonicalSpecs) {
    for (let cIdx = 0; cIdx < CONDITIONS.length; cIdx += 1) {
      const cond = CONDITIONS[cIdx];
      const simId = `SIM-${String(seq).padStart(3, '0')}`;
      seq += 1;
      const verCycle: VerificationStatus[] = ['passed', 'passed', 'unverified', 'reverify', 'failed', 'passed', 'error'];
      const outCycle: ('achieved' | 'shortfall' | 'unmeasured')[] = [
        'achieved',
        'shortfall',
        'unmeasured',
        'unmeasured',
        'shortfall',
        'achieved',
        'unmeasured',
      ];
      generated.push({
        ...base,
        id: simId,
        stepIndex: base.stepIndex * 10 + cIdx + 1,
        title: `${base.title} [${cond}]`,
        userAction: `${cond}に${base.userAction}`,
        systemBehavior: `[規模試験展開] ${cond}においても、${base.systemBehavior}`,
        verification: verCycle[cIdx % verCycle.length],
        outcome: outCycle[cIdx % outCycle.length],
        isSimulated: true,
        isBlocker: false,
      });
    }
  }
  return [...canonicalSpecs, ...generated];
}
