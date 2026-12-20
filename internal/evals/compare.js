function changedFiles(l, r) {
  return [...new Set([...keys(l.Files), ...keys(r.Files)])].filter((k) => l.Files[k] !== r.Files[k]);
}
function defaultBase() {
  const different = db.Revisions.findIndex((r) => changedFiles(db.Revisions[0], r).length);
  return different > 0 ? different : 1;
}
const comparePrefix = "#compare?";
function comparisonHash() {
  if (s.page !== "revisions") return "";
  const params = new URLSearchParams({ tab: s.mode });
  for (const key of ["base", "target"]) {
    const rev = db.Revisions[s[key]];
    if (rev) params.set(key, rev.SHA);
  }
  if (s.autoPair) params.set("auto", "1");
  if (s.rule) params.set("rule", s.rule);
  if (s.bench) {
    params.set("set", s.bench);
    if (s.left) params.set("left", s.left);
    if (s.right) params.set("right", s.right);
    if (s.pair != null) params.set("row", s.pair);
  }
  return comparePrefix + params;
}
function restoreComparison(hash) {
  const params = new URLSearchParams(hash.slice(comparePrefix.length));
  s.page = "revisions";
  s.mode = params.get("tab") === "Performance" ? "Performance" : "Rules";
  const base = db.Revisions.findIndex((r) => r.SHA === params.get("base"));
  const target = db.Revisions.findIndex((r) => r.SHA === params.get("target"));
  const set = params.get("set");
  const missingRevision = (params.has("base") && base < 0) || (params.has("target") && target < 0);
  const stale = missingRevision || (set !== null && !Object.hasOwn(db.Sets, set));
  s.notice = stale ? `${missingRevision ? "Revision" : "Set"} unavailable. Showing defaults.` : "";
  s.base = stale || base < 0 ? defaultBase() : base;
  s.target = stale || target < 0 ? 0 : target;
  s.bench = stale ? null : set;
  s.rule = stale ? null : params.get("rule");
  s.left = stale ? null : params.get("left");
  s.right = stale ? null : params.get("right");
  s.pair = s.bench && /^\d+$/.test(params.get("row")) ? Number(params.get("row")) : null;
  const defaults = stale || (!params.has("base") && !params.has("target") && !set);
  s.autoPair = s.mode === "Rules" && (defaults || params.get("auto") === "1");
  if (defaults && s.mode === "Performance") Object.assign(s, latestComparison());
}
function revisions() {
  const refs = db.Revisions,
    options = refs.map((r, i) => [
      i,
      `${r.SHA.slice(0, 7)}${!i ? " (reference)" : changedFiles(refs[0], r).length ? "" : " (same factory)"} · ${r.Summary}`,
    ]);
  const title = head("Revisions", {
    sub: "Compare factory definitions and eval scores.",
    actions: `<div class="seg" role="group" aria-label="View">${["Rules", "Performance"].map((m) => tab("mode", m, m, s.mode)).join("")}</div>`,
  });
  if (refs.length < 2)
    return (
      title +
      note(
        `Restart with two local commits. Replace BASE with the other commit: <code>${esc(cli("control") + " --ref " + refs[0].SHA.slice(0, 10) + " --ref BASE")}</code>`,
      )
    );
  const l = refs[s.base],
    r = refs[s.target];
  const picks = `<div class="pairpick"><label class="field">Base${select("base", "Base", options, s.base)}</label><span class="arrow" aria-hidden="true">${ic("right")}</span><label class="field">Target${select("target", "Target", options, s.target)}</label></div>`;
  return (
    title +
    picks +
    (l === r
      ? note("Select two different revisions.")
      : s.mode === "Rules"
        ? rules(l, r)
        : performanceView(l, r))
  );
}
// Unified line diff with three lines of context around each change.
function diffView(a, b) {
  const x = a.split("\n"),
    y = b.split("\n"),
    n = x.length,
    m = y.length;
  if (n * m > 4e6) return null;
  const L = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
  for (let i = n - 1; i >= 0; i--)
    for (let j = m - 1; j >= 0; j--)
      L[i][j] = x[i] === y[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
  const ops = [];
  let i = 0,
    j = 0;
  while (i < n || j < m) {
    if (i < n && j < m && x[i] === y[j]) ops.push([" ", ++i, ++j, x[i - 1]]);
    else if (i < n && (j === m || L[i + 1][j] >= L[i][j + 1])) ops.push(["-", ++i, "", x[i - 1]]);
    else ops.push(["+", "", ++j, y[j - 1]]);
  }
  const near = ops.map(() => false);
  ops.forEach(([t], k) => {
    if (t !== " ") for (let d = -3; d <= 3; d++) if (ops[k + d]) near[k + d] = true;
  });
  let html = "",
    skipped = 0;
  const flush = () => {
    if (skipped)
      html += `<div class="gap"><span></span><span></span><span>${plural(skipped, "unchanged line")}</span></div>`;
    skipped = 0;
  };
  ops.forEach(([t, p, q, text], k) => {
    if (!near[k]) return skipped++;
    flush();
    html += `<div class="${{ "+": "add", "-": "del", " ": "" }[t]}"><span>${p}</span><span>${q}</span><span>${t === " " ? " " : t} ${esc(text)}</span></div>`;
  });
  flush();
  const added = ops.filter(([t]) => t === "+").length,
    removed = ops.filter(([t]) => t === "-").length;
  return { html: `<div class="diff">${html}</div>`, added, removed };
}
function rules(l, r) {
  const changed = changedFiles(l, r);
  const base = workflow(l),
    target = workflow(r);
  const topics = [...new Set([...target.order, ...base.order])].map((k) => {
    const node = target.stages[k] || base.stages[k];
    return [k, node.definition ? node.definition.displayName || k : node.automations[0].Name];
  });
  const count = topics.length;
  for (const file of changed) topics.push(["/file/" + file, file]);
  if (!topics.length) return note("No stages, automations or changed files at these revisions.");
  const differs = (k) =>
    k.startsWith("/file/") || JSON.stringify(base.stages[k]) !== JSON.stringify(target.stages[k]);
  const rule = topics.some(([k]) => k === s.rule)
    ? s.rule
    : (topics.find(([k]) => differs(k)) || topics[0])[0];
  s.rule = rule;
  const item = ([k, name]) =>
    btn(
      "rule:" + encodeURIComponent(k),
      `<span class="main">${esc(name)}</span>${differs(k) ? `<i class="dot wait" title="Changed"></i>` : ""}`,
      "item side",
      k === rule ? 'aria-current="true"' : "",
    );
  const side = `<nav class="card sidelist" aria-label="Rules and files"><div class="sidehead">Rules</div>${topics.slice(0, count).map(item).join("")}<div class="sidehead">Changed files <span class="n">${changed.length}</span></div>${changed.length ? topics.slice(count).map(item).join("") : `<p class="muted sm pad">No factory files changed.</p>`}</nav>`;
  let main;
  if (rule.startsWith("/file/")) {
    const file = rule.slice(6);
    const before = l.Files[file],
      after = r.Files[file],
      d = diffView(before ?? "", after ?? "");
    main =
      `<div class="sech"><h2 class="mono">${esc(file)}</h2><span class="sm">${before == null ? "Added in target" : after == null ? "Removed in target" : d ? `<span class="good">+${d.added}</span> <span class="bad">−${d.removed}</span>` : ""}</span></div>` +
      (d ? d.html : `<div class="columns">${pre(before)}${pre(after)}</div>`);
  } else {
    const sides = [base.stages[rule], target.stages[rule]];
    const shortcut =
      stages[rule] && matches(rule).length
        ? btn("stage:" + encodeURIComponent(rule), "View sessions" + ic("right"), "link")
        : "";
    main =
      `<div class="sech"><h2>${(sides[1] || sides[0]).name}</h2>${shortcut}</div>` +
      (differs(rule) ? "" : note("These rules are the same in both revisions.")) +
      `<div class="columns">${sides.map((node, i) => `<div class="stack"><span class="colhead">${i ? "Target" : "Base"}</span><div class="rules ${i && differs(rule) ? "changed" : ""}">${node ? `<h3>${node.name}</h3>${wiring(node)}` : "Not declared"}</div></div>`).join("")}</div>`;
  }
  // Narrow screens pick from a menu so the comparison starts in view.
  const menu = `<label class="field rulepick">Rule or file${select(
    "rule",
    "Rule or file",
    topics.map(([k, name]) => [k, (differs(k) ? "Changed · " : "") + name]),
    rule,
  )}</label>`;
  return `<div class="revgrid">${side}${menu}<section class="stack revmain">${main}</section></div>`;
}

function paired(set, l, r) {
  const mismatches = ["Set", "Model", "Events", "Harness", "Repeats", "Vally"].filter(
    (k) => !l[k] || l[k] !== r[k],
  );
  if (mismatches.length || l.Set !== set.ID || !l.Revision || !r.Revision || l.Revision === r.Revision)
    return { error: "Unmatched inputs: " + (mismatches.join(", ") || "set or revision") };
  const pairs = [],
    issues = [];
  const sides = [l, r].map((e) => Object.groupBy(e.Trials, (t) => `${t.Case}/${t.Repeat}`));
  for (const c of set.Cases)
    for (let i = 1; i <= l.Repeats; i++) {
      const trials = sides.map((index, j) => {
        const matches = index[`${c.Hash}/${i}`] || [];
        if (matches.length !== 1 || matches[0].Passed == null)
          issues.push({
            side: j ? "Target" : "Base",
            c,
            i,
            reason: matches.length > 1 ? "Duplicate" : matches[0]?.Error || "Missing grade",
          });
        return matches[0];
      });
      pairs.push({ c, i, trials });
    }
  if (issues.length) return { issues };
  if (l.Trials.length !== pairs.length || r.Trials.length !== pairs.length)
    return { error: "Unexpected trials outside the frozen set or repeat range." };
  const summary = [l, r].map((e) => {
    const sum = (k) =>
      e.Trials.some((t) => t[k] == null) ? null : e.Trials.reduce((n, t) => n + Number(t[k]), 0);
    const elapsed = sum("ElapsedMS");
    return {
      passed: sum("Passed"),
      tokens: sum("Tokens"),
      mean: elapsed == null ? null : elapsed / pairs.length,
    };
  });
  return { pairs, summary };
}

// A single commit can contain multiple factories. Older imports used default discovery.
function importedFor(e, rev) {
  return e.Revision === rev.SHA && (e.FactoryDir ? e.FactoryDir === rev.Directory : !db.FactoryDir);
}
function importGuide(set, refs, sides) {
  const templates = [];
  const checklist = refs.map((rev, i) => {
    const side = i ? "Target" : "Base";
    if (sides[i].length) return signal("good", side + " · " + plural(sides[i].length, "import"));
    const alternatives = db.Revisions.flatMap((other, index) => {
      if (refs.includes(other) || changedFiles(rev, other).length) return [];
      const count = vals(db.Experiments).filter((e) => e.Set === set.ID && importedFor(e, other)).length;
      if (!count) return [];
      const sha = other.SHA.slice(0, 7);
      return `<p>${sha} has the same factory and ${plural(count, "import")} for this set. ${btn(`useRevision:${index}:${i}`, "Use " + sha, "link")}</p>`;
    });
    const template = {
      Name: side,
      Set: set.ID,
      Revision: rev.SHA,
      FactoryDir: rev.Directory,
      Model: "",
      Harness: "",
      Events: "",
      Repeats: 1,
      Outputs: set.Cases.map((c) => ({ Case: c.Hash, Repeat: 1, Report: "" })),
    };
    templates.push(disclosure(side + " template", pre(template) + btn("template", "Copy JSON", "btn sm")));
    return `<div class="stack tight">${signal("wait", side + " · No imported outputs")}${alternatives.join("")}</div>`;
  });
  return card(
    `<div class="stack"><div class="stack tight"><h2>Import outputs for both revisions</h2><p class="muted">GitHub recordings don’t say which revision was deployed, so scores per revision come from imported outputs. Record each commit’s outputs with the same model, harness, events and repeats.</p></div>
    <div class="columns">${checklist.join("")}</div>
    <ol class="steps"><li>Copy the JSON template for each missing side. Put each case’s output text in <code>Report</code>.${templates.join("")}</li><li>Save it as FILE.json and run this from the Git checkout:<div class="cmd"><code id="command">${esc(cli("evals grade"))} --outputs FILE.json</code>${btn("copy", ic("copy") + "Copy", "btn sm")}</div></li><li>Reload to compare. ${btn("reload", ic("again") + "Reload results", "btn sm primary")} <span id="feedback" class="muted sm" role="status"></span></li></ol></div>`,
    "pad",
  );
}
function latestComparison() {
  const refs = new Map(db.Revisions.map((rev, i) => [rev.SHA, i]));
  const imported = vals(db.Experiments)
    .filter((e) => refs.has(e.Revision) && importedFor(e, db.Revisions[refs.get(e.Revision)]))
    .sort((a, b) => b.Created.localeCompare(a.Created));
  for (const group of vals(Object.groupBy(imported, (e) => e.Set))) {
    const first = refs.get(group[0].Revision);
    const other = group.find((e) => e.Revision !== group[0].Revision);
    if (!other) continue;
    const second = refs.get(other.Revision);
    return { bench: other.Set, base: Math.max(first, second), target: Math.min(first, second) };
  }
}
function performanceView(l, r) {
  const sets = vals(db.Sets);
  const imports = [l, r].map((rev) =>
    Object.groupBy(
      vals(db.Experiments).filter((e) => importedFor(e, rev)),
      (e) => e.Set,
    ),
  );
  const set = db.Sets[s.bench] || sets.find((x) => imports.every((side) => side[x.ID])) || sets[0];
  if (!set)
    return note(`Save an eval set before importing outputs. ${btn("go:home", "Select sessions", "link")}`);
  s.bench = set.ID;
  const selector = `<label class="field">Eval set${select(
    "bench",
    "Eval set",
    sets.map((x) => [
      x.ID,
      sets.some((y) => y !== x && y.Name === x.Name) ? x.Name + " · " + x.ID.slice(0, 8) : x.Name,
    ]),
    set.ID,
  )}</label>`;
  const sides = imports.map((side) =>
    (side[set.ID] || []).sort((a, b) => b.Created.localeCompare(a.Created)),
  );
  if (sides.some((side) => !side.length))
    return `<div class="form">${selector}</div>` + importGuide(set, [l, r], sides);
  const [a, b] = sides.map((list, i) => list.find((e) => e.ID === s[i ? "right" : "left"]) || list[0]);
  s.left = a.ID;
  s.right = b.ID;
  const controls = `<div class="form">${selector}${sides
    .map((list, i) => {
      if (list.length === 1) return "";
      const title = i ? "Target import" : "Base import";
      return `<label class="field">${title}${select(
        i ? "right" : "left",
        title,
        list.map((e) => [e.ID, e.Name + " · " + e.ID.slice(0, 8)]),
        [a, b][i].ID,
      )}</label>`;
    })
    .join("")}</div>`;
  const { error, issues, pairs, summary } = paired(set, a, b);
  if (error) return controls + note(error, "alert");
  if (issues)
    return (
      controls +
      note("Comparison withheld until every repeat has one grade.", "alert") +
      card(
        issues
          .map(
            (x) =>
              `<div class="item"><span class="main">${x.side} · ${labelFor(x.c)} · repeat ${x.i}</span><span class="muted sm">${esc(x.reason)}</span></div>`,
          )
          .join(""),
      )
    );
  const n = pairs.length,
    delta = ((summary[1].passed - summary[0].passed) * 100) / n;
  const change = ([x, y]) => (x.Passed === y.Passed ? "Unchanged" : x.Passed ? "Regression" : "Gain");
  const active = pairs[s.pair];
  const scores = summary.map((x, i) => {
    const rate = ((100 * x.passed) / n).toFixed(1);
    return `<div class="stat"><span class="muted sm">${i ? "Target" : "Base"}</span><span class="figure">${rate}%</span><span class="muted sm">${x.passed}/${n} passed</span><div class="rate"><i style="width:${rate}%"></i></div></div>`;
  });
  const pairLabel = (p) => labelFor(p.c) + (a.Repeats > 1 ? " · Repeat " + p.i : "");
  const rows = pairs.map(
    (p, i) => `<tr class="${p === active ? "selected" : ""}">
    <td>${btn("pair:" + i, pairLabel(p), "link", `aria-pressed="${p === active}"`)}</td>
    <td>${outcome(p.trials[0])}</td><td>${outcome(p.trials[1])}</td><td class="${{ Gain: "good", Regression: "bad" }[change(p.trials)] || "muted"}">${change(p.trials)}</td></tr>`,
  );
  const gains = pairs.filter((p) => change(p.trials) === "Gain").length;
  const regressions = pairs.filter((p) => change(p.trials) === "Regression").length;
  return (
    controls +
    `<div class="stats">${scores.join("")}<div class="stat"><span class="muted sm">Change</span><span class="figure">${plural(gains, "gain")} · ${plural(regressions, "regression")}${delta === 0 ? " · Same pass rate" : ""}</span><span class="muted sm">${delta === 0 ? "Small samples do not establish a winner." : `${Math.abs(delta).toFixed(1)} points ${delta > 0 ? "higher" : "lower"}. Small samples do not establish a winner.`}</span></div></div>` +
    card(
      `<table class="comparison"><thead><tr><th>${a.Repeats > 1 ? "Case · repeat" : "Case"}</th><th>Base</th><th>Target</th><th>Change</th></tr></thead><tbody>${rows.join("")}</tbody></table>`,
    ) +
    (active
      ? card(
          `<div class="pairdetail stack"><div class="sech"><h2>${pairLabel(active)}</h2>${sourceButton(active.c)}</div><div class="columns">${active.trials.map((t, i) => `<div class="stack"><span class="colhead">${i ? "Target" : "Base"} · ${outcome(t)}</span>${trialBody(t, active.c)}</div>`).join("")}</div></div>`,
          "pad",
        )
      : "") +
    disclosure(
      "Comparison details",
      `<p>${esc(a.Model)} · ${esc(a.Harness)} · ${esc(a.Events)} · Vally ${esc(a.Vally)}. Settings as stated in the imported file.</p>` +
        summary
          .map(
            (x, i) =>
              `<p>${i ? "Target" : "Base"} · ${esc([a, b][i].Name)} · ${[a, b][i].ID} · Mean elapsed: ${x.mean == null ? "unknown" : x.mean.toFixed(1) + " ms"} · Total tokens: ${x.tokens ?? "unknown"}</p>`,
          )
          .join(""),
    )
  );
}
