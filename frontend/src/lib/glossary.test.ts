// @relation(SPEC-011)
// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';
import {
  GLOSSARY,
  TAB_HELP_BY_ID,
  TAB_LABEL_BY_ID,
  aiConnectionModeJa,
  aiProviderJa,
  deferredCategoryJa,
  insightStatusJa,
  issueStateJa,
  jobModeJa,
  jobStatusJa,
  linkTypeJa,
  parseApprovedKeys,
  proposalStatusJa,
  releaseStateJa,
  severityJa,
  strategyActionJa,
  syncStateJa,
  testExecStatusJa,
  toRepoRelativeSpecPath,
  triggerModeJa,
} from './glossary';

const allSvelteSources = import.meta.glob('../**/*.svelte', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

function extractTemplateMarkup(rawSvelte: string): string {
  return rawSvelte
    .replace(/<script[\s\S]*?<\/script>/g, '')
    .replace(/<style[\s\S]*?<\/style>/g, '')
    .replace(/<!--[\s\S]*?-->/g, '');
}

describe('Ubiquitous Language glossary & Information Architecture (SPEC-011 / SPEC-020 / Issue #71)', () => {
  it('defines all canonical Japanese UI labels across all 7 tabs and domain concepts', () => {
    expect(GLOSSARY.navDiscovery.label).toBe('市場・顧客分析');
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
    expect(GLOSSARY.rerunTests.help).toContain('go test -json');
    expect(GLOSSARY.ruleCompliance.label).toBe('記述ルール準拠');
    expect(GLOSSARY.acceptanceCriteria.label).toBe('受け入れ条件');
    expect(GLOSSARY.dependencyGraph.label).toBe('依存関係グラフ');
    expect(GLOSSARY.impactAnalysis.label).toBe('影響範囲分析');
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

  it('formats all raw enums, JSON arrays, and server absolute filesystem paths cleanly', () => {
    expect(toRepoRelativeSpecPath('D:\\home\\Programs\\Golang\\demiurge\\specs')).toBe('specs');
    expect(
      toRepoRelativeSpecPath('C:/Users/demo/work/demiurge/specs/discovery', 'specs/discovery'),
    ).toBe('specs/discovery');
    expect(toRepoRelativeSpecPath('/var/lib/demiurge/custom-dir', 'specs/')).toBe('specs/');
    expect(toRepoRelativeSpecPath('./specs/strategy', 'specs/strategy')).toBe('specs/strategy');
    expect(toRepoRelativeSpecPath('foo/../../etc/passwd', 'specs/')).toBe('specs/');
    expect(toRepoRelativeSpecPath('specs/../../secret', 'specs/')).toBe('specs/');

    expect(insightStatusJa('active')).toBe('未対応');
    expect(insightStatusJa('addressed')).toBe('対応済（STORY接続）');
    expect(insightStatusJa('archived')).toBe('アーカイブ済');

    expect(syncStateJa('in_sync')).toBe('同期済');
    expect(syncStateJa('modified')).toBe('差分あり');
    expect(syncStateJa('db_only')).toBe('DBのみ');
    expect(syncStateJa('file_only')).toBe('ファイルのみ');

    expect(triggerModeJa('manual')).toBe('手動実行');
    expect(triggerModeJa('scheduled')).toBe('定期実行');
    expect(severityJa('high')).toBe('優先度: 高');
    expect(strategyActionJa('create_theme')).toBe('新規テーマ提案');
    expect(proposalStatusJa('proposed')).toBe('承認待ち');
    expect(parseApprovedKeys('["STORY-003","SPEC-023"]')).toBe('STORY-003, SPEC-023');
    expect(parseApprovedKeys('[]')).toBe('');

    expect(linkTypeJa('derives_from')).toBe('派生元');
    expect(linkTypeJa('decided_by')).toBe('設計判断');
    expect(linkTypeJa('relates_to')).toBe('関連');
    expect(testExecStatusJa('pass')).toBe('合格');
    expect(testExecStatusJa('fail')).toBe('失敗');
    expect(testExecStatusJa('not_run')).toBe('未実行');

    expect(jobModeJa('local')).toBe('ローカル自動実装');
    expect(jobStatusJa('succeeded')).toBe('完了');
    expect(deferredCategoryJa('wont')).toBe('対象外');
    expect(issueStateJa('open')).toBe('未完了');
    expect(issueStateJa('closed', 'not_planned')).toBe('対応しない');
    expect(releaseStateJa(true, false)).toBe('下書き');
    expect(releaseStateJa(false, true)).toBe('プレリリース');
    expect(releaseStateJa(false, false)).toBe('公開済');
    expect(aiProviderJa('mock-copilot-sdk')).toBe('オフライン検証 AI');
    expect(aiProviderJa('copilot-sdk')).toBe('GitHub Copilot SDK');
    expect(aiProviderJa('github-copilot-sdk:gpt-5')).toBe('GitHub Copilot SDK');
    expect(aiProviderJa('antigravity-cli:gemini-4-carbon-medium')).toBe('Antigravity CLI (Gemini)');
    expect(aiProviderJa('gemini-cli')).toBe('Google Gemini CLI');
    expect(aiProviderJa('gemini:gemini-2.5-pro')).toBe('Google Gemini API');
    expect(aiProviderJa('claude-cli')).toBe('Claude Code CLI');
    expect(aiProviderJa('anthropic:claude-sonnet-4-5')).toBe('Claude API (Anthropic)');
    expect(aiProviderJa('codex-cli')).toBe('OpenAI Codex CLI');
    expect(aiProviderJa('openai:gpt-5')).toBe('OpenAI / Codex API');
    expect(aiConnectionModeJa('local-cli')).toBe('ローカル CLI');
    expect(aiConnectionModeJa('api-key')).toBe('個人 API キー');
  });

  it('scans all ../**/*.svelte files and bans internal jargon, raw enums, and raw server paths', () => {
    const entries = Object.entries(allSvelteSources);
    expect(entries.length).toBeGreaterThanOrEqual(35);

    const bannedAnywhere = [
      'ローカル実行型',
      'GitHub委譲型',
      'コンポーネント別カバレッジ',
      'コンポーネントで絞り込み',
      '実装ファイル',
      'テストファイル',
      '紐づく SPEC',
      'go test -json',
      'go test 実測',
      '-self-check',
      'FTS5',
      'SQLite',
      'DAG 依存グラフ',
      'Non-Goals',
      'non_goals）',
      'LINT FAIL',
      'NOT RUN',
      'mock-copilot-sdk',
      'health.specs_dir',
      'health?.specs_dir',
    ];

    const bannedInTemplates = [
      '@relation',
      'UNLINKED',
      '（Discovery）',
      '(Impact Analysis)',
      '(Purpose)',
      '(Objective)',
      "Won't",
      'Deferred',
      'Pre-release',
      'Published',
      'Draft Release',
      'Open のみ',
      'Closed のみ',
      '{selectedInsight.status}',
      '{rep.report.trigger_mode}',
      '{g.severity}',
      '{selectedProposal.queue_item.status}',
      '{selectedProposal.queue_item.approved_keys_json}',
      '{lk.link_type}',
      '{j.mode}',
      '{j.status}',
    ];

    for (const [file, content] of entries) {
      for (const term of bannedAnywhere) {
        expect(content, `${file} must not contain banned term "${term}"`).not.toContain(term);
      }
      const tmpl = extractTemplateMarkup(content);
      for (const term of bannedInTemplates) {
        expect(tmpl, `${file} template must not expose "${term}"`).not.toContain(term);
      }
      expect(tmpl, `${file} template must not expose "EARS"`).not.toMatch(
        /(?<![A-Za-z0-9_])EARS(?![A-Za-z0-9_])/,
      );
      expect(tmpl, `${file} must sanitize specs_dir via toRepoRelativeSpecPath`).not.toMatch(
        /\{[^}]*\.(?:specs_dir|discovery_dir)\}/,
      );
      // Also inspect <script> blocks (comments stripped) so banned raw UI tokens do not sneak into option labels or toasts
      const noComments = content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');
      for (const scriptBanned of [
        'UNLINKED',
        "Won't",
        'Pre-release',
        'Draft Release',
        'Open のみ',
        'Closed のみ',
      ]) {
        expect(
          noComments,
          `${file} script/template must not contain "${scriptBanned}"`,
        ).not.toContain(scriptBanned);
      }
    }

    const reposSrc = allSvelteSources['../components/settings/GitHubReposSection.svelte'] || '';
    expect(reposSrc).toContain('r.local_path && adminStatus.can_manage');
  });

  it('enforces shared SpecMetaStrip and EvidencePanel across all specification detail screens', () => {
    const specsSrc = allSvelteSources['../components/SpecsRunnerTab.svelte'] || '';
    const matrixSrc = allSvelteSources['../components/TraceMatrixTab.svelte'] || '';
    const graphSrc = allSvelteSources['../components/AssuranceGraph.svelte'] || '';

    for (const [name, src] of [
      ['SpecsRunnerTab.svelte', specsSrc],
      ['TraceMatrixTab.svelte', matrixSrc],
      ['AssuranceGraph.svelte', graphSrc],
    ]) {
      expect(src, `${name} must use shared SpecMetaStrip`).toContain('SpecMetaStrip');
      expect(src, `${name} must use shared EvidencePanel`).toContain('EvidencePanel');
    }

    // AssuranceGraph must render SpecMetaStrip across story, req, spec, and impl/test inspector views (4 places)
    expect((graphSrc.match(/<SpecMetaStrip\b/g) || []).length).toBeGreaterThanOrEqual(4);

    expect(matrixSrc).toContain('GLOSSARY.stageStructural.label');
    expect(matrixSrc).toContain('GLOSSARY.stageBehavioral.label');
    expect(matrixSrc).toContain('GLOSSARY.stageSemantic.label');
  });

  it('enforces Issue #66 strategy scroll, blue info bar, RBAC guards, Charter Modal, and graph Escape', () => {
    const strat = allSvelteSources['../components/discovery/StrategyKpiView.svelte'] || '';
    const ag = allSvelteSources['../components/AssuranceGraph.svelte'] || '';
    expect(strat).toMatch(/\.strategy-view\s*\{[^}]*overflow-y:\s*auto/s);
    expect(strat).toMatch(/\.progress-fill\.info\s*\{[^}]*background:\s*var\(--blue\)/s);
    expect(strat).toContain("import Modal from '../ui/Modal.svelte'");
    expect(strat).toContain('if (!canManage)');
    expect(ag).toContain('document.querySelector(\'[role="dialog"]\')');
  });
});
