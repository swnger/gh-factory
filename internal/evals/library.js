const byId = (id) => document.getElementById(id);
const studySelect = (id) =>
  `<label class="field">Study (optional)${select("group", "Study", [["", "No study"], ...choices(vals(db.Studies))], id)}</label>`;
const sourceButton = (c) => btn("attempt:" + sourceID(c), "Source trace", "link");
const labelFor = (c) => caseName(sourceID(c));
const outcome = (t) =>
  !t
    ? "Missing"
    : t.Passed == null
      ? signal("wait", "Ungraded")
      : t.Passed
        ? signal("good", "Pass")
        : signal("bad", "Fail");
function experimentTitle(e) {
  const passed = e.Trials.filter((t) => t.Passed).length,
    set = db.Sets[e.Set],
    total = set.Cases.length * e.Repeats,
    ungraded = total - e.Trials.filter((t) => t.Passed != null).length;
  return `${esc(e.Revision ? e.Name : set.Name)} · ${passed}/${total} passed${ungraded ? ` · ${ungraded} ungraded` : ""}`;
}
function experimentSummary(e) {
  return `${e.Revision ? "Imported revision " + e.Revision.slice(0, 7) : "Recorded GitHub output"} · ${e.Created.slice(0, 19).replace("T", " ")} UTC`;
}
function rows(kind, list) {
  return `<div class="list">${
    list
      .map((x) => {
        const info = x.Cases
          ? plural(x.Cases.length, "case")
          : x.Trials
            ? experimentSummary(x)
            : esc(x.Question);
        return entry(
          kind + ":" + x.ID,
          kind === "study" ? "folder" : kind,
          x.Trials ? experimentTitle(x) : esc(x.Name),
          info,
        );
      })
      .join("") || section("Nothing linked yet.")
  }</div>`;
}
function sessions(id) {
  const a = cases[id];
  return a.ID ? [a] : runs[a.n].spans;
}
function missingReport(id) {
  return sessions(id).some((a) => !a.Report?.Body?.trim());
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
function saveSet() {
  const parent = db.Sets[s.parent];
  const fields = s.picks
    .map((id, i) => {
      const a = cases[id],
        old = parent?.Cases.find((c) => sourceID(c) === id);
      const commits = (runs[a.n].Commits || []).map((c) => [
        c.sha,
        [c.sha.slice(0, 7), c.sha === a.head ? "Reported head" : "", c.commit?.message?.split("\n")[0]]
          .filter(Boolean)
          .join(" · "),
      ]);
      const disabled = commits.some(([sha]) => sha === a.head) ? "" : "disabled";
      const review =
        a.stage === "review" && commits.length
          ? disclosure(
              "Build from verdict",
              `<div class="stack tight"><p class="sm">Confirm the expected commit.${a.legacyHead ? " This format checks only the commit and verdict." : ""}</p><div class="row wrap">${select("head" + i, "Expected PR head", [["", "Choose expected head"], ...commits], a.head)}${btn("reject:" + i, a.legacyHead ? "Expect changes requested" : "Expect changes and autofix", "btn", disabled)}${btn("accept:" + i, "Expect no blockers", "btn", disabled)}</div></div>`,
            )
          : "";
      return `<div class="stack ruled"><label class="field">${caseName(id)}<textarea rows="4" id="checks${i}" placeholder="Expected text, one check per line">${esc(old?.Checks?.join("\n") || "")}</textarea></label>${missingReport(id) ? signal("wait", "Missing report · recording will stay ungraded") : ""}<p class="sm" id="preview${i}"></p><div class="row wrap options">${review}${details("Recorded report", recordedText(id))}</div></div>`;
    })
    .join("");
  return (
    head("Define checks", "", back("cancel", parent ? "Back to set" : "Back to selection")) +
    section(
      `${field("name", "Set name (required)", parent ? parent.Name + " · derived" : "")}
      <div class="columns">${fields}</div>
      <div class="row wrap options">${disclosure("Check syntax", "Checks are case-sensitive. <code>Review: NO BLOCKERS</code> must appear. <code>!Request: factory:autofix</code> must be absent. Full traces search all reports together. Blank cases stay ungraded.")}${disclosure("Link to study", studySelect(""))}</div>
      <div class="row wrap">${btn("freeze", "Save set", "btn main")}<span role="status" id="ready"></span><span class="muted sm">Saving locks checks. Edit later in a copy.</span></div>`,
    )
  );
}
function caseRow(c) {
  const id = sourceID(c),
    report = recordedText(id),
    lines = c.Checks || [],
    misses = lines.filter((line) => !matchesCheck(report, line)).length;
  const status = missingReport(id)
    ? "Missing report"
    : !lines.length
      ? "No checks"
      : misses
        ? signal("wait", plural(misses, "check") + " won’t match the recording")
        : plural(lines.length, "check");
  const checks = lines
    .map(
      (line) =>
        `<div>${line.startsWith("!") ? "Must not contain" : "Must contain"} <code>${esc(line.replace(/^!/, ""))}</code></div>`,
    )
    .join("");
  return `<div class="ruled"><details><summary>${labelFor(c)} <span class="muted">${status}</span></summary><div class="stack">${sourceButton(c)}${checks || "Edit checks in a copy to grade this case."}${details("Recorded report", report)}${details("Frozen case", c)}</div></details></div>`;
}
function setView() {
  const x = db.Sets[s.set],
    experiments = vals(db.Experiments)
      .filter((e) => e.Set === x.ID)
      .sort((a, b) => b.Created.localeCompare(a.Created)),
    ready = x.Cases.filter((c) => c.Checks?.length && !missingReport(sourceID(c))).length,
    groups = vals(db.Studies).filter((g) => g.Sets?.includes(x.ID));
  return (
    head(
      esc(x.Name),
      btn("grade", "Grade " + plural(ready, "recording"), "btn main", ready ? "" : "disabled"),
      back("go:sets", "Trace sets") +
        btn("benchmark:" + x.ID, ic("compare") + "Compare revisions", "link") +
        (x.Parent ? btn("set:" + x.Parent, "Parent set", "link") : ""),
    ) +
    section(
      `<div class="row between wrap"><h2>${ready} of ${x.Cases.length} ready to grade</h2>${btn("derive", "Edit checks in a copy", "link")}</div>` +
        x.Cases.map(caseRow).join("") +
        disclosure(
          "Grading options",
          `Vally checks reports offline with ${esc(x.Grader)}. ${studySelect(groups[0]?.ID)}`,
        ) +
        (experiments.length ? "<h2>Experiments</h2>" : ""),
    ) +
    (experiments.length ? rows("experiment", experiments) : "") +
    (groups.length ? section("<h2>Studies</h2>") + rows("study", groups) : "")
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
function trialBody(t, c, experiment) {
  if (!t) return "No recorded trial.";
  const results = t.Result?.gradeResult.details || [];
  const failed = results.some((d) => !d.passed);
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
    return `<div><strong class="${passed ? "good" : "bad"}">${passed ? "✓" : "✗"}</strong> ${verb} <code>${esc(line.replace(/^!/, ""))}</code></div>`;
  });
  const failures = evidence.filter((_, i) => !results[i].passed).join("");
  const passed = evidence.filter((_, i) => results[i].passed).join("");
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
  return `<div>${outcome(t)} ${esc(t.Error || (!results.length && t.Result?.gradeResult.evidence) || "")}</div>${failures}${passed && (failed || !experiment) ? disclosure("Passed checks", passed) : passed}${t.Report ? details("Full report", t.Report) : "No output"}${technical ? disclosure("Technical details", technical) : ""}`;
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
  return (
    head(
      experimentTitle(e),
      btn("benchmark:" + e.Set, "Compare revisions", "link"),
      back("go:exps", "Experiments") +
        btn("set:" + e.Set, "Source set", "link") +
        `<span class="muted">${e.Revision ? "Imported · " + e.Revision.slice(0, 7) : "Recording · deployment unknown"}</span>`,
    ) +
    (missing
      ? hint(
          `${plural(missing, "trial")} missing from the import. Comparison requires every case and repeat.`,
        )
      : "") +
    section(
      `<div class="columns"><div>${e.Trials.map((t, i) => entry("trial:" + i, "trace", labelFor(getCase(t)), e.Repeats > 1 ? "Repeat " + t.Repeat : "", outcome(t))).join("")}</div><div class="stack evidence"><div class="row between"><h2>${labelFor(getCase(t))}${e.Repeats > 1 ? " · Repeat " + t.Repeat : ""}</h2>${sourceButton(getCase(t))}</div>${trialBody(t, getCase(t), e)}</div></div>`,
    )
  );
}
function pageHash() {
  switch (s.page) {
    case "blueprint":
      return "";
    case "revisions":
      return comparisonHash();
    case "trace":
      return "#trace?" + new URLSearchParams({ id: s.id, tab: s.detail });
    case "compare":
      return "#experiment?" + new URLSearchParams({ id: s.experiment, trial: s.trial });
    case "study":
    case "set":
      return `#${s.page}?` + new URLSearchParams({ id: s[s.page] });
    case "save":
    case "organize":
      // Unsaved forms belong to the page that opened them.
      return location.hash;
    default:
      return "#" + s.page;
  }
}
function restorePage(hash) {
  if (hash.startsWith(comparePrefix)) return restoreComparison(hash);
  const [page, query] = hash.slice(1).split("?");
  const params = new URLSearchParams(query);
  const id = params.get("id");
  s.page = "blueprint";
  if (["runs", "sets", "exps", "studies"].includes(page)) s.page = page;
  else if (page === "trace" && Object.hasOwn(cases, id) && cases[id].id) {
    s.page = "trace";
    s.id = id;
    const tab = params.get("tab");
    s.detail = ["Inputs", "Log", "History"].includes(tab) ? tab : "Report";
  } else if (page === "experiment" && Object.hasOwn(db.Experiments, id)) {
    s.page = "compare";
    s.experiment = id;
    const trial = params.get("trial");
    s.trial = /^\d+$/.test(trial) && db.Experiments[id].Trials[+trial] ? +trial : null;
  } else if (
    (page === "set" && Object.hasOwn(db.Sets, id)) ||
    (page === "study" && Object.hasOwn(db.Studies, id))
  ) {
    s.page = page;
    s[page] = id;
  }
}
function render(restoring = false) {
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
      head(
        "Trace sets",
        btn("go:blueprint", runOrder.length ? "Select cases" : "Capture a run", "btn main"),
      ) +
      (keys(db.Sets).length
        ? rows("set", vals(db.Sets))
        : hint("Select attempts and save their checks as a set.")),
    exps: () =>
      head(
        "Experiments",
        keys(db.Sets).length
          ? btn("go:sets", "Grade a set", "btn main")
          : btn("go:blueprint", "Start on blueprint", "btn main"),
      ) +
      (keys(db.Experiments).length
        ? rows(
            "experiment",
            vals(db.Experiments).sort((a, b) => b.Created.localeCompare(a.Created)),
          )
        : hint("Grade a set or import outputs to see results here.")),
    studies: () =>
      head("Studies", btn("edit:", "New study", "btn main")) +
      (keys(db.Studies).length
        ? rows("study", vals(db.Studies))
        : hint("Group related sets and experiments around a question.")),
  };
  root.innerHTML = nav() + pages[s.page]();
  s.notice = "";
  const hash = pageHash();
  if (hash !== location.hash) {
    const url = location.pathname + location.search + hash;
    if (restoring || hash.split("?")[0] === location.hash.split("?")[0])
      history.replaceState(history.state, "", url);
    else history.pushState({ fromApp: true }, "", url);
  }
  if (byId("pickAll")) byId("pickAll").indeterminate = !byId("pickAll").checked && available().some(selected);
  if (s.page === "compare")
    root.querySelector(`[data-do="trial:${s.trial}"]`).setAttribute("aria-current", "true");
  if (s.page === "save") updateReady();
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
    if (!lines.length || missingReport(id)) return;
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
      ? signal("wait", `Preview: ${plural(misses.length, "check")} would fail`) + "<br>" + misses.join("<br>")
      : signal("good", "Preview: all checks match the recording");
  });
  const name = byId("name").value.trim();
  byId("ready").textContent = !name
    ? "Enter a set name to save"
    : invalid
      ? "Fix invalid checks"
      : `${n} of ${s.picks.length} ready to grade`;
  root.querySelector('[data-do="freeze"]').disabled = invalid || !name;
}
root.oninput = ({ target }) => {
  if (s.page === "save") updateReady();
  if (target.id !== "issue" && target.id !== "pr") return;
  const [issue, pr] = ["issue", "pr"].map((id) => byId(id).value.trim());
  const valid = /^[1-9]\d*$/;
  const ok = valid.test(issue) && (!pr || valid.test(pr));
  byId("command").textContent =
    cli("capture") + " --issue " + (ok ? issue + (pr ? " --pr " + pr : "") : "NUMBER");
  root.querySelector('[data-do="copy"]').disabled = !ok;
  byId("feedback").textContent = ok ? "" : "Use positive numbers without #.";
};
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
  if (x.id.startsWith("head")) {
    for (const b of x.parentElement.querySelectorAll("button")) b.disabled = !x.value;
    return;
  }
  if (x.dataset.pick) pick([x.dataset.pick]);
  else if (x.id === "pickAll") pick(available());
  else if (x.id === "full") full(s.overlay, x.checked);
  else if (["overlay", "base", "target", "rule", "bench", "left", "right"].includes(x.id)) {
    s[x.id] = x.value;
    if (x.id === "base" || x.id === "target") {
      s.rule = null;
      s.autoPair = false;
    }
    s.pair = null;
  } else return;
  render();
  if (x.id === "overlay") byId("overlay").closest("details").open = true;
  const control = x.id ? byId(x.id) : root.querySelector(`[data-pick="${x.dataset.pick}"]`);
  control?.focus({ preventScroll: true });
  if (x.dataset.pick) control?.closest(".att,.spanRow").scrollIntoView({ block: "nearest" });
};
root.onclick = async (e) => {
  const button = e.target.closest("[data-do],[data-wire]");
  if (!button) return;
  const [act, v, index] = (button.dataset.do || "focus:" + button.dataset.wire).split(":");
  const page = s.page;
  const label = button.textContent;
  try {
    switch (act) {
      case "useRevision":
        s[index === "0" ? "base" : "target"] = +v;
        s.pair = null;
        break;
      case "template":
        await navigator.clipboard.writeText(button.previousElementSibling.textContent);
        button.textContent = "JSON copied";
        return;
      case "copy":
        await navigator.clipboard.writeText(byId("command").textContent);
        byId("feedback").textContent = "Command copied. Run it in your terminal before reloading.";
        return;
      case "reload":
        await request();
        if (!runOrder.length) {
          byId("feedback").textContent =
            "No runs yet. Check that capture finished in the directory shown above.";
          return;
        }
        if (page === "blueprint") s.panel = "Attempts";
        break;
      case "reject":
      case "accept": {
        const sha = byId("head" + v).value;
        if (byId("checks" + v).value.trim() && !confirm("Replace the checks for this case?")) return;
        byId("checks" + v).value = cases[s.picks[v]].legacyHead
          ? `Factory review ${sha}\n## ${act === "reject" ? "CHANGES REQUESTED" : "NO BLOCKERS"}`
          : "Head SHA: `" +
            sha +
            "`\n" +
            (act === "reject"
              ? "Review: CHANGES REQUESTED\nVerification: FAIL\nRequest: factory:autofix"
              : "Review: NO BLOCKERS\nVerification: PASS\n!Request: factory:autofix");
        updateReady();
        return;
      }
      case "rules":
        s.pair = null;
        s.autoPair = true;
        s.left = s.right = s.bench = null;
        s.mode = "Rules";
        s.page = "revisions";
        break;
      case "go":
        if (page === "save") s.picks = s.oldPicks;
        s.page = v;
        break;
      case "focus":
        s.focus = decodeURIComponent(v);
        s.panel = runOrder.length ? "Attempts" : "Definition";
        break;
      case "mode":
        if (v === "Performance" && s.autoPair) {
          Object.assign(s, latestComparison());
          s.autoPair = false;
        }
        s.mode = v;
        break;
      case "panel":
      case "detail":
        s[act] = v;
        break;
      case "coverage":
      case "trial":
      case "pair":
        s[act] = +v;
        break;
      case "traceBack":
        if (history.state?.fromApp) return history.back();
        s.page = "blueprint";
        break;
      case "attempt":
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
        pick(runs[cases[s.id].n].reportIDs);
        break;
      case "importCase":
        pick([s.id]);
        break;
      case "gaps":
        pick(available().filter((id) => coverage(id) === "gap" && !selected(id)));
        break;
      case "remove":
        pick([v]);
        break;
      case "clear":
        s.picks = [];
        break;
      case "derive":
      case "save":
        s.prev = page;
        s.parent = act === "derive" ? s.set : "";
        s.page = "save";
        s.oldPicks = s.picks;
        if (s.parent) s.picks = db.Sets[s.parent].Cases.map(sourceID);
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
        s.trial = index === undefined ? null : Number(index);
        s.page = "compare";
        break;
      case "benchmark": {
        s.autoPair = false;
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
        s.pair = null;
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
            Checks: checks(i),
          }));
          s.set = await request({
            Action: "freeze",
            Set: { Name: byId("name").value, Parent: s.parent, Cases },
            StudyID: byId("group").value,
          });
          s.page = "set";
          s.picks = s.parent ? s.oldPicks : [];
        } else {
          button.textContent = "Grading locally…";
          s.experiment = await request({ Action: "grade", SetID: s.set, StudyID: byId("group").value });
          s.trial = null;
          s.page = "compare";
        }
        break;
      }
    }
    render();
    if (page !== s.page) window.scrollTo(0, 0);
    else if (act === "focus" && window.innerWidth < 660) root.querySelector(".workhead").scrollIntoView();
    else if (act === "inspect" && window.innerWidth <= 735) root.querySelector(".detail").scrollIntoView();
    else if (act === "pair" || act === "trial")
      root.querySelector(".evidence")?.scrollIntoView({ block: "nearest" });
  } catch (err) {
    if (act === "grade") button.textContent = label;
    alert(err.message);
  } finally {
    root.inert = false;
  }
};
window.addEventListener("resize", () => {
  const map = root.querySelector(".map");
  if (map) map.outerHTML = layout(root.clientWidth);
});
function openLocation() {
  if (!db) return;
  if (s.page === "save") s.picks = s.oldPicks;
  restorePage(location.hash);
  if (s.notice) window.scrollTo(0, 0);
  render(true);
  if (s.page === "revisions") root.querySelector(".evidence")?.scrollIntoView({ block: "nearest" });
}
window.addEventListener("hashchange", openLocation);
window.addEventListener("DOMContentLoaded", () =>
  request()
    .then(openLocation)
    .catch((err) => (root.textContent = err.message)),
);
