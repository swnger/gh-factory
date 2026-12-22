const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const context = vm.createContext({
  URLSearchParams,
  document: { getElementById: () => ({}) },
  window: { addEventListener() {} },
});
for (const file of ["app.js", "health.js", "compare.js", "views.js", "library.js", "navigation.js"])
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
        MissionControl: { CandidateLabel: "eval: candidate" },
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

test("overview and trace total all sessions including retries, but never show a partial cost", () => {
  const run = history(["Review", "Autofix", "Review"]).Sources.source;
  for (const [i, Amount] of [1_234_000_000, 500_000_000, 2_004_000_000].entries())
    run.Attempts[i].Usage = { Type: "ai_credits", Amount };
  context.prepare();
  context.restorePage("#trace?id=source.2");
  assert.match(context.overview(), /class="cost">3\.74 AI credits/);
  assert.match(context.trace(), /3\.74 AI credits/);
  for (const usage of [null, { Type: "ai_credits" }, { Type: "tokens", Amount: 100 }]) {
    run.Attempts[1].Usage = usage;
    context.prepare();
    assert.doesNotMatch(context.overview(), /AI credits/);
    assert.doesNotMatch(context.trace(), /AI credits/);
  }
  context.restorePage("");
});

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
    assert.equal(context.cli("control"), `gh factory control -R ${host}/a/b --data-dir history`);
    db.FactoryDir = "examples/my factory";
    assert.equal(context.cli("control"), `gh factory control 'examples/my factory' -R ${host}/a/b --data-dir history`);
    context.restorePage("");
  }
});

test("standalone PRs and scheduled tasks never link to a fictitious issue", () => {
  const db = history(["Daily"]);
  const run = db.Sources.source;
  Object.assign(run, { Issue: 0, PR: 8, ID: "pr:8", Pull: { Labels: [{ Name: "eval: candidate" }] } });
  run.Source = { ...run.Source, ...run.Pull };
  context.prepare();
  context.restorePage("#trace?id=source.0&tab=History");
  assert.match(context.trace(), /pull\/8/);
  assert.equal(run.candidateOn, "PR #8");
  assert.doesNotMatch(context.trace(), /issues\/0|>Issue</);
  Object.assign(run, { PR: 0, ID: "task:daily" });
  context.prepare();
  assert.match(context.overview(), /Task daily/);
  assert.doesNotMatch(context.overview(), /Eval candidate/);
  assert.doesNotMatch(context.trace(), /issues\/|pull\/|>Comments</);
  context.restorePage("");
});

test("a labeled pair counts once and an older snapshot cannot keep the filter active", () => {
  const db = history(["Review"]);
  const run = db.Sources.source;
  run.PR = 8;
  run.Source.Labels = [{ Name: "eval: candidate" }];
  run.Pull = { Labels: run.Source.Labels };
  context.prepare();
  assert.equal(run.candidateOn, "issue #1 and PR #8");
  assert.match(context.overview(), /Eval candidates <span class="n">1<\/span>/);
  vm.runInContext('actions.filter("candidates")', context);
  db.Current[1] = "new";
  db.Sources.new = { ...run, Source: { Title: "Recaptured", created_at: "2025-01-01" }, Pull: {} };
  context.prepare();
  assert.doesNotMatch(context.overview(), /Eval candidate/);
  assert.match(context.overview(), /Recaptured/);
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
  assert.equal(context.linked(Object.keys(context.workflow(db.Revisions[0]).edges)[0]), true);
});

test("result text and absent comments do not determine status or prevent selection", () => {
  const db = history(["Review", "Review", "Review"]);
  const [first, second, missing] = db.Sources.source.Attempts;
  first.State = second.State = missing.State = "completed";
  first.Report = { Body: "Factory review\nReview: CHANGES REQUESTED\nVerification: FAIL" };
  second.Report = { Body: "## NO BLOCKERS\n" };
  context.prepare();
  vm.runInContext("s.stage = 'review'", context);
  const page = context.stageView();
  assert.match(page, /Not graded/);
  assert.doesNotMatch(page, /Changes requested|No blockers/);
  assert.match(page, /Import only/);
  assert.ok(db.Sources.source.spans.every((a) => a.tone === "muted"));
  assert.match(page, /Review 3/);
  assert.doesNotMatch(page, /data-pick="source.2"[^>]*disabled/);
  assert.deepEqual([...vm.runInContext("available()", context)], ["source.0", "source.1", "source.2"]);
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

test("imports for another factory at the same commits cannot fill a comparison", () => {
  const db = history([]);
  db.FactoryDir = "examples/repo-triage";
  db.Revisions = ["target", "base"].map((SHA) => ({ SHA, Directory: db.FactoryDir }));
  db.Experiments = {
    base: { ...base, FactoryDir: db.FactoryDir, Created: "2026-01-02" },
    target: { ...target, Created: "2026-01-03" },
  };
  assert.equal(context.latestComparison(), undefined);
  db.Experiments.target.FactoryDir = "another";
  assert.equal(context.latestComparison(), undefined);
  db.Experiments.target.FactoryDir = db.FactoryDir;
  assert.equal(context.latestComparison().bench, set.ID);
});

test("trace and library links restore saved selections and reject missing records", () => {
  const db = history(["Review", "Review"]);
  context.prepare();
  db.Sets.s = set;
  db.Experiments.e = base;
  db.Studies = { study: {} };
  for (const hash of [
    "#stage?id=review",
    "#trace?id=source.1&tab=Inputs",
    "#evals",
    "#set?id=s",
    "#experiment?id=e&trial=0",
    "#study?id=study",
  ]) {
    context.restorePage(hash);
    assert.equal(context.pageHash(), hash);
  }
  for (const old of ["#sets", "#exps", "#studies"]) {
    context.restorePage(old);
    assert.equal(context.pageHash(), "#evals");
  }
  for (const hash of [
    "#stage?id=__proto__",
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
  assert.doesNotMatch(page, /Open session/);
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
  assert.match(page, /gh factory evals grade -R \S+ --data-dir data --outputs FILE\.json/);
});

test("empty history offers live discovery without a capture command", () => {
  const db = history([]);
  db.Current = {};
  db.DataDir = "my history";
  context.prepare();
  const page = context.overview();
  assert.match(page, /All agent tasks/);
  assert.match(page, /Refresh/);
  assert.doesNotMatch(page, /capture -R|Sync candidates/);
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
  assert.deepEqual([...context.matches("/other")], ["source.2", "source.3"]);
  assert.equal(db.Sources.source.spans[1].name, "Revision");
  vm.runInContext("s.stage = 'remediate'", context);
  assert.match(context.stageView(), /Revision.*earlier/);
  const route = Object.keys(context.workflow(db.Revisions[0]).edges)[0];
  assert.equal(context.linked(route), false);
  assert.ok(!context.matches(route).includes("source.1"));
  db.Revisions.push({ ...old, SHA: "conflict", Automations: [{ Name: "Revision", Stage: "review" }] });
  context.prepare();
  assert.deepEqual([...context.matches("/other")], ["source.1", "source.2", "source.3"]);
  db.Sources.source.Attempts[1].Automation = "Autofix";
  context.prepare();
  assert.equal(context.linked(route), true);
});

test("overview flags where the factory struggled, not reviews it recovered from", () => {
  const db = history(["Review", "Review", "Autofix", "Autofix", "Unknown"]);
  const [blocked, cleared, fix, retry, other] = db.Sources.source.Attempts;
  blocked.Report = { Body: "Review: CHANGES REQUESTED" };
  cleared.Report = { Body: "Review: NO BLOCKERS" };
  other.Report = { Body: "done" };
  other.State = "failed";
  db.Sets.s = { Name: "Checks", Cases: [{ Source: "source", Hash: "a", Session: "0" }] };
  db.Experiments = {
    old: { Set: "s", Revision: "", Created: "2026-01-01", Trials: [{ Case: "a", Passed: false }] },
    new: { Set: "s", Revision: "", Created: "2026-01-02", Trials: [{ Case: "a", Passed: true }] },
  };
  context.prepare();
  const text = () => [...context.problems().map((p) => p.text)];
  assert.deepEqual(text(), ["Unknown: Failed"]);
  assert.deepEqual([...context.runStatus(db.Sources.source)], ["bad", "Failed"]);
  other.State = "completed";
  cleared.Report = null;
  context.prepare();
  assert.deepEqual(text(), []);
  assert.deepEqual([...context.runStatus(db.Sources.source)], ["muted", "Unknown"]);
  db.Experiments.new.Trials[0].Passed = false;
  context.prepare();
  assert.match(text().at(-1), /^#1 Review 1 failed its checks$/);
});

test("file diffs number both sides and collapse distant unchanged lines", () => {
  const before = ["a", "b", "c", "d", "e", "f", "g", "h", "i", "j"].join("\n");
  const after = ["a", "b", "c", "d", "e", "f", "g", "X", "Y", "i", "j"].join("\n");
  const { html, added, removed } = context.diffView(before, after);
  assert.equal(added, 2);
  assert.equal(removed, 1);
  assert.match(html, /4 unchanged lines/);
  assert.match(html, /class="del"><span>8<\/span><span><\/span><span>- h/);
  assert.match(html, /class="add"><span><\/span><span>9<\/span><span>\+ Y/);
  assert.match(html, /<span>10<\/span><span>11<\/span><span>  j</);
});

function reviewed(reports) {
  const db = history(reports.map(() => "Review"));
  db.Sources.source.Attempts.forEach((a, i) => {
    if (reports[i]) a.Report = { Body: reports[i], html_url: "https://github.com/a/b/pull/1#c" };
  });
  return db;
}
const state = () => vm.runInContext("s", context);

test("a selected whole run blocks its sessions in every selection control", () => {
  reviewed(["Review: NO BLOCKERS", "Review: NO BLOCKERS"]);
  context.prepare();
  Object.assign(state(), { picks: ["source.all"], stage: "review", id: "source.0", page: "trace" });
  assert.ok(vm.runInContext(`pickBlock("source.0")`, context));
  assert.deepEqual([...vm.runInContext("available()", context)], []);
  assert.match(context.stageView(), /data-pick="source.0"[^>]*disabled/);
  context.pick(["source.0", "source.1"]);
  assert.deepEqual([...state().picks], ["source.all"]);
  assert.doesNotMatch(context.trace(), /data-do="importCase"/);
  state().picks = [];
});

test("sessions without a report lead to import instead of an ungradable recording", () => {
  const db = reviewed(["Review: NO BLOCKERS", null]);
  db.Studies = {};
  context.prepare();
  Object.assign(state(), { picks: [], id: "source.1", page: "trace", detail: "Result" });
  const page = context.trace();
  assert.match(page, /Select for import/);
  assert.match(page, /Select the whole run for import/);
  assert.doesNotMatch(page, /Grade the whole run/);
  context.pick(["source.1"]);
  assert.deepEqual([...state().picks], ["source.1"]);
  db.Sets.s = { ID: "s", Name: "Imports", Cases: [{ Source: "source", Session: "1", Checks: ["x"] }] };
  state().set = "s";
  const set = context.setView();
  assert.match(set, /class="btn primary"[^>]*>.*Compare revisions/);
  assert.doesNotMatch(set, /data-do="grade"/);
  db.Sets.s.Cases.push({ Source: "source", Session: "0", Checks: ["x"] });
  assert.match(context.setView(), /data-do="grade"[^>]*>Grade 1 case/);
  state().picks = [];
});

test("reloaded history drops selections of recaptured runs", () => {
  const db = reviewed(["Review: NO BLOCKERS", "Review: NO BLOCKERS"]);
  Object.assign(state(), { picks: ["source.0", "old.1", "old.all"], page: "trace", id: "old.1" });
  context.prepare();
  assert.deepEqual([...state().picks], ["source.0"]);
  assert.match(state().notice, /2 selected sessions are no longer in the history/);
  assert.equal(state().page, "home");
  assert.match(context.tray(), /1<span class="wide"> case<\/span> selected/);
  Object.assign(state(), { picks: [], notice: "" });
});

test("stage flags count only problems a later session did not resolve", () => {
  const db = history(["Review", "Autofix", "Autofix", "Review"]);
  const [first, failed, fixed, last] = db.Sources.source.Attempts;
  first.Report = { Body: "Review: CHANGES REQUESTED" };
  failed.State = "failed";
  fixed.State = "completed";
  fixed.Report = { Body: "fixed" };
  last.Report = { Body: "Review: NO BLOCKERS" };
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  assert.doesNotMatch(context.layout(1000), /class="flag"/);
  last.State = "timed_out";
  fixed.State = "cancelled";
  context.prepare();
  assert.deepEqual([...context.problems().map((p) => p.stage)], ["remediate", "review"]);
  assert.equal(context.layout(1000).match(/class="flag"/g).length, 2);
});

test("a custom branching workflow uses its own starts, gates and routes", () => {
  const db = history(["Intake", "Approval", "Publish", "Unrelated"]);
  const rev = db.Revisions[0];
  rev.Blueprint = {
    Start: {
      to: [
        { stage: "other", when: "New request" },
        { stage: "review", when: "Existing request" },
      ],
    },
    Stages: {
      other: { displayName: "Inbox", to: "review" },
      review: {
        gates: { release: { prompt: "Ship now?" } },
        to: [
          { stage: "ship: A&B", when: "release granted" },
          { stage: "other", when: "Retry" },
          { stage: "end", when: "Cancel" },
        ],
      },
      "ship: A&B": { to: "end" },
    },
  };
  rev.Automations = [
    { Name: "Intake", Stage: "other" },
    { Name: "Approval", Stage: "review" },
    { Name: "Publish", Stage: "ship: A&B" },
  ];
  const r = db.Sources.source;
  r.Attempts.forEach((a) => (a.State = "completed"));
  r.Attempts[1].Report = { Body: "Review: CHANGES REQUESTED" };
  r.Commits = [{ sha: "abc" }];
  context.prepare();
  assert.deepEqual([...context.matches("other")], ["source.0"]);
  assert.deepEqual([...context.matches("/other")], ["source.3"]);
  assert.deepEqual([...context.runStatus(r)], ["muted", "Sessions complete"]);
  assert.deepEqual([...context.problems()], []);
  const { edges } = context.workflow(rev);
  assert.deepEqual(
    Object.values(edges).map((e) => [e.from, e.to]),
    [
      ["other", "review"],
      ["review", "ship: A&B"],
      ["review", "other"],
    ],
  );
  const route = Object.keys(edges)[1];
  context.restorePage("#stage?id=" + encodeURIComponent(route));
  assert.match(context.stageView(), /release granted.*Ship now\?/s);
  assert.match(context.layout(), /Inbox/);
  r.Attempts.splice(1, 1);
  context.prepare();
  assert.deepEqual([...context.runStatus(r)], ["wait", "Recording gap"]);
  assert.deepEqual([...context.problems().map((p) => p.stage)], ["other"]);
  rev.Blueprint.Stages.other.gates = { approve: { prompt: "Approve?" } };
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  const old = { Files: {}, Blueprint: { Stages: { removed: { outputs: "Archive" } } }, Automations: [] };
  state().rule = "removed";
  const comparison = context.rules(old, rev);
  assert.match(comparison, /Archive.*Not declared/s);
  assert.doesNotMatch(comparison, /View sessions|Automatic fixes|Review and verification/);
  state().rule = "ship: A&B";
  assert.match(context.rules(old, rev), /data-do="stage:ship%3A%20A%26B"/);
  state().rule = null;
});

test("only explicit tool results raise alerts, and successful retries clear the same command", () => {
  const db = history(["Nightly"]);
  const r = db.Sources.source;
  const a = r.Attempts[0];
  a.State = "completed";
  a.Log =
    'The test failed.\n<shellId: quoted completed with exit code 2>\nCall to read\nOutput:\n{"text":"error"}\n';
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  const shell = (command, code) =>
    `Bash: Run checks\n$ ${command}\n  <shellId: 1 completed with exit code ${code}>\n`;
  a.Log += shell("check", 2) + shell("other", 0);
  context.prepare();
  assert.deepEqual([...context.runStatus(r)], ["wait", "Tool error"]);
  assert.match(r.spans[0].findings[0].detail, /Shell exit 2/);
  a.Log += shell("check", 0);
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  a.Log += 'Call to <tool>\nInput:\n{}\nOutput:\n{"isError":true}';
  context.prepare();
  context.restorePage("#trace?id=source.0");
  assert.match(context.trace(), /&lt;tool&gt; reported an error/);
  assert.deepEqual([...context.runStatus(r)], ["wait", "Tool error"]);
});

test("account names, comments and repeat triggers do not establish intervention", () => {
  const run = history(["Check", "Check"]).Sources.source;
  run.Comments = [{ User: { Login: "maintainer" }, Body: "Please fix this now." }];
  const [a, b] = run.Attempts;
  Object.assign(a, { Task: "one", State: "completed" });
  Object.assign(b, { Task: "two", State: "completed", created_at: "2025-01-03", completed_at: "2025-01-04" });
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  b.Task = a.Task;
  context.prepare();
  assert.deepEqual([...context.runStatus(run)], ["wait", "Task resumed"]);
  assert.doesNotMatch(context.problems()[0].text, /human|maintainer|intervention/i);
  a.State = "failed";
  context.prepare();
  assert.deepEqual([...context.problems()], []);
});

test("recording gaps require a matching, enabled completion dependency", () => {
  const db = history(["Publish"]);
  const run = db.Sources.source;
  const rev = db.Revisions[0];
  const rule = { event: "automation_completed", filter: { automation_ids: ["release"] } };
  const notify = { Name: "Notify", Slug: "mail", Triggers: [rule] };
  rev.Blueprint = {};
  rev.Automations = [{ Name: "Publish", Slug: "release" }, notify];
  run.Attempts[0].State = "running";
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  run.Attempts[0].State = "waiting_for_user";
  context.prepare();
  assert.match(context.problems()[0].text, /Waiting for input/);
  run.Attempts[0].State = "completed";
  context.prepare();
  assert.match(context.problems()[0].text, /No subsequent Notify session recorded/);
  run.Attempts[0].Attribution = "id";
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  delete run.Attempts[0].Attribution;
  notify.Enabled = false;
  context.prepare();
  assert.deepEqual([...context.problems()], []);
  notify.Enabled = true;
  rule.event = "automation_failed";
  context.prepare();
  assert.deepEqual([...context.problems()], []);
});

test("a possible PR event is never a required next step", () => {
  const db = history(["Package"]);
  const rev = db.Revisions[0];
  rev.Blueprint = { Stages: { build: { to: "end" }, sign: { to: "end" } } };
  const trigger = { event: "pull_request_opened", "x-copilot": { allow_copilot_triggers: true } };
  rev.Automations = [
    { Name: "Package", Stage: "build", Slug: "a", Enabled: true, Publishes: "pull_request_opened" },
    { Name: "Sign", Stage: "sign", Slug: "b", Enabled: true, Triggers: [trigger] },
  ];
  db.Sources.source.Attempts[0].State = "completed";
  context.prepare();
  assert.match(context.layout(), /Build → Sign/);
  assert.deepEqual([...context.problems()], []);
  trigger["x-copilot"].allow_copilot_triggers = false;
  context.prepare();
  assert.doesNotMatch(context.layout(), /Build → Sign/);
});
