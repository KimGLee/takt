// The selected space is the only machine selector. Never retry a remote
// command on the client or move a pending confirmation to a different host.
import { View, div, svg, image, PathBuilder } from "gpui-kit";
import { h_flex, v_flex, InputState, Input } from "gpui-base";
import { panes, run, checking, exec, props as currentProps, spaces, theme, window } from "herdr";

const views = ["fleet", "accounts"];
const providers = ["claude", "codex", "pi", "opencode", "copilot", "grok", "agy", "cursor", "amp"];
const target = () => spaces().find(space => space.active)?.machine;
const hostName = host => host === null ? "This computer" : host;
const label = text => div().min_w(0).truncate().child(text);
const button = (id, text, click, t) => h_flex().id(id).flex_none().items_center()
  .justify_center().rounded(6).px(8).h(25).text_size(12).font_medium().cursor_pointer()
  .hover(s => s.bg(t.hover).text_color(t.foreground)).on_click((_, cx) => click(cx)).child(text);

function palette() {
  const t = theme();
  // Use native theme colors for text and states, with contrasting provider
  // tints on both light and dark surfaces.
  const rgb = (t.surface ?? t.background).slice(1, 7).match(/../g).map(x => parseInt(x, 16));
  const dark = rgb[0] * .299 + rgb[1] * .587 + rgb[2] * .114 < 135;
  const colors = dark
    ? ["#f69a71", "#87acf9", t.foreground, "#bca4fe", t.foreground, t.foreground, "#62ccab"]
    : ["#bd5128", "#3064ca", t.foreground, "#7249cc", t.foreground, t.foreground, "#037c61"];
  return { ...t, dark, green: dark ? "#73d6a4" : "#097347", amber: dark ? "#ffb360" : "#ab5205",
    tint: id => colors[providers.indexOf(id)] ?? t.accent };
}

function meter(m, tint, slim, t) {
  const pct = Math.max(0, Math.min(100, m.used));
  const tone = pct >= 90 ? t.amber : tint;
  return h_flex().h(20).gap(7).items_center().text_color(t.muted).text_size(11.5)
    .tooltip([m.name + " · " + pct.toFixed(1) + "% used", m.tooltip].filter(Boolean).join(" · "))
    .child(label(m.name).w(slim ? 48 : 65))
    .child(div().flex_1().min_w(12).relative().h(5).rounded(3).bg(t.border)
      .child(div().h(5).rounded(3).w(pct + "%").bg(tone))
      .children((m.markers || []).map(mark => div().absolute().top(-4)
        .left(Math.min(98, Math.max(0, mark.used)) + "%").w(3).h(13).rounded(2).bg(t.foreground))))
    .child(div().w(34).text_right().text_color(pct >= 90 ? tone : t.foreground)
      .child(Math.round(pct) + "%"))
    .child(label(m.hint || "").text_right().w(slim ? 46 : 62));
}

// Keep job colors consistent across themes and between cards and allocation bars.
const priorityColor = (p, t) => ({ P0: "#ff6938", P1: "#63aafa", P2: "#31c9bd", P3: "#939aa8" })[p] || t.muted;
const memory = n => n >= 1024 ? (n/1024).toFixed(n%1024 ? 1 : 0) + "G" : n + "M";

// Follow dashboard.html .jrow. The pane width takes the place of the viewport.
function jobCard(j, width, compact, t) {
  const color = priorityColor(j.priority, t);
  const recent = j.kind === "recent", line = compact && j.kind === "queue";
  const main = h_flex().flex_wrap().flex_grow(1).flex_basis(line ? 120 : width <= 640 ? "100%" : 280)
    .min_w(0).items_baseline().gap_x(8).gap_y(2)
    .child(div().flex_none().rounded(3).px(4).bg(color).text_color("#11151c").text_size(11).font_semibold().child(j.priority))
    .child(label(j.title).font_semibold());
  if (!line && j.who) main.child(label(j.who).text_size(12).text_color(t.muted));
  for (const tag of j.tags || []) main.child(label(tag).px(5).border_1().border_color(t.border).rounded(4).text_color(t.muted).text_size(11));
  const meta = h_flex().flex_wrap().max_w("100%").min_w(0).items_baseline().gap_x(12).gap_y(3).text_size(11).text_color(t.muted);
  if (recent) meta.child(label(j.badge).font_semibold().text_color(j.badge === "done" ? t.green : t.amber));
  const size = +(j.cpu || 0).toFixed(1) + (j.cpu === 1 ? " core   " : " cores   ") + memory(j.memory || 0);
  meta.child(label(j.detail || recent ? size : "shared"));
  if (j.hint) meta.child(label(line ? j.hint.replace(/^wait /,"") : j.hint));
  if (recent) {
    if (j.machine) meta.child(label(j.machine));
    meta.child(label(new Date(j.at).toTimeString().slice(0,8)));
    if (j.exit_code) meta.child(label("exit " + j.exit_code).text_color(t.amber));
  }
  const card = h_flex().flex_wrap().items_baseline().gap_x(14).gap_y(3).px(10).py(line ? 4 : 7).rounded(7).bg(t.raised)
    .flex_1().min_w(0).border_1().border_color(t.border).tooltip([j.title, j.subtitle, j.detail, j.warning].filter(Boolean).join(" · "))
    .child(main);
  const reason = () => div().w("100%").text_size(12).text_color(t.amber).child(j.warning);
  if (j.warning && !line) card.child(reason());
  card.child(meta);
  if (j.warning && line) card.child(reason().pl(31));
  return h_flex().flex_none().rounded(7).overflow_hidden().bg(color).pl(4).child(card);
}

// Same fitting rule as dashboard.html allocParts. A measured job takes its
// actual share first. Reservations divide the remaining room proportionally.
function shares(key, total, jobs, h) {
  const ram = key === "memory";
  const measured = j => ram ? j.measured_mem : j.measured_cpu;
  const live = jobs.length ? jobs.some(measured) : !!(ram ? h.mem_live : h.cpu_live);
  let used = 0, reserved = 0;
  for (const j of jobs) {
    if (measured(j)) used += j[key] || 0;
    else reserved += j[key] || 0;
  }
  const fit = live && reserved && total ? Math.min(1, Math.max(0,total-used) / reserved) : 1;
  const sum = used + reserved * fit, scale = Math.max(1,total,sum);
  const budget = ram && live && h.mem_live ? h.budget || 0 : 0;
  let keep = ram ? h.reserved_mem || 0 : h.reserved_cpu || 0;
  if (budget) keep = Math.max(0,total-budget);
  if (!ram && live) keep += Math.max(0,(h.busy || 0)*total/100 - sum);
  const widths = jobs.map(j => (j[key] || 0) * (measured(j) ? 1 : fit) / scale * 100);
  return {live, sum, budget, widths, keep: (live ? Math.min(keep, Math.max(0, scale-sum)) : keep) / scale * 100};
}

function allocation(key, total, jobs, h, width, compact, t) {
  const ram = key === "memory";
  const {live, sum, budget, widths, keep} = shares(key,total,jobs,h);
  const track = h_flex().flex_1().min_w(0).h(10).rounded(4).overflow_hidden().bg(t.border);
  widths.forEach((value,i) => {
    if (value > 0) track.child(div().flex_none().h(10).w(value+"%").bg(priorityColor(jobs[i].priority,t))
      .border_r(1).border_color(t.surface).tooltip(jobs[i].title + " · " + jobs[i].detail));
  });
  if (keep > 0) {
    track.child(div().flex_1());
    const hatch = h_flex().flex_none().overflow_hidden().w(keep+"%").gap(3).tooltip("Other processes and Interactive capacity");
    for (let n=0; n<Math.ceil(width*keep/500); n++) hatch.child(div().flex_none().w(2).h(10).bg(t.muted).opacity(.45));
    track.child(hatch);
  }
  const fmt = ram ? memory : n => String(+n.toFixed(1));
  const units = ram ? "" : " cores";
  let caption = fmt(sum) + " of " + fmt(budget || total) + units;
  if (compact) caption = fmt(sum) + "/" + fmt(budget || total);
  else if (live) {
    caption = "jobs use " + fmt(sum) + (budget ? " of their " : " of ") + fmt(budget || total) + units;
    if (!ram && h.cpu_live && h.busy >= 85) caption += " · pressure " + Math.round(h.cpu_pressure || 0) + "%";
  }
  else caption += " reserved" + (ram ? " · " + memory(h.free || 0) + " free" : " · " + Math.round(h.busy || 0) + "% busy");
  const title = ram ? compact ? "MEM" : "Memory" : "CPU";
  const text = label(caption).text_color(t.muted).tooltip(caption);
  const row = h_flex().items_center().gap(7).text_size(11)
    .child(div().w(compact ? 24 : 57).text_size(compact ? 10 : 12).child(title)).child(track);
  if (!compact && width <= 640) return v_flex().gap(2).child(row).child(text.ml(64).text_size(11));
  return row.child(text);
}

function strip(stats, width, t) {
  const box = v_flex().flex_none().p(7).gap(8).rounded(7).border_1().border_color(t.border);
  const columns = width <= 640 ? (width < 300 ? 1 : 2) : Math.floor((width-48)/190);
  for (let i = 0; i < stats.length; i += columns) {
    const line = h_flex().gap(6).items_center();
    for (const m of stats.slice(i, i + columns)) {
      const samples = m.samples || [];
      const scale = ["DSK", "NET"].includes(m.name) ? Math.max(1, ...samples.map(([a,b]) => a+b)) : 100;
      const chart = h_flex().items_end().gap(1).flex_none().h(24);
      for (const [a,b] of samples) {
        const height = n => Math.max(0, Math.min(24, Math.round(24*n/scale)));
        chart.child(v_flex().w(1).flex_none()
          .child(div().h(Math.min(height(b), 24-height(a))).bg("#ff743e"))
          .child(div().h(height(a)).bg("#66a8f3")));
      }
      line.child(h_flex().flex_1().min_w(0).gap(6).items_center().text_size(11)
        .when(width > 640 && m !== stats[i], el => el.pl(10).border_l(1).border_color(t.border))
        .child(v_flex().flex_none().text_color(t.muted).text_size(7).children([...m.name].map(letter => div().h(7).child(letter))))
        .child(samples.length ? chart : div().h(1).w(39).bg(t.border))
        .child(v_flex().min_w(0).flex_1()
          .child(div().child(m.value).font_semibold())
          .when(!!m.hint, el => el.child(div().text_size(10).child(m.hint).text_color(t.muted)))));
    }
    box.child(line);
  }
  return box;
}

function ring(percent, size, t) {
  const box = div().relative().flex_none().size(size);
  const c = size / 2, stroke = size > 24 ? 5 : 2, radius = c - stroke / 2;
  for (const [value, color] of [[100,t.border],[percent,percent >= 80 ? t.amber : "#66a8f3"]]) {
    if (!(value > 0)) continue;
    const angle = 2 * Math.PI * Math.min(value,99.99) / 100;
    const path = PathBuilder.stroke(stroke).move_to(c,c-radius)
      .arc_to(radius,radius,0,value>50,true,c+radius*Math.sin(angle),c-radius*Math.cos(angle)).build();
    box.child(globalThis.window.paint_path(path,color).absolute().inset_0());
  }
  if (size > 24) box.child(h_flex().absolute().inset_0().items_center().justify_center()
    .child(label(Math.round(percent)+"%").font_semibold().text_size(12)));
  return box;
}

function drawer(cards, width, t) {
  const body = v_flex().flex_none().gap(8).rounded(8).bg(t.raised).p(10).text_size(12);
  const cols = Math.max(1,Math.floor((width-48)/268));
  for (let i=0; i<cards.length; i+=cols) {
    const row = h_flex().items_start().gap(10);
    for (const card of cards.slice(i,i+cols)) {
      const cell = v_flex().flex_1().min_w(0).gap(6).p(9).bg(t.surface).rounded(6)
        .child(h_flex().items_center().gap(7).child(label(card.title).font_semibold())
          .child(label(card.hint || "").flex_1().text_right().text_color(t.muted).tooltip(card.hint || "")));
      if (card.cores?.length) cell.child(h_flex().flex_wrap().gap(4).children(card.cores.map((v,k) =>
        ring(v,16,t).tooltip("Core "+k+" · "+Math.round(v)+"%"))));
      if (card.rings?.length) cell.child(h_flex().flex_wrap().justify_around().gap(5).children(card.rings.map(r =>
        v_flex().gap(3).items_center().child(ring(r.used,56,t)).child(label(r.name).text_size(11))
          .child(label(r.hint || "").text_size(10).text_color(t.muted)))));
      for (const line of card.lines || []) cell.child(div().child(line));
      row.child(cell);
    }
    body.child(row);
  }
  return body;
}

function lane(panel, machine, jobs, compact, width, t) {
  const block = v_flex().id("lane-"+machine.title).gap(6).flex_none().py(10).border_b(1).border_color(t.border);
  const h = machine.host;
  const title = machine.title + (h?.coordinator ? " (coordinator)" : "");
  const header = h_flex().flex_wrap().items_center().gap(6)
    .child(div().size(8).rounded(4).bg(machine.highlight ? t.green : h?.readiness?.length ? t.amber : t.muted))
    .child(label(title).font_semibold().text_size(15))
    .when(!compact && !!h?.os, el => el.child(label(h.os).text_color(t.muted).text_size(12)))
    .when(!h?.online, el => el.child(label("offline").rounded(4).px(6).bg(t.raised).text_color(t.amber).text_size(11)));
  if (!machine.highlight && machine.badge !== "offline") {
    const since = machine.at ? " since " + new Date(machine.at).toTimeString().slice(0,5) : "";
    header.child(label(machine.badge + since).rounded(4).px(6).bg(t.raised).text_color(t.muted).text_size(11));
  }
  if (compact && h?.online) header.child(label(jobs.length ? jobs.length + (jobs.length === 1 ? " job" : " jobs") : "Idle").text_color(t.muted));
  if (h?.can_wake && !panel.demo) header.child(button("wake-"+machine.title, "Wake", cx =>
    panel.machineAction(machine, "Wake", ["wake", machine.title], cx), t));
  for (const [active, name, key] of [[h?.auto_sleep,"Auto-sleep","auto-sleep"],[h?.interactive,"Interactive","interactive"]]) {
    if (key === "auto-sleep" ? h?.coordinator : !h?.online && !h?.can_wake) continue;
    header.child(button(key+"-"+machine.title, name, cx => {
      if (key === "auto-sleep" && h?.sleep_block) {
        panel.openMenu(machine);
        cx.notify();
        return;
      }
      panel.machineAction(machine, "Turn " + name + (active ? " off" : " on"), ["machine","set",machine.title,"--"+key,active ? "off":"on"],cx);
    },t)
      .border_1().border_color(t.border).bg(active ? t.border : t.surface).h(21).px(5).text_size(11));
  }
  if (h && h.online) header.child(button("settings-"+machine.title, "•••", cx => {
    panel.openMenu(machine); cx.notify();
  }, t).h(21).bg(t.raised));
  const single = compact && width > 640 && h?.online;
  const bars = single ? h_flex().flex_1().gap(14) : v_flex().gap(6);
  if (h?.online || jobs.length) {
    if (machine.cores) bars.child(allocation("cpu",machine.cores,jobs,h || {},width,compact,t).flex_grow(1));
    if (machine.total_mb) bars.child(allocation("memory",machine.total_mb,jobs,h || {},width,compact,t).flex_grow(1));
  }
  if (single) block.child(h_flex().items_center().gap(12).child(header.w("42%")).child(bars));
  else block.child(header);
  if (panel.menu === machine.title && machine.host) block.child(panel.settings(machine, t));
  for (const item of machine.host?.readiness || []) block.child(div().text_color(t.amber).text_size(12).child(item));
  if (!compact) {
    if (machine.stats?.length) {
      block.child(strip(machine.stats, width, t).tooltip(panel.drawers.has(machine.title) ? "Hide stats" : "Show stats").id("stats-"+machine.title).cursor_pointer().on_click((_,cx) => {
        if (panel.drawers.has(machine.title)) panel.drawers.delete(machine.title);
        else panel.drawers.add(machine.title);
        cx.notify();
      }));
      if (panel.drawers.has(machine.title)) block.child(drawer(machine.host?.metrics || [],width,t));
    }
    else if (machine.detail) block.child(label(machine.detail).text_color(t.muted));
  }
  if (!single && (h?.online || jobs.length)) block.child(bars);
  for (const j of jobs) block.child(panel.job(j,t));
  for (const text of h?.pressure || []) block.child(div().text_color(t.amber).child(text));
  return block;
}

export default class Takt extends View {
  init(_props, cx) {
    const props = currentProps();
    this.view = views.includes(props?.view) ? props.view : views[0];
    this.demo = props?.demo === true;
    this.docked = props?.docked ?? !props?.view;
    this.width = 354;
    this.token = 0;
    this.due = 0;
    if (checking()) return;
    // Herdr gives mod splits their folder name and has no mod icon slot.
    // Only label unnamed Takt splits, never the focused terminal or a custom title.
    cx.timer.after(200, () => {
      for (const p of panes()) {
        if (p.mod === "takt" && !p.name && p.pane) run("pane.rename", { pane: p.pane, name: "⁄⁄⁄⁄  Takt" });
      }
    });
    cx.timer.every(3000, cx => {
      if (window()?.visible && Date.now() >= this.due && !this.busy && !this.pending) {
        this.fetchData(cx);
      }
    });
  }

  reset(host, view) {
    this.code = this.menu = this.search = null;
    this.invalidCode = false;
    this.adjustments = new Map();
    this.logTouched = this.logOpen = this.hideIntro = false;
    this.filter = "failed";
    this.drawers = new Set();
    this.expanded = new Set();
    this.host = host;
    this.view = view;
    this.pending = this.data = this.problem = this.notice = null;
    this.busy = false;
    this.due = 0;
    this.token++;
  }

  fetchData(cx, action = null) {
    if (checking() || this.busy || this.pending || this.host === undefined || target() !== this.host) return;
    if (action && (this.demo || action.host !== this.host || action.token !== this.token)) return;
    this.busy = true;
    this.problem = this.notice = null;
    const token = ++this.token, view = this.view, host = this.host;
    const opts = { on: host, timeout: 30000 };
    cx.spawn(async cx => {
      try {
        if (action) {
          const result = await exec("takt", action.args, opts);
          if (result.code !== 0) throw new Error();
          if (this.token !== token || target() !== host) return;
          if (action.args[0] === "gc") {
            const report = JSON.parse(result.stdout);
            if (report.dry_run !== !!action.preview || !Array.isArray(report.folders)) throw new Error();
            const count = report.folders.filter(f => f.removed === true).length;
            if (action.preview && count) {
              this.pending = {
                host, token, expires: Date.now() + 30000, args: ["gc", "--json"],
                title: "Clean up expired scratch?",
                impact: count + " eligible now. Takt rechecks all folders before cleanup and leaves running sessions alone."
              };
              this.watchConfirmation(this.pending, cx);
            } else {
              this.notice = action.preview ? "No expired scratch" : "Folders removed: " + count;
            }
            return;
          }
        }
        const args = this.demo ? ["panel", "--demo", "--json", view] : ["panel", "--json", view];
        const result = await exec("takt", args, opts);
        if (result.code !== 0) throw new Error();
        const data = JSON.parse(result.stdout);
        if (data.view !== view || !Array.isArray(data.rows)) throw new Error();
        if (this.token === token) {
          this.data = data;
          if (!this.logTouched && view === "fleet") {
            const recent = (data.log || []).filter(r => r.kind === "recent").length;
            if (recent > 0 && recent < 20) {
              this.filter = "all";
              this.toggleLog();
            }
          }
          if (!data.pending_pairs) this.code = null;
        }
      } catch {
        if (this.token !== token) return;
        this.data = null;
        this.problem = action?.args[0] === "gc" ? "Check takt gc --dry-run on this host."
          : action && view === "fleet" ? "Check takt status on this host before trying again."
          : action ? "Check takt accounts on this host before trying again."
          : "Can’t load " + view + ". Check the connection and run takt panel --json " + view + " on this host.";
      } finally {
        if (this.token === token) {
          this.busy = false;
          this.due = Date.now() + (view === "accounts" ? 60000 : 10000);
          cx.notify();
        }
      }
    });
  }

  reviewScratch(cx) {
    if (this.view !== "accounts" || !this.data || this.data.demo || this.demo) return;
    this.fetchData(cx, { host: this.host, token: this.token, args: ["gc", "--dry-run", "--json"], preview: true });
  }

  ask(r, auto, cx) {
    if (this.busy || this.demo || this.data?.demo || this.view !== "accounts" ||
        target() !== this.host || !this.data?.rows.includes(r) || !providers.includes(r.provider)) return;
    if (auto ? typeof r.auto !== "boolean" : !r.switch || !/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$/.test(r.account)) return;
    const mode = r.auto ? "off" : "on";
    this.pending = {
      token: this.token, host: this.host, impact: r.impact, expires: Date.now() + 30000,
      title: auto ? "Turn " + r.title + " auto switch " + mode + "?"
        : "Switch " + r.title + " to " + (r.subtitle || r.account) + "?",
      args: auto ? ["accounts", "auto", r.provider, mode] : ["accounts", "use", r.provider, r.account]
    };
    this.watchConfirmation(this.pending, cx);
    cx.notify();
  }

  // A split in another space stops rendering. Check the target during
  // confirmation only, so returning to that split cannot revive a prompt.
  watchConfirmation(action, cx) {
    cx.timer.after(200, cx => {
      if (this.pending !== action) return;
      if (target() !== action.host || Date.now() >= action.expires) {
        this.pending = null;
        this.due = 0;
        cx.notify();
      } else {
        this.watchConfirmation(action, cx);
      }
    });
  }

  confirmation(t) {
    const action = this.pending;
    return v_flex().flex_none().p(12).gap(6).rounded(10).bg(t.raised)
      .child(div().font_semibold().child(action.title))
      .child(div().text_size(12).text_color(t.muted).child(hostName(action.host)))
      .when(!!action.impact, el => el.child(div().text_size(12).child(action.impact)))
      .child(h_flex().justify_end().gap(6)
        .child(button("cancel", "Cancel", cx => { this.pending = null; cx.notify(); }, t))
        .child(button("confirm", "Confirm", cx => {
          if (this.pending !== action) return;
          this.pending = null;
          if (Date.now() < action.expires) this.fetchData(cx, action);
          cx.notify();
        }, t).text_color(t.accent).bg(t.background)));
  }

  machineAction(m, title, args, cx) {
    if (this.demo || this.data?.demo || this.busy || this.pending || this.view !== "fleet" ||
        target() !== this.host || !this.data?.rows.includes(m) || m.kind !== "machine" ||
        !/^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/.test(m.title)) return;
    this.confirmFleet(title + " on " + m.title + "?", args, cx);
  }

  eventAction(r, action, cx) {
    if (!this.data?.panel_actions || !this.data.log?.includes(r) || r.kind !== "event" ||
        !/^[1-9][0-9]*$/.test(r.id) || !(action === "dismiss" || (action === "retry" && r.retryable))) return;
    this.confirmFleet((action === "retry" ? "Retry " : "Dismiss ") + r.title + "?", ["panel",action,r.id], cx);
  }

  confirmFleet(title, args, cx) {
    if (this.demo || !this.data || this.data.demo || this.busy || this.pending || this.view !== "fleet" ||
        target() !== this.host) return;
    this.pending = {
      host: this.host, token: this.token, expires: Date.now() + 30000,
      title, impact: "takt " + args.join(" "), args
    };
    this.watchConfirmation(this.pending, cx);
    cx.notify();
  }

  openMenu(m) {
    this.menu = this.menu === m.title ? null : m.title;
    this.adjustments.clear();
    if (!this.menu) return;
    const h = m.host;
    for (const [key, value] of [["interactive-cores",h.keep_cores],["interactive-mem",h.keep_mem],["auto-sleep-after",Math.round(h.sleep_after/60)]]) {
      this.adjustments.set(key, InputState.new({placeholder:String(value)}));
    }
  }

  settings(m, t) {
    const h = m.host;
    const box = v_flex().flex_none().gap(6).p(10).bg(t.raised).rounded(8).text_size(12);
    const toggle = (name, key, on, reason) => {
      const mode = on ? "off" : "on";
      const title = "Turn " + name + " " + mode;
      box.child(h_flex().items_center().gap(6)
        .child(label(name).flex_1())
        .child(reason ? label("Unavailable").text_color(t.muted) :
          button(key, on ? "On" : "Off", cx => this.machineAction(m, title,
            ["machine", "set", m.title, "--" + key, mode], cx), t).bg(t.background).text_color(on ? t.green : t.muted)));
      if (reason) box.child(div().text_color(t.muted).child(reason));
    };
    const adjust = (key, name, suffix) => {
      const input = this.adjustments.get(key);
      box.child(h_flex().items_center().gap(4)
        .child(label(name).flex_1())
        .child(Input.new(input).w(58).h(25).px(4).rounded(4).bg(t.background))
        .child(button(key+"-apply", "Set", cx => {
          const raw = input.value().trim();
          if (!/^[0-9]{1,7}$/.test(raw)) return;
          const amount = raw + suffix;
          this.machineAction(m, "Set " + name + " to " + raw, ["machine","set",m.title,"--"+key,amount],cx);
        }, t))
        .child(button(key+"-reset", "Reset", cx => this.machineAction(m, "Reset " + name,
          ["machine","set",m.title,"--"+key,"default"],cx),t)));
    };
    toggle("Take jobs", "jobs", !h.paused);
    toggle("Interactive", "interactive", h.interactive);
    adjust("interactive-cores","Keep cores", "");
    adjust("interactive-mem","Keep MB", "M");
    if (!h.coordinator) {
      toggle("Submit jobs", "submit", h.submit);
      toggle("Auto-sleep", "auto-sleep", h.auto_sleep, h.sleep_block);
      if (!h.sleep_block) adjust("auto-sleep-after","Idle minutes","m");
    }
    for (const c of h.runs || []) {
      const key = {windows_vms:"windows", macos_vms:"macos", linux_vm:"linux-vm"}[c.key];
      if (typeof key === "string") toggle(c.label, key, c.on, c.why_not);
    }
    const actions = h_flex().gap(6);
    if (h.online) actions.child(button("check", "Check again", cx =>
      this.machineAction(m, "Check readiness", ["machine", "check", m.title], cx), t).bg(t.background));
    if (h.online && !h.coordinator && !h.sleep_block) actions.child(button("sleep", "Sleep", cx =>
      this.machineAction(m, "Request sleep", ["sleep", m.title], cx), t).bg(t.background));
    if (this.data.panel_actions) {
      const group = this.data.rows.filter(r => r.kind === "machine" && r.group === m.group);
      const idx = group.indexOf(m);
      if (idx > 0) actions.child(button("up", "↑", cx => this.machineAction(m, "Move up", ["panel","up",m.title],cx), t).tooltip("Move up"));
      if (idx >= 0 && idx < group.length - 1) actions.child(button("down", "↓", cx => this.machineAction(m, "Move down", ["panel","down",m.title],cx), t).tooltip("Move down"));
    }
    return box.child(actions.flex_wrap());
  }

  job(j, t) {
    const key = j.kind + "-" + j.id;
    const card = jobCard(j, this.width, this.compact, t);
    if (!j.id || !j.facts?.length) return card;
    return v_flex().id(key).flex_none().cursor_pointer()
      .on_click((_, cx) => {
        if (this.expanded.has(key)) this.expanded.delete(key);
        else this.expanded.add(key);
        cx.notify();
      }).child(card)
      .when(this.expanded.has(key), el => el.child(v_flex().p(10).gap(4).text_size(12).bg(t.raised)
        .children(j.facts.filter(Boolean).map(f => div().child(f)))));
  }

  toggleLog() {
    this.logTouched = true;
    this.logOpen = !this.logOpen;
    if (this.logOpen && !this.search) {
      this.search = InputState.new({placeholder:"Filter by job, project, machine, agent…"});
      this.search.on("change", (_, cx) => cx.notify());
    }
  }

  filteredLog() {
    const q = this.search?.value().trim().toLowerCase() || "";
    return (this.data.log || []).filter(r =>
      (this.filter === "all" || this.filter === r.badge || (this.filter === "failed" && r.badge === "lost")) &&
      [r.title,r.detail,r.badge,r.machine].join(" ").toLowerCase().includes(q)).sort((a,b) => b.at-a.at);
  }

  eventLog(t) {
    const matches = this.filteredLog();
    const box = v_flex().flex_none().gap(6).mt(12).p(10).border_1().border_color(t.border).rounded(8);
    const jobs = (this.data.log || []).filter(r => r.kind === "recent").length;
    box.child(h_flex().id("log").items_center().gap(6).cursor_pointer().on_click((_,cx) => {
      this.toggleLog();
      cx.notify();
    }).child(label((this.logOpen ? "▾ " : "▸ ") + "Event log").font_semibold())
      .child(label(matches.length + " " + (this.filter === "all" ? "recent" : this.filter) + " of the last " + jobs + (jobs === 1 ? " job" : " jobs")).flex_1().text_right().text_size(11).text_color(t.muted)));
    if (!this.logOpen) return box;
    const wide = this.width > 640;
    const filters = wide ? h_flex().justify_between().items_center() : v_flex();
    const search = Input.new(this.search).h(30).flex_none().px(8).rounded(6)
      .border_1().border_color(t.border).bg(t.surface).text_color(t.foreground);
    if (wide) search.w(250);
    filters.gap(6).child(search).child(h_flex().flex_wrap().gap(4)
      .children(["All","Done","Failed","Cancelled"].map(name =>
        button("filter-"+name, name, cx => { this.filter = name.toLowerCase(); cx.notify(); }, t)
          .border_1().border_color(t.border).text_size(11)
          .when(this.filter === name.toLowerCase(), el => el.bg(t.raised).text_color(t.amber)))));
    box.child(filters);
    if (!matches.length) box.child(label("No matching jobs").text_color(t.muted));
    for (const j of matches) {
      const time = new Date(j.at).toTimeString().slice(0,8);
      if (j.kind === "event") {
        const card = v_flex().gap(3).py(6).child(label(j.title + " · " + time).text_color(t.amber)).child(div().child(j.detail));
        if (this.data.panel_actions && !this.demo) card.child(h_flex().gap(6)
          .when(!!j.retryable, el => el.child(button("retry-"+j.id,"Retry now",cx => this.eventAction(j,"retry",cx),t)))
          .child(button("dismiss-"+j.id,"Dismiss",cx => this.eventAction(j,"dismiss",cx),t)));
        box.child(card);
      }
      else box.child(this.job(j,t));
    }
    return box;
  }

  controls(t) {
    return h_flex().flex_none().items_center().gap(6).pl(4)
      .child(button("compact", this.compact ? "Full" : "Compact", cx => {
        this.compact = !this.compact; cx.notify();
      }, t).bg(t.raised))
      .child(div().size(7).rounded(4).bg(this.demo ? t.amber : t.green))
      .child(label(this.demo ? "Demo" : "live").text_size(12).text_color(t.muted));
  }

  fleet(content, t) {
    const rows = this.data.rows;
    const hosts = rows.filter(r => r.kind === "machine");
    const running = rows.filter(r => r.kind === "job");
    const queue = rows.filter(r => r.kind === "queue");
    const summary = running.length + " running · " + queue.length + " queued";
    const counts = h_flex().flex_none().items_center().flex_wrap().justify_between().gap(4).text_size(12)
      .child(label(summary).font_semibold())
      .child(label(this.data.wait || "").text_color(t.muted));
    if (this.width < 330) content.child(this.controls(t).pb(6));
    content.child(counts);
    if (this.data.draining) content.child(div().text_color(t.amber).child("Draining · no new jobs start"));
    if (this.data.pending_pairs) {
      const pairs = v_flex().flex_none().gap(5).p(10).mt(8).rounded(8).bg(t.raised)
        .child(label(this.data.pending_pairs + " waiting to join").text_color(t.amber));
      if (!this.data.admin) pairs.child(div().child("Review on the coordinator."));
      else if (!this.code) pairs.child(button("review-pair","Review request",cx => {
        this.code = InputState.new({placeholder:"Code on the joining machine"});
        cx.notify();
      },t));
      else {
        const decide = (action, cx) => {
          const code = this.code.value().trim().toUpperCase();
          if (!/^[A-Z2-9]{3}-?[A-Z2-9]{3}$/.test(code)) { this.invalidCode = true; cx.notify(); return; }
          this.invalidCode = false;
          this.code = null;
          this.confirmFleet(action === "approve" ? "Allow the machine with this code to join?" : "Deny this request?",[action,code],cx);
        };
        pairs.child(div().text_size(12).child("Enter the code from the machine you want to join."))
          .child(Input.new(this.code).h(32).px(6).rounded(5).bg(t.background))
          .when(!!this.invalidCode, el => el.child(div().child("Use the six characters shown by the installer.")))
          .child(h_flex().gap(6).child(button("deny","Deny",cx => decide("deny",cx),t))
            .child(button("approve","Approve",cx => decide("approve",cx),t)));
      }
      content.child(pairs);
    }
    const needs = hosts.filter(m => m.host?.readiness?.length);
    if (needs.length) content.child(v_flex().flex_none().p(10).gap(4).mt(8).rounded(8).bg(t.raised)
      .child(label("Needs you").text_color(t.amber).font_semibold())
      .children(needs.map(m => div().text_size(12).child(m.title + " · " + m.host.readiness[0]))));
    if (this.data.git_fix) content.child(div().text_color(t.amber).child(this.data.git_fix));
    if (!this.hideIntro && (hosts.length === 1 || !(queue.length || running.length || this.data.log?.length)) && hosts.length) {
      content.child(v_flex().flex_none().gap(5).p(10).mt(8).rounded(8).bg(t.raised)
        .child(h_flex().items_center().child(label("Your fleet is running on " + (hosts.find(m => m.host?.coordinator) || hosts[0]).title).flex_1())
          .child(button("hide", "Hide", cx => {this.hideIntro=true;cx.notify();}, t)))
        .child(div().child("1  Run a first job: takt run -- echo hello"))
        .child(div().child("2  Add a machine: takt join <host>"))
        .child(div().child(this.data.taught ? "3  Start a new agent session." : "3  Teach your agents Takt: takt skill install")));
    }
    const wide = this.width > 980 && (!this.compact || queue.length > 0);
    const queueWidth = this.compact ? 400 : 320;
    const lanes = v_flex().min_w(0);
    for (const m of hosts) lanes.child(lane(this, m, running.filter(j => j.machine === m.title), this.compact, wide ? this.width - queueWidth - 28 : this.width, t));
    for (const j of running) if (!hosts.some(m => m.title === j.machine)) lanes.child(this.job(j,t));
    const waiting = v_flex().gap(6).py(10)
      .child(h_flex().text_color(t.muted).text_size(12)
        .child(label("QUEUE").flex_1().font_semibold()).child(label(String(queue.length))));
    if (!queue.length) waiting.child(label("Queue empty").text_color(t.muted));
    for (const j of queue) waiting.child(this.job(j,t));
    if (wide) content.child(h_flex().flex_none().gap(28).items_start()
      .child(lanes.flex_1()).child(waiting.w(queueWidth).pl(14).border_l(1).border_color(t.border)));
    else if (!this.compact || queue.length) content.child(lanes.flex_none()).child(waiting.flex_none());
    else content.child(lanes.flex_none());
    content.child(this.eventLog(t));
  }

  row(r, i, slim, t) {
    const provider = providers.includes(r.provider);
    const tint = provider ? t.tint(r.provider) : t.accent;
    const icon = r.provider === "agy" ? "antigravity" : r.provider;
    const editable = !this.demo && !this.data.demo && !this.busy && !this.pending;
    const item = v_flex().flex_none().gap(5).py(13).border_b(1).border_color(t.border);
    const top = h_flex().items_center().gap(8);
    if (icon === "codex") top.child(image("icons/codex.svg").size(21));
    else if (provider) top.child(svg("icons/" + icon + ".svg").size(21).text_color(tint));
    top.child(v_flex().min_w(0).flex_1()
      .child(label(r.title).text_size(13.5).font_semibold())
      .when(!!r.subtitle, e => e.child(label(r.subtitle).text_size(12).text_color(t.muted))));
    if (r.badge) top.child(label(r.badge).text_size(11.5).font_medium().text_color(r.highlight ? t.green : t.muted));
    if (editable && r.switch) top.child(button("switch-" + i, "Switch", cx => this.ask(r, false, cx), t).bg(t.raised));
    item.child(top);
    for (const m of r.meters ?? []) item.child(meter(m, tint, slim, t));
    if (r.detail) item.child(label(r.detail).tooltip(r.hint || r.detail).text_size(12).text_color(t.muted));
    if (r.warning) item.child(div().text_size(12).text_color(t.amber).child(r.warning));
    if (editable && typeof r.auto === "boolean") {
      item.child(h_flex().justify_end().child(button("auto-" + i, "Auto switch " + (r.auto ? "on" : "off"),
        cx => this.ask(r, true, cx), t).text_color(r.auto ? t.green : t.muted)));
    }
    return item;
  }

  render(cx) {
    const host = target();
    if (this.host !== host) {
      this.reset(host, this.view);
      this.fetchData(cx);
    }
    const t = palette(), slim = this.width < 300;
    const wideFleet = this.width > 980 && this.view === "fleet";
    const content = v_flex().id("list-" + this.view).absolute().inset_0().overflow_y_scroll().px(slim ? 10 : wideFleet ? 28 : 16);
    if (this.pending) content.child(this.confirmation(t));
    const message = this.problem ?? this.data?.empty ?? (host === undefined ? "Choose a Herdr space to see Takt." : null);
    if (!this.pending && message) content.child(div().py(18).text_color(this.problem ? t.amber : t.muted).child(message));
    if (!this.pending && this.data?.rows?.length) {
      if (this.view === "fleet" && this.data.rows[0].kind) this.fleet(content, t);
      else this.data.rows.forEach((r, i) => content.child(this.row(r, i, slim, t)));
    }
    return v_flex().id("takt").size_full().min_h(0).overflow_hidden().bg(t.surface)
      .text_color(t.foreground).text_size(13)
      .on_size_change((s, cx) => { this.width = s.width; cx.notify(); })
      .child(h_flex().flex_none().pt(wideFleet ? 16 : 8).px(slim ? 8 : wideFleet ? 26 : 14).gap(2).items_center()
        .when(this.docked, el => el.child(div().mr(6).tooltip("Takt").child(image("mods/takt/mark-" + (t.dark ? "dark" : "light") + ".svg").size(24))))
        .children(views.map(view =>
        button(view, view[0].toUpperCase() + view.slice(1), cx => {
          if (view === this.view) return;
          this.reset(target(), view);
          this.fetchData(cx);
          cx.notify();
        }, t).flex_1().h(30).when(this.view === view, e => e.bg(t.raised).font_semibold())
          .when(this.view !== view, e => e.text_color(t.muted))))
        .when(this.width >= 330 && this.view === "fleet" && !!this.data && !this.pending,
          el => el.child(this.controls(t)))
        .when(this.view === "fleet", el => el.pb(wideFleet ? 16 : 8).border_b(1).border_color(t.border)))
      .child(div().flex_1().min_h(0).relative().mt(9).child(content))
      .when(this.view === "accounts", root => root.child(h_flex().flex_none().px(15).h(37).items_center().gap(6).border_t(1).border_color(t.border).text_size(12)
        .child(label(this.notice || this.data?.summary || (this.busy ? "Loading…" : "")).flex_1().text_color(t.muted))
        .when(this.view === "accounts" && !!this.data && !this.demo && !this.data.demo && !this.pending && !this.busy,
          el => el.child(button("scratch", "Clean scratch", cx => this.reviewScratch(cx), t).tooltip("Review expired folders before cleanup")))
        .when(this.demo || !!this.data?.demo, el => el.child(div().text_color(t.amber).child("Demo")))));
  }
}
