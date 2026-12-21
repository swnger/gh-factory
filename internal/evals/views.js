function activityStatus(row) {
  if (row.key && !row.Dirty) {
    const r = runs[row.key],
      status = runStatus(r);
    if (status[0] !== "muted") return status;
    if (r.spans.some(active)) return ["active", "Running"];
    if (r.spans.some((a) => a.Attribution && !a.Log)) return ["muted", "Log unavailable"];
    return status;
  }
  const latest = new Map();
  for (const t of row.Tasks)
    if (!latest.has(t.Slug) || t.Updated > latest.get(t.Slug).Updated) latest.set(t.Slug, t);
  const failure = [...latest.values()].find((t) => failedState(t.State));
  if (failure) return ["bad", stageName(failure.State.replaceAll("_", " "))];
  if ([...latest.values()].some((t) => t.State === "waiting_for_user")) return ["wait", "Waiting for input"];
  if (row.running) return ["active", "Running"];
  return ["muted", live.busy === row.ID ? "Inspecting…" : row.Dirty ? "Update pending" : "Not inspected"];
}
const openRow = (row) =>
  row.key && !row.Dirty ? "attempt:" + row.key + ".0" : "openRun:" + encodeURIComponent(row.ID);
function liveStatus() {
  const checked = db.Feed?.Checked;
  if (live.busy) return live.busy === "refresh" ? "Refreshing…" : "Inspecting…";
  if (live.paused) return "Refresh paused";
  if (checked && secs(checked) > 0)
    return `Updated ${new Date(checked).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`;
  return live.error ? "Offline" : "Checking GitHub…";
}
// Overview: what the factory has been doing, where it struggled, and where to look next.
function overview() {
  const map = layout();
  const sessions = activity.reduce((n, row) => n + row.count, 0);
  const label = esc(ref.MissionControl.CandidateLabel);
  const pending =
    secs(db.Feed?.Checked) > 0
      ? vals(db.Feed.Rows).filter((r) => !r.Tasks?.length && (r.IssueLabel || r.PRLabel))
      : vals(db.Current)
          .map((n) => runs[n])
          .filter((r) => !r.Attempts.length && r.candidateOn);
  const unmatched =
    pending.length && s.scope !== "saved"
      ? sec(
          "Candidates without sessions",
          card(
            pending
              .map((r) => {
                const links = [
                  r.Issue && link("issues/" + r.Issue, `Issue #${r.Issue}`),
                  r.PR && link("pull/" + r.PR, `PR #${r.PR}`),
                ].filter(Boolean);
                return `<div class="item"><span class="main"><span class="title">${esc(r.Title || r.Source?.Title || "Labeled on GitHub")}</span><span class="row wrap sm">${links.join("")}</span></span></div>`;
              })
              .join(""),
          ) + `<p class="muted sm">No matching factory sessions in the loaded history.</p>`,
          "",
          pending.length,
        )
      : "";
  const title =
    head(esc(ref.Name), {
      sub: `<span>${plural(activity.length, "run")}</span><span>${plural(sessions, "session")}</span><span>Definition <code>${ref.SHA.slice(0, 7)}</code></span>`,
      actions:
        `<span class="muted sm" id="liveStatus" role="status">${liveStatus()}</span>` +
        btn("refresh", ic("again") + "Refresh", "btn"),
    }) +
    `<div id="syncResult" role="status">${live.error || db.Feed?.Warning ? note(esc(live.error || db.Feed.Warning), "alert") : ""}</div>`;
  const extra = matches(outside).length;
  const issues = problems();
  for (const row of activity) {
    const [tone, status] = activityStatus(row);
    if ((!row.key || row.Dirty) && (tone === "bad" || tone === "wait"))
      issues.push({ tone, action: openRow(row), text: `${esc(row.Title)}: ${status}`, run: row.tag });
  }
  const attention = issues.length
    ? sec(
        "Needs attention",
        card(
          issues
            .slice(0, s.allIssues ? undefined : 5)
            .map((p) =>
              btn(
                p.action || (p.experiment ? "experiment:" + p.experiment : "attempt:" + p.id),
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
  const filters = {
    all: activity,
    running: activity.filter((r) => r.running),
    attention: activity.filter((r) => ["bad", "wait"].includes(activityStatus(r)[0])),
    candidates: activity.filter((r) => r.candidateOn),
  };
  const visible = filters[s.filter];
  const chips = Object.entries({
    all: "All",
    running: "Running",
    attention: "Needs attention",
    candidates: ic("tag") + "Eval candidates",
  })
    .filter(([key]) => key !== "candidates" || filters[key].length)
    .map(([key, text]) =>
      btn(
        "filter:" + key,
        `${text} <span class="n">${filters[key].length}</span>`,
        "chip",
        `aria-pressed="${s.filter === key}"`,
      ),
    )
    .join("");
  const runList = sec(
    "Runs",
    `<div class="row wrap">${chips}</div>` +
      (visible.length
        ? card(
            visible
              .map((r) => {
                const [tone, label] = activityStatus(r);
                const meta = [
                  r.tag,
                  r.PR && r.Issue ? `PR #${r.PR}` : "",
                  r.candidateOn && `<span class="candidate">${ic("tag")} Eval candidate</span>`,
                  day(r.Updated),
                  plural(r.count, "session"),
                  r.saved
                    ? "Saved"
                    : r.Other
                      ? "Other task"
                      : r.Tasks.some((t) => t.Attribution === "name")
                        ? "Inferred by name"
                        : "",
                ].filter(Boolean);
                const strip = (runs[r.key]?.spans || [])
                  .map(
                    (a) =>
                      `<i class="${a.tone}" style="left:${a.left}%;width:${Math.max(a.width, 1.5)}%" title="${a.name}: ${a.label}"></i>`,
                  )
                  .join("");
                return btn(
                  openRow(r),
                  `<span class="main"><span class="title">${esc(r.Title)}</span><span class="sub">${meta.join(" · ")}</span></span><span class="strip" aria-hidden="true">${strip}</span><span class="status">${signal(tone, label)}</span>${chevron()}`,
                  "item run",
                  `aria-label="Open run ${r.tag}: ${esc(r.Title)}, ${label}${r.candidateOn ? ", eval candidate" : ""}"`,
                );
              })
              .join(""),
          )
        : empty(
            live.busy && !activity.length
              ? "Looking for runs on GitHub…"
              : activity.length
                ? "No runs match this filter."
                : "No runs to show. Try All agent tasks or include archived tasks.",
          )) +
      (s.scope === "saved"
        ? ""
        : `<div class="row wrap between"><div class="row wrap">${db.Feed?.More ? btn("older", "Load older tasks", "btn sm") : ""}${!db.Feed?.Archived ? btn("archive", "Include archived tasks", "link sm") : ""}</div>${secs(db.Feed?.Checked) > 0 ? btn("clearCache", "Clear local cache", "btn sm ghost") : ""}</div>`),
    `<div class="seg" role="group" aria-label="Run scope">${tab("scope", "factory", "Factory runs", s.scope)}${tab("scope", "all", "All agent tasks", s.scope)}${tab("scope", "saved", "Saved", s.scope)}</div>`,
  );
  return (
    title +
    `<section class="sec">${map}${extra ? `<div class="maphint">${btn("stage:" + outside, `${plural(extra, "session")} not mapped to this definition ${ic("right")}`, "link")}</div>` : ""}</section>` +
    attention +
    runList +
    unmatched +
    `<p class="muted sm">Label an issue or PR <code>${label}</code> on GitHub to nominate it for evaluation. Session logs stay in the local cache unless saved with a case.</p>`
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
  const [tone, label] = activityStatus({ key: a.n });
  const models = [...new Set(r.spans.map((x) => x.Model).filter(Boolean))].map((m) => m.replace(/^.*:/, ""));
  const title = head(esc(r.Issue || r.PR ? r.Source.Title : runTitle(r.Source.Title)), {
    trail: crumbs(["go:home", "Overview"]),
    sub: [
      signal(tone, label),
      r.Issue ? link("issues/" + r.Issue, r.tag) : "",
      r.PR ? link("pull/" + r.PR, "PR #" + r.PR) : "",
      r.candidateOn &&
        `<span class="candidate">${ic("tag")} ${esc(ref.MissionControl.CandidateLabel)} on ${r.candidateOn}</span>`,
      db.Feed?.Rows?.[r.ID]?.Dirty && db.Feed.Rows[r.ID].Source === a.n
        ? `<span>Showing cached sessions. An update is pending.</span>`
        : "",
      `<span>${day(r.Source.created_at)} · ${r.Source.created_at.slice(11, 16)} UTC</span>`,
      r.spans.every((x) => x.to > 0) ? `<span>${elapsed(r.duration)}</span>` : "",
      credits ? `<span>${credits}</span>` : "",
      models.length ? `<span>${esc(models.join(", "))}</span>` : "",
    ].join(""),
  });
  const rows = r.spans
    .map((x) => {
      const on = x.id === s.id,
        picked = whole || selected(x.id),
        duration = active(x) ? (x.State === "queued" ? "Queued" : "Ongoing") : elapsed(x.to - x.from);
      return btn(
        "inspect:" + x.id,
        `<span class="who"><span class="nm">${x.name}${picked ? ic("check", "picked") : ""}</span>${outcomeLabel(x)}</span><span class="lane" aria-hidden="true">${ticks.map((t) => `<i style="left:${(100 * t) / r.duration}%"></i>`).join("")}<span class="bar ${x.tone}" style="left:${x.left}%;width:${Math.max(x.width, 0.8)}%">${x.posted ? `<b style="left:${(100 * (secs(x.posted) - x.from)) / (x.to - x.from)}%"></b>` : ""}</span></span><span class="dur">${duration}</span>`,
        "tl-row",
        `aria-pressed="${on}" aria-label="${x.name}, ${x.label}, ${duration}${picked ? ", selected" : ""}" title="${x.start}${x.to > 0 ? ` to ${x.end}` : ""} UTC"`,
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
        Automation: a.Slug,
        Attribution:
          a.Attribution === "id"
            ? "Automation ID"
            : a.Attribution === "name"
              ? "Inferred by name"
              : a.Attribution,
        Session: a.ID,
        State: a.State,
        Model: a.Model,
        Start: a.created_at,
        End: a.completed_at,
        Usage: a.Usage,
      }),
    Log: a.Log ? pre(a.Log) : empty("No session log available. Tool errors could not be checked."),
    History:
      note("Captured history can include later edits. It is not a replay input.") +
      (r.Issue ? details("Issue", r.Source) : "") +
      (r.PR ? details("Pull request", r.Pull) + details("Commits", r.Commits) : "") +
      (r.Issue || r.PR
        ? details("Comments", r.Comments) + details("Events", r.Events)
        : details("Task", a.Trigger)),
  };
  const time =
    a.to > 0
      ? `${a.start.slice(0, 5)}–${a.end.slice(0, 5)} UTC · ${elapsed(a.to - a.from)}`
      : `Started ${a.start.slice(0, 5)} UTC`;
  const panel = `<aside class="detail"><div class="dhead"><div class="stack tight"><h2>${a.name}</h2><span class="muted sm">${time} · ${link("tasks/" + a.Task, "Task", "quiet")}</span></div>${add}</div><div class="tabs" role="group" aria-label="Session details">${keys(
    content,
  )
    .map((x) => tab("detail", x, x, s.detail))
    .join("")}</div><div class="dcontent">${content[s.detail]}</div></aside>`;
  // Older recordings include instructions for the retired CLI alongside real warnings.
  const notes = (r.Warnings || []).filter(
    (w) => !w.startsWith("Automatic task matching includes only numbered tasks."),
  );
  const warnings = notes.length
    ? disclosure(
        "Session notes",
        `<p class="sm">${esc(notes.join(" "))} Ticks mark when Copilot posted each result comment.</p>`,
      )
    : "";
  return title + `<div class="split card">${timeline}${panel}</div>` + warnings;
}
