import { describe, expect, it } from 'vitest';
import { GLOSSARY, TAB_HELP_BY_ID, TAB_LABEL_BY_ID } from './glossary';

const componentSources = import.meta.glob('../components/*.svelte', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('Ubiquitous Language glossary (SPEC-011)', () => {
  it('defines all canonical Japanese UI labels', () => {
    expect(GLOSSARY.navAssurance.label).toBe('品質ダッシュボード');
    expect(GLOSSARY.navSpecs.label).toBe('仕様一覧');
    expect(GLOSSARY.navMatrix.label).toBe('関連マトリクス');
    expect(GLOSSARY.navIntake.label).toBe('要件・仕様作成');
    expect(GLOSSARY.navStats.label).toBe('カバレッジ分析');
    expect(GLOSSARY.productCharter.label).toBe('プロダクト方針');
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

  it('bans non-general internal jargon across all UI components (SPEC-011 / SPEC-020)', () => {
    const entries = Object.entries(componentSources);
    expect(entries.length).toBeGreaterThan(0);
    const bannedTerms = ['ローカル実行型', 'GitHub委譲型', 'コンポーネント別カバレッジ'];
    for (const [file, content] of entries) {
      for (const term of bannedTerms) {
        expect(content, `${file} must not contain banned jargon "${term}"`).not.toContain(term);
      }
    }
  });
});
