// @relation(SPEC-011)
export type ToastTone = 'info' | 'success' | 'error';

export type NotifyFn = (msg: string, tone?: ToastTone) => void;

/**
 * Resolves the explicit toast tone without guessing from message text.
 */
export function resolveToastTone(tone?: ToastTone): ToastTone {
  return tone ?? 'info';
}
