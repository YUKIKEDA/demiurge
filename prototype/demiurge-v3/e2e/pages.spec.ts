import { expect, test } from '@playwright/test';

// Visit real menu items in one session so stale state between sibling pages is observable.
test('サイドメニュー全ページの内容と標準文字サイズ', async ({ page }) => {
  test.setTimeout(150000);
  const errors: string[] = [];
  page.on('pageerror', (error) => errors.push(error.message));
  await page.setViewportSize({ width: 1680, height: 980 });
  await page.goto('/?page=product_map');
  await page.locator('.demi-domain-group').first().waitFor();
  for (const domain of await page.locator('.demi-domain-group').all()) {
    if (!(await domain.locator('.demi-page-link').count()))
      await domain.locator('.demi-domain-expand-btn').click();
  }
  const links = page.locator('.demi-page-link');
  await expect(links).toHaveCount(39);
  const pages = new Map<string, string>();
  for (const button of await links.all()) {
    const label = await button.innerText();
    await button.click();
    await expect(button).toHaveClass(/is-active/);
    const body = page.locator('.demi-main-canvas').first();
    await expect(body).not.toBeEmpty();
    await body.evaluate(() => document.fonts.ready.then(() => true));
    const content = await body.innerText();
    expect.soft(content.trim().length, label).toBeGreaterThan(0);
    expect.soft(pages.get(content), label + 'と同一の表示').toBeUndefined();
    pages.set(content, label);
    const small = await body.evaluate((root) =>
      Array.from(root.querySelectorAll('*'))
        .filter(
          (el) =>
            el.getClientRects().length &&
            !el.closest('.anticon,.demi-sr-only,[aria-hidden=true],.ag-hidden') &&
            Array.from(el.childNodes).some((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim()) &&
            parseFloat(getComputedStyle(el).fontSize) < 14,
        )
        .map((el) => el.textContent?.slice(0, 24))
        .slice(0, 6),
    );
    expect.soft(small, label + 'の14px未満の文字').toEqual([]);
  }
  expect(errors).toEqual([]);
});
