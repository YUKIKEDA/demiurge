import { test, expect, type Page } from '@playwright/test';
async function route(page: Page) {
  await page.goto('/?page=product_map');
  await page.locator('[data-key=G4]').click();
  await page.locator('[data-key=N15]').click();
  await page.mouse.move(0, 0);
}
async function expand(page: Page) {
  await page.getByText('階層', { exact: true }).click();
  await page.getByText('全展開', { exact: true }).click();
}
test('Q379 Q380 初回は未選択、再訪時に文字サイズ・選択・表示位置を復元', async ({ page }) => {
  await page.goto('/?page=product_map');
  await expect(page.locator('.a-card.is-selected')).toHaveCount(0);
  await expect(page.locator('.a-group')).toHaveCount(6);
  await expect(page.locator('.a-card>strong').first()).toHaveCSS('font-size', '16px');
  await route(page);
  await page.getByLabel('文字サイズと配置').click();
  await page.getByText(/文字サイズ ・ ゆったり/).click();
  await expect(page.locator('.is-selected.a-card>strong')).toHaveCSS('font-size', '18px');
  const sc = page.locator('.a-scroll');
  await sc.evaluate((e) => (e.scrollTop = 277));
  await expect.poll(() => page.evaluate(() => localStorage.getItem('atlas.scroll'))).toBe('[0,277]');
  await page.goto('/?page=product_map');
  await expect(page.locator('.a-card.is-selected')).toContainText('N15');
  await expect(page.locator('.is-selected.a-card>strong')).toHaveCSS('font-size', '18px');
  await expect.poll(() => sc.evaluate((e) => e.scrollTop)).toBe(277);
});
test('Q381 Q382 Q386 共通スクロール、経路、ホバー、関連のみ表示', async ({ page }) => {
  await page.setViewportSize({ width: 1600, height: 940 });
  await route(page);
  const map = page.locator('.atlas');
  const nodes = map.locator('.a-card.is-highlighted');
  await expect(nodes).toHaveCount(7);
  for (const el of await nodes.all()) await expect(el).toBeInViewport({ ratio: 0.97 });
  await expect(map.locator('.a-wires path[stroke-width="2.7"]')).toHaveCount(9);
  const item = map.locator('[data-key="SP-15b"]');
  const before = await item.boundingBox();
  await item.hover();
  await expect(item).toHaveClass(/is-highlighted/);
  expect(await item.boundingBox()).toEqual(before);
  const positions = () =>
    map
      .locator('.a-head,[data-key=G4],[data-key=N15],[data-key="N15/FR-03"],[data-key="SP-15b"]')
      .evaluateAll((es) => es.map((e) => e.getBoundingClientRect().top));
  const a = await positions();
  await page.mouse.wheel(0, 125);
  await expect
    .poll(async () => {
      const b = await positions();
      return b.map((p, i) => Math.round(a[i] - p));
    })
    .toEqual([0, 125, 125, 125, 125]);
  await map.getByRole('checkbox').check();
  await expect(map.locator('.spec')).toHaveCount(3);
  await expect(map.locator('.need')).toHaveCount(1);
  await map.getByRole('checkbox').uncheck();
  await expand(page);
  await expect(map.locator('.spec')).toHaveCount(65);
  await page.getByLabel('選択位置に戻る').click();
  await expect(map.locator('.is-selected')).toBeInViewport();
});
test('Q383 520仕様を全展開、24件に絞って復帰', async ({ page }) => {
  await route(page);
  await page.getByRole('button', { name: /製品定義: 65仕様/ }).click();
  await expand(page);
  const specs = page.locator('.a-card.spec');
  await expect(specs).toHaveCount(520);
  const toggle = page.getByRole('checkbox', { name: '関連のみ表示' });
  await toggle.check();
  await expect(specs).toHaveCount(24);
  await toggle.uncheck();
  await expect(specs).toHaveCount(520);
  await specs.last().scrollIntoViewIfNeeded();
  await page.getByLabel('選択位置に戻る').click();
  await expect(page.locator('[data-key=N15]')).toBeInViewport();
  await page.getByLabel('N15 を折りたたむ').click();
  await expect(specs).toHaveCount(496);
});
test('検索0件から選択と全65仕様に復帰', async ({ page }) => {
  await route(page);
  await expand(page);
  await page.getByRole('checkbox', { name: '関連のみ表示' }).check();
  const q = page.getByLabel('仕様クイック絞り込み');
  await q.fill('no-match-453151');
  await page.getByRole('button', { name: '絞り込みを解除' }).click();
  await expect(page.locator('.a-card.spec')).toHaveCount(65);
  await expect(page.locator('.a-card.is-selected')).toContainText('N15');
  await page.getByLabel('選択位置に戻る').click();
  await expect(page.locator('.a-card.is-selected')).toBeInViewport();
  await q.fill('SP-15b');
  await expect(page.locator('.a-card.spec')).toHaveCount(1);
  await expect(page.locator('.a-card.spec')).toBeInViewport();
});
test('Q384 Q385 Q388 Q389 フィット・ズーム・ミニマップ・集中と履歴', async ({ page }) => {
  await route(page);
  await page.getByRole('checkbox', { name: '関連のみ表示' }).focus();
  await page.keyboard.press('f');
  await expect(page.locator('.a-card.spec')).toHaveCount(3);
  await expect(page.locator('[data-key="SP-15c"]')).toBeInViewport();
  await page.getByLabel('100%に戻す').click();
  await page.getByLabel('拡大', { exact: true }).click();
  await expect(page.getByLabel('100%に戻す')).toHaveText('110%');
  await page.getByLabel('ミニマップ', { exact: true }).click();
  await expect(page.locator('.a-mini rect')).toHaveCount(8);
  await page.getByLabel('集中モード', { exact: true }).click();
  await expect(page.locator('.a-full')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByLabel('履歴を戻る').click();
  await expect(page.locator('.a-card.is-selected')).toContainText('G4');
  await page.getByLabel('履歴を進む').click();
  await expect(page.locator('.a-card.is-selected')).toContainText('N15');
  await page.keyboard.press('Home');
  await expect(page.locator('.a-group')).toHaveCount(6);
  await expect(page.locator('.a-card.is-selected')).toHaveCount(0);
});
test('接続線の根拠、右クリック、複数選択、手動配置、全体表示', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 720 });
  await route(page);
  const line = page.locator('path[aria-label="G4 → N15"]');
  const point = await line.evaluate((el) => {
    const p = el as SVGPathElement;
    const a = p.getPointAtLength(p.getTotalLength() / 2).matrixTransform(p.getScreenCTM()!);
    return [a.x, a.y];
  });
  await page.mouse.click(point[0], point[1]);
  await expect(page.getByRole('dialog')).toContainText('SP-15b');
  await page.keyboard.press('Escape');
  const n = page.locator('[data-key=N15]');
  await n.click({ button: 'right' });
  await expect(page.getByText('関連の根拠', { exact: true })).toBeVisible();
  await page.mouse.click(5, 210);
  await page.locator('[data-key="N15/FR-03"]').click({ modifiers: ['Control'] });
  await expect(page.locator('.a-card.is-selected')).toHaveCount(2);
  await page.getByLabel('文字サイズと配置').click();
  await page.getByText('手動配置', { exact: true }).click();
  const box = (await n.boundingBox())!;
  await page.mouse.move(box.x + 55, box.y + 50);
  await page.mouse.down();
  await page.mouse.move(box.x + 65, box.y + 70, { steps: 4 });
  await page.mouse.up();
  await expect.poll(async () => Math.round((await n.boundingBox())!.x - box.x)).toBe(10);
  await page.keyboard.press('Home');
  await expect(page.locator('[data-key=G6]')).toBeInViewport({ ratio: 0.95 });
});
