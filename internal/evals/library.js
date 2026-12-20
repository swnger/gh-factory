const byId = (id) => document.getElementById(id);
const studySelect = (id) =>
  `<label class="field"><span>Study <span class="muted">optional</span></span>${select("group", "Study", [["", "No study"], ...choices(vals(db.Studies))], id)}</label>`;
const sourceButton = (c) => btn("attempt:" + sourceID(c), "Open session" + ic("right"), "link");
const labelFor = (c) => caseName(sourceID(c));
const outcome = (t) =>
  !t
    ? "Missing"
    : t.Passed == null
      ? signal("wait", "Ungraded")
      : t.Passed
        ? signal("good", "Pass")
        : signal("bad", "Fail");
function score(e) {
  const passed = e.Trials.filter((t) => t.Passed).length,
    total = db.Sets[e.Set].Cases.length * e.Repeats,
    ungraded = total - e.Trials.filter((t) => t.Passed != null).length;
  return { passed, total, ungraded };
}
function scoreBar(e) {
  const { passed, total, ungraded } = score(e),
    failed = total - passed - ungraded;
  return `<span class="score"><span class="meter" aria-hidden="true"><i class="good" style="width:${(100 * passed) / total}%"></i><i class="bad" style="width:${(100 * failed) / total}%"></i></span><span><span class="value">${passed}/${total}</span> passed${ungraded ? ` · ${ungraded} ungraded` : ""}</span></span>`;
}
function experimentTitle(e) {
  const { passed, total, ungraded } = score(e);
  return `${esc(e.Revision ? e.Name : db.Sets[e.Set].Name)} · ${passed}/${total} passed${ungraded ? ` · ${ungraded} ungraded` : ""}`;
}
function experimentSummary(e) {
  return `${e.Revision ? "Imported for " + e.Revision.slice(0, 7) : "Graded recording"} · ${day(e.Created)} · ${e.Created.slice(11, 16)} UTC`;
}
function rowsOf(kind, list) {
  if (!list.length) return empty("Nothing linked yet.");
  return list
    .map((x) => {
      if (kind === "experiment")
        return btn(
          "experiment:" + x.ID,
          `<span class="main"><span class="title">${x.Revision ? esc(x.Name) : `${day(x.Created)} · ${x.Created.slice(11, 16)} UTC`}</span><span class="sub">${x.Revision ? experimentSummary(x) : "Graded recording"}</span></span>${scoreBar(x)}${chevron()}`,
          "item",
        );
      if (kind === "set") {
        const latest = vals(db.Experiments)
          .filter((e) => e.Set === x.ID && !e.Revision)
          .sort((a, b) => b.Created.localeCompare(a.Created))[0];
        const checks = x.Cases.reduce((n, c) => n + (c.Checks?.length || 0), 0);
        return btn(
          "set:" + x.ID,
          `<span class="main"><span class="title">${esc(x.Name)}</span><span class="sub">${plural(x.Cases.length, "case")} · ${plural(checks, "check")}</span></span>${latest ? scoreBar(latest) : `<span class="tag">Not graded</span>`}${chevron()}`,
          "item",
        );
      }
      return btn(
        "study:" + x.ID,
        `<span class="main"><span class="title">${esc(x.Name)}</span><span class="sub">${esc(x.Question || "No question")}</span></span><span class="muted sm">${plural((x.Sets || []).length, "set")}</span>${chevron()}`,
        "item",
      );
    })
    .join("");
}
function recordedText(id) {
  return sessions(id)
    .map((a) => a.Report?.Body || "Missing report")
    .join("\n\n");
}
function checks(i) {
  return byId("checks" + i)
    .value.split("\n")
    .map((x) => x.trim())
    .filter(Boolean);
}
// Define checks: one card per session with its report beside the checks.
function saveSet() {
  const parent = db.Sets[s.parent];
  const fields = s.picks
    .map((id, i) => {
      const a = cases[id],
        r = runs[a.n],
        old = parent?.Cases.find((c) => sourceID(c) === id);
      const commits = (r.Commits || []).map((c) => [
        c.sha,
        [c.sha.slice(0, 7), c.sha === a.head ? "reported head" : "", c.commit?.message?.split("\n")[0]]
          .filter(Boolean)
          .join(" · "),
      ]);
      const disabled = commits.some(([sha]) => sha === a.head) ? "" : "disabled";
      const review =
        a.stage === "review" && commits.length
          ? `<div class="fill-from"><div class="row wrap"><span class="muted sm">Start from a verdict at</span>${select("head" + i, "Expected PR head", [["", "Choose head commit"], ...commits.map(([sha, t]) => [sha, t.split(" · ")[0] + (sha === a.head ? " (reported)" : "")])], a.head)}</div><div class="row wrap">${btn("reject:" + i, a.legacyHead ? "Changes requested" : "Changes requested + autofix", "btn sm", disabled)}${btn("accept:" + i, "No blockers", "btn sm", disabled)}${a.legacyHead ? `<span class="muted sm">Checks commit and verdict only</span>` : ""}</div></div>`
          : "";
      return card(
        `<div class="casecard"><div class="stack"><div class="stack tight"><h3>${caseName(id)}</h3><span class="muted sm">${esc(r.Source.Title)}</span></div>${review}<label class="field"><span>Checks</span><textarea rows="5" id="checks${i}" placeholder="Review: NO BLOCKERS&#10;!Request: factory:autofix">${esc(old?.Checks?.join("\n") || "")}</textarea></label>${needsImport(id) ? signal("wait", "No recorded report · grade it with imported outputs") : ""}<p class="sm" id="preview${i}" role="status"></p></div><div class="stack tight recorded"><span class="muted sm">Recorded report</span><pre>${esc(recordedText(id))}</pre></div></div>`,
      );
    })
    .join("");
  return (
    head(parent ? "Edit checks in a copy" : "New eval set", {
      trail: crumbs([
        "cancel",
        parent
          ? esc(parent.Name)
          : { stage: stages[s.stage]?.name || "Stage", trace: "Run", evals: "Evals" }[s.prev] || "Back",
      ]),
      sub: `<span>${plural(s.picks.length, "case")}</span><span>One check per line. Each line must appear in the report; start it with <code>!</code> if it must not.</span>`,
    }) +
    card(
      `<div class="form">${field("name", "Set name", parent ? parent.Name + " · copy" : "", "e.g. Review verdicts")}${studySelect("")}</div>`,
      "pad",
    ) +
    fields +
    `<div class="savebar"><span role="status" id="ready" class="fill"></span><span class="muted sm optional">Saved checks are locked. Edit later in a copy.</span>${btn("freeze", "Save set", "btn primary")}</div>`
  );
}
function caseRow(c) {
  const id = sourceID(c),
    report = recordedText(id),
    lines = c.Checks || [],
    misses = lines.filter((line) => !matchesCheck(report, line)).length;
  const status = needsImport(id)
    ? signal("wait", "Missing report")
    : !lines.length
      ? `<span class="tag">No checks</span>`
      : misses
        ? signal("wait", plural(misses, "check") + " won’t match")
        : `<span class="muted sm">${plural(lines.length, "check")}</span>`;
  const list = lines
    .map(
      (line) =>
        `<li><span class="muted">${line.startsWith("!") ? "Must not contain" : "Contains"}</span> <code>${esc(line.replace(/^!/, ""))}</code></li>`,
    )
    .join("");
  return `<details class="item case"><summary><span class="main"><span class="title">${labelFor(c)}</span><span class="sub">${esc(runs[c.Source].Source.Title)}</span></span>${status}</summary><div class="dbody">${list ? `<ul class="checks">${list}</ul>` : "<p>Edit checks in a copy to grade this case.</p>"}<div class="row wrap">${sourceButton(c)}</div>${details("Recorded report", report)}</div></details>`;
}
function setView() {
  const x = db.Sets[s.set],
    experiments = vals(db.Experiments)
      .filter((e) => e.Set === x.ID)
      .sort((a, b) => b.Created.localeCompare(a.Created)),
    ready = x.Cases.filter((c) => c.Checks?.length && !needsImport(sourceID(c))).length,
    importOnly = x.Cases.filter((c) => needsImport(sourceID(c))).length,
    groups = vals(db.Studies).filter((g) => g.Sets?.includes(x.ID));
  // Without gradable recordings, imported outputs are the only way to a score.
  const compare = btn(
    "benchmark:" + x.ID,
    ic("compare") + "Compare revisions",
    ready ? "link" : "btn primary",
  );
  const checksCount = x.Cases.reduce((n, c) => n + (c.Checks?.length || 0), 0);
  return (
    head(esc(x.Name), {
      trail: crumbs(["go:evals", "Evals"]),
      sub: `<span>${plural(x.Cases.length, "case")}</span><span>${plural(checksCount, "check")}</span>${groups.map((g) => btn("study:" + g.ID, esc(g.Name), "link")).join("")}${x.Parent && db.Sets[x.Parent] ? `<span>Copy of ${btn("set:" + x.Parent, esc(db.Sets[x.Parent].Name), "link")}</span>` : ""}`,
      actions:
        btn("derive", "Edit in a copy", "btn") +
        (ready ? btn("grade", "Grade " + plural(ready, "recording"), "btn primary") : compare),
    }) +
    (importOnly
      ? note(
          ready
            ? `${plural(importOnly, "case")} ${importOnly === 1 ? "has" : "have"} no recorded report. Grading the recording leaves ${importOnly === 1 ? "it" : "them"} ungraded; compare revisions to grade ${importOnly === 1 ? "it" : "them"} from imported outputs.`
            : "No case has a recorded report, so the recording can’t be graded. Compare revisions to import outputs for each commit and grade those.",
          "info",
        )
      : "") +
    sec(
      "Results",
      card(
        experiments.length
          ? rowsOf("experiment", experiments)
          : empty(
              ready
                ? "Not graded yet. Grading checks each recorded report locally, with no new runs."
                : "No results yet. Import outputs from Compare revisions to grade these cases.",
            ),
      ),
      ready ? compare : "",
      experiments.length || null,
    ) +
    sec("Cases", card(x.Cases.map(caseRow).join("")), "", x.Cases.length) +
    disclosure(
      "Grading options",
      `<p class="sm muted">Vally grades offline with ${esc(x.Grader)}.</p>${studySelect(groups[0]?.ID)}`,
    )
  );
}
// The stage with the most reports not graded yet, where selection is most useful.
function startStage() {
  const open = (k) => matches(k).filter((id) => !pickBlock(id) && coverage(id) === "gap").length;
  return stageKeys().reduce((best, k) => (open(k) > open(best) ? k : best), stageKeys()[0]);
}
function evalsView() {
  const sets = vals(db.Sets),
    studies = vals(db.Studies);
  return (
    head("Evals", {
      sub: "Grade recorded factory sessions against checks you write.",
      actions: s.picks.length
        ? btn("save", `Create set from ${plural(s.picks.length, "case")}`, "btn primary")
        : runOrder.length
          ? btn("stage:" + startStage(), "Select sessions", "btn primary")
          : btn("go:home", "Capture a run", "btn primary"),
    }) +
    sec(
      "Eval sets",
      card(
        sets.length
          ? rowsOf("set", sets)
          : empty("No sets yet. Select sessions on a stage or run, then create a set from them."),
      ),
      "",
      sets.length,
    ) +
    sec(
      "Studies",
      card(
        studies.length
          ? rowsOf("study", studies)
          : empty("Group related sets and results around a question."),
      ),
      btn("edit:", ic("plus") + "New study", "link"),
      studies.length,
    )
  );
}
function studyView() {
  const x = db.Studies[s.study];
  return (
    head(esc(x.Name), {
      trail: crumbs(["go:evals", "Evals"]),
      sub: esc(x.Question || ""),
      actions: btn("edit:" + x.ID, "Edit study", "btn"),
    }) +
    sec(
      "Eval sets",
      card(
        rowsOf(
          "set",
          (x.Sets || []).map((id) => db.Sets[id]),
        ),
      ),
    ) +
    sec(
      "Results",
      card(
        rowsOf(
          "experiment",
          (x.Experiments || []).map((id) => db.Experiments[id]),
        ),
      ),
    )
  );
}
function organize() {
  const g = db.Studies[s.study] || {};
  const check = (kind, title) =>
    `<fieldset class="stack tight"><legend>${title}</legend>${
      vals(db[kind])
        .map(
          (x) =>
            `<label class="check"><input type="checkbox" name="${kind}" value="${x.ID}" ${g[kind]?.includes(x.ID) ? "checked" : ""}>${x.Trials ? experimentTitle(x) : esc(x.Name)}</label>`,
        )
        .join("") || `<span class="muted">None saved yet</span>`
    }</fieldset>`;
  return (
    head(g.ID ? "Edit study" : "New study", { trail: crumbs(["cancel", "Back"]) }) +
    card(
      `<div class="stack">${field("name", "Name", g.Name || "", "e.g. Scope discipline")}${field("question", "Question", g.Question || "", "What do you want to learn?")}<div class="form">${check("Sets", "Eval sets")}${check("Experiments", "Results")}</div><div>${btn("store", "Save study", "btn primary")}</div></div>`,
      "pad",
    )
  );
}
function trialBody(t, c, experiment) {
  if (!t) return empty("No recorded trial.");
  const results = t.Result?.gradeResult.details || [];
  const evidence = results.map(({ passed }, i) => {
    const line = c.Checks[i],
      negative = line.startsWith("!");
    const verb = negative
      ? passed
        ? "Doesn’t contain"
        : "Should not contain"
      : passed
        ? "Contains"
        : "Missing";
    return `<li class="${passed ? "ok" : "no"}">${ic(passed ? "check" : "x")}<span>${verb} <code>${esc(line.replace(/^!/, ""))}</code></span></li>`;
  });
  const technical =
    (experiment
      ? details("Provenance", {
          ID: experiment.ID,
          Created: experiment.Created,
          Revision: experiment.Revision || "Unknown deployment",
          Model: experiment.Model,
          Harness: experiment.Harness,
          Events: experiment.Events,
          Vally: experiment.Vally,
        })
      : "") +
    (t.Trace ? details("Supplied trace", t.Trace) : "") +
    (t.Result
      ? details("Vally trajectory and grades", t.Result) +
        details("Grading inputs", { Spec: t.Spec, ATIF: t.ATIF })
      : "");
  const failed = evidence.filter((_, i) => !results[i].passed),
    passed = evidence.filter((_, i) => results[i].passed);
  const message = esc(t.Error || (!results.length && t.Result?.gradeResult.evidence) || "");
  return `${message ? `<p>${message}</p>` : ""}${evidence.length ? `<ul class="evidence-list">${failed.join("")}${passed.join("")}</ul>` : ""}${t.Report ? details("Graded report", t.Report) : "<p class='muted'>No output</p>"}${technical ? disclosure("Technical details", technical) : ""}`;
}
function experiment() {
  const e = db.Experiments[s.experiment];
  s.trial ??= Math.max(
    0,
    e.Trials.findIndex((t) => t.Passed === false),
  );
  const set = db.Sets[e.Set],
    t = e.Trials[s.trial],
    missing = set.Cases.length * e.Repeats - e.Trials.length,
    getCase = (t) => set.Cases.find((c) => c.Hash === t.Case);
  const list = e.Trials.map((x, i) =>
    btn(
      "trial:" + i,
      `<span class="main"><span class="title">${labelFor(getCase(x))}</span>${e.Repeats > 1 ? `<span class="sub">Repeat ${x.Repeat}</span>` : ""}</span>${outcome(x)}`,
      "item",
      i === s.trial ? 'aria-current="true"' : "",
    ),
  ).join("");
  return (
    head(esc(e.Revision ? e.Name : set.Name), {
      trail: crumbs(["go:evals", "Evals"], ["set:" + e.Set, esc(set.Name)]),
      sub: `${scoreBar(e)}<span>${experimentSummary(e)}</span>`,
      actions: e.Revision ? btn("benchmark:" + e.Set, ic("compare") + "Compare revisions", "btn") : "",
    }) +
    (missing
      ? note(
          `${plural(missing, "trial")} missing from the import. Comparison requires every case and repeat.`,
          "alert",
        )
      : "") +
    `<div class="split card results"><div class="trials">${list}</div><div class="detail evidence"><div class="dhead"><div class="stack tight"><h2>${labelFor(getCase(t))}${e.Repeats > 1 ? " · Repeat " + t.Repeat : ""}</h2>${outcome(t)}</div>${sourceButton(getCase(t))}</div>${trialBody(t, getCase(t), e)}</div></div>`
  );
}
function matchesCheck(report, line) {
  return report.includes(line.replace(/^!/, "")) !== line.startsWith("!");
}
function updateReady() {
  let n = 0,
    invalid = false;
  s.picks.forEach((id, i) => {
    const preview = byId("preview" + i),
      lines = checks(i);
    preview.textContent = "";
    if (lines.some((line) => line === "!" || line.includes("${"))) {
      preview.textContent = "Use literal text. Add text after ! and remove ${ expressions.";
      invalid = true;
      return;
    }
    if (!lines.length || needsImport(id)) return;
    n++;
    const report = recordedText(id);
    const misses = lines.flatMap((line) => {
      const negative = line.startsWith("!"),
        text = line.replace(/^!/, "");
      if (matchesCheck(report, line)) return [];
      const expected = `<code>${esc(text)}</code>`;
      if (negative) return `Found ${expected}, which should be absent.`;
      const verdict = text.match(/^(Review: |## )(NO BLOCKERS|CHANGES REQUESTED)$/);
      const actual = verdict && report.match(/^(?:Review: |## )(NO BLOCKERS|CHANGES REQUESTED)\s*$/m);
      return `Missing ${expected}.${actual ? ` The report says <code>${esc(actual[0].trim())}</code>.` : ""}`;
    });
    preview.innerHTML = misses.length
      ? signal("wait", `${plural(misses.length, "check")} would fail on this recording`) +
        "<br>" +
        misses.join("<br>")
      : signal("good", "All checks match the recording");
  });
  const name = byId("name").value.trim();
  byId("ready").textContent = !name
    ? "Name the set to save it"
    : invalid
      ? "Fix invalid checks"
      : `${n} of ${s.picks.length} ready to grade`;
  root.querySelector('[data-do="freeze"]').disabled = invalid || !name;
}
