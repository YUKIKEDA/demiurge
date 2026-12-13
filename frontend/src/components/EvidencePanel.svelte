<script lang="ts">
  import type { CodeEvidence } from '../lib/api';
  import { formatDurationMS } from '../lib/ears';
  import Icon from './Icon.svelte';

  interface Props {
    implementations: CodeEvidence[];
    tests: CodeEvidence[];
  }

  let { implementations, tests }: Props = $props();

  let expandedKeys = $state<Record<string, boolean>>({});

  function toggleSnippet(id: string) {
    expandedKeys = { ...expandedKeys, [id]: !expandedKeys[id] };
  }

  function formatNumberedLines(ev: CodeEvidence): { num: number; text: string; highlight: boolean }[] {
    return ev.snippet.split('\n').map((text, idx) => {
      const num = ev.start_line + idx;
      return { num, text, highlight: num === ev.line };
    });
  }
</script>

<div class="evidence-grid">
  <div class="ev-column">
    <div class="ev-col-head">
      <span class="ev-col-title">
        <Icon name="code" size={14} class="ico-muted" />
        実装証跡
      </span>
      <span class="ev-count">{implementations.length}件</span>
    </div>
    {#if implementations.length === 0}
      <div class="ev-empty">
        <Icon name="alert-triangle" size={13} />
        実装コード内に <code>@relation</code> が見つかりません。
      </div>
    {:else}
      <div class="ev-list">
        {#each implementations as ev, idx (`impl-${ev.file}-${ev.line}-${idx}`)}
          {@const key = `impl-${ev.file}-${ev.line}-${idx}`}
          <div class="ev-item">
            <div class="ev-item-top">
              <div class="ev-meta">
                <code class="ev-symbol">{ev.symbol}</code>
                <span class="ev-loc">{ev.file}:{ev.line}</span>
              </div>
              <button class="btn ghost small" onclick={() => toggleSnippet(key)}>
                <Icon name={expandedKeys[key] ? 'chevron-down' : 'chevron-right'} size={12} />
                {expandedKeys[key] ? '閉じる' : '抜粋'}
              </button>
            </div>
            {#if expandedKeys[key]}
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
    {/if}
  </div>

  <div class="ev-column">
    <div class="ev-col-head">
      <span class="ev-col-title">
        <Icon name="flask" size={14} class="ico-muted" />
        テスト保証
      </span>
      <span class="ev-count">{tests.length}件</span>
    </div>
    {#if tests.length === 0}
      <div class="ev-empty">
        <Icon name="alert-triangle" size={13} />
        テストコード内に <code>@relation</code> が見つかりません。
      </div>
    {:else}
      <div class="ev-list">
        {#each tests as ev, idx (`test-${ev.file}-${ev.line}-${idx}`)}
          {@const key = `test-${ev.file}-${ev.line}-${idx}`}
          <div class="ev-item">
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
                  {#if ev.status === 'pass'}
                    <span class="dur-tag ico-ok">{formatDurationMS(ev.duration_ms)}</span>
                  {:else if ev.status === 'fail'}
                    <span class="badge ng">FAIL {formatDurationMS(ev.duration_ms)}</span>
                  {:else if ev.status === 'skip'}
                    <span class="badge neutral">SKIP</span>
                  {:else}
                    <span class="dur-tag ico-muted">未実行</span>
                  {/if}
                </div>
                <span class="ev-loc">{ev.file}:{ev.line}</span>
              </div>
              <button class="btn ghost small" onclick={() => toggleSnippet(key)}>
                <Icon name={expandedKeys[key] ? 'chevron-down' : 'chevron-right'} size={12} />
                {expandedKeys[key] ? '閉じる' : '抜粋'}
              </button>
            </div>
            {#if expandedKeys[key]}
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
    {/if}
  </div>
</div>

<style>
  .evidence-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    margin-top: 12px;
  }
  @media (max-width: 1050px) {
    .evidence-grid {
      grid-template-columns: 1fr;
    }
  }
  .ev-column {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 7px;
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
    background: rgba(255, 255, 255, 0.015);
  }
  .ev-col-title {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 700;
    color: var(--text);
  }
  .ev-count {
    font-family: var(--mono);
    font-size: 11.5px;
    color: var(--muted);
  }
  .ev-empty {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: var(--amber);
    padding: 12px;
  }
  .ev-list {
    display: flex;
    flex-direction: column;
  }
  .ev-item {
    padding: 9px 12px;
    border-top: 1px solid var(--border);
  }
  .ev-item:first-child {
    border-top: none;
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
    font-size: 12px;
    font-weight: 600;
    color: var(--text);
  }
  .dur-tag {
    font-family: var(--mono);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .ev-loc {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--muted);
  }
  .snippet-box {
    margin-top: 8px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 5px;
    padding: 6px 0;
    font-family: var(--mono);
    font-size: 11.5px;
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
    width: 38px;
    flex-shrink: 0;
    color: #6e7681;
    user-select: none;
    text-align: right;
    padding-right: 10px;
  }
  .ln-txt {
    color: #c9d1d9;
  }
  .test-out {
    margin: 6px 0 0;
    padding: 8px;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 5px;
    font-family: var(--mono);
    font-size: 11px;
    color: #c9d1d9;
    white-space: pre-wrap;
    overflow-x: auto;
  }
</style>
