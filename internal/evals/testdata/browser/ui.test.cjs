// Run through `go test ./internal/evals`, which serves a fixture history.
const { test, before, after } = require("node:test");
const assert = require("node:assert/strict");
const { chromium } = require("playwright");
const base = process.env.EVALS_URL;
let browser, runs;
before(async () => {
  browser = await chromium.launch();
  const api = await (await fetch(base + "api", { headers: { "X-Factory": "local" } })).json();
  runs = Object.fromEntries(Object.entries(api.Sources).map(([key, r]) => [r.Issue, key]));
});
after(() => browser?.close());
async function open(hash = "", width = 1280) {
  const page = await browser.newPage({ viewport: { width, height: 800 } });
  page.problems = [];
  page.on("pageerror", (e) => page.problems.push(e.message));
  page.on("dialog", (d) => {
    page.problems.push(d.message());
    d.dismiss();
  });
  await page.goto(base + hash);
  await page.waitForSelector("h1");
  return page;
}
async function saveSet(page, name, checks = "Review") {
  await page.locator('.tray [data-do="save"]').click();
  for (const box of await page.locator("textarea").all()) await box.fill(checks);
  await page.locator("#name").fill(name);
  await page.locator('[data-do="freeze"]').click();
  await page.waitForSelector(`h1:text-is("${name}")`);
}

test("a selected whole run blocks its sessions, and the server accepts the set", async () => {
  const page = await open(`#trace?id=${runs[19]}.0`);
  await page.locator('[data-do="wholeRun"]').click();
  await page.locator('[data-do="go:home"]').first().click();
  await page.locator('[data-do="stage:review"]').first().click();
  for (const i of [0, 2]) assert.ok(await page.locator(`[data-pick="${runs[19]}.${i}"]`).isDisabled());
  assert.match(await page.locator(".tray").innerText(), /1 case selected/);
  await saveSet(page, "Whole run");
  assert.deepEqual(page.problems, []);
});

test("a session without a matching result links to history and can be frozen for import", async () => {
  const page = await open(`#trace?id=${runs[18]}.0`);
  const detail = await page.locator(".detail").innerText();
  assert.match(detail, /No matching result comment/);
  await page.locator('.dcontent [data-do="detail:History"]').click();
  assert.ok(await page.locator(".dcontent summary", { hasText: "Comments" }).isVisible());
  await page.locator('[data-do="detail:Result"]').click();
  assert.doesNotMatch(await page.locator(".tl-foot").innerText(), /Grade the whole run/);
  await page.locator('.detail [data-do="importCase"]').click();
  assert.match(await page.locator(".tray").innerText(), /1 for import only/);
  await saveSet(page, "Import only", "Implementation");
  assert.match(await page.locator(".phead .btn.primary").innerText(), /Compare revisions/);
  assert.equal(await page.locator('[data-do="grade"]').count(), 0);
  assert.deepEqual(page.problems, []);
});

test("reloading history drops selections of a recaptured run", async () => {
  const page = await open("#stage?id=review");
  await page.locator(`[data-pick="${runs[19]}.0"]`).check();
  // A recapture of an unpinned run gives it a new source key.
  await page.route("**/api", async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    body.Sources.recaptured = body.Sources[runs[19]];
    delete body.Sources[runs[19]];
    for (const [k, v] of Object.entries(body.Current)) if (v === runs[19]) body.Current[k] = "recaptured";
    for (const set of Object.values(body.Sets))
      for (const c of set.Cases) if (c.Source === runs[19]) c.Source = "recaptured";
    await route.fulfill({ response: res, json: body });
  });
  await page.locator('[data-do="go:home"]').first().click();
  await page.locator('[data-do="capture"]').click();
  await page.locator('[data-do="reload"]').click();
  await page.waitForSelector("text=no longer in the history");
  await page.locator('[data-do="go:evals"]').click();
  assert.equal(await page.locator(".tray").count(), 0);
  assert.deepEqual(page.problems, []);
});

test("on a 320px phone the selection bar fits and a set can be created", async () => {
  const page = await open("#stage?id=review", 320);
  for (const i of [0, 2]) await page.locator(`[data-pick="${runs[19]}.${i}"]`).check();
  const boxes = await page
    .locator(".tray > *:visible")
    .evaluateAll((els) => els.map((e) => [e.getBoundingClientRect().left, e.getBoundingClientRect().right]));
  const clipped = await page
    .locator(".tray > *:visible")
    .evaluateAll((els) => els.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent));
  assert.deepEqual(clipped, []);
  for (let i = 1; i < boxes.length; i++)
    assert.ok(boxes[i - 1][1] <= boxes[i][0] + 1, `tray items ${i - 1} and ${i} overlap`);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
  await saveSet(page, "Narrow pair");
  assert.deepEqual(page.problems, []);
});

test("on a phone the inspected session's action stays below the header", async () => {
  const page = await open(`#trace?id=${runs[19]}.0`, 390);
  await page.locator(`[data-do="inspect:${runs[19]}.2"]`).click();
  assert.ok(await page.evaluate(() => scrollY > 0), "the detail panel was not revealed");
  const header = await page.locator(".top").boundingBox();
  const action = await page.locator(".detail .dhead").boundingBox();
  assert.ok(
    action.y >= header.y + header.height - 1,
    `action at ${action.y}, header ends at ${header.height}`,
  );
});

test("keyboard focus stays on the activated tab and moves to a new page's heading", async () => {
  const page = await open(`#trace?id=${runs[19]}.0`);
  await page.locator('[data-do="detail:Inputs"]').focus();
  await page.keyboard.press("Enter");
  assert.equal(await page.evaluate(() => document.activeElement.dataset.do), "detail:Inputs");
  await page.locator('[data-do="go:evals"]').focus();
  await page.keyboard.press("Enter");
  assert.equal(await page.evaluate(() => document.activeElement.tagName), "H1");
});

test("pages use the bundled Geist faces and only the three type weights", async () => {
  const page = await open();
  const pages = ["", "#stage?id=review", `#trace?id=${runs[19]}.0`, "#evals", "#compare?tab=Rules"];
  const weights = new Set();
  for (const hash of pages) {
    await page.goto(base + hash);
    await page.waitForSelector("h1");
    await page.evaluate(() => document.fonts.ready);
    for (const w of await page.evaluate(() =>
      [...document.querySelectorAll("#app *")]
        .filter((e) => [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim()))
        .map((e) => getComputedStyle(e).fontWeight),
    ))
      weights.add(w);
  }
  assert.deepEqual([...weights].sort(), ["400", "500", "600"]);
  const loaded = await page.evaluate(() =>
    [...document.fonts].filter((f) => f.status === "loaded").map((f) => `${f.family} ${f.weight}`),
  );
  for (const face of ["Geist 400", "Geist 500", "Geist 600", "Geist Mono 400"])
    assert.ok(loaded.includes(face), `${face} did not load: ${loaded}`);
});
