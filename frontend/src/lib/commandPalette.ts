// @relation(SPEC-001)
// @relation(SPEC-018)
// @relation(SPEC-020)
import type { NavTabId } from './glossary';
import type { IconName } from '../components/Icon.svelte';

export type PaletteGroup = 'items' | 'tabs' | 'actions';

export type PaletteActionId =
  | 'create-spec'
  | 'open-settings'
  | 'run-live-verify'
  | 'toggle-ai-chat';

export interface PaletteCommand {
  id: string;
  group: PaletteGroup;
  title: string;
  subtitle: string;
  badge?: string;
  icon: IconName;
  keywords: string;
  itemKey?: string;
  tabId?: NavTabId;
  actionId?: PaletteActionId;
}

export interface ShortcutKeyLike {
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
  key: string;
}

/**
 * Ctrl/Cmd + K (without Shift/Alt) toggles the global Command Palette.
 */
export function isCommandPaletteShortcut(e: ShortcutKeyLike): boolean {
  return (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k';
}

/**
 * Ctrl/Cmd + Shift + L (without Alt) toggles the AI Chat Panel.
 */
export function isAiChatShortcut(e: ShortcutKeyLike): boolean {
  return (e.ctrlKey || e.metaKey) && e.shiftKey && !e.altKey && e.key.toLowerCase() === 'l';
}

/**
 * Filters static tab/action commands by case-insensitive substring matching.
 */
export function filterPaletteCommands(commands: PaletteCommand[], query: string): PaletteCommand[] {
  const q = query.trim().toLowerCase();
  if (!q) return commands;
  return commands.filter((cmd) => {
    const haystack =
      `${cmd.title} ${cmd.subtitle} ${cmd.badge ?? ''} ${cmd.keywords}`.toLowerCase();
    return haystack.includes(q);
  });
}

/**
 * Steps active index circularly for ArrowDown/ArrowUp/Tab navigation.
 */
export function stepActiveIndex(current: number, delta: number, total: number): number {
  if (total <= 0) return 0;
  return (((current + delta) % total) + total) % total;
}
