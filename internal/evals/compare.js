function revisions() {
  const refs = db.Revisions,
    options = refs.map((r, i) => [i, r.SHA.slice(0, 10)]);
  const title = head(
    "Compare revisions",
    `<div class="switch">${["Rules", "Performance"].map((m) => tab("mode", m, m, s.mode)).join("")}</div>`,
    back("go:blueprint", "Blueprint"),
  );
  if (refs.length < 2) return title + hint("Supply two local commits using repeated --ref flags.");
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
  const changed = [...new Set([...keys(l.Files), ...keys(r.Files)])].filter((k) => l.Files[k] !== r.Files[k]);
  const topics = [
    ["review", "Review and verification"],
    ["loop", "Automatic fixes"],
    ["triage", "Approval gates"],
    ...changed.map((k) => [k, k]),
  ];
  const fallback = l.Blueprint.Stages.review || r.Blueprint.Stages.review ? "review" : changed[0] || "triage";
  const rule = topics.some(([k]) => k === s.rule) ? s.rule : fallback;
  function describe(rev) {
    if (changed.includes(rule)) return pre(rev.Files[rule] || "Absent at this revision");
    const stages = rev.Blueprint.Stages;
    const names = { review: ["review", "verify"], loop: ["remediate", "review"], triage: ["triage", "spec"] }[
      rule
    ];
    return names
      .map((k) => {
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
      })
      .join("");
  }
  return `<div class="row rule-picker">${select("rule", "Rule or changed file", topics, rule)}${changed.includes(rule) ? "" : btn("showAttempts:" + rule, "View attempts", "btn")}</div>${note(plural(changed.length, "changed file") + " · Reference rules describe intent. Historical deployment is unknown.")}<div class="columns">${[l, r].map((rev) => `<div class="stack"><h2>${rev.SHA.slice(0, 10)}</h2>${describe(rev)}</div>`).join("")}</div>`;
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

function performanceView(l, r) {
  const sets = vals(db.Sets),
    set = db.Sets[s.bench] || sets[0];
  if (!set) return hint("Freeze a set before comparing revision outputs.");
  const selector = `<label class="field">Frozen set${select(
    "bench",
    "Frozen set",
    sets.map((x) => [x.ID, x.Name + " · " + x.ID.slice(0, 8)]),
    set.ID,
  )}</label>`;
  const sides = [l, r].map((rev) =>
    vals(db.Experiments)
      .filter((e) => e.Set === set.ID && e.Revision === rev.SHA)
      .sort((a, b) => b.Created.localeCompare(a.Created)),
  );
  if (sides.some((side) => !side.length))
    return (
      selector +
      hint(
        `No paired results. Missing ${sides
          .map((list, i) => (list.length ? "" : [l, r][i].SHA.slice(0, 7)))
          .filter(Boolean)
          .join(
            " and ",
          )}. Import revision outputs with gh factory evals import. Recorded GitHub sessions have no confirmed deployment.`,
      )
    );
  const [a, b] = sides.map((list, i) => list.find((e) => e.ID === s[i ? "right" : "left"]) || list[0]);
  const controls =
    selector +
    `<div class="columns">${sides
      .map((list, i) => {
        const title = i ? "Target experiment" : "Base experiment";
        return `<label class="field">${title}${select(
          i ? "right" : "left",
          title,
          list.map((e) => [e.ID, e.Name + " · " + e.ID.slice(0, 8)]),
          [a, b][i].ID,
        )}</label>`;
      })
      .join("")}</div>`;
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
  const active = pairs[s.pair] || pairs[0];
  const scores = summary.map((x, i) => {
    const rate = ((100 * x.passed) / n).toFixed(1);
    return `<div class="scoreline"><h2>${i ? "Target" : "Base"} · ${x.passed}/${n} passed (${rate}%)</h2>
      <div class="rate"><i style="width:${rate}%"></i></div>
      Mean elapsed: ${x.mean == null ? "unknown" : x.mean.toFixed(1) + " ms"} · Total tokens: ${x.tokens ?? "unknown"}</div>`;
  });
  const rows = pairs.map(
    (p, i) => `<tr class="${p === active ? "selected" : ""}">
    <td>${btn("pair:" + i, labelFor(p.c) + " · " + p.i, "link", `aria-pressed="${p === active}"`)}</td>
    <td>${outcome(p.trials[0])}</td><td>${outcome(p.trials[1])}</td><td>${change(p.trials)}</td></tr>`,
  );
  const gains = pairs.filter((p) => change(p.trials) === "Gain").length;
  const regressions = pairs.filter((p) => change(p.trials) === "Regression").length;
  return (
    controls +
    note(
      `Imported evidence · ${esc(a.Model)} · ${esc(a.Harness)} · ${esc(a.Events)} · Vally ${esc(a.Vally)}. Provenance supplied by the recorder. Small samples do not establish a winner.`,
    ) +
    `<div class="columns">${scores.join("")}</div>
    <h2>${delta > 0 ? "+" : ""}${delta.toFixed(1)} pp · ${plural(gains, "gain")} · ${plural(regressions, "regression")}</h2>
    <table class="comparison"><thead><tr><th>Case · repeat</th><th>Base</th><th>Target</th><th>Change</th></tr></thead>
      <tbody>${rows.join("")}</tbody></table>
    <div class="row between"><h2>${labelFor(active.c)} · repeat ${active.i}</h2>${sourceButton(active.c)}</div>
    <div class="columns">${active.trials.map((t, i) => `<div class="stack"><h3>${i ? "Target" : "Base"} · ${[l, r][i].SHA.slice(0, 7)}</h3>${trialBody(t)}</div>`).join("")}</div>`
  );
}
