// Audit observations only. The existing test.mjs exercises the other Trace controls.
import { chromium } from "playwright";
import { readFile } from "node:fs/promises";
import { createHash } from "node:crypto";
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_PATH ?? "/usr/bin/chromium",
  args: ["--no-sandbox"],
});
try {
  const page = await browser.newPage({
    viewport: { width: 1600, height: 960 },
  });
  await page.route("**/*", (route) => route.abort());
  const html = await readFile(
    process.argv[2] ?? "dist/Demiurge-Trace.html",
    "utf8",
  );
  console.log(
    "Trace",
    createHash("sha256").update(html).digest("hex"),
    browser.version(),
  );
  await page.setContent(html);
  const click = (id) => page.locator("#" + id).click({ timeout: 4000 });
  const text = (id) => page.locator("#" + id).innerText();
  const state = async () =>
    console.log(
      await text("S-011"),
      (await text("issues")).replaceAll("\n", " "),
    );
  console.log("rows", await page.locator("tbody tr").count());
  await page.locator("#tree button").nth(5).click();
  console.log("FR-05", await text("count"), await text("scope"));
  await page.locator("tbody tr").first().click();
  await click("evidence");
  console.log("FR-05 detail", (await text("content")).slice(0, 110));
  await click("close");
  await click("clear");
  await click("S-011");
  await state();
  await click("edit");
  await page.locator("[data-remove]").first().click();
  await state();
  await click("evidence");
  console.log((await text("content")).split("試験　").pop());
  await click("close");
  await page.selectOption("#state", "1");
  console.log(
    "S-011 under failure filter",
    await page.locator("#S-011").count(),
  );
  await page.selectOption("#state", "0");
  await click("undo");
  await state();
  await click("edit");
  await click("add");
  console.log("draft", await text("S-011"));
  await page.goto("about:blank");
  await page.setContent(html);
  console.log("reopened", await text("S-011"));
  await click("sources");
  console.log("decisions", await page.locator("#decisions li").count());
  for (const q of ["Q147", "Q148", "Q165"]) {
    await page.fill("#query", q);
    console.log(q, await page.locator("#decisions li").count());
  }
} finally {
  await browser.close();
}
