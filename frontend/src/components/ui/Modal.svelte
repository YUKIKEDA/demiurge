<script lang="ts">
  // @relation(SPEC-017)
  // @relation(SPEC-020)
  import type { Snippet } from 'svelte';
  import { focusTrap, getActiveTrapDepth } from '../../lib/focusTrap';
  import Icon from '../Icon.svelte';

  interface Props {
    title?: string;
    titleId?: string;
    ariaLabel?: string;
    size?: 'sm' | 'md' | 'lg' | 'xl';
    flushBody?: boolean;
    closeTestId?: string;
    footerAlign?: 'end' | 'between';
    disableEscape?: boolean;
    onClose: () => void;
    header?: Snippet;
    children: Snippet;
    footer?: Snippet;
  }

  let {
    title = '',
    titleId,
    ariaLabel,
    size = 'md',
    flushBody = false,
    closeTestId,
    footerAlign = 'end',
    disableEscape = false,
    onClose,
    header,
    children,
    footer,
  }: Props = $props();

  const layerOffset = getActiveTrapDepth() * 10;
  const backdropZ = 60 + layerOffset;
  const boxZ = 65 + layerOffset;
</script>

<div
  class="ui-modal-backdrop"
  style="z-index: {backdropZ};"
  role="presentation"
  onclick={onClose}
></div>
<div
  class="ui-modal-box size-{size}"
  style="z-index: {boxZ};"
  role="dialog"
  aria-modal="true"
  aria-labelledby={titleId || undefined}
  aria-label={!titleId ? ariaLabel || title : undefined}
  use:focusTrap={{ onEscape: disableEscape ? undefined : onClose }}
>
  <div class="ui-modal-head">
    {#if header}
      {@render header()}
    {:else}
      <h3 id={titleId} class="ui-modal-title">{title}</h3>
    {/if}
    <button
      type="button"
      class="btn ghost small ui-modal-close"
      onclick={onClose}
      aria-label="閉じる"
      title="閉じる (Esc)"
      data-testid={closeTestId}
    >
      <Icon name="x" size={15} />
    </button>
  </div>

  <div class="ui-modal-body" class:flush-body={flushBody}>
    {@render children()}
  </div>

  {#if footer}
    <div class="ui-modal-foot align-{footerAlign}">
      {@render footer()}
    </div>
  {/if}
</div>

<style>
  .ui-modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(5, 8, 13, 0.65);
    backdrop-filter: blur(2px);
    z-index: 60;
  }
  .ui-modal-box {
    position: fixed;
    inset: 0;
    margin: auto;
    width: min(640px, 94vw);
    height: fit-content;
    max-height: 92dvh;
    background: var(--panel);
    border: 1px solid var(--border-strong);
    border-radius: var(--r-lg, 12px);
    box-shadow: 0 22px 60px rgba(0, 0, 0, 0.55);
    z-index: 70;
    display: flex;
    flex-direction: column;
  }
  .ui-modal-box.size-sm {
    width: min(480px, 94vw);
  }
  .ui-modal-box.size-lg {
    width: min(760px, 94vw);
  }
  .ui-modal-box.size-xl {
    width: min(860px, 95vw);
  }
  .ui-modal-body.flush-body {
    padding: 0;
    gap: 0;
  }
  .ui-modal-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 12px 16px;
    border-bottom: 1px solid var(--border);
    border-top-left-radius: var(--r-lg, 12px);
    border-top-right-radius: var(--r-lg, 12px);
    background: var(--bg-elev);
    flex-shrink: 0;
  }
  .ui-modal-title {
    margin: 0;
    font-size: var(--text-base);
  }
  .ui-modal-close {
    padding: 5px;
    line-height: 1;
    flex-shrink: 0;
  }
  .ui-modal-body {
    padding: 14px 16px;
    overflow-y: auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .ui-modal-foot {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 16px;
    border-top: 1px solid var(--border);
    border-bottom-left-radius: var(--r-lg, 12px);
    border-bottom-right-radius: var(--r-lg, 12px);
    background: var(--bg-elev);
    flex-shrink: 0;
  }
  .ui-modal-foot.align-end {
    justify-content: flex-end;
  }
  .ui-modal-foot.align-between {
    justify-content: space-between;
  }
</style>
