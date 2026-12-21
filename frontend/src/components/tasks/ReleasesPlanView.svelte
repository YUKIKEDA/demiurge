<script lang="ts">
  // @relation(SPEC-022)
  // @relation(SPEC-017)
  import type {
    GitHubMilestone,
    GitHubWorkspaceOverview,
    ReleaseStrategy,
    StrategyCoverageDiagnostics,
  } from '../../lib/api';
  import { GLOSSARY, deferredCategoryJa, releaseStateJa } from '../../lib/glossary';
  import HelpTooltip from '../HelpTooltip.svelte';
  import Icon from '../Icon.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import StatusBadge from '../ui/StatusBadge.svelte';

  interface Props {
    overview: GitHubWorkspaceOverview;
    canManage?: boolean;
    releaseStrategies?: Record<number, ReleaseStrategy>;
    coverageDiagnostics?: StrategyCoverageDiagnostics | null;
    onOpenSpec?: (key: string) => void;
    onOpenReleaseModal: (milestoneNum?: number, suggestedTitle?: string) => void;
    onOpenStrategyModal?: (r: { milestone_number: number; title: string; planning_mode: string }) => void;
    onEditMilestone: (m: GitHubMilestone) => void;
    onToggleMilestoneState: (m: GitHubMilestone) => void;
    onDeleteMilestone: (m: GitHubMilestone) => void;
    onDownloadEvidencePack?: (format: 'html' | 'markdown' | 'json', milestoneNum?: number, title?: string) => void;
  }

  let {
    overview,
    canManage = false,
    releaseStrategies = {},
    coverageDiagnostics = null,
    onOpenSpec,
    onOpenReleaseModal,
    onOpenStrategyModal,
    onEditMilestone,
    onToggleMilestoneState,
    onDeleteMilestone,
    onDownloadEvidencePack,
  }: Props = $props();
</script>

<div class="scroll-region releases-layout">
  <section class="section-block">
    <div class="section-head">
      <h3>
        <Icon name="target" size={16} class="ico-muted" />
        リリース計画（Milestones）と品質準備率
      </h3>
      <span class="muted section-sub">期日あり＝計画線先行 / 期日なし＝機能先行 の両運用に対応</span>
    </div>

    {#if coverageDiagnostics && (coverageDiagnostics.summary.unlinked_milestones_count > 0 || coverageDiagnostics.summary.unstarted_strategies > 0)}
      <div class="strategy-diag-banner" data-testid="release-strategy-gap-banner">
        <Icon name="alert-triangle" size={14} class="ico-warn" />
        <span>
          戦略ギャップ診断: 戦略未紐づけマイルストーン
          <strong>{coverageDiagnostics.summary.unlinked_milestones_count}件</strong>
          ／ 仕様・マイルストーン未着手
          <strong>{coverageDiagnostics.summary.unstarted_strategies}件</strong>
          （スコープ外記録 {coverageDiagnostics.summary.deferred_items_count}件）
        </span>
      </div>
    {/if}

    {#if overview.readiness.length === 0}
      <EmptyState message="マイルストーンがまだありません。「新規マイルストーン」から作成してください。" />
    {:else}
      <div class="ms-grid">
        {#each overview.readiness as r (r.milestone_number)}
          {@const rawMs = overview.milestones.find((m) => m.number === r.milestone_number)}
          {@const relStrat = releaseStrategies[r.milestone_number]}
          <article class="card ms-card" data-testid="milestone-card">
            <div class="ms-card-head">
              <div class="ms-title-row">
                <StatusBadge tone={r.state === 'open' ? 'ok' : 'neutral'}>
                  {r.state === 'open' ? '進行中' : 'クローズ済'}
                </StatusBadge>
                <StatusBadge tone={r.planning_mode === 'time_boxed' ? 'info' : 'warn'}>
                  {r.planning_mode === 'time_boxed' ? '計画線先行' : '機能先行'}
                </StatusBadge>
                <a class="ms-title" href={r.html_url} target="_blank" rel="noreferrer">{r.title}</a>
              </div>
              <div class="ms-head-right">
                <div class="ms-due">
                  {#if r.due_on}
                    <Icon name="clock" size={12} />
                    期日: <code>{r.due_on}</code>
                  {:else}
                    <span class="muted">期日未設定</span>
                  {/if}
                </div>
                {#if rawMs}
                  <button
                    type="button"
                    class="btn ghost small"
                    disabled={!canManage}
                    title={canManage ? 'マイルストーンを編集します' : '編集には管理者ログインが必要です'}
                    onclick={() => onEditMilestone(rawMs)}
                    aria-label="編集"
                  >
                    <Icon name="pencil" size={12} />
                  </button>
                  <button
                    type="button"
                    class="btn ghost small"
                    disabled={!canManage}
                    title={canManage ? 'マイルストーンの状態を切り替えます' : '変更には管理者ログインが必要です'}
                    onclick={() => onToggleMilestoneState(rawMs)}
                  >
                    {rawMs.state === 'open' ? 'クローズ' : '再オープン'}
                  </button>
                  <button
                    type="button"
                    class="btn ghost small danger-text"
                    disabled={!canManage}
                    title={canManage ? 'マイルストーンを削除します' : '削除には管理者ログインが必要です'}
                    onclick={() => onDeleteMilestone(rawMs)}
                    aria-label="削除"
                  >
                    <Icon name="trash" size={12} />
                  </button>
                {/if}
              </div>
            </div>

            {#if r.description}
              <p class="ms-desc">{r.description}</p>
            {/if}

            <div class="ms-strategy-box">
              <div class="ms-strategy-head">
                {#if relStrat?.strategy_key}
                  <StatusBadge tone="info">戦略: {relStrat.strategy_key}</StatusBadge>
                {:else}
                  <StatusBadge tone="warn">戦略未紐づけ</StatusBadge>
                {/if}
                <StatusBadge tone="neutral">
                  スコープ外記録: {relStrat?.deferred_items?.length || 0}件
                </StatusBadge>
              </div>
              {#if relStrat?.planning_rationale}
                <p class="ms-rationale">判断根拠: {relStrat.planning_rationale}</p>
              {/if}
              {#if relStrat?.deferred_items && relStrat.deferred_items.length > 0}
                <ul class="deferred-mini-list">
                  {#each relStrat.deferred_items as d, idx (idx)}
                    <li>
                      <StatusBadge tone={d.category === 'wont' ? 'neutral' : 'warn'}>
                        {deferredCategoryJa(d.category)}
                      </StatusBadge>
                      <strong>{d.title}</strong>
                      <span class="muted">— {d.reason}</span>
                    </li>
                  {/each}
                </ul>
              {/if}
            </div>

            <div class="readiness-bars">
              <div class="bar-block">
                <div class="bar-head">
                  <span>Issue 消化率</span>
                  <strong>{r.issue_completion_pct}% ({r.closed_issues}/{r.total_issues})</strong>
                </div>
                <div class="bar-track">
                  <div class="bar-fill bar-fill-issue" style="width: {r.issue_completion_pct}%"></div>
                </div>
              </div>
              <div class="bar-block">
                <div class="bar-head">
                  <span>仕様 PASS 率</span>
                  <strong>{r.spec_pass_pct}% ({r.linked_specs_passed}/{r.linked_specs_total})</strong>
                </div>
                <div class="bar-track">
                  <div class="bar-fill bar-fill-spec" style="width: {r.spec_pass_pct}%"></div>
                </div>
              </div>
            </div>

            {#if r.linked_stories.length > 0 || r.linked_specs.length > 0}
              <div class="ms-specs-strip">
                {#each r.linked_stories as st (st.key)}
                  <button type="button" class="spec-chip" onclick={() => onOpenSpec?.(st.key)}>
                    <code>{st.key}</code>
                  </button>
                {/each}
                {#each r.linked_specs as sp (sp.key)}
                  <button type="button" class="spec-chip" onclick={() => onOpenSpec?.(sp.key)}>
                    <code>{sp.key}</code>
                    {#if sp.verdict === 'consistent'}
                      <Icon name="check-circle" size={11} class="ico-ok" />
                    {/if}
                  </button>
                {/each}
              </div>
            {/if}

            <div class="ms-actions">
              <button
                type="button"
                class="btn secondary small"
                disabled={!canManage}
                title={canManage
                  ? 'リリースノートを生成してリリース下書きを作成します'
                  : 'リリース下書きの作成には管理者ログインが必要です'}
                onclick={() => onOpenReleaseModal(r.milestone_number, r.title)}
              >
                <Icon name="sparkles" size={12} />
                リリース下書き作成
              </button>
              {#if onOpenStrategyModal}
                <button
                  type="button"
                  class="btn secondary small"
                  disabled={!canManage}
                  title={canManage
                    ? '戦略紐づけ・計画方式の根拠・スコープ外判断を記録します'
                    : '編集には管理者ログインが必要です'}
                  onclick={() => onOpenStrategyModal(r)}
                >
                  <Icon name="target" size={12} />
                  戦略・スコープ外
                </button>
              {/if}
              {#if onDownloadEvidencePack}
                <button
                  type="button"
                  class="btn ghost small"
                  title="このマイルストーンに関連する仕様・受け入れ条件・実装証跡・テスト結果の品質証明書（HTML）を出力します"
                  onclick={() => onDownloadEvidencePack('html', r.milestone_number, r.title)}
                >
                  <Icon name="shield-check" size={12} />
                  品質証明書 (HTML)
                </button>
              {/if}
            </div>
          </article>
        {/each}
      </div>
    {/if}
  </section>

  {#if onDownloadEvidencePack}
    <section class="section-block">
      <div class="section-head">
        <h3>
          <Icon name="shield-check" size={16} class="ico-muted" />
          {GLOSSARY.evidencePack.label}（凍結出力）
          <HelpTooltip text={GLOSSARY.evidencePack.help} label="リリース品質証明書の説明" align="left" />
        </h3>
        <span class="muted section-sub">プロダクト方針・仕様全文・記述ルール検証・実装証跡・自動テスト結果を単一ファイルへ凍結出力</span>
      </div>
      <div class="card evidence-pack-bar" data-testid="evidence-pack-bar">
        <div class="evidence-pack-copy">
          <strong>オフライン監査・リリース承認用パッケージ</strong>
          <p class="muted">外部 CDN に依存しない自己完結 HTML、GitHub Release 添付向け Markdown、機械解析向け JSON の 3 形式に対応しています。</p>
        </div>
        <div class="evidence-pack-actions">
          <button type="button" class="btn secondary small" onclick={() => onDownloadEvidencePack('html')}>
            <Icon name="shield-check" size={12} />
            HTML 証明書をダウンロード
          </button>
          <button type="button" class="btn secondary small" onclick={() => onDownloadEvidencePack('markdown')}>
            <Icon name="file-code" size={12} />
            Markdown (.md)
          </button>
          <button type="button" class="btn ghost small" onclick={() => onDownloadEvidencePack('json')}>
            <Icon name="code" size={12} />
            JSON (.json)
          </button>
        </div>
      </div>
    </section>
  {/if}

  <section class="section-block">
    <div class="section-head">
      <h3>
        <Icon name="sparkles" size={16} class="ico-muted" />
        GitHub Releases
      </h3>
    </div>
    {#if overview.releases.length === 0}
      <EmptyState message="GitHub Releases はまだ作成されていません。" />
    {:else}
      <div class="release-list">
        {#each overview.releases as rel (rel.id)}
          <div class="card release-row">
            <div class="rel-info">
              <code class="rel-tag">{rel.tag_name}</code>
              <StatusBadge tone={rel.draft ? 'warn' : rel.prerelease ? 'info' : 'ok'}>
                {releaseStateJa(rel.draft, rel.prerelease)}
              </StatusBadge>
              <span class="rel-name">{rel.name || rel.tag_name}</span>
            </div>
            <a class="btn ghost small" href={rel.html_url} target="_blank" rel="noreferrer">
              <Icon name="external-link" size={12} />
              GitHub で開く
            </a>
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>

<style>
  .scroll-region {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 2px;
  }
  .releases-layout {
    display: flex;
    flex-direction: column;
    gap: 18px;
    padding-bottom: 16px;
  }
  .section-block {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .section-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .section-head h3 {
    margin: 0;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: var(--text-base);
  }
  .section-sub {
    font-size: var(--text-xs);
  }
  .ms-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
    gap: 12px;
  }
  .ms-card {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 14px 16px;
    margin-bottom: 0;
  }
  .ms-card-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 8px;
    flex-wrap: wrap;
  }
  .ms-title-row {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .ms-title {
    font-size: var(--text-base);
    font-weight: 700;
    color: var(--text);
    text-decoration: none;
  }
  .ms-title:hover {
    color: var(--info);
  }
  .ms-head-right {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    flex-shrink: 0;
  }
  .ms-due {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .ms-desc {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--muted);
    line-height: 1.5;
  }
  .readiness-bars {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
    padding: 10px;
    border-radius: 8px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .bar-block {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .bar-head {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 8px;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .bar-head strong {
    color: var(--text);
    font-family: var(--sans);
    font-variant-numeric: tabular-nums;
  }
  .bar-track {
    height: 6px;
    border-radius: 999px;
    background: var(--bg-elev);
    overflow: hidden;
  }
  .bar-fill {
    height: 100%;
    border-radius: 999px;
  }
  .bar-fill-issue {
    background: var(--info);
  }
  .bar-fill-spec {
    background: var(--ok);
  }
  .ms-specs-strip {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .spec-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 7px;
    border-radius: 6px;
    background: rgba(240, 180, 41, 0.1);
    border: 1px solid rgba(240, 180, 41, 0.3);
    color: var(--accent);
    font-size: var(--text-xs);
    cursor: pointer;
  }
  .spec-chip code {
    font-family: var(--mono);
    font-weight: 600;
  }
  .ms-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    padding-top: 6px;
    border-top: 1px solid var(--border);
  }
  .danger-text {
    color: var(--ng);
  }
  .release-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .release-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    padding: 10px 14px;
    margin-bottom: 0;
    flex-wrap: wrap;
  }
  .rel-info {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .rel-tag {
    font-family: var(--mono);
    font-weight: 700;
    font-size: var(--text-sm);
    color: var(--accent);
  }
  .rel-name {
    font-size: var(--text-sm);
    font-weight: 600;
  }
  .evidence-pack-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 14px 16px;
  }
  .evidence-pack-copy p {
    margin: 4px 0 0;
    font-size: var(--text-xs);
  }
  .evidence-pack-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
  }
  .strategy-diag-banner {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 8px;
    border: 1px solid rgba(245, 158, 11, 0.35);
    background: rgba(245, 158, 11, 0.08);
    font-size: var(--text-sm);
  }
  .ms-strategy-box {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 8px 10px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.02);
    font-size: var(--text-xs);
  }
  .ms-strategy-head {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .ms-rationale {
    margin: 0;
    color: var(--muted);
    font-size: var(--text-xs);
    line-height: 1.4;
  }
  .deferred-mini-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .deferred-mini-list li {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
</style>
