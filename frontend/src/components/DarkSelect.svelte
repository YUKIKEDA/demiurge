<script lang="ts">
  // @relation(SPEC-017)
  // @relation(SPEC-020)
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';

  export interface SelectOption {
    value: string;
    label: string;
  }

  interface Props {
    value: string;
    options: SelectOption[];
    ariaLabel: string;
    placeholder?: string;
    id?: string;
    size?: 'sm' | 'md';
    fullWidth?: boolean;
    testId?: string;
    disabled?: boolean;
    onchange?: (value: string) => void;
  }

  let {
    value = $bindable(''),
    options,
    ariaLabel,
    placeholder = '選択してください',
    id,
    size = 'md',
    fullWidth = true,
    testId,
    disabled = false,
    onchange,
  }: Props = $props();

  let open = $state(false);
  let activeIndex = $state(0);
  let rootEl = $state<HTMLDivElement | null>(null);
  let triggerEl = $state<HTMLButtonElement | null>(null);
  let menuEl = $state<HTMLDivElement | null>(null);
  let menuStyle = $state('');
  const listboxId = `ds-list-${Math.random().toString(36).slice(2, 9)}`;

  let selectedOption = $derived(options.find((o) => o.value === value) ?? null);

  function updateMenuPosition() {
    if (!triggerEl || typeof window === 'undefined') return;
    const rect = triggerEl.getBoundingClientRect();
    const minW = size === 'sm' ? 140 : 180;
    const width = Math.max(rect.width, minW);
    const maxLeft = Math.max(8, window.innerWidth - width - 8);
    const left = Math.max(8, Math.min(rect.left, maxLeft));
    const spaceBelow = window.innerHeight - rect.bottom - 8;
    const spaceAbove = rect.top - 8;
    const flipUp = spaceBelow < 180 && spaceAbove > spaceBelow;
    const maxH = Math.max(120, Math.min(260, (flipUp ? spaceAbove : spaceBelow) - 4));
    if (flipUp) {
      const bottom = Math.max(8, window.innerHeight - rect.top + 4);
      menuStyle = `position:fixed;left:${Math.round(left)}px;bottom:${Math.round(bottom)}px;top:auto;right:auto;width:${Math.round(width)}px;max-height:${Math.round(maxH)}px;z-index:1200;`;
    } else {
      const top = Math.max(8, rect.bottom + 4);
      menuStyle = `position:fixed;left:${Math.round(left)}px;top:${Math.round(top)}px;bottom:auto;right:auto;width:${Math.round(width)}px;max-height:${Math.round(maxH)}px;z-index:1200;`;
    }
  }

  function openMenu() {
    if (disabled) return;
    updateMenuPosition();
    open = true;
    const idx = options.findIndex((o) => o.value === value);
    activeIndex = idx >= 0 ? idx : 0;
  }

  function closeMenu(refocusTrigger = false) {
    open = false;
    if (refocusTrigger) {
      triggerEl?.focus();
    }
  }

  function selectOption(opt: SelectOption) {
    const changed = value !== opt.value;
    value = opt.value;
    closeMenu(true);
    if (changed) {
      onchange?.(opt.value);
    }
  }

  function onTriggerKeyDown(e: KeyboardEvent) {
    if (disabled) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!open) {
        openMenu();
      } else if (options.length > 0) {
        const delta = e.key === 'ArrowDown' ? 1 : -1;
        activeIndex = (activeIndex + delta + options.length) % options.length;
      }
      return;
    }
    if (e.key === 'Home' && open) {
      e.preventDefault();
      activeIndex = 0;
      return;
    }
    if (e.key === 'End' && open) {
      e.preventDefault();
      activeIndex = Math.max(0, options.length - 1);
      return;
    }
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      if (!open) {
        openMenu();
      } else if (options[activeIndex]) {
        selectOption(options[activeIndex]);
      }
      return;
    }
    if (e.key === 'Escape' && open) {
      e.preventDefault();
      e.stopPropagation();
      closeMenu(true);
    }
  }

  function onDocPointerDown(e: PointerEvent) {
    const target = e.target as Node | null;
    if (open && target && !rootEl?.contains(target) && !menuEl?.contains(target)) {
      closeMenu(false);
    }
  }

  function handleCaptureKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      e.stopImmediatePropagation();
      closeMenu(true);
    }
  }

  $effect(() => {
    if (!open || typeof window === 'undefined') return;
    updateMenuPosition();
    const handleScrollOrResize = (e: Event) => {
      if (e.type === 'scroll' && menuEl && e.target instanceof Node && menuEl.contains(e.target)) {
        return;
      }
      updateMenuPosition();
    };
    window.addEventListener('keydown', handleCaptureKeyDown, true);
    window.addEventListener('resize', handleScrollOrResize);
    window.addEventListener('scroll', handleScrollOrResize, true);
    return () => {
      window.removeEventListener('keydown', handleCaptureKeyDown, true);
      window.removeEventListener('resize', handleScrollOrResize);
      window.removeEventListener('scroll', handleScrollOrResize, true);
    };
  });

  onMount(() => {
    document.addEventListener('pointerdown', onDocPointerDown);
    return () => {
      document.removeEventListener('pointerdown', onDocPointerDown);
    };
  });
</script>

<div class="ds-root {fullWidth ? '' : 'auto-width'}" bind:this={rootEl}>
  <button
    bind:this={triggerEl}
    {id}
    type="button"
    class="ds-trigger size-{size} {open ? 'open' : ''}"
    role="combobox"
    aria-haspopup="listbox"
    aria-expanded={open}
    aria-controls={listboxId}
    aria-label={ariaLabel}
    data-testid={testId}
    {disabled}
    onclick={(e) => {
      e.stopPropagation();
      if (open) {
        closeMenu(false);
      } else {
        openMenu();
      }
    }}
    onkeydown={onTriggerKeyDown}
  >
    <span class="ds-label">{selectedOption ? selectedOption.label : placeholder}</span>
    <Icon name="chevron-down" size={13} class="ds-chev" />
  </button>

  {#if open}
    <div
      bind:this={menuEl}
      id={listboxId}
      class="ds-menu size-{size}"
      style={menuStyle}
      role="listbox"
      aria-label={ariaLabel}
    >
      {#each options as opt, idx (opt.value)}
        <button
          type="button"
          role="option"
          aria-selected={opt.value === value}
          class="ds-opt {opt.value === value ? 'selected' : ''} {idx === activeIndex ? 'active' : ''}"
          onmouseenter={() => (activeIndex = idx)}
          onclick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            selectOption(opt);
          }}
        >
          <span class="ds-opt-text">{opt.label}</span>
          {#if opt.value === value}
            <Icon name="check-circle" size={12} class="ds-check" />
          {/if}
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .ds-root {
    position: relative;
    width: 100%;
    min-width: 0;
  }
  .ds-root.auto-width {
    width: auto;
    display: inline-block;
  }
  .ds-trigger {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    background-color: var(--bg);
    color: var(--text);
    border: 1px solid var(--border-control, var(--border-strong));
    border-radius: var(--r-sm);
    padding: 8px 10px 8px 12px;
    font-family: inherit;
    font-size: var(--text-sm);
    line-height: 1.45;
    cursor: pointer;
    text-align: left;
    transition:
      border-color 140ms var(--ease-out),
      background-color 140ms var(--ease-out);
  }
  .ds-trigger.size-sm {
    padding: 4px 8px 4px 10px;
    font-size: var(--text-xs);
    line-height: 1.35;
  }
  .ds-trigger:hover:not(:disabled) {
    border-color: rgba(238, 240, 245, 0.5);
  }
  .ds-trigger:focus,
  .ds-trigger.open {
    outline: none;
    border-color: var(--blue);
    box-shadow: 0 0 0 2px rgba(88, 166, 255, 0.16);
  }
  .ds-trigger:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .ds-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  :global(.ds-chev) {
    flex-shrink: 0;
    color: var(--muted);
  }
  .ds-menu {
    position: fixed;
    min-width: 180px;
    max-height: 260px;
    overflow-y: auto;
    background: var(--bg-elev);
    border: 1px solid var(--border-control, var(--border-strong));
    border-radius: var(--r-sm);
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.55);
    padding: 4px;
    z-index: 1200;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .ds-menu.size-sm {
    min-width: 140px;
  }
  .ds-opt {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 7px 10px;
    border: none;
    border-radius: 5px;
    background: transparent;
    color: var(--text);
    font-family: inherit;
    font-size: var(--text-sm);
    text-align: left;
    cursor: pointer;
  }
  .ds-opt.active,
  .ds-opt:hover {
    background: rgba(88, 166, 255, 0.14);
  }
  .ds-opt.selected {
    color: var(--blue);
    font-weight: 600;
  }
  .ds-opt-text {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  :global(.ds-check) {
    flex-shrink: 0;
    color: var(--blue);
  }
</style>
