import { test, expect } from "@playwright/test";

test("単一HTMLを外部通信・ストレージなしで操作できる", async ({ page, request }) => {
  const html = await (await request.get("/")).text();
  expect(html).not.toMatch(/<script[^>]+(type="module"|src=)/);
  await page.route("**/*", route => route.abort());
  await page.setContent('<iframe sandbox="allow-scripts" width="1200" height="760"></iframe>');
  await page.locator("iframe").evaluate((frame, src) => {
    (frame as HTMLIFrameElement).srcdoc = src;
  }, html);
  const app = page.frameLocator("iframe");
  await expect(app.locator("h1")).toContainText("今日は");
  await expect(app.locator("#startup")).toHaveCount(0);
  await app.getByText("仕様変更の承認", { exact: true }).click();
  await expect(app.locator("h1")).toContainText("検証済み判定");
});

test("スクリプトを実行できない場合も開き方を表示する", async ({ browser, baseURL }) => {
  const page = await browser.newPage({ javaScriptEnabled: false });
  await page.goto(baseURL!);
  await expect(page.locator("#startup")).toContainText("ダウンロード");
  await page.close();
});
