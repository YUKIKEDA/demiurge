<script lang="ts">
  import type { CodeEvidence } from '../lib/api';
  import { formatDurationMS } from '../lib/ears';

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
      <span class="ev-col-title">Realization (実装証跡)</span>
      <span class="badge {implementations.length > 0 ? 'info' : 'warn'}">{implementations.length}件</span>
    </div>
    {#if implementations.length === 0}
      <div class="ev-empty">実装コード内に <code>@relation</code> が見つかりません。</div>
    {:else}
      {#each implementations as ev, idx (`impl-${ev.file}-${ev.line}-${idx}`)}
        {@const key = `impl-${ev.file}-${ev.line}-${idx}`}
        <div class="ev-item">
          <div class="ev-item-top">
            <div class="ev-meta">
              <code class="ev-symbol">{ev.symbol}</code>
              <span class="ev-loc">{ev.file}:{ev.line}</span>
            </div>
            <button class="btn ghost small" onclick={() => toggleSnippet(key)}>
              {expandedKeys[key] ? '抜粋を閉じる' : 'コード抜粋'}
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
    {/if}
  </div>

  <div class="ev-column">
    <div class="ev-col-head">
      <span class="ev-col-title">Guarantee (保証テスト・実測)</span>
      <span class="badge {tests.length > 0 ? 'ok' : 'warn'}">{tests.length}件</span>
    </div>
    {#if tests.length === 0}
      <div class="ev-empty">テストコード内に <code>@relation</code> が見つかりません。</div>
    {:else}
      {#each tests as ev, idx (`test-${ev.file}-${ev.line}-${idx}`)}
        {@const key = `test-${ev.file}-${ev.line}-${idx}`}
        <div class="ev-item">
          <div class="ev-item-top">
            <div class="ev-meta">
              <div class="ev-test-row">
                <code class="ev-symbol">{ev.symbol}</code>
                {#if ev.status === 'pass'}
                  <span class="badge ok">PASS {formatDurationMS(ev.duration_ms)}</span>
                {:else if ev.status === 'fail'}
                  <span class="badge ng">FAIL {formatDurationMS(ev.duration_ms)}</span>
                {:else if ev.status === 'skip'}
                  <span class="badge neutral">SKIP</span>
                {:else}
                  <span class="badge neutral">未実行</span>
                {/if}
              </div>
              <span class="ev-loc">{ev.file}:{ev.line}</span>
            </div>
            <button class="btn ghost small" onclick={() => toggleSnippet(key)}>
              {expandedKeys[key] ? '抜粋を閉じる' : 'コード抜粋'}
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
    {/if}
  </div>
</div>

<style>
  .evidence-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    margin-top: 10px;
  }
  @media (max-width: 1050px) {
    .evidence-grid {
      grid-template-columns: 1fr;
    }
  }
  .ev-column {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .ev-col-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .ev-col-title {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .ev-empty {
    font-size: 12px;
    color: var(--amber);
    padding: 6px 0;
  }
  .ev-item {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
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
    font-weight: 700;
    color: #e2e8f0;
  }
  .ev-loc {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--muted);
  }
  .snippet-box {
    margin-top: 8px;
    background: #060a14;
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
    color: #64748b;
    user-select: none;
    text-align: right;
    padding-right: 10px;
  }
  .ln-txt {
    color: #cbd5e1;
  }
  .test-out {
    margin: 6px 0 0;
    padding: 8px;
    background: #060a14;
    border: 1px solid var(--border);
    border-radius: 5px;
    font-family: var(--mono);
    font-size: 11px;
    color: #86efac;
    white-space: pre-wrap;
    overflow-x: auto;
  }
</style>
