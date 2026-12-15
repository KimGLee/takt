// The selected space is the only machine selector. Never retry a remote
// command on the client or move a pending confirmation to a different host.
import { View, div, svg, image } from "gpui-kit";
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

// Use the current Herdr palette on every render, including custom themes.
function dashboardTheme(t) {
  return { ...t, green: t.done, amber: t.blocked, track: t.border,
    priorities: [t.ansi1, t.accent, t.ansi6, t.muted] };
}

// Priority fills can be either light or dark in the same theme.
function badgeInk(fill, t) {
  const luminance = color => {
    const channels = color.slice(1,7).match(/../g).map(pair => parseInt(pair,16) / 255)
      .map(c => c <= .04045 ? c / 12.92 : ((c + .055) / 1.055) ** 2.4);
    return .2126 * channels[0] + .7152 * channels[1] + .0722 * channels[2] + .05;
  };
  const bg = luminance(fill);
  const contrast = color => Math.max(bg / luminance(color), luminance(color) / bg);
  return [t.foreground,t.surface,t.accent_foreground,t.background].reduce(
    (best,color) => contrast(color) > contrast(best) ? color : best);
}
const priorityColor = (p, t) => t.priorities[Number(p?.slice(1))] || t.muted;
const memory = n => n >= 1024 ? (n/1024).toFixed(n%1024 ? 1 : 0) + "G" : n + "M";

// Follow dashboard.html .jrow. The pane width takes the place of the viewport.
function jobCard(j, width, t) {
  const color = priorityColor(j.priority, t);
  const main = h_flex().flex_grow(1).flex_basis(width <= 640 ? "100%" : 280).min_w(0).items_baseline().gap(8)
    .child(div().flex_none().rounded(3).px(4).bg(color).text_color(badgeInk(color, t)).text_size(11).font_semibold().child(j.priority))
    .child(label(j.title).font_semibold())
    .when(!!j.who, el => el.child(label(j.who).text_size(12).text_color(t.muted)));
  const meta = h_flex().max_w("100%").min_w(0).items_baseline().gap(12).text_size(11).text_color(t.muted)
    .child(label(j.kind === "recent" ? j.machine || "" : j.detail ? +(j.cpu || 0).toFixed(1) + (j.cpu === 1 ? " core   " : " cores   ") + memory(j.memory || 0) : "shared"))
    .child(label(j.hint || "").flex_none());
  const card = h_flex().flex_wrap().items_baseline().flex_none().gap_x(14).gap_y(3).px(10).py(7).rounded(7).bg(t.raised)
    .flex_1().min_w(0).border_1().border_color(t.border).tooltip([j.title, j.subtitle, j.detail, j.warning].filter(Boolean).join(" · "))
    .child(main)
    .when(!!j.warning, e => e.child(div().w("100%").text_size(12).text_color(t.amber).child(j.warning)))
    .child(meta);
  return h_flex().flex_none().rounded(7).overflow_hidden().bg(color).pl(4).child(card);
}

function allocation(name, key, total, jobs, t) {
  const track = h_flex().flex_1().h(10).rounded(4).overflow_hidden().bg(t.track);
  let sum = 0;
  for (const j of jobs) {
    const value = Math.max(0, j[key] || 0);
    const share = Math.min(value, Math.max(0, total - sum));
    sum += value;
    if (share > 0) track.child(div().h(9).w(100 * share / total + "%").bg(priorityColor(j.priority, t)));
  }
  const live = jobs.some(j => key === "memory" ? j.measured_mem : j.measured_cpu);
  const format = key === "memory" ? memory : n => String(+n.toFixed(1));
  const caption = format(sum) + " / " + format(total) + (key === "memory" ? "" : " cores") + (live ? " used" : " reserved");
  return h_flex().items_center().gap(7).text_size(11)
    .child(div().w(28).text_color(t.muted).child(name)).child(track)
    .child(label(caption).text_right().text_color(t.muted).tooltip(caption));

}

function strip(stats, width, t) {
  const box = v_flex().flex_none().p(7).gap(8).rounded(7).border_1().border_color(t.border);
  const columns = Math.max(1, Math.floor((width - 48) / 132));
  for (let i = 0; i < stats.length; i += columns) {
    const line = h_flex().gap(6).items_center();
    for (const m of stats.slice(i, i + columns)) {
      const samples = m.samples || [];
      const scale = ["DSK", "NET"].includes(m.name) ? Math.max(1, ...samples.map(([a,b]) => a+b)) : 100;
      const chart = h_flex().items_end().gap(1).flex_none().h(24);
      for (const [a,b] of samples) {
        const height = n => Math.max(0, Math.min(24, Math.round(24*n/scale)));
        chart.child(v_flex().w(1).flex_none()
          .child(div().h(Math.min(height(b), 24-height(a))).bg(t.ansi3))
          .child(div().h(height(a)).bg(t.accent)));
      }
      line.child(h_flex().flex_1().min_w(0).gap(6).items_center().text_size(11)
        .child(div().text_color(t.muted).child(m.name))
        .when(samples.length > 0, el => el.child(chart))
        .child(v_flex().min_w(0).flex_1()
          .child(label(m.value).font_semibold())
          .when(!!m.hint, el => el.child(label(m.hint).tooltip(m.hint).text_color(t.muted)))));
    }
    box.child(line);
  }
  return box;
}

function lane(panel, machine, jobs, compact, width, t) {
  const block = v_flex().id("lane-"+machine.title).gap(6).flex_none().py(10).border_b(1).border_color(t.border);
  const h = machine.host;
  const title = machine.title + (h?.coordinator ? " (coordinator)" : "");
  const header = h_flex().flex_wrap().items_center().gap(6)
    .child(div().size(8).rounded(4).bg(machine.highlight ? t.green : h?.readiness?.length ? t.amber : t.muted))
    .child(label(title).font_semibold().text_size(15))
    .when(!compact && !!h?.os, el => el.child(label(h.os).text_color(t.muted).text_size(12)))
    .when(!machine.highlight, el => el.child(label(machine.badge).text_color(t.muted).text_size(12)));
  if (compact && h?.online) header.child(label(jobs.length ? jobs.length + (jobs.length === 1 ? " job" : " jobs") : "Idle").text_color(t.muted));
  if (h?.can_wake && !panel.demo) header.child(button("wake-"+machine.title, "Wake", cx =>
    panel.machineAction(machine, "Wake", ["wake", machine.title], cx), t));
  for (const [active, name, key] of [[h?.auto_sleep,"Auto-sleep","auto-sleep"],[h?.interactive,"Interactive","interactive"]]) {
    if (active) header.child(button(key+"-"+machine.title, name, cx =>
      panel.machineAction(machine, "Turn " + name + " off", ["machine","set",machine.title,"--"+key,"off"],cx),t).bg(t.track).h(21).text_size(11));
  }
  if (h && !panel.demo) header.child(button("settings-"+machine.title, "•••", cx => {
    panel.openMenu(machine); cx.notify();
  }, t).h(21).bg(t.raised));
  block.child(header);
  if (panel.menu === machine.title && machine.host) block.child(panel.settings(machine, t));
  for (const item of machine.host?.readiness || []) block.child(div().text_color(t.amber).text_size(12).child(item));
  if (!compact) {

    if (machine.stats?.length) {
      block.child(strip(machine.stats, width, t).child(label(panel.drawers.has(machine.title) ? "Hide stats" : "Stats").text_right().text_size(11).text_color(t.muted)).id("stats-"+machine.title).cursor_pointer().on_click((_,cx) => {
        if (panel.drawers.has(machine.title)) panel.drawers.delete(machine.title);
        else panel.drawers.add(machine.title);
        cx.notify();
      }));
      if (panel.drawers.has(machine.title)) block.child(v_flex().gap(5).p(10).bg(t.raised).rounded(8).text_size(12)
        .children((machine.host?.metrics || []).map(text => div().child(text))));
    }
    else if (machine.detail) block.child(label(machine.detail).text_color(t.muted));
  }
  if (h?.online || jobs.length) {
    if (machine.cores) block.child(allocation("CPU", "cpu", machine.cores, jobs, t));
    if (machine.total_mb) block.child(allocation("MEM", "memory", h?.budget || machine.total_mb, jobs, t));
  }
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
    this.logOpen = this.hideIntro = false;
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
    const card = jobCard(j, this.width, t);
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
      this.logOpen = !this.logOpen;
      if (this.logOpen && !this.search) {
        this.search = InputState.new({placeholder:"Filter by job, project, machine, agent…"});
        this.search.on("change", (_, cx) => cx.notify());
      }
      cx.notify();
    }).child(label((this.logOpen ? "▾ " : "▸ ") + "Event log").font_semibold())
      .child(label(matches.length + " " + this.filter + " · " + jobs + " recent jobs").flex_1().text_right().text_size(11).text_color(t.muted)));
    if (!this.logOpen) return box;
    box.child(Input.new(this.search).h(32).flex_none().px(8).rounded(6).bg(t.background).text_color(t.foreground))
      .child(h_flex().flex_wrap().gap(4).children(["All","Done","Failed","Cancelled"].map(name =>
        button("filter-"+name, name, cx => { this.filter = name.toLowerCase(); cx.notify(); }, t)
          .when(this.filter === name.toLowerCase(), el => el.bg(t.raised).text_color(t.accent)))));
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
      else box.child(this.job({...j, hint:j.hint + " · " + time},t));
    }
    return box;
  }

  fleet(content, t) {
    const rows = this.data.rows;
    const hosts = rows.filter(r => r.kind === "machine");
    const running = rows.filter(r => r.kind === "job");
    const queue = rows.filter(r => r.kind === "queue");
    const summary = running.length + " running · " + queue.length + " queued";
    const controls = h_flex().flex_none().items_center().gap(8).py(4);
    controls.child(label(summary).flex_1().font_semibold())
      .child(button("compact", this.compact ? "Full" : "Compact", cx => {
        this.compact = !this.compact; cx.notify();
      }, t).bg(t.raised))
      .child(div().size(7).rounded(4).bg(this.demo ? t.amber : t.green))
      .child(label(this.demo ? "Demo" : "live").text_size(12).text_color(t.muted));
    content.child(controls.pb(10).border_b(1).border_color(t.border))
      .child(h_flex().flex_wrap().justify_between().gap(6).pt(10).text_size(12).text_color(t.muted)
        .child(label(this.data.wait || "")));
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
    const queueWidth = this.compact && this.width >= 1024 ? 400 : 320;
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
    const t = this.view === "fleet" ? dashboardTheme(palette()) : palette(), slim = this.width < 300;
    const content = v_flex().id("list-" + this.view).absolute().inset_0().overflow_y_scroll().px(slim ? 10 : 16);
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
      .child(h_flex().flex_none().pt(8).px(slim ? 8 : 14).gap(2).items_center()
        .when(this.docked, el => el.child(div().mr(6).tooltip("Takt").child(image("mods/takt/mark-" + (t.dark ? "dark" : "light") + ".svg").size(24))))
        .children(views.map(view =>
        button(view, view[0].toUpperCase() + view.slice(1), cx => {
          if (view === this.view) return;
          this.reset(target(), view);
          this.fetchData(cx);
          cx.notify();
        }, t).flex_1().h(30).when(this.view === view, e => e.bg(t.raised).font_semibold())
          .when(this.view !== view, e => e.text_color(t.muted)))))
      .child(div().flex_1().min_h(0).relative().mt(9).child(content))
      .when(this.view === "accounts", root => root.child(h_flex().flex_none().px(15).h(37).items_center().gap(6).border_t(1).border_color(t.border).text_size(12)
        .child(label(this.notice || this.data?.summary || (this.busy ? "Loading…" : "")).flex_1().text_color(t.muted))
        .when(this.view === "accounts" && !!this.data && !this.demo && !this.data.demo && !this.pending && !this.busy,
          el => el.child(button("scratch", "Clean scratch", cx => this.reviewScratch(cx), t).tooltip("Review expired folders before cleanup")))
        .when(this.demo || !!this.data?.demo, el => el.child(div().text_color(t.amber).child("Demo")))));
  }
}
