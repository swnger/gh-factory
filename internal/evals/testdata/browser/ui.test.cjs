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
async function open(hash = "", width = 1280, triage = false, online = false) {
  const page = await browser.newPage({ viewport: { width, height: 800 } });
  page.setDefaultTimeout(5000);
  if (!online) await page.route("**/live", (route) => route.fulfill({ status: 502, body: "Offline" }));
  page.problems = [];
  page.on("pageerror", (e) => page.problems.push(e.message));
  page.on("dialog", (d) => {
    page.problems.push(d.message());
    d.dismiss();
  });
  if (triage)
    await page.route("**/api", async (route) => {
      const response = await route.fetch();
      const json = await response.json();
      json.Revisions.reverse();
      await route.fulfill({ response, json });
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

test("the factory's candidate label filters runs without changing attention or grading", async () => {
  for (const [triage, label, origin, title] of [
    [false, "eval: candidate", "PR #20", "Format elapsed time"],
    [true, "save for review", "issue #17", "Update the getting started guide"],
  ]) {
    const page = await open("", triage ? 390 : 1160, triage);
    await page.getByRole("button", { name: "Saved", exact: true }).click();
    const filter = page.getByRole("button", { name: "Eval candidates 1" });
    assert.equal(await page.locator(".run").count(), 3);
    assert.equal(await page.locator(".run .candidate").count(), 1);
    const attention = await page.locator(".issue").allInnerTexts();
    assert.equal(attention.length, triage ? 0 : 1);
    if (!triage) assert.match(attention[0], /No subsequent Factory \/ Review session recorded/);
    assert.equal(await page.locator(".tray").count(), 0);
    await filter.click();
    assert.deepEqual(await page.locator(".issue").allInnerTexts(), attention);
    assert.equal(await filter.getAttribute("aria-pressed"), "true");
    assert.deepEqual(await page.locator(".run .title").allTextContents(), [title]);
    assert.match(await page.locator(".run .status").innerText(), /Sessions complete/);
    await page.locator(".run").click();
    assert.equal((await page.locator(".lede .candidate").innerText()).trim(), `${label} on ${origin}`);
    await page.goBack();
    assert.equal(await filter.getAttribute("aria-pressed"), "true");
    await filter.click();
    assert.equal(await page.locator(".run").count(), 3);
    assert.equal(await page.locator(".home > p code").innerText(), label);
    assert.deepEqual(page.problems, []);
  }
});

test("repo-triage maps the actual dependency and treats a summary-only session as complete", async () => {
  const page = await open("", 320, true);
  assert.equal(await page.locator("h1").innerText(), "Repo Triage Factory");
  assert.deepEqual(await page.locator(".stageName").allTextContents(), ["Issue Triage", "PR Follow-up"]);
  assert.match(
    await page.locator(".run", { hasText: "Update the getting started guide" }).innerText(),
    /Sessions complete/,
  );
  assert.doesNotMatch(await page.locator("body").innerText(), /Stalled|Not reviewed/);
  assert.equal(await page.locator(".issue").count(), 0);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
  await page.getByRole("button", { name: "Issue Triage → PR Follow-up" }).click();
  await page.reload();
  assert.match(await page.locator(".note").innerText(), /automation_completed/);
  assert.equal(await page.locator(".att").count(), 2);
  assert.ok(await page.locator(`[data-pick="${runs[17]}.1"]`).isEnabled());
  assert.match(await page.locator(".att").last().innerText(), /Import only/);
  await page.locator(`[data-pick="${runs[17]}.0"]`).check();
  await saveSet(page, "Docs", "docs");
  await page.getByRole("button", { name: "Revisions", exact: true }).click();
  await page.locator("#rule").selectOption({ label: "Changed · PR Follow-up" });
  await page.getByRole("button", { name: "View sessions" }).click();
  assert.equal(await page.locator("h1").innerText(), "PR Follow-up");
  assert.deepEqual(page.problems, []);
});

test("branch and return arrows open their routes on a phone and after resizing", async () => {
  const page = await open("", 320);
  const branch = "Triage → Implement",
    loop = "Review → Implement";
  for (const [width, name] of [
    [320, branch],
    [320, loop],
    [1280, branch],
  ]) {
    await page.setViewportSize({ width, height: 800 });
    await page.waitForFunction((vertical) => {
      const [a, b] = document.querySelectorAll(".node");
      return a && b && (vertical ? a.offsetTop < b.offsetTop : a.offsetLeft < b.offsetLeft);
    }, width === 320);
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    const edge = page.getByRole("button", { name, exact: true });
    const point = await edge.locator(".wire").evaluate((path) => {
      const p = path.getPointAtLength(path.getTotalLength() * 0.3).matrixTransform(path.getScreenCTM());
      return { x: p.x, y: p.y };
    });
    await page.mouse.click(point.x, point.y);
    assert.equal(await page.locator("h1").innerText(), name);
    await page.goBack();
    await edge.waitFor();
  }
  assert.deepEqual(page.problems, []);
});

test("review comments are evidence beside independent checks, never a default grade", async () => {
  const page = await open();
  await page
    .getByRole("button", { name: "Implement → Review" })
    .and(page.locator('[data-do$="implement%2Freview"]'))
    .click();
  assert.match(await page.locator(".note").innerText(), /automation_completed/);
  await page.goBack();
  assert.match(
    await page.locator(".run", { hasText: "Format elapsed time" }).innerText(),
    /Sessions complete/,
  );
  await page.getByRole("button", { name: "Review, 2 sessions" }).click();
  await page.locator(`[data-pick="${runs[19]}.0"]`).check();
  await page.locator('.tray [data-do="save"]').click();
  assert.equal(await page.locator("textarea").inputValue(), "");
  assert.match(await page.locator(".recorded").innerText(), /Head SHA: .*\nReview: CHANGES REQUESTED/);
  await page.locator("textarea").fill("Review: CHANGES REQUESTED");
  assert.match(await page.locator("#preview0").innerText(), /All checks match/);
  assert.deepEqual(page.problems, []);
});

test("repo-triage links a recording gap to the route and a shell error to its log", async () => {
  const page = await open("", 1280, true);
  await page.route("**/api", async (route) => {
    const res = await route.fetch();
    const json = await res.json();
    json.Revisions.reverse();
    const run = json.Sources[runs[17]];
    run.Attempts.pop();
    run.Warnings = [
      "Automatic task matching includes only numbered tasks. Supply --task for other sessions.",
      "Events unavailable for #17",
    ];
    json.Sources[runs[18]].Attempts[1].Log =
      "Bash: Run tests\n$ npm test\n  <shellId: test completed with exit code 1>";
    await route.fulfill({ response: res, json });
  });
  await page.reload();
  await page.getByRole("button", { name: "Saved", exact: true }).click();
  await page.getByRole("button", { name: /No subsequent PR Follow-up session recorded/ }).click();
  assert.match(await page.locator(".dcontent").innerText(), /All agent tasks/);
  await page.getByText("Session notes", { exact: true }).click();
  const text = await page.locator("body").innerText();
  assert.match(text, /Events unavailable for #17/);
  assert.doesNotMatch(text, /--task/);
  await page.getByRole("button", { name: "View route" }).click();
  assert.match(await page.locator("h1").innerText(), /Issue Triage → PR Follow-up/);
  await page.locator('[data-do="go:home"]').first().click();
  await page.locator(".issue", { hasText: "1 tool error" }).click();
  await page.getByRole("button", { name: "View log" }).click();
  assert.match(await page.locator(".dcontent").innerText(), /npm test/);
  assert.deepEqual(page.problems, []);
});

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
  assert.match(detail, /Completed/);
  assert.doesNotMatch(detail, /Stalled|No matching result comment/);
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
  await page.locator('[data-do="refresh"]').click();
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
  assert.deepEqual(loaded.sort(), ["Geist 400 600", "Geist Mono 400 600"]);
});

test("visible tabs poll running tasks every 15 seconds and refresh metadata every minute", async () => {
  const page = await browser.newPage();
  page.setDefaultTimeout(5000);
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:01:00Z"));
  const calls = [];
  const row = {
    ID: "task:active",
    Title: "Nightly audit",
    Updated: "2026-01-01",
    Tasks: [{ ID: "active", State: "in_progress", Count: 1, Slug: "review" }],
  };
  const Feed = { Rows: { [row.ID]: row }, Checked: row.Updated };
  await page.route("**/live", (route) => {
    const { Action, ID } = route.request().postDataJSON();
    calls.push(ID || Action);
    return route.fulfill({ json: { Feed } });
  });
  await page.goto(base);
  const settled = () =>
    page.waitForFunction(() => !pending && !!document.querySelector(".run"), null, { polling: 10 });
  await page.locator(".run", { hasText: "Nightly audit" }).waitFor();
  await settled();
  assert.deepEqual(calls, ["refresh", row.ID]);
  await page.clock.fastForward(15000);
  await settled();
  assert.deepEqual(calls, ["refresh", row.ID, row.ID]);
  await page.clock.fastForward(45000);
  await settled();
  assert.deepEqual(calls.slice(-2), ["refresh", row.ID]);
  await page.evaluate(() => Object.defineProperty(document, "hidden", { value: true, configurable: true }));
  calls.length = 0;
  await page.clock.fastForward(120000);
  assert.deepEqual(calls, []);
  await page.evaluate(() => {
    delete document.hidden;
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await settled();
  assert.deepEqual(calls, ["refresh", row.ID]);
  await page.close();
});

test("live discovery inspects recent runs, separates other tasks and freezes evidence without capture", async () => {
  const page = await open("", 1160, false, true);
  const button = page.getByRole("button", { name: "Refresh", exact: true });
  await page.locator(".run", { hasText: "Tool error" }).waitFor();
  await page.locator("#liveStatus", { hasText: "Updated" }).waitFor();
  assert.equal(await page.locator(".run", { hasText: "Update the setup guide" }).count(), 0);
  assert.equal(await page.locator(".run", { hasText: "Check invoice totals" }).count(), 1);
  assert.match(await page.locator(".run", { hasText: "Check invoice totals" }).innerText(), /#7 · PR #8/);
  assert.equal(
    await page.getByRole("link", { name: "Issue #9" }).getAttribute("href"),
    "https://github.com/a/b/issues/9",
  );
  await page.getByRole("button", { name: "All agent tasks" }).click();
  await page.getByRole("button", { name: "Running 1" }).click();
  assert.deepEqual(await page.locator(".run .title").allTextContents(), ["Update the setup guide"]);
  await page.locator(".run").click();
  await page.locator(".detail").waitFor();
  assert.match(await page.locator("h1").innerText(), /Update the setup guide/);
  await page.goBack();
  await page.getByRole("button", { name: "Factory runs" }).click();
  await page.locator(".run", { hasText: "Check invoice totals" }).click();
  assert.equal(await page.locator(".tl-row").count(), 2);
  await page.locator('[data-do="detail:Log"]').click();
  assert.match(await page.locator(".dcontent").innerText(), /github.com:attempt/);
  await page.locator('[data-do="importCase"]').click();
  await saveSet(page, "Live case", "rounding");
  await page.locator('[data-do="go:home"]').first().click();
  await page.setViewportSize({ width: 320, height: 800 });
  await page.reload();
  await page.getByRole("link", { name: "Issue #9" }).waitFor();
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await page.route("**/live", (route) => route.fulfill({ status: 502, body: "Check GitHub access" }));
  await button.click();
  await page.locator("#syncResult", { hasText: "Refresh failed" }).waitFor();
  assert.ok(await button.isEnabled());
  assert.ok(await page.locator(".run", { hasText: "Check invoice totals" }).isVisible());
  await page.unroute("**/live");
  page.removeAllListeners("dialog");
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByRole("button", { name: "Clear local cache" }).click();
  await page.locator("#liveStatus", { hasText: "paused" }).waitFor();
  assert.equal(await page.locator(".run", { hasText: "Check invoice totals" }).count(), 0);
  await page.getByRole("button", { name: "Saved", exact: true }).click();
  await page.locator(".run", { hasText: "Check invoice totals" }).click();
  await page.locator('[data-do="detail:Log"]').click();
  assert.match(await page.locator(".dcontent").innerText(), /github.com:attempt/);
  assert.deepEqual(page.problems, []);
});
