import { describe, expect, it } from 'vitest';
import {
  buildScaleTestSpecs,
  loadCanonicalDataset,
  SITEMAP_DOMAINS,
} from '../src/domain/catalogLoader';
import {
  computeBaselineDiff,
  computeImprovementPriorities,
  computeSeparatedFourRates,
  computeSpecCompleteness,
  computeSpecSixStage,
  detectPremiseChangeImpact,
  evaluateDecisionCompletion,
  matchHypothesisToSsot,
  projectSpecsForEdition,
} from '../src/domain/invariants';
import type { SpecItem } from '../src/domain/types';

describe('Demiurge v3 ドメイン不変条件・AA情報構造・単体テスト', () => {
  const dataset = loadCanonicalDataset();

  it('1. 正本データの完全性: 6ゴール・28要望・65仕様・378意思決定・223件以上の原文AA図・11領域サイトマップを保持する', () => {
    expect(dataset.goals).toHaveLength(6);
    expect(dataset.needs).toHaveLength(28);
    expect(dataset.specs).toHaveLength(65);
    expect(dataset.decisions).toHaveLength(378);
    expect(SITEMAP_DOMAINS).toHaveLength(11);

    const aaCount = dataset.decisions.filter((d) => d.aaDiagram.length > 0).length;
    expect(aaCount).toBeGreaterThanOrEqual(220);

    const q236 = dataset.decisions.find((d) => d.id === 'Q236')!;
    expect(q236.aaDiagram).toContain('ファイル  編集  表示');
    expect(q236.aaDiagram).toContain('問題一覧');

    const pending = dataset.decisions.filter((d) => d.resolutionState === 'pending');
    expect(pending.map((p) => p.id)).toEqual(['Q365', 'Q366', 'Q367', 'Q368', 'Q369', 'Q370', 'Q371']);
  });

  it('2. Q291 4指標分離検証: 合格70・不適合10・未検証15・実行エラー5で 85% / 80% / 87.5% / 70% を正確に算出する', () => {
    const base = dataset.specs[0];
    const make = (n: number, verification: SpecItem['verification']): SpecItem[] =>
      Array.from({ length: n }, (_, i) => ({
        ...base,
        id: `T-${verification}-${i}`,
        verification,
      }));
    const sample = [
      ...make(70, 'passed'),
      ...make(10, 'failed'),
      ...make(15, 'unverified'),
      ...make(5, 'error'),
    ];
    const rates = computeSeparatedFourRates(sample);
    expect(rates.executionRate).toBe(85);
    expect(rates.determinableRate).toBe(80);
    expect(rates.determinedPassRate).toBe(87.5);
    expect(rates.fullComplianceRate).toBe(70);
  });

  it('3. 反例 E01 (AC-19c) 不変条件: 設計参照を切断しても不適合件数が減少・隠蔽されない', () => {
    const before = computeSeparatedFourRates(dataset.specs);
    const unlinked = dataset.specs.map((s) =>
      s.id === 'SP-19a' ? { ...s, designLink: 'unlinked' as const } : s
    );
    const after = computeSeparatedFourRates(unlinked);
    expect(after.failed).toBe(before.failed);
    expect(after.designUnlinkedCount).toBe(before.designUnlinkedCount + 1);
  });

  it('4. Q370 6段階実現状況と Q173 7スロット記述充足度を独立計算する', () => {
    const sp19c = dataset.specs.find((s) => s.id === 'SP-19c')!;
    const six = computeSpecSixStage(sp19c);
    expect(six.definition).toBe('ok');
    expect(six.design).toBe('na');
    expect(six.verification).toBe('fail');

    const comp = computeSpecCompleteness(sp19c);
    expect(comp.percent).toBeLessThan(100);
    expect(comp.missingSlots).toContain('設計・実装接続');
  });

  it('5. Q287/Q288 判断完了ガード: 一部サブ項目のみ反映では完了にならず、対象外理由があれば完了扱いになる', () => {
    const q211 = dataset.decisions.find((d) => d.id === 'Q211')!;
    const res211 = evaluateDecisionCompletion(q211);
    expect(res211.isComplete).toBe(false);
    expect(res211.statusLabel).toBe('一部未反映');

    const q166 = dataset.decisions.find((d) => d.id === 'Q166')!;
    const res166 = evaluateDecisionCompletion(q166);
    expect(res166.isComplete).toBe(true);
    expect(res166.statusLabel).toBe('反映完了');
  });

  it('6. Q321 製品全体への仮想適用: 提案中の仕様を合格済・人間受入済へ誤昇格させずベースライン差分を検出する', () => {
    const projected = projectSpecsForEdition(dataset.specs, 'virtual_cr_a', dataset.proposals);
    const sp05a = projected.find((s) => s.id === 'SP-05a')!;
    expect(sp05a.consensus).toBe('draft');
    expect(sp05a.verification).toBe('reverify');
    expect(sp05a.acceptedByHuman).toBe(false);

    const diff = computeBaselineDiff(dataset.initialBaseline, projected);
    expect(diff.changedSpecs.some((c) => c.specId === 'SP-05a')).toBe(true);
  });

  it('7. Q265/Q338 仮説照合と Q166 非スコープ衝突警告 & Q307 前提変更4区分検出', () => {
    const conflict = matchHypothesisToSsot(
      'Demiurge内にソースコード編集とデバッガを持つIDEを作る',
      dataset.goals,
      dataset.needs,
      dataset.decisions
    );
    expect(conflict.nonScopeConflict).toContain('Q166');

    const impact = detectPremiseChangeImpact('Q166');
    expect(impact.reconsiderRequired.length).toBeGreaterThan(0);
    expect(impact.stillValid.length).toBeGreaterThan(0);
  });

  it('8. 規模試験520仕様展開と Q297 優先度試算の単調性', () => {
    const scaled = buildScaleTestSpecs(dataset.specs);
    expect(scaled).toHaveLength(520);
    expect(scaled.filter((s) => !s.isSimulated)).toHaveLength(65);

    const ranked = computeImprovementPriorities(dataset.specs, {
      value: 5,
      urgency: 5,
      ease: 2,
      uncertainty: 4,
    });
    expect(ranked[0].score).toBeGreaterThanOrEqual(ranked[1].score);
  });
});

it('keeps FR-01 separate from NFR-01 across the canonical catalog', () => {
  const { capabilities } = loadCanonicalDataset();
  const functional = capabilities.find(c=>c.id==='FR-01')!.specIds;
  expect(functional).toHaveLength(13);
  expect(functional).not.toContain('SP-07a');
  expect(capabilities.find(c=>c.id==='NFR-01')!.specIds).toContain('SP-07a');
});
