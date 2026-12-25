import { test, expect } from "@playwright/test";
test("正本の判断から仕様に戻り、関係を調べる", async ({ page: p }) => {
  await p.goto("/");
  await p.getByText("プロダクトを開く").click();
  await p.locator(".strip").getByText("意思決定").click();
  await expect(p.locator(".paper .ref")).toHaveCount(147);
  await p.getByPlaceholder("Q番号・判断・背景を検索").fill("総合スコア");
  await p.locator(".paper .ref").click();
  await expect(p.locator(".paper")).toContainText(
    "総合点が重大な未検証を隠し得る",
  );
  await p.locator(".paper").getByText("検証済みの判定").click();
  await p.getByText("関係図", { exact: true }).click();
  await p.getByLabel("未検証のみ").check();
  await expect(p.locator(".path")).toHaveCount(2);
  await p.getByText("変更の影響").click();
  await p.locator(".impact").first().getByText("AC-3").click();
  await p.getByText("ここを相談").click();
  await p.getByLabel("AIに相談").fill("まだ実現できていないことは？");
  await p.getByLabel("AIに相談").press("Enter");
  await expect(p.locator(".conversation")).toContainText("未実装は");
  await p.keyboard.press("Control+k");
  await p.getByPlaceholder("活動名・仕様・IDを検索").fill("Q64");
  await p.locator("dialog .item").click();
  await expect(p.locator("h1")).toContainText("委任権限");
});
test("手編集、保留、再開と活動への引き渡し", async ({ page: p }) => {
  await p.goto("/#product");
  await p.getByText("Grilling", { exact: true }).click();
  await p.getByText(/保留$/).first().click();
  await p.getByText("未回答に推奨案を一括採用").click();
  await expect(p.locator(".side")).toContainText("保留");
  await p.getByLabel("仕様案", { exact: true }).fill("変更後は再検証を求める");
  await p.getByLabel("自由回答1").fill("根拠を残す");
  await p.locator(".explorer").getByText("仕様管理").click();
  await p.locator(".strip").getByText("検証済みの判定").click();
  await p.reload();
  await expect(p.getByLabel("仕様案", { exact: true })).toHaveValue(
    "変更後は再検証を求める",
  );
  await p.getByText("変更案を作成", { exact: true }).click();
  await expect(p.locator("article")).toContainText("変更後は再検証を求める");
  await p.getByRole("button", { name: "プロダクト", exact: true }).click();
  await p.getByText("文書", { exact: true }).click();
  await expect(p.locator(".paper")).toContainText("直接の根拠がない条件");
  await expect(p.locator(".paper")).toContainText("CHANGE-004");
});

test("引用、読んでいた位置、狭い画面のツリー", async ({ page: p }) => {
  await p.goto("/#product");
  await p.locator(".inner p").first().click({ clickCount: 3 });
  await expect(p.locator(".quote")).toContainText("未確認");
  const paper = p.locator(".paper");
  await paper.evaluate((e) => (e.scrollTop = 250));
  await expect.poll(() => paper.evaluate((e) => e.scrollTop)).toBe(250);
  await p.locator(".strip").getByText("意思決定").click();
  await p.locator(".strip").getByText("検証済みの判定").click();
  await expect.poll(() => paper.evaluate((e) => e.scrollTop)).toBe(250);
  await p.setViewportSize({ width: 390, height: 800 });
  await p.locator(".explorer").getByText("仕様管理").click();
  await expect(p.locator(".explorer")).toHaveCount(0);
  await p.getByText("Grilling", { exact: true }).click();
  await expect(p.getByLabel("仕様案", { exact: true })).toBeVisible();
  await expect
    .poll(() =>
      p.locator(".panes").evaluate((e) => e.scrollWidth - e.clientWidth),
    )
    .toBe(0);
});
