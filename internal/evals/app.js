const root = document.getElementById("app"),
  icons = {
    lock: '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
    right: '<path d="m9 5 7 7-7 7"/>',
    out: '<path d="M7 17 17 7M8 7h9v9"/>',
    check: '<path d="m4 12 5 5L20 6"/>',
    x: '<path d="M6 6l12 12M6 18 18 6"/>',
    plus: '<path d="M5 12h14m-7-7v14"/>',
    tag: '<path d="M3 3h9l9 9-9 9-9-9Z"/><circle cx="8" cy="8" r="1.3"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9v.2"/>',
    alert: '<path d="M12 4 2.5 20h19z"/><path d="M12 10v4m0 3v.2"/>',
    again: '<path d="M3 4v6h6M4 10a8.5 8.5 0 1 1 .7 6"/>',
    compare: '<path d="M3 7h17l-4-4m5 14H4l4 4"/>',
    copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>',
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
  `${runs[cases[id].n].tag} ${cases[id].name}${cases[id].start ? " · " + cases[id].start.slice(0, 5) : ""}`;
const sourceID = (c) =>
  c.Source + "." + (c.Session ? runs[c.Source].Attempts.findIndex((a) => a.ID === c.Session) : "all");
const stageName = (k) => esc(k[0].toUpperCase() + k.slice(1));
const choices = (list) => list.map((x) => [x.ID, x.Name]);
// Selection rules. Every control that selects sessions goes through these,
// so the UI accepts exactly what the server will freeze.
const selected = (id) => s.picks.includes(id);
const sessions = (id) => (cases[id].ID ? [cases[id]] : runs[cases[id].n].spans);
// Grading a recording requires a matched result comment for every session.
// Other cases can still be frozen and graded from imported outputs.
const needsImport = (id) => sessions(id).some((a) => !a.Report);
// A session can't join a set that already holds its whole run.
const overlaps = (id) => !!cases[id].ID && selected(cases[id].n + ".all");
const pickBlock = (id) => (overlaps(id) ? "Its whole run is already selected" : "");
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
// A refresh can replace unpinned runs, so drop selections that no longer exist.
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
// OFS stage IDs cannot contain slashes. Keep other selections in separate namespaces.
const outside = "/other";
const nodeID = (a) => a.Stage || "/automation/" + a.Slug;
const stageKeys = () => [...order, ...(matches(outside).length ? [outside] : [])];
const outcomeLabel = (a) => (a.tone === "muted" && a.State === "completed" ? "" : signal(a.tone, a.label));
const vals = Object.values,
  keys = Object.keys;

function transitions(to) {
  return typeof to === "string" ? [{ stage: to }] : to || [];
}
function workflow(rev) {
  const stages = Object.create(null),
    edges = Object.create(null);
  const blueprint = rev.Blueprint,
    automations = rev.Automations || [];
  const order = [...(blueprint.Order || keys(blueprint.Stages || {}))];
  for (const k of order) {
    const definition = blueprint.Stages[k];
    const parent = blueprint.Parent?.[k];
    const start = parent ? blueprint.Stages[parent].start : blueprint.Start;
    stages[k] = {
      name: definition.displayName ? esc(definition.displayName) : stageName(k),
      definition,
      parent,
      gates: definition.gates ? blueprint.GateOrder?.[k] || keys(definition.gates) : [],
      entries: transitions(start?.to).filter((x) => x.stage === k),
      automations: [],
    };
  }
  for (const a of automations) {
    const k = nodeID(a);
    if (!a.Stage) {
      order.push(k);
      stages[k] = { name: esc(a.Name), automations: [] };
    }
    stages[k]?.automations.push(a);
  }
  function connect(from, to, rule, source, target) {
    if (!stages[from] || !stages[to]) return;
    const id = `/route/${from}/${to}/${source?.Slug || ""}/${target?.Slug || ""}`;
    edges[id] ??= { from, to, source, target, name: `${stages[from].name} → ${stages[to].name}`, rules: [] };
    edges[id].rules.push(rule);
  }
  for (const k of order) {
    for (const rule of transitions(stages[k].definition?.to)) connect(k, rule.stage, rule);
  }
  const slugs = new Map(automations.map((a) => [a.Slug, a]));
  for (const a of automations) {
    for (const trigger of a.Triggers || []) {
      for (const slug of trigger.filter?.automation_ids || []) {
        const upstream = slugs.get(slug);
        if (upstream) connect(nodeID(upstream), nodeID(a), trigger, upstream, a);
      }
      // A publication can start a new path, but it isn't a required step.
      if (a.Enabled && a.Stage && trigger["x-copilot"]?.allow_copilot_triggers) {
        for (const publisher of automations) {
          if (publisher.Enabled && publisher.Stage && publisher.Publishes === trigger.event)
            connect(publisher.Stage, a.Stage, trigger, publisher, a);
        }
      }
    }
  }
  return { stages, edges, order };
}

let db, ref, stages, edges, order, runOrder, runs, cases, activity;
const s = {
  page: "home",
  scope: "factory",
  filter: "all",
  stage: null,
  picks: [],
  detail: "Result",
  base: null,
  target: 0,
  mode: "Rules",
};
const covered = new Map();
const live = { busy: "", error: "", paused: false };
const active = (a) => ["in_progress", "queued", "running"].includes(a.State);
const runTag = (r) => (r.Issue ? `#${r.Issue}` : r.PR ? `PR #${r.PR}` : `Task ${esc(r.ID.slice(5, 13))}`);
const runTitle = (title) => title?.replace(/^Running automation "(.+?)"(?: |$)/, "$1 ").trim();
const nomination = (r, issue, pr) =>
  [r.Issue && issue && `issue #${r.Issue}`, r.PR && pr && `PR #${r.PR}`].filter(Boolean).join(" and ");

// Metadata rows exist before any session is downloaded. Only inspected
// sessions belong on the workflow map or in an eval set.
function activityRows() {
  const rows = [],
    seen = new Set(),
    numbers = new Set();
  const items = vals(db.Feed?.Rows || {});
  const nominees = new Set();
  for (const item of items) {
    if (item.IssueLabel) nominees.add(item.Issue);
    if (item.PRLabel) nominees.add(item.PR);
    if (s.scope === "saved") continue;
    if (!item.Tasks?.length || (item.Other && s.scope !== "all")) continue;
    for (const task of item.Tasks) seen.add(task.ID);
    if (item.Issue) numbers.add(item.Issue);
    if (item.PR) numbers.add(item.PR);
    const r = runs[item.Source];
    const candidateOn = nomination(item, item.IssueLabel, item.PRLabel);
    if (r) r.candidateOn = candidateOn;
    rows.push({
      ...item,
      Title: item.Issue || item.PR ? item.Title : runTitle(item.Title),
      key: r && item.Source,
      candidateOn,
      tag: runTag(item),
      running: r && !item.Dirty ? r.Attempts.some(active) : item.Tasks.some(active),
      count: item.Tasks.reduce((sum, t) => sum + t.Count, 0) || r?.Attempts.length || 0,
    });
  }
  const saved = new Set(vals(db.Current));
  if (s.scope === "saved") for (const set of vals(db.Sets)) for (const c of set.Cases) saved.add(c.Source);
  for (const key of saved) {
    const r = runs[key];
    if (
      !r.Attempts.length ||
      numbers.has(r.Issue) ||
      numbers.has(r.PR) ||
      r.Attempts.some((a) => seen.has(a.Task))
    )
      continue;
    if (
      s.scope === "factory" &&
      db.Feed &&
      !r.spans.some((a) => a.stage !== outside || a.mappedBy || a.Attribution === "id")
    )
      continue;
    if (secs(db.Feed?.Checked) > 0 && s.scope !== "saved" && !db.Feed.Warning) {
      r.candidateOn = nomination(r, nominees.has(r.Issue), nominees.has(r.PR));
    }
    rows.push({
      ...r,
      key,
      Title: r.Source.Title,
      Updated: r.Attempts.at(-1).created_at,
      count: r.Attempts.length,
      running: r.Attempts.some(active),
      saved: true,
    });
  }
  return rows.sort((a, b) => secs(b.Updated) - secs(a.Updated));
}

function prepare() {
  ref = db.Revisions[0];
  s.base ??= defaultBase();
  ({ stages, edges, order } = workflow(ref));
  // Prefer the reference. A name absent there can identify a stage only
  // when the other revisions agree, never a route in this reference.
  const workers = new Map(),
    slugs = new Map();
  for (const rev of db.Revisions) {
    for (const automation of rev.Automations || []) {
      const { Name } = automation,
        stage = nodeID(automation);
      if (!slugs.has(automation.Slug)) slugs.set(automation.Slug, { stage, rev, automation });
      const prior = workers.get(Name);
      if (prior?.rev === ref && rev !== ref) continue;
      if (!prior) workers.set(Name, { stage, rev, automation });
      else {
        if (prior.stage !== stage) prior.stage = null;
        prior.automation = null;
      }
    }
  }
  runs = db.Sources;
  cases = {};
  const candidateLabel = ref.MissionControl.CandidateLabel.toLowerCase();
  const nominated = (doc) => doc?.Labels?.some((label) => label.Name.toLowerCase() === candidateLabel);
  for (const [n, r] of Object.entries(runs)) {
    r.tag = runTag(r);
    r.candidateOn = nomination(r, nominated(r.Source), nominated(r.Pull));
    if (!r.Attempts.length) continue;
    r.credits = r.Attempts.every((a) => a.Usage?.Type === "ai_credits" && Number.isFinite(a.Usage.Amount))
      ? (r.Attempts.reduce((sum, a) => sum + a.Usage.Amount, 0) / 1e9).toFixed(2) + " AI credits"
      : "";
    r.start = Math.min(secs(r.Source.created_at), ...r.Attempts.map((a) => secs(a.created_at)));
    r.duration = Math.max(
      1,
      ...r.Attempts.map((a) => Math.max(secs(a.completed_at), secs(a.created_at)) - r.start),
    );
    cases[n + ".all"] = { n, name: "Full run" };
    r.spans = r.Attempts.map((a, i) => {
      const worker =
        a.Attribution === "other" ? null : a.Slug ? slugs.get(a.Slug) : workers.get(a.Automation);
      const stage = worker?.stage && stages[worker.stage] ? worker.stage : outside;
      const from = secs(a.created_at),
        to = secs(a.completed_at),
        id = n + "." + i;
      const report = a.Report?.Body?.trim() ? a.Report : null;
      const automation = worker?.rev === ref ? worker.automation : null;
      return (cases[id] = {
        ...a,
        Report: report,
        id,
        n,
        stage,
        mappedBy: stage !== outside && worker.rev !== ref ? worker.rev.SHA : "",
        automation,
        name: esc(a.Automation),
        from,
        to,
        start: a.created_at.slice(11, 19),
        end: to > 0 ? a.completed_at.slice(11, 19) : "unknown",
        posted: report?.created_at,
        left: (100 * (from - r.start)) / r.duration,
        width: Math.max(0, (100 * (to - from)) / r.duration),
      });
    });
    for (const [i, a] of r.spans.entries()) Object.assign(a, sessionHealth(r, i));
    for (const group of vals(Object.groupBy(r.spans, (a) => a.name))) {
      if (group.length > 1) group.forEach((a, i) => (a.name += ` ${i + 1}`));
    }
    r.reportIDs = r.spans.filter((a) => a.Report).map((a) => a.id);
  }
  activity = activityRows();
  runOrder = activity
    .filter((row) => !row.Dirty)
    .map((row) => row.key)
    .filter(Boolean);
  if (!activity.some((row) => row.candidateOn) && s.filter === "candidates") s.filter = "all";
  covered.clear();
  if (!stages[s.stage] && !edges[s.stage] && s.stage !== outside)
    s.stage = order.find((k) => matches(k).length) || order[0] || outside;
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
function endpoint(a, stage, automation) {
  return a?.stage === stage && !a.mappedBy && (!automation || a.automation === automation);
}
function matches(k) {
  const edge = edges[k];
  const attempts = new Map();
  for (const n of runOrder)
    for (const a of runs[n].spans) {
      const include = edge
        ? endpoint(a, edge.from, edge.source) || endpoint(a, edge.to, edge.target)
        : a.stage === k;
      if (include && !attempts.has(a.ID)) attempts.set(a.ID, a.id);
    }
  return [...attempts.values()];
}
function linked(k) {
  const { from, to, source, target } = edges[k];
  return runOrder.some((n) =>
    runs[n].spans.some((a, i, x) => endpoint(a, to, target) && endpoint(x[i - 1], from, source)),
  );
}
const available = () => matches(s.stage).filter((id) => !pickBlock(id));
// The latest grade of a session in a recording, shown wherever sessions are listed.
function grade(id) {
  const c = covered.get(cases[id].ID);
  if (!c) return `<span class="tag">${needsImport(id) ? "Import only" : "Not graded"}</span>`;
  const set = db.Sets[c.experiment.Set].Name;
  return `<span class="tag ${c.trial.Passed ? "good" : "bad"}" title="${c.kind === "direct" ? "Graded alone" : "Graded as part of a full run"} in ${esc(set)}">${c.trial.Passed ? "Pass" : "Fail"} · ${esc(set)}</span>`;
}
// Retain the timeline, but only surface each automation's latest attempt.
function latestSessions(r) {
  return r.spans.filter(
    (a, i) => !r.spans.slice(i + 1).some((b) => (b.Slug || b.Automation) === (a.Slug || a.Automation)),
  );
}
function runStatus(r) {
  const latest = latestSessions(r);
  const signal =
    latest.find((a) => a.tone === "bad") ||
    latest.find((a) => a.tone === "wait") ||
    latest.findLast((a) => a.State && a.State !== "completed");
  if (signal) return [signal.tone, signal.label];
  return [
    "muted",
    latest.length && latest.every((a) => a.State === "completed") ? "Sessions complete" : "Unknown",
  ];
}
function problems() {
  const out = [];
  for (const n of runOrder) {
    const r = runs[n];
    for (const a of latestSessions(r))
      if (a.tone === "bad" || a.tone === "wait")
        out.push({
          tone: a.tone,
          run: r.tag,
          id: a.id,
          stage: a.stage,
          text: `${a.name}: ${a.findings[0].summary}`,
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
function layout() {
  const open = problems();
  function node(k) {
    const { name, entries, automations, parent } = stages[k];
    const ids = matches(k),
      tones = ids.map((id) => cases[id].tone);
    const flags = open.filter((p) => p.stage === k);
    const flag = flags.length
      ? `<span class="flag${flags.some((p) => p.tone === "bad") ? "" : " warning"}" title="Needs attention">${flags.length}</span>`
      : "";
    const triggers = [...new Set(automations.flatMap((a) => (a.Triggers || []).map((t) => t.event)))];
    const disabled = automations.length && automations.every((a) => a.Enabled === false);
    const caption = disabled
      ? "Disabled"
      : entries?.length
        ? "Start"
        : triggers.length
          ? stageName(triggers[0].replaceAll("_", " ")) +
            (triggers.length > 1 ? ` +${triggers.length - 1}` : "")
          : "";
    const entry = [parent && stages[parent].name, caption].filter(Boolean).join(" · ");
    return btn(
      "stage:" + encodeURIComponent(k),
      `<span><span class="stageName">${name}${flag}</span>${entry ? `<small class="entry">${entry}</small>` : ""}</span><span><small>${ids.length ? plural(ids.length, "session") : "No sessions"}</small><span class="ticks">${tones
        .slice(0, 12)
        .map((t) => `<i class="${t}"></i>`)
        .join("")}</span></span>`,
      "node " + (ids.length ? "live" : "skipped"),
      `title="${esc(triggers.join(", "))}" aria-label="${name}, ${plural(ids.length, "session")}${flags.length ? `, ${flags.length} ${flags.length === 1 ? "needs" : "need"} attention` : ""}"`,
    );
  }
  if (!order.length) return empty("No stages or automations declared at this revision.");
  const primary = order.filter((k) => stages[k].definition);
  const extra = primary.length ? order.length - primary.length : 0;
  const shown = extra && !s.standalone ? primary : order;
  const routes = Object.entries(edges).flatMap(([id, e]) => {
    const from = shown.indexOf(e.from),
      to = shown.indexOf(e.to);
    if (from < 0 || to < 0) return [];
    const used = linked(id);
    return btn(
      "stage:" + encodeURIComponent(id),
      `<svg aria-hidden="true"><path class="wire" marker-end="url(#arrow${+used})"/><path class="hit"/></svg>`,
      "edge" + (used ? " used" : ""),
      `data-from="${from}" data-to="${to}" aria-label="${e.name}" title="${e.name}"`,
    );
  });
  const markers = ["var(--sub)", "var(--wire)"]
    .map(
      (color, i) =>
        `<marker id="arrow${i}" markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="9" refX="8" refY="4" orient="auto"><path fill="${color}" d="M0 0 8 4 0 8Z"/></marker>`,
    )
    .join("");
  return card(
    `<div class="map" role="group" aria-label="Workflow"><svg width="0" height="0" aria-hidden="true"><defs>${markers}</defs></svg>${shown.map(node).join("")}${routes.join("")}</div>` +
      (routes.length
        ? `<div class="legend"><span>Consecutive sessions</span><span>Other routes</span></div>`
        : "") +
      (extra
        ? btn(
            "standalone",
            `${ic("right")} Standalone automations <span class="n">${extra}</span>`,
            "standalone",
            `aria-expanded="${!!s.standalone}"`,
          )
        : ""),
    "mapwrap",
  );
}

// Use the same routing along either axis. Adjacent stages share a straight
// connector. Longer branches and return paths run on opposite sides.
function drawRoutes(map) {
  const nodes = [...map.querySelectorAll(".node")];
  const lanes = [[], []],
    straight = new Set();
  const routes = [...map.querySelectorAll(".edge")]
    .map((button) => {
      const from = +button.dataset.from,
        to = +button.dataset.to;
      return { button, from, to, length: Math.abs(to - from) };
    })
    .sort((a, b) => a.length - b.length);
  for (const route of routes) {
    const { from, to } = route;
    const side = from < to ? 0 : 1;
    const first = Math.min(from, to),
      last = Math.max(from, to);
    if (last - first === 1 && !straight.has(first)) {
      straight.add(first);
      continue;
    }
    let lane = 0;
    while (lanes[side][lane]?.some(([a, b]) => a <= last && first <= b)) lane++;
    (lanes[side][lane] ??= []).push([first, last]);
    route.side = side;
    route.lane = lane;
  }
  const width = map.parentElement.clientWidth;
  const vertical = width < nodes.length * 164;
  const [before, after] = lanes.map((l) => (l.length ? Math.min(22 + 16 * l.length, width / 4) : 18));
  map.classList.toggle("vertical", vertical);
  map.style.padding = vertical ? `16px ${after}px 16px ${before}px` : `${before}px 20px ${after}px`;
  const boxes = nodes.map((node) => {
    const { offsetLeft: x, offsetTop: y, offsetWidth: w, offsetHeight: h } = node;
    return vertical ? { start: y, size: h, low: x, high: x + w } : { start: x, size: w, low: y, high: y + h };
  });
  for (const { button, from, to, side, lane } of routes) {
    const a = boxes[from],
      b = boxes[to];
    let x, y, path;
    // Center the keyboard/touch target on the connector; the rest of the
    // stroke is also clickable, without covering nodes inside a loop.
    const point = (u, v) => (vertical ? `${v - y} ${u - x}` : `${u - x} ${v - y}`);
    if (lane == null) {
      const start = from < to ? a.start + a.size : a.start;
      const end = from < to ? b.start : b.start + b.size;
      x = (start + end) / 2;
      y = (a.low + a.high) / 2;
      path = `M${point(start, y)} L${point(end, y)}`;
    } else {
      const sign = side ? 1 : -1;
      const base = side ? a.high : a.low;
      const margin = side ? after : before;
      const count = lanes[side].length;
      const distance = count === 1 ? 24 : 16 + ((margin - 30) * lane) / (count - 1);
      const shift = (lane + 1) / (3 * (count + 1));
      const start = a.start + a.size * (0.5 - shift);
      const end = b.start + b.size * (0.5 + shift);
      const radius = Math.sign(end - start) * 8;
      x = (start + end) / 2;
      y = base + sign * distance;
      path = `M${point(start, base)} L${point(start, y - sign * 8)} Q${point(start, y)} ${point(start + radius, y)} L${point(end - radius, y)} Q${point(end, y)} ${point(end, y - sign * 8)} L${point(end, base)}`;
    }
    button.style.left = `${vertical ? y : x}px`;
    button.style.top = `${vertical ? x : y}px`;
    for (const line of button.querySelectorAll("path")) line.setAttribute("d", path);
  }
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
  return `<header class="top"><div class="in"><button type="button" data-do="go:home" class="brand"><img src="icon.svg" alt=""><span>Factory</span></button><nav aria-label="Factory">${item("home", "Overview", "go:home")}${item("evals", "Evals", "go:evals")}${item("revisions", "Revisions", "rules")}</nav><div class="repo">${ic("lock")}<span>${esc(db.Repo)}</span></div></div></header>`;
}
function tray() {
  if (!s.picks.length || ["save", "organize"].includes(s.page)) return "";
  const names = s.picks.map(caseName).join(", "),
    importOnly = s.picks.filter(needsImport).length;
  return `<div class="tray" role="region" aria-label="Selection"><span class="count"><span class="what">${s.picks.length}<span class="wide"> ${s.picks.length === 1 ? "case" : "cases"}</span> selected</span>${importOnly ? `<span class="sub">${importOnly} for import only</span>` : ""}</span><span class="names" title="${names}">${names}</span>${btn("clear", "Clear", "btn sm ghost")}${btn("save", `Create <span class="wide">eval </span>set` + ic("right"), "btn sm primary")}</div>`;
}
function cli(action) {
  const quote = (x) => (/^[\w./-]+$/.test(x) ? x : "'" + x.replaceAll("'", "'\\''") + "'");
  const dir = db.FactoryDir ? " --factory-dir " + quote(db.FactoryDir) : "";
  return `gh factory ${action} -R ${quote(db.QualifiedRepo)} --data-dir ${quote(db.DataDir)}${dir}`;
}
