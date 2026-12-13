import { expect, test } from '@playwright/test';

test.describe('Demiurge Commercial Assurance E2E', () => {
  test('auto-loads Product Charter and End-to-End Assurance chain on startup without debug buttons', async ({
    page,
  }) => {
    await page.goto('/');
    await expect(page.getByText('PRODUCT CHARTER')).toBeVisible();
    await expect(page.getByText('Demiurge').first()).toBeVisible();
    await expect(page.getByText(/API: ok/)).toBeVisible();

    // デバッグ要素がメインナビに存在しないことを確認
    await expect(page.getByRole('button', { name: 'サンプルデータ投入' })).toHaveCount(0);
    await expect(page.getByText('X-Demi-User')).toHaveCount(0);

    // 起動時自動読込された REQ/SPEC と構造化 EARS カードが表示されることを確認
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await expect(page.getByText('EARS PASS').first()).toBeVisible();

    // Specs & EARS タブへ遷移して DAG・EARS カード表示確認
    await page.getByRole('button', { name: 'Specs & EARS' }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await page.getByText('SPEC-001').first().click();
    await expect(page.getByText('DAG 依存グラフ')).toBeVisible();
    await expect(page.getByText('Strict EARS Specification')).toBeVisible();

    // Traceability タブ
    await page.getByRole('button', { name: 'Traceability' }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();

    // Analytics タブ
    await page.getByRole('button', { name: 'Analytics' }).click();
    await expect(page.getByText('コンポーネント別カバレッジ')).toBeVisible();
  });

  test('runs 3-phase AI Grill flow and approves formal keys', async ({ page }) => {
    await page.goto('/');
    await page.getByRole('button', { name: 'Intake & AI Grill' }).click();
    await page.locator('textarea').first().fill('設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい');
    await page.getByRole('button', { name: 'AIトリアージ開始' }).click();
    await expect(page.getByText(/AI Grill（ターン 1\/3）/)).toBeVisible();

    await page.getByRole('button', { name: 'ここで打ち切ってドラフト生成' }).click();
    await expect(page.getByText(/EARS仕様ドラフト確認/)).toBeVisible();

    await page.getByRole('button', { name: '承認して正式採番・保存' }).click();
    await expect(page.getByText(/正式採番・保存完了/)).toBeVisible();
  });
});
