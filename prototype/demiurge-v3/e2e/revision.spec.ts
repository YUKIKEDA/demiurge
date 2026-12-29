import { test, expect } from '@playwright/test';
test('選択で詳細を開き、AI相談と詳細を独立して操作する', async ({ page }) => {
  await page.setViewportSize({ width: 1820, height: 960 });
  await page.goto('/?page=product_map');
  await page.locator('[data-key=G1]').click();
  await page.locator('[data-key="SP-01a"]').click();
  const detail = page.locator('.demi-right-pane');
  await expect(detail).toBeVisible();
  const ai = page.locator('.ai-panel');
  const open = page.getByRole('button', { name: 'AI相談', exact: true });
  await open.click();
  await expect(ai).toContainText('SP-01a');
  await ai.getByText('存在理由を調査').click();
  await expect(ai.getByRole('log')).toContainText('正本コンテキスト照合');
  await ai.getByText('不足・乖離を点検').click();
  await expect(detail).toBeVisible();
  await expect(ai).toBeVisible();
  await open.click();
  await expect(detail).toBeVisible();
  await open.click();
  await expect(ai.getByRole('log')).toContainText('正本コンテキスト照合');
  await page.mouse.move(1, 1);
  await page.waitForTimeout(550);
  await page.screenshot({ path: 'evidence/ai-side.png' });
  await page.getByText('状態・保存', { exact: true }).click();
  await expect(page.locator('.demi-statusbar')).toContainText('仕様適合');
});
test('一覧の判定表示とクリック選択', async ({ page }) => {
  await page.goto('/?page=specifications_list&mode=grid');
  const row = page.locator('.ag-row[row-index="0"]:has([col-id=title])').first();
  await expect(row.locator('.state-chip')).toHaveCount(3);
  await row.locator('[col-id=title]').click();
  await expect(page.locator('.demi-right-pane')).toBeVisible();
  await page.getByText(/SP-01a の詳細/).click();
  await expect(page.locator('.demi-right-pane')).toContainText('SP-01a');
});
test('8工程と手順図を移動し、受入条件と応答が枠内に収まる', async ({ page }) => {
  await page.goto('/?page=journey_eight');
  await expect(page.locator('.trend')).toHaveCount(8);
  await page.locator('.journey-scroll .record-link').first().click();
  await expect(page.locator('.demi-right-pane')).toBeVisible();
  for (const [text, css, file] of [
    ['3. フローチャート', '.flow-path', 'flowchart'],
    ['4. 分岐シーケンス', '.seq', 'sequence'],
  ]) {
    await page.getByText(text, { exact: false }).first().click();
    await expect(page.locator(css + ' button').first()).toBeVisible();
    for (const width of [1440, 1024, 390]) {
      await page.setViewportSize({ width, height: 900 });
      await page.waitForTimeout(220);
      await expect(page.locator(css + ' button span').first()).toBeVisible();
      const issues = await page
        .locator(css + ' button span')
        .evaluateAll((els) =>
          els
            .filter(
              (e) =>
                e.scrollWidth > e.clientWidth + 1 ||
                e.scrollHeight > e.clientHeight + 1 ||
                e.textContent?.endsWith('…'),
            )
            .map((e) => e.textContent),
        );
      expect(issues).toEqual([]);
      if (width === 1440) await page.screenshot({ path: 'evidence/' + file + '.png' });
    }
  }
});
test('ノードを一度押して詳細を開き、閉じた後に同じ仕様を再度開く', async ({ page }) => {
  await page.setViewportSize({ width: 1750, height: 920 });
  await page.goto('/?page=product_map');
  for (const [key, id] of [
    ['G1', 'G1'],
    ['N01', 'N01'],
    ['N01/FR-01', 'FR-01'],
    ['SP-01a', 'SP-01a'],
    ['SP-01a', 'SP-01a'],
  ]) {
    await page.locator('[data-key="' + key + '"]').click();
    await expect(page.locator('.demi-right-pane')).toContainText(id);
    await page.getByLabel('詳細ペインを閉じる').click();
  }
});
test('AI相談と詳細の幅を個別に変更しAI幅を復元する', async ({ page }) => {
  await page.setViewportSize({ width: 1820, height: 960 });
  await page.goto('/?page=product_map');
  await page.locator('[data-key=G1]').click();
  const toggle = page.getByRole('button', { name: 'AI相談', exact: true });
  await toggle.click();
  const grip = page.getByRole('separator', { name: 'AI相談の幅' });
  const ai = page.locator('.ai-panel');
  const drag = async (x: number, y: number) => {
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x - 100, y, { steps: 8 });
    await page.mouse.up();
  };
  const rect = (await grip.boundingBox())!;
  await drag(rect.x + 5, rect.y + 100);
  await expect(ai).toHaveCSS('width', '520px');
  await grip.press('ArrowRight');
  await expect(ai).toHaveCSS('width', '500px');
  const inspector = page.locator('.demi-right-pane');
  const before = (await inspector.boundingBox())!;
  await drag(before.x - 1, before.y + 140);
  await expect.poll(async () => (await inspector.boundingBox())!.width).toBeGreaterThan(before.width + 70);
  await expect(ai).toHaveCSS('width', '500px');
  await page.reload();
  await toggle.click();
  await expect(ai).toHaveCSS('width', '500px');
});
