<!-- @relation(SPEC-011) -->
<script lang="ts">
  import Icon from './Icon.svelte';

  interface Props {
    text: string;
    label?: string;
    align?: 'left' | 'center' | 'right';
  }

  let { text, label = '用語・操作のヘルプ', align = 'center' }: Props = $props();

  let hovered = $state(false);
  let focused = $state(false);
  let pinned = $state(false);
  let open = $derived(hovered || focused || pinned);
  let wrapEl = $state<HTMLSpanElement | null>(null);

  function togglePin(e: MouseEvent) {
    e.stopPropagation();
    pinned = !pinned;
  }

  function closeAll() {
    hovered = false;
    focused = false;
    pinned = false;
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      closeAll();
    }
  }

  function onDocClick(e: MouseEvent) {
    if (wrapEl && !wrapEl.contains(e.target as Node)) {
      closeAll();
    }
  }

  function onDocKey(e: KeyboardEvent) {
    if (e.key === 'Escape') closeAll();
  }

  $effect(() => {
    if (!open) return;
    window.addEventListener('click', onDocClick);
    window.addEventListener('keydown', onDocKey);
    return () => {
      window.removeEventListener('click', onDocClick);
      window.removeEventListener('keydown', onDocKey);
    };
  });
</script>

<span class="help-wrap" bind:this={wrapEl}>
  <button
    type="button"
    class="help-trigger"
    aria-label={label}
    aria-expanded={open}
    title={text}
    onclick={togglePin}
    onmouseenter={() => (hovered = true)}
    onmouseleave={() => (hovered = false)}
    onfocus={() => (focused = true)}
    onblur={() => (focused = false)}
    onkeydown={onKeyDown}
  >
    <Icon name="help-circle" size={13} />
  </button>
  {#if open}
    <span class="help-popover align-{align}" role="tooltip">
      {text}
    </span>
  {/if}
</span>

<style>
  .help-wrap {
    position: relative;
    display: inline-flex;
    align-items: center;
    vertical-align: middle;
  }
  .help-trigger {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 18px;
    height: 18px;
    padding: 0;
    border: none;
    border-radius: 50%;
    background: transparent;
    color: var(--muted);
    cursor: help;
    transition:
      color 140ms var(--ease-out),
      background-color 140ms var(--ease-out);
  }
  .help-trigger:hover,
  .help-trigger:focus-visible {
    color: var(--blue);
    background: rgba(88, 166, 255, 0.12);
    outline: none;
  }
  .help-popover {
    position: absolute;
    bottom: calc(100% + 7px);
    z-index: 90;
    width: max-content;
    max-width: 280px;
    padding: 7px 10px;
    border-radius: 7px;
    border: 1px solid var(--border-strong);
    background: var(--bg-elev);
    color: var(--text);
    font-size: var(--text-xs);
    font-weight: 400;
    line-height: 1.5;
    white-space: normal;
    text-align: left;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
    pointer-events: none;
  }
  .help-popover.align-center {
    left: 50%;
    transform: translateX(-50%);
  }
  .help-popover.align-left {
    left: 0;
  }
  .help-popover.align-right {
    right: 0;
  }
</style>
