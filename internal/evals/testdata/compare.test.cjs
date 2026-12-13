const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const context = vm.createContext({ document: { getElementById: () => null } });
for (const file of ["app.js", "compare.js", "views.js"])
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
    Revisions: [
      {
        SHA: "current",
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
