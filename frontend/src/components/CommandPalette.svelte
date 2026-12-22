<script lang="ts">
  // @relation(SPEC-001)
  // @relation(SPEC-018)
  // @relation(SPEC-020)
  import { onMount } from 'svelte';
  import { apiFetch, type Item } from '../lib/api';
  import {
    filterPaletteCommands,
    stepActiveIndex,
    type PaletteActionId,
    type PaletteCommand,
  } from '../lib/commandPalette';
  import { featureLabel, itemTypeJa } from '../lib/features';
  import { focusTrap } from '../lib/focusTrap';
  import { GLOSSARY, type NavTabId } from '../lib/glossary';
  import Icon, { type IconName } from './Icon.svelte';

  interface Props {
    onClose: () => void;
    onSelectItem: (key: string) => void;
    onSelectTab: (tab: NavTabId) => void;
    onRunAction: (action: PaletteActionId) => void;
  }

  let { onClose, onSelectItem, onSelectTab, onRunAction }: Props = $props();

  let query = $state('');
  let searchItems = $state<Item[]>([]);
  let searching = $state(false);
  let activeIndex = $state(0);
  let inputEl = $state<HTMLInputElement | null>(null);
  let searchTimer: number | undefined;
  let searchSeq = 0;

  const staticCommands: PaletteCommand[] = [
    {
      id: 'tab-strategy',
      group: 'tabs',
      title: GLOSSARY.navStrategy.label,
      subtitle: 'プロダクト方針・戦略テーマ KPI 進捗・戦略ギャップ診断',
      badge: 'タブ',
      icon: 'target',
      keywords: 'strategy 方針 戦略 KPI charter product.md',
      tabId: 'strategy',
    },
    {
      id: 'tab-discovery',
      group: 'tabs',
      title: GLOSSARY.navDiscovery.label,
      subtitle: '顧客の声・市場シグナル・価値診断・提案キュー',
      badge: 'タブ',
      icon: 'compass',
      keywords: 'discovery 市場 顧客分析 インサイト ウォッチ 価値診断 提案キュー',
      tabId: 'discovery',
    },
    {
      id: 'tab-assurance',
      group: 'tabs',
      title: GLOSSARY.navAssurance.label,
      subtitle: '6層品質保証グラフ・リストを俯瞰',
      badge: 'タブ',
      icon: 'shield-check',
      keywords: 'assurance 品質保証 グラフ',
      tabId: 'assurance',
    },
    {
      id: 'tab-specs',
      group: 'tabs',
      title: GLOSSARY.navSpecs.label,
      subtitle: 'STORY / REQ / SPEC / ADR の閲覧・編集・依存管理',
      badge: 'タブ',
      icon: 'file-code',
      keywords: 'specs 仕様一覧 要件 adr',
      tabId: 'specs',
    },
    {
      id: 'tab-matrix',
      group: 'tabs',
      title: GLOSSARY.navMatrix.label,
      subtitle: '要件・仕様・PR・3段階検証の対応一覧表',
      badge: 'タブ',
      icon: 'git-branch',
      keywords: 'matrix 関連マトリクス pr',
      tabId: 'matrix',
    },
    {
      id: 'tab-tasks',
      group: 'tabs',
      title: GLOSSARY.navTasks.label,
      subtitle: 'GitHub Issues・ボード・リリース計画・開発フロー分析',
      badge: 'タブ',
      icon: 'check-square',
      keywords: 'tasks releases タスク リリース issue milestone flow ボトルネック',
      tabId: 'tasks',
    },
    {
      id: 'tab-intake',
      group: 'tabs',
      title: GLOSSARY.navIntake.label,
      subtitle: 'AI対話ウィザードまたは手動入力で仕様を新規作成',
      badge: 'タブ',
      icon: 'sparkles',
      keywords: 'intake 仕様作成 grill 対話',
      tabId: 'intake',
    },
    {
      id: 'tab-stats',
      group: 'tabs',
      title: GLOSSARY.navStats.label,
      subtitle: '機能領域別の仕様カバレッジと整合性比率',
      badge: 'タブ',
      icon: 'bar-chart',
      keywords: 'stats 統計 機能領域 カバレッジ',
      tabId: 'stats',
    },
    {
      id: 'act-create-spec',
      group: 'actions',
      title: '新規仕様を作成',
      subtitle: '仕様作成（AI 対話・手動作成）画面へ移動します',
      badge: '操作',
      icon: 'plus',
      keywords: 'new create spec 新規 仕様 作成',
      actionId: 'create-spec',
    },
    {
      id: 'act-open-settings',
      group: 'actions',
      title: '設定・連携モーダルを開く',
      subtitle: 'GitHub 連携・AI プロバイダ・管理者認証を設定します',
      badge: '操作',
      icon: 'sliders',
      keywords: 'settings config github copilot admin 設定 連携',
      actionId: 'open-settings',
    },
    {
      id: 'act-live-verify',
      group: 'actions',
      title: 'ライブテスト検証を再実行',
      subtitle: '自動テスト実測と構造検証を再実行します',
      badge: '操作',
      icon: 'refresh',
      keywords: 'verify test live 検証 テスト 再実行',
      actionId: 'run-live-verify',
    },
    {
      id: 'act-toggle-ai',
      group: 'actions',
      title: `${GLOSSARY.aiChat.label} を開閉`,
      subtitle: '画面右側の AI チャットパネルを開閉します (Ctrl+Shift+L)',
      badge: 'Ctrl+Shift+L',
      icon: 'sparkles',
      keywords: 'ai chat assistant チャット アシスタント',
      actionId: 'toggle-ai-chat',
    },
  ];

  function itemIcon(itemType: string): IconName {
    switch (itemType) {
      case 'story':
        return 'users';
      case 'req':
        return 'target';
      case 'spec':
        return 'file-code';
      case 'adr':
        return 'scale';
      default:
        return 'check-square';
    }
  }

  let itemCommands = $derived<PaletteCommand[]>(
    searchItems.map((it) => ({
      id: `item-${it.key}`,
      group: 'items',
      title: it.title,
      subtitle: `${itemTypeJa(it.item_type)} · ${featureLabel(it.component)}`,
      badge: it.key,
      icon: itemIcon(it.item_type),
      keywords: `${it.key} ${it.title} ${it.component}`,
      itemKey: it.key,
    })),
  );

  let filteredStatic = $derived(filterPaletteCommands(staticCommands, query));
  let allEntries = $derived<PaletteCommand[]>([...itemCommands, ...filteredStatic]);

  $effect(() => {
    const q = query.trim();
    clearTimeout(searchTimer);
    if (!q) {
      searchSeq++;
      searchItems = [];
      searching = false;
      activeIndex = 0;
      return;
    }
    const seq = ++searchSeq;
    searching = true;
    searchTimer = window.setTimeout(async () => {
      try {
        const res = await apiFetch<Item[]>(`/api/items/search?q=${encodeURIComponent(q)}`);
        if (seq === searchSeq) {
          searchItems = res || [];
          activeIndex = 0;
        }
      } catch {
        if (seq === searchSeq) {
          searchItems = [];
        }
      } finally {
        if (seq === searchSeq) {
          searching = false;
        }
      }
    }, 140);
  });

  $effect(() => {
    if (activeIndex >= allEntries.length) {
      activeIndex = 0;
    }
  });

  onMount(() => {
    inputEl?.focus();
    return () => {
      clearTimeout(searchTimer);
    };
  });

  function executeEntry(entry: PaletteCommand) {
    onClose();
    if (entry.itemKey) {
      onSelectItem(entry.itemKey);
    } else if (entry.tabId) {
      onSelectTab(entry.tabId);
    } else if (entry.actionId) {
      onRunAction(entry.actionId);
    }
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      activeIndex = stepActiveIndex(activeIndex, 1, allEntries.length);
      return;
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      activeIndex = stepActiveIndex(activeIndex, -1, allEntries.length);
      return;
    }
    if (e.key === 'Tab') {
      e.preventDefault();
      activeIndex = stepActiveIndex(activeIndex, e.shiftKey ? -1 : 1, allEntries.length);
      return;
    }
    if (e.key === 'Enter') {
      e.preventDefault();
      const target = allEntries[activeIndex];
      if (target) {
        executeEntry(target);
      }
    }
  }
</script>

<div
  class="cp-backdrop"
  role="presentation"
  onclick={(e) => {
    if (e.target === e.currentTarget) onClose();
  }}
  onkeydown={onKeyDown}
>
  <div
    class="cp-dialog"
    role="dialog"
    aria-modal="true"
    aria-label="コマンドパレット"
    data-testid="command-palette"
    tabindex="-1"
    use:focusTrap={{ onEscape: onClose, initialFocus: '.cp-input' }}
  >
    <div class="cp-input-row">
      <Icon name="search" size={16} class="ico-muted" />
      <input
        bind:this={inputEl}
        bind:value={query}
        type="text"
        class="cp-input"
        data-testid="command-palette-input"
        placeholder="仕様・要件・ADR を検索、またはタブ・操作を入力… (例: 検索 / タスク / 設定)"
        aria-label="コマンドパレット検索"
      />
      {#if searching}
        <span class="cp-status muted">検索中…</span>
      {/if}
      <kbd class="kbd-hint">Esc</kbd>
    </div>

    <div class="cp-list" role="listbox" aria-label="検索結果とコマンド">
      {#if allEntries.length === 0}
        <div class="cp-empty muted">一致する仕様やコマンドが見つかりませんでした。</div>
      {:else}
        {#each allEntries as entry, idx (entry.id)}
          {@const prevGroup = idx > 0 ? allEntries[idx - 1].group : null}
          {#if entry.group !== prevGroup}
            <div class="cp-group-label">
              {entry.group === 'items' ? '検索結果 (STORY / REQ / SPEC / ADR)' : entry.group === 'tabs' ? '画面タブ移動' : 'クイックアクション'}
            </div>
          {/if}
          <button
            type="button"
            role="option"
            aria-selected={idx === activeIndex}
            class="cp-row {idx === activeIndex ? 'active' : ''}"
            data-testid="cp-option-{entry.id}"
            onmouseenter={() => (activeIndex = idx)}
            onclick={() => executeEntry(entry)}
          >
            <Icon name={entry.icon} size={15} class="ico-muted" />
            <div class="cp-row-text">
              <div class="cp-row-title">
                {#if entry.badge}
                  <span class="cp-badge">{entry.badge}</span>
                {/if}
                <span>{entry.title}</span>
              </div>
              <div class="cp-row-sub">{entry.subtitle}</div>
            </div>
            {#if idx === activeIndex}
              <kbd class="kbd-hint">Enter</kbd>
            {/if}
          </button>
        {/each}
      {/if}
    </div>

    <div class="cp-footer">
      <span><kbd class="kbd-hint">↑↓</kbd> / <kbd class="kbd-hint">Tab</kbd> 選択</span>
      <span><kbd class="kbd-hint">Enter</kbd> 実行</span>
      <span><kbd class="kbd-hint">Esc</kbd> 閉じる</span>
    </div>
  </div>
</div>

<style>
  .cp-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(6, 9, 15, 0.72);
    backdrop-filter: blur(2px);
    display: flex;
    align-items: flex-start;
    justify-content: center;
    padding-top: 10vh;
    z-index: 1200;
  }
  .cp-dialog {
    width: min(640px, 92vw);
    max-height: 72vh;
    display: flex;
    flex-direction: column;
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: 0 20px 56px rgba(0, 0, 0, 0.55);
    overflow: hidden;
  }
  .cp-input-row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 14px;
    border-bottom: 1px solid var(--border);
    background: var(--bg);
  }
  .cp-input {
    flex: 1;
    border: none;
    background: transparent;
    color: var(--text);
    font-size: var(--text-base);
    outline: none;
    padding: 0;
  }
  .cp-status {
    font-size: var(--text-xs);
  }
  .cp-list {
    overflow-y: auto;
    padding: 6px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .cp-group-label {
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.01em;
    color: var(--muted);
    padding: 8px 10px 4px;
  }
  .cp-row {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border: 1px solid transparent;
    border-radius: 6px;
    background: transparent;
    color: var(--text);
    text-align: left;
    cursor: pointer;
  }
  .cp-row.active,
  .cp-row:hover {
    background: rgba(88, 166, 255, 0.12);
    border-color: rgba(88, 166, 255, 0.35);
  }
  .cp-row-text {
    flex: 1;
    min-width: 0;
  }
  .cp-row-title {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .cp-row-sub {
    font-size: var(--text-xs);
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 2px;
  }
  .cp-badge {
    font-family: var(--sans);
    font-size: var(--text-xs);
    font-weight: 700;
    padding: 1px 6px;
    border-radius: 4px;
    background: rgba(88, 166, 255, 0.14);
    color: var(--info, #58a6ff);
    flex-shrink: 0;
    font-variant-numeric: tabular-nums;
  }
  .cp-empty {
    padding: 24px 12px;
    text-align: center;
    font-size: var(--text-sm);
  }
  .cp-footer {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 8px 14px;
    border-top: 1px solid var(--border);
    background: var(--bg);
    font-size: var(--text-xs);
    color: var(--muted);
  }
</style>
