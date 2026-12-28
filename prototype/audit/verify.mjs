import { chromium } from "playwright";
import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_PATH ?? "/usr/bin/chromium",
  args: ["--no-sandbox"],
});
try {
  const p = await browser.newPage({ viewport: { width: 1440, height: 960 } });
  const errors = [];
  p.on("pageerror", (e) => errors.push(e.message));
  await p.route("**/*", (r) => r.abort());
  await p.setContent(await readFile("audit/Demiurge-Audit.html", "utf8"));
  const n = () => p.locator("#all tbody tr:visible").count();
  assert.equal(await n(), 165);
  await p.screenshot({ path: "/tmp/daudit.png" });
  await p.fill("input", "Q16");
  assert.equal(await n(), 1);
  await p.fill("input", "");
  await p.selectOption('select[aria-label="判定"]', "矛盾");
  assert.equal(await n(), 3);
  await p.getByText("解除", { exact: true }).click();
  await p.waitForTimeout(100);
  assert.equal(await n(), 165);
  await p.selectOption('select[aria-label="領域"]', "Round 13　構造と探索");
  assert.equal(await n(), 8);
  assert.equal(errors.length, 0);
  console.log("report verified");
} finally {
  await browser.close();
}
