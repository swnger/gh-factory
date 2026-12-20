function captureGuide(first) {
  return card(
    `<div class="capture"><div class="stack tight"><h2>${first ? "Capture your first run" : "Capture a run"}</h2><p class="muted">Read an issue’s factory history from GitHub. Add its pull request to include reviews and fixes.</p></div>
    <div class="row wrap"><label class="field">Issue<input id="issue" inputmode="numeric" placeholder="19"></label>
    <label class="field"><span>Pull request <span class="muted">optional</span></span><input id="pr" inputmode="numeric" placeholder="20"></label></div>
    <div class="cmd"><code id="command">${esc(cli("capture"))} --issue NUMBER</code>${btn("copy", ic("copy") + "Copy", "btn sm", "disabled")}</div>
    <div class="row wrap between"><p class="muted sm" role="status" id="feedback">Run the command in a terminal, then reload.</p>${btn("reload", ic("again") + "Reload history", "btn primary")}</div></div>`,
    "pad",
  );
}
// Overview: what the factory has been doing, where it struggled, and where to look next.
function overview() {
  const standard =
    keys(stages).length === 5 &&
    keys(edges).length === 6 &&
    ref.Blueprint.Start?.to === "triage" &&
    ["review", "spec", "triage", "implement", "remediate"].every((x) => stages[x]);
  const map = standard
    ? `<div class="mapwrap card" data-map></div>`
    : card(
        `<div class="stage-list">${stageKeys()
          .map((x) =>
            btn(
              "stage:" + encodeURIComponent(x),
              `${stages[x].name}<small>${plural(matches(x).length, "session")}</small>`,
              "btn",
            ),
          )
          .join("")}</div>`,
        "pad",
      );
  const sessions = runOrder.reduce((n, k) => n + runs[k].spans.length, 0);
  const title = head(esc(ref.Name), {
    sub: runOrder.length
      ? `<span>${plural(runOrder.length, "run")}</span><span>${plural(sessions, "session")}</span><span>Blueprint <code>${ref.SHA.slice(0, 7)}</code></span>`
      : "No runs captured yet",
    actions: runOrder.length
      ? btn("capture", ic("plus") + "Capture run", "btn", `aria-expanded="${!!s.capture}"`)
      : "",
  });
  if (!runOrder.length) return title + captureGuide(true) + map;
  const extra = matches("other").length;
  const issues = problems();
  const attention = issues.length
    ? sec(
        "Needs attention",
        card(
          issues
            .slice(0, s.allIssues ? undefined : 5)
            .map((p) =>
              btn(
                p.experiment ? "experiment:" + p.experiment : "attempt:" + p.id,
                `<i class="dot ${p.tone}"></i><span class="main"><span class="title">${p.text}</span></span><span class="sub">${p.run}</span>${chevron()}`,
                "item issue",
              ),
            )
            .join(""),
        ),
        issues.length > 5
          ? btn("allIssues", s.allIssues ? "Show fewer" : `Show all ${issues.length}`, "link")
          : "",
        issues.length,
      )
    : "";
  const runList = sec(
    "Runs",
    card(
      runOrder
        .map((n) => {
          const r = runs[n],
            [tone, label] = runStatus(r);
          const meta = [
            `#${r.n}`,
            r.PR ? `PR #${r.PR}` : "No PR",
            day(r.Source.created_at),
            r.spans.every((a) => a.to > 0) ? elapsed(r.duration) : "",
          ].filter(Boolean);
          const strip = r.spans
            .map(
              (a) =>
                `<i class="${a.tone}" style="left:${a.left}%;width:${Math.max(a.width, 1.5)}%" title="${a.name}: ${a.label}"></i>`,
            )
            .join("");
          return btn(
            "attempt:" + n + ".0",
            `<span class="main"><span class="title">${esc(r.Source.Title)}</span><span class="sub">${meta.join(" · ")}</span></span><span class="strip" aria-hidden="true">${strip}</span><span class="status">${signal(tone, label)}</span>${chevron()}`,
            "item run",
            `aria-label="Open run #${r.n}: ${esc(r.Source.Title)}, ${label}"`,
          );
        })
        .join(""),
    ),
    "",
    runOrder.length,
  );
  return (
    title +
    (s.capture ? captureGuide(false) : "") +
    `<section class="sec">${map}${extra ? `<div class="maphint">${btn("stage:other", `${plural(extra, "session")} ran outside this blueprint ${ic("right")}`, "link")}</div>` : ""}</section>` +
    attention +
    runList
  );
}
function sessionPick(a, label) {
  // A session chosen for import stays checked so it can be cleared here.
  const reason = selected(a.id) ? "" : pickBlock(a.id);
  return `<label class="pick" ${reason ? `title="${reason}"` : ""}><input type="checkbox" aria-label="Select ${label}${reason ? ". " + reason : ""}" data-pick="${a.id}" ${selected(a.id) ? "checked" : ""} ${reason ? "disabled" : ""}></label>`;
}
// Stage: every session of one stage across runs, ready to be selected for an eval set.
function stageView() {
  const k = s.stage,
    ids = matches(k),
    edge = edges[k],
    node = stages[k];
  const title = node?.name || edge?.name || "Outside blueprint";
  const runCount = new Set(ids.map((id) => cases[id].n)).size;
  const graded = ids.filter((id) => coverage(id) !== "gap").length;
  const switcher = `<div class="chips" role="group" aria-label="Stages">${[
    ...stageKeys(),
    ...(matches("other").length ? ["other"] : []),
  ]
    .map((x) =>
      btn(
        "stage:" + encodeURIComponent(x),
        `${stages[x]?.name || "Other"} <span class="n">${matches(x).length}</span>`,
        "chip",
        `aria-pressed="${x === k}"`,
      ),
    )
    .join("")}</div>`;
  const availableIDs = available(),
    all = availableIDs.length && availableIDs.every(selected),
    gaps = availableIDs.filter((id) => coverage(id) === "gap" && !selected(id));
  const listHead = `<div class="listhead">${availableIDs.length ? `<label class="pick"><input type="checkbox" id="pickAll" aria-label="Select all sessions with reports" ${all ? "checked" : ""}></label>` : ""}<span class="muted sm fill">${availableIDs.length ? "Select reports to grade" : "No reports to grade here"}</span>${gaps.length && gaps.length < availableIDs.length ? btn("gaps", `Select ${gaps.length} not graded`, "link sm") : ""}</div>`;
  const aliases = new Set();
  for (const id of ids) {
    const a = cases[id];
    if (a.mappedBy)
      aliases.add(`${esc(a.Automation)} → ${stages[a.stage].name} in <code>${a.mappedBy.slice(0, 7)}</code>`);
  }
  const rows = ids
    .map((id) => {
      const a = cases[id],
        r = runs[a.n];
      return `<div class="item att">${sessionPick(a, caseName(id))}${btn(
        "attempt:" + id,
        `<span class="main"><span class="title">${a.name} <span class="muted">· #${r.n} ${esc(r.Source.Title)}</span></span><span class="sub">${day(a.created_at)} · ${a.start.slice(0, 5)} UTC · ${elapsed(a.to - a.from)}${a.State && a.State !== "completed" ? " · " + esc(a.State) : ""}</span></span><span class="status">${outcomeLabel(a)}${overlaps(id) ? `<span class="tag">In #${r.n} full run</span>` : grade(id)}</span>${chevron()}`,
        "open",
        `aria-label="Open ${caseName(id)}: ${a.label}"`,
      )}</div>`;
    })
    .join("");
  const sets = vals(db.Sets).filter((set) =>
    set.Cases.some((c) =>
      ids.some((id) =>
        c.Session ? cases[id].ID === c.Session : runs[c.Source].Attempts.some((a) => a.ID === cases[id].ID),
      ),
    ),
  );
  const wiring = node
    ? `<div class="kvs">${kv("Worker", esc(node.worker))}${kv("Inputs", esc(node.inputs))}${kv("Outputs", esc(node.outputs))}</div>${details("Routes and gates", node)}${details("Automation triggers", ref.Automations?.filter((a) => a.Stage === k) || [])}`
    : edge
      ? `<p>${esc(edge.rule)}. Lists sessions of both stages, including retries.</p>${pre(edge)}`
      : "<p>Sessions whose automation is not part of this blueprint.</p>";
  return (
    head(title, {
      trail: crumbs(["go:home", "Overview"]),
      sub: `<span>${plural(ids.length, "session")} in ${plural(runCount, "run")}</span><span>${graded} graded</span>`,
    }) +
    switcher +
    (ids.length
      ? card(listHead + rows)
      : card(empty(`No sessions here yet. ${btn("go:home", "Back to overview", "link")}`))) +
    (aliases.size ? note(`${[...aliases].join("; ")}. These count toward stages, not routes.`) : "") +
    `<div class="more">${disclosure("How this stage is wired", wiring)}${sets.length ? disclosure(`Eval sets using this stage <span class="n">${sets.length}</span>`, rowsOf("set", sets)) : ""}</div>`
  );
}
function trace() {
  const a = cases[s.id],
    r = runs[a.n],
    whole = selected(a.n + ".all"),
    ticks = [0, 1, 2, 3].map((i) => Math.floor((i * r.duration) / 4));
  const credits = r.spans.every((x) => x.Usage?.Type === "ai_credits")
    ? (r.spans.reduce((v, x) => v + x.Usage.Amount, 0) / 1e9).toFixed(1) + " AI credits"
    : "";
  const [tone, label] = runStatus(r);
  const models = [...new Set(r.spans.map((x) => x.Model).filter(Boolean))].map((m) => m.replace(/^.*:/, ""));
  const title = head(esc(r.Source.Title), {
    trail: crumbs(["go:home", "Overview"]),
    sub: [
      signal(tone, label),
      link("issues/" + r.n, "#" + r.n),
      r.PR ? link("pull/" + r.PR, "PR #" + r.PR) : "",
      `<span>${day(r.Source.created_at)} · ${r.Source.created_at.slice(11, 16)} UTC</span>`,
      r.spans.every((x) => x.to > 0) ? `<span>${elapsed(r.duration)}</span>` : "",
      credits ? `<span>${credits}</span>` : "",
      models.length ? `<span>${esc(models.join(", "))}</span>` : "",
    ].join(""),
  });
  const rows = r.spans
    .map((x) => {
      const on = x.id === s.id,
        picked = whole || selected(x.id);
      return btn(
        "inspect:" + x.id,
        `<span class="who"><span class="nm">${x.name}${picked ? ic("check", "picked") : ""}</span>${outcomeLabel(x)}</span><span class="lane" aria-hidden="true">${ticks.map((t) => `<i style="left:${(100 * t) / r.duration}%"></i>`).join("")}<span class="bar ${x.tone}" style="left:${x.left}%;width:${Math.max(x.width, 0.8)}%">${x.posted ? `<b style="left:${(100 * (secs(x.posted) - x.from)) / (x.to - x.from)}%"></b>` : ""}</span></span><span class="dur">${elapsed(x.to - x.from)}</span>`,
        "tl-row",
        `aria-pressed="${on}" aria-label="${x.name}, ${x.label}, ${elapsed(x.to - x.from)}${picked ? ", selected" : ""}" title="${x.start} to ${x.end} UTC"`,
      );
    })
    .join("");
  const allPicked = r.reportIDs.length && r.reportIDs.every(selected),
    missing = r.spans.filter((x) => needsImport(x.id)).length,
    imported = needsImport(a.id);
  // A recording grades only when every chosen session has a report. Without
  // one, a case can still be frozen and graded from imported outputs.
  const wholeRun = needsImport(a.n + ".all")
    ? btn("wholeRun", "Select the whole run for import", "link sm")
    : btn("wholeRun", "Grade the whole run as one case", "link sm");
  const timeline = `<section class="timeline"><div class="tl-axis"><span>${plural(r.spans.length, "session")}</span><span class="scale">${ticks.map((t) => `<span style="left:${(100 * t) / r.duration}%">${Math.round(t / 60)}m</span>`).join("")}</span><span></span></div>${rows}<div class="tl-foot">${
    whole
      ? `<span class="muted sm">The whole run is selected as one case${missing ? " for import" : ""}.</span>${btn("wholeRun", "Use single sessions", "link sm")}`
      : `${r.reportIDs.length ? btn("pickRun", allPicked ? "Deselect all reports" : `Select all ${plural(r.reportIDs.length, "report")}`, "link sm") : ""}${wholeRun}${missing ? `<p class="muted sm">${r.reportIDs.length ? `${plural(missing, "session")} left no report. Grade the ${plural(r.reportIDs.length, "report")} that exist, or select the whole run and grade it from imported outputs.` : "No session left a report. Select the whole run to grade it from imported outputs."}</p>` : ""}`
  }</div></section>`;
  const { experiment: latest, trial: g, kind } = covered.get(a.ID) || {};
  const add = whole
    ? `<span class="tag">In full-run case</span>`
    : btn(
        "importCase",
        selected(a.id)
          ? ic("check") + (imported ? "Selected for import" : "Selected")
          : ic("plus") + (imported ? "Select for import" : "Add to eval set"),
        selected(a.id) || imported ? "btn sm" : "btn sm primary",
        `aria-pressed="${selected(a.id)}"`,
      );
  const content = {
    Report: !imported
      ? `${g ? `<div class="gradeline">${kind === "direct" ? "Graded" : "Graded with the full run"}: ${outcome(g)} in ${btn("experiment:" + latest.ID + ":" + latest.Trials.indexOf(g), esc(db.Sets[latest.Set].Name), "link")}</div>` : ""}<pre class="doc">${esc(a.Report.Body)}</pre><div class="sm">${link(a.Report.html_url.split("/").slice(5).join("/"), a.Report.created_at ? `Posted ${day(a.Report.created_at)} · ${a.Report.created_at.slice(11, 16)} UTC` : "Comment", "quiet")}</div>`
      : empty(
          `<h3>No recorded report</h3><span>No unedited report matched this session, so its recording can’t be graded. Select it for import to freeze it as a case, then grade it with outputs you import for each revision.</span>`,
        ),
    Inputs:
      `<h3>Trigger</h3>${pre(a.Trigger || "Trigger unavailable")}<h3>Prompt</h3>${pre(a.Prompt || "Prompt unavailable")}` +
      details("Session", {
        Task: a.Task,
        Session: a.ID,
        Model: a.Model,
        Start: a.created_at,
        End: a.completed_at,
        Usage: a.Usage,
      }),
    Log: a.Log ? pre(a.Log) : empty("No log captured. Capture with --logs to include session logs."),
    History:
      note("Captured history can include later edits. It is not a replay input.") +
      details("Issue", r.Source) +
      details("Pull request", r.Pull) +
      details("Comments", r.Comments) +
      details("Events", r.Events) +
      details("Commits", r.Commits),
  };
  const panel = `<aside class="detail"><div class="dhead"><div class="stack tight"><h2>${a.name}</h2><span class="muted sm">${a.start.slice(0, 5)}–${a.end.slice(0, 5)} UTC · ${elapsed(a.to - a.from)} · ${link("tasks/" + a.Task, "Task", "quiet")}</span></div>${add}</div><div class="tabs" role="group" aria-label="Session details">${keys(
    content,
  )
    .map((x) => tab("detail", x, x, s.detail))
    .join("")}</div><div class="dcontent">${content[s.detail]}</div></aside>`;
  const warnings = (r.Warnings || []).length
    ? disclosure(
        "Capture notes",
        `<p class="sm">${esc(r.Warnings.join(" "))} Ticks mark when each report was posted.</p>`,
      )
    : "";
  return title + `<div class="split card">${timeline}${panel}</div>` + warnings;
}
