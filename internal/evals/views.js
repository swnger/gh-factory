let db, ref, stages, edges, runOrder, runs, cases;
const s = {
  page: "blueprint",
  overlay: "",
  focus: "review",
  panel: "Attempts",
  coverage: 1,
  picks: [],
  detail: "Report",
  base: 1,
  target: 0,
  mode: "Rules",
};
const vals = Object.values,
  keys = Object.keys;
const pre = (x) => `<pre>${esc(typeof x === "string" ? x : JSON.stringify(x, null, 2))}</pre>`;
const details = (label, x) => `<details><summary>${esc(label)}</summary>${pre(x)}</details>`;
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
      const sha = a.Report?.Body.match(/(?:^|\n)(?:New )?[Hh]ead SHA: `?([\da-f]{40})/)?.[1] || "";
      const name =
        stage === "review" && a.Trigger?.includes("for updated pull request")
          ? "Re-review"
          : esc(a.Automation.replace(/^Factory \/ /, ""));
      return (cases[id] = {
        ...a,
        id,
        n,
        stage,
        mappedBy: stage !== "other" && worker.rev !== ref ? worker.rev.SHA : "",
        name,
        sha: sha.slice(0, 7),
        from,
        to,
        start: a.created_at.slice(11, 19),
        end: to > 0 ? a.completed_at.slice(11, 19) : "unknown",
        posted: a.Report?.created_at,
        left: (100 * (from - r.start)) / r.duration,
        width: Math.max(0, (100 * (to - from)) / r.duration),
        tone: a.State === "completed" ? "good" : "wait",
        label: esc(a.State),
      });
    });
  }
  covered.clear();
  for (const e of vals(db.Experiments)) {
    if (e.Revision) continue;
    for (const t of e.Trials) {
      if (t.Passed == null) continue;
      const c = db.Sets[e.Set].Cases.find((c) => c.Hash === t.Case);
      if (c.Session) covered.set(c.Session, "direct");
      else for (const a of runs[c.Source].Attempts) if (!covered.has(a.ID)) covered.set(a.ID, "indirect");
    }
  }
}
const coverage = (id) => covered.get(cases[id].ID) || "gap";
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
const available = () => matches(s.focus).filter((id) => !selected(cases[id].n + ".all"));
function tray(ids = []) {
  const items = s.picks.length ? s.picks : ids;
  if (!items.length) return "";
  return `<div class="tray"><span class="choice">${s.picks.length ? plural(items.length, "case") + " selected" : "Select attempts or save all visible cases."}</span>${s.picks.length ? btn("clear", "Clear", "link") : ""}<div class="actions">${btn("save", "Save set", "btn")}${btn("evaluate", ic("experiment") + "Evaluate " + plural(items.length, "case"), "btn main")}</div></div>`;
}
function blueprint() {
  const k = s.focus,
    n = s.overlay,
    ids = matches(k),
    edge = edges[k],
    node = stages[k];
  const opts = [["", "All runs"], ...runOrder.map((n) => [n, `#${runs[n].n} ${runs[n].Source.Title}`])];
  const title = `<div class="head maphead"><div class="stack"><h1>${esc(ref.Name)}</h1><div class="row muted tiny"><span>Reference ${ref.SHA.slice(0, 7)} · deployment unknown</span>${btn("go:revisions", ic("compare") + "Compare revisions", "link revs")}</div></div><div class="row scope"><div class="switch">${tab("coverage", 1, "Coverage", s.coverage)}${tab("coverage", 0, "Run path", s.coverage)}</div>${select("overlay", "Show path for", opts, n)}${n ? btn("attempt:" + n + ".0", ic("trace") + "Timeline", "btn") : btn("go:runs", ic("search") + "Browse runs", "btn")}</div></div>`;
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
  const mapped = keys(stages).flatMap(matches);
  const counts = mapped.map(coverage);
  const legend = `<div class="keyrow covLine">${
    s.coverage
      ? Object.entries(types)
          .map(
            ([t, v]) =>
              `<span><i class="meterKey ${t}"></i>${counts.filter((x) => x === t).length} ${v}</span>`,
          )
          .join("") + btn("explain", "How counted?", "link")
      : "Session order suggests a path, not proof of a handoff. Dashed lines show PR events."
  }${n ? `<label><input type="checkbox" id="full" ${selected(n + ".all") ? "checked" : ""}>Full trace</label>` : ""}</div>`;
  const extra = matches("other").length;
  const aliases = new Set();
  for (const id of mapped) {
    const a = cases[id];
    if (a.mappedBy)
      aliases.add(`${esc(a.Automation)} → ${stages[a.stage].name} in <code>${a.mappedBy.slice(0, 7)}</code>`);
  }
  const info =
    (s.coverage && s.explain
      ? hint(
          "Only graded recordings count. Each session counts once, even on failure. Direct grades take priority over full traces. Imports, errors and saved sets add no coverage.",
        )
      : "") +
    (aliases.size
      ? hint(
          [...aliases].join("; ") +
            ". These attempts count toward stage coverage only, not reference routes.",
        )
      : "") +
    (extra ? hint(btn("focus:other", plural(extra, "session") + " outside this blueprint", "link")) : "");
  const availableIDs = available(),
    all = availableIDs.every(selected),
    gaps = availableIDs.filter((id) => coverage(id) !== "direct" && !selected(id));
  const tabs = ["Attempts", "Definition", "Evals"]
    .map((x) =>
      tab("panel", x, x + (x === "Attempts" ? ` <span class="count">${ids.length}</span>` : ""), s.panel),
    )
    .join("");
  const work = `<div class="workhead"><h2>${node?.name || edge?.name || (k === "loop" ? "Fix loop" : "Outside blueprint")}</h2><div class="tabs">${tabs}</div>${s.panel === "Attempts" && availableIDs.length ? `<div class="row gap12" style="margin-left:auto">${gaps.length && gaps.length < availableIDs.length ? btn("gaps", "Select " + plural(gaps.length, "gap"), "link sm") : ""}${btn("pick", all ? "Deselect all" : "Select all", "link sm")}</div>` : ""}</div>`;
  let body = ids.length
    ? ids.map(attempt).join("")
    : runOrder.length
      ? hint("No matching sessions captured.")
      : hint(
          `No history yet. In a terminal, run <code>gh factory evals capture -R ${esc(db.Repo)} --issue NUMBER --pr NUMBER</code>, then reload.`,
        );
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
    body =
      rows("set", sets) +
      rows(
        "experiment",
        vals(db.Experiments).filter((e) => sets.includes(db.Sets[e.Set])),
      );
  }
  return title + map + legend + info + work + body + tray(availableIDs);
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
    tag("Reconstructed"),
    back(s.returnPage, "Back") +
      link("issues/" + r.n, "#" + r.n) +
      (r.PR ? link("pull/" + r.PR, "PR #" + r.PR) : ""),
  );
  const meta = hint(
    `${r.Source.created_at.slice(0, 10)} · ${r.Source.created_at.slice(11, 19)} UTC · ${r.spans.every((a) => a.to > 0) ? elapsed(r.duration) + " elapsed" : "End unknown"} · ${credits} · ${esc([...new Set(r.spans.map((x) => x.Model))].join(", "))}`,
  );
  const graph = `<section class="waterfall"><div class="tools row between"><div class="switch">${tab("scope", "stages", "Stages", whole ? "all" : "stages")}${tab("scope", "full", "Full trace", whole ? "full" : "stages")}</div>${whole ? "One case" : btn("pickRun", r.spans.every((x) => selected(x.id)) ? "Deselect all" : "Select all", "link sm")}</div><div class="axis"><span>${plural(r.spans.length, "session")}</span><span class="scale">${ticks.map((t) => `<span style="left:${(100 * t) / r.duration}%">${Math.round(t / 60)}m</span>`).join("")}</span><span>Time</span></div>${r.spans.map((x, i) => span(r, x, i, ticks, whole)).join("")}<div class="footnote">${note("Ticks mark inferred reports. Task prompts are triggers, not full worker context. " + esc((r.Warnings || []).join(" ")))}</div></section>`;
  const content = {
    Report: a.Report
      ? pre(a.Report.Body) +
        link((a.Report.URL || "").split("/").slice(5).join("/"), "Comment · " + a.Report.created_at)
      : "No unique unedited Copilot report matched this session.",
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
  return title + meta + `<div class="split">${graph}${panel}</div>` + tray();
}
