// @relation(SPEC-012)
// @relation(SPEC-020)

export const UNSAVED_CHANGES_CONFIRM_MSG = '未保存の変更があります。破棄して移動しますか？';

export interface EditableItemFields {
  title: string;
  body_md: string;
  status: string;
  component: string;
}

export function isItemEditDirty(
  editMode: boolean,
  original: EditableItemFields | null | undefined,
  draft: EditableItemFields,
): boolean {
  if (!editMode || !original) {
    return false;
  }
  return (
    draft.title !== original.title ||
    draft.body_md !== original.body_md ||
    draft.status !== original.status ||
    draft.component !== original.component
  );
}

export function confirmDiscardIfDirty(
  dirty: boolean,
  confirmFn: (message: string) => boolean = (msg) => window.confirm(msg),
): boolean {
  if (!dirty) {
    return true;
  }
  return confirmFn(UNSAVED_CHANGES_CONFIRM_MSG);
}

export function handleBeforeUnloadGuard(
  dirty: boolean,
  event: Pick<BeforeUnloadEvent, 'preventDefault' | 'returnValue'>,
): boolean {
  if (!dirty) {
    return false;
  }
  event.preventDefault();
  event.returnValue = '';
  return true;
}
