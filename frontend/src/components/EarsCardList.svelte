<script lang="ts">
  import type { ACCoverage, ACCoverageSummary, EARSPattern, EARSSpecLint } from '../lib/api';
  import { patternLabelJa } from '../lib/ears';
  import { renderInline } from '../lib/markdown';
  import { GLOSSARY } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    lint: EARSSpecLint;
    acCoverage?: ACCoverageSummary | null;
    compact?: boolean;
  }

  let { lint, acCoverage = null, compact = false }: Props = $props();

  let acMap = $derived.by(() => {
    const m = new Map<string, ACCoverage>();
    for (const c of acCoverage?.clauses ?? []) {
      m.set(c.ac_id.toUpperCase(), c);
    }
    return m;
  });

  function patternIcon(p: EARSPattern): IconName {
    switch (p) {
      case 'event_driven':
        return 'zap';
      case 'state_driven':
        return 'repeat';
      case 'unwanted_behavior':
        return 'alert-octagon';
      case 'optional_feature':
        return 'sliders';
      case 'ubiquitous':
        return 'globe';
      default:
        return 'x-circle';
    }
  }
</script>

<div class="ears-wrap" class:compact>
  <div class="ears-bar">
    <Icon
      name={lint.valid ? (lint.warning_count > 0 ? 'alert-triangle' : 'check-circle') : 'x-circle'}
      size={14}
      class={lint.valid ? (lint.warning_count > 0 ? 'ico-warn' : 'ico-ok') : 'ico-ng'}
    />
    <span class="ears-heading">{GLOSSARY.acceptanceCriteria.label}</span>
    <HelpTooltip text={GLOSSARY.acceptanceCriteria.help} label="受け入れ条件の説明" align="left" />
    <span class="muted ears-summary">{lint.summary}</span>
    {#if acCoverage && acCoverage.total_ac > 0}
      {#if acCoverage.partial_coverage}
        <span class="badge warn" data-testid="ac-partial-coverage-badge">
          <Icon name="alert-triangle" size={11} />
          部分カバー ({acCoverage.verified_test_ac}/{acCoverage.total_ac} AC 証明済・未検証あり)
        </span>
      {:else if acCoverage.has_ac_level_tags && acCoverage.verified_test_ac === acCoverage.total_ac}
        <span class="badge ok" data-testid="ac-full-coverage-badge">
          <Icon name="check-circle" size={11} />
          全 AC テスト証明済 ({acCoverage.verified_test_ac}/{acCoverage.total_ac})
        </span>
      {/if}
    {/if}
  </div>

  <div class="ears-list">
    {#each lint.clauses as clause, idx (`${clause.id}-${idx}`)}
      {@const acCov = acMap.get(clause.id.toUpperCase())}
      <div class="ears-clause" class:invalid={!clause.valid}>
        <div class="ears-clause-head">
          <div class="ears-head-left">
            <span class="ac-id">{clause.id}</span>
            <span class="pat-tag">
              <Icon name={patternIcon(clause.pattern)} size={12} class={clause.pattern === 'invalid' ? 'ico-ng' : 'ico-muted'} />
              {patternLabelJa(clause.pattern)}
            </span>
          </div>
          <div class="ears-head-right">
            {#if acCov && (acCov.has_direct_tag || acCoverage?.has_ac_level_tags)}
              {#if acCov.status === 'verified'}
                <span class="badge ok" data-testid="ac-clause-status">
                  <Icon name="check-circle" size={11} />
                  AC 検証済
                </span>
              {:else if acCov.status === 'failed'}
                <span class="badge ng" data-testid="ac-clause-status">
                  <Icon name="x-circle" size={11} />
                  AC テスト失敗
                </span>
              {:else if acCov.status === 'static_ok'}
                <span class="badge neutral" data-testid="ac-clause-status">
                  <Icon name="flask" size={11} />
                  テスト紐付済 ({acCov.test_count})
                </span>
              {:else}
                <span class="badge warn" data-testid="ac-clause-status">
                  <Icon name="alert-triangle" size={11} />
                  未検証 AC
                </span>
              {/if}
            {/if}
            {#if !clause.valid || clause.issues.length > 0}
              <span class="badge {clause.valid ? 'warn' : 'ng'}">
                <Icon name={clause.valid ? 'alert-triangle' : 'x-circle'} size={11} />
                {clause.valid ? '要確認' : '記述ルール違反'}
              </span>
            {/if}
          </div>
        </div>

        <dl class="ears-fields">
          {#if clause.precondition || clause.pattern !== 'ubiquitous'}
            <div class="ears-row">
              <dt>事前条件</dt>
              <dd>
                {#if clause.precondition}
                  {@html renderInline(clause.precondition)}
                {:else}
                  <span class="missing-val">(未定義)</span>
                {/if}
              </dd>
            </div>
          {/if}

          <div class="ears-row">
            <dt>対象</dt>
            <dd class="target-val">
              {#if clause.target}
                {@html renderInline(clause.target)}
              {:else}
                <span class="missing-val">(未定義)</span>
              {/if}
            </dd>
          </div>

          <div class="ears-row">
            <dt>事後条件</dt>
            <dd>
              {#if clause.postcondition}
                {@html renderInline(clause.postcondition)}
              {:else}
                <span class="missing-val">(未定義)</span>
              {/if}
            </dd>
          </div>
        </dl>

        {#if clause.issues.length > 0}
          <div class="ears-issues">
            {#each clause.issues as issue, i (`${issue.code}-${i}`)}
              <div class="issue-row {issue.severity === 'error' ? 'err' : 'wrn'}">
                <Icon name={issue.severity === 'error' ? 'x-circle' : 'alert-triangle'} size={13} />
                <code class="issue-code">{issue.code}</code>
                <span>{issue.message}</span>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    {/each}
  </div>
</div>

<style>
  .ears-wrap {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .ears-bar {
    display: flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
  }
  .ears-heading {
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--text);
  }
  .ears-summary {
    font-size: var(--text-xs);
  }
  .ears-list {
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    overflow: hidden;
    background: var(--panel);
  }
  .ears-clause {
    padding: 12px 16px;
    border-top: 1px solid rgba(226, 232, 244, 0.07);
  }
  .ears-clause:first-child {
    border-top: none;
  }
  .ears-clause.invalid {
    background: rgba(248, 81, 73, 0.05);
  }
  .compact .ears-clause {
    padding: 10px 13px;
  }
  .ears-clause-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    margin-bottom: 7px;
  }
  .ears-head-left,
  .ears-head-right {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .ac-id {
    font-family: var(--mono);
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--text);
  }
  .pat-tag {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--text-xs);
    color: var(--muted);
  }
  .ears-fields {
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .ears-row {
    display: grid;
    grid-template-columns: 68px 1fr;
    gap: 12px;
    align-items: baseline;
    font-size: var(--text-sm);
    line-height: 1.6;
  }
  .ears-row dt {
    color: var(--muted);
    font-size: var(--text-xs);
    font-weight: 600;
    text-align: right;
    user-select: none;
  }
  .ears-row dd {
    margin: 0;
    color: var(--text);
    white-space: pre-line;
  }
  .ears-row dd.target-val {
    font-weight: 600;
  }
  .ears-row dd :global(code) {
    background: rgba(226, 232, 244, 0.08);
    border: none;
    padding: 1px 5px;
    border-radius: 4px;
    font-family: var(--mono);
    font-size: var(--text-xs);
    color: var(--text);
  }
  .missing-val {
    color: #ff7b72;
    font-size: var(--text-xs);
  }
  .ears-issues {
    margin-top: 8px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .issue-row {
    font-size: var(--text-xs);
    padding: 5px 8px;
    border-radius: 5px;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .issue-row.err {
    background: rgba(248, 81, 73, 0.12);
    color: #ffa198;
    border: 1px solid rgba(248, 81, 73, 0.25);
  }
  .issue-row.wrn {
    background: rgba(245, 158, 11, 0.12);
    color: #fcd34d;
    border: 1px solid rgba(245, 158, 11, 0.25);
  }
  .issue-code {
    font-weight: 700;
    font-size: var(--text-xs);
    flex-shrink: 0;
  }
</style>
