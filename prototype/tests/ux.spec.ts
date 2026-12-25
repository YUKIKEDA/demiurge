import { test, expect } from "@playwright/test";
test.beforeEach(async ({ page }) => {
  await page.goto("/");
  await expect(page.locator("h1")).toContainText("今日は");
});
test("相談、差し戻し、修正、引き継ぎ、回答待ち、再開、受入", async ({
  page: p,
}) => {
  const click = (name: string) =>
    p.getByRole("button", { name, exact: true }).click();
  await p.getByLabel("新しい相談").fill("検証済みを信用できない");
  await click("相談を送信");
  await click("変更内容");
  await click("差し戻す");
  await p
    .getByPlaceholder("修正してほしい点と理由")
    .fill("旧版の成功を流用しないため");
  await click("記録して修正する");
  await p
    .locator("dialog[open] textarea")
    .first()
    .fill("対象版と実行結果を照合する。");
  await click("下書きを保存");
  await click("レビューに提出");
  await click("v2 を承認");
  await click("承認して実装へ");
  await p.getByLabel("実装エージェント").selectOption("Codex");
  await click("模擬実装を開始");
  await click("一時停止");
  await click("再開");
  await click("ホーム");
  await p.getByText("エージェントからの質問", { exact: true }).click();
  await click("確認して再開");
  await expect(p.locator("article")).toContainText("1 / 7 合格");
  await p.reload();
  await expect(p.locator("article")).toContainText("1 / 7 合格");
  await p.getByText("B　解除時間の確認").click();
  await expect(p.getByText("実行記録なし。", { exact: false })).toBeVisible();
  await p
    .getByLabel("比較ケース")
    .selectOption({ label: "仕様単位の成功だけ" });
  await expect(p.locator(".compare")).toContainText("0 / 2");
  await click("残りの条件を模擬検証");
  await click("実装を受け入れる");
  await expect(p.locator("article")).toContainText("未評価");
  await click("履歴");
  await expect(p.locator("article")).toContainText(
    "旧版の成功を流用しないため",
  );
});
test("新規ドラフト、体験メモ、初期化", async ({ page: p }) => {
  await p.getByLabel("新しい相談").fill("通知を整理したい");
  await p.getByLabel("新しい相談").press("Enter");
  await p.getByLabel("相談を続ける").fill("質問だけを通知する");
  await p.getByLabel("相談を続ける").press("Enter");
  await expect(p.locator("article")).toContainText("質問だけを通知する");
  await p.getByRole("button", { name: "体験メモ" }).click();
  await p
    .getByPlaceholder("ここで何をしたかったですか？")
    .fill("仕様を読みたい");
  await p.getByText("メモを保存").click();
  await p.getByText("設定", { exact: true }).click();
  await p.getByText("サンプルを初期化").click();
  await p.getByText("初期化する").click();
  await expect(p.locator("main")).not.toContainText("通知を整理したい");
  await expect(p.locator("aside")).toContainText("体験メモ (1)");
});
test("画面幅、検索、成果と仕様適合", async ({ page: p }) => {
  for (const width of [1366, 1050, 960, 768, 390]) {
    await p.setViewportSize({ width, height: 800 });
    await expect
      .poll(() =>
        p.locator("main").evaluate((e) => e.scrollWidth - e.clientWidth),
      )
      .toBe(0);
  }
  await p.keyboard.press("Control+k");
  await p.getByPlaceholder("活動名・仕様・IDを検索").fill("CHANGE-003");
  await p.locator("dialog[open] .item").click();
  await p.getByText("検証", { exact: true }).click();
  await expect(p.locator("article")).toContainText("2 / 2 合格");
  await expect(p.locator("article")).toContainText("業務目標は未達");
  await p.getByLabel("テーマ切替").click();
  await expect(p.locator(".shell")).toHaveClass(/dark/);
});
