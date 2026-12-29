import { test, expect } from '@playwright/test';
test('Webヘッダーからの操作と右詳細の可読性', async ({ page }) => {
  await page.setViewportSize({ width: 1680, height: 1050 });
  await page.goto('/?page=product_map');
  const toggle = page.getByLabel('左ナビゲーション開閉');
  const brand = page.locator('.demi-wordmark img');
  await expect(brand).toBeVisible();
  expect((await toggle.boundingBox())!.y).toBeGreaterThan((await brand.boundingBox())!.y + 32);
  await toggle.click();
  await expect(page.locator('.demi-left-pane')).toHaveCount(0);
  await toggle.click();
  await expect(page.locator('.demi-left-pane')).toBeVisible();
  await page.locator('[data-key=G1]').click();
  await page.locator('[data-key="SP-01b"]').click();
  await expect(page.locator('.demi-right-pane')).toBeVisible();
  await expect(page.locator('#insp-spec-title')).toHaveValue('困りごとを相談する');
  for (const locator of ['#insp-spec-title', '#insp-spec-ac', '#insp-spec-beh', '.demi-field-label'])
    await expect(page.locator(locator).first()).toHaveCSS('font-size', '16px');
  for (const locator of [
    '.demi-right-pane .ant-segmented-item-label',
    '.demi-right-pane td',
    '.demi-context-right .ant-select-content',
  ])
    await expect(page.locator(locator).first()).toHaveCSS('font-size', '15px');
  await page.getByLabel('文字サイズと配置').click();
  await page.getByText(/文字サイズ ・ ゆったり/).click();
  await expect(page.locator('#insp-spec-ac')).toHaveCSS('font-size', '18px');
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.locator('.demi-right-pane').getByPlaceholder('気づいた矛盾や確認事項...').fill('確認');
  await expect(
    page.locator('.demi-right-pane').getByRole('button', { name: '記録', exact: true }),
  ).toBeInViewport();
  await page.getByRole('button', { name: '操作一覧' }).click();
  await page.getByLabel('操作を検索').fill('品質ゲート');
  await page.locator('.action-results button').first().click();
  await expect(page).toHaveURL(/quality_gates/);
});
