import { expect, test } from '@playwright/test';

function parseTransform(style: string | null): { x: number; y: number; scale: number } {
  if (!style) return { x: 0, y: 0, scale: 1 };
  const m = style.match(/translate\(([-\d.]+)px,\s*([-\d.]+)px\)\s*scale\(([-\d.]+)\)/);
  if (!m) return { x: 0, y: 0, scale: 1 };
  return { x: Number(m[1]), y: Number(m[2]), scale: Number(m[3]) };
}

test.describe('Demiurge Commercial Assurance E2E', () => {
  test('auto-loads Product Charter and 5-layer Assurance Node Graph & List on startup without debug buttons', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByText('Demiurge').first()).toBeVisible();
    await expect(page.getByText(/API: ok/)).toBeVisible();

    // デバッグ要素がメインナビに存在しないことを確認
    await expect(page.getByRole('button', { name: 'サンプルデータ投入' })).toHaveCount(0);
    await expect(page.getByText('X-Demi-User')).toHaveCount(0);

    // 起動時自動読込された 5階層全体グラフが表示されることを確認
    await expect(page.getByText('1. Product Goal')).toBeVisible();
    await expect(page.getByText('5. Verification')).toBeVisible();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();

    // リスト表示へ切り替えて構造化 EARS カードを確認
    await page.getByRole('button', { name: 'リスト' }).click();
    await expect(page.getByText('EARS 受け入れ条件').first()).toBeVisible();

    // Specs & EARS タブへ遷移して DAG・EARS カード表示確認
    await page.getByRole('button', { name: 'Specs & EARS' }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await page.getByText('SPEC-001').first().click();
    await expect(page.getByText('DAG 依存グラフ')).toBeVisible();
    await expect(page.getByText('EARS 受け入れ条件')).toBeVisible();

    // Traceability タブ
    await page.getByRole('button', { name: 'Traceability' }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();

    // Analytics タブ
    await page.getByRole('button', { name: 'Analytics' }).click();
    await expect(page.getByText('コンポーネント別カバレッジ')).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('supports interactive graph zoom, wheel zoom, drag pan, fit-to-view, and node inspector', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.locator('.graph-viewport')).toBeVisible();

    const stage = page.locator('.graph-stage');
    const zoomLabel = page.locator('.zoom-label');

    // 1. 拡大ボタンでズームが増加し、元に戻らないこと
    const initialTransform = parseTransform(await stage.getAttribute('style'));
    await page.locator('button[title="拡大"]').click();
    await page.waitForTimeout(150);
    const afterPlus = parseTransform(await stage.getAttribute('style'));
    expect(afterPlus.scale).toBeGreaterThan(initialTransform.scale);

    // 2. 縮小ボタンでズームが減少すること
    await page.locator('button[title="縮小"]').click();
    await page.locator('button[title="縮小"]').click();
    await page.waitForTimeout(150);
    const afterMinus = parseTransform(await stage.getAttribute('style'));
    expect(afterMinus.scale).toBeLessThan(afterPlus.scale);

    // 3. Ctrl なしのマウスホイールで拡大縮小できること
    const vp = (await page.locator('.graph-viewport').boundingBox())!;
    await page.mouse.move(vp.x + vp.width / 2, vp.y + vp.height / 2);
    await page.mouse.wheel(0, -180);
    await page.waitForTimeout(150);
    const afterWheel = parseTransform(await stage.getAttribute('style'));
    expect(afterWheel.scale).toBeGreaterThan(afterMinus.scale);

    // 4. ノード上からのドラッグでもキャンバスがパン移動すること（かつ誤クリックにならないこと）
    const firstNode = page.locator('.g-node').first();
    const nodeBox = (await firstNode.boundingBox())!;
    const beforeDrag = parseTransform(await stage.getAttribute('style'));
    await page.mouse.move(nodeBox.x + nodeBox.width / 2, nodeBox.y + nodeBox.height / 2);
    await page.mouse.down();
    await page.mouse.move(nodeBox.x + nodeBox.width / 2 + 120, nodeBox.y + nodeBox.height / 2 + 70, {
      steps: 6,
    });
    await page.mouse.up();
    await page.waitForTimeout(150);
    const afterDrag = parseTransform(await stage.getAttribute('style'));
    expect(afterDrag.x - beforeDrag.x).toBeGreaterThan(80);
    expect(afterDrag.y - beforeDrag.y).toBeGreaterThan(40);
    await expect(page.locator('.inspector')).toHaveCount(0);

    // 5. 全体表示ボタンで初期フィットへ戻ること
    await page.locator('button[title="全体を表示"]').click();
    await page.waitForTimeout(150);
    await expect(zoomLabel).toContainText('%');

    // 6. ノードクリックで右ドックインスペクタが開き、系統ハイライトされること
    const specNode = page.locator('.g-node.layer-spec').first();
    await specNode.click();
    await expect(page.locator('.inspector')).toBeVisible();
    await expect(page.locator('.inspector').getByText('EARS 受け入れ条件')).toBeVisible();
    const dimCount = await page.locator('.g-node.dim').count();
    expect(dimCount).toBeGreaterThan(0);

    // 7. 閉じるボタンでインスペクタが閉じること
    await page.locator('.inspector button[title="閉じる"]').click();
    await expect(page.locator('.inspector')).toHaveCount(0);

    expect(errors).toEqual([]);
  });

  test('runs 3-phase AI Grill flow and approves formal keys', async ({ page }) => {
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await page.getByRole('button', { name: 'Intake & AI Grill' }).click();
    await page.locator('textarea').first().fill('設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい');
    await page.getByRole('button', { name: 'AIトリアージ開始' }).click();
    await expect(page.getByText(/AI Grill（ターン 1\/3）/)).toBeVisible();

    await page.getByRole('button', { name: 'ドラフト生成へ進む' }).click();
    await expect(page.getByText(/EARS仕様ドラフト確認/)).toBeVisible();

    await page.getByRole('button', { name: '承認して正式採番・保存' }).click();
    await expect(page.getByText(/正式採番・保存完了/)).toBeVisible();
  });
});
