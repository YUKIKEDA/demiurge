import { expect, test } from '@playwright/test';

test.describe('Demiurge E2E', () => {
  test('seeds sample data, navigates all 4 tabs, and opens verification drawer', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByText('Demiurge').first()).toBeVisible();
    await expect(page.getByText(/API: ok/)).toBeVisible();

    // サンプルデータ投入
    await page.getByRole('button', { name: 'サンプルデータ投入' }).click();
    await expect(page.getByText(/サンプル投入完了/)).toBeVisible();

    // Tab 2: 要件・仕様 & 実装 + DAG表示確認
    await page.getByRole('button', { name: /要件・仕様/ }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await page.getByText('SPEC-001').first().click();
    await expect(page.getByText('DAG 依存グラフ')).toBeVisible();

    // Tab 3: トレーサビリティマトリクス & 検証結果ドロワー
    await page.getByRole('button', { name: /トレーサビリティ/ }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await page.locator('tbody tr').first().click();
    await expect(page.getByText(/整合性検証詳細/)).toBeVisible();
    await page.getByRole('button', { name: '閉じる' }).click();

    // Tab 4: 統計・コンポーネント別ツリーマップ
    await page.getByRole('button', { name: /統計・ツリーマップ/ }).click();
    await expect(page.getByText('コンポーネント別カバレッジ')).toBeVisible();
  });

  test('runs 3-phase AI Grill flow and approves formal keys', async ({ page }) => {
    await page.goto('/');
    await page.locator('textarea').first().fill('設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい');
    await page.getByRole('button', { name: 'AIトリアージ開始' }).click();
    await expect(page.getByText(/AI Grill（ターン 1\/3）/)).toBeVisible();

    await page.getByRole('button', { name: 'ここで打ち切ってドラフト生成' }).click();
    await expect(page.getByText(/EARS仕様ドラフト確認/)).toBeVisible();

    await page.getByRole('button', { name: '承認して正式採番・保存' }).click();
    await expect(page.getByText(/正式採番・保存完了/)).toBeVisible();
  });
});
