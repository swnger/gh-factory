// Pages, addresses and actions. Views only describe a page; this file owns
// which page is open, how links restore it, and what each control does.
const views = {
  home: overview,
  stage: stageView,
  trace,
  save: saveSet,
  set: setView,
  evals: evalsView,
  study: studyView,
  organize,
  compare: experiment,
  revisions,
};
// How each page appears in the address, and the state a link may restore.
// restore returns null when the link names something that no longer exists.
const routes = {
  home: { path: "" },
  // Earlier versions listed sets, experiments and studies separately.
  evals: { path: "evals", aliases: ["sets", "exps", "studies"] },
  stage: {
    path: "stage",
    params: () => ({ id: s.stage }),
    restore: ({ id }) =>
      Object.hasOwn(stages, id) || Object.hasOwn(edges, id) || id === outside ? { stage: id } : null,
  },
  trace: {
    path: "trace",
    params: () => ({ id: s.id, tab: s.detail }),
    restore: ({ id, tab }) =>
      Object.hasOwn(cases, id) && cases[id].ID
        ? { id, detail: ["Inputs", "Log", "History"].includes(tab) ? tab : "Result" }
        : null,
  },
  compare: {
    path: "experiment",
    params: () => ({ id: s.experiment, trial: s.trial }),
    restore: ({ id, trial }) =>
      Object.hasOwn(db.Experiments, id)
        ? {
            experiment: id,
            trial: /^\d+$/.test(trial) && db.Experiments[id].Trials[+trial] ? +trial : null,
          }
        : null,
  },
  set: {
    path: "set",
    params: () => ({ id: s.set }),
    restore: ({ id }) => (Object.hasOwn(db.Sets, id) ? { set: id } : null),
  },
  study: {
    path: "study",
    params: () => ({ id: s.study }),
    restore: ({ id }) => (Object.hasOwn(db.Studies, id) ? { study: id } : null),
  },
};
function pageHash() {
  if (s.page === "revisions") return comparisonHash();
  // Unsaved forms belong to the page that opened them.
  if (s.page === "save" || s.page === "organize") return location.hash;
  const { path, params } = routes[s.page];
  return path ? `#${path}${params ? "?" + new URLSearchParams(params()) : ""}` : "";
}
function restorePage(hash) {
  if (hash.startsWith(comparePrefix)) return restoreComparison(hash);
  const [path, query] = hash.slice(1).split("?");
  const page = keys(routes).find(
    (k) => path && (routes[k].path === path || routes[k].aliases?.includes(path)),
  );
  const restore = routes[page]?.restore || (() => ({}));
  const state = page && restore(Object.fromEntries(new URLSearchParams(query)));
  if (state) go(page, state);
  else go("home");
}
// Open a page. Leaving the set form puts back the selection it started from.
function go(page, state = {}) {
  if (s.page === "save" && page !== "save") s.picks = s.oldPicks;
  Object.assign(s, state);
  s.page = page;
}
// Open a form, remembering where to return.
function form(page, state) {
  s.prev = s.page;
  Object.assign(s, state);
  s.page = page;
}
let mapObserver;
function render(restoring = false) {
  mapObserver?.disconnect();
  const body = views[s.page]();
  root.innerHTML =
    nav() +
    `<div class="page ${s.page}">${s.notice ? `<div role="status">${note(esc(s.notice), "alert")}</div>` : ""}${body}</div>` +
    tray();
  s.notice = "";
  const hash = pageHash();
  if (hash !== location.hash) {
    const url = location.pathname + location.search + hash;
    if (restoring || hash.split("?")[0] === location.hash.split("?")[0])
      history.replaceState(history.state, "", url);
    else history.pushState({ fromApp: true }, "", url);
  }
  if (byId("pickAll")) byId("pickAll").indeterminate = !byId("pickAll").checked && available().some(selected);
  if (s.page === "save") updateReady();
  const map = root.querySelector(".map");
  if (map) {
    drawRoutes(map);
    mapObserver = new ResizeObserver(() => drawRoutes(map));
    mapObserver.observe(map.parentElement);
  }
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

// Serialize reads per tab. A click takes priority over the next background
// inspection, and background updates never replace an in-progress form.
let pending,
  nextRefresh = 0;
function watching() {
  return (
    !document.hidden &&
    !live.paused &&
    !root.inert &&
    !s.picks.length &&
    (s.page === "home" || s.page === "trace")
  );
}
async function readLive(Action, ID) {
  live.busy = ID || Action;
  if (Action === "refresh") nextRefresh = Date.now() + 60000;
  if (byId("liveStatus")) byId("liveStatus").textContent = liveStatus();
  try {
    const res = await fetch("/live", {
      method: "POST",
      headers: { "X-Factory": "local", "Content-Type": "application/json" },
      body: JSON.stringify({ Action, ID }),
    });
    if (!res.ok) throw Error((await res.text()).trim());
    const { Feed, Sources } = await res.json();
    const previous = cases[s.id];
    const follow =
      s.scope !== "saved" && previous && db.Feed.Rows?.[runs[previous.n].ID]?.Source === previous.n;
    const keep = new Set([
      ...vals(db.Current),
      ...vals(db.Sets).flatMap((set) => set.Cases.map((c) => c.Source)),
      ...vals(Feed.Rows || {}).map((r) => r.Source),
    ]);
    if (previous && s.page === "trace") keep.add(previous.n);
    for (const id of s.picks) keep.add(cases[id].n);
    for (const key of keys(db.Sources)) if (!keep.has(key)) delete db.Sources[key];
    Object.assign(db.Sources, Sources);
    db.Feed = Feed;
    if (Action !== "inspect") live.error = "";
    if (follow && s.page === "trace" && !s.picks.length) {
      const key = Feed.Rows?.[runs[previous.n].ID]?.Source;
      const i = runs[key]?.Attempts.findIndex((a) => a.ID === previous.ID);
      if (i >= 0) s.id = key + "." + i;
    }
    prepare();
    return Feed.Rows?.[ID]?.Source;
  } catch (err) {
    live.error = `${ID ? "Could not inspect this run" : "Refresh failed"}: ${err.message}`;
    if (/rate limit/i.test(err.message)) nextRefresh = Date.now() + 300000;
  } finally {
    live.busy = "";
  }
}
function repaint() {
  const focus = document.activeElement.dataset.do;
  const opened = [...root.querySelectorAll("details[open]")].map(
    (d) => d.querySelector("summary").textContent,
  );
  const scroll = root.querySelector(".dcontent pre")?.scrollTop;
  render(true);
  for (const d of root.querySelectorAll("details"))
    if (opened.includes(d.querySelector("summary").textContent)) d.open = true;
  if (scroll && root.querySelector(".dcontent pre")) root.querySelector(".dcontent pre").scrollTop = scroll;
  if (focus) root.querySelector(`[data-do="${CSS.escape(focus)}"]`)?.focus({ preventScroll: true });
}
async function poll(includeRecent = false) {
  if (!watching() || pending || !db || !db.Feed) return;
  const refresh = Date.now() >= nextRefresh;
  const read = async (action, id) => {
    pending = readLive(action, id);
    await pending;
    pending = null;
    if (watching()) repaint();
  };
  if (refresh) await read("refresh");
  if (live.error && /rate limit|Refresh failed/i.test(live.error)) return;
  const recent = activity.filter((r) => !r.saved && (!r.Other || r.key));
  const inspect = recent.filter(
    (r, i) => r.running || ((refresh || includeRecent) && (r.Dirty || (i < 10 && !r.key))),
  );
  inspect.sort((a, b) => Number(b.running) - Number(a.running));
  for (const row of inspect) {
    if (!watching() || pending || /rate limit/i.test(live.error)) break;
    await read("inspect", row.ID);
  }
}

async function manual(action, id) {
  if (pending) await pending;
  live.error = "";
  const row = db.Feed.Rows?.[id];
  if (action === "inspect" && row && !row.Dirty && runs[row.Source]) return row.Source;
  return readLive(action, id);
}
const checked = (kind) => [...root.querySelectorAll(`input[name=${kind}]:checked`)].map((x) => x.value);
// Click actions, named by each control's data-do="action:value:index".
// An action changes state and the click handler renders once afterwards.
// Actions that only update the current page in place return false.
const actions = {
  go: (page) => go(page),
  standalone() {
    s.standalone = !s.standalone;
  },
  stage: (k) => go("stage", { stage: decodeURIComponent(k) }),
  attempt: (id) => go("trace", { id: id.replace(/\.all$/, ".0"), detail: "Result" }),
  set: (id) => go("set", { set: id }),
  study: (id) => go("study", { study: id }),
  experiment: (id, trial) => go("compare", { experiment: id, trial: trial === undefined ? null : +trial }),
  rules: () =>
    go("revisions", { pair: null, autoPair: true, left: null, right: null, bench: null, mode: "Rules" }),
  benchmark(set) {
    const e = s.page === "compare" ? db.Experiments[s.experiment] : null;
    const state = { autoPair: false, bench: set, mode: "Performance", pair: null };
    if (e?.Revision) {
      const index = db.Revisions.findIndex((rev) => importedFor(e, rev));
      if (index < 0)
        throw Error(
          `Restart the UI ${e.FactoryDir ? "with --factory-dir " + e.FactoryDir : "with the default factory"}, --ref ${e.Revision} and a second --ref to compare this experiment.`,
        );
      if (index === Number(s.base)) state.left = e.ID;
      else Object.assign(state, { target: index, right: e.ID });
    }
    go("revisions", state);
  },
  save: () => form("save", { parent: "", oldPicks: s.picks }),
  derive: () => form("save", { parent: s.set, oldPicks: s.picks, picks: db.Sets[s.set].Cases.map(sourceID) }),
  edit: (id) => form("organize", { study: id }),
  cancel: () => go(s.prev),

  detail: (tab) => (s.detail = tab),
  inspect: (id) => (s.id = id),
  trial: (i) => (s.trial = +i),
  pair: (i) => (s.pair = +i),
  rule: (k) => (s.rule = decodeURIComponent(k)),
  mode(mode) {
    if (mode === "Performance" && s.autoPair) Object.assign(s, latestComparison(), { autoPair: false });
    s.mode = mode;
  },
  useRevision(index, side) {
    s[side === "0" ? "base" : "target"] = +index;
    s.pair = null;
  },
  scope(value) {
    s.scope = value;
    s.filter = "all";
    prepare();
  },
  filter(value) {
    s.filter = s.filter === value ? "all" : value;
  },
  allIssues: () => (s.allIssues = !s.allIssues),
  async openRun(value) {
    const id = decodeURIComponent(value);
    const key = (await manual("inspect", id)) || db.Feed.Rows?.[id]?.Source;
    if (runs[key]) go("trace", { id: key + ".0", detail: "Result" });
    else if (!live.error)
      s.notice = "GitHub hasn’t published a session yet. This run will refresh automatically.";
  },
  async clearCache() {
    if (
      !confirm(
        "Clear cached tasks and session logs? Saved recordings and eval sets will stay. Refresh will pause until you resume or reopen Mission Control.",
      )
    )
      return;
    await manual("clear");
    live.paused = !live.error;
  },
  async refresh() {
    live.paused = false;
    if (pending) await pending;
    await request();
    await manual("refresh");
    if (!live.error) setTimeout(() => poll(true), 0);
  },
  older: () => manual("older"),
  archive: () => manual("archive"),

  importCase: () => pick([s.id]),
  pickRun: () => pick(runs[cases[s.id].n].reportIDs),
  gaps: () => pick(available().filter((id) => coverage(id) === "gap" && !selected(id))),
  wholeRun() {
    const n = cases[s.id].n;
    full(n, !selected(n + ".all"));
  },
  clear: () => (s.picks = []),

  async template(_, __, button) {
    await navigator.clipboard.writeText(button.previousElementSibling.textContent);
    button.textContent = "JSON copied";
    return false;
  },
  async copy() {
    await navigator.clipboard.writeText(byId("command").textContent);
    byId("feedback").textContent = "Command copied. Run it in a terminal, then reload.";
    return false;
  },
  async reload() {
    await request();
  },
  async freeze() {
    const Cases = s.picks.map((id, i) => ({
      Source: cases[id].n,
      Session: cases[id].ID || "",
      Checks: checks(i),
    }));
    const set = await request({
      Action: "freeze",
      Set: { Name: byId("name").value, Parent: s.parent, Cases },
      StudyID: byId("group").value,
    });
    go("set", { set, picks: s.parent ? s.oldPicks : [] });
  },
  async grade(_, __, button) {
    button.textContent = "Grading locally…";
    const experiment = await request({ Action: "grade", SetID: s.set, StudyID: byId("group").value });
    go("compare", { experiment, trial: null });
  },
  async store() {
    const study = await request({
      Action: "study",
      Study: {
        ID: s.study,
        Name: byId("name").value,
        Question: byId("question").value,
        Sets: checked("Sets"),
        Experiments: checked("Experiments"),
      },
    });
    go("study", { study });
  },
};
// On narrow screens, these actions reveal the part of the page they changed.
const reveal = { inspect: ".detail", trial: ".evidence", rule: ".revmain" };
root.onclick = async (e) => {
  const button = e.target.closest("[data-do]");
  if (!button) return;
  const [act, v, index] = button.dataset.do.split(":");
  const page = s.page,
    label = button.innerHTML;
  // Block input while the server saves or grades.
  root.inert = [
    "freeze",
    "grade",
    "store",
    "reload",
    "refresh",
    "openRun",
    "clearCache",
    "archive",
    "older",
  ].includes(act);
  try {
    if ((await actions[act](v, index, button)) === false) return;
    root.inert = false;
    render();
    // Rendering replaces the page, so return focus to the same control, or
    // to the new heading when the control is gone or the page changed.
    const again = page === s.page && root.querySelector(`[data-do="${CSS.escape(button.dataset.do || "")}"]`);
    (again || root.querySelector("h1"))?.focus({ preventScroll: true });
    if (page !== s.page) window.scrollTo(0, 0);
    else if (reveal[act] && window.innerWidth <= 860)
      root.querySelector(reveal[act])?.scrollIntoView({ block: "start" });
    else if (act === "pair") root.querySelector(".pairdetail")?.scrollIntoView({ block: "nearest" });
  } catch (err) {
    if (act === "grade") button.innerHTML = label;
    alert(err.message);
  } finally {
    root.inert = false;
  }
};
root.onchange = (e) => {
  const x = e.target;
  if (x.dataset.pick) pick([x.dataset.pick]);
  else if (x.id === "pickAll") pick(available());
  else if (["base", "target", "rule", "bench", "left", "right"].includes(x.id)) {
    s[x.id] = x.value;
    if (x.id === "base" || x.id === "target") {
      s.rule = null;
      s.autoPair = false;
    }
    s.pair = null;
  } else return;
  render();
  const control = x.id ? byId(x.id) : root.querySelector(`[data-pick="${x.dataset.pick}"]`);
  control?.focus({ preventScroll: true });
};
root.oninput = () => {
  if (s.page === "save") updateReady();
};
function openLocation() {
  if (!db) return;
  restorePage(location.hash);
  if (s.notice) window.scrollTo(0, 0);
  render(true);
}
window.addEventListener("hashchange", openLocation);
window.addEventListener("DOMContentLoaded", () =>
  request()
    .then(() => {
      openLocation();
      document.addEventListener("visibilitychange", () => {
        if (!document.hidden) poll();
      });
      setInterval(poll, 15000);
      return poll();
    })
    .catch((err) => (root.textContent = err.message)),
);
