// Read tool result markers in rendered gh logs, never keywords in the model's
// prose or in repository content. A successful retry clears the same command.
function toolErrors(log) {
  const errors = new Map();
  let command, tool;
  const lines = log.split(/\r?\n/);
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (line.startsWith("Bash: ") || line.startsWith("Call to ")) {
      command = null;
      tool = line.startsWith("Call to ") ? line.slice(8).trim() : null;
      if (!tool && lines[i + 1]?.startsWith("$ ")) {
        command = lines[++i].trimEnd();
        while (/^  (?!<shellId:)\S/.test(lines[i + 1])) command += "\n" + lines[++i].trimEnd();
      }
    }
    const exit = command && line.match(/^\s*<shellId: \S+ completed with exit code (\d+)>\s*$/);
    if (exit) {
      if (Number(exit[1])) errors.set(command, `Shell exit ${exit[1]} on log line ${i + 1}`);
      else errors.delete(command);
      command = null;
    }
    if (tool && line.trimEnd() === "Output:") {
      while (lines[i + 1]?.trim() === "") i++;
      const start = ++i;
      while (lines[i + 1]?.trim() && !/^(Call to |Bash: |Input:)/.test(lines[i + 1])) i++;
      const output = lines
        .slice(start, i + 1)
        .join("\n")
        .trim();
      if (output.startsWith("{")) {
        try {
          if (JSON.parse(output).isError === true)
            errors.set(start, `${tool} reported an error on log line ${start + 1}`);
        } catch {
          // Rendered or truncated output need not be valid JSON.
        }
      }
      tool = null;
    }
  }
  return [...errors.values()];
}

// A GitHub account can be acting for a person or an agent. Report the
// observable follow-up, without guessing who initiated it or why.
function followUp(r, a, i) {
  if (!a.Task) return;
  const prior = r.spans.slice(0, i).findLast((x) => x.Task === a.Task);
  if (prior?.State !== "completed" || !(prior.to > 0 && prior.to <= a.from)) return;
  return {
    label: "Task resumed",
    summary: "Another session on the same task",
    detail: `The task resumed after a completed session. The recording doesn’t identify who requested it.`,
    tab: "Inputs",
  };
}

function missingSteps(a, later) {
  if (!a.automation || a.automation.Enabled === false) return [];
  const missing = [];
  for (const [route, edge] of Object.entries(edges)) {
    if (!endpoint(a, edge.from, edge.source)) continue;
    const node = stages[edge.from],
      next = stages[edge.to];
    if (edge.target) {
      // GitHub lists completion-triggered tasks independently, without a
      // parent ID. Their absence from a discovered group is not a gap.
      if (a.Attribution) continue;
      if (edge.target.Enabled === false || !edge.rules.some((t) => t.event === "automation_completed"))
        continue;
    } else {
      // A conditional route, gate or inline procedure need not start a task.
      if (
        node.definition.to !== edge.to ||
        node.gates.length ||
        !next.automations.some((x) => x.Enabled !== false)
      )
        continue;
    }
    if (later.some((x) => endpoint(x, edge.to, edge.target) || (x.mappedBy && x.stage === edge.to))) continue;
    missing.push({
      label: "Recording gap",
      summary: `No subsequent ${edge.target ? esc(edge.target.Name) : next.name} session recorded`,
      detail: edge.target
        ? "The definition includes a completion trigger. The follow-up may be outside this capture. Include its task ID with --task."
        : "The definition routes directly to this stage. Check for inline work or a partial capture before assuming it was skipped.",
      route,
    });
  }
  return missing;
}

const failedState = (state) =>
  ["failed", "cancelled", "canceled", "timed_out", "error", "crashed", "stopped"].includes(state);
function sessionHealth(r, i) {
  const a = r.spans[i];
  const state = stageName((a.State || "unknown").replaceAll("_", " "));
  const failed = failedState(a.State);
  const findings = [];
  if (failed) findings.push({ summary: state, detail: "GitHub reported this session state.", tab: "Inputs" });
  if (a.State === "waiting_for_user")
    findings.push({
      label: "Waiting for input",
      summary: "Waiting for input",
      detail: "GitHub reports that this session needs a response.",
      tab: "Inputs",
    });
  const errors = a.Log ? toolErrors(a.Log) : [];
  if (errors.length)
    findings.push({
      label: "Tool error",
      summary: plural(errors.length, "tool error"),
      detail: errors.join(" · "),
      tab: "Log",
    });
  if (a.State === "completed") {
    const follow = followUp(r, a, i);
    if (follow) findings.push(follow);
    findings.push(...missingSteps(a, r.spans.slice(i + 1)));
  }
  return {
    tone: failed ? "bad" : findings.length ? "wait" : "muted",
    label: findings[0]?.label || state,
    findings,
  };
}
