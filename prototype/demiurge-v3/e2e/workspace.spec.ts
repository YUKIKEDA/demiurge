import { test, expect } from '@playwright/test';

test('G1 の展開、選択、再収納でゴールと集約行を同じ高さに戻す', async ({ page }) => {
  await page.goto('/?page=product_map');
  const goal = page.locator('[data-key=G1]');
  await goal.click();
  await page.locator('[data-key=N01]').click();
  await page.getByLabel('G1 を折りたたむ').click();
  await expect(goal).toBeInViewport({ ratio: 0.99 });
  const g = await goal.boundingBox(),
    need = await page.getByLabel('G1 の要望を展開').boundingBox();
  expect(Math.abs(g!.y + g!.height / 2 - need!.y - need!.height / 2)).toBeLessThan(2);
  await page.reload();
  await expect(goal).toBeInViewport({ ratio: 0.99 });
});
test('比較相手を選び左右を交換し、右のタブだけ閉じる', async ({ page }) => {
  await page.setViewportSize({ width: 1750, height: 940 });
  await page.goto('/?page=product_map');
  await page.locator('.demi-page-link').filter({ hasText: '現在の状況' }).click();
  await page.getByRole('button', { name: '左右に並べる' }).click();
  await page.getByRole('menuitem', { name: 'プロダクト概要' }).click();
  const panes = page.locator('.demi-split-secondary');
  await expect(panes.nth(0)).toContainText('成果未評価');
  await expect(panes.nth(1)).toContainText('プロダクトの存在目的');
  await page.getByText('左右を入れ替え').click();
  await expect(panes.nth(0)).toContainText('プロダクトの存在目的');
  await expect(panes.nth(1)).toContainText('成果未評価');
  await page.locator('.paired .tab-close').click();
  await expect(panes).toHaveCount(0);
  await expect(page.locator('.demi-main-canvas')).toContainText('プロダクトの存在目的');
});
test('サイドパネルを閉じても設定を利用でき、お気に入りは収納状態を保持', async ({ page }) => {
  await page.goto('/?page=product_map');
  await page.locator('.fav-toggle').click();
  await page.reload();
  await expect(page.locator('.demi-fav-list')).toHaveCount(0);
  await page.getByLabel('左ナビゲーション開閉').click();
  await page.getByRole('button', { name: '設定', exact: true }).click();
  await page.getByRole('menuitem', { name: 'AIプロバイダー設定' }).click();
  await expect(page).toHaveURL(/ai_provider_settings/);
});
test('構成図で接続を選び矢印と関係の内訳を確認する', async ({ page }) => {
  await page.goto('/?page=system_architecture');
  await expect(page.locator('.arch-lines path[marker-end]')).toHaveCount(11);
  await page.locator('.arch-node').filter({ hasText: 'CLI-MCP' }).click();
  await expect(page.locator('.relations>div')).toHaveCount(2);
  await expect(page.locator('.relations')).toContainText('CLI-MCP → TRACE');
});
