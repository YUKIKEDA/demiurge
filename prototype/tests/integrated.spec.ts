import { test, expect } from "@playwright/test";
test.beforeEach(async ({ page }) => {
  await page.goto("/");
});
test("定義とQの往復・引用・模擬を隔離", async ({ page: p }) => {
  await expect(p.locator("tr.data")).toHaveCount(28);
  await p.getByText("仕様を展開").click();
  await expect(p.locator("tr.data")).toHaveCount(65);
  await p.getByPlaceholder(/目的・仕様/).fill("Q43");
  await expect(p.locator("tr.data")).toHaveCount(3);
  await p.getByText("関係図", { exact: true }).first().click();
  await p.locator(".node").filter({ hasText: "Q43" }).dblclick();
  await p.getByRole("button", { name: "SP-19a 条件ごとの仕様適合 ↗" }).click();
  await expect(p.locator("article")).toContainText("E03");
  await p
    .locator("article h2")
    .evaluate((el) => window.getSelection()?.selectAllChildren(el));
  await p.getByText("引用して変更を相談").click();
  await p.getByText(/選択範囲を引用/).click();
  await p.getByText("相談を開始 →").click();
  await expect(p.locator("h1")).toContainText("未確認");
  await p.getByText("品質", { exact: true }).click();
  await expect(p.locator("main")).toContainText("42秒");
});
test("本人の判断から成果・改善まで同じ活動で進む", async ({ page: p }) => {
  p.setDefaultTimeout(3200);
  const click = (t: string) => p.getByText(t, { exact: true }).first().click();
  await click("新しく相談");
  await p.locator("dialog textarea").fill("検証済みを信用できない");
  await click("相談を開始 →");
  await click("代案");
  await click("差分と影響を確認 →");
  await expect(p.getByRole("button", { name: "r1 を承認" })).toBeDisabled();
  await p.getByPlaceholder(/判断の補足/).fill("未確認を隠さない");
  await click("差し戻す");
  await click("推奨");
  await click("置き換える");
  const ac = p.getByLabel(/AC-19b/);
  await ac.fill((await ac.inputValue()) + " 根拠を表示。");
  await click("仕様書に戻る ↗");
  await click("CHANGE-001");
  await expect(ac).toHaveValue(/根拠を表示。/);
  await click("差分と影響を確認 →");
  await click("r2 を承認");
  await click("実装を開始");
  await click("一時停止");
  await click("再開");
  await click("次の処理へ →");
  await p.locator("article select").selectOption("Claude");
  await p.reload();
  await p.getByRole("button", { name: /受信箱/ }).click();
  await p.locator(".list").first().click();
  await expect(p.locator("article select")).toHaveValue("Claude");
  await click("緩和案の差分を見る");
  await click("範囲外を却下して再生成");
  await click("差分を確認して検証へ");
  await expect(p.locator("h2").first()).toContainText("1/2");
  await expect(p.locator(".result").last()).toContainText("未確認");
  await click("Bを失敗させる");
  await click("版変更・設計の切断を試す");
  await click("設計参照を外す");
  await expect(p.locator(".result").last()).toContainText("不適合");
  await click("Bを合格させる");
  await click("試験例の B を30分に変更");
  await expect(p.locator("h2").first()).toContainText("0/2");
  await click("対象違い・静的確認・未実施を試す");
  await p.locator("article select").last().selectOption("別PR成功");
  await click("記録する");
  await expect(p.getByText("受入判断へ →")).toBeDisabled();
  await click("Aを合格させる");
  await click("Bを合格させる");
  await click("受入判断へ →");
  await p.getByPlaceholder(/受入または/).fill("条件を確認");
  await click("受け入れる");
  await expect(p.locator("h2").first()).toContainText("未評価");
  await p.getByPlaceholder(/観察した人/).fill("Bの不足を見抜けず");
  await click("未達を記録");
  await p.getByPlaceholder(/仮説/).fill("不足を明示する");
  await click("改善活動を起票");
  await expect(p.locator("main")).toContainText("CHANGE-002");
  await click("← 起点 CHANGE-001");
  await expect(p.locator("main")).toContainText("成果 未達");
  await click("仕様書に戻る ↗");
  await expect(p.locator("article")).toContainText("根拠を表示。");
});
test("ストレージのない単一HTMLでも動作", async ({ page: p, request }) => {
  const html = await (await request.get("/")).text();
  expect(html).not.toMatch(/<script[^>]+(type="module"|src=)/);
  await p.route("**/*", (r) => r.abort());
  await p.setContent(
    '<iframe sandbox="allow-scripts" width="1200" height="760"></iframe>',
  );
  await p
    .locator("iframe")
    .evaluate((f: HTMLIFrameElement, s) => (f.srcdoc = s), html);
  const app = p.frameLocator("iframe");
  await app.getByText(/CHANGE-001 を始める/).click();
  await expect(app.locator("main")).toContainText("検証済みを信用できない");
  for (const t of ["代案", "推奨", "置き換える", "差分と影響を確認 →"])
    await app.getByText(t, { exact: true }).click();
  await expect(app.getByRole("button", { name: "r1 を承認" })).toBeEnabled();
});
test("同一仕様を並行編集し、関係の追加・競合・復元を確認", async ({
  page: p,
}) => {
  p.setDefaultTimeout(4500);
  const click = (t: string) => p.getByText(t, { exact: true }).first().click();
  await p.getByText(/CHANGE-001 を始める/).click();
  await click("推奨");
  await p.getByLabel(/AC-19b/).fill("別案。Bが不明なら未確認");
  await click("差分と影響を確認 →");
  await click("新しく相談");
  await p.locator("dialog textarea").fill("検証済みを信用できない");
  await click("相談を開始 →");
  await p.getByText(/操作・要件・影響先/).click();
  await p.getByLabel("影響先", { exact: true }).selectOption("22b");
  await click("関係を追加");
  await click("推奨");
  await click("差分と影響を確認 →");
  await click("r1 を承認");
  await click("CHANGE-001");
  await expect(p.getByRole("button", { name: "r1 を承認" })).toBeDisabled();
  await click("最新の基準で再提案");
  await click("差分と影響を確認 →");
  await click("r2 を承認");
  await click("CHANGE-002");
  await expect(p.locator("main")).toContainText("旧版です");
  await click("保存");
  const [download] = await Promise.all([
    p.waitForEvent("download"),
    click("作業を JSON に保存"),
  ]);
  const path = await download.path();
  await p.evaluate(() => localStorage.clear());
  await p.reload();
  await click("保存");
  await p.locator("input[type=file]").setInputFiles(path!);
  await click("置き換える");
  await expect(p.locator("main")).toContainText("復元しました。活動 2 件");
  await click("CHANGE-001");
  await click("仕様書に戻る ↗");
  await expect(p.locator(".accent")).toContainText("別案。Bが不明なら未確認");
});
