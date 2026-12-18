import { describe, expect, it } from 'vitest';
import { GLOSSARY, TAB_HELP_BY_ID, TAB_LABEL_BY_ID } from './glossary';

const componentSources = import.meta.glob('../components/*.svelte', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('Ubiquitous Language glossary & Information Architecture (SPEC-011 / SPEC-020)', () => {
  it('defines all canonical Japanese UI labels', () => {
    expect(GLOSSARY.navAssurance.label).toBe('品質ダッシュボード');
    expect(GLOSSARY.navSpecs.label).toBe('仕様一覧');
    expect(GLOSSARY.navMatrix.label).toBe('関連マトリクス');
    expect(GLOSSARY.navTasks.label).toBe('タスク・リリース');
    expect(GLOSSARY.navIntake.label).toBe('要件・仕様作成');
    expect(GLOSSARY.navStats.label).toBe('カバレッジ分析');
    expect(GLOSSARY.productCharter.label).toBe('プロダクト方針');
    expect(GLOSSARY.implEvidence.label).toBe('実装証跡');
    expect(GLOSSARY.testEvidence.label).toBe('テスト保証');
    expect(GLOSSARY.stageStructural.label).toBe('① 構造検証');
    expect(GLOSSARY.stageBehavioral.label).toBe('② テスト検証');
    expect(GLOSSARY.stageSemantic.label).toBe('③ AI 照合');
    expect(GLOSSARY.overallVerdict.label).toBe('総合判定');
    expect(GLOSSARY.rerunTests.label).toBe('テストを再実行');
    expect(GLOSSARY.ruleCompliance.label).toBe('記述ルール準拠');
    expect(GLOSSARY.acceptanceCriteria.label).toBe('受け入れ条件');
  });

  it('provides non-empty help tooltip text for every glossary entry and tab', () => {
    for (const entry of Object.values(GLOSSARY)) {
      expect(entry.label.trim().length).toBeGreaterThan(0);
      expect(entry.help.trim().length).toBeGreaterThan(10);
    }
    for (const tab of Object.keys(TAB_LABEL_BY_ID) as Array<keyof typeof TAB_LABEL_BY_ID>) {
      expect(TAB_LABEL_BY_ID[tab].length).toBeGreaterThan(0);
      expect(TAB_HELP_BY_ID[tab].length).toBeGreaterThan(10);
    }
  });

  it('bans inconsistent terminology and internal jargon across all UI components', () => {
    const entries = Object.entries(componentSources);
    expect(entries.length).toBeGreaterThan(0);
    const bannedTerms = [
      'ローカル実行型',
      'GitHub委譲型',
      'コンポーネント別カバレッジ',
      'コンポーネントで絞り込み',
      '実装ファイル',
      'テストファイル',
      '紐づく SPEC',
    ];
    for (const [file, content] of entries) {
      for (const term of bannedTerms) {
        expect(
          content,
          `${file} must not contain inconsistent/banned term "${term}"`,
        ).not.toContain(term);
      }
    }
  });

  it('enforces shared SpecMetaStrip and EvidencePanel across all specification detail screens', () => {
    const specsSrc = componentSources['../components/SpecsRunnerTab.svelte'] || '';
    const matrixSrc = componentSources['../components/TraceMatrixTab.svelte'] || '';
    const graphSrc = componentSources['../components/AssuranceGraph.svelte'] || '';

    for (const [name, src] of [
      ['SpecsRunnerTab.svelte', specsSrc],
      ['TraceMatrixTab.svelte', matrixSrc],
      ['AssuranceGraph.svelte', graphSrc],
    ]) {
      expect(src, `${name} must use shared SpecMetaStrip`).toContain('SpecMetaStrip');
      expect(src, `${name} must use shared EvidencePanel`).toContain('EvidencePanel');
    }

    expect(matrixSrc).toContain('GLOSSARY.stageStructural.label');
    expect(matrixSrc).toContain('GLOSSARY.stageBehavioral.label');
    expect(matrixSrc).toContain('GLOSSARY.stageSemantic.label');
  });

  it('enforces Issue #66 strategy scroll, blue info bar, RBAC guards, Charter Modal, and graph Escape', () => {
    const pat = componentSources['../components/ProductAssuranceTab.svelte'] || '';
    const ag = componentSources['../components/AssuranceGraph.svelte'] || '';
    expect(pat).toMatch(/\.strategy-view\s*\{[^}]*overflow-y:\s*auto/s);
    expect(pat).toMatch(/\.progress-fill\.info\s*\{[^}]*background:\s*var\(--blue\)/s);
    expect(pat).toContain("import Modal from './ui/Modal.svelte'");
    expect(pat).toContain('if (!canManage)');
    expect(ag).toContain('document.querySelector(\'[role="dialog"]\')');
  });
});
