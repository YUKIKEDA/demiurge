<script lang="ts">
  import type { EARSSpecLint } from '../lib/api';
  import { patternBadgeClass, patternLabel } from '../lib/ears';
  import { renderInline } from '../lib/markdown';

  interface Props {
    lint: EARSSpecLint;
    compact?: boolean;
  }

  let { lint, compact = false }: Props = $props();
</script>

<div class="ears-wrap" class:compact>
  <div class="ears-bar">
    <span class="ears-heading">EARS 受け入れ条件</span>
    <span class="badge {lint.valid ? (lint.warning_count > 0 ? 'warn' : 'ok') : 'ng'}">
      {lint.valid ? 'PASS' : 'FAIL'}
    </span>
    <span class="muted ears-summary">{lint.summary}</span>
  </div>

  <div class="ears-list">
    {#each lint.clauses as clause, idx (`${clause.id}-${idx}`)}
      <div class="ears-card" class:invalid={!clause.valid}>
        <div class="ears-card-head">
          <div class="ears-head-left">
            <span class="ac-id">{clause.id}</span>
            <span class="badge {patternBadgeClass(clause.pattern)}">{patternLabel(clause.pattern)}</span>
          </div>
          {#if !clause.valid || clause.issues.length > 0}
            <span class="badge {clause.valid ? 'warn' : 'ng'}">
              {clause.valid ? 'WARN' : 'LINT FAIL'}
            </span>
          {/if}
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
    gap: 8px;
    flex-wrap: wrap;
  }
  .ears-heading {
    font-size: 11.5px;
    font-weight: 700;
    letter-spacing: 0.04em;
    color: var(--muted);
  }
  .ears-summary {
    font-size: 12px;
  }
  .ears-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .ears-card {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 10px 14px;
  }
  .ears-card.invalid {
    border-color: rgba(239, 68, 68, 0.45);
    background: rgba(239, 68, 68, 0.04);
  }
  .compact .ears-card {
    padding: 9px 12px;
  }
  .ears-card-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    padding-bottom: 7px;
    margin-bottom: 7px;
    border-bottom: 1px solid rgba(38, 50, 70, 0.8);
  }
  .ears-head-left {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .ac-id {
    font-family: var(--mono);
    font-size: 12px;
    font-weight: 700;
    color: var(--text);
  }
  .ears-fields {
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .ears-row {
    display: grid;
    grid-template-columns: 72px 1fr;
    gap: 12px;
    align-items: baseline;
    font-size: 13px;
    line-height: 1.6;
  }
  .ears-row dt {
    color: var(--muted);
    font-size: 11.5px;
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
    background: var(--panel-2);
    border: 1px solid var(--border);
    padding: 0 5px;
    border-radius: 4px;
    font-family: var(--mono);
    font-size: 12px;
    color: #e2e8f0;
  }
  .missing-val {
    color: #fca5a5;
    font-size: 12px;
  }
  .ears-issues {
    margin-top: 8px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .issue-row {
    font-size: 12px;
    padding: 5px 8px;
    border-radius: 5px;
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .issue-row.err {
    background: rgba(239, 68, 68, 0.12);
    color: #fca5a5;
    border: 1px solid rgba(239, 68, 68, 0.25);
  }
  .issue-row.wrn {
    background: rgba(245, 158, 11, 0.12);
    color: #fcd34d;
    border: 1px solid rgba(245, 158, 11, 0.25);
  }
  .issue-code {
    font-weight: 700;
    font-size: 11px;
    flex-shrink: 0;
  }
</style>
