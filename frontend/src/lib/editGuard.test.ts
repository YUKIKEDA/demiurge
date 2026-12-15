// @relation(SPEC-012)
// @relation(SPEC-020)
import { describe, expect, it, vi } from 'vitest';
import {
  UNSAVED_CHANGES_CONFIRM_MSG,
  confirmDiscardIfDirty,
  handleBeforeUnloadGuard,
  isItemEditDirty,
  type EditableItemFields,
} from './editGuard';

const baseItem: EditableItemFields = {
  title: '元のタイトル',
  body_md: '## 受け入れ条件\n- AC-1',
  status: 'approved',
  component: 'core',
};

describe('editGuard', () => {
  it('detects dirty state only when editMode is active and fields differ', () => {
    expect(isItemEditDirty(false, baseItem, { ...baseItem, title: '変更後' })).toBe(false);
    expect(isItemEditDirty(true, null, baseItem)).toBe(false);
    expect(isItemEditDirty(true, baseItem, { ...baseItem })).toBe(false);

    expect(isItemEditDirty(true, baseItem, { ...baseItem, title: '変更後' })).toBe(true);
    expect(isItemEditDirty(true, baseItem, { ...baseItem, body_md: '変更本文' })).toBe(true);
    expect(isItemEditDirty(true, baseItem, { ...baseItem, status: 'draft' })).toBe(true);
    expect(isItemEditDirty(true, baseItem, { ...baseItem, component: 'ai' })).toBe(true);
  });

  it('skips confirmation when not dirty and delegates to confirmFn when dirty', () => {
    const confirmFn = vi.fn(() => false);
    expect(confirmDiscardIfDirty(false, confirmFn)).toBe(true);
    expect(confirmFn).not.toHaveBeenCalled();

    expect(confirmDiscardIfDirty(true, confirmFn)).toBe(false);
    expect(confirmFn).toHaveBeenCalledWith(UNSAVED_CHANGES_CONFIRM_MSG);

    const acceptFn = vi.fn(() => true);
    expect(confirmDiscardIfDirty(true, acceptFn)).toBe(true);
  });

  it('activates beforeunload guard only when dirty', () => {
    const cleanEvt = { preventDefault: vi.fn(), returnValue: undefined as unknown as string };
    expect(handleBeforeUnloadGuard(false, cleanEvt)).toBe(false);
    expect(cleanEvt.preventDefault).not.toHaveBeenCalled();

    const dirtyEvt = { preventDefault: vi.fn(), returnValue: undefined as unknown as string };
    expect(handleBeforeUnloadGuard(true, dirtyEvt)).toBe(true);
    expect(dirtyEvt.preventDefault).toHaveBeenCalledTimes(1);
    expect(dirtyEvt.returnValue).toBe('');
  });
});
