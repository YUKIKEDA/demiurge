<script lang="ts">
  // @relation(SPEC-017)
  // @relation(SPEC-020)
  import type { Snippet } from 'svelte';
  import Icon from '../Icon.svelte';
  import Modal from './Modal.svelte';

  export interface GitOpsSyncRow {
    key: string;
    title: string;
    stateLabel: string;
    inSync: boolean;
  }

  interface Props {
    open: boolean;
    title: string;
    ariaLabel: string;
    syncing: boolean;
    loaded: boolean;
    summaryText?: string;
    emptyText?: string;
    items: GitOpsSyncRow[];
    importLabel?: string;
    exportLabel?: string;
    extraTop?: Snippet;
    onClose: () => void;
    onImport: () => void;
    onExport: () => void;
  }

  let {
    open,
    title,
    ariaLabel,
    syncing,
    loaded,
    summaryText = '',
    emptyText = '対象ファイル・レコードはありません。',
    items,
    importLabel = 'Git → DB 取り込み',
    exportLabel = 'DB → Git 書き出し',
    extraTop,
    onClose,
    onImport,
    onExport,
  }: Props = $props();
</script>

{#if open}
  <Modal size="md" {ariaLabel} {onClose}>
    {#snippet header()}
      <h3 class="gitops-modal-title">
        <Icon name="git-pull-request" size={16} />
        {title}
      </h3>
    {/snippet}

    <div class="gitops-modal-body">
      {#if syncing && !loaded}
        <div class="muted">差分を確認中...</div>
      {:else if loaded}
        {#if extraTop}
          {@render extraTop()}
        {/if}
        {#if summaryText}
          <p class="muted gitops-summary">{summaryText}</p>
        {/if}
        {#if items.length === 0}
          <div class="muted gitops-summary">{emptyText}</div>
        {:else}
          <div class="gitops-diff-list">
            {#each items as row (row.key)}
              <div class="gitops-diff-row">
                <code>{row.key}</code>
                <span class="badge {row.inSync ? 'ok' : 'warn'}">{row.stateLabel}</span>
                <span class="gitops-diff-title">{row.title}</span>
              </div>
            {/each}
          </div>
        {/if}
      {/if}
    </div>

    {#snippet footer()}
      <button type="button" class="btn secondary" disabled={syncing} onclick={onImport}>
        {importLabel}
      </button>
      <button type="button" class="btn primary" disabled={syncing} onclick={onExport}>
        {exportLabel}
      </button>
    {/snippet}
  </Modal>
{/if}

<style>
  .gitops-modal-title {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-base);
  }
  .gitops-modal-body {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .gitops-summary {
    margin: 0;
    font-size: var(--text-xs);
  }
  .gitops-diff-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .gitops-diff-row {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-xs);
    padding: 6px 8px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg);
  }
  .gitops-diff-title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
