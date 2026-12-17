// @relation(SPEC-001)
// @relation(SPEC-018)
// @relation(SPEC-020)
import { describe, expect, it } from 'vitest';
import {
  filterPaletteCommands,
  isAiChatShortcut,
  isCommandPaletteShortcut,
  stepActiveIndex,
  type PaletteCommand,
} from './commandPalette';

describe('commandPalette helpers', () => {
  it('distinguishes Ctrl/Cmd+K (command palette) from Ctrl/Cmd+Shift+L (AI chat)', () => {
    expect(
      isCommandPaletteShortcut({
        ctrlKey: true,
        metaKey: false,
        shiftKey: false,
        altKey: false,
        key: 'k',
      }),
    ).toBe(true);
    expect(
      isCommandPaletteShortcut({
        ctrlKey: false,
        metaKey: true,
        shiftKey: false,
        altKey: false,
        key: 'K',
      }),
    ).toBe(true);
    expect(
      isCommandPaletteShortcut({
        ctrlKey: true,
        metaKey: false,
        shiftKey: true,
        altKey: false,
        key: 'k',
      }),
    ).toBe(false);

    expect(
      isAiChatShortcut({ ctrlKey: true, metaKey: false, shiftKey: true, altKey: false, key: 'L' }),
    ).toBe(true);
    expect(
      isAiChatShortcut({ ctrlKey: false, metaKey: true, shiftKey: true, altKey: false, key: 'l' }),
    ).toBe(true);
    expect(
      isAiChatShortcut({ ctrlKey: true, metaKey: false, shiftKey: false, altKey: false, key: 'l' }),
    ).toBe(false);
  });

  it('filters commands by Japanese or English keywords', () => {
    const cmds: PaletteCommand[] = [
      {
        id: 'tab-specs',
        group: 'tabs',
        title: '仕様一覧',
        subtitle: '要件・仕様・ADR を検索・編集',
        icon: 'file-code',
        keywords: 'specs 仕様一覧',
        tabId: 'specs',
      },
      {
        id: 'act-settings',
        group: 'actions',
        title: '設定・連携モーダルを開く',
        subtitle: 'GitHub / Copilot SDK / 管理者認証',
        icon: 'sliders',
        keywords: 'settings github copilot 設定',
        actionId: 'open-settings',
      },
    ];
    expect(filterPaletteCommands(cmds, '')).toHaveLength(2);
    expect(filterPaletteCommands(cmds, '仕様')).toHaveLength(1);
    expect(filterPaletteCommands(cmds, 'copilot')).toHaveLength(1);
    expect(filterPaletteCommands(cmds, '存在しない')).toHaveLength(0);
  });

  it('wraps active index cleanly on ArrowDown/ArrowUp/Tab stepping', () => {
    expect(stepActiveIndex(0, 1, 3)).toBe(1);
    expect(stepActiveIndex(2, 1, 3)).toBe(0);
    expect(stepActiveIndex(0, -1, 3)).toBe(2);
    expect(stepActiveIndex(0, 1, 0)).toBe(0);
  });
});
