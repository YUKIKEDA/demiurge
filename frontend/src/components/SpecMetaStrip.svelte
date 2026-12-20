<script lang="ts">
  // @relation(SPEC-011)
  // @relation(SPEC-020)
  import {
    featureLabel,
    itemTypeJa,
    statusJa,
    verdictClass,
    verdictIcon,
    verdictJa,
  } from '../lib/features';
  import Icon from './Icon.svelte';

  interface Props {
    itemType?: string;
    status?: string;
    component?: string | null;
    reqKey?: string | null;
    verdict?: string | null;
    prNumber?: number | null;
    prUrl?: string | null;
    checkedSha?: string | null;
    showExecutionEnv?: boolean;
    onSelectReq?: (reqKey: string) => void;
  }

  let {
    itemType,
    status,
    component,
    reqKey,
    verdict,
    prNumber,
    prUrl,
    checkedSha,
    showExecutionEnv = false,
    onSelectReq,
  }: Props = $props();
</script>

<div class="spec-meta-strip" data-testid="spec-meta-strip">
  {#if itemType}
    <span class="meta-pill">
      <span class="meta-pill-lbl">種別</span>
      <strong>{itemTypeJa(itemType)}</strong>
    </span>
  {/if}

  {#if status}
    <span class="meta-pill">
      <span class="meta-pill-lbl">状態</span>
      <span class="meta-pill-val {status === 'approved' || status === 'done' ? 'ico-ok' : 'ico-warn'}">
        {statusJa(status)}
      </span>
    </span>
  {/if}

  {#if itemType === 'story'}
    <span class="meta-pill">
      <span class="meta-pill-lbl">機能領域</span>
      <strong data-testid="meta-feature-label">横断価値（配下の要件・仕様で実現）</strong>
    </span>
  {:else if component !== undefined}
    <span class="meta-pill">
      <span class="meta-pill-lbl">機能領域</span>
      <strong data-testid="meta-feature-label">{featureLabel(component)}</strong>
    </span>
  {/if}

  {#if reqKey}
    {#if onSelectReq}
      <button type="button" class="meta-pill meta-pill-btn" onclick={() => onSelectReq(reqKey)}>
        <span class="meta-pill-lbl">要件</span>
        <code>{reqKey}</code>
      </button>
    {:else}
      <span class="meta-pill">
        <span class="meta-pill-lbl">要件</span>
        <code>{reqKey}</code>
      </span>
    {/if}
  {/if}

  {#if verdict}
    <span class="meta-pill">
      <span class="meta-pill-lbl">総合判定</span>
      <span class="badge {verdictClass(verdict)} meta-verdict-badge" data-testid="meta-verdict-badge">
        <Icon name={verdictIcon(verdict)} size={11} />
        {verdictJa(verdict)}
      </span>
    </span>
  {/if}

  {#if prNumber}
    <a class="meta-pill meta-pill-link" href={prUrl || '#'} target="_blank" rel="noreferrer">
      <Icon name="git-pull-request" size={12} />
      PR #{prNumber}
    </a>
  {:else if showExecutionEnv}
    <span class="meta-pill">
      <span class="meta-pill-lbl">実行環境</span>
      <strong>ローカル検証</strong>
    </span>
  {/if}

  {#if checkedSha && checkedSha !== 'local'}
    <span class="meta-pill">
      <span class="meta-pill-lbl">コミット</span>
      <code>{checkedSha.slice(0, 8)}</code>
    </span>
  {/if}
</div>

<style>
  .spec-meta-strip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .meta-pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    border-radius: var(--r-sm);
    background: var(--bg);
    border: 1px solid var(--border);
    font-size: var(--text-xs);
    color: var(--text);
    line-height: 1.4;
  }
  .meta-pill-lbl {
    color: var(--muted);
    font-weight: 500;
  }
  .meta-pill-val {
    font-weight: 600;
  }
  .meta-pill code {
    font-size: var(--text-xs);
    color: var(--accent-soft, var(--accent));
    font-weight: 600;
  }
  .meta-pill-btn {
    cursor: pointer;
    font-family: inherit;
    transition: border-color 140ms var(--ease-out);
  }
  .meta-pill-btn:hover {
    border-color: var(--accent);
  }
  .meta-pill-link {
    text-decoration: none;
    color: var(--blue);
    border-color: rgba(88, 166, 255, 0.35);
  }
  .meta-pill-link:hover {
    border-color: var(--blue);
  }
  .meta-verdict-badge {
    padding: 1px 6px;
    font-size: var(--text-xs);
  }
</style>
