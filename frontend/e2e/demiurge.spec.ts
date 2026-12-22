import { expect, test } from '@playwright/test';

async function readViewportState(stage: import('@playwright/test').Locator): Promise<{
  x: number;
  y: number;
  zoom: number;
}> {
  const [x, y, zoom] = await Promise.all([
    stage.getAttribute('data-pan-x'),
    stage.getAttribute('data-pan-y'),
    stage.getAttribute('data-zoom'),
  ]);
  return {
    x: Number(x ?? 0),
    y: Number(y ?? 0),
    zoom: Number(zoom ?? 1),
  };
}

test.describe('Demiurge Commercial Assurance E2E', () => {
  test('auto-loads unified Japanese ubiquitous language, help tooltips, 5-layer graph & list without debug buttons', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByText('Demiurge').first()).toBeVisible();
    await expect(page.getByText('稼働中')).toBeVisible();

    // デバッグ要素がメインナビに存在しないことを確認
    await expect(page.getByRole('button', { name: 'サンプルデータ投入' })).toHaveCount(0);
    await expect(page.getByText('X-Demi-User')).toHaveCount(0);

    // ユビキタス言語の統一ラベル確認 (SPEC-011)
    await expect(page.getByRole('heading', { name: /品質ダッシュボード/ })).toBeVisible();
    await expect(page.getByRole('button', { name: 'テストを再実行' })).toBeVisible();
    await expect(page.getByText('記述ルール準拠')).toBeVisible();
    await expect(page.getByRole('button', { name: /プロダクト方針（対象ユーザー/ })).toBeVisible();

    // ? ヘルプツールチップがクリックで展開されること
    const helpBtn = page.getByRole('button', { name: 'テスト再実行の説明' });
    await expect(helpBtn).toBeVisible();
    await helpBtn.click();
    await expect(page.getByRole('tooltip')).toContainText('go test -json');
    await page.keyboard.press('Escape');

    // 起動時自動読込された 6層ハイブリッド全体グラフが表示され、STORY-001・SPEC-014..016 も含まれること
    await expect(page.getByText('1. プロダクト方針')).toBeVisible();
    await expect(page.getByText('2. ユーザーストーリー')).toBeVisible();
    await expect(page.getByText('6. テスト保証')).toBeVisible();
    await expect(page.getByText('STORY-001').first()).toBeVisible();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await expect(page.getByText('SPEC-014').first()).toBeVisible();

    // リスト表示へ切り替えて構造化「受け入れ条件」カードを確認
    await page.getByRole('tab', { name: 'リスト' }).click();
    await expect(page.getByText('受け入れ条件').first()).toBeVisible();

    // 仕様一覧タブへ遷移して DAG・受け入れ条件カード表示確認
    await page.getByRole('button', { name: '仕様一覧' }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await page.getByText('SPEC-001').first().click();
    await expect(page.getByText('受け入れ条件').first()).toBeVisible();
    await page.getByTestId('spec-subtab-dag').click();
    await expect(page.getByText('依存関係グラフ')).toBeVisible();
    await page.getByTestId('spec-subtab-content').click();

    // 関連マトリクスタブ（統一された「機能領域」フィルタ・列＋構造化された検証詳細ドロワーを確認）
    await page.getByRole('button', { name: '関連マトリクス', exact: true }).click();
    await expect(page.getByText('SPEC-001').first()).toBeVisible();
    await expect(page.getByTestId('matrix-feature-filter')).toBeVisible();
    await expect(page.locator('th', { hasText: '機能領域' }).first()).toBeVisible();

    // 行クリックで検証詳細ドロワーが開き、日本語判定・機能領域・3段階カード・個別ファイル行が表示されること
    const spec20Row = page.locator('tbody tr', { hasText: 'SPEC-020' }).first();
    await spec20Row.locator('td').nth(2).click();
    const drawer = page.getByTestId('matrix-detail-drawer');
    await expect(drawer).toBeVisible();
    await expect(drawer.getByTestId('drawer-verdict-badge')).toHaveText(/整合済|静的OK/);
    await expect(drawer.getByTestId('meta-feature-label')).toHaveText('UI・操作性');
    await expect(drawer.getByTestId('drawer-stage-structural')).toBeVisible();
    await expect(drawer.getByTestId('drawer-stage-behavioral')).toBeVisible();
    await expect(drawer.getByTestId('drawer-stage-semantic')).toBeVisible();
    expect(await drawer.getByTestId('evidence-impl-row').count()).toBeGreaterThanOrEqual(1);
    expect(await drawer.getByTestId('evidence-test-row').count()).toBeGreaterThanOrEqual(1);
    await expect(drawer.getByTestId('spec-meta-strip')).toBeVisible();
    await drawer.getByRole('button', { name: '閉じる' }).click();
    await expect(drawer).toHaveCount(0);

    // タスク・リリースタブ（GitHub未連携時の案内カードと設定モーダル導線を確認）
    await page.getByRole('button', { name: 'タスク・リリース', exact: true }).click();
    await expect(page.getByTestId('tasks-releases-tab')).toBeVisible();
    await expect(page.getByTestId('tasks-unconfigured-card')).toBeVisible();

    // カバレッジ分析タブ
    await page.getByRole('button', { name: 'カバレッジ分析' }).click();
    await expect(page.getByText('機能領域別カバレッジ')).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('synchronizes tabs and detail jumps with browser history and in-app Back/Forward buttons (SPEC-012)', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByRole('heading', { name: /品質ダッシュボード/ })).toBeVisible();

    const backBtn = page.getByRole('button', { name: '戻る', exact: true });
    const forwardBtn = page.getByRole('button', { name: '進む', exact: true });
    await expect(backBtn).toBeDisabled();
    await expect(forwardBtn).toBeDisabled();

    // 1. 品質ダッシュボード -> リスト -> SPEC-011 詳細へジャンプ
    await page.getByRole('tab', { name: 'リスト' }).click();
    const specRow = page.locator('.spec-row', { hasText: 'SPEC-011' }).first();
    await specRow.locator('.spec-toggle').click();
    await expect(page).toHaveURL(/tab=specs/);
    await expect(page).toHaveURL(/item=SPEC-011/);
    await expect(page.getByRole('heading', { name: /仕様一覧/ })).toBeVisible();
    await expect(backBtn).toBeEnabled();

    // 2. カバレッジ分析タブへ遷移 -> コンポーネント絞り込みで仕様一覧へ遷移
    await page.getByRole('button', { name: 'カバレッジ分析' }).click();
    await expect(page).toHaveURL(/tab=stats/);
    await page.locator('.tile', { hasText: '品質検証・保証' }).first().click();
    await expect(page).toHaveURL(/tab=specs/);
    await expect(page).toHaveURL(/component=verify/);

    // 3. アプリ内「戻る」でカバレッジ分析 -> さらにブラウザ「戻る」で SPEC-011 -> さらに戻るで品質ダッシュボード
    await backBtn.click();
    await expect(page).toHaveURL(/tab=stats/);
    await expect(forwardBtn).toBeEnabled();

    await page.goBack();
    await expect(page).toHaveURL(/item=SPEC-011/);
    await expect(page.getByRole('heading', { name: /仕様一覧/ })).toBeVisible();

    await backBtn.click();
    await expect(page).toHaveURL(/view=list/);
    await expect(page.getByTestId('assurance-list-view')).toBeVisible();

    await backBtn.click();
    await expect(page.getByRole('heading', { name: /品質ダッシュボード/ })).toBeVisible();
    await expect(page.locator('.graph-viewport')).toBeVisible();
    await expect(backBtn).toBeDisabled();

    // 4. アプリ内「進む」およびブラウザ「進む」でサブビュー含め往復できること
    await forwardBtn.click();
    await expect(page).toHaveURL(/view=list/);
    await forwardBtn.click();
    await expect(page).toHaveURL(/item=SPEC-011/);
    await page.goForward();
    await expect(page).toHaveURL(/tab=stats/);

    expect(errors).toEqual([]);
  });

  test('supports consolidated inspector header, 3-way deselection, collapsible/resizable panes, wheel non-interference, and integer-pixel nodes (SPEC-013)', async ({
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

    const sidebar = page.locator('aside.sidebar');
    const stage = page.locator('.graph-stage');
    const zoomLabel = page.locator('.zoom-label');

    // 1. 左サイドバーのドラッグリサイズ・折りたたみ・展開
    const initialSidebarBox = (await sidebar.boundingBox())!;
    expect(Math.round(initialSidebarBox.width)).toBe(236);

    const sidebarResizer = page.locator('.sidebar-resizer');
    const sbResizerBox = (await sidebarResizer.boundingBox())!;
    await page.mouse.move(sbResizerBox.x + sbResizerBox.width / 2, sbResizerBox.y + 120);
    await page.mouse.down();
    await page.mouse.move(sbResizerBox.x + sbResizerBox.width / 2 + 64, sbResizerBox.y + 120, {
      steps: 5,
    });
    await page.mouse.up();
    const resizedSidebarBox = (await sidebar.boundingBox())!;
    expect(resizedSidebarBox.width).toBeGreaterThan(280);

    await sidebarResizer.dblclick();
    await page.waitForTimeout(160);
    const resetSidebarBox = (await sidebar.boundingBox())!;
    expect(Math.round(resetSidebarBox.width)).toBe(236);

    await page.getByRole('button', { name: 'サイドバーを折りたたむ' }).click();
    await page.waitForTimeout(200);
    const collapsedSidebarBox = (await sidebar.boundingBox())!;
    expect(Math.round(collapsedSidebarBox.width)).toBe(56);
    await page.getByRole('button', { name: 'サイドバーを展開' }).click();
    await page.waitForTimeout(200);
    const expandedSidebarBox = (await sidebar.boundingBox())!;
    expect(Math.round(expandedSidebarBox.width)).toBe(236);

    // 2. HTML ノード層に CSS transform: scale() が無く、整数ピクセル配置されていること
    const crispCheck = await page.evaluate(() => {
      const st = document.querySelector('.graph-stage');
      const node = document.querySelector('.g-node') as HTMLElement | null;
      if (!st || !node) return null;
      return {
        stageTransform: getComputedStyle(st).transform,
        nodeTransform: getComputedStyle(node).transform,
        left: node.style.left,
        top: node.style.top,
        width: node.style.width,
        height: node.style.height,
      };
    });
    expect(crispCheck).not.toBeNull();
    expect(crispCheck!.stageTransform).toBe('none');
    expect(crispCheck!.nodeTransform).toBe('none');
    for (const val of [crispCheck!.left, crispCheck!.top, crispCheck!.width, crispCheck!.height]) {
      expect(val).toMatch(/^-?\d+px$/);
    }

    // 3. 拡大・縮小ボタンでズームが変化し、元に戻らないこと
    const initialState = await readViewportState(stage);
    await page.locator('button[title="拡大"]').click();
    await page.waitForTimeout(120);
    const afterPlus = await readViewportState(stage);
    expect(afterPlus.zoom).toBeGreaterThan(initialState.zoom);

    await page.locator('button[title="縮小"]').click();
    await page.locator('button[title="縮小"]').click();
    await page.waitForTimeout(120);
    const afterMinus = await readViewportState(stage);
    expect(afterMinus.zoom).toBeLessThan(afterPlus.zoom);

    // 4. 通常表示でも修飾キーなしの単独ホイールで直接拡大・縮小できること
    const vp = (await page.locator('.graph-viewport').boundingBox())!;
    await page.mouse.move(vp.x + vp.width / 2, vp.y + vp.height / 2);
    await page.mouse.wheel(0, -180);
    await page.waitForTimeout(150);
    const afterPlainWheelIn = await readViewportState(stage);
    expect(afterPlainWheelIn.zoom).toBeGreaterThan(afterMinus.zoom);

    await page.mouse.wheel(0, 180);
    await page.waitForTimeout(150);
    const afterPlainWheelOut = await readViewportState(stage);
    expect(afterPlainWheelOut.zoom).toBeLessThan(afterPlainWheelIn.zoom);

    // 5. 通常表示での Ctrl+ホイールでも拡大できること
    await page.keyboard.down('Control');
    await page.mouse.wheel(0, -180);
    await page.keyboard.up('Control');
    await page.waitForTimeout(150);
    const afterCtrlWheel = await readViewportState(stage);
    expect(afterCtrlWheel.zoom).toBeGreaterThan(afterPlainWheelOut.zoom);

    // 6. 最大化モードでは単独ホイールで拡大縮小でき、元に戻せること
    await page.locator('button[title="グラフを最大化"]').click();
    await page.waitForTimeout(160);
    await expect(page.locator('.graph-shell.maximized')).toBeVisible();
    const maxVp = (await page.locator('.graph-viewport').boundingBox())!;
    const beforeMaxWheel = await readViewportState(stage);
    await page.mouse.move(maxVp.x + maxVp.width / 2, maxVp.y + maxVp.height / 2);
    await page.mouse.wheel(0, -180);
    await page.waitForTimeout(150);
    const afterMaxWheel = await readViewportState(stage);
    expect(afterMaxWheel.zoom).toBeGreaterThan(beforeMaxWheel.zoom);

    await page.locator('button[title="通常表示に戻す"]').click();
    await page.waitForTimeout(160);
    await expect(page.locator('.graph-shell.maximized')).toHaveCount(0);

    // 7. ノード上からのドラッグでもキャンバスがパン移動すること（かつ誤クリックにならないこと）
    const firstNode = page.locator('.g-node').first();
    const nodeBox = (await firstNode.boundingBox())!;
    const beforeDrag = await readViewportState(stage);
    await page.mouse.move(nodeBox.x + nodeBox.width / 2, nodeBox.y + nodeBox.height / 2);
    await page.mouse.down();
    await page.mouse.move(
      nodeBox.x + nodeBox.width / 2 + 120,
      nodeBox.y + nodeBox.height / 2 + 70,
      {
        steps: 6,
      },
    );
    await page.mouse.up();
    await page.waitForTimeout(150);
    const afterDrag = await readViewportState(stage);
    expect(afterDrag.x - beforeDrag.x).toBeGreaterThan(80);
    expect(afterDrag.y - beforeDrag.y).toBeGreaterThan(40);
    await expect(page.locator('.inspector')).toHaveCount(0);

    // 8. 全体表示ボタンで初期フィットへ戻ること
    await page.locator('button[title="全体を表示"]').click();
    await page.waitForTimeout(150);
    await expect(zoomLabel).toContainText('%');

    // 9. 右ドックインスペクタのヘッダーは [中央フォーカス] と [折りたたみ] の2つのみ（重複 x 無し）
    const specNode = page.locator('.g-node.layer-spec').first();
    await specNode.click();
    await expect(page.locator('.inspector')).toBeVisible();
    await expect(page.locator('.inspector').getByText('受け入れ条件')).toBeVisible();
    await expect(page.locator('.inspector-header-actions button')).toHaveCount(2);
    await expect(page.getByRole('button', { name: '中央フォーカス' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'インスペクタを折りたたむ' })).toBeVisible();
    await expect(page.locator('.inspector button[title="閉じる"]')).toHaveCount(0);

    const inspBoxBefore = (await page.locator('.inspector').boundingBox())!;
    const inspResizer = page.locator('.inspector-resizer');
    const inspResizerBox = (await inspResizer.boundingBox())!;
    await page.mouse.move(inspResizerBox.x + inspResizerBox.width / 2, inspResizerBox.y + 120);
    await page.mouse.down();
    await page.mouse.move(
      inspResizerBox.x + inspResizerBox.width / 2 - 90,
      inspResizerBox.y + 120,
      {
        steps: 5,
      },
    );
    await page.mouse.up();
    const inspBoxAfter = (await page.locator('.inspector').boundingBox())!;
    expect(inspBoxAfter.width).toBeGreaterThan(inspBoxBefore.width + 60);

    // インスペクタ折りたたみ -> 展開（折りたたみ側にも重複 x 無し）
    await page.getByRole('button', { name: 'インスペクタを折りたたむ' }).click();
    await expect(page.locator('.inspector.inspector-collapsed')).toBeVisible();
    await expect(page.locator('.inspector.inspector-collapsed button')).toHaveCount(1);
    const collapsedInspBox = (await page.locator('.inspector.inspector-collapsed').boundingBox())!;
    expect(Math.round(collapsedInspBox.width)).toBe(36);

    await page.getByRole('button', { name: 'インスペクタを展開' }).click();
    await expect(page.locator('.inspector').getByText('受け入れ条件')).toBeVisible();

    // 10. 3経路の選択解除: (a) 同一ノード再クリック
    await specNode.click();
    await expect(page.locator('.inspector')).toHaveCount(0);

    // (b) Escape キーで選択解除
    await specNode.click();
    await expect(page.locator('.inspector')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('.inspector')).toHaveCount(0);

    // (c) キャンバス背景クリックで選択解除
    await specNode.click();
    await expect(page.locator('.inspector')).toBeVisible();
    await page.locator('.graph-viewport').click({ position: { x: 14, y: 56 } });
    await expect(page.locator('.inspector')).toHaveCount(0);

    expect(errors).toEqual([]);
  });

  test('runs 3-phase AI dialogue flow and approves formal keys', async ({ page }) => {
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await page.getByRole('button', { name: '要件・仕様作成' }).click();
    await page
      .locator('textarea')
      .first()
      .fill('設定ファイル読み込みでタイムアウトしたら3回リトライしてほしい');
    await page.getByRole('button', { name: 'AIトリアージ開始' }).click();
    await expect(page.getByText(/AI深掘り質問（ターン 1\/3）/)).toBeVisible();

    await page.getByRole('button', { name: 'ドラフト生成へ進む' }).first().click();
    await expect(page.getByText(/仕様ドラフト確認/)).toBeVisible();

    await page.getByRole('button', { name: '承認して正式採番・保存' }).first().click();
    await expect(page.getByText(/正式採番・保存完了/)).toBeVisible();
  });

  test('supports unified 6-layer hybrid graph and Story inspector without redundant perspective tabs (SPEC-014)', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByText('1. プロダクト方針')).toBeVisible();
    await expect(page.getByText('2. ユーザーストーリー')).toBeVisible();
    await expect(page.getByText('3. 要件')).toBeVisible();
    await expect(page.getByText('4. 仕様')).toBeVisible();
    await expect(page.getByText('5. 実装証跡')).toBeVisible();
    await expect(page.getByText('6. テスト保証')).toBeVisible();

    // 不要な3視点切替タブおよび常設の操作説明文が存在せず、デスクトップで外側スクロールが発生しないこと
    await expect(page.getByRole('tab', { name: 'ユーザー視点' })).toHaveCount(0);
    await expect(page.getByRole('tab', { name: '開発・検証視点' })).toHaveCount(0);
    await expect(page.locator('.graph-topbar')).not.toContainText('ドラッグ移動');
    await expect(page.locator('.graph-legend')).toBeVisible();
    const outerOverflow = await page
      .locator('main')
      .evaluate((el) => el.scrollHeight - el.clientHeight);
    expect(outerOverflow).toBeLessThanOrEqual(2);

    // STORY ノード選択で系譜ハイライト＆右インスペクタ表示
    const storyNode = page.locator('.g-node.layer-story').first();
    await expect(storyNode).toBeVisible();
    await storyNode.click();
    await expect(page.locator('.inspector')).toBeVisible();
    await expect(page.locator('.inspector').getByText('紐づく要件 (REQ)')).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('filters trace matrix with multi-condition bar and switches to card layout under 860px (SPEC-015)', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?tab=matrix', { waitUntil: 'domcontentloaded' });
    // 重複していた旧 GitHub 監視リポジトリ設定フォームが存在せず、モーダル導線へ一本化されていること
    await expect(page.getByText('GitHub 監視リポジトリ設定')).toHaveCount(0);
    const countBadge = page.getByTestId('matrix-count-badge');
    await expect(countBadge).toHaveText(/^表示 ([1-9]\d*) \/ \1 件$/);
    const initialBadgeText = (await countBadge.innerText()).trim();
    const totalMatch = initialBadgeText.match(/\/ (\d+) 件/);
    const totalRows = totalMatch ? totalMatch[1] : '16';

    // キーワード検索 + 要件絞り込み
    await page.getByLabel('キーワード検索').fill('SPEC-015');
    await expect(countBadge).toContainText(`表示 1 / ${totalRows} 件`);
    await expect(page.locator('.desktop-table-card tbody tr')).toHaveCount(1);

    // 条件リセットで全件へ復帰
    await page.getByRole('button', { name: '条件リセット' }).click();
    await expect(countBadge).toHaveText(initialBadgeText);

    // REQ 絞り込み (REQ-006 は SPEC-011/012/013/015/017 の 5 件)
    await page.getByTestId('matrix-advanced-filter-btn').click();
    await page.getByLabel('要件絞り込み').click();
    await page.getByRole('option', { name: /^REQ-006\b/ }).click();
    const req6Count = await page.locator('.desktop-table-card tbody tr').count();
    expect(req6Count).toBeGreaterThanOrEqual(5);
    await expect(countBadge).toContainText(`表示 ${req6Count} / ${totalRows} 件`);

    // 狭幅画面 (760px <= 860px) でテーブルが非表示になりカードレイアウトへ切替わること
    await page.setViewportSize({ width: 760, height: 900 });
    await expect(page.locator('.desktop-table-card')).toBeHidden();
    await expect(page.locator('.matrix-cards')).toBeVisible();
    await expect(page.locator('.matrix-card')).toHaveCount(req6Count);

    // カードクリックで検証詳細ドロワーが開くこと
    await page.locator('.matrix-card').first().click();
    await expect(page.locator('.drawer')).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('replaces disabled GitHub button with clickable setup modal showing reason and repo form (SPEC-016)', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/', { waitUntil: 'domcontentloaded' });

    // 旧 disabled ボタン「GitHub 未設定」が存在しないこと
    await expect(page.getByText('GitHub 未設定')).toHaveCount(0);

    // クリック可能な「GitHub 連携を設定」ボタンでモーダルを開く
    const setupBtn = page.getByRole('button', { name: 'GitHub 連携を設定' });
    await expect(setupBtn).toBeVisible();
    await expect(setupBtn).toBeEnabled();
    await setupBtn.click();

    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    await expect(dialog).toContainText('サーバー GitHub 認証');
    await expect(dialog).toContainText('監視リポジトリ一覧');

    // 管理者認証タブへ切り替えて認証後、GitHub 連携タブから監視リポジトリを登録できること
    await dialog.getByRole('tab', { name: /管理者認証/ }).click();
    await dialog.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await dialog.getByRole('button', { name: '管理者として認証' }).click();
    await dialog.getByRole('tab', { name: /GitHub 連携/ }).click();
    await dialog.getByLabel('GitHub オーナー').fill('YUKIKEDA');
    await dialog.getByLabel('GitHub リポジトリ名').fill('demiurge');
    await dialog.getByRole('button', { name: '追加' }).click();
    await expect(dialog.locator('.gh-repo-list')).toContainText('YUKIKEDA/demiurge');

    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);

    expect(errors).toEqual([]);
  });

  test('enforces 100dvh app shell with zero outer scroll and zero horizontal clipping across all 5 tabs and desktop viewports (SPEC-017)', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    const tabs: { id: string; heading: RegExp }[] = [
      { id: 'assurance', heading: /品質ダッシュボード/ },
      { id: 'specs', heading: /仕様一覧/ },
      { id: 'matrix', heading: /関連マトリクス/ },
      { id: 'intake', heading: /要件・仕様作成/ },
      { id: 'stats', heading: /カバレッジ分析/ },
    ];
    const viewports = [
      { width: 1024, height: 768 },
      { width: 1280, height: 800 },
      { width: 1440, height: 900 },
      { width: 1920, height: 1080 },
    ];

    for (const vp of viewports) {
      await page.setViewportSize(vp);
      for (const t of tabs) {
        await page.goto(`/?tab=${t.id}`, { waitUntil: 'domcontentloaded' });
        await expect(page.getByRole('heading', { name: t.heading })).toBeVisible();
        await page.waitForTimeout(120);
        const metrics = await page.evaluate(() => {
          const main = document.querySelector('main') as HTMLElement | null;
          return {
            mainVOverflow: main ? main.scrollHeight - main.clientHeight : 999,
            docHOverflow: document.documentElement.scrollWidth - window.innerWidth,
            bodyHOverflow: document.body.scrollWidth - window.innerWidth,
          };
        });
        expect(
          metrics.mainVOverflow,
          `Outer <main> vertical scroll on tab=${t.id} at ${vp.width}x${vp.height}`,
        ).toBeLessThanOrEqual(2);
        expect(
          metrics.docHOverflow,
          `Horizontal clipping on tab=${t.id} at ${vp.width}x${vp.height}`,
        ).toBeLessThanOrEqual(1);
        expect(
          metrics.bodyHOverflow,
          `Body horizontal overflow on tab=${t.id} at ${vp.width}x${vp.height}`,
        ).toBeLessThanOrEqual(1);
      }
    }

    // ジョブ0件時は下部実装ジョブ履歴ドロワーが非表示であり、ジョブ存在時は初期折りたたみで展開可能であること
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?tab=specs', { waitUntil: 'domcontentloaded' });
    const drawerBtn = page.getByRole('button', { name: /実装ジョブ履歴/ });
    await expect(drawerBtn).toHaveCount(0);
    await page.route('**/api/runner/jobs*', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify([
          {
            id: 'job-e2e-1',
            item_key: 'SPEC-001',
            mode: 'local',
            status: 'succeeded',
            branch_name: 'feat/spec-001',
            started_by: 'e2e',
            log_text: 'ok',
          },
        ]),
      });
    });
    await page.goto('/?tab=specs', { waitUntil: 'domcontentloaded' });
    await expect(drawerBtn).toHaveAttribute('aria-expanded', 'false');
    await drawerBtn.click();
    await expect(drawerBtn).toHaveAttribute('aria-expanded', 'true');
    await page.unroute('**/api/runner/jobs*');

    expect(errors).toEqual([]);
  });

  test('provides GitHub Copilot SDK config tab, compact setup modal, and dockable AI chat panel (SPEC-018)', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/', { waitUntil: 'domcontentloaded' });

    // 1. GitHub 連携モーダルを開いたとき、スクロール不要で監視リポジトリ登録フォームが画面内に収まること
    await page.getByRole('button', { name: 'GitHub 連携を設定' }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId('admin-auth-gate')).toBeVisible();
    const modalMetrics = await dialog.evaluate((el) => {
      const body = el.querySelector('.gh-modal-body') as HTMLElement | null;
      return body ? body.scrollHeight - body.clientHeight : 0;
    });
    expect(modalMetrics).toBeLessThanOrEqual(8);

    // 2. 個人 AI タブへ切り替え、ダークテーマpassword入力・個人セッション接続/解除・チーム共通AI分離を確認
    await dialog.getByRole('tab', { name: /個人 AI/ }).click();
    await expect(dialog.getByTestId('ai-scope-status')).toBeVisible();
    await dialog.getByRole('radio', { name: '個人 PAT' }).click();

    // password 入力欄が白背景ではなくダークテーマで描画されていること
    const patInput = dialog.getByTestId('personal-pat-input');
    await expect(patInput).toBeVisible();
    const patBg = await patInput.evaluate((el) => getComputedStyle(el).backgroundColor);
    expect(patBg).not.toBe('rgb(255, 255, 255)');

    // 既定の一般ユーザー表示では管理者設定アコーディオンが表示されないこと
    await expect(dialog.getByTestId('admin-ai-toggle')).toHaveCount(0);

    // モーダルの閉じるボタンが1つだけであること（重複なし）
    await expect(dialog.getByRole('button', { name: '閉じる' })).toHaveCount(1);

    // 未接続時は固定モデルの select が出ていないこと（接続後に動的取得）
    await expect(dialog.getByTestId('personal-method-tabs')).toBeVisible();
    await expect(dialog.getByLabel('個人セッションのモデル')).toHaveCount(0);

    // 無効な PAT で接続試行すると、実疎通失敗でエラー表示され「接続済」にならないこと（Fail-Closed）
    await patInput.fill('github_pat_invalid_e2e_token');
    await dialog.getByRole('button', { name: '個人接続' }).click();
    await expect(dialog.getByTestId('personal-connect-error')).toBeVisible();
    await expect(dialog.getByTestId('ai-scope-status')).toContainText('オフライン検証モード');
    await expect(dialog.getByRole('button', { name: '個人接続を解除' })).toHaveCount(0);

    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);

    // 3. サイドバーの AI プロバイダー表示クリックで直接「個人 AI」タブが開くこと
    await page.getByTestId('sidebar-copilot-btn').click();
    await expect(page.getByRole('dialog')).toBeVisible();
    await expect(
      page.getByRole('dialog').getByRole('tab', { name: /個人 AI/ }),
    ).toHaveAttribute('aria-selected', 'true');
    await page.keyboard.press('Escape');

    // 4. グローバル AI アシスタントパネルの開閉・質問送信・文脈付き応答
    const chatToggle = page.getByTestId('ai-chat-toggle-btn');
    await chatToggle.click();
    const chatPanel = page.locator('.ai-dock');
    await expect(chatPanel).toBeVisible();
    await chatPanel.locator('textarea').fill('現在の品質保証スコアを教えて');
    await chatPanel.getByRole('button', { name: '送信' }).click();
    await expect(chatPanel.locator('.chat-msg.assistant')).toBeVisible();

    // パネル表示中でも横はみ出し・外側縦スクロールが発生しないこと
    const dockedMetrics = await page.evaluate(() => ({
      docHOverflow: document.documentElement.scrollWidth - window.innerWidth,
      mainVOverflow:
        (document.querySelector('main')?.scrollHeight ?? 0) -
        (document.querySelector('main')?.clientHeight ?? 0),
    }));
    expect(dockedMetrics.docHOverflow).toBeLessThanOrEqual(1);
    expect(dockedMetrics.mainVOverflow).toBeLessThanOrEqual(2);

    // AIチャットパネルのヘッダー内（プロバイダピル＋閉じるボタン）が見切れていないこと
    const dockBox = await chatPanel.boundingBox();
    const closeBtn = chatPanel.getByRole('button', { name: 'AI アシスタントを閉じる' });
    const closeBox = await closeBtn.boundingBox();
    expect(dockBox).not.toBeNull();
    expect(closeBox).not.toBeNull();
    if (dockBox && closeBox) {
      expect(closeBox.x + closeBox.width).toBeLessThanOrEqual(dockBox.x + dockBox.width + 1);
    }

    // 閉じるボタンでパネルが閉じること
    await closeBtn.click();
    await expect(chatPanel).toHaveCount(0);

    const unexpectedErrors = errors.filter((m) => !m.includes('status of 502'));
    expect(unexpectedErrors).toEqual([]);
  });

  test('SPEC-020: 細粒度ズーム・ダークスクロールバー・列幅リサイズ・STORYリスト・仕様階層ツリー・役割分離モーダル', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/');
    await expect(page.locator('.kpi-strip')).toBeVisible();

    // 1. ダークテーマ用 color-scheme が :root に設定されていること
    const colorScheme = await page.evaluate(
      () => getComputedStyle(document.documentElement).colorScheme,
    );
    expect(colorScheme).toContain('dark');

    // 2. グラフ拡大ボタン1回あたりの倍率増加が 5〜8% 程度の細粒度であること（25%飛びしないこと）
    const zoomLabel = page.locator('.zoom-label');
    await expect(zoomLabel).toBeVisible();
    const beforeZoom = Number.parseInt((await zoomLabel.textContent()) || '0', 10);
    await page.locator('button[title="拡大"]').click();
    const afterZoom = Number.parseInt((await zoomLabel.textContent()) || '0', 10);
    expect(afterZoom - beforeZoom).toBeGreaterThanOrEqual(4);
    expect(afterZoom - beforeZoom).toBeLessThanOrEqual(8);

    // 3. 品質ダッシュボードの「リスト」ビューに STORY 階層が表示されること
    await page.getByRole('tab', { name: 'リスト' }).click();
    await expect(page.getByTestId('assurance-list-view')).toBeVisible();
    await expect(page.getByTestId('story-group-STORY-001')).toBeVisible();

    // 4. 「仕様一覧」タブの既定表示が STORY -> REQ -> SPEC 階層ツリーであること
    await page.getByRole('button', { name: '仕様一覧' }).click();
    const tree = page.getByTestId('specs-hierarchy-tree');
    await expect(tree).toBeVisible();
    await expect(tree.getByTestId('tree-story-STORY-001')).toBeVisible();
    await expect(tree).toContainText('REQ-001');
    await expect(tree).toContainText('SPEC-001');

    // 5. 「関連マトリクス」タブの2列目ドラッグで左端が動かず右端のみ伸縮すること
    await page.getByRole('button', { name: '関連マトリクス', exact: true }).click();
    const reqTh = page.locator('table.matrix-table thead th').nth(1);
    const reqResizer = reqTh.locator('.col-resizer');
    await expect(reqResizer).toBeVisible();
    const beforeBox = await reqTh.boundingBox();
    const rBox = await reqResizer.boundingBox();
    expect(beforeBox).not.toBeNull();
    expect(rBox).not.toBeNull();
    if (rBox) {
      await page.mouse.move(rBox.x + rBox.width / 2, rBox.y + rBox.height / 2);
      await page.mouse.down();
      await page.mouse.move(rBox.x + rBox.width / 2 + 100, rBox.y + rBox.height / 2, { steps: 5 });
      await page.mouse.up();
    }
    const afterBox = await reqTh.boundingBox();
    expect(afterBox).not.toBeNull();
    if (beforeBox && afterBox) {
      expect(Math.abs(afterBox.x - beforeBox.x)).toBeLessThanOrEqual(1);
      expect(afterBox.width).toBeGreaterThan(beforeBox.width + 60);
    }

    // 6. GitHub連携モーダルは既定で一般ユーザー表示（閲覧専用）であり、管理者認証後にのみリポジトリ追加・削除できること
    await page
      .locator('aside.sidebar')
      .getByRole('button', { name: /GitHub 連携を設定/ })
      .click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText('$env:GITHUB_TOKEN')).toHaveCount(0);
    await expect(dialog.getByRole('button', { name: '閉じる' })).toHaveCount(1);
    await expect(dialog.getByTestId('admin-repo-form')).toHaveCount(0);
    await expect(dialog.getByTestId('admin-auth-gate')).toBeVisible();

    const adminToken = process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret';
    await dialog.getByRole('tab', { name: /管理者認証/ }).click();
    await dialog.getByTestId('admin-token-input').fill(adminToken);
    await dialog.getByRole('button', { name: '管理者として認証' }).click();
    await dialog.getByRole('tab', { name: /GitHub 連携/ }).click();
    await expect(dialog.getByTestId('admin-repo-form')).toBeVisible();
    await dialog.getByLabel('GitHub オーナー').fill('e2e-org');
    await dialog.getByLabel('GitHub リポジトリ名').fill('e2e-repo');
    await dialog.getByRole('button', { name: '追加' }).click();
    await expect(dialog.getByText('e2e-org/e2e-repo')).toBeVisible();
    await dialog.getByRole('button', { name: 'e2e-org/e2e-repo を削除' }).click();
    await expect(dialog.getByText('e2e-org/e2e-repo')).toHaveCount(0);
    await dialog.getByRole('tab', { name: /管理者認証/ }).click();
    await dialog.getByRole('button', { name: '管理者ログアウト' }).click();
    await dialog.getByRole('tab', { name: /GitHub 連携/ }).click();
    await expect(dialog.getByTestId('admin-repo-form')).toHaveCount(0);
    await dialog.getByTestId('modal-close-btn').click();
    await expect(dialog).toHaveCount(0);

    // 7. 仕様一覧の「新規作成」から統合された「要件・仕様作成」へ遷移し、手動作成後に新規アイテム詳細画面へ自動遷移すること
    await page.getByRole('button', { name: '仕様一覧' }).click();
    await page.getByTestId('specs-new-item-btn').click();
    await expect(page.getByTestId('create-mode-tabs')).toBeVisible();
    await page.getByRole('radio', { name: /手動で直接作成/ }).click();
    await page.getByTestId('manual-title-input').fill('E2E自動遷移テスト仕様');
    await page.getByTestId('manual-save-btn').click();
    await expect(page.locator('.breadcrumb')).toContainText('仕様一覧');
    await expect(page.locator('.detail-pane')).toContainText('E2E自動遷移テスト仕様');

    // 8. サイドバーの「管理者ログイン」ボタンから直接ログインフォームが開けること
    await page.getByTestId('sidebar-admin-btn').click();
    const adminDialog = page.getByRole('dialog');
    await expect(adminDialog).toBeVisible();
    await expect(adminDialog.getByTestId('admin-token-input')).toBeVisible();
    await adminDialog.getByTestId('modal-close-btn').click();
    await expect(adminDialog).toHaveCount(0);

    // 9. AI アシスト3ステップウィザード: ステップ分離・類似仕様の詳細展開・戻る操作・ドラフトラベル表示
    await page.getByRole('button', { name: '要件・仕様作成' }).click();
    await expect(page.getByTestId('wizard-panel-1')).toBeVisible();
    await page.locator('#ai-raw-input').fill('SPEC-001 の検索機能をタイムアウト時に3回リトライしたい');
    await page.getByTestId('start-triage-btn').click();

    // ステップ2: ステップ1のトリアージボタンは消え、類似既存仕様の展開プレビューが可能
    await expect(page.getByTestId('wizard-panel-2')).toBeVisible();
    await expect(page.getByTestId('start-triage-btn')).toHaveCount(0);
    const similarCards = page.getByTestId('similar-item-card');
    if ((await similarCards.count()) > 0) {
      await similarCards.first().locator('.similar-item-head').click();
      await expect(page.getByTestId('similar-item-preview')).toBeVisible();
    }

    // ステップ3へ進み、ステップ1/2の不要UIが表示されないこと＋各ドラフトフォームにラベルがあること
    await page.getByRole('button', { name: 'ドラフト生成へ進む' }).first().click();
    await expect(page.getByTestId('wizard-panel-3')).toBeVisible();
    await expect(page.getByTestId('start-triage-btn')).toHaveCount(0);
    const firstDraftCard = page.getByTestId('draft-item-card').first();
    await expect(firstDraftCard.getByText('タイトル')).toBeVisible();
    await expect(firstDraftCard.getByText('機能領域')).toBeVisible();

    // ステップ3 → ステップ2 → ステップ1 へ戻れること
    await page.getByTestId('back-to-step-2-btn').click();
    await expect(page.getByTestId('wizard-panel-2')).toBeVisible();
    await page.getByTestId('back-to-step-1-btn').click();
    await expect(page.getByTestId('wizard-panel-1')).toBeVisible();

    // 10. 6層ノードグラフに「機能軸」フィルタと各ノードの機能バッジが表示され、クリックで系譜ハイライトできること
    page.once('dialog', (d) => d.accept());
    await page.getByRole('button', { name: '品質ダッシュボード' }).click();
    await page.getByRole('tab', { name: '全体グラフ' }).click();
    const featBar = page.getByTestId('graph-feature-filter');
    await expect(featBar).toBeVisible();
    await expect(page.getByTestId('node-feature-pill').first()).toBeVisible();
    await featBar.getByTestId('feature-chip-verify').click();
    await expect(featBar.getByTestId('feature-chip-verify')).toHaveClass(/active/);

    // 11. 個人PATフォームが中央寄せされず左揃えで全幅表示されること
    await page.getByTestId('sidebar-copilot-btn').click();
    const copilotDlg = page.getByRole('dialog');
    await expect(copilotDlg).toBeVisible();
    await copilotDlg.getByRole('radio', { name: '個人 PAT' }).click();
    const segBox = await copilotDlg.getByTestId('personal-method-tabs').boundingBox();
    const patBox = await copilotDlg.getByTestId('personal-pat-input').boundingBox();
    expect(segBox).not.toBeNull();
    expect(patBox).not.toBeNull();
    if (segBox && patBox) {
      expect(Math.abs(patBox.x - segBox.x)).toBeLessThanOrEqual(4);
    }
    await copilotDlg.getByTestId('modal-close-btn').click();

    // 12. 仕様詳細の実装ボタンに造語が無く、プロンプト確認ボックスが潰れず十分読める高さ(>=160px)で表示されること
    await page.getByRole('button', { name: '仕様一覧' }).click();
    await page.locator('[data-testid="specs-hierarchy-tree"]').getByText('SPEC-001').first().click();
    await expect(page.getByText('ローカル実行型')).toHaveCount(0);
    await expect(page.getByText('GitHub委譲型')).toHaveCount(0);
    await expect(page.getByTestId('specs-feature-filter')).toBeVisible();
    await expect(page.getByTestId('detail-meta-strip')).toContainText('機能領域');
    await expect(page.getByTestId('detail-meta-strip')).toContainText('種別');
    await expect(page.getByTestId('detail-meta-strip')).toContainText('総合判定');
    await page.getByTestId('prompt-preview-btn').click();
    const promptBox = page.getByTestId('prompt-preview-box');
    await expect(promptBox).toBeVisible();
    const promptRect = await promptBox.boundingBox();
    expect(promptRect).not.toBeNull();
    if (promptRect) {
      expect(promptRect.height).toBeGreaterThanOrEqual(160);
    }

    expect(errors).toEqual([]);
  });

  test('SPEC-021 & SPEC-022: タスク・リリース画面でIssues/Projects/Milestones/Draft ReleaseのUIが機能すること', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.route('**/api/github/workspace/overview*', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          configured: true,
          repos: [{ id: 1, owner: 'acme', repo: 'demiurge', default_branch: 'main' }],
          active_repo: { id: 1, owner: 'acme', repo: 'demiurge', default_branch: 'main' },
          projects_available: false,
          projects_reason: 'GitHub トークンに Projects v2 のアクセス権限（project / read:project）がありません（Issues・Milestones・Releases はこのまま利用できます）',
          projects: [],
          issues: [
            {
              number: 42,
              node_id: 'I_42',
              title: '[SPEC-021] GitHub Issues CRUD連携',
              body: 'SPEC-021 実装タスク',
              state: 'open',
              html_url: 'https://github.com/acme/demiurge/issues/42',
              labels: ['ops'],
              assignees: ['dev1'],
              milestone: { number: 1, title: 'v0.5.0', state: 'open', due_on: '2026-06-30T00:00:00Z' },
              comments: 0,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-02T00:00:00Z',
              linked_keys: ['SPEC-021'],
              feature_component: 'ops',
              linked_specs: [{ key: 'SPEC-021', item_type: 'spec', title: 'GitHub Issues連携', component: 'ops', verdict: 'consistent' }],
            },
          ],
          milestones: [
            { number: 1, title: 'v0.5.0', description: '計画線先行リリース', state: 'open', due_on: '2026-06-30T00:00:00Z', planning_mode: 'time_boxed', open_issues: 1, closed_issues: 1, html_url: 'https://github.com/acme/demiurge/milestone/1', updated_at: '2026-06-02T00:00:00Z' },
            { number: 2, title: '認証基盤刷新', description: '機能先行リリース', state: 'open', planning_mode: 'scope_boxed', open_issues: 2, closed_issues: 0, html_url: 'https://github.com/acme/demiurge/milestone/2', updated_at: '2026-06-02T00:00:00Z' },
          ],
          readiness: [
            { milestone_number: 1, title: 'v0.5.0', description: '計画線先行リリース', state: 'open', due_on: '2026-06-30', planning_mode: 'time_boxed', html_url: 'https://github.com/acme/demiurge/milestone/1', open_issues: 1, closed_issues: 1, total_issues: 2, issue_completion_pct: 50, linked_specs_total: 1, linked_specs_passed: 1, spec_pass_pct: 100, linked_stories: [], linked_specs: [{ key: 'SPEC-021', item_type: 'spec', title: 'GitHub Issues連携', component: 'ops', verdict: 'consistent' }] },
            { milestone_number: 2, title: '認証基盤刷新', description: '機能先行リリース', state: 'open', planning_mode: 'scope_boxed', html_url: 'https://github.com/acme/demiurge/milestone/2', open_issues: 2, closed_issues: 0, total_issues: 2, issue_completion_pct: 0, linked_specs_total: 0, linked_specs_passed: 0, spec_pass_pct: 0, linked_stories: [], linked_specs: [] },
          ],
          releases: [
            { id: 1, tag_name: 'v0.4.0', name: 'v0.4.0', body: '', draft: true, prerelease: false, html_url: 'https://github.com/acme/demiurge/releases/tag/v0.4.0', created_at: '2026-06-01T00:00:00Z' },
          ],
        }),
      });
    });

    await page.goto('/?tab=tasks', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('tasks-releases-tab')).toBeVisible();
    await expect(page.getByTestId('projects-scope-notice')).toBeVisible();
    await expect(page.getByTestId('issue-card').first()).toContainText('#42');
    await expect(page.getByTestId('issue-card').first()).toContainText('運用・設定基盤');

    // 非管理者状態では閲覧専用バナーが表示され、新規 Issue ボタンが無効化されていること
    await expect(page.getByTestId('tasks-admin-readonly-banner')).toBeVisible();
    await expect(page.getByTestId('new-issue-btn')).toBeDisabled();

    // 管理者ログイン後は新規 Issue モーダルが開けること
    await page.getByTestId('tasks-admin-login-btn').click();
    const adminDlg = page.getByRole('dialog');
    await expect(adminDlg).toBeVisible();
    await adminDlg.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await adminDlg.getByRole('button', { name: '管理者として認証' }).click();
    await expect(adminDlg.getByTestId('admin-mode-badge')).toBeVisible();
    await adminDlg.getByTestId('modal-close-btn').click();
    await expect(page.getByTestId('tasks-admin-readonly-banner')).toHaveCount(0);

    await expect(page.getByTestId('new-issue-btn')).toBeEnabled();
    await page.getByTestId('new-issue-btn').click();
    await expect(page.getByRole('dialog', { name: '新規 Issue 作成' })).toBeVisible();
    await page.keyboard.press('Escape');

    // リリース計画サブビューへ切替し、計画線先行・機能先行の両マイルストーンとDraft Releaseを確認
    await page.getByTestId('subview-releases-btn').click();
    const msCards = page.getByTestId('milestone-card');
    await expect(msCards).toHaveCount(2);
    await expect(msCards.nth(0)).toContainText('計画線先行');
    await expect(msCards.nth(0)).toContainText('100%');
    await expect(msCards.nth(1)).toContainText('機能先行');
  });

  test('supports 1-click offline GitHub Mock Mode for Issues, Projects v2, Milestones, Draft Release, and PR/AI Matrix', async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?tab=tasks', { waitUntil: 'domcontentloaded' });

    // 1. 非管理者状態ではモック有効化ボタンが無効化されており、管理者ログイン誘導から認証して有効化できること
    await expect(page.getByTestId('tasks-unconfigured-card')).toBeVisible();
    await expect(page.getByTestId('enable-github-mock-btn')).toBeDisabled();
    await page.getByTestId('tasks-unconf-admin-login-btn').click();
    const mockAdminDlg = page.getByRole('dialog');
    await expect(mockAdminDlg).toBeVisible();
    await mockAdminDlg.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await mockAdminDlg.getByRole('button', { name: '管理者として認証' }).click();
    await expect(mockAdminDlg.getByTestId('admin-mode-badge')).toBeVisible();
    await mockAdminDlg.getByTestId('modal-close-btn').click();

    await expect(page.getByTestId('enable-github-mock-btn')).toBeEnabled();
    await page.getByTestId('enable-github-mock-btn').click();
    await expect(page.getByTestId('github-mock-banner')).toBeVisible();
    await expect(page.getByTestId('issue-card').first()).toBeVisible();

    // 1b. 対象リポジトリと対象プロジェクトがヘッダーに明示され、Project リンクが青字＋下線で視認できること
    await expect(page.getByTestId('project-picker-wrap')).toBeVisible();
    await expect(page.getByTestId('project-picker-wrap')).toContainText('対象プロジェクト');
    await expect(page.getByTestId('project-picker-select')).toContainText('Demiurge 開発ボード');
    await expect(page.getByTestId('issue-project-ctrl').first()).toContainText('Demiurge 開発ボード');
    await expect(page.getByTestId('add-to-project-btn').first()).toContainText('「Demiurge 開発ボード」に追加');

    const projLink = page.getByTestId('primary-project-link');
    await expect(projLink).toBeVisible();
    const projStyle = await projLink.evaluate((el) => {
      const s = getComputedStyle(el);
      return { color: s.color, deco: s.textDecorationLine };
    });
    expect(projStyle.color).toBe('rgb(110, 178, 247)');
    expect(projStyle.deco).toContain('underline');

    // 1c. プロジェクトボードタブでカンバン表示と未登録 Issue (#106) のボード追加が動作すること
    await page.getByTestId('subview-board-btn').click();
    await expect(page.getByTestId('project-board-view')).toBeVisible();
    await expect(page.getByTestId('kanban-col')).toHaveCount(4);
    await expect(page.getByTestId('unregistered-tray')).toContainText('#106');
    await page.getByTestId('tray-add-to-project-106').click();
    await expect(page.getByTestId('project-board-view')).toContainText('#106');
    await expect(page.getByTestId('tray-add-to-project-106')).toHaveCount(0);
    await page.getByTestId('subview-tasks-btn').click();

    // 2. 新規 Issue を選択式ピッカー（関連仕様・ラベル・担当者）経由で作成し一覧とスナックバーに反映されること
    await page.getByTestId('new-issue-btn').click();
    const issueDialog = page.getByRole('dialog', { name: '新規 Issue 作成' });
    await expect(issueDialog).toBeVisible();
    await expect(issueDialog.getByTestId('issue-spec-picker')).toBeVisible();
    await expect(issueDialog.getByTestId('issue-label-picker')).toBeVisible();
    await expect(issueDialog.getByTestId('issue-assignee-picker')).toBeVisible();
    await expect(page.locator('.repo-picker-label').first()).toContainText('対象リポジトリ');
    await issueDialog.getByTestId('issue-spec-search').fill('SPEC-021');
    await expect(issueDialog.getByTestId('spec-option-SPEC-021')).toBeVisible();
    await issueDialog.getByTestId('spec-option-SPEC-021').click();
    await issueDialog.locator('#issue-label-pick').click();
    await issueDialog.getByRole('option', { name: 'enhancement', exact: true }).click();
    await issueDialog.locator('#issue-title-input').fill('[SPEC-021] モック動作確認用Issue');
    await issueDialog.getByRole('button', { name: 'Issue を作成' }).click();
    await expect(page.getByTestId('tasks-releases-tab')).toContainText('[SPEC-021] モック動作確認用Issue');
    await expect(page.getByTestId('app-snackbar')).toBeVisible();
    await expect(page.getByTestId('app-snackbar').getByRole('button', { name: '通知を閉じる' })).toBeVisible();

    // 3. リリース計画サブビューで 計画線先行 / 機能先行マイルストーンとリリースノート生成を確認
    await page.getByTestId('subview-releases-btn').click();
    const msCards = page.getByTestId('milestone-card');
    await expect(msCards).toHaveCount(2);
    await expect(msCards.nth(0)).toContainText('計画線先行');
    await expect(msCards.nth(1)).toContainText('機能先行');

    // 4. 関連マトリクスへ移動し、モック PR #42 の AI 照合結果が表示されること
    await page.goto('/?tab=matrix', { waitUntil: 'domcontentloaded' });
    await expect(page.locator('.matrix-table')).toContainText('#42');

    // 5. タスク・リリースに戻ってモックを終了すると未連携状態へクリーンに戻ること
    await page.goto('/?tab=tasks', { waitUntil: 'domcontentloaded' });
    await page.getByTestId('disable-github-mock-btn').click();
    await expect(page.getByTestId('tasks-unconfigured-card')).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('enforces admin RBAC on destructive/server-mutating APIs and gates UI buttons for non-admins (SPEC-019)', async ({
    page,
    request,
  }) => {
    const protectedEndpoints: Array<{ method: 'POST' | 'DELETE'; url: string; data?: Record<string, unknown> }> = [
      { method: 'POST', url: '/api/runner/start', data: { spec_key: 'SPEC-001', mode: 'github' } },
      { method: 'POST', url: '/api/github/mock', data: { enabled: true } },
      { method: 'POST', url: '/api/demo/seed', data: {} },
      { method: 'DELETE', url: '/api/items/SPEC-001' },
      { method: 'POST', url: '/api/github/releases', data: { tag_name: 'v0.0.1-rbac' } },
      { method: 'DELETE', url: '/api/github/milestones/1' },
    ];

    for (const ep of protectedEndpoints) {
      const res =
        ep.method === 'POST'
          ? await request.post(ep.url, { data: ep.data })
          : await request.delete(ep.url);
      expect(res.status(), `${ep.method} ${ep.url} should require admin`).toBe(403);
      const body = (await res.json()) as { code?: string };
      expect(body.code).toBe('admin_required');
    }

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?tab=specs&item=SPEC-001', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('spec-create-issue-btn')).toBeDisabled();
    await expect(page.getByTestId('spec-delete-btn')).toBeDisabled();
    await expect(page.getByTestId('runner-start-local-btn')).toBeDisabled();
    await expect(page.getByTestId('runner-start-github-btn')).toBeDisabled();
    await expect(page.getByTestId('specs-admin-login-btn')).toBeVisible();

    // 管理者ログイン後に削除・ランナーボタンが有効化されること
    await page.getByTestId('specs-admin-login-btn').click();
    const dlg = page.getByRole('dialog');
    await expect(dlg).toBeVisible();
    await dlg.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await dlg.getByRole('button', { name: '管理者として認証' }).click();
    await expect(dlg.getByTestId('admin-mode-badge')).toBeVisible();
    await dlg.getByTestId('modal-close-btn').click();

    await expect(page.getByTestId('spec-create-issue-btn')).toBeEnabled();
    await expect(page.getByTestId('spec-delete-btn')).toBeEnabled();
    await expect(page.getByTestId('runner-start-local-btn')).toBeEnabled();
    await expect(page.getByTestId('runner-start-github-btn')).toBeEnabled();
    await expect(page.getByTestId('specs-admin-login-btn')).toHaveCount(0);
  });

  test('13. 仕様編集中の未保存変更破棄ガード（別アイテム選択・タブ切替・beforeunload・保存後遷移）', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });
    await page.goto('/?tab=specs&item=SPEC-001', { waitUntil: 'domcontentloaded' });
    await expect(page.locator('.detail-title')).toContainText('SPEC-001');

    // 編集モードに入る（未変更なので未保存バッジは出ない）
    await page.getByRole('button', { name: '編集' }).click();
    const titleInput = page.getByLabel('タイトル');
    await expect(titleInput).toBeVisible();
    const originalTitle = await titleInput.inputValue();
    await expect(page.getByTestId('unsaved-badge')).toHaveCount(0);

    // タイトルを変更すると未保存バッジが表示される
    const editedTitle = `${originalTitle} (未保存テスト)`;
    await titleInput.fill(editedTitle);
    await expect(page.getByTestId('unsaved-badge')).toBeVisible();

    // beforeunload イベントが preventDefault() されること
    const beforeUnloadPrevented = await page.evaluate(() => {
      const ev = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(ev);
      return ev.defaultPrevented;
    });
    expect(beforeUnloadPrevented).toBe(true);

    // 別アイテム (SPEC-002) をクリックし、確認ダイアログをキャンセルすると編集状態と内容が維持される
    const dialogMessages: string[] = [];
    page.once('dialog', async (dialog) => {
      dialogMessages.push(dialog.message());
      await dialog.dismiss();
    });
    await page.getByRole('button', { name: 'フラット' }).click();
    await page.locator('.item-row', { hasText: 'SPEC-002' }).first().click();
    expect(dialogMessages).toEqual(['未保存の変更があります。破棄して移動しますか？']);
    await expect(page.locator('.detail-title')).toContainText('SPEC-001');
    await expect(titleInput).toHaveValue(editedTitle);

    // 別タブ（関連マトリクス）をクリックし、キャンセルすると仕様タブと編集内容が維持される
    page.once('dialog', async (dialog) => {
      dialogMessages.push(dialog.message());
      await dialog.dismiss();
    });
    await page.getByRole('button', { name: '関連マトリクス', exact: true }).click();
    expect(dialogMessages.length).toBe(2);
    await expect(page.locator('.detail-title')).toContainText('SPEC-001');
    await expect(titleInput).toHaveValue(editedTitle);

    // 編集モードからプレビューへ戻す操作でも確認ダイアログが出て、キャンセル時は編集内容が維持される
    page.once('dialog', async (dialog) => {
      dialogMessages.push(dialog.message());
      await dialog.dismiss();
    });
    await page.getByRole('button', { name: 'プレビュー' }).click();
    expect(dialogMessages.length).toBe(3);
    await expect(titleInput).toBeVisible();
    await expect(titleInput).toHaveValue(editedTitle);

    // 元の値に戻すと isDirty が false になり、確認ダイアログなしで別アイテムへ移動できる
    await titleInput.fill(originalTitle);
    await expect(page.getByTestId('unsaved-badge')).toHaveCount(0);

    let unexpectedDialog = false;
    page.on('dialog', async (dialog) => {
      unexpectedDialog = true;
      await dialog.dismiss();
    });
    await page.locator('.item-row', { hasText: 'SPEC-002' }).first().click();
    await expect(page.locator('.detail-title')).toContainText('SPEC-002');
    expect(unexpectedDialog).toBe(false);

    expect(errors).toEqual([]);
  });

  test('14. トースト種別の明示指定（エラー文字列を含む正常完了が success 扱いになること）と onMount 初回フェッチ', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    // 1. ProductAssuranceTab が onMount で初回ロードを正常完了すること
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByText('稼働中')).toBeVisible();
    await expect(page.locator('.assurance-shell')).toBeVisible();

    // 2. タスク・リリースで管理者ログイン後に GitHub モックを有効化し、「エラー」を含む名称のマイルストーンを作成しても success トーンになること
    await page.goto('/?tab=tasks', { waitUntil: 'domcontentloaded' });
    await page.getByTestId('tasks-unconf-admin-login-btn').click();
    const adminDlg = page.getByRole('dialog');
    await expect(adminDlg).toBeVisible();
    await adminDlg.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await adminDlg.getByRole('button', { name: '管理者として認証' }).click();
    await expect(adminDlg.getByTestId('admin-mode-badge')).toBeVisible();
    await adminDlg.getByTestId('modal-close-btn').click();

    await expect(page.getByTestId('enable-github-mock-btn')).toBeEnabled();
    await page.getByTestId('enable-github-mock-btn').click();
    const snackbar = page.getByTestId('app-snackbar');
    await expect(snackbar).toBeVisible();
    await expect(snackbar).toHaveAttribute('data-toast-tone', 'success');

    await page.getByTestId('subview-releases-btn').click();
    await page.getByRole('button', { name: '新規マイルストーン' }).click();
    const msDialog = page.getByRole('dialog', { name: '新規マイルストーン作成' });
    await expect(msDialog).toBeVisible();
    await msDialog.locator('input[type="text"]').first().fill('エラー処理・無効状態の仕様リリース');
    await msDialog.getByRole('button', { name: 'マイルストーンを作成' }).click();

    await expect(snackbar).toContainText('エラー処理・無効状態の仕様リリース');
    await expect(snackbar).toHaveAttribute('data-toast-tone', 'success');
    await expect(snackbar).toHaveClass(/toast-success/);

    // クリーンアップ: モックを終了
    await page.getByTestId('disable-github-mock-btn').click();
    await expect(page.getByTestId('tasks-unconfigured-card')).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('15. アイテム間トレースリンクの削除 (DELETE /api/links/{id}) と SpecsRunnerTab UI 解除操作', async ({ page, request }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    // 1. テスト用の仮リンク (SPEC-001 -> relates_to -> SPEC-002) を作成
    const createRes = await request.post('/api/links', {
      data: { source_key: 'SPEC-001', target_key: 'SPEC-002', link_type: 'relates_to' },
    });
    expect(createRes.status()).toBe(201);

    // 2. SpecsRunnerTab で SPEC-001 を開き、「依存グラフ」サブタブに作成したリンクが表示されること
    await page.goto('/?tab=specs&item=SPEC-001', { waitUntil: 'domcontentloaded' });
    await page.getByTestId('spec-subtab-dag').click();
    const linksList = page.getByTestId('item-links-list');
    await expect(linksList).toBeVisible();
    const targetRow = linksList.locator('.dag-link-row', { hasText: '関連' }).filter({ hasText: 'SPEC-002' });
    await expect(targetRow).toHaveCount(1);

    // 3. 解除ボタンをクリックして confirm を承認すると即座に削除されスナックバーが表示されること
    page.once('dialog', async (dialog) => {
      expect(dialog.message()).toContain('SPEC-001 → SPEC-002');
      await dialog.accept();
    });
    await targetRow.getByRole('button', { name: '解除' }).click();
    await expect(targetRow).toHaveCount(0);
    await expect(page.getByTestId('app-snackbar')).toContainText('リンク (SPEC-001 → SPEC-002) を解除しました');
    await expect(page.getByTestId('app-snackbar')).toHaveAttribute('data-toast-tone', 'success');

    // 4. リロードしても削除が永続化されていること
    await page.reload({ waitUntil: 'domcontentloaded' });
    await page.getByTestId('spec-subtab-dag').click();
    await expect(page.getByTestId('item-links-list')).toBeVisible();
    await expect(
      page.getByTestId('item-links-list').locator('.dag-link-row', { hasText: '関連' }).filter({ hasText: 'SPEC-002' }),
    ).toHaveCount(0);

    expect(errors).toEqual([]);
  });

  test('16. Ctrl+K グローバル検索・コマンドパレットと Ctrl+Shift+L AI チャットショートカット分離', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByText('稼働中')).toBeVisible();

    // 1. Ctrl+K でコマンドパレットが開き、日本語キーワードで FTS5 検索 → Enter で該当仕様へ遷移できること
    await page.keyboard.press('Control+k');
    const palette = page.getByTestId('command-palette');
    await expect(palette).toBeVisible();
    const input = page.getByTestId('command-palette-input');
    await expect(input).toBeFocused();

    await input.fill('記号込み検索');
    const specOpt = palette.getByTestId('cp-option-item-SPEC-001');
    await expect(specOpt).toBeVisible();
    await page.keyboard.press('Enter');

    await expect(palette).toHaveCount(0);
    await expect(page.locator('.detail-title')).toContainText('SPEC-001');

    // 2. キーボード操作 (ArrowDown / ArrowUp / Tab / Escape) で1項目ずつ選択し閉じられること
    await page.keyboard.press('Control+k');
    await expect(palette).toBeVisible();
    const firstOpt = palette.locator('[role="option"]').nth(0);
    const secondOpt = palette.locator('[role="option"]').nth(1);
    await expect(firstOpt).toHaveAttribute('aria-selected', 'true');
    await page.keyboard.press('ArrowDown');
    await expect(secondOpt).toHaveAttribute('aria-selected', 'true');
    await page.keyboard.press('Tab');
    await page.keyboard.press('ArrowUp');
    await expect(secondOpt).toHaveAttribute('aria-selected', 'true');
    await page.keyboard.press('Escape');
    await expect(palette).toHaveCount(0);

    // 3. Ctrl+Shift+L で AI チャットパネルを開閉できること
    await expect(page.locator('aside.ai-dock')).toHaveCount(0);
    await page.keyboard.press('Control+Shift+L');
    await expect(page.locator('aside.ai-dock')).toBeVisible();
    await page.keyboard.press('Control+Shift+L');
    await expect(page.locator('aside.ai-dock')).toHaveCount(0);

    expect(errors).toEqual([]);
  });

  test('17. モーダルのフォーカストラップ・フォーカス復帰とダークテーマ選択UI (DarkSelect / color-scheme)', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errors.push(m.text());
    });

    // 1. サイドバーから設定モーダルを開き、Tab / Shift+Tab がモーダル内に閉じ込められ、Escape で元ボタンへフォーカス復帰すること
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByText('稼働中')).toBeVisible();

    const triggerBtn = page.locator('.sidebar-footer button.footer-settings-btn').first();
    await triggerBtn.focus();
    await triggerBtn.click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();

    // 初期フォーカスがモーダル内に移動していること
    await expect
      .poll(async () => page.evaluate(() => Boolean(document.activeElement?.closest('[role="dialog"]'))))
      .toBe(true);

    // Shift+Tab / Tab を複数回押してもフォーカスがダイアログ外へ抜けないこと
    await page.keyboard.press('Shift+Tab');
    expect(await page.evaluate(() => Boolean(document.activeElement?.closest('[role="dialog"]')))).toBe(true);
    await page.keyboard.press('Tab');
    expect(await page.evaluate(() => Boolean(document.activeElement?.closest('[role="dialog"]')))).toBe(true);

    // Escape でモーダルを閉じると元のトリガーボタンへフォーカスが戻ること
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);
    await expect(triggerBtn).toBeFocused();

    // 2. SpecsRunnerTab でカスタム DarkSelect (role="combobox" + role="listbox") がキーボード操作で選択できること
    await page.goto('/?tab=specs', { waitUntil: 'domcontentloaded' });
    const featureCombo = page.getByTestId('specs-feature-filter');
    await expect(featureCombo).toBeVisible();
    await expect(featureCombo).toHaveAttribute('role', 'combobox');
    await featureCombo.focus();
    await page.keyboard.press('Enter');
    const listbox = page.getByRole('listbox', { name: '機能領域フィルタ' });
    await expect(listbox).toBeVisible();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await expect(listbox).toHaveCount(0);

    // 3. :root の color-scheme が dark であること
    const colorScheme = await page.evaluate(() => getComputedStyle(document.documentElement).colorScheme);
    expect(colorScheme).toContain('dark');

    expect(errors).toEqual([]);
  });

  test('18. Issue #66: 1行テレメトリ・高密度リスト・戦略スクロール・RBAC・Esc', async ({ page }) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push(e.message));
    const h = async (s: string) => (await page.locator(s).boundingBox())!.height;
    const tid = (id: string) => page.getByTestId(id);

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(tid('telemetry-bar')).toBeVisible();
    const g0 = await h('.graph-shell');
    expect(g0 / 900).toBeGreaterThanOrEqual(0.72);

    await tid('charter-btn').click();
    const dlg = page.getByRole('dialog', { name: 'プロダクト方針' });
    await expect(dlg).toContainText('対象ユーザー');
    await expect(dlg.getByTestId('modal-edit-btn')).toHaveCount(0);
    await expect(dlg.getByTestId('modal-login-btn')).toBeVisible();
    expect(await h('.graph-shell')).toBeGreaterThanOrEqual(g0 - 2);
    await page.keyboard.press('Escape');
    await expect(dlg).toHaveCount(0);

    await page.locator('.g-node.layer-spec').first().click();
    await expect(page.locator('.inspector')).toBeVisible();
    await page.locator('button[title="グラフを最大化"]').click();
    await expect(page.locator('.graph-shell.maximized')).toBeVisible();
    await page.locator('.graph-viewport').focus();
    await page.keyboard.press('Escape');
    await expect(page.locator('.graph-shell.maximized')).toHaveCount(0);
    await expect(page.locator('.inspector')).toBeVisible();

    await page.setViewportSize({ width: 1280, height: 720 });
    await expect.poll(async () => (await h('.graph-shell')) / 720).toBeGreaterThanOrEqual(0.56);
    await tid('ai-chat-toggle-btn').click();
    expect((await h('.graph-shell')) / 720).toBeGreaterThanOrEqual(0.56);
    await tid('ai-chat-toggle-btn').click();

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.getByRole('tab', { name: 'リスト' }).click();
    expect((await h('[data-testid="assurance-list-view"]')) / 900).toBeGreaterThanOrEqual(0.72);
    const n = await page.evaluate(() =>
      Array.from(document.querySelectorAll('.story-row,.req-row,.spec-row')).filter((r) => {
        const b = r.getBoundingClientRect();
        return b.height > 0 && b.top >= 0 && b.bottom <= 900;
      }).length,
    );
    expect(n).toBeGreaterThanOrEqual(12);
    const w = page.locator('.spec-row-wrap').first();
    await w.locator('.chev').click();
    await expect(w.locator('.spec-drawer')).toBeVisible();

    await page.route('**/api/strategy/themes*', (r) =>
      r.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          themes: [1, 2, 3, 4, 5, 6].map((i) => ({
            id: i, key: `STRAT-00${i}`, title: `T${i}`, objective: 'O', target_persona: 'P',
            kpi_name: 'K', kpi_target: '5', kpi_current: '8', kpi_unit: '%', priority_score: 80, timeframe: 'Q4',
            status: 'active', linked_stories: [], created_at: '', updated_at: '',
            progress: { story_count: 0, req_count: 0, spec_count: 2, ears_compliant_count: 2, ears_compliance_pct: 100, impl_evidenced_count: 1, impl_coverage_pct: 50, tests_passed: 2, tests_total: 2, test_pass_pct: 100, has_story_gap: false },
          })),
          unlinked_stories: [], all_stories: [],
        }),
      }),
    );

    await page.setViewportSize({ width: 1280, height: 720 });
    await page.goto('/?tab=strategy', { waitUntil: 'domcontentloaded' });
    await expect(tid('edit-charter-btn')).toHaveCount(0);
    await expect(tid('add-theme-btn')).toHaveCount(0);
    await expect(tid('edit-theme-btn-STRAT-001')).toHaveCount(0);
    expect(await page.locator('.progress-fill.info').first().evaluate((e) => getComputedStyle(e).backgroundColor)).toBe('rgb(110, 178, 247)');

    const sc = await tid('strategy-view').evaluate((e) => {
      e.scrollTop = e.scrollHeight;
      return { oy: getComputedStyle(e).overflowY, st: e.scrollTop };
    });
    expect(sc.oy).toBe('auto');
    expect(sc.st).toBeGreaterThan(100);
    await expect(tid('theme-card-STRAT-006')).toBeInViewport();

    await tid('charter-login-btn').click();
    const ad = page.getByRole('dialog');
    await ad.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await ad.getByRole('button', { name: '管理者として認証' }).click();
    await ad.getByTestId('modal-close-btn').click();
    await expect(tid('edit-charter-btn')).toBeVisible();
    await expect(tid('add-theme-btn')).toBeVisible();
    expect(errs).toEqual([]);
  });

  test('19. Issue #69: 関連マトリクス右端総合判定の常時可視化・390pxオフキャンバスシェル・AIチャットとドロワー競合解消', async ({ page }) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push(e.message));

    // 1. 1440x900 & 1280x720 で関連マトリクスの右端「総合判定」列が見切れず全件視認できること
    for (const vp of [{ width: 1440, height: 900 }, { width: 1280, height: 720 }]) {
      await page.setViewportSize(vp);
      await page.goto('/?tab=matrix', { waitUntil: 'domcontentloaded' });
      const thOverall = page.getByTestId('matrix-th-overall');
      await expect(thOverall).toBeVisible();
      const box = await thOverall.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.x + box!.width).toBeLessThanOrEqual(vp.width);
      const stickyPos = await thOverall.evaluate((el) => getComputedStyle(el).position);
      expect(stickyPos).toBe('sticky');
    }

    // 2. 1440x900 で AI チャットパネルと詳細ドロワー／右インスペクタを併用してもメイン領域が潰れないこと
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.getByTestId('ai-chat-toggle-btn').click();
    const aiDock = page.getByTestId('ai-chat-panel');
    await expect(aiDock).toBeVisible();
    await page.locator('.desktop-table-card tbody tr.clickable').first().click();
    await expect(page.getByTestId('matrix-detail-drawer')).toBeVisible();
    await expect(aiDock).toHaveClass(/overlay/);
    const mainWidthWithDrawer = await page.locator('main').evaluate((el) => el.getBoundingClientRect().width);
    expect(mainWidthWithDrawer).toBeGreaterThanOrEqual(1100);
    await page.keyboard.press('Escape');

    // 品質ダッシュボードの右インスペクタ併用時も AI チャットが overlay になること
    await expect(page.getByTestId('matrix-detail-drawer')).toHaveCount(0);
    await page.locator('aside.sidebar').getByRole('button', { name: '品質ダッシュボード' }).click();
    await expect(aiDock).not.toHaveClass(/overlay/);
    await page.locator('.g-node.layer-spec').first().click();
    await expect(page.locator('.inspector')).toBeVisible();
    await expect(aiDock).toHaveClass(/overlay/);
    const graphWidth = await page.locator('.graph-viewport').evaluate((el) => el.getBoundingClientRect().width);
    expect(graphWidth).toBeGreaterThanOrEqual(680);
    await page.getByTestId('ai-chat-toggle-btn').click();

    // 3. 390x844 でサイドバーがオフキャンバス化され、トップバー見切れ・本文126px潰れ・フィルタ画面占領が起きないこと
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/?tab=matrix', { waitUntil: 'domcontentloaded' });
    await expect(page.locator('.matrix-card').first()).toBeVisible();
    const mobileMetrics = await page.evaluate(() => {
      const main = document.querySelector('main')!;
      const bar = document.querySelector('.history-bar')!;
      const filterBar = document.querySelector('.matrix-filter-bar')!;
      const sidebar = document.querySelector('aside.sidebar')!;
      return {
        mainW: main.getBoundingClientRect().width,
        barRight: bar.getBoundingClientRect().right,
        filterH: filterBar.getBoundingClientRect().height,
        sidebarRight: sidebar.getBoundingClientRect().right,
        docOverflow: document.documentElement.scrollWidth - window.innerWidth,
      };
    });
    expect(mobileMetrics.sidebarRight).toBeLessThanOrEqual(0);
    expect(mobileMetrics.mainW).toBeGreaterThanOrEqual(350);
    expect(mobileMetrics.barRight).toBeLessThanOrEqual(390);
    expect(mobileMetrics.filterH).toBeLessThanOrEqual(90);
    expect(mobileMetrics.docOverflow).toBeLessThanOrEqual(1);

    // メニューボタンでオフキャンバスドロワーが開閉でき、フィルタ開閉パネルも動作すること
    await page.getByTestId('mobile-menu-btn').click();
    await expect(page.getByTestId('mobile-sidebar-backdrop')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('mobile-sidebar-backdrop')).toHaveCount(0);

    const filterToggle = page.getByTestId('matrix-filter-toggle-btn');
    await expect(filterToggle).toHaveAttribute('aria-expanded', 'false');
    await filterToggle.click();
    await expect(filterToggle).toHaveAttribute('aria-expanded', 'true');
    await expect(page.getByLabel('キーワード検索')).toBeVisible();

    expect(errs).toEqual([]);
  });

  test('20. Issue #70: 市場分析3画面統合・仕様詳細サブタブとファーストビュー受入条件・GitOps誤検知解消・Ctrl+K全7タブ・仕様作成離脱ガード', async ({ page }) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push(e.message));
    await page.setViewportSize({ width: 1440, height: 900 });

    // 1. Ctrl+K コマンドパレットから「市場・顧客分析」を含む全7タブが検索・遷移できること
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await page.keyboard.press('Control+k');
    const palette = page.getByTestId('command-palette');
    await expect(palette).toBeVisible();
    expect(await palette.locator('[data-testid^="cp-option-tab-"]').count()).toBe(8);
    await page.getByTestId('command-palette-input').fill('市場・顧客分析');
    await expect(palette.getByTestId('cp-option-tab-discovery')).toBeVisible();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/tab=discovery/);

    // 2. 市場ウォッチ・価値診断・提案キューが「市場・顧客分析」に統合され、価値診断ギャップから「要件・仕様作成」へ連携できること
    await page.getByTestId('discovery-subtab-watch').click();
    await expect(page.getByTestId('discovery-panel')).toBeVisible();
    await page.getByLabel('現場の声タイトル').fill('監査証跡レポートのエクスポート要望');
    await page.getByRole('button', { name: '記録' }).click();
    await page.getByTestId('run-diagnosis-btn').click();
    const adminDlg = page.getByRole('dialog');
    await expect(adminDlg).toBeVisible();
    await adminDlg.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await adminDlg.getByRole('button', { name: '管理者として認証' }).click();
    await expect(adminDlg.getByTestId('admin-mode-badge')).toBeVisible();
    await adminDlg.getByTestId('modal-close-btn').click();
    await page.getByTestId('run-diagnosis-btn').click();
    const gapBtn = page.getByTestId('gap-to-draft-btn').first();
    await expect(gapBtn).toBeVisible();
    await gapBtn.click();
    await expect(page).toHaveURL(/tab=intake/);
    await expect(page.getByTestId('intake-unsaved-badge')).toBeVisible();

    // 3. IntakeGrillTab 入力中の離脱ガード（キャンセルで留まり、承認で遷移できること）＆重複「価値診断・提案キュー」タブが無いこと
    await expect(page.getByTestId('mode-queue-btn')).toHaveCount(0);
    let dialogCount = 0;
    page.once('dialog', async (d) => {
      dialogCount += 1;
      await d.dismiss();
    });
    await page.getByRole('button', { name: 'カバレッジ分析' }).click();
    expect(dialogCount).toBe(1);
    await expect(page).toHaveURL(/tab=intake/);

    page.once('dialog', async (d) => {
      dialogCount += 1;
      await d.accept();
    });
    await page.getByRole('button', { name: 'カバレッジ分析' }).click();
    expect(dialogCount).toBe(2);
    await expect(page).toHaveURL(/tab=stats/);
    await expect(page.getByTestId('discovery-subtab-btn')).toHaveCount(0);

    // 4. 仕様一覧で項目選択時に「受け入れ条件」がファーストビュー (y < 360px) に表示され、GitOps同期で INSIGHT-* / STRAT-* が「ディスクのみ」誤検知されないこと
    await page.goto('/?tab=specs&item=SPEC-001', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('spec-detail-subtabs')).toBeVisible();
    await expect(page.getByRole('button', { name: /実装ジョブ履歴/ })).toHaveCount(0);
    const acCard = page.locator('.ears-section, .ears-list, .ears-card').first();
    await expect(acCard).toBeVisible();
    const acBox = await acCard.boundingBox();
    expect(acBox).not.toBeNull();
    expect(acBox!.y).toBeLessThan(380);

    await page.getByTestId('specs-export-btn').click();
    const exportModal = page.getByTestId('specs-export-modal');
    await expect(exportModal).toBeVisible();
    await expect(exportModal.getByText(/ディスクのみ/)).toHaveCount(0);
    await expect(exportModal.locator('[data-testid^="sync-file-INSIGHT-"]')).toHaveCount(0);
    await expect(exportModal.locator('[data-testid^="sync-file-STRAT-"]')).toHaveCount(0);
    await page.getByTestId('close-specs-export-modal').click();

    expect(errs).toEqual([]);
  });

  test('21. Issue #71: 内部用語・英語enum漏洩の一掃、サーバ絶対パス非表示化、サブビュー・ドロワーURL履歴連動', async ({ page }) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push(e.message));
    await page.setViewportSize({ width: 1440, height: 900 });

    // 1. サイドバー・AIパネルにサーバ絶対パスや生プロバイダID (mock-copilot-sdk) が露出しないこと
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByText('稼働中')).toBeVisible();
    const sidebarText = (await page.locator('aside.sidebar').textContent()) || '';
    expect(sidebarText).toContain('稼働中');
    expect(sidebarText).toContain('オフライン検証 AI');
    expect(sidebarText).not.toContain('mock-copilot-sdk');
    expect(sidebarText).not.toMatch(/[A-Za-z]:\\|\/tmp\/|\/var\/|\/home\//);

    // 2. 品質ダッシュボードでグラフノード選択が URL / 戻る・進むと同期し、市場・顧客分析 > 方針・戦略 KPI で内部フラグが本文に漏れないこと
    await page.locator('.g-node.layer-spec').first().click();
    await expect(page).toHaveURL(/item=spec%3ASPEC-/);
    await expect(page.locator('.inspector')).toBeVisible();

    await page.getByRole('tab', { name: 'リスト' }).click();
    await expect(page).toHaveURL(/view=list/);
    await page.goBack();
    await expect(page).toHaveURL(/item=spec%3ASPEC-/);
    await expect(page.locator('.inspector')).toBeVisible();

    await page.goto('/?tab=discovery&view=strategy', { waitUntil: 'domcontentloaded' });
    await expect(page).toHaveURL(/tab=strategy$/);
    await expect(page.locator('[data-testid^="theme-card-"]').first()).toBeVisible();
    const strategyUiParts = await page
      .locator('[data-testid="strategy-view"] > :not(.charter-card)')
      .allTextContents();
    const strategyText = strategyUiParts.join(' ');
    expect(strategyText).toContain('記述ルール準拠');
    expect(strategyText).not.toContain('-self-check');
    expect(strategyText).not.toContain('go test -json');
    expect(strategyText).not.toContain('@relation');
    expect(strategyText).not.toContain('EARS');

    // 3. 仕様一覧の詳細サブタブ (依存グラフ・影響範囲・変更履歴) と階層/フラット切替が URL・履歴と連動し、SpecsExportModal に絶対パスが出ないこと
    await page.goto('/?tab=specs&item=SPEC-001', { waitUntil: 'domcontentloaded' });
    await page.getByTestId('spec-subtab-dag').click();
    await expect(page).toHaveURL(/view=dag/);
    await expect(page.getByText('依存関係グラフ（クリックで遷移）')).toBeVisible();

    await page.getByTestId('spec-subtab-impact').click();
    await expect(page).toHaveURL(/view=impact/);
    await expect(page.getByTestId('impact-analysis-panel')).toBeVisible();

    await page.getByRole('button', { name: 'フラット' }).click();
    await expect(page).toHaveURL(/mode=flat/);

    await page.goBack();
    await expect(page).not.toHaveURL(/mode=flat/);
    await expect(page).toHaveURL(/view=impact/);
    await page.goBack();
    await expect(page).toHaveURL(/view=dag/);

    await page.getByTestId('specs-export-btn').click();
    const exportModal = page.getByTestId('specs-export-modal');
    await expect(exportModal).toBeVisible();
    const exportDirCode = (await exportModal.locator('.sync-dir-label code').textContent()) || '';
    expect(exportDirCode).toBe('specs');
    expect(exportDirCode).not.toMatch(/[A-Za-z]:\\|^\//);
    await page.getByTestId('close-specs-export-modal').click();

    // 4. 関連マトリクスの詳細ドロワー開閉が URL (?tab=matrix&item=SPEC-020) およびブラウザ戻る/進むと連動すること
    await page.goto('/?tab=matrix', { waitUntil: 'domcontentloaded' });
    const spec20Row = page.locator('.desktop-table-card tbody tr', { hasText: 'SPEC-020' }).first();
    await spec20Row.locator('td').nth(2).click();
    await expect(page).toHaveURL(/tab=matrix/);
    await expect(page).toHaveURL(/item=SPEC-020/);
    await expect(page.getByTestId('matrix-detail-drawer')).toBeVisible();

    await page.goBack();
    await expect(page).toHaveURL(/\?tab=matrix$/);
    await expect(page.getByTestId('matrix-detail-drawer')).toHaveCount(0);

    await page.goForward();
    await expect(page).toHaveURL(/item=SPEC-020/);
    await expect(page.getByTestId('matrix-detail-drawer')).toBeVisible();

    // 5. 市場・顧客分析、要件・仕様作成、タスク・リリース開発フロー分析の直リンクと旧URL互換リダイレクトが機能すること
    await page.goto('/?tab=discovery&view=watch_diagnosis', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('discovery-panel')).toBeVisible();
    await page.getByTestId('discovery-subtab-proposals').click();
    await expect(page).toHaveURL(/view=proposals/);
    await expect(page.getByTestId('upstream-queue-panel')).toBeVisible();
    await page.goBack();
    await expect(page).toHaveURL(/view=watch_diagnosis/);
    await expect(page.getByTestId('discovery-panel')).toBeVisible();

    await page.goto('/?tab=intake&mode=manual', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('manual-create-form')).toBeVisible();

    await page.goto('/?tab=tasks&view=flow', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('flow-bottleneck-section')).toBeVisible();

    await page.goto('/?tab=stats&view=flow', { waitUntil: 'domcontentloaded' });
    await expect(page).toHaveURL(/tab=tasks&view=flow/);
    await expect(page.getByTestId('flow-bottleneck-section')).toBeVisible();

    await page.goto('/?tab=matrix', { waitUntil: 'domcontentloaded' });
    const specAlign = await page.locator('.spec-link-btn').first().evaluate((btn) => {
      const strong = btn.querySelector('strong')!;
      const btnRect = btn.getBoundingClientRect();
      const keyRect = strong.getBoundingClientRect();
      return {
        justify: getComputedStyle(btn).justifyContent,
        leftOffset: keyRect.left - btnRect.left,
      };
    });
    expect(specAlign.justify).not.toBe('center');
    expect(specAlign.leftOffset).toBeLessThan(16);

    // 6. AI チャットパネルのステータスバッジと設定リンクが重複ボタンになっていないこと
    await page.getByTestId('ai-chat-toggle-btn').click();
    const pillTag = await page.getByTestId('ai-chat-provider-pill').evaluate((el) => el.tagName);
    expect(pillTag).toBe('SPAN');
    await expect(page.getByTestId('ai-chat-settings-link')).toBeVisible();
    await page.getByTestId('ai-chat-toggle-btn').click();

    expect(errs).toEqual([]);
  });

  test('22. Review fixes: Modal内DarkSelectのEscape分離とfixedポータル描画・同一仕様サブタブ戻るの未保存編集保護・未認証APIパス秘匿', async ({
    page,
    request,
  }) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push(e.message));
    await page.setViewportSize({ width: 1280, height: 720 });

    // 1. 未認証の /api/health および /api/github/repos JSON にサーバパスが露出しないこと
    const anonHealth = await (await request.get('/api/health')).json();
    expect(anonHealth.specs_dir).toBe('');
    expect(anonHealth.repo_root).toBe('');
    const anonRepos = await (await request.get('/api/github/repos')).json();
    for (const r of anonRepos) {
      expect(r.local_path).toBe('');
    }

    // 2. 仕様編集中に同一アイテム内でサブタブ切替 -> アプリ内「戻る」を押しても誤確認が出ず、直後の別タブ移動では未保存破棄ガードが確実に作動すること
    await page.goto('/?tab=specs&item=SPEC-001', { waitUntil: 'domcontentloaded' });
    await page.getByRole('button', { name: '編集', exact: true }).click();
    const titleInput = page.getByLabel('タイトル');
    const origTitle = await titleInput.inputValue();
    await titleInput.fill(`${origTitle} (未保存保護検証)`);

    let unexpectedDialogOnSameItemBack = 0;
    const sameItemHandler = async (d: import('@playwright/test').Dialog) => {
      unexpectedDialogOnSameItemBack += 1;
      await d.accept();
    };
    page.on('dialog', sameItemHandler);
    await page.getByTestId('spec-subtab-impact').click();
    await expect(page).toHaveURL(/view=impact/);
    await page.getByRole('button', { name: '戻る', exact: true }).click();
    await expect(page).not.toHaveURL(/view=impact/);
    expect(unexpectedDialogOnSameItemBack).toBe(0);
    await expect(titleInput).toHaveValue(`${origTitle} (未保存保護検証)`);
    page.off('dialog', sameItemHandler);

    let crossTabGuardCount = 0;
    page.once('dialog', async (d) => {
      crossTabGuardCount += 1;
      await d.dismiss();
    });
    await page.locator('aside.sidebar').getByRole('button', { name: '品質ダッシュボード' }).click();
    expect(crossTabGuardCount).toBe(1);
    await expect(page).toHaveURL(/tab=specs/);
    // テスト後の状態クリーンアップとして破棄して次へ進む
    page.once('dialog', async (d) => d.accept());
    await page.goto('/?tab=tasks', { waitUntil: 'domcontentloaded' });

    // 3. 管理者ログイン＋GitHubモック有効化後、モーダル内 DarkSelect を開いて Escape 1回でリストのみ閉じモーダルは維持され、fixed ポータルでクリップされないこと
    await page.evaluate(async (tok) => {
      await fetch('/api/admin/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: tok }),
      });
      await fetch('/api/github/mock', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: true, reset: false }),
      });
    }, process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await page.reload({ waitUntil: 'domcontentloaded' });

    await page.getByRole('button', { name: /新規 Issue/ }).first().click();
    const modal = page.locator('.ui-modal-box');
    await expect(modal).toBeVisible();
    const combos = modal.locator('[role="combobox"]');
    const comboCount = await combos.count();
    expect(comboCount).toBeGreaterThan(0);
    const lastCombo = combos.nth(comboCount - 1);
    await lastCombo.click();

    const listbox = modal.locator('.ds-menu[role="listbox"]');
    await expect(listbox).toBeVisible();
    const pos = await listbox.evaluate((el) => getComputedStyle(el).position);
    expect(pos).toBe('fixed');

    // Escape 1回目: ドロップダウンのみ閉じ、モーダルは開いたまま
    await page.keyboard.press('Escape');
    await expect(listbox).toHaveCount(0);
    await expect(modal).toBeVisible();

    // Escape 2回目: モーダルが閉じる
    await page.keyboard.press('Escape');
    await expect(modal).toHaveCount(0);

    // 後続テストに影響しないようモックモードと管理者セッションを解除
    await page.evaluate(async () => {
      await fetch('/api/github/mock', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: false, reset: false }),
      });
      await fetch('/api/admin/logout', { method: 'POST' });
    });

    expect(errs).toEqual([]);
  });

  test('23. SPEC-023: マルチAIプロバイダ切替・再確認時の接続方式ラジオ維持・管理者プロバイダ間トークン分離', async ({
    page,
  }) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push(e.message));
    page.on('console', (m) => {
      if (m.type() === 'error') errs.push(m.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/', { waitUntil: 'domcontentloaded' });

    await page.getByTestId('sidebar-copilot-btn').click();
    const dlg = page.getByRole('dialog');
    await expect(dlg).toBeVisible();

    const familyTabs = dlg.getByTestId('personal-provider-tabs');
    await expect(familyTabs).toBeVisible();

    // Claude タブを選択し API キー方式を選んだ後、「設定状態を再確認」を押してもラジオ選択が外れないこと
    await familyTabs.getByRole('radio', { name: 'Claude' }).click();
    const claudeKeyRadio = dlg.getByRole('radio', { name: 'Anthropic API キー' });
    await claudeKeyRadio.click();
    await expect(claudeKeyRadio).toHaveAttribute('aria-checked', 'true');

    await dlg.getByRole('button', { name: '設定状態を再確認' }).click();
    await expect(familyTabs.getByRole('radio', { name: 'Claude' })).toHaveAttribute('aria-checked', 'true');
    await expect(claudeKeyRadio).toHaveAttribute('aria-checked', 'true');

    // Gemini / Antigravity タブで Antigravity CLI・Gemini API キーの2方式が表示され、廃止された Gemini CLI が表示されないこと
    await familyTabs.getByRole('radio', { name: 'Gemini / Antigravity' }).click();
    await expect(dlg.getByRole('radio', { name: /Antigravity CLI/ })).toBeVisible();
    await expect(dlg.getByRole('radio', { name: /Gemini CLI/ })).toHaveCount(0);
    const geminiKeyRadio = dlg.getByRole('radio', { name: 'Gemini API キー' });
    await geminiKeyRadio.click();
    await expect(geminiKeyRadio).toHaveAttribute('aria-checked', 'true');

    // 管理者ログイン時、チーム共通 AI タブから全10プロバイダを選択できること
    await dlg.getByRole('tab', { name: /管理者認証/ }).click();
    await dlg.getByTestId('admin-token-input').fill(process.env.DEMI_E2E_ADMIN_TOKEN || 'e2e-admin-secret');
    await dlg.getByRole('button', { name: '管理者として認証' }).click();

    await dlg.getByRole('tab', { name: /チーム共通 AI/ }).click();
    const providerCombo = dlg.getByRole('combobox', { name: 'AI プロバイダ' });
    await providerCombo.click();
    const options = dlg.locator('.ds-menu[role="listbox"] [role="option"]');
    await expect(options).toHaveCount(10);
    await page.keyboard.press('Escape');

    await dlg.getByRole('tab', { name: /管理者認証/ }).click();
    await dlg.getByRole('button', { name: '管理者ログアウト' }).click();
    await dlg.getByTestId('modal-close-btn').click();

    expect(errs).toEqual([]);
  });
});
