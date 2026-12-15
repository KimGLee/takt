// The selected space is the only machine selector. Never retry a remote
// command on the client or move a pending confirmation to a different host.
import { View, div, svg, image } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { agents, run, checking, exec, props as currentProps, spaces, theme, window } from "herdr";

const views = ["accounts", "agents", "fleet"];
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

const priorityColor = (p, t) => ({ P0: "#ff6938", P1: "#63aafa", P2: "#31c9bd", P3: "#939aa8" })[p] || t.muted;

function jobCard(j, t) {
  const color = priorityColor(j.priority, t);
  return v_flex().flex_none().gap(4).px(9).py(7).rounded(6).bg(t.raised)
    .border_l(4).border_color(color).tooltip([j.title, j.subtitle, j.detail, j.warning].filter(Boolean).join(" · "))
    .child(h_flex().items_center().gap(7)
      .child(div().rounded(3).px(4).bg(color).text_color("#11151c").text_size(11).font_semibold().child(j.priority))
      .child(label(j.title).flex_1().font_semibold())
      .child(label(j.hint || "").text_size(11).text_color(t.muted)))
    .child(label(j.detail || j.subtitle).text_size(11.5).text_color(t.muted))
    .when(!!j.warning, e => e.child(div().text_size(12).text_color(t.amber).child(j.warning)));
}

function allocation(name, key, total, jobs, t) {
  const track = h_flex().flex_1().h(9).rounded(4).overflow_hidden().bg(t.border);
  let sum = 0;
  for (const j of jobs) {
    const value = Math.max(0, j[key] || 0);
    const share = Math.min(value, Math.max(0, total - sum));
    sum += value;
    if (share > 0) track.child(div().h(9).w(100 * share / total + "%").bg(priorityColor(j.priority, t)));
  }
  const format = n => String(+(key === "memory" ? n / 1024 : n).toFixed(1));
  return h_flex().items_center().gap(7).text_size(11)
    .child(div().w(28).text_color(t.muted).child(name)).child(track)
    .child(label(format(sum) + " / " + format(total) + (key === "memory" ? "G" : " cores")).text_right().w(94));
}

function lane(machine, jobs, compact, t) {
  const block = v_flex().gap(6).flex_none().py(10).border_b(1).border_color(t.border);
  block.child(h_flex().items_center().gap(7)
    .child(div().size(8).rounded(4).bg(machine.highlight ? t.green : t.muted))
    .child(label(machine.title).font_semibold().text_size(14).flex_1())
    .child(label(machine.badge).text_color(machine.highlight ? t.green : t.muted).text_size(12)));
  if (!compact) {
    block.child(label([machine.subtitle, machine.hint].filter(Boolean).join(" · ")).text_size(11.5).text_color(t.muted));
    if (machine.meters?.length) {
      const strip = h_flex().p(8).gap(8).rounded(7).border_1().border_color(t.border);
      for (const m of machine.meters) {
        const color = m.used >= 90 ? t.amber : m.name === "CPU" ? "#66a8f3" : "#ff743e";
        strip.child(v_flex().min_w(0).flex_1().gap(5)
          .child(h_flex().gap(5).items_center().text_size(11)
            .child(label(m.name).text_color(t.muted))
            .child(label(Math.round(m.used) + "%").font_semibold())
            .child(label(m.hint || "").flex_1().text_right().text_color(t.muted)))
          .child(div().h(4).rounded(2).bg(t.border).child(div().rounded(2).h(4).w(m.used + "%").bg(color))));
      }
      block.child(strip);
      if (machine.detail) block.child(label(machine.detail).tooltip(machine.detail).text_size(11.5).text_color(t.muted));
    }
    if (jobs.length && machine.cores) block.child(allocation("CPU", "cpu", machine.cores, jobs, t));
    if (jobs.length && machine.total_mb) block.child(allocation("MEM", "memory", machine.total_mb, jobs, t));
  }
  for (const j of jobs) block.child(jobCard(j, t));
  return block;
}

export default class Takt extends View {
  init(_props, cx) {
    const props = currentProps();
    this.view = views.includes(props?.view) ? props.view : views[0];
    this.demo = props?.demo === true;
    this.width = 354;
    this.token = 0;
    this.due = 0;
    if (checking()) return;
    cx.timer.every(3000, cx => {
      if (window()?.visible && Date.now() >= this.due && !this.busy && !this.pending) {
        this.fetchData(cx);
      }
    });
  }

  reset(host, view) {
    this.host = host;
    this.showOld = false;
    this.copied = null;
    this.view = view;
    this.pending = this.data = this.problem = null;
    this.busy = false;
    this.due = 0;
    this.token++;
  }

  fetchData(cx, action = null) {
    if (checking() || this.busy || this.pending || this.host === undefined || target() !== this.host) return;
    if (action && (this.demo || action.host !== this.host || action.token !== this.token)) return;
    this.busy = true;
    this.problem = null;
    const token = ++this.token, view = this.view, host = this.host;
    const opts = { on: host, timeout: 30000 };
    cx.spawn(async cx => {
      try {
        if (action) {
          const result = await exec("takt", action.args, opts);
          if (result.code !== 0) throw new Error();
          if (this.token !== token || target() !== host) return;
        }
        const args = this.demo ? ["panel", "--demo", "--json", view] : ["panel", "--json", view];
        const result = await exec("takt", args, opts);
        if (result.code !== 0) throw new Error();
        const data = JSON.parse(result.stdout);
        if (data.view !== view || !Array.isArray(data.rows)) throw new Error();
        if (this.token === token) this.data = data;
      } catch {
        if (this.token !== token) return;
        this.data = null;
        this.problem = action ? "Check takt accounts on this host before trying again."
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

  fleet(content, t) {
    const rows = this.data.rows;
    const hosts = rows.filter(r => r.kind === "machine");
    const running = rows.filter(r => r.kind === "job");
    const queue = rows.filter(r => r.kind === "queue");
    content.child(h_flex().flex_none().items_center().gap(6).py(4)
      .child(label(this.width >= 540 ? this.data.summary + "     " + this.data.wait : this.data.wait || "").flex_1().text_color(t.muted).text_size(11.5))
      .child(button("compact", this.compact ? "Expand" : "Compact", cx => {
        this.compact = !this.compact; cx.notify();
      }, t).bg(t.raised)));
    const wide = this.width >= 680;
    const lanes = v_flex().min_w(0);
    for (const m of hosts) lanes.child(lane(m, running.filter(j => j.machine === m.title), this.compact, t));
    for (const j of running) if (!hosts.some(m => m.title === j.machine)) lanes.child(jobCard(j, t));
    const waiting = v_flex().gap(6).py(10)
      .child(h_flex().text_color(t.muted).text_size(12)
        .child(label("QUEUE").flex_1().font_semibold()).child(label(String(queue.length))));
    for (const j of queue) waiting.child(jobCard(j, t));
    if (wide) content.child(h_flex().flex_none().gap(16).items_start()
      .child(lanes.flex_1()).child(waiting.w("31%").pl(14).border_l(1).border_color(t.border)));
    else if (queue.length) content.child(waiting.flex_none()).child(lanes.flex_none());
    else content.child(lanes.flex_none());
  }

  conversations() {
    if (this.demo) return [
      { address: "example1", space_name: "journal", tab_name: "Search", app: "Claude Code", status: "blocked" },
      { address: "example2", space_name: "engine", tab_name: "Build", app: "Codex", status: "working" }
    ];
    const local = new Set(spaces().filter(s => s.machine === this.host).map(s => s.id));
    const rank = { blocked: 0, done: 1, working: 2, idle: 3 };
    return agents().filter(a => local.has(a.space)).sort((a,b) => rank[a.status] - rank[b.status] || b.seq - a.seq);
  }

  focusAgent(a) {
    if (this.demo || this.view !== "agents" || target() !== this.host) return;
    if (this.conversations().some(item => item.address === a.address && item.space === a.space))
      run("agent.focus", { terminal: a.address });
  }

  inbox(content, t) {
    const list = this.conversations();
    if (!list.length) return;
    const state = { blocked: "Needs you", done: "Done", working: "Working", idle: "Idle" };
    for (const a of list) {
      const color = a.status === "blocked" ? t.amber : a.status === "done" ? t.green : t.muted;
      const title = [a.space_name, a.pane_name || a.tab_name].filter(Boolean).join(" / ");
      content.child(h_flex().flex_none().items_center().gap(8).py(9).border_b(1).border_color(t.border)
        .child(v_flex().min_w(0).flex_1().gap(2)
          .child(label(title).font_semibold().tooltip(title))
          .child(label(a.program?.name || a.app || "Agent").text_color(t.muted).text_size(12)))
        .child(label(state[a.status] || "Unknown").text_color(color).text_size(12))
        .when(!this.demo, e => e.child(button("focus-" + a.address, "Open", () => this.focusAgent(a), t).bg(t.raised))));
    }
    content.child(div().flex_none().pt(16).text_size(11).font_semibold().text_color(t.muted).child("PROTECTION & SCRATCH"));
  }

  agents(content, slim, t) {
    const rows = this.data.rows;
    const active = rows.filter(r => r.kind !== "retained").sort((a,b) => Number(!!a.highlight) - Number(!!b.highlight));
    const retained = rows.filter(r => r.kind === "retained");
    if (!active.length) content.child(div().py(12).text_color(t.muted).child("No active agents tracked on this host."));
    active.forEach((r, i) => content.child(this.row(r, i, slim, t)));
    if (retained.length) {
      content.child(button("retained", (this.showOld ? "Hide" : "Show") + " retained scratch (" + retained.length + ")", cx => {
        this.showOld = !this.showOld; cx.notify();
      }, t).mt(12).bg(t.raised));
      if (this.showOld) retained.forEach((r, i) => content.child(this.row(r, active.length+i, slim, t)));
    }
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
    if (!this.demo && (r.kind === "retained" || r.kind === "session")) {
      if (r.kind === "session" && !r.highlight) item.child(div().text_size(12).text_color(t.amber)
        .child("No memory cap detected. Start the next session with takt agent."));
      if (r.detail) item.child(h_flex().gap(6).items_center()
        .child(label(r.detail).flex_1().text_size(11.5).text_color(t.muted).tooltip(r.detail))
        .child(button("copy-" + i, this.copied === r.detail ? "Copied" : "Copy path", cx => {
          if (target() !== this.host) return;
          cx.write_to_clipboard(r.detail); this.copied = r.detail; cx.notify();
          cx.timer.after(1600, cx => { this.copied = null; cx.notify(); });
        }, t).bg(t.raised)));
    } else if (r.detail) item.child(label(r.detail).tooltip(r.hint || r.detail).text_size(12).text_color(t.muted));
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
    const content = v_flex().id("list-" + this.view).absolute().inset_0().overflow_y_scroll().px(slim ? 10 : 16);
    if (this.pending) content.child(this.confirmation(t));
    if (this.view === "agents" && host !== undefined && !checking()) this.inbox(content, t);
    const message = this.problem ?? this.data?.empty ?? (host === undefined ? "Choose a Herdr space to see Takt." : null);
    if (message) content.child(div().py(18).text_color(this.problem ? t.amber : t.muted).child(message));
    if (!this.pending && this.data?.rows?.length) {
      if (this.view === "fleet" && this.data.rows[0].kind) this.fleet(content, t);
      else if (this.view === "agents") this.agents(content, slim, t);
      else this.data.rows.forEach((r, i) => content.child(this.row(r, i, slim, t)));
    }
    return v_flex().id("takt").size_full().min_h(0).overflow_hidden().bg(t.surface)
      .text_color(t.foreground).text_size(13)
      .on_size_change((s, cx) => { this.width = s.width; cx.notify(); })
      .child(h_flex().items_center().flex_none().gap(8).h(49).px(14)
        .child(image("mods/takt/mark-" + (t.dark ? "dark" : "light") + ".svg").size(26))
        .child(div().font_semibold().text_size(16).child("Takt"))
        .child(label(hostName(host) || "").flex_1().text_right().text_size(12).text_color(t.muted))
        .child(button("refresh", this.busy ? "…" : "↻", cx => { this.fetchData(cx); cx.notify(); }, t)
          .tooltip("Refresh").text_size(17)))
      .child(h_flex().flex_none().px(slim ? 8 : 14).gap(2).children(views.map(view =>
        button(view, view[0].toUpperCase() + view.slice(1), cx => {
          if (view === this.view) return;
          this.reset(target(), view);
          this.fetchData(cx);
          cx.notify();
        }, t).flex_1().h(30).when(this.view === view, e => e.bg(t.raised).font_semibold())
          .when(this.view !== view, e => e.text_color(t.muted)))))
      .child(div().flex_1().min_h(0).relative().mt(9).child(content))
      .child(h_flex().flex_none().px(15).h(37).items_center().gap(6).border_t(1).border_color(t.border).text_size(12)
        .child(label(this.data?.summary || (this.busy ? "Loading…" : "")).flex_1().text_color(t.muted))
        .when(this.demo || !!this.data?.demo, el => el.child(div().text_color(t.amber).child("Demo"))));
  }
}
