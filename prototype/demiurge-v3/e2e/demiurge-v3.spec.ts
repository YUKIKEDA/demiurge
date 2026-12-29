import { expect, test } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { mkdirSync } from 'node:fs';

const SHOT_DIR = '/tmp/demiurge-v3-screenshots';
mkdirSync(SHOT_DIR, { recursive: true });

test.describe('Demiurge v3 E2E 完全検証（Q236 6領域骨格・Ant Design 6・AG Grid 37・React Flow 13・明暗WCAG 2.1 AA）', () => {
  test('1. 6領域骨格・11領域サイトマップ・列×接続線総合マップ(Q369)と6段階実現マトリクス(Q370)', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (err) => errors.push(err.message));
    page.on('console', (msg) => {
      if (msg.type() === 'error') errors.push(msg.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?page=product_map');

    // Verify all ten groups remain discoverable from the web header.
    await page.getByRole('button',{name:'操作一覧'}).click()
    await expect(page.locator('.action-results h3')).toHaveText(['ファイル','編集','表示','移動','作成','分析','変更','検証','AI','ヘルプ'])
    await page.getByLabel('操作を検索').fill('変更提案')
    await expect(page.locator('.action-results')).toContainText('変更提案')
    await page.keyboard.press('Escape')
    await expect(page.locator('h1')).toContainText('人間の意図を、検証可能なソフトウェアとして実現する');

    // Q361-D: Right inspector is initially closed on Product Map so full width is available
    await expect(page.getByLabel('選択対象インスペクター (Q239)')).toHaveCount(0);

    await page.screenshot({ path: `${SHOT_DIR}/01-product-map-hybrid-columns.png` });

    // Switch to Q370 6-Stage Realization Matrix
    await page.getByLabel('マップのその他の操作').click();
    await page.getByText('6段階実現状況マトリクス').click();
    await expect(page.getByLabel('Q370 定義・設計・実装・検証・提供・成果の6段階実現マトリクス')).toContainText('SP-01a');
    await page.screenshot({ path: `${SHOT_DIR}/02-six-stage-matrix.png` });

    // Verify zero horizontal overflow
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
    expect(overflow).toBe(false);
    expect(errors).toEqual([]);
  });

  test('2. 本格ライブラリ検証①: AG Grid Community v37 一覧表 (Q211/Q260) — TSV一括貼付・520件規模試験・Undo復元', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (err) => errors.push(err.message));
    page.on('console', (msg) => {
      if (msg.type() === 'error') errors.push(msg.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?page=specifications_list&mode=grid');

    await expect(page.locator('.ag-root-wrapper')).toBeVisible();
    await expect(page.getByText('AG Grid Community v37 (65行)')).toBeVisible();
    await page.screenshot({ path: `${SHOT_DIR}/03-ag-grid-spreadsheet.png` });

    // TSV bulk paste & Undo
    await page.getByRole('button', { name: /Excel \/ TSV 一括貼付/ }).click();
    await page.getByRole('button', { name: '一括取り込み実行' }).click();
    await expect(page.getByText('AG Grid Community v37 (66行)')).toBeVisible();

    await page.getByRole('button', { name: '編集を取り消す' }).click();
    await expect(page.getByText('AG Grid Community v37 (65行)')).toBeVisible();

    // Scale mode 520 specs in AG Grid
    await page.getByRole('button', { name: /製品定義: 65仕様/ }).click();
    await expect(page.getByText('AG Grid Community v37 (520行)')).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('3. 本格ライブラリ検証②: React Flow v13 + Dagre v3 ノードグラフ (Q214-C/Q259/Q265) と Q166 非スコープ衝突警告', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (err) => errors.push(err.message));
    page.on('console', (msg) => {
      if (msg.type() === 'error') errors.push(msg.text());
    });

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?page=module_mapping&mode=graph');
    await page.getByText("要望・仕様と実装の関連グラフを開く").click();

    await expect(page.locator('.react-flow')).toBeVisible();
    await expect(page.locator('.react-flow__minimap')).toBeVisible();

    // Add unstructured hypothesis node triggering Q166 IDE non-scope conflict warning
    await page.getByRole('button', { name: /未整理の課題・仮説ノード追加/ }).click();
    await page.getByLabel('仮説タイトル').fill('Demiurge内にソースコード編集IDEを内蔵したい');
    await page.getByLabel('仮説メモ').fill('コードエディタとデバッガを同梱する案');
    await page.getByRole('button', { name: /仮説ノードを追加して既存要望・判断と照合/ }).click();

    await expect(page.getByText(/Q166・Q197 非スコープ衝突警告/)).toBeVisible();
    await page.screenshot({ path: `${SHOT_DIR}/04-react-flow-dagre-lod.png` });

    expect(errors).toEqual([]);
  });

  test('4. 体験価値7レーン重ね合わせフロー (Q266) と 仮想ステップ体験プレイヤー (Q267)', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (err) => errors.push(err.message));

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?page=flow_seven_lanes&mode=flow');

    await expect(page.getByText(/体験価値7レーン重ね合わせフロー/)).toBeVisible();
    await expect(page.locator('.demi-seven-lane-table')).toContainText('① ユーザー目的');
    await expect(page.locator('.demi-seven-lane-table')).toContainText('⑦ 検証状況・成果達成');
    await page.screenshot({ path: `${SHOT_DIR}/05-seven-lane-experience-flow.png` });

    await page.getByText('2. 仮想ステップ体験再生 (Q267)').click();
    await expect(page.getByText(/仮想ステップ体験ウォークスルー/)).toBeVisible();
    await page.getByRole('button', { name: '次の手順へ進む' }).click();
    await expect(page.getByText(/現在のステップ 2 \//)).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('5. Grilling 3カラム専用画面 (Q300/Q341): 原文AA図表示・Q365回答・派生分岐統合・仮想全体適用(Q321)', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (err) => errors.push(err.message));

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?page=grilling_workspace&kind=decision&id=Q236');

    // Verify Q236 verbatim AA diagram is rendered inside the 3-column Grilling workspace!
    await expect(page.locator('.demi-aa-pre')).toContainText('ファイル  編集  表示  移動  作成  分析');
    await page.screenshot({ path: `${SHOT_DIR}/06-grilling-three-col-aa.png` });

    // Switch to pending Q365 and adopt with supplement without polluting Q366
    await page.getByRole('button', { name: /Q365/ }).first().click();
    await page.getByLabel('質問への補足・条件').fill('初期表示は列構造×接続線ハイブリッドとし右ペインは閉じる');
    await page.getByRole('button', { name: '推奨案を採用' }).click();

    // Activate Q321 Product-Wide Virtual Preview
    await page.getByRole('button', { name: /製品全体へ仮想適用プレビュー/ }).click();
    await expect(page.getByText(/製品全体への仮想変更プレビュー適用中/)).toBeVisible();

    expect(errors).toEqual([]);
  });

  test('6. 変更提案7タブ・3区分維持契約(Q316/Q318)・画面2分割(Q242)・下部横断補助パネル(Q241)', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (err) => errors.push(err.message));

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/?page=change_proposals');

    await expect(page.getByText('＋ 今回変更するもの (Q318)')).toBeVisible();
    await expect(page.getByText('＝ 今回維持するもの (回帰保護)')).toBeVisible();
    await expect(page.getByText('× 変更を許可していないもの (禁止)')).toBeVisible();

    // Open Bottom Auxiliary Panel (Q241) and Split View (Q242)
    await page.getByRole('button', { name: /問題一覧/ }).click();
    await expect(page.getByLabel('下部横断補助パネル (Q241)')).toContainText('SP-19c');
    await page.getByRole('button', { name: '左右に並べる' }).click();
    await page.getByRole('menuitem',{name:'プロダクト概要'}).click();
    await expect(page.locator('.demi-split-secondary').nth(1)).toContainText('プロダクトの存在目的');

    await page.screenshot({ path: `${SHOT_DIR}/07-change-proposal-7tab-split.png` });
    expect(errors).toEqual([]);
  });

  test('7. 明暗両テーマの WCAG 2.1 AA 自動監査 (違反ゼロ) と モバイル 390x844 横溢れゼロ', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto('/?page=quality_gates');

    const lightScan = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
      .analyze();
    expect(lightScan.violations).toEqual([]);

    // Switch to Dark theme
    await page.getByRole('switch', { name: 'テーマ切替' }).click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await page.waitForTimeout(300);
    await page.screenshot({ path: `${SHOT_DIR}/08-dark-theme-quality-gate.png` });

    const darkScan = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
      .analyze();
    expect(darkScan.violations).toEqual([]);

    // Mobile 390x844 zero horizontal overflow check
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/?page=product_map');
    const mobileOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth
    );
    expect(mobileOverflow).toBe(false);
  });
});
