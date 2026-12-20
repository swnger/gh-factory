const root = document.getElementById("app"),
  icons = {
    lock: '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
    right: '<path d="m9 5 7 7-7 7"/>',
    out: '<path d="M7 17 17 7M8 7h9v9"/>',
    check: '<path d="m4 12 5 5L20 6"/>',
    x: '<path d="M6 6l12 12M6 18 18 6"/>',
    plus: '<path d="M5 12h14m-7-7v14"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9v.2"/>',
    alert: '<path d="M12 4 2.5 20h19z"/><path d="M12 10v4m0 3v.2"/>',
    again: '<path d="M3 4v6h6M4 10a8.5 8.5 0 1 1 .7 6"/>',
    compare: '<path d="M3 7h17l-4-4m5 14H4l4 4"/>',
    copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>',
    logo: '<g stroke-width=".8"><path fill="#5620D5" stroke="#5620D5" d="M1.4 2.9h19.96l-4.5 4.2H1.4z"/><path fill="#7637EB" stroke="#7637EB" d="M1.4 9.9h13.96l-4.5 4.2H1.4z"/><path fill="#AF79FB" stroke="#AF79FB" d="M1.4 16.9h7.96l-4.5 4.2H1.4z"/></g>',
  };
function ic(n, c = "") {
  return `<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" class="i ${c}">${icons[n]}</svg>`;
}
const esc = (s) =>
  String(s).replace(
    /[&<>"']/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c],
  );
const btn = (a, label, c = "", attrs = "") =>
  `<button type="button" data-do="${a}" class="${c}" ${attrs}>${label}</button>`;
const link = (path, label, c = "") =>
  `<a href="https://${esc(db.QualifiedRepo + "/" + path)}" target="_blank" rel="noopener noreferrer" class="${c}">${label}${ic("out")}</a>`;
const signal = (tone, text) => `<span class="pill ${tone}"><i class="dot"></i>${text}</span>`;
const kv = (k, v) => `<div class="kv"><span>${k}</span><span>${v}</span></div>`;
const note = (s, icon = "info") => `<div class="note">${ic(icon)}<span>${s}</span></div>`;
const tab = (act, val, name, on) => btn(`${act}:${val}`, name, "", `aria-pressed="${on === val}"`);
const field = (key, title, value, placeholder = "") =>
  `<label class="field">${title}<input id="${key}" value="${esc(value)}" maxlength="54" autocomplete="off" placeholder="${esc(placeholder)}"></label>`;
function select(key, title, options, value) {
  return `<select id="${key}" aria-label="${title}">${options.map(([id, t]) => `<option value="${esc(id)}" ${String(id) === String(value) ? "selected" : ""}>${esc(t)}</option>`).join("")}</select>`;
}
const plural = (n, t) => `${n} ${t}${n === 1 ? "" : "s"}`;
const chevron = () => ic("right", "chev");
// Page layout: one heading block, then sections. Crumbs lead back up.
const crumbs = (...items) =>
  `<div class="crumbs">${items.map((x) => (typeof x === "string" ? x : btn(x[0], x[1]))).join(ic("right"))}</div>`;
function head(title, { trail = "", sub = "", actions = "" } = {}) {
  return `<header class="phead"><div class="t">${trail}<h1 tabindex="-1">${title}</h1>${sub ? `<div class="lede">${sub}</div>` : ""}</div>${actions ? `<div class="actions">${actions}</div>` : ""}</header>`;
}
const sec = (title, body, extra = "", count = null) =>
  `<section class="sec"><div class="sech"><h2>${title}${count == null ? "" : `<span class="n">${count}</span>`}</h2>${extra}</div>${body}</section>`;
const card = (x, c = "") => `<div class="card ${c}">${x}</div>`;
const empty = (x) => `<div class="empty">${x}</div>`;
const pre = (x) => `<pre>${esc(typeof x === "string" ? x : JSON.stringify(x, null, 2))}</pre>`;
const disclosure = (label, body, c = "") =>
  `<details class="${c}"><summary>${label}</summary><div class="dbody">${body}</div></details>`;
const details = (label, x) => disclosure(esc(label), pre(x));
const hint = (x) => note(x);
const elapsed = (t) =>
  t < 0
    ? "Unknown"
    : t >= 3600
      ? `${Math.floor(t / 3600)}h ${Math.floor((t % 3600) / 60)}m`
      : `${Math.floor(t / 60)}m ${Math.floor(t % 60)}s`;
const secs = (t) => Date.parse(t) / 1000;
const day = (iso) =>
  new Date(iso).toLocaleDateString("en", { month: "short", day: "numeric", timeZone: "UTC" });
const caseName = (id) =>
  `#${runs[cases[id].n].n} ${cases[id].name}${cases[id].start ? " · " + cases[id].start.slice(0, 5) : ""}`;
const sourceID = (c) =>
  c.Source + "." + (c.Session ? runs[c.Source].Attempts.findIndex((a) => a.ID === c.Session) : "all");
const stageName = (k) => esc(k[0].toUpperCase() + k.slice(1));
const choices = (list) => list.map((x) => [x.ID, x.Name]);
// Selection rules. Every control that selects sessions goes through these,
// so the UI accepts exactly what the server will freeze.
const selected = (id) => s.picks.includes(id);
const sessions = (id) => (cases[id].ID ? [cases[id]] : runs[cases[id].n].spans);
// A recording grades a case only when every one of its sessions left a report.
// Other cases can still be frozen and graded from imported outputs.
const needsImport = (id) => sessions(id).some((a) => !a.Report);
// A session can't join a set that already holds its whole run.
const overlaps = (id) => !!cases[id].ID && selected(cases[id].n + ".all");
// Why a checkbox can't select this session for grading, or "".
const pickBlock = (id) =>
  overlaps(id)
    ? "Its whole run is already selected"
    : needsImport(id)
      ? "No report to grade. Open the session to select it for import."
      : "";
function pick(ids) {
  ids = ids.filter((id) => selected(id) || !overlaps(id));
  const remove = ids.every(selected);
  s.picks = s.picks.filter((x) => !ids.includes(x));
  if (!remove) s.picks.push(...ids);
}
function full(n, yes) {
  s.picks = s.picks.filter((x) => cases[x].n !== n);
  if (yes) s.picks.push(n + ".all");
}
// A recapture replaces unpinned runs, so drop selections that no longer exist.
function reconcile() {
  const keep = (list = []) => list.filter((id) => Object.hasOwn(cases, id));
  const gone = s.picks.length - keep(s.picks).length;
  s.picks = keep(s.picks);
  s.oldPicks = keep(s.oldPicks);
  if (gone)
    s.notice = `${plural(gone, "selected session")} ${gone === 1 ? "is" : "are"} no longer in the history and ${gone === 1 ? "was" : "were"} removed from the selection.`;
  if (s.page === "trace" && !cases[s.id]?.ID) {
    s.page = "home";
    s.notice ||= "That session is no longer in the history.";
  }
}
const flow = ["triage", "spec", "implement", "review", "remediate"];
const stageKeys = () => [...flow.filter((k) => stages[k]), ...keys(stages).filter((k) => !flow.includes(k))];
// Plain reports need no label; verdicts and missing reports do.
const outcomeLabel = (a) => (a.tone === "muted" ? "" : signal(a.tone, a.label));
const vals = Object.values,
  keys = Object.keys;

let db, ref, stages, edges, runOrder, runs, cases;
const s = {
  page: "home",
  stage: "review",
  picks: [],
  detail: "Report",
  base: null,
  target: 0,
  mode: "Rules",
};
const covered = new Map();
function prepare() {
  ref = db.Revisions[0];
  s.base ??= defaultBase();
  stages = Object.create(null);
  edges = Object.create(null);
  for (const [key, stage] of Object.entries(ref.Blueprint.Stages))
    stages[key] = { ...stage, name: stageName(key) };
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
        name: `${stages[from].name} → ${stages[to].name}`,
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
    cases[n + ".all"] = { n, name: "Full run" };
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
        verdict,
        from,
        to,
        start: a.created_at.slice(11, 19),
        end: to > 0 ? a.completed_at.slice(11, 19) : "unknown",
        posted: report?.created_at,
        left: (100 * (from - r.start)) / r.duration,
        width: Math.max(0, (100 * (to - from)) / r.duration),
        tone: !report ? "bad" : verdict === "CHANGES REQUESTED" ? "wait" : verdict ? "good" : "muted",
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
  if (!stages[s.stage] && !edges[s.stage] && s.stage !== "other")
    s.stage = keys(stages).find((k) => matches(k).length) || keys(stages)[0];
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
  reconcile();
}
const coverage = (id) => covered.get(cases[id].ID)?.kind || "gap";
const routeStage = (a) => (a?.mappedBy ? undefined : a?.stage);
function matches(k) {
  const edge = edges[k],
    include = edge ? [edge.from, edge.to] : [k];
  const attempts = new Map();
  for (const n of runOrder)
    for (const a of runs[n].spans) {
      const stage = edge ? routeStage(a) : a.stage;
      if (include.includes(stage) && !attempts.has(a.ID)) attempts.set(a.ID, a.id);
    }
  return [...attempts.values()];
}
function linked(k) {
  const { from, to } = edges[k];
  return runOrder.some((n) =>
    runs[n].spans.some((a, i, x) => routeStage(a) === to && routeStage(x[i - 1]) === from),
  );
}
const available = () => matches(s.stage).filter((id) => !pickBlock(id));
// The latest grade of a session in a recording, shown wherever sessions are listed.
function grade(id) {
  const c = covered.get(cases[id].ID);
  if (!c) return `<span class="tag">Not graded</span>`;
  const set = db.Sets[c.experiment.Set].Name;
  return `<span class="tag ${c.trial.Passed ? "good" : "bad"}" title="${c.kind === "direct" ? "Graded alone" : "Graded as part of a full run"} in ${esc(set)}">${c.trial.Passed ? "Pass" : "Fail"} · ${esc(set)}</span>`;
}
// How a run ended, read from its last review verdict and any missing reports.
function runStatus(r) {
  const last = r.spans.findLast((a) => a.verdict);
  if (r.spans.some((a) => a.State && a.State !== "completed")) return ["bad", "Unfinished session"];
  if (last) return [last.tone, last.label];
  if (r.spans.some((a) => !a.Report)) return ["bad", "Stalled"];
  return ["muted", "Not reviewed"];
}
// Where the factory is still stuck: unfinished sessions, workers whose last
// attempt left no report, reviews that still block, and failing checks in the
// latest recording of each set. Problems a later session resolved stay visible
// on the timelines only.
function problems() {
  const out = [];
  for (const n of runOrder) {
    const r = runs[n],
      tag = `#${r.n}`;
    for (const a of r.spans)
      if (a.State && a.State !== "completed")
        out.push({ tone: "bad", run: tag, id: a.id, stage: a.stage, text: `${a.name} ${esc(a.State)}` });
    for (const group of vals(
      Object.groupBy(
        r.spans.filter(
          (a, i) => !a.Report && !r.spans.slice(i + 1).some((b) => b.Automation === a.Automation && b.Report),
        ),
        (a) => a.Automation,
      ),
    )) {
      const name = esc(group[0].Automation.replace(/^Factory \/ /, ""));
      out.push({
        tone: "bad",
        run: tag,
        id: group[0].id,
        stage: group[0].stage,
        text:
          group.length > 1
            ? `${name} ran ${group.length} times without a report`
            : `${group[0].name} ended without a report`,
      });
    }
    const reviews = r.spans.filter((a) => a.verdict);
    if (reviews.at(-1)?.verdict === "CHANGES REQUESTED")
      out.push({
        tone: "wait",
        run: tag,
        id: reviews.at(-1).id,
        stage: reviews.at(-1).stage,
        text:
          reviews.length > 1
            ? `Review still requests changes after ${reviews.length} rounds`
            : "Review requested changes with no later review",
      });
  }
  const latest = {};
  for (const e of vals(db.Experiments))
    if (!e.Revision && (!latest[e.Set] || e.Created > latest[e.Set].Created)) latest[e.Set] = e;
  for (const e of vals(latest))
    e.Trials.forEach((t, i) => {
      if (t.Passed !== false) return;
      const c = db.Sets[e.Set].Cases.find((c) => c.Hash === t.Case);
      out.push({
        tone: "bad",
        run: esc(db.Sets[e.Set].Name),
        experiment: `${e.ID}:${i}`,
        text: `${labelFor(c)} failed its checks`,
      });
    });
  return out;
}
function layout(w) {
  // Below this width the connector labels no longer fit between stages.
  const phone = w < 800,
    h = phone ? 50 : 62,
    b = Math.round(phone ? Math.min(150, w * 0.4) : Math.min(184, w * 0.165)),
    d = b / 2,
    t = h / 2;
  const l = d + (phone ? Math.min(14, 0.03 * w) : 0.03 * w),
    r = w - l,
    m = w / 2,
    x = l + (r - l) / 3,
    y = w - x;
  const points = phone
    ? { triage: [l, 40], spec: [r, 40], implement: [l, 128], review: [l, 216], remediate: [r, 216] }
    : {
        triage: [l, 134],
        spec: [(l + x) / 2, 48],
        implement: [x, 134],
        review: [y, 134],
        remediate: [r, 134],
      };
  const across = (a, z, row) => [`M${a + d} ${row} H${z - d - 2}`, (a + z) / 2, row - 13];
  const wires = phone
    ? {
        plan: across(l, r, 40),
        bounded: [`M${l} ${40 + t}V${128 - t - 2}`, l, 84],
        approval: [`M${r} ${40 + t} V120 Q${r} 128 ${r - 8} 128 H${l + d + 2}`, r, 92],
        opened: [`M${l} ${128 + t} V${216 - t - 2}`, l, 172],
        fix: across(l, r, 216),
        push: [
          `M${r} ${216 + t} V256 Q${r} 264 ${r - 8} 264 H${l + 8} Q${l} 264 ${l} 256 V${216 + t + 2}`,
          m,
          264,
        ],
      }
    : {
        plan: [`M${l} ${134 - t} V56 Q${l} 48 ${l + 8} 48 H${(l + x) / 2 - d - 2}`, l - 12, 76],
        approval: [`M${(l + x) / 2 + d} 48 H${x - 8} Q${x} 48 ${x} 56 V${134 - t - 2}`, x + 28, 76],
        bounded: across(l, x, 134),
        opened: across(x, y, 134),
        fix: across(y, r, 134),
        push: [
          `M${r} ${134 - t} V56 Q${r} 48 ${r - 8} 48 H${y + 8} Q${y} 48 ${y} 56 V${134 - t - 2}`,
          (y + r) / 2,
          48,
        ],
      };
  const pos = (a, z) => `left:${a}px;top:${z}px;`;
  let paths = "",
    controls = "";
  for (const [k, e] of Object.entries(edges)) {
    const [path, a, z] = wires[k],
      used = linked(k);
    paths += `<path d="${path}" class="${used ? "used" : "wire"}" stroke="currentColor" stroke-width="${used ? 2 : 1.3}" ${e.event ? 'stroke-dasharray="5 4"' : ""} fill="none" marker-end="url(#arrow${used ? 1 : 0})"/><path data-wire="${k}" d="${path}" stroke="transparent" stroke-width="20" fill="none"/>`;
    const word = phone && k === "plan" ? "Plan" : !phone && k === "plan" ? "Needs plan" : e.label;
    controls += btn(
      "stage:" + k,
      `<span>${e.gate ? '<i class="gateMark"></i>' : ""}${word}</span>`,
      "edge" + (used ? " used" : ""),
      `style="${pos(a, z)}" aria-label="${e.name}, ${plural(matches(k).length, "session")}"`,
    );
  }
  const open = problems();
  const nodes = keys(stages)
    .map((k) => {
      const ids = matches(k),
        tones = ids.map((id) => cases[id].tone);
      const flags = open.filter((p) => p.stage === k).length;
      return btn(
        "stage:" + k,
        `<span class="stageName">${stages[k].name}${flags ? `<span class="flag" title="${flags} still ${flags === 1 ? "needs" : "need"} attention">${flags}</span>` : ""}</span><small>${ids.length ? plural(ids.length, "session") : "No sessions"}</small><span class="ticks">${tones
          .slice(0, 12)
          .map((t) => `<i class="${t}"></i>`)
          .join("")}</span>`,
        "node " + (ids.length ? "live" : "skipped"),
        `style="${pos(...points[k])}width:${b}px;height:${h}px" aria-label="${stages[k].name}, ${plural(ids.length, "session")}${flags ? `, ${flags} still ${flags === 1 ? "needs" : "need"} attention` : ""}"`,
      );
    })
    .join("");
  const markers = ["wire", "used"]
    .map(
      (cls, i) =>
        `<marker id="arrow${i}" markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="9" refX="7" refY="4" orient="auto"><path class="${cls}" fill="currentColor" d="M0 0 8 4 0 8Z"/></marker>`,
    )
    .join("");
  return `<div class="map" role="group" aria-label="Blueprint, starting at Triage. Choose a stage to see its sessions." style="height:${phone ? 296 : 186}px"><svg class="circuit" aria-hidden="true"><defs>${markers}<pattern id="mesh" patternUnits="userSpaceOnUse" width="16" height="16"><circle cx="8" cy="8" r=".9" fill="var(--net)"/></pattern></defs><rect width="100%" height="100%" fill="url(#mesh)"/>${paths}</svg>${nodes}${controls}</div>`;
}
function nav() {
  const area =
    {
      home: "home",
      stage: "home",
      trace: "home",
      revisions: "revisions",
    }[s.page] || "evals";
  const item = (id, name, act) => btn(act, name, "", area === id ? 'aria-current="page"' : "");
  return `<header class="top"><div class="in"><button type="button" data-do="go:home" class="brand">${ic("logo")}<span>Factory</span></button><nav aria-label="Factory">${item("home", "Overview", "go:home")}${item("evals", "Evals", "go:evals")}${item("revisions", "Revisions", "rules")}</nav><div class="repo">${ic("lock")}<span>${esc(db.Repo)}</span></div></div></header>`;
}
function tray() {
  if (!s.picks.length || ["save", "organize"].includes(s.page)) return "";
  const names = s.picks.map(caseName).join(", "),
    importOnly = s.picks.filter(needsImport).length;
  return `<div class="tray" role="region" aria-label="Selection"><span class="count"><span class="what">${s.picks.length}<span class="wide"> ${s.picks.length === 1 ? "case" : "cases"}</span> selected</span>${importOnly ? `<span class="sub">${importOnly} for import only</span>` : ""}</span><span class="names" title="${names}">${names}</span>${btn("clear", "Clear", "btn sm ghost")}${btn("save", `Create <span class="wide">eval </span>set` + ic("right"), "btn sm primary")}</div>`;
}
function cli(action) {
  const quote = (x) => (/^[\w./-]+$/.test(x) ? x : "'" + x.replaceAll("'", "'\\''") + "'");
  return `gh factory evals ${action} -R ${quote(db.QualifiedRepo)} --data-dir ${quote(db.DataDir)}`;
}
