let db, ref, stages, edges, runOrder, runs, cases;
const s = {
  page: "blueprint",
  overlay: "",
  focus: "review",
  panel: "Attempts",
  coverage: 1,
  picks: [],
  detail: "Report",
  base: null,
  target: 0,
  mode: "Rules",
};
const vals = Object.values,
  keys = Object.keys;
const pre = (x) => `<pre>${esc(typeof x === "string" ? x : JSON.stringify(x, null, 2))}</pre>`;
const disclosure = (label, body) => `<details><summary>${esc(label)}</summary>${body}</details>`;
const details = (label, x) => disclosure(label, pre(x));
const section = (x) => `<div class="section stack">${x}</div>`;
const hint = (x) => `<div class="hint">${ic("info")}<p>${x}</p></div>`;
const head = (title, actions = "", trail = "") =>
  `<div class="head">${trail ? `<div class="trail">${trail}</div>` : ""}<div class="row between wrap"><h1>${title}</h1>${actions}</div></div>`;
const elapsed = (t) => (t < 0 ? "Unknown" : `${Math.floor(t / 60)}m ${Math.floor(t % 60)}s`);
const secs = (t) => Date.parse(t) / 1000;
const caseName = (id) =>
  `#${runs[cases[id].n].n} ${cases[id].name}${cases[id].start ? " · " + cases[id].start : ""}`;
const sourceID = (c) =>
  c.Source + "." + (c.Session ? runs[c.Source].Attempts.findIndex((a) => a.ID === c.Session) : "all");
const stageName = (k) => esc(k[0].toUpperCase() + k.slice(1));
const choices = (list) => list.map((x) => [x.ID, x.Name]);
const visible = () => (s.overlay ? [s.overlay] : runOrder);
const selected = (id) => s.picks.includes(id);
const covered = new Map();
function prepare() {
  ref = db.Revisions[0];
  s.base ??= defaultBase();
  stages = Object.create(null);
  edges = Object.create(null);
  for (const [key, stage] of Object.entries(ref.Blueprint.Stages))
    stages[key] = { ...stage, name: stageName(key) };
  if (s.focus === "review" && !stages.review)
    s.focus = stages[ref.Blueprint.Start?.to] ? ref.Blueprint.Start.to : keys(stages)[0];
  const routes = [
    ["plan", "triage", "spec", "Plan"],
    ["bounded", "triage", "implement", "Bounded", "bounded_approval"],
    ["approval", "spec", "implement", "Approved", "plan_approval"],
    ["opened", "implement", "review", "PR opened", null, "pull_request_opened"],
    ["fix", "review", "remediate", "Autofix"],
    ["push", "remediate", "review", "New push", null, "pull_request_synchronize"],
  ];
  for (const [key, from, to, label, gate, event] of routes) {
    const src = stages[from],
      rule = Array.isArray(src?.to) && src.to.find((x) => x.stage === to);
    const trigger =
      event && ref.Automations?.some((a) => a.Stage === to && a.Triggers?.some((t) => t.event === event));
    if (stages[to] && src && (rule || trigger))
      edges[key] = {
        from,
        to,
        label,
        name: label,
        gate: src.gates?.[gate],
        event,
        rule: rule?.when || event,
      };
  }
  // Prefer the reference. A name absent there can identify a stage only
  // when the other revisions agree, never a route in this reference.
  const workers = new Map();
  for (const rev of db.Revisions) {
    for (const { Name, Stage } of rev.Automations || []) {
      const prior = workers.get(Name);
      if (prior?.rev === ref && rev !== ref) continue;
      if (!prior) workers.set(Name, { stage: Stage, rev });
      else if (prior.stage !== Stage) prior.stage = null;
    }
  }
  runs = db.Sources;
  cases = {};
  runOrder = vals(db.Current).sort((a, b) => runs[b].Issue - runs[a].Issue);
  for (const [n, r] of Object.entries(runs)) {
    r.n = r.Issue;
    r.start = secs(r.Source.created_at);
    r.duration = Math.max(
      1,
      ...r.Attempts.map((a) => Math.max(secs(a.completed_at), secs(a.created_at)) - r.start),
    );
    cases[n + ".all"] = { n, name: "Full trace" };
    r.spans = r.Attempts.map((a, i) => {
      const worker = workers.get(a.Automation);
      const stage = worker?.stage && stages[worker.stage] ? worker.stage : "other";
      const from = secs(a.created_at),
        to = secs(a.completed_at),
        id = n + "." + i;
      const report = a.Report?.Body?.trim() ? a.Report : null;
      const legacyHead = report?.Body.match(/^Factory review ([\da-f]{40})\s*$/m)?.[1];
      const sha =
        legacyHead || report?.Body.match(/(?:^|\n)(?:New )?[Hh]ead SHA: `?([\da-f]{40})/)?.[1] || "";
      const verdict =
        stage === "review" &&
        report?.Body.match(/^(?:Review: |## )(CHANGES REQUESTED|NO BLOCKERS)\s*$/m)?.[1];
      const name =
        stage === "review" && a.Trigger?.includes("for updated pull request")
          ? "Re-review"
          : esc(a.Automation.replace(/^Factory \/ /, ""));
      return (cases[id] = {
        ...a,
        Report: report,
        id,
        n,
        stage,
        mappedBy: stage !== "other" && worker.rev !== ref ? worker.rev.SHA : "",
        name,
        legacyHead,
        head: sha,
        from,
        to,
        start: a.created_at.slice(11, 19),
        end: to > 0 ? a.completed_at.slice(11, 19) : "unknown",
        posted: report?.created_at,
        left: (100 * (from - r.start)) / r.duration,
        width: Math.max(0, (100 * (to - from)) / r.duration),
        tone: !report || verdict === "CHANGES REQUESTED" ? "wait" : verdict ? "good" : "muted",
        label: !report
          ? "Missing report"
          : verdict === "CHANGES REQUESTED"
            ? "Changes requested"
            : verdict
              ? "No blockers"
              : "Report available",
      });
    });
    for (const group of vals(Object.groupBy(r.spans, (a) => a.name))) {
      if (group.length > 1) group.forEach((a, i) => (a.name += ` ${i + 1}`));
    }
    r.reportIDs = r.spans.filter((a) => a.Report).map((a) => a.id);
  }
  covered.clear();
  if (!runOrder.length) s.focus = "";
  else if (s.page === "blueprint" && !matches(s.focus).length)
    s.focus = keys(stages).find((k) => matches(k).length) || "other";
  for (const e of vals(db.Experiments)) {
    if (e.Revision) continue;
    for (const t of e.Trials) {
      if (t.Passed == null) continue;
      const c = db.Sets[e.Set].Cases.find((c) => c.Hash === t.Case);
      const kind = c.Session ? "direct" : "indirect";
      for (const id of c.Session ? [c.Session] : runs[c.Source].Attempts.map((a) => a.ID)) {
        const prev = covered.get(id);
        if (!prev || (prev.kind === kind ? e.Created > prev.experiment.Created : c.Session))
          covered.set(id, { kind, experiment: e, trial: t });
      }
    }
  }
}
const coverage = (id) => covered.get(cases[id].ID)?.kind || "gap";
const routeStage = (a) => (a?.mappedBy ? undefined : a?.stage);
function matches(k) {
  const edge = edges[k],
    include = edge ? [edge.from, edge.to] : k === "loop" ? ["review", "remediate"] : [k];
  const attempts = new Map();
  for (const n of visible())
    for (const a of runs[n].spans) {
      const stage = edge || k === "loop" ? routeStage(a) : a.stage;
      if (include.includes(stage) && !attempts.has(a.ID)) attempts.set(a.ID, a.id);
    }
  return [...attempts.values()];
}
function linked(k) {
  const { from, to } = edges[k];
  return visible().some((n) =>
    runs[n].spans.some((a, i, x) => routeStage(a) === to && routeStage(x[i - 1]) === from),
  );
}
const available = () => matches(s.focus).filter((id) => cases[id].Report && !selected(cases[id].n + ".all"));
function tray() {
  if (!s.picks.length) return "";
  const list = s.picks
    .map(
      (id) =>
        `<span class="case">${caseName(id)}${btn("remove:" + id, ic("x"), "", `aria-label="Remove ${caseName(id)}"`)}</span>`,
    )
    .join("");
  const summary =
    s.picks.length === 1 && !cases[s.picks[0]].ID ? "Full trace · 1 case" : `${s.picks.length} selected`;
  return `<div class="tray">${disclosure(summary, `<div class="cases">${list}</div>`)}<div class="actions">${btn("clear", "Clear", "link")}${btn("save", "Define checks", "btn main")}</div></div>`;
}
function cli(action) {
  const quote = (x) => (/^[\w./-]+$/.test(x) ? x : "'" + x.replaceAll("'", "'\\''") + "'");
  return `gh factory evals ${action} -R ${quote(db.QualifiedRepo)} --data-dir ${quote(db.DataDir)}`;
}
function captureGuide() {
  return `<div class="plan capture">
    <h2>Capture your first run</h2>
    <p>Read an issue’s Factory history from GitHub. Include its PR for reviews and fixes.</p>
    <div class="row wrap"><label class="field">Issue number<input id="issue" inputmode="numeric" placeholder="e.g. 19"></label>
    <label class="field">PR number (optional)<input id="pr" inputmode="numeric" placeholder="e.g. 20"></label></div>
    <p>Run in a terminal, then reload history.</p>
    <div class="row wrap"><code class="fill" id="command">${esc(cli("capture"))} --issue NUMBER</code>${btn("copy", "Copy command", "btn main", "disabled")}${btn("reload", ic("again") + "Reload history", "btn")}</div>
    <p class="muted" role="status" id="feedback"></p></div>`;
}
function blueprint() {
  const k = s.focus,
    n = s.overlay,
    ids = matches(k),
    edge = edges[k],
    node = stages[k];
  const opts = [["", "All runs"], ...runOrder.map((n) => [n, `#${runs[n].n} ${runs[n].Source.Title}`])];
  const title = `<div class="head maphead"><h1>${esc(ref.Name)}</h1>${btn("rules", "Compare revisions", "link revs")}</div>`;
  const standard =
    keys(stages).length === 5 &&
    keys(edges).length === 6 &&
    ref.Blueprint.Start?.to === "triage" &&
    ["review", "spec", "triage", "implement", "remediate"].every((x) => stages[x]);
  const map = standard
    ? layout(root.clientWidth)
    : section(
        `<div class="stage-list">${keys(stages)
          .map((x) => {
            const ids = matches(x);
            return btn(
              "focus:" + encodeURIComponent(x),
              stages[x].name +
                (s.coverage && ids.length ? meter(ids) : `<small>${plural(ids.length, "attempt")}</small>`),
              "btn",
              `aria-pressed="${x === k}"`,
            );
          })
          .join(
            "",
          )}</div>${note("This blueprint uses a different layout. Select a stage to see its routes and coverage.")}`,
      );
  if (!runOrder.length && !k) return title + map + captureGuide();
  const mapped = keys(stages).flatMap(matches);
  const counts = mapped.map(coverage);
  const legend = `<div class="row wrap">${Object.entries(types)
    .map(([t, v]) => `<span><i class="meterKey ${t}"></i>${counts.filter((x) => x === t).length} ${v}</span>`)
    .join("")}</div>`;
  const extra = matches("other").length;
  const aliases = new Set();
  for (const id of mapped) {
    const a = cases[id];
    if (a.mappedBy)
      aliases.add(`${esc(a.Automation)} → ${stages[a.stage].name} in <code>${a.mappedBy.slice(0, 7)}</code>`);
  }
  const availableIDs = available(),
    all = availableIDs.every(selected),
    gaps = availableIDs.filter((id) => coverage(id) === "gap" && !selected(id));
  const scope = `<div class="row scope wrap"><div class="switch">${tab("coverage", 1, "Coverage", s.coverage)}${tab("coverage", 0, "Run path", s.coverage)}</div>${select("overlay", "Filter by run", opts, n)}${n ? btn("attempt:" + n + ".0", "Timeline", "link") + `<label><input type="checkbox" id="full" ${selected(n + ".all") ? "checked" : ""}>Full trace</label>` : btn("go:runs", "Browse runs", "link")}</div>`;
  const info = `<div class="keyrow">${disclosure(`Filter${n ? " · #" + runs[n].n : ""}${s.coverage ? "" : " · Run path"}`, scope)}${extra ? btn("focus:other", "Outside blueprint", "link") : ""}${disclosure("Coverage details", `${legend}<p>Reference ${ref.SHA.slice(0, 7)} · deployment unknown. Each mapped session counts once, pass or fail. Individual grades take priority over full traces. Imports, errors and saved sets don’t count.</p>${aliases.size ? `<p>${[...aliases].join("; ")}. These count toward stages, not reference routes.</p>` : ""}<p>Run paths infer order, not handoffs. Dashed lines show PR events.</p>`)}</div>`;
  const tabs = ["Attempts", "Definition", "Evals"]
    .map((x) =>
      tab("panel", x, x + (x === "Attempts" ? ` <span class="count">${ids.length}</span>` : ""), s.panel),
    )
    .join("");
  const bulk =
    s.panel === "Attempts" && availableIDs.length
      ? `<label class="pick"><input type="checkbox" id="pickAll" aria-label="Select all reports" ${all ? "checked" : ""}></label>`
      : "";
  const ungraded =
    s.panel === "Attempts" && gaps.length && gaps.length < availableIDs.length
      ? btn("gaps", `Select ${gaps.length} ungraded`, "link sm")
      : "";
  const work = `<div class="workhead">${bulk}<h2>${node?.name || edge?.name || (k === "loop" ? "Fix loop" : "Outside blueprint")}</h2><div class="tabs">${tabs}</div>${ungraded}</div>`;
  let body = !runOrder.length
    ? hint("After capture, select attempts here to check their reports offline.")
    : !ids.length
      ? hint(`No attempts here. Choose another stage or ${btn("go:runs", "browse all runs", "link")}.`)
      : ids.map(attempt).join("");
  if (edge)
    body =
      hint(
        esc(edge.rule) + " · Both endpoint stages, including retries. Each selection is a separate case.",
      ) + body;
  if (s.panel === "Definition")
    body = section(
      node
        ? `${kv("Worker", esc(node.worker))}${kv("Inputs", esc(node.inputs))}${kv("Outputs", esc(node.outputs))}${details("Routes and gates", node)}${details("Automation triggers", ref.Automations?.filter((a) => a.Stage === k) || [])}`
        : edge
          ? pre(edge)
          : "No single stage definition.",
    );
  if (s.panel === "Evals") {
    const sets = vals(db.Sets).filter((set) =>
      set.Cases.some((c) =>
        ids.some((id) =>
          c.Session ? cases[id].ID === c.Session : runs[c.Source].Attempts.some((a) => a.ID === cases[id].ID),
        ),
      ),
    );
    body = !sets.length
      ? hint(`No sets for these attempts yet. ${btn("panel:Attempts", "Choose attempts", "link")}`)
      : rows("set", sets) +
        rows(
          "experiment",
          vals(db.Experiments).filter((e) => sets.includes(db.Sets[e.Set])),
        );
  }
  if (!runOrder.length) return title + map + captureGuide() + work + body;
  return title + map + info + work + body + tray();
}

function trace() {
  const a = cases[s.id],
    r = runs[a.n],
    whole = selected(a.n + ".all"),
    ticks = [0, 1, 2, 3].map((i) => Math.floor((i * r.duration) / 4));
  const credits = r.spans.every((x) => x.Usage?.Type === "ai_credits")
    ? (r.spans.reduce((v, x) => v + x.Usage.Amount, 0) / 1e9).toFixed(1) + " AI credits"
    : "Usage unavailable";
  const title = head(
    esc(r.Source.Title),
    "",
    back("traceBack", "Back") +
      link("issues/" + r.n, "#" + r.n) +
      (r.PR ? link("pull/" + r.PR, "PR #" + r.PR) : ""),
  );
  const meta = disclosure(
    "Trace details",
    `<p>Ticks mark reports inferred from comment times. Prompts show triggers, not full worker context. ${esc((r.Warnings || []).join(" "))}</p>` +
      `${r.Source.created_at.slice(0, 10)} · ${r.Source.created_at.slice(11, 19)} UTC · ${r.spans.every((a) => a.to > 0) ? elapsed(r.duration) + " elapsed" : "End unknown"} · ${credits} · ${esc([...new Set(r.spans.map((x) => x.Model))].join(", "))}`,
  );
  const bulk = r.reportIDs.length
    ? btn("pickRun", r.reportIDs.every(selected) ? "Deselect reports" : "Select all reports", "link sm")
    : "";
  const graph = `<section class="waterfall"><div class="tools row between"><div class="switch">${tab("scope", "stages", "Stages", whole ? "all" : "stages")}${tab("scope", "full", "Full trace", whole ? "full" : "stages")}</div>${whole ? "One case" : bulk}</div><div class="axis"><span>${plural(r.spans.length, "session")}</span><span class="scale">${ticks.map((t) => `<span style="left:${(100 * t) / r.duration}%">${Math.round(t / 60)}m</span>`).join("")}</span><span>Time</span></div>${r.spans.map((x, i) => span(r, x, i, ticks, whole)).join("")}<div class="footnote">${meta}</div></section>`;
  const { experiment: latest, trial: grade, kind } = covered.get(a.ID) || {};
  const content = {
    Report: a.Report
      ? (a.label === "Report available" ? "" : signal(a.tone, a.label)) +
        (grade
          ? `<div class="row wrap">${kind === "direct" ? "Session grade" : "Full trace grade"}: ${outcome(grade)} ${btn("experiment:" + latest.ID + ":" + latest.Trials.indexOf(grade), esc(db.Sets[latest.Set].Name) + ic("right"), "link")}</div>`
          : "") +
        pre(a.Report.Body) +
        link(a.Report.html_url.split("/").slice(5).join("/"), "Comment · " + a.Report.created_at)
      : "No unique unedited Copilot report matched this session. Only imported outputs can be graded." +
        (whole
          ? ""
          : btn("importCase", selected(a.id) ? "Remove from selection" : "Select for import", "link")),
    Inputs:
      pre(a.Trigger || "Trigger unavailable") +
      pre(a.Prompt || "Prompt unavailable") +
      details("Session", {
        Task: a.Task,
        Session: a.ID,
        Model: a.Model,
        Start: a.created_at,
        End: a.completed_at,
        Usage: a.Usage,
      }),
    Log: a.Log ? pre(a.Log) : "No log captured. Use capture --logs if accessible.",
    History:
      note("Captured history can include later edits. It is not a replay input.") +
      details("Issue", r.Source) +
      details("Pull request", r.Pull) +
      details("Comments", r.Comments) +
      details("Events", r.Events) +
      details("Commits", r.Commits),
  };
  const panel = `<aside class="detail"><div class="row between"><h2>${a.name}</h2>${link("tasks/" + a.Task, "Task")}</div><div class="tabs">${keys(
    content,
  )
    .map((x) => tab("detail", x, x, s.detail))
    .join("")}</div>${content[s.detail]}</aside>`;
  return (
    title +
    (whole && r.reportIDs.length < r.spans.length
      ? hint("Missing reports. Choose Stages to grade available reports or import a full trace.")
      : "") +
    `<div class="split">${graph}${panel}</div>` +
    tray()
  );
}
