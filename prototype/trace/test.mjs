import { chromium } from "playwright";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
const b = await chromium.launch({
  executablePath: process.env.CHROMIUM_PATH ?? "/usr/bin/chromium",
  args: ["--no-sandbox"],
});
try {
  const p = await b.newPage({ viewport: { width: 1600, height: 960 } });
  const errors = [];
  p.on("pageerror", (e) => {
    errors.push(e);
    console.error(e);
  });
  p.setDefaultTimeout(3500);
  await p.route("**/*", (route) => route.abort());
  await p.setContent(await readFile("dist/Demiurge-Trace.html", "utf8"));
  await p.waitForTimeout(300);
  if (process.env.SHOT) await p.screenshot({ path: process.env.SHOT });
  const count = () => p.locator("tbody tr[id]").count();
  assert.equal(await count(), 720);
  await p.locator("#S-011").click();
  assert.match(await p.locator("#detail").innerText(), /受入条件/);
  await p.locator(".node").filter({ hasText: "D-" }).first().click();
  await p.locator("#reverse").click();
  assert.ok((await count()) > 1 && (await count()) < 720);
  await p.locator("#back").click();
  assert.equal(await count(), 720);
  await p.locator("#edit").click();
  await p.locator("#add").click();
  assert.match(await p.locator("#S-011").innerText(), /\*/);
  await p.locator("#undo").click();
  assert.doesNotMatch(await p.locator("#S-011").innerText(), /\*/);
  await p.locator("#search").fill("S-720");
  assert.equal(await count(), 1);
  await p.locator("#clear").click();
  await p.locator("#state").selectOption("2");
  assert.ok((await count()) > 50);
  assert.equal(await p.locator("td .status.old").count(), await count());
  await p.locator("#sources").click();
  await p.locator("#query").fill("Q25");
  assert.equal(await p.locator("li").count(), 1);
  await p.locator("#close").click();
  await p.locator("[data-mode=network]").click();
  await p.locator("#plus").click();
  await p.locator("[data-mode=matrix]").click();
  await p.locator("th").first().click();
  assert.equal(errors.length, 0);
  console.log("trace checks passed");
} finally {
  await b.close();
}
