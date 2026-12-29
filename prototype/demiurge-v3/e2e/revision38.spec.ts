import { test, expect } from '@playwright/test';
test.use({ viewport: { width: 1550, height: 950 } });
test('起動は概要、マップから観点変更、下部の高さと検索', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('.overview-goals')).toBeVisible();
  await page.getByText('プロダクトマップを開く').click();
  await expect(page.locator('.a-tools')).toBeVisible();
  await page.locator('.demi-view-toolbar .ant-select').first().click();
  await page.locator('.ant-select-item-option').filter({ hasText: '品質・成果' }).click();
  await expect(page.locator('.quality38 tbody tr').first()).toBeVisible();
  expect(await page.locator('.quality38 tbody tr').count()).toBeGreaterThan(14);
  await page.locator('.quality38 input').fill('SP-19c');
  await expect(page.locator('.quality38 tbody tr')).toHaveCount(1);
  await page.getByRole('button', { name: /問題一覧/ }).click();
  const bar = page.getByRole('separator', { name: '下部パネルの高さ' });
  const before = Number(await bar.getAttribute('aria-valuenow'));
  await bar.press('ArrowUp');
  await expect(bar).toHaveAttribute('aria-valuenow', String(before + 24));
  await page.getByLabel('問題を絞り込む').fill('SP-19c');
  await expect(page.locator('.demi-aux-body')).toContainText('SP-19c');
});
test('関連判断を件数と番号で往復し、列が見える', async ({ page }) => {
  await page.goto('/?page=specifications_list');
  for (const [mode, col] of [
    ['件数', 'decisionsCountText'],
    ['番号', 'decisionsInlineText'],
  ]) {
    await page
      .locator('.ant-segmented-item')
      .filter({ hasText: '関連判断の' + mode })
      .click();
    const cell = page.locator('.ag-cell[col-id=' + col + ']').first();
    await expect(cell).toBeInViewport({ ratio: 0.9 });
    await expect(cell).toContainText(mode === '件数' ? '件' : 'Q');
  }
  await page.locator('.ag-header-cell[col-id=decisionsInlineText] .ag-header-cell-filter-button').click();
  await expect(page.locator('.ag-filter')).toContainText('含む');
});
test('手順を移動しても詳細が開かず、ジャーニーの線は8工程を結ぶ', async ({ page }) => {
  await page.goto('/?page=ux_step_player&kind=need&id=N28');
  await page.getByText('次の手順へ進む').click();
  await expect(page.locator('.demi-main-canvas')).toContainText('現在のステップ 2 / 3');
  await expect(page.locator('.demi-right-pane')).toHaveCount(0);
  await page.getByText(/5. ジャーニー8工程/).click();
  await expect(page.locator('.trend path')).toHaveCount(8);
});
test('工程・設計案・判断と制約の表示を区別する', async ({ page }) => {
  await page.goto('/?page=roadmap');
  await expect(page.locator('.road li')).toHaveCount(10);
  await expect(page.locator('.road [aria-current=step]')).toContainText('Phase 1');
  await page.goto('/?page=data_ownership');
  await expect(page.locator('svg[aria-label="仕様版を中心とするデータモデル"] path[marker-end]')).toHaveCount(
    7,
  );
  await page.goto('/?page=constraints_rules');
  await expect(page.locator('.demi-matrix-colbtn')).toHaveCount(28);
  await page.getByRole('button', { name: /^C05.*N14/ }).click();
  await expect(page.locator('.ant-alert')).toContainText('SP-14a');
  await expect(page.locator('.ant-alert')).toContainText('SP-14b');
  await page.goto('/?page=analysis_seven');
  await expect(page.locator('.demi-quality-body .ant-card')).toHaveCount(7);
  await page.getByText('条件別の検証例（CHANGE-001・E01）').click();
  await expect(page).toHaveURL(/condition_verification/);
  await expect(page.locator('.demi-quality-body')).toContainText('30分後に自動解除');
});
