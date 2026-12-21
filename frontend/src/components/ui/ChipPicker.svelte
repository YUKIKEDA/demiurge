<script lang="ts">
  // @relation(SPEC-021)
  import DarkSelect from '../DarkSelect.svelte';
  import Icon from '../Icon.svelte';

  interface Props {
    selected: string[];
    options: string[];
    variant?: 'label' | 'user' | 'default';
    prefix?: string;
    selectId?: string;
    selectPlaceholder?: string;
    customPlaceholder?: string;
    customAriaLabel?: string;
    removeAriaLabel?: (item: string) => string;
    testId?: string;
    onAdd: (value: string) => void;
    onRemove: (value: string) => void;
  }

  let {
    selected,
    options,
    variant = 'default',
    prefix = '',
    selectId,
    selectPlaceholder = '+ 選択してください',
    customPlaceholder = '新規項目を入力',
    customAriaLabel = '新規項目',
    removeAriaLabel = (item: string) => `${item} を削除`,
    testId,
    onAdd,
    onRemove,
  }: Props = $props();

  let selectValue = $state('');
  let customInput = $state('');
  let showCustom = $state(false);

  function handleSelectChange(next: string) {
    if (!next.trim()) return;
    onAdd(next.trim());
    selectValue = '';
  }

  function handleAddCustom() {
    const val = customInput.trim();
    if (!val) return;
    onAdd(val);
    customInput = '';
  }
</script>

<div class="ui-chip-picker" data-testid={testId}>
  {#if selected.length > 0}
    <div class="ui-chip-list">
      {#each selected as item (item)}
        <span class="ui-picker-chip variant-{variant}">
          <span>{prefix}{item}</span>
          <button
            type="button"
            class="ui-chip-remove"
            aria-label={removeAriaLabel(item)}
            onclick={() => onRemove(item)}
          >
            <Icon name="x" size={11} />
          </button>
        </span>
      {/each}
    </div>
  {/if}
  <div class="ui-picker-row">
    <div style="flex:1;min-width:0;">
      <DarkSelect
        id={selectId}
        size="sm"
        bind:value={selectValue}
        ariaLabel={customAriaLabel}
        placeholder={selectPlaceholder}
        onchange={handleSelectChange}
        options={[
          { value: '', label: selectPlaceholder },
          ...options.map((opt) => ({ value: opt, label: `${prefix}${opt}` })),
        ]}
      />
    </div>
    <button
      type="button"
      class="btn ghost small"
      aria-expanded={showCustom}
      onclick={() => (showCustom = !showCustom)}
    >
      {showCustom ? '閉じる' : '+ 手動'}
    </button>
  </div>
  {#if showCustom}
    <div class="ui-picker-custom-row">
      <input
        type="text"
        bind:value={customInput}
        placeholder={customPlaceholder}
        aria-label={customAriaLabel}
        onkeydown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            handleAddCustom();
          }
        }}
      />
      <button type="button" class="btn secondary small" onclick={handleAddCustom} disabled={!customInput.trim()}>
        追加
      </button>
    </div>
  {/if}
</div>

<style>
  .ui-chip-picker {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .ui-chip-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .ui-picker-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    max-width: 100%;
    padding: 3px 6px 3px 8px;
    border-radius: 6px;
    font-size: var(--text-xs);
    line-height: 1.3;
    border: 1px solid var(--border-strong);
    background: var(--panel-2);
    color: var(--text);
  }
  .ui-picker-chip.variant-label {
    border-color: rgba(88, 166, 255, 0.35);
    background: rgba(88, 166, 255, 0.1);
    color: #93c5fd;
  }
  .ui-picker-chip.variant-user {
    border-color: rgba(63, 185, 80, 0.35);
    background: rgba(63, 185, 80, 0.1);
    color: #7ee787;
  }
  .ui-chip-remove {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: transparent;
    border: none;
    color: var(--muted);
    padding: 2px;
    border-radius: 4px;
    cursor: pointer;
  }
  .ui-chip-remove:hover {
    color: var(--text);
    background: rgba(255, 255, 255, 0.12);
  }
  .ui-picker-row {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .ui-picker-custom-row {
    display: flex;
    gap: 6px;
    align-items: center;
  }
  .ui-picker-custom-row input {
    flex: 1;
    min-width: 0;
    padding: 5px 8px;
    font-size: var(--text-xs);
  }
</style>
