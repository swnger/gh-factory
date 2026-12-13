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
      `${r.SHA.slice(0, 7)}${!i ? " (reference)" : changedFiles(refs[0], r).length ? "" : " (same factory as reference)"} · ${r.Summary}`,
    ]);
  const title =
    head(
      "Compare revisions",
      `<div class="switch">${["Rules", "Performance"].map((m) => tab("mode", m, m, s.mode)).join("")}</div>`,
      back("go:blueprint", "Blueprint"),
    ) + (s.notice ? hint(s.notice) : "");
  if (refs.length < 2)
    return (
      title +
      hint(
        `Restart with two local commits. Replace BASE with the other commit: ${esc(cli("") + " --ref " + refs[0].SHA.slice(0, 10) + " --ref BASE")}`,
      )
    );
  const l = refs[s.base],
    r = refs[s.target];
  const picks = `<div class="columns"><label class="field">Base${select("base", "Base", options, s.base)}</label><label class="field">Target${select("target", "Target", options, s.target)}</label></div>`;
  return (
    title +
    section(
      picks +
        (l === r
          ? hint("Select two different revisions.")
          : s.mode === "Rules"
            ? rules(l, r)
            : performanceView(l, r)),
    )
  );
}
function rules(l, r) {
  const changed = changedFiles(l, r);
  const topics = [
    ["review", "Review and verification"],
    ["loop", "Automatic fixes"],
    ["triage", "Approval gates"],
    ...changed.map((k) => [k, k]),
  ];
  function describe(rev, rule) {
    if (changed.includes(rule)) return [pre(rev.Files[rule] ?? "Absent at this revision")];
    const stages = rev.Blueprint.Stages;
    const names = { review: ["review", "verify"], loop: ["remediate", "review"], triage: ["triage", "spec"] }[
      rule
    ];
    return names.map((k) => {
      const stage = stages[k];
      if (!stage) return `<h3>${stageName(k)}</h3>Not declared`;
      const conditions =
        rule === "triage"
          ? vals(stage.gates || {}).map(
              (g) => `<p>${esc(g.when)}<br>${esc(g.prompt)}<br>${esc(g.outputs)}</p>`,
            )
          : Array.isArray(stage.to)
            ? stage.to.map((t) => `<p>${esc(t.when)} → <strong>${esc(t.stage)}</strong></p>`)
            : [`<p>Next: ${esc(stage.to || "No route")}</p>`];
      return `<div class="rules"><h3>${stageName(k)}</h3>${esc(stage.outputs)}${conditions.join("")}${details("Triggers", rev.Automations?.filter((a) => a.Stage === k) || [])}</div>`;
    });
  }
  const rule = topics.some(([k]) => k === s.rule)
    ? s.rule
    : topics.find(([k]) => changed.includes(k) || describe(l, k).join("") !== describe(r, k).join(""))?.[0] ||
      "review";
  s.rule = rule;
  const sides = [describe(l, rule), describe(r, rule)];
  const differs = sides[0].map((block, i) => block !== sides[1][i]);
  const columns = `<div class="columns">${sides.map((blocks, i) => `<div class="stack"><h2>${i ? "Target" : "Base"}</h2>${blocks.map((block, j) => (i && differs[j] ? `<div class="changed">${block}</div>` : block)).join("")}</div>`).join("")}</div>`;
  const picker = `<div class="row rule-picker"><label class="field">Rule or file · ${plural(changed.length, "changed file")}${select("rule", "Rule or file", topics, rule)}</label>${changed.includes(rule) || !runOrder.length ? "" : btn("showAttempts:" + rule, "View attempts", "link")}</div>`;
  return (
    picker +
    (!differs.some(Boolean)
      ? disclosure(changed.length ? "Same displayed rules" : "No factory changes", columns)
      : columns)
  );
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

function importGuide(set, refs, sides) {
  const templates = [];
  const checklist = refs.map((rev, i) => {
    const side = i ? "Target" : "Base";
    if (sides[i].length) return signal("good", side + " · " + plural(sides[i].length, "import"));
    const alternatives = db.Revisions.flatMap((other, index) => {
      if (refs.includes(other) || changedFiles(rev, other).length) return [];
      const count = vals(db.Experiments).filter((e) => e.Set === set.ID && e.Revision === other.SHA).length;
      if (!count) return [];
      const sha = other.SHA.slice(0, 7);
      return `<p>${sha} has the same factory and ${plural(count, "import")} for this set. ${btn(`useRevision:${index}:${i}`, "Use " + sha, "link")}</p>`;
    });
    const template = {
      Name: side,
      Set: set.ID,
      Revision: rev.SHA,
      Model: "",
      Harness: "",
      Events: "",
      Repeats: 1,
      Outputs: set.Cases.map((c) => ({ Case: c.Hash, Repeat: 1, Report: "" })),
    };
    templates.push(disclosure(side + " JSON template", pre(template) + btn("template", "Copy JSON", "btn")));
    return `<div>${signal("wait", side + " · No imported outputs")}${alternatives.join("")}</div>`;
  });
  return `<div class="columns">${checklist.join("")}</div><details class="ruled"><summary>How to import</summary><div class="stack">
    <p>GitHub recordings don’t identify the deployed revision. Use reports recorded against each commit with matching model, harness, events and repeats.</p>
    ${templates.join("")}
    <p>Fill in each template and save it as FILE.json. Run this command from the Git checkout with the path to each file.</p>
    <div class="row wrap"><code id="command">${esc(cli("import"))} FILE.json</code>${btn("copy", "Copy command", "btn")}${btn("reload", "Reload results", "btn main")}</div><span id="feedback" role="status"></span></div></details>`;
}
function latestComparison() {
  const refs = new Map(db.Revisions.map((rev, i) => [rev.SHA, i]));
  const imported = vals(db.Experiments)
    .filter((e) => refs.has(e.Revision))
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
      vals(db.Experiments).filter((e) => e.Revision === rev.SHA),
      (e) => e.Set,
    ),
  );
  const set = db.Sets[s.bench] || sets.find((x) => imports.every((side) => side[x.ID])) || sets[0];
  if (!set)
    return hint(
      `Save cases with checks before importing outputs. ${btn("go:blueprint", "Start on blueprint", "link")}`,
    );
  s.bench = set.ID;
  const selector = `<label class="field">Frozen set${select(
    "bench",
    "Frozen set",
    sets.map((x) => [
      x.ID,
      sets.some((y) => y !== x && y.Name === x.Name) ? x.Name + " · " + x.ID.slice(0, 8) : x.Name,
    ]),
    set.ID,
  )}</label>`;
  const sides = imports.map((side) =>
    (side[set.ID] || []).sort((a, b) => b.Created.localeCompare(a.Created)),
  );
  if (sides.some((side) => !side.length)) return selector + importGuide(set, [l, r], sides);
  const [a, b] = sides.map((list, i) => list.find((e) => e.ID === s[i ? "right" : "left"]) || list[0]);
  s.left = a.ID;
  s.right = b.ID;
  const controls =
    selector +
    (sides.some((list) => list.length > 1)
      ? `<div class="columns">${sides
          .map((list, i) => {
            if (list.length === 1) return "";
            const title = i ? "Target experiment" : "Base experiment";
            return `<label class="field">${title}${select(
              i ? "right" : "left",
              title,
              list.map((e) => [e.ID, e.Name + " · " + e.ID.slice(0, 8)]),
              [a, b][i].ID,
            )}</label>`;
          })
          .join("")}</div>`
      : "");
  const { error, issues, pairs, summary } = paired(set, a, b);
  if (error) return controls + hint(error);
  if (issues)
    return (
      controls +
      hint("Comparison withheld until every repeat has one grade.") +
      issues.map((x) => `<div>${x.side} · ${labelFor(x.c)} · repeat ${x.i}: ${esc(x.reason)}</div>`).join("")
    );
  const n = pairs.length,
    delta = ((summary[1].passed - summary[0].passed) * 100) / n;
  const change = ([x, y]) => (x.Passed === y.Passed ? "Unchanged" : x.Passed ? "Regression" : "Gain");
  const active = pairs[s.pair];
  const scores = summary.map((x, i) => {
    const rate = ((100 * x.passed) / n).toFixed(1);
    return `<div class="scoreline"><h2>${i ? "Target" : "Base"} · ${x.passed}/${n} passed (${rate}%)</h2>
      <div class="rate"><i style="width:${rate}%"></i></div></div>`;
  });
  const pairLabel = (p) => labelFor(p.c) + (a.Repeats > 1 ? " · Repeat " + p.i : "");
  const rows = pairs.map(
    (p, i) => `<tr data-do="pair:${i}" class="${p === active ? "selected" : ""}">
    <td>${btn("pair:" + i, pairLabel(p), "link", `aria-pressed="${p === active}"`)}</td>
    <td>${outcome(p.trials[0])}</td><td>${outcome(p.trials[1])}</td><td class="${{ Gain: "good", Regression: "bad" }[change(p.trials)] || "muted"}">${change(p.trials)}</td></tr>`,
  );
  const gains = pairs.filter((p) => change(p.trials) === "Gain").length;
  const regressions = pairs.filter((p) => change(p.trials) === "Regression").length;
  return (
    controls +
    `<div class="columns">${scores.join("")}</div>
    <h2>${plural(gains, "gain")} · ${plural(regressions, "regression")}${delta === 0 ? " · Same pass rate" : ` <span class="muted sm">${Math.abs(delta).toFixed(1)} percentage points ${delta > 0 ? "higher" : "lower"}</span>`}</h2>
    <table class="comparison"><thead><tr><th>${a.Repeats > 1 ? "Case · repeat" : "Case"}</th><th>Base</th><th>Target</th><th>Change</th></tr></thead>
      <tbody>${rows.join("")}</tbody></table>` +
    (active
      ? `<div class="stack evidence"><div class="row between"><h2>${pairLabel(active)}</h2>${sourceButton(active.c)}</div>
    <div class="columns">${active.trials.map((t, i) => `<div class="stack"><h3>${i ? "Target" : "Base"}</h3>${trialBody(t, active.c)}</div>`).join("")}</div></div>`
      : "") +
    `<span class="muted sm">Imported results. Small samples do not establish a winner.</span>` +
    disclosure(
      "Comparison details",
      `<p>${esc(a.Model)} · ${esc(a.Harness)} · ${esc(a.Events)} · Vally ${esc(a.Vally)}. Provenance supplied by the recorder.</p>` +
        summary
          .map(
            (x, i) =>
              `<p>${i ? "Target" : "Base"} · ${esc([a, b][i].Name)} · ${[a, b][i].ID} · Mean elapsed: ${x.mean == null ? "unknown" : x.mean.toFixed(1) + " ms"} · Total tokens: ${x.tokens ?? "unknown"}</p>`,
          )
          .join(""),
    )
  );
}
