const root = document.getElementById("app"),
  icons = {
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>',
    lock: '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
    pr: '<circle cx="6" cy="5" r="2.4"/><circle cx="6" cy="19" r="2.4"/><circle cx="18" cy="19" r="2.4"/><path d="M6 8v8m12 0V9q0-4-4-4h-2m2-2-2 2 2 2"/>',
    issue: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2" fill="currentColor"/>',
    right: '<path d="m9 5 7 7-7 7"/>',
    back: '<path d="m15 5-7 7 7 7"/>',
    out: '<path d="M6 18 18 6M7 6h11v11"/>',
    next: '<path d="M4 12h15m-6-6 6 6-6 6"/>',
    check: '<path d="m4 12 5 5L20 6"/>',
    x: '<path d="M6 6l12 12M6 18 18 6"/>',
    plus: '<path d="M5 12h14m-7-7v14"/>',
    minus: '<path d="M5 12h14"/>',
    set: '<path d="m12 3 10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5"/>',
    trace: '<path d="M3 5h6m-2 7h9m-3 7h8" stroke-width="3"/><path d="M4 9v3m5 4v3"/>',
    stage:
      '<rect x="3" y="4" width="12" height="6" rx="2"/><rect x="9" y="14" width="12" height="6" rx="2"/>',
    experiment: '<path d="M9 3h6m-5 0v7L4.5 19Q4 21 6 21h12q2 0 1.5-2L14 10V3M8 14h8"/>',
    diamond: '<path d="m12 3 9 9-9 9-9-9zM7 8h10M7 16h10"/>',
    folder: '<path d="M3 19V5q0-1 1-1h6l3 3h7q1 0 1 1v11q0 1-1 1H4q-1 0-1-1Z"/>',
    search: '<circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9v.2"/>',
    commit: '<path d="M2 12h5m10 0h5"/><circle cx="12" cy="12" r="5"/>',
    again: '<path d="M3 4v6h6M4 10a8.5 8.5 0 1 1 .7 6"/>',
    arrow: '<path d="M6 9h8a4 4 0 1 1 0 8h-3m-1-4-4 4 4 4M6 9V4"/>',
    compare: '<path d="M3 7h17l-4-4m5 14H4l4 4"/>',
    pause: '<path d="M9 5v14m6-14v14" stroke-width="3"/>',
    code: '<path d="m7 7-5 5 5 5m10 0 5-5-5-5M14 4l-4 16"/>',
    book: '<path d="M5 3h14v18H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2ZM3 17h16M8 3v14"/>',
    logo: '<g fill="currentColor" stroke="none"><path d="M1 2h21l-4.5 5H1zM1 9h15l-4.5 5H1zM1 16h9l-5 6H1z"/></g>',
  };
function ic(n, c = "") {
  return `<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" class="${c}">${icons[n]}</svg>`;
}
const esc = (s) =>
  String(s).replace(
    /[&<>"']/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c],
  );
const btn = (a, label, c = "", attrs = "") =>
  `<button type="button" data-do="${a}" class="${c}" ${attrs}>${label}</button>`;
const link = (path, label, c = "") =>
  `<a href="https://github.com/${esc(db.Repo + "/" + path)}" target="_blank" rel="noopener noreferrer" class="${c}">${label}${ic("out")}</a>`;
const signal = (tone, text) => `<span class="signal"><i class="dot ${tone}"></i>${text}</span>`;
const kv = (k, v) => `<div class="kv"><span>${k}</span><span>${v}</span></div>`;
const note = (s, icon = "info") => `<div class="note">${ic(icon)}<span>${s}</span></div>`;
const tab = (act, val, name, on) => btn(`${act}:${val}`, name, "", `aria-pressed="${on === val}"`);
const back = (to, text) => btn(to, ic("back") + text, "back");
const field = (key, title, value) =>
  `<label class="field">${title}<input id="${key}" value="${esc(value)}" maxlength="54" autocomplete="off"></label>`;
function select(key, title, options, value) {
  return `<select id="${key}" aria-label="${title}">${options.map(([id, t]) => `<option value="${esc(id)}" ${String(id) === String(value) ? "selected" : ""}>${esc(t)}</option>`).join("")}</select>`;
}
const plural = (n, t) => `${n} ${t}${n === 1 ? "" : "s"}`;
const tag = (label, icon = "") => `<span class="tag">${icon ? ic(icon) : ""}${label}</span>`;
const types = { direct: "Direct", indirect: "Trace only", gap: "Uncovered" };
function meter(ids) {
  const bars = ids.map(coverage),
    count = bars.filter((t) => t === "direct").length;
  return `<small>${count}/${ids.length} direct</small><span class="meter" aria-hidden="true">${bars.map((t) => `<i class="${t}"></i>`).join("")}</span>`;
}
function layout(w) {
  const phone = w < 658,
    h = phone ? 46 : 58,
    b = Math.round(phone ? Math.min(168, w * 0.34) : Math.min(184, w * 0.162)),
    d = b / 2,
    t = h / 2;
  const l = d + (phone ? Math.min(50, 0.04 * w) : 0.036 * w),
    r = w - l,
    m = w / 2,
    x = l + (r - l) / 3,
    y = w - x;
  const points = phone
    ? { triage: [l, 36], spec: [r, 36], implement: [l, 118], review: [l, 200], remediate: [r, 200] }
    : {
        triage: [l, 123],
        spec: [(l + x) / 2, 43],
        implement: [x, 123],
        review: [y, 123],
        remediate: [r, 123],
      };
  const across = (a, z, row) => [`M${a + d} ${row} H${z - d - 2}`, (a + z) / 2, row - 13];
  const wires = phone
    ? {
        plan: across(l, r, 36),
        bounded: [`M${l} ${36 + t}V${118 - t - 2}`, l, 76],
        approval: [`M${r} ${36 + t} V110 Q${r} 118 ${r - 8} 118 H${l + d + 2}`, r, 83],
        opened: [`M${l} ${118 + t} V${200 - t - 2}`, l, 158],
        fix: across(l, r, 200),
        push: [
          `M${r} ${200 + t} V238 Q${r} 246 ${r - 8} 246 H${l + 8} Q${l} 246 ${l} 238 V${200 + t + 2}`,
          m,
          246,
        ],
      }
    : {
        plan: [`M${l} ${123 - t} V51 Q${l} 43 ${l + 8} 43 H${(l + x) / 2 - d - 2}`, l - 14, 68],
        approval: [`M${(l + x) / 2 + d} 43 H${x - 8} Q${x} 43 ${x} 51 V${123 - t - 2}`, x + 26, 68],
        bounded: across(l, x, 123),
        opened: across(x, y, 123),
        fix: across(y, r, 123),
        push: [
          `M${r} ${123 - t} V51 Q${r} 43 ${r - 8} 43 H${y + 8} Q${y} 43 ${y} 51 V${123 - t - 2}`,
          (y + r) / 2,
          43,
        ],
      };
  const pos = (a, z) => `left:${a}px;top:${z}px;`;
  const control = (k, html, cls, style) =>
    btn(
      "focus:" + k,
      html,
      cls,
      `style="${style}" aria-pressed="${s.focus === k}" aria-label="${(stages[k] || edges[k]).name}, ${plural(matches(k).length, "attempt")}${s.coverage && stages[k] ? ", " + matches(k).filter((id) => coverage(id) === "direct").length + " directly evaluated" : ""}"`,
    );
  let paths = "",
    controls = "";
  for (const [k, e] of Object.entries(edges)) {
    const [path, a, z] = wires[k],
      used = linked(k);
    const active = s.focus === k || (s.focus === "loop" && ["push", "fix"].includes(k) && used);
    paths += `<path d="${path}" class="${used ? "used" : "wire"}" stroke="currentColor" stroke-width="${active ? 3 : used ? 2 : 1.3}" ${e.event ? 'stroke-dasharray="5 4"' : ""} fill="none" marker-end="url(#arrow${used ? 1 : 0})"/><path data-wire="${k}" d="${path}" stroke="transparent" stroke-width="24" fill="none"/>`;
    const short = w < 790 && w >= 658,
      word =
        short && k === "bounded"
          ? "Scope"
          : phone && k === "plan"
            ? "Plan"
            : !phone && k === "plan"
              ? "Needs plan"
              : short && k === "opened"
                ? "PR opens"
                : e.label;
    controls += control(
      k,
      `<span>${e.gate ? '<i class="gateMark"></i>' : ""}${word}</span>`,
      "edge" + (used ? " used" : ""),
      pos(a, z),
    );
  }
  const nodes = Object.keys(stages)
    .map((k) => {
      const ids = matches(k),
        n = s.overlay,
        one = ids.length === 1,
        a = cases[ids[0]];
      const state = !ids.length ? "No attempts" : !one ? plural(ids.length, "attempt") : a.label;
      const order =
        n && b >= 114 && ids.length && (ids.length <= 2 || b >= 161)
          ? `<span class="visit">${ids.map((id) => `<b>${+id.split(".")[1] + 1}</b>`).join("")}</span>`
          : "";
      const inLoop = s.focus === "loop" && matches("loop").length && ["review", "remediate"].includes(k);
      return control(
        k,
        `<span class="stageName">${stages[k].name}${s.coverage ? "" : order}</span>` +
          (s.coverage && ids.length ? meter(ids) : `<small>${state}</small>`),
        "node " + (ids.length ? "used" : "skipped") + (inLoop ? " inloop" : ""),
        pos(...points[k]) + `width:${b}px;height:${h}px`,
      );
    })
    .join("");
  const markers = ["wire", "used"]
    .map(
      (cls, i) =>
        `<marker id="arrow${i}" markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="9" refX="7" refY="4" orient="auto"><path class="${cls}" fill="currentColor" d="M0 0 8 4 0 8Z"/></marker>`,
    )
    .join("");
  return `<div class="map ${s.coverage ? "cov" : ""}" role="group" aria-label="Reference blueprint, starting at Triage. Choose a stage or transition to inspect its attempts." style="height:${phone ? 268 : 176}px"><svg class="circuit" aria-hidden="true"><defs>${markers}<pattern id="mesh" patternUnits="userSpaceOnUse" width="15" height="15"><circle cx="7" cy="7" r=".95" fill="var(--net)"/></pattern></defs><rect width="100%" height="100%" fill="url(#mesh)"/>${paths}</svg>${nodes}${controls}</div>`;
}
function attempt(id) {
  const a = cases[id],
    r = runs[a.n],
    picked = s.picks.includes(id),
    whole = s.picks.includes(a.n + ".all");
  const how = a.start + " UTC";
  const t = coverage(id),
    tail = s.coverage
      ? `<span class="covTag"><i class="meterKey ${t}"></i>${types[t]}</span>`
      : `<span class="right sm time">${elapsed(a.to - a.from)}</span>`;
  return `<div class="att"><label class="pick"><input type="checkbox" aria-label="Select ${caseName(id)}" data-pick="${id}" ${picked ? "checked" : ""} ${whole ? 'disabled title="Full trace selected"' : ""}></label>${btn("attempt:" + id, `<span><span class="sm">#${r.n}</span><span class="bold">${a.name}</span></span><span class="when sm">${how}</span><code class="muted">${a.sha}</code>${signal(a.tone, a.label)}${tail}${ic("right", "muted")}`, "attRow" + (s.coverage ? " withCov" : ""), `aria-label="Open ${caseName(id)} in timeline: ${a.label}, ${types[t]}"`)}</div>`;
}
function nav() {
  const current =
    {
      revisions: "blueprint",
      runs: "blueprint",
      trace: "blueprint",
      save: "sets",
      set: "sets",
      setup: "exps",
      compare: "exps",
      study: "studies",
      organize: "studies",
    }[s.page] || s.page;
  return `<header class="bar"><div class="brand row">${ic("logo", "blue")}<span>Factory</span></div><nav aria-label="Factory">${[
    ["blueprint", "Blueprint"],
    ["sets", "Sets"],
    ["exps", "Experiments"],
    ["studies", "Studies"],
  ]
    .map(([id, name]) =>
      btn("go:" + id, name, current === id ? "on" : "", current === id ? 'aria-current="page"' : ""),
    )
    .join("")}</nav><div class="repo row gap4">${ic("lock")}<span>${esc(db.Repo)}</span></div></header>`;
}
function entry(act, icon, title, detail, tail = "") {
  return btn(
    act,
    `${icon ? `<span class="sym">${ic(icon)}</span>` : ""}<span class="fill"><span class="bold">${title}</span><span class="sm muted">${detail}</span></span>${tail}<span class="end muted">${ic("right")}</span>`,
    "entry",
  );
}
function span(r, a, i, ticks, whole) {
  const picked = whole || s.picks.includes(a.id);
  const pick = whole
    ? ""
    : `<label class="pick"><input type="checkbox" data-pick="${a.id}" aria-label="Select ${a.name}" ${picked ? "checked" : ""}></label>`;
  const label = `<span><span class="stage">${a.name}</span><span class="under"><i class="dot ${a.tone}"></i>${a.label}</span></span>`;
  return `<div class="spanRow ${a.id === s.id ? "active" : ""}"><div class="row gap4">${pick}${btn("inspect:" + a.id, label, "inspect", `aria-pressed="${s.id === a.id}" aria-label="Inspect ${a.name}, ${a.label}, ${elapsed(a.to - a.from)}" title="${a.start} to ${a.end} UTC"`)}</div><span class="lane" aria-hidden="true">${ticks.map((t) => `<i style="left:${(100 * t) / r.duration}%"></i>`).join("")}<span class="span ${picked ? "picked" : ""}" style="left:${a.left}%;width:${a.width}%">${a.posted ? `<b style="left:${(100 * (secs(a.posted) - a.from)) / (a.to - a.from)}%"></b>` : ""}</span></span><span class="duration">${elapsed(a.to - a.from)}</span></div>`;
}
