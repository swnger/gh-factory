const byId = (id) => document.getElementById(id);
const studySelect = (id) =>
  `<label class="field">Study${select("group", "Study", [["", "No study"], ...choices(vals(db.Studies))], id)}</label>`;
const sourceButton = (c) => btn("attempt:" + sourceID(c), "Source trace", "link");
const labelFor = (c) => caseName(sourceID(c)) + " " + (cases[sourceID(c)].sha || "");
const outcome = (t) =>
  !t
    ? "Missing"
    : t.Passed == null
      ? signal("wait", "Ungraded")
      : t.Passed
        ? signal("good", "Pass")
        : signal("bad", "Fail");
function experimentSummary(e) {
  const passed = e.Trials.filter((t) => t.Passed).length,
    failed = e.Trials.filter((t) => t.Passed === false).length,
    ungraded = db.Sets[e.Set].Cases.length * e.Repeats - passed - failed;
  return `${e.Revision.slice(0, 7) || "Recording"} · ${e.Created.slice(0, 19).replace("T", " ")} UTC · ${passed} passed · ${failed} failed · ${ungraded} ungraded`;
}
function rows(kind, list) {
  return `<div class="list">${
    list
      .map((x) => {
        const info = x.Cases
          ? plural(x.Cases.length, "case") + " · " + x.Grader
          : x.Trials
            ? experimentSummary(x)
            : esc(x.Question);
        return entry(
          kind + ":" + x.ID,
          kind === "study" ? "folder" : kind,
          esc(x.Name),
          info,
          tag(x.ID.slice(0, 8)),
        );
      })
      .join("") || section("Nothing linked yet.")
  }</div>`;
}
function saveSet() {
  const parent = db.Sets[s.parent];
  const fields = s.picks
    .map((id, i) => {
      const a = cases[id],
        old = parent?.Cases.find((c) => sourceID(c) === id);
      const reports = (a.ID ? [a] : runs[a.n].spans)
        .map((x) => x.Report?.Body || "Report unavailable")
        .join("\n\n");
      const commits = runs[a.n].Commits || [];
      const review =
        a.stage === "review" && commits.length
          ? `<div class="row wrap">${select("head" + i, "Expected PR head", [["", "Choose expected head"], ...commits.map((c) => [c.sha, c.sha.slice(0, 10)])], "")}${btn("reject:" + i, "Request fix", "btn")}${btn("accept:" + i, "Clean", "btn")}</div>`
          : "";
      return `<div class="stack"><h2>${caseName(id)}</h2>${details("Inspect recorded output", reports)}${review}<label class="field">Expected text<textarea rows="5" id="checks${i}" placeholder="One literal per line">${esc(old?.Checks?.join("\n") || "")}</textarea></label></div>`;
    })
    .join("");
  return (
    head("Save trace set", tag(plural(s.picks.length, "case")), back("cancel", "Back")) +
    section(
      `<div class="form">${field("name", "Set name", parent ? parent.Name + " · derived" : "")}${studySelect("")}</div>${note("Define expected text independently of the output. Each line must appear, case sensitive. Start a line with ! to forbid it. Blank cases can be saved but cannot be graded. Full trace checks search all reports together.")}<div class="columns">${fields}</div><div class="row">${btn("freeze", s.evaluate ? "Save and review checks" : "Save set", "btn main")}</div>`,
    )
  );
}
function setView() {
  const x = db.Sets[s.set],
    groups = vals(db.Studies).filter((g) => g.Sets?.includes(x.ID));
  return (
    head(
      esc(x.Name),
      btn("derive", "Derive set", "btn"),
      back("go:sets", "Trace sets") +
        tag(x.Grader) +
        btn("benchmark:" + x.ID, ic("compare") + "Compare revisions", "link") +
        (x.Parent ? btn("set:" + x.Parent, "Parent set", "link") : ""),
    ) +
    section(
      x.Cases.map(
        (c) =>
          `<div class="stack"><div class="row between"><h2>${labelFor(c)}</h2>${sourceButton(c)}</div>${pre(c.Checks?.join("\n") || "No checks frozen")}${details("Frozen case · " + c.Hash.slice(0, 10), c)}</div>`,
      ).join("") +
        note("Vally grades recorded text offline. No worker replay, model call or GitHub write.") +
        `<div class="row wrap">${studySelect(groups[0]?.ID)}${btn("grade", "Grade recording", "btn main")}</div><h2>Experiments</h2>`,
    ) +
    rows(
      "experiment",
      vals(db.Experiments).filter((e) => e.Set === x.ID),
    ) +
    section("<h2>Studies</h2>") +
    rows("study", groups)
  );
}
function studyView() {
  const x = db.Studies[s.study];
  return (
    head(esc(x.Name), btn("edit:" + x.ID, "Edit links", "btn"), back("go:studies", "Studies")) +
    section(esc(x.Question) + "<h2>Trace sets</h2>") +
    rows(
      "set",
      (x.Sets || []).map((id) => db.Sets[id]),
    ) +
    section("<h2>Experiments</h2>") +
    rows(
      "experiment",
      (x.Experiments || []).map((id) => db.Experiments[id]),
    )
  );
}
function organize() {
  const g = db.Studies[s.study] || {};
  const check = (kind) =>
    `<div class="stack"><h2>${kind}</h2>${
      vals(db[kind])
        .map(
          (x) =>
            `<label class="check"><input type="checkbox" name="${kind}" value="${x.ID}" ${g[kind]?.includes(x.ID) ? "checked" : ""}>${esc(x.Name)} · ${x.ID.slice(0, 8)}</label>`,
        )
        .join("") || "None saved yet"
    }</div>`;
  return (
    head(g.ID ? "Edit study" : "New study", "", back("cancel", "Back")) +
    section(
      field("name", "Study name", g.Name || "") +
        field("question", "Question", g.Question || "") +
        `<div class="columns">${check("Sets")}${check("Experiments")}</div><div>${btn("store", "Save study", "btn main")}</div>`,
    )
  );
}
function trialBody(t) {
  if (!t) return "No recorded trial.";
  return `${outcome(t)} ${esc(t.Error || t.Result?.gradeResult.evidence || "")}${(t.Result?.gradeResult.details || []).map((d) => `<div>${d.passed ? "✓" : "✗"} ${esc(d.evidence)}</div>`).join("")}${pre(t.Report || "No output")}${t.Trace ? details("Supplied trace", t.Trace) : ""}${t.Result ? details("Vally trajectory and grades", t.Result) + details("Grading inputs", { Spec: t.Spec, ATIF: t.ATIF }) : ""}`;
}
function experiment() {
  const e = db.Experiments[s.experiment],
    set = db.Sets[e.Set],
    t = e.Trials[s.trial],
    missing = set.Cases.length * e.Repeats - e.Trials.length,
    getCase = (t) => set.Cases.find((c) => c.Hash === t.Case);
  return (
    head(
      esc(e.Name),
      tag("Vally " + esc(e.Vally)),
      back("go:exps", "Experiments") +
        btn("set:" + e.Set, esc(set.Name), "link") +
        btn("benchmark:" + e.Set, ic("compare") + "Compare revisions", "link"),
    ) +
    (missing
      ? hint(
          `${plural(missing, "trial")} missing from the import. Comparison requires every case and repeat.`,
        )
      : "") +
    section(
      `<div class="columns"><div>${e.Trials.map((t, i) => entry("trial:" + i, "trace", labelFor(getCase(t)), "Repeat " + t.Repeat, outcome(t))).join("")}${details("Provenance", { ID: e.ID, Created: e.Created, Revision: e.Revision || "Unknown deployment", Model: e.Model, Harness: e.Harness, Events: e.Events })}</div><div class="stack"><div class="row between"><h2>${labelFor(getCase(t))} · ${t.Repeat}</h2>${sourceButton(getCase(t))}</div>${trialBody(t)}</div></div>`,
    )
  );
}
function render() {
  const pages = {
    blueprint,
    trace,
    save: saveSet,
    set: setView,
    study: studyView,
    organize,
    compare: experiment,
    revisions,
    runs: () =>
      head("Factory runs", "", back("go:blueprint", "Blueprint")) +
      runOrder
        .map((n) =>
          entry(
            "attempt:" + n + ".0",
            "trace",
            "#" + runs[n].n + " " + esc(runs[n].Source.Title),
            `${runs[n].PR ? "PR #" + runs[n].PR + " · " : ""}${plural(runs[n].spans.length, "session")} · ${runs[n].Captured.slice(0, 10)}`,
          ),
        )
        .join(""),
    sets: () =>
      head("Trace sets", btn("go:blueprint", "Select cases", "btn main")) + rows("set", vals(db.Sets)),
    exps: () =>
      head("Experiments", btn("go:sets", "Choose set", "btn main")) +
      rows("experiment", vals(db.Experiments)),
    studies: () => head("Studies", btn("edit:", "New study", "btn main")) + rows("study", vals(db.Studies)),
  };
  root.innerHTML = nav() + pages[s.page]();
}
async function request(body) {
  const res = await fetch("/api", {
    headers: { "X-Factory": "local", "Content-Type": "application/json" },
    method: body ? "POST" : "GET",
    body: body && JSON.stringify({ Version: db.Version, ...body }),
  });
  if (!res.ok) throw Error(await res.text());
  db = await res.json();
  prepare();
  return db.ID;
}
function pick(ids) {
  const remove = ids.every(selected);
  s.picks = s.picks.filter((x) => !ids.includes(x));
  if (!remove) s.picks.push(...ids);
}
function full(n, yes) {
  s.picks = s.picks.filter((x) => cases[x].n !== n);
  if (yes) s.picks.push(n + ".all");
}
root.onchange = (e) => {
  const x = e.target;
  if (x.dataset.pick) pick([x.dataset.pick]);
  else if (x.id === "full") full(s.overlay, x.checked);
  else if (["overlay", "base", "target", "rule", "bench", "left", "right"].includes(x.id)) {
    s[x.id] = x.value;
    s.pair = 0;
  } else return;
  render();
};
root.onclick = async (e) => {
  const button = e.target.closest("[data-do],[data-wire]");
  if (!button) return;
  const [act, v] = (button.dataset.do || "focus:" + button.dataset.wire).split(":");
  const page = s.page;
  try {
    switch (act) {
      case "reject":
      case "accept": {
        const sha = byId("head" + v).value;
        if (!sha) throw Error("Choose the expected PR head first.");
        byId("checks" + v).value =
          "Head SHA: `" +
          sha +
          "`\n" +
          (act === "reject"
            ? "Review: CHANGES REQUESTED\nVerification: FAIL\nRequest: factory:autofix"
            : "Review: NO BLOCKERS\nVerification: PASS\n!Request: factory:autofix");
        return;
      }
      case "go":
        s.page = v;
        break;
      case "focus":
        s.focus = decodeURIComponent(v);
        s.panel = "Attempts";
        break;
      case "panel":
      case "detail":
      case "mode":
        s[act] = v;
        break;
      case "coverage":
      case "trial":
      case "pair":
        s[act] = +v;
        break;
      case "explain":
        s.explain = !s.explain;
        break;
      case "attempt":
        s.returnPage = "go:" + page;
        s.page = "trace";
        s.detail = "Report";
        s.id = v.replace(/\.all$/, ".0");
        break;
      case "inspect":
        s.id = v;
        break;
      case "scope":
        if (v === "stages" && !selected(cases[s.id].n + ".all")) return;
        full(cases[s.id].n, v === "full");
        break;
      case "pickRun":
        pick(runs[cases[s.id].n].spans.map((x) => x.id));
        break;
      case "pick":
        pick(available());
        break;
      case "gaps":
        pick(available().filter((id) => coverage(id) !== "direct" && !selected(id)));
        break;
      case "clear":
        s.picks = [];
        break;
      case "derive":
      case "save":
      case "evaluate":
        s.prev = page;
        s.parent = act === "derive" ? s.set : "";
        s.evaluate = act === "evaluate";
        s.page = "save";
        s.oldPicks = s.picks;
        if (s.parent) s.picks = db.Sets[s.parent].Cases.map(sourceID);
        else if (!s.picks.length) s.picks = available();
        break;
      case "cancel":
        if (page === "save") s.picks = s.oldPicks;
        s.page = s.prev;
        break;
      case "set":
      case "study":
        s[act] = v;
        s.page = act;
        break;
      case "experiment":
        s.experiment = v;
        s.trial = 0;
        s.page = "compare";
        break;
      case "benchmark": {
        const e = page === "compare" ? db.Experiments[s.experiment] : null;
        if (e?.Revision) {
          const index = db.Revisions.findIndex((rev) => rev.SHA === e.Revision);
          if (index < 0)
            throw Error(
              `Restart the UI with --ref ${e.Revision} and a second --ref to compare this experiment.`,
            );
          if (index === Number(s.base)) s.left = e.ID;
          else {
            s.target = index;
            s.right = e.ID;
          }
        }
        s.bench = v;
        s.mode = "Performance";
        s.pair = 0;
        s.page = "revisions";
        break;
      }
      case "edit":
        s.prev = page;
        s.study = v;
        s.page = "organize";
        break;
      case "showAttempts":
        s.focus = v;
        s.panel = "Attempts";
        s.page = "blueprint";
        break;
      case "freeze":
      case "grade":
      case "store": {
        root.inert = true;
        const checked = (kind) =>
          [...root.querySelectorAll(`input[name=${kind}]:checked`)].map((x) => x.value);
        if (act === "store") {
          s.study = await request({
            Action: "study",
            Study: {
              ID: s.study,
              Name: byId("name").value,
              Question: byId("question").value,
              Sets: checked("Sets"),
              Experiments: checked("Experiments"),
            },
          });
          s.page = "study";
        } else if (act === "freeze") {
          const Cases = s.picks.map((id, i) => ({
            Source: cases[id].n,
            Session: cases[id].ID || "",
            Checks: byId("checks" + i)
              .value.split("\n")
              .map((x) => x.trim())
              .filter(Boolean),
          }));
          s.set = await request({
            Action: "freeze",
            Set: { Name: byId("name").value, Parent: s.parent, Cases },
            StudyID: byId("group").value,
          });
          s.page = "set";
          s.picks = [];
        } else {
          button.textContent = "Grading locally…";
          s.experiment = await request({ Action: "grade", SetID: s.set, StudyID: byId("group").value });
          s.trial = 0;
          s.page = "compare";
        }
        break;
      }
    }
    render();
    if (page !== s.page) window.scrollTo(0, 0);
  } catch (err) {
    if (act === "grade") button.textContent = "Grade recording";
    alert(err.message);
  } finally {
    root.inert = false;
  }
};
window.addEventListener("resize", () => {
  if (db && s.page === "blueprint") render();
});
window.addEventListener("DOMContentLoaded", () =>
  request()
    .then(render)
    .catch((err) => (root.textContent = err.message)),
);
