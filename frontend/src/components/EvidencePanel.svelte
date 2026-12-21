<script lang="ts">
  // @relation(SPEC-011)
  // @relation(SPEC-020)
  import type { CodeEvidence } from '../lib/api';
  import { formatDurationMS } from '../lib/ears';
  import { GLOSSARY } from '../lib/glossary';
  import HelpTooltip from './HelpTooltip.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    implementations: CodeEvidence[];
    tests: CodeEvidence[];
    mode?: 'both' | 'impl' | 'test';
    layout?: 'grid' | 'stack';
    fallbackImplFiles?: string[];
    fallbackTestFiles?: string[];
  }

  let {
    implementations,
    tests,
    mode = 'both',
    layout = 'grid',
    fallbackImplFiles = [],
    fallbackTestFiles = [],
  }: Props = $props();

  const INITIAL_VISIBLE = 5;
  let expandedKeys = $state<Record<string, boolean>>({});
  let showAllImpl = $state(false);
  let showAllTest = $state(false);

  function toggleSnippet(id: string) {
    expandedKeys = { ...expandedKeys, [id]: !expandedKeys[id] };
  }

  function formatNumberedLines(ev: CodeEvidence): { num: number; text: string; highlight: boolean }[] {
    return ev.snippet.split('\n').map((text, idx) => {
      const num = ev.start_line + idx;
      return { num, text, highlight: num === ev.line };
    });
  }

  let showImpl = $derived(mode === 'both' || mode === 'impl');
  let showTest = $derived(mode === 'both' || mode === 'test');
  let implCount = $derived(implementations.length > 0 ? implementations.length : fallbackImplFiles.length);
  let testCount = $derived(tests.length > 0 ? tests.length : fallbackTestFiles.length);
  let sortedTests = $derived.by(() => {
    const failed = tests.filter((t) => t.status === 'fail');
    const rest = tests.filter((t) => t.status !== 'fail');
    return failed.length > 0 ? [...failed, ...rest] : tests;
  });
  let visibleImpls = $derived(showAllImpl ? implementations : implementations.slice(0, INITIAL_VISIBLE));
  let visibleTests = $derived(showAllTest ? sortedTests : sortedTests.slice(0, INITIAL_VISIBLE));
</script>

<div class="evidence-grid" class:stack={layout === 'stack' || mode !== 'both'}>
  {#if showImpl}
    <div class="ev-column" data-testid="evidence-impl-panel">
      <div class="ev-col-head">
        <span class="ev-col-title">
          <Icon name="code" size={14} class="ico-muted" />
          {GLOSSARY.implEvidence.label}
          <HelpTooltip text={GLOSSARY.implEvidence.help} label="実装証跡の説明" align="left" />
        </span>
        <span class="ev-count">{implCount}件</span>
      </div>
      {#if implementations.length > 0}
        <div class="ev-list">
          {#each visibleImpls as ev, idx (`impl-${ev.file}-${ev.line}-${idx}`)}
            {@const key = `impl-${ev.file}-${ev.line}-${idx}`}
            <div class="ev-item" data-testid="evidence-impl-row">
              <div class="ev-item-top">
                <div class="ev-meta">
                  <div class="ev-test-row"><code class="ev-symbol">{ev.symbol}</code>{#if ev.ac_id}<span class="badge neutral" data-testid="evidence-ac-tag">#{ev.ac_id}</span>{/if}</div>
                  <span class="ev-loc">{ev.file}:{ev.line}</span>
                </div>
                {#if ev.snippet}
                  <button type="button" class="btn ghost small" onclick={() => toggleSnippet(key)}>
                    <Icon name={expandedKeys[key] ? 'chevron-down' : 'chevron-right'} size={12} />
                    {expandedKeys[key] ? '閉じる' : '抜粋'}
                  </button>
                {/if}
              </div>
              {#if expandedKeys[key] && ev.snippet}
                <div class="snippet-box">
                  {#each formatNumberedLines(ev) as ln (ln.num)}
                    <div class="code-line" class:hl={ln.highlight}>
                      <span class="ln-no">{ln.num}</span>
                      <span class="ln-txt">{ln.text}</span>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/each}
        </div>
        {#if implementations.length > INITIAL_VISIBLE}
          <button type="button" class="ev-more-btn" onclick={() => (showAllImpl = !showAllImpl)}>
            <Icon name={showAllImpl ? 'chevron-down' : 'chevron-right'} size={13} />
            {showAllImpl ? '折りたたむ' : `他 ${implementations.length - INITIAL_VISIBLE} 件を表示`}
          </button>
        {/if}
      {:else if fallbackImplFiles.length > 0}
        <div class="ev-list">
          {#each fallbackImplFiles as file (file)}
            <div class="ev-item" data-testid="evidence-impl-row">
              <div class="ev-item-top">
                <div class="ev-meta">
                  <code class="ev-symbol">{file}</code>
                </div>
              </div>
            </div>
          {/each}
        </div>
      {:else}
        <div class="ev-empty">
          <Icon name="alert-triangle" size={13} />
          紐づく実装コード証跡がまだ登録されていません。
        </div>
      {/if}
    </div>
  {/if}

  {#if showTest}
    <div class="ev-column" data-testid="evidence-test-panel">
      <div class="ev-col-head">
        <span class="ev-col-title">
          <Icon name="flask" size={14} class="ico-muted" />
          {GLOSSARY.testEvidence.label}
          <HelpTooltip text={GLOSSARY.testEvidence.help} label="テスト保証の説明" align="left" />
        </span>
        <span class="ev-count">{testCount}件</span>
      </div>
      {#if tests.length > 0}
        <div class="ev-list">
          {#each visibleTests as ev, idx (`test-${ev.file}-${ev.line}-${idx}`)}
            {@const key = `test-${ev.file}-${ev.line}-${idx}`}
            <div class="ev-item" data-testid="evidence-test-row">
              <div class="ev-item-top">
                <div class="ev-meta">
                  <div class="ev-test-row">
                    {#if ev.status === 'pass'}
                      <Icon name="check-circle" size={14} class="ico-ok" />
                    {:else if ev.status === 'fail'}
                      <Icon name="x-circle" size={14} class="ico-ng" />
                    {:else}
                      <Icon name="clock" size={14} class="ico-muted" />
                    {/if}
                    <code class="ev-symbol">{ev.symbol}</code>
                    {#if ev.ac_id}<span class="badge neutral" data-testid="evidence-ac-tag">#{ev.ac_id}</span>{/if}
                    {#if ev.status === 'pass'}
                      <span class="dur-tag ico-ok">{formatDurationMS(ev.duration_ms)}</span>
                    {:else if ev.status === 'fail'}
                      <span class="badge ng">失敗 {formatDurationMS(ev.duration_ms)}</span>
                    {:else if ev.status === 'skip'}
                      <span class="badge neutral">スキップ</span>
                    {:else}
                      <span class="dur-tag ico-muted">未実行</span>
                    {/if}
                  </div>
                  <span class="ev-loc">{ev.file}:{ev.line}</span>
                </div>
                {#if ev.snippet}
                  <button type="button" class="btn ghost small" onclick={() => toggleSnippet(key)}>
                    <Icon name={expandedKeys[key] ? 'chevron-down' : 'chevron-right'} size={12} />
                    {expandedKeys[key] ? '閉じる' : '抜粋'}
                  </button>
                {/if}
              </div>
              {#if expandedKeys[key] && ev.snippet}
                <div class="snippet-box">
                  {#each formatNumberedLines(ev) as ln (ln.num)}
                    <div class="code-line" class:hl={ln.highlight}>
                      <span class="ln-no">{ln.num}</span>
                      <span class="ln-txt">{ln.text}</span>
                    </div>
                  {/each}
                </div>
                {#if ev.output}
                  <pre class="test-out">{ev.output}</pre>
                {/if}
              {/if}
            </div>
          {/each}
        </div>
        {#if sortedTests.length > INITIAL_VISIBLE}
          <button type="button" class="ev-more-btn" onclick={() => (showAllTest = !showAllTest)}>
            <Icon name={showAllTest ? 'chevron-down' : 'chevron-right'} size={13} />
            {showAllTest ? '折りたたむ' : `他 ${sortedTests.length - INITIAL_VISIBLE} 件を表示`}
          </button>
        {/if}
      {:else if fallbackTestFiles.length > 0}
        <div class="ev-list">
          {#each fallbackTestFiles as file (file)}
            <div class="ev-item" data-testid="evidence-test-row">
              <div class="ev-item-top">
                <div class="ev-meta">
                  <code class="ev-symbol">{file}</code>
                </div>
              </div>
            </div>
          {/each}
        </div>
      {:else}
        <div class="ev-empty">
          <Icon name="alert-triangle" size={13} />
          紐づく自動テスト証跡がまだ登録されていません。
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .evidence-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    margin-top: 12px;
  }
  .evidence-grid.stack {
    grid-template-columns: 1fr;
    margin-top: 0;
  }
  @media (max-width: 1050px) {
    .evidence-grid {
      grid-template-columns: 1fr;
    }
  }
  .ev-column {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }
  .ev-col-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 8px 12px;
    border-bottom: 1px solid var(--border);
    background: rgba(238, 240, 245, 0.02);
  }
  .ev-col-title {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    font-weight: 700;
    color: var(--text);
  }
  .ev-count {
    font-family: var(--sans);
    font-size: var(--text-xs);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .ev-empty {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-xs);
    color: var(--amber);
    padding: 12px;
  }
  .ev-list {
    display: flex;
    flex-direction: column;
  }
  .ev-item {
    padding: 8px 12px;
    border-top: 1px solid rgba(226, 232, 244, 0.06);
  }
  .ev-item:first-child {
    border-top: none;
  }
  .ev-more-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    width: 100%;
    padding: 8px 12px;
    border: none;
    border-top: 1px solid var(--border);
    background: transparent;
    color: var(--text-sec);
    font-family: inherit;
    font-size: var(--text-xs);
    font-weight: 500;
    cursor: pointer;
  }
  .ev-more-btn:hover {
    background: var(--panel-2);
    color: var(--text);
  }
  .ev-item-top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .ev-meta {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .ev-test-row {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .ev-symbol {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--text);
    word-break: break-all;
  }
  .dur-tag {
    font-family: var(--sans);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .ev-loc {
    font-family: var(--mono);
    font-size: var(--text-xs);
    color: var(--muted);
    word-break: break-all;
  }
  .snippet-box {
    margin-top: 8px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 5px;
    padding: 6px 0;
    font-family: var(--mono);
    font-size: var(--text-xs);
    line-height: 1.5;
    overflow-x: auto;
  }
  .code-line {
    display: flex;
    padding: 0 10px;
    white-space: pre;
  }
  .code-line.hl {
    background: rgba(245, 158, 11, 0.14);
  }
  .ln-no {
    width: 40px;
    flex-shrink: 0;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    user-select: none;
    text-align: right;
    padding-right: 12px;
  }
  .ln-txt {
    color: var(--text-sec);
  }
  .test-out {
    margin: 6px 0 0;
    padding: 8px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 5px;
    font-family: var(--mono);
    font-size: var(--text-xs);
    color: var(--text-sec);
    white-space: pre-wrap;
    overflow-x: auto;
  }
</style>
