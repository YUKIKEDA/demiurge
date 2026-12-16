// @relation(SPEC-011)
import { describe, expect, it } from 'vitest';
import { resolveToastTone, type ToastTone } from './toast';

describe('toast tone resolution (explicit, no regex guessing)', () => {
  it('defaults to info when tone is omitted', () => {
    expect(resolveToastTone()).toBe('info');
    expect(resolveToastTone(undefined)).toBe('info');
  });

  it('preserves explicit success, error, and info tones regardless of message text', () => {
    const cases: { msg: string; tone: ToastTone }[] = [
      { msg: 'エラー処理の仕様を作成しました', tone: 'success' },
      { msg: '無効状態のフィルタを保存しました', tone: 'success' },
      { msg: '更新に失敗しました', tone: 'error' },
      { msg: 'タイトルを入力してください', tone: 'info' },
    ];
    for (const c of cases) {
      expect(resolveToastTone(c.tone)).toBe(c.tone);
    }
  });
});
