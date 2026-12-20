function captureGuide(first) {
  return card(
    `<div class="capture"><div class="stack tight"><h2>${first ? "Capture your first run" : "Capture a run"}</h2><p class="muted">Enter an issue, a pull request or both. For scheduled runs and other tasks without a number, enter the GitHub task ID.</p>
    <p class="muted">Or label an issue or PR <code>${esc(ref.MissionControl.CandidateLabel)}</code> on GitHub and choose Sync candidates.</p></div>
    <div class="row wrap"><label class="field">Issue<input id="issue" inputmode="numeric" placeholder="19"></label>
    <label class="field">Pull request<input id="pr" inputmode="numeric" placeholder="20"></label>
    <label class="field">Task IDs<input id="tasks" placeholder="Separate with spaces"></label></div>
    <label class="check sm"><input type="checkbox" id="logs">Include session logs to check for tool errors. Logs can contain private data.</label>
    <div class="cmd"><code id="command">${esc(cli("capture"))} --issue NUMBER</code>${btn("copy", ic("copy") + "Copy", "btn sm", "disabled")}</div>
    <div class="row wrap between"><p class="muted sm" role="status" id="feedback">Run the command in a terminal, then reload.</p>${btn("reload", ic("again") + "Reload history", "btn primary")}</div></div>`,
    "pad",
  );
}
// Overview: what the factory has been doing, where it struggled, and where to look next.
function overview() {
  const map = layout();
  const sessions = runOrder.reduce((n, k) => n + runs[k].spans.length, 0);
  const label = esc(ref.MissionControl.CandidateLabel);
  const pending = vals(db.Current)
    .map((n) => runs[n])
    .filter((r) => !r.Attempts.length && r.candidateOn);
  const unmatched = pending.length
    ? sec(
        "Candidates without sessions",
        card(
          pending
            .map((r) => {
              const links = [
                r.Issue && link("issues/" + r.Issue, `Issue #${r.Issue}`),
                r.PR && link("pull/" + r.PR, `PR #${r.PR}`),
              ].filter(Boolean);
              return `<div class="item"><span class="main"><span class="title">${esc(r.Source.Title)}</span><span class="row wrap sm">${links.join("")}</span></span></div>`;
            })
            .join(""),
        ) +
          `<p class="muted sm">No matching sessions found. Sync again later or capture a specific task by ID.</p>`,
        "",
        pending.length,
      )
    : "";
  const title =
    head(esc(ref.Name), {
      sub: runOrder.length
        ? `<span>${plural(runOrder.length, "run")}</span><span>${plural(sessions, "session")}</span><span>Definition <code>${ref.SHA.slice(0, 7)}</code></span>`
        : "No runs captured yet",
      actions:
        btn(
          "sync",
          ic("again") + "Sync candidates",
          "btn",
          `title="Read issues and PRs labeled ${label} from GitHub"`,
        ) +
        (runOrder.length
          ? btn("capture", ic("plus") + "Capture run", "btn", `aria-expanded="${!!s.capture}"`)
          : ""),
    }) +
    `<div id="syncResult" role="status">${db.Sync ? note(`<code>${label}</code> · ${esc(db.Sync)}`, "check") : ""}</div>`;
  if (!runOrder.length) return title + unmatched + captureGuide(true) + map;
  const extra = matches(outside).length;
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
  const candidates = runOrder.filter((n) => runs[n].candidateOn);
  const visible = s.candidatesOnly ? candidates : runOrder;
  const runList = sec(
    "Runs",
    card(
      visible
        .map((n) => {
          const r = runs[n],
            [tone, label] = runStatus(r);
          const meta = [
            r.tag,
            r.PR && r.Issue ? `PR #${r.PR}` : "",
            r.candidateOn && `<span class="candidate">${ic("tag")} Eval candidate</span>`,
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
            `aria-label="Open run ${r.tag}: ${esc(r.Source.Title)}, ${label}${r.candidateOn ? ", eval candidate" : ""}"`,
          );
        })
        .join(""),
    ),
    candidates.length
      ? btn(
          "candidates",
          `${ic("tag")} Eval candidates <span class="n">${candidates.length}</span>`,
          "chip",
          `aria-pressed="${!!s.candidatesOnly}"`,
        )
      : "",
    visible.length,
  );
  return (
    title +
    (s.capture ? captureGuide(false) : "") +
    `<section class="sec">${map}${extra ? `<div class="maphint">${btn("stage:" + outside, `${plural(extra, "session")} not mapped to this definition ${ic("right")}`, "link")}</div>` : ""}</section>` +
    attention +
    runList +
    unmatched
  );
}
function sessionPick(a, label) {
  const reason = pickBlock(a.id);
  return `<label class="pick" ${reason ? `title="${reason}"` : ""}><input type="checkbox" aria-label="Select ${label}${reason ? ". " + reason : ""}" data-pick="${a.id}" ${selected(a.id) ? "checked" : ""} ${reason ? "disabled" : ""}></label>`;
}
function wiring(node) {
  const d = node.definition;
  const info = [];
  if (d) {
    if (d.description) info.push(`<p>${esc(d.description)}</p>`);
    if (node.parent) info.push(kv("Inside", esc(node.parent)));
    for (const entry of node.entries) info.push(kv("Start", esc(entry.when || "Unconditional")));
    for (const field of ["worker", "inputs", "outputs"])
      if (d[field]) info.push(kv(stageName(field), esc(d[field])));
    for (const route of transitions(d.start?.to))
      info.push(
        kv("Start inside", `<code>${esc(route.stage)}</code>${route.when ? " · " + esc(route.when) : ""}`),
      );
    for (const key of node.gates) {
      const gate = d.gates[key];
      info.push(
        kv("Gate", [key, gate.when, gate.prompt, gate.outputs].filter(Boolean).map(esc).join("<br>")),
      );
    }
    for (const route of transitions(d.to))
      info.push(kv("Next", `<code>${esc(route.stage)}</code>${route.when ? " · " + esc(route.when) : ""}`));
    if (d.prompt) info.push(details("Procedure", d.prompt));
  }
  for (const a of node.automations) {
    info.push(`<h3>${esc(a.Name)}${a.Enabled === false ? " · Disabled" : ""}</h3>`);
    if (a.Worker && a.Worker !== d?.worker) info.push(kv("Worker", esc(a.Worker)));
    if (a.Publishes) info.push(kv("Possible event", esc(a.Publishes)));
    for (const t of a.Triggers || []) info.push(details(t.event, t));
  }
  return `<div class="kvs">${info.join("")}</div>`;
}

// Sessions of one stage, standalone automation or route across runs.
function stageView() {
  const k = s.stage,
    ids = matches(k),
    edge = edges[k],
    node = stages[k];
  const title = node?.name || edge?.name || "Unmapped sessions";
  const runCount = new Set(ids.map((id) => cases[id].n)).size;
  const graded = ids.filter((id) => coverage(id) !== "gap").length;
  const switcher = `<div class="chips" role="group" aria-label="Stages and automations">${stageKeys()
    .map((x) =>
      btn(
        "stage:" + encodeURIComponent(x),
        `${stages[x]?.name || "Unmapped"} <span class="n">${matches(x).length}</span>`,
        "chip",
        `aria-pressed="${x === k}"`,
      ),
    )
    .join("")}</div>`;
  const availableIDs = available(),
    all = availableIDs.length && availableIDs.every(selected),
    gaps = availableIDs.filter((id) => coverage(id) === "gap" && !selected(id));
  const listHead = `<div class="listhead">${availableIDs.length ? `<label class="pick"><input type="checkbox" id="pickAll" aria-label="Select all available sessions" ${all ? "checked" : ""}></label>` : ""}<span class="muted sm fill">${availableIDs.length ? "Select sessions for an eval set" : "Full runs already selected"}</span>${gaps.length && gaps.length < availableIDs.length ? btn("gaps", `Select ${gaps.length} not graded`, "link sm") : ""}</div>`;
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
        `<span class="main"><span class="title">${a.name} <span class="muted">· ${r.tag} ${esc(r.Source.Title)}</span></span><span class="sub">${day(a.created_at)} · ${a.start.slice(0, 5)} UTC · ${elapsed(a.to - a.from)}</span></span><span class="status">${outcomeLabel(a)}${overlaps(id) ? `<span class="tag">In ${r.tag} full run</span>` : grade(id)}</span>${chevron()}`,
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
  const rule = edge ? edge.rules.map((r) => esc(r.when || r.event || "Unconditional")).join("<br>") : "";
  const definition = node
    ? wiring(node)
    : edge
      ? pre(edge.rules) + wiring(stages[edge.from]) + wiring(stages[edge.to])
      : "";
  return (
    head(title, {
      trail: crumbs(["go:home", "Overview"]),
      sub: `<span>${plural(ids.length, "session")} in ${plural(runCount, "run")}</span><span>${graded} graded</span>`,
    }) +
    switcher +
    (edge
      ? note(
          `${rule}<br>Sessions at both ends, including retries. ${linked(k) ? "These ran consecutively in a recording. That alone does not prove a handoff." : "No consecutive sessions recorded."}`,
        )
      : "") +
    (ids.length ? card(listHead + rows) : empty("No sessions recorded here yet.")) +
    (aliases.size ? note(`${[...aliases].join("; ")}. These count toward sessions, not routes.`) : "") +
    `<div class="more">${definition ? (ids.length ? disclosure("How this works", definition) : definition) : ""}${sets.length ? disclosure(`Related eval sets <span class="n">${sets.length}</span>`, rowsOf("set", sets)) : ""}</div>`
  );
}
function trace() {
  const a = cases[s.id],
    r = runs[a.n],
    whole = selected(a.n + ".all"),
    ticks = [0, 1, 2, 3]
      .map((i) => Math.floor((i * r.duration) / 4))
      .filter((t, i, list) => !i || t !== list[i - 1]);
  const tickLabel = (t) => (r.duration < 240 ? `${t}s` : `${Math.round(t / 60)}m`);
  const credits = r.spans.every((x) => x.Usage?.Type === "ai_credits")
    ? (r.spans.reduce((v, x) => v + x.Usage.Amount, 0) / 1e9).toFixed(1) + " AI credits"
    : "";
  const [tone, label] = runStatus(r);
  const models = [...new Set(r.spans.map((x) => x.Model).filter(Boolean))].map((m) => m.replace(/^.*:/, ""));
  const title = head(esc(r.Source.Title), {
    trail: crumbs(["go:home", "Overview"]),
    sub: [
      signal(tone, label),
      r.Issue ? link("issues/" + r.Issue, r.tag) : "",
      r.PR ? link("pull/" + r.PR, "PR #" + r.PR) : "",
      r.candidateOn &&
        `<span class="candidate">${ic("tag")} ${esc(ref.MissionControl.CandidateLabel)} on ${r.candidateOn}</span>`,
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
  const wholeRun = missing
    ? btn("wholeRun", "Select the whole run for import", "link sm")
    : btn("wholeRun", "Grade the whole run as one case", "link sm");
  const timeline = `<section class="timeline"><div class="tl-axis"><span>${plural(r.spans.length, "session")}</span><span class="scale">${ticks.map((t) => `<span style="left:${(100 * t) / r.duration}%">${tickLabel(t)}</span>`).join("")}</span><span></span></div>${rows}<div class="tl-foot">${
    whole
      ? `<span class="muted sm">The whole run is selected as one case${missing ? " for import" : ""}.</span>${btn("wholeRun", "Use single sessions", "link sm")}`
      : `${r.reportIDs.length ? btn("pickRun", allPicked ? "Deselect linked results" : `Select ${plural(r.reportIDs.length, "linked result")}`, "link sm") : ""}${wholeRun}${missing ? `<p class="muted sm">Import outputs for ${plural(missing, "session")} to grade the whole run.</p>` : ""}`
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
  const findings = a.findings
    .map((f) => {
      const evidence = f.route
        ? btn("stage:" + encodeURIComponent(f.route), "View route", "link")
        : btn("detail:" + f.tab, "View " + f.tab.toLowerCase(), "link");
      return note(`<strong>${f.summary}</strong><br>${esc(f.detail)} ${evidence}`, "alert");
    })
    .join("");
  const content = {
    Result:
      findings +
      (!imported
        ? `${g ? `<div class="gradeline">${kind === "direct" ? "Graded" : "Graded with the full run"}: ${outcome(g)} in ${btn("experiment:" + latest.ID + ":" + latest.Trials.indexOf(g), esc(db.Sets[latest.Set].Name), "link")}</div>` : ""}<pre class="doc">${esc(a.Report.Body)}</pre><div class="sm">${link(a.Report.html_url.split("/").slice(5).join("/"), a.Report.created_at ? `Posted ${day(a.Report.created_at)} · ${a.Report.created_at.slice(11, 16)} UTC` : "Comment", "quiet")}</div>`
        : `<div class="kvs">${kv("Session", stageName(a.State || "unknown"))}${a.Trigger ? kv("Trigger", esc(a.Trigger)) : ""}${kv("Evidence", btn("detail:History", "History", "link") + (a.Log ? " · " + btn("detail:Log", "Session log", "link") : " · No log captured"))}</div>`),
    Inputs:
      `<h3>Trigger</h3>${pre(a.Trigger || "Trigger unavailable")}<h3>Prompt</h3>${pre(a.Prompt || "Prompt unavailable")}` +
      details("Session", {
        Task: a.Task,
        Session: a.ID,
        State: a.State,
        Model: a.Model,
        Start: a.created_at,
        End: a.completed_at,
        Usage: a.Usage,
      }),
    Log: a.Log ? pre(a.Log) : empty("No log captured. Capture with --logs to include session logs."),
    History:
      note("Captured history can include later edits. It is not a replay input.") +
      (r.Issue ? details("Issue", r.Source) : "") +
      (r.PR ? details("Pull request", r.Pull) + details("Commits", r.Commits) : "") +
      (r.Issue || r.PR
        ? details("Comments", r.Comments) + details("Events", r.Events)
        : details("Task", a.Trigger)),
  };
  const panel = `<aside class="detail"><div class="dhead"><div class="stack tight"><h2>${a.name}</h2><span class="muted sm">${a.start.slice(0, 5)}–${a.end.slice(0, 5)} UTC · ${elapsed(a.to - a.from)} · ${link("tasks/" + a.Task, "Task", "quiet")}</span></div>${add}</div><div class="tabs" role="group" aria-label="Session details">${keys(
    content,
  )
    .map((x) => tab("detail", x, x, s.detail))
    .join("")}</div><div class="dcontent">${content[s.detail]}</div></aside>`;
  const warnings = (r.Warnings || []).length
    ? disclosure(
        "Capture notes",
        `<p class="sm">${esc(r.Warnings.join(" "))} Ticks mark when Copilot posted each result comment.</p>`,
      )
    : "";
  return title + `<div class="split card">${timeline}${panel}</div>` + warnings;
}
