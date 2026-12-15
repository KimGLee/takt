// The selected space is the only machine selector. Never retry a remote
// command on the client or move a pending confirmation to a different host.
import { View, div, svg, image } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { checking, exec, props as currentProps, spaces, theme, window } from "herdr";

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
    .child(div().flex_1().min_w(12).h(5).rounded(3).bg(t.border)
      .child(div().h(5).rounded(3).w(pct + "%").bg(tone)))
    .child(div().w(34).text_right().text_color(pct >= 90 ? tone : t.foreground)
      .child(Math.round(pct) + "%"))
    .child(label(m.hint || "").text_right().w(slim ? 46 : 62));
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
    const content = v_flex().id("list-" + this.view).absolute().inset_0().overflow_y_scroll().px(slim ? 10 : 16);
    if (this.pending) content.child(this.confirmation(t));
    const message = this.problem ?? this.data?.empty ?? (host === undefined ? "Choose a Herdr space to see Takt." : null);
    if (message) content.child(div().py(18).text_color(this.problem ? t.amber : t.muted).child(message));
    if (!this.pending) (this.data?.rows ?? []).forEach((r, i) => content.child(this.row(r, i, slim, t)));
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
