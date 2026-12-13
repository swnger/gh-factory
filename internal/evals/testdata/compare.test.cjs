const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const context = vm.createContext({
  URLSearchParams,
  document: { getElementById: () => ({}) },
  window: { addEventListener() {} },
});
for (const file of ["app.js", "compare.js", "views.js", "library.js"])
  vm.runInContext(fs.readFileSync(`${__dirname}/../${file}`, "utf8"), context);
const set = { ID: "s", Cases: [{ Hash: "a" }, { Hash: "b" }] };
const base = {
  Revision: "base",
  Model: "m",
  Harness: "v1",
  Events: "events",
  Set: "s",
  Vally: "1",
  Repeats: 2,
  Trials: [
    { Case: "a", Repeat: 1, Passed: true, Tokens: 10, ElapsedMS: 1 },
    { Case: "a", Repeat: 2, Passed: false, Tokens: 23, ElapsedMS: 3 },
    { Case: "b", Repeat: 1, Passed: false, Tokens: 5, ElapsedMS: 4 },
    { Case: "b", Repeat: 2, Passed: false, Tokens: 7, ElapsedMS: 8 },
  ],
};
const target = {
  ...base,
  Revision: "target",
  Trials: base.Trials.map((t) => ({ ...t, Passed: !t.Passed, Tokens: null })).reverse(),
};
test("pair by frozen ID and repeat, preserve unknown metrics", () => {
  const { pairs, summary } = context.paired(set, base, target);
  assert.equal(summary[0].tokens, 45);
  assert.equal(summary[0].mean, 4);
  assert.equal(summary[1].tokens, null);
  assert.equal(summary[1].passed, 3);
  assert.equal(pairs[0].trials[1].Passed, false);
  for (const { c, i, trials } of pairs)
    for (const t of trials) {
      assert.equal(t.Case, c.Hash);
      assert.equal(t.Repeat, i);
    }
});
test("withhold deltas on different contracts, duplicates, missing repeats and ungraded outputs", () => {
  for (const k of ["Model", "Set", "Harness", "Events", "Vally", "Repeats"])
    assert.ok(context.paired(set, base, { ...target, [k]: "other" }).error);
  assert.ok(context.paired(set, { ...base, Model: "" }, { ...target, Model: "" }).error);
  assert.ok(context.paired(set, base, { ...target, Revision: "base" }).error);
  const extra = { ...target.Trials[0], Case: "not frozen" };
  assert.ok(context.paired(set, base, { ...target, Trials: [...target.Trials, extra] }).error);
  for (const trials of [
    target.Trials.slice(1),
    [...target.Trials, target.Trials[0]],
    target.Trials.map((t) => ({ ...t, Passed: null })),
  ]) {
    const result = context.paired(set, base, { ...target, Trials: trials });
    assert.ok(result.issues.length);
    assert.equal(result.summary, undefined);
  }
});
function history(automations) {
  const fixture = {
    Repo: "owner/repo",
    QualifiedRepo: "github.com/owner/repo",
    Revisions: [
      {
        SHA: "current",
        Files: {},
        Blueprint: { Stages: { review: { to: [{ stage: "remediate" }] }, remediate: {} } },
        Automations: [
          { Name: "Review", Stage: "review" },
          { Name: "Autofix", Stage: "remediate" },
        ],
      },
    ],
    Current: { 1: "source" },
    Sources: {
      source: {
        Issue: 1,
        Source: { created_at: "2025-01-01" },
        Attempts: automations.map((Automation, i) => ({
          ID: String(i),
          Automation,
          created_at: "2025-01-01",
          completed_at: "2025-01-02",
        })),
      },
    },
    Sets: {},
    Experiments: {},
  };
  context.fixture = fixture;
  vm.runInContext("db = fixture", context);
  return fixture;
}

test("trace links and copied commands stay on the selected host", () => {
  for (const host of ["github.com", "octo.ghe.com"]) {
    const db = history(["Review"]);
    db.Repo = host === "github.com" ? "a/b" : "octo.ghe.com/a/b";
    db.QualifiedRepo = host + "/a/b";
    db.DataDir = "history";
    const run = db.Sources.source;
    run.PR = 8;
    run.Attempts[0].Task = "verify";
    run.Attempts[0].Report = { Body: "PASS", html_url: `https://${host}/a/b/pull/8#issuecomment-23` };
    context.prepare();
    context.restorePage("#trace?id=source.0&tab=Report");
    const page = context.trace();
    for (const path of ["issues/1", "pull/8", "pull/8#issuecomment-23", "tasks/verify"])
      assert.ok(page.includes(`href="https://${host}/a/b/${path}"`), path);
    assert.equal(context.cli("capture"), `gh factory evals capture -R ${host}/a/b --data-dir history`);
    context.restorePage("");
  }
});

test("only grades of the recording count; direct supersedes trace even on failure", () => {
  const db = history(["Review", "Review", "Review"]);
  db.Sets.s = {
    Cases: [
      { Source: "source", Hash: "a", Session: "0" },
      { Source: "source", Hash: "b", Session: "1" },
      { Source: "source", Hash: "c" },
    ],
  };
  db.Experiments.recording = {
    Set: "s",
    Revision: "",
    Trials: [
      { Case: "a", Passed: false },
      { Case: "a", Passed: false },
      { Case: "b", Passed: null },
    ],
  };
  db.Experiments.imported = { Set: "s", Revision: "current", Trials: [{ Case: "b", Passed: true }] };
  db.Experiments.importedTrace = { Set: "s", Revision: "past", Trials: [{ Case: "c", Passed: false }] };
  const grades = () => vm.runInContext(`prepare();matches('review').map(coverage).join(',')`, context);
  assert.equal(grades(), "direct,gap,gap");
  db.Experiments.recording.Trials.push({ Case: "c", Passed: true });
  assert.equal(grades(), "direct,indirect,indirect");
});

test("the first reference wins when an older revision used the same name for another stage", () => {
  const db = history(["Review", "Autofix"]);
  db.Revisions.push({
    SHA: "earlier",
    Blueprint: { Stages: { review: {} } },
    Automations: [{ Name: "Autofix", Stage: "review" }],
  });
  context.prepare();
  assert.deepEqual([...context.matches("remediate")], ["source.1"]);
  assert.equal(context.linked("fix"), true);
});

test("a completed review can request changes without having a grade", () => {
  const db = history(["Review", "Review", "Review"]);
  const [first, second, missing] = db.Sources.source.Attempts;
  first.State = second.State = missing.State = "completed";
  first.Report = { Body: "Factory review\nReview: CHANGES REQUESTED\nVerification: FAIL" };
  second.Report = { Body: "## NO BLOCKERS\n" };
  context.prepare();
  const page = context.blueprint();
  assert.match(page, /Changes requested.*Not graded/);
  assert.doesNotMatch(page, /Session completed/);
  assert.match(page, /No blockers/);
  assert.match(page, /Missing report/);
  assert.match(page, /Review 3/);
  assert.match(page, /data-pick="source.2"[^>]*disabled/);
  assert.deepEqual([...vm.runInContext("available()", context)], ["source.0", "source.1"]);
  assert.doesNotMatch(page, /data-do="save"/);
});

test("Blueprint defaults to the latest imported pair even when the reference has no outputs", () => {
  const db = history([]);
  db.Revisions.push({ SHA: "target" }, { SHA: "base" });
  db.Experiments = {
    older: { ...base, Created: "2026-01-01", Set: "old" },
    previous: { ...target, Created: "2026-01-02", Set: "old" },
    left: { ...base, Created: "2026-02-01" },
    right: { ...target, Created: "2026-02-02" },
    single: { ...base, Created: "2026-03-01", Set: "single" },
    unavailable: { ...target, Created: "2026-03-02", Set: "single", Revision: "unloaded" },
  };
  assert.deepEqual({ ...context.latestComparison() }, { bench: "s", base: 2, target: 1 });
});

test("trace and library links restore saved selections and reject missing records", () => {
  const db = history(["Review", "Review"]);
  context.prepare();
  db.Sets.s = set;
  db.Experiments.e = base;
  db.Studies = { study: {} };
  for (const hash of [
    "#trace?id=source.1&tab=Inputs",
    "#sets",
    "#set?id=s",
    "#exps",
    "#experiment?id=e&trial=0",
    "#studies",
    "#study?id=study",
  ]) {
    context.restorePage(hash);
    assert.equal(context.pageHash(), hash);
  }
  for (const hash of [
    "#trace?id=source.all",
    "#trace?id=source.2",
    "#set?id=__proto__",
    "#experiment?id=missing",
  ]) {
    context.restorePage(hash);
    assert.equal(context.pageHash(), "");
  }
});

test("comparison links restore stable choices across revision reordering and reject stale links", () => {
  const db = history([]);
  db.Revisions.push({ SHA: "target", Files: {} }, { SHA: "base", Files: { rule: "changed" } });
  db.Sets.s = set;
  const state = vm.runInContext("s", context);
  Object.assign(state, {
    page: "revisions",
    mode: "Performance",
    base: 2,
    target: 1,
    rule: "rules/a & b.yml",
    bench: "s",
    left: "a",
    right: "b",
    pair: 0,
  });
  const hash = context.comparisonHash();
  db.Revisions.reverse();
  context.restoreComparison("#compare?tab=Rules");
  context.restoreComparison(hash);
  assert.equal(state.base, 0);
  assert.equal(state.target, 1);
  assert.equal(state.pair, 0);
  assert.equal(state.rule, "rules/a & b.yml");
  assert.equal(context.comparisonHash(), hash);
  for (const bad of ["base=missing", "set=missing", "set=__proto__"]) {
    context.restoreComparison("#compare?tab=Rules&" + bad);
    assert.match(state.notice, /unavailable/);
    assert.equal(state.target, 0);
    assert.equal(state.bench, null);
    assert.equal(state.pair, null);
  }
  state.page = "blueprint";
  assert.equal(context.comparisonHash(), "");
});

test("performance finds paired imports and shows both changes in a tie before opening evidence", () => {
  const db = history(["Review", "Review"]);
  db.Sets.first = { ID: "first", Name: "Unpaired" };
  db.Sets.s = {
    ...set,
    Name: "Paired",
    Cases: set.Cases.map((c, i) => ({ ...c, Source: "source", Session: String(i) })),
  };
  db.Experiments = {
    base,
    target: { ...target, Trials: base.Trials.map((t, i) => ({ ...t, Passed: i === 1 })) },
  };
  context.prepare();
  const page = context.performanceView({ SHA: "base" }, { SHA: "target" });
  assert.match(page, /1 gain · 1 regression · Same pass rate/);
  assert.doesNotMatch(page, /Source trace/);
});

test("suggest imported alternatives only for the same factory and frozen set", () => {
  const db = history([]);
  db.DataDir = "data";
  const other = { SHA: "other", Files: { rule: "different" } };
  db.Revisions.push(other, { SHA: "base", Files: {} }, { SHA: "target", Files: {} });
  db.Experiments = { base, target: { ...target, Set: "elsewhere" } };
  const page = context.importGuide(set, db.Revisions.slice(0, 2), [[], []]);
  assert.match(page, /data-do="useRevision:2:0"/);
  assert.doesNotMatch(page, /useRevision:3:|useRevision:2:1/);
});

test("empty history guides capture into the active directory without selecting a stage", () => {
  const db = history([]);
  db.Current = {};
  db.DataDir = "my history";
  context.prepare();
  const page = context.blueprint();
  assert.match(page, /capture -R github\.com\/owner\/repo --data-dir &#39;my history&#39;/);
  assert.doesNotMatch(page, /Browse runs|aria-pressed="true"/);
});

test("a renamed worker maps to an unambiguous stage without implying the current route", () => {
  const db = history(["Review", "Revision", "Verification", "Unknown"]);
  const old = {
    SHA: "earlier",
    Blueprint: { Stages: { review: {}, remediate: {}, verify: {} } },
    Automations: [
      { Name: "Revision", Stage: "remediate" },
      { Name: "Verification", Stage: "verify" },
    ],
  };
  db.Revisions.push(old, { ...old, SHA: "oldest" });
  context.prepare();
  assert.deepEqual([...context.matches("remediate")], ["source.1"]);
  assert.deepEqual([...context.matches("other")], ["source.2", "source.3"]);
  assert.equal(db.Sources.source.spans[1].name, "Revision");
  assert.match(context.blueprint(), /Revision.*earlier/);
  assert.equal(context.linked("fix"), false);
  assert.ok(!context.matches("fix").includes("source.1"));
  db.Revisions.push({ ...old, SHA: "conflict", Automations: [{ Name: "Revision", Stage: "review" }] });
  context.prepare();
  assert.deepEqual([...context.matches("other")], ["source.1", "source.2", "source.3"]);
  db.Sources.source.Attempts[1].Automation = "Autofix";
  context.prepare();
  assert.equal(context.linked("fix"), true);
});
