import { test, expect } from "@playwright/test";
test.beforeEach(async ({ page }) => {
  await page.goto("/");
});
test("最初に構造が見え、フローから実装と検証へ進んで逆引きできる", async ({
  page: p,
}) => {
  const main = p.locator("main");
  await expect(main.locator(".goalHead")).toHaveCount(3);
  await expect(main.locator(".feature")).toHaveCount(6);
  await expect(main.locator(".leaf")).toHaveCount(12);
  await expect(main.locator(".legend")).toContainText("21/36");
  await main.getByText("検証の根拠をたどる", { exact: true }).click();
  await expect(p.locator("button.step")).toHaveCount(3);
  await expect(main).toContainText("該当版の記録がない");
  await main.getByText("対象版を切り替える").click();
  await expect(main).toContainText("旧版の合格を新版に流用しない");
  await expect(main).toContainText("v1 の実行記録なし");
  await main.locator("nav").getByText("仕様適合の検証").click();
  await expect(main).toContainText("成果は未評価");
  await p.getByText("実装別", { exact: true }).click();
  await main.getByText(/evidence.go#Step15/).click();
  await expect(main.locator("nav")).toContainText("実現できたかを確かめる");
  await main.getByText("フロー全体へ").click();
  await main.locator(".record").last().click();
  await expect(p.locator("h1")).toHaveText("変更の影響を確認する");
});
test("絞り込み、選択範囲の検索と相談", async ({ page: p }) => {
  await p.locator(".legend").getByText("失敗").click();
  await expect(p.locator(".leaf")).toHaveCount(1);
  await p.locator(".leaf").click();
  await p.getByText("AIに相談").click();
  await p.getByText("失敗は？").click();
  await expect(p.locator(".messages")).toContainText("矛盾");
  await p.getByText("対象の条件を見る").click();
  await expect(p.locator(".detail")).toContainText("見落とした");
  await p.keyboard.press("Control+k");
  await p.getByPlaceholder("名前・操作・条件・ID で検索").fill("AC-15");
  await expect(p.locator(".results")).toContainText("一致する項目がありません");
  await p.locator("dialog input[type=checkbox]").uncheck();
  await expect(p.locator(".results")).toContainText("仕様適合の検証");
  await p.locator(".results button").click();
  await expect(p.locator("h1")).toContainText("S-15");
});
test("判断台帳と利用者別、未実装の検索", async ({ page: p }) => {
  await p.locator(".lens").last().click();
  await expect(p.locator("main .record")).toHaveCount(147);
  await p.locator(".ledger").fill("Q49");
  await p.locator("main .record").click();
  await expect(p.locator(".detail")).toContainText(
    "総合点が重大な未検証を隠し得る",
  );
  await p.getByText("利用者別", { exact: true }).click();
  await expect(p.locator("main")).toContainText("評価者");
  await p.locator(".search").click();
  await p.getByLabel("対象の種類").selectOption("フロー");
  await p.getByLabel("検索する状態").selectOption("未実装");
  await expect(p.locator(".results button")).toHaveCount(4);
});
test("配布版はストレージと外部通信なしで始められる", async ({
  page: p,
  request,
}) => {
  const html = await (await request.get("/")).text();
  expect(html).not.toMatch(/<script[^>]+(type="module"|src=)/);
  await p.route("**/*", (route) => route.abort());
  await p.setContent(
    '<iframe sandbox="allow-scripts" width="390" height="780"></iframe>',
  );
  await p.locator("iframe").evaluate((el, src) => {
    (el as HTMLIFrameElement).srcdoc = src;
  }, html);
  const app = p.frameLocator("iframe");
  await expect(app.locator("h1")).toHaveText("プロダクトマップ");
  await expect(app.locator("aside")).toHaveCount(0);
  await app.locator(".leaf").first().click();
  await expect(app.locator("button.step")).toHaveCount(3);
  await expect
    .poll(() =>
      app.locator("main").evaluate((e) => e.scrollWidth - e.clientWidth),
    )
    .toBe(0);
});
test("検索語で検証状態と種類を指定する", async ({ page: p }) => {
  await p.locator(".search").click();
  await p
    .getByPlaceholder("名前・操作・条件・ID で検索")
    .fill("仕様適合の検証に関する未検証の仕様");
  await expect(p.locator(".results .record")).toHaveCount(2);
  await expect(p.locator(".results")).toContainText("根拠の適用性を再評価する");
});
