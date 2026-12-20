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
function render(restoring = false) {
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
const checked = (kind) => [...root.querySelectorAll(`input[name=${kind}]:checked`)].map((x) => x.value);
// Click actions, named by each control's data-do="action:value:index".
// An action changes state and the click handler renders once afterwards.
// Actions that only update the current page in place return false.
const actions = {
  go: (page) => go(page),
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
  capture() {
    s.capture = !s.capture;
  },
  allIssues: () => (s.allIssues = !s.allIssues),
  candidates() {
    s.candidatesOnly = !s.candidatesOnly;
  },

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
    if (!runOrder.length && !vals(db.Current).some((n) => runs[n].candidateOn))
      s.notice = "No runs yet. Check that capture finished in the selected directory.";
    s.capture = false;
  },
  async sync(_, __, button) {
    db.Sync = "";
    button.textContent = "Syncing…";
    byId("syncResult").innerHTML = note(
      `Reading issues and PRs labeled <code>${esc(ref.MissionControl.CandidateLabel)}</code> from GitHub…`,
    );
    await request({ Action: "sync" });
    s.capture = false;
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
  root.inert = ["freeze", "grade", "store", "reload", "sync"].includes(act);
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
    if (act === "sync" && byId("syncResult")) {
      button.innerHTML = label;
      byId("syncResult").innerHTML = note(`Sync failed: ${esc(err.message)}`, "alert");
      return;
    }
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
root.oninput = ({ target }) => {
  if (s.page === "save") updateReady();
  if (!["issue", "pr", "tasks", "logs"].includes(target.id)) return;
  const [issue, pr, tasks] = ["issue", "pr", "tasks"].map((id) => byId(id).value.trim());
  const valid = /^[1-9]\d*$/;
  const ids = tasks.split(/\s+/).filter(Boolean);
  const ok =
    (issue || pr || tasks) &&
    (!issue || valid.test(issue)) &&
    (!pr || (valid.test(pr) && pr !== issue)) &&
    ids.every((id) => /^[\w-]+$/.test(id));
  const args = [issue && "--issue " + issue, pr && "--pr " + pr, ...ids.map((id) => "--task " + id)];
  if (byId("logs").checked) args.push("--logs");
  byId("command").textContent =
    cli("capture") + " " + (ok ? args.filter(Boolean).join(" ") : "--issue NUMBER");
  root.querySelector('[data-do="copy"]').disabled = !ok;
  byId("feedback").textContent = ok
    ? "Run the command in a terminal, then reload."
    : "Use distinct positive numbers without # or task IDs without URLs.";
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
    .then(openLocation)
    .catch((err) => (root.textContent = err.message)),
);
