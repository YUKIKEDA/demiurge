<script lang="ts">
  import type { EARSSpecLint } from '../lib/api';
  import { patternBadgeClass, patternLabel } from '../lib/ears';

  interface Props {
    lint: EARSSpecLint;
    compact?: boolean;
  }

  let { lint, compact = false }: Props = $props();
</script>

<div class="ears-wrap" class:compact>
  <div class="ears-bar">
    <span class="ears-heading">Strict EARS Specification</span>
    <span class="badge {lint.valid ? (lint.warning_count > 0 ? 'warn' : 'ok') : 'ng'}">
      {lint.valid ? 'EARS PASS' : 'EARS FAIL'}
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
          <span class="badge {clause.valid ? (clause.issues.length > 0 ? 'warn' : 'ok') : 'ng'}">
            {clause.valid ? (clause.issues.length > 0 ? 'WARN' : 'LINT OK') : 'LINT FAIL'}
          </span>
        </div>

        <div class="ears-sentence">
          {#if clause.pattern !== 'invalid' && clause.language === 'ja'}
            {#if clause.pattern === 'unwanted_behavior'}
              <span class="tok-kw">{clause.keyword}</span>
              <span class="tok-cond">{clause.condition}</span>
              <span class="tok-kw">{clause.then_keyword}</span><span class="tok-punct">、</span>
            {:else if clause.condition}
              <span class="tok-cond">{clause.condition}</span>
              <span class="tok-kw">{clause.keyword}</span><span class="tok-punct">、</span>
            {/if}
            <span class="tok-sys">{clause.system}は{#if clause.pattern === 'ubiquitous'}、{/if}</span>
            <span class="tok-resp">{clause.response}</span>
            <span class="tok-modal">{clause.modal}。</span>
          {:else if clause.pattern !== 'invalid'}
            {#if clause.keyword}
              <span class="tok-kw">{clause.keyword}</span>
              <span class="tok-cond">{clause.condition}</span><span class="tok-punct">,</span>
            {/if}
            {#if clause.then_keyword}
              <span class="tok-kw">{clause.then_keyword}</span>
            {/if}
            <span class="tok-sys">THE {clause.system}</span>
            <span class="tok-modal">{clause.modal}</span>
            <span class="tok-resp">{clause.response}.</span>
          {:else}
            <span class="tok-raw">{clause.raw || '(EARS受け入れ条件が未定義です)'}</span>
          {/if}
        </div>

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
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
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
    border-left: 3px solid var(--green);
    border-radius: 7px;
    padding: 10px 12px;
  }
  .ears-card.invalid {
    border-left-color: var(--red);
    background: rgba(239, 68, 68, 0.04);
  }
  .compact .ears-card {
    padding: 8px 10px;
  }
  .ears-card-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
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
    color: var(--amber);
    background: rgba(245, 158, 11, 0.12);
    padding: 1px 6px;
    border-radius: 4px;
  }
  .ears-sentence {
    font-size: 13px;
    line-height: 1.7;
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px;
  }
  .tok-kw {
    font-size: 11.5px;
    font-weight: 700;
    padding: 1px 6px;
    border-radius: 4px;
    background: rgba(245, 158, 11, 0.18);
    color: #fcd34d;
  }
  .tok-cond {
    color: #a5f3fc;
  }
  .tok-punct {
    color: var(--muted);
    margin-left: -3px;
  }
  .tok-sys {
    font-weight: 600;
    color: #93c5fd;
    background: rgba(59, 130, 246, 0.12);
    padding: 0 5px;
    border-radius: 4px;
  }
  .tok-modal {
    font-size: 11.5px;
    font-weight: 800;
    padding: 1px 6px;
    border-radius: 4px;
    background: rgba(34, 197, 94, 0.2);
    color: #4ade80;
  }
  .tok-resp {
    color: var(--text);
  }
  .tok-raw {
    color: #fca5a5;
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
