// Exercise the real mod with Herdr's command and timer boundary stubbed out.
// The native host still owns GPUI rendering, see ../README.md for that check.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { createContext, SourceTextModule, SyntheticModule } from "node:vm";

const source = await readFile(new URL("mods/takt/main.js", import.meta.url), "utf8");

async function setup(props = {}, checking = false) {
  const commands = [], tasks = [], timers = [];
  const host = { name: "remote", result: null, panes: [] };
  const cx = {
    spawn(task) { tasks.push(task(cx)); },
    notify() {},
    timer: { every() {}, after(ms, callback) { timers.push(() => callback(cx)); } },
  };
  const imports = {
    "gpui-kit": { View: class {}, div: null, svg: null, image: null },
    "gpui-base": { h_flex: null, v_flex: null, InputState: null, Input: null },
    "herdr": {
      checking: () => checking,
      window: () => ({ visible: true }),
      theme: () => ({}),
      props: () => props,
      spaces: () => [{ id: "s1", active: true, machine: host.name }, { id: "s2", machine: "other" }],
      panes: () => host.panes,
      run: (cmd, opts) => commands.push([cmd, opts.pane, opts.name]),
      exec: async (cmd, argv, options) => {
        commands.push([cmd, ...argv, options.on]);
        const data = { view: props.view || "fleet", rows: [
          { title: "Test", provider: "claude", account: "Work", switch: true, auto: false }
        ] };
        return host.result || { code: 0, stdout: JSON.stringify(data) };
      },
    },
  };
  const context = createContext();
  const mod = new SourceTextModule(source + "\nexport { dashboardTheme, badgeInk };", { context });
  await mod.link(name => new SyntheticModule(Object.keys(imports[name]), function() {
    for (const [key, fn] of Object.entries(imports[name])) this.setExport(key, fn);
  }, { context }));
  await mod.evaluate();
  const view = new mod.namespace.default();
  // Herdr supplies layout props through props(), independently of init().
  view.init({}, cx);
  view.reset(host.name, view.view);
  view.fetchData(cx);
  await Promise.all(tasks);
  return { view, cx, commands, host, timers, tasks, helpers: mod.namespace };
}

test("view props reach the chosen remote host and demo controls cannot act", async () => {
  for (const name of ["accounts", "fleet"]) {
    const { view, cx, commands } = await setup({ view: name, demo: true });
    assert.deepEqual(commands, [["takt", "panel", "--demo", "--json", name, "remote"]]);
    view.ask(view.data.rows[0], false, cx);
    assert.equal(view.pending, null);
  }
  assert.deepEqual((await setup({}, true)).commands, []);
});

test("a hidden split loses its pending action when the machine changes", async () => {
  const { view, cx, commands, host, timers } = await setup({ view: "accounts" });
  view.ask(view.data.rows[0], false, cx);
  assert.ok(view.pending);
  host.name = null;
  timers.pop()();
  assert.equal(view.pending, null);
  assert.equal(commands.length, 1);
});

test("confirming a switch uses argv on its original host, then refreshes", async () => {
  for (const auto of [false, true]) {
    const { view, cx, commands, tasks } = await setup({ view: "accounts" });
    view.ask(view.data.rows[0], auto, cx);
    const action = view.pending;
    assert.ok(action);
    view.pending = null;
    view.fetchData(cx, action);
    await Promise.all(tasks);
    assert.deepEqual(commands, [
      ["takt", "panel", "--json", "accounts", "remote"],
      ["takt", "accounts", auto ? "auto" : "use", "claude", auto ? "on" : "Work", "remote"],
      ["takt", "panel", "--json", "accounts", "remote"]
    ]);
    view.fetchData(cx, action);
    assert.equal(commands.length, 3, "a stale confirmation must not replay");
  }
});

test("failed remote commands never retry locally or expose diagnostics", async () => {
  const { view, cx, commands, tasks, host } = await setup({ view: "accounts" });
  host.result = { code: 1, stderr: "private failure detail" };
  view.fetchData(cx);
  await Promise.all(tasks);
  assert.ok(view.problem);
  assert.doesNotMatch(view.problem, /private/);
  assert.equal(view.data, null);
  assert.deepEqual(commands.map(c => c.at(-1)), ["remote", "remote"]);
});
test("only unnamed Takt splits get a native title", async () => {
  const { host, commands, timers } = await setup({ view: "accounts" });
  host.panes = [{ pane: "terminal" }, { pane: "custom", mod: "takt", name: "Mine" }, { pane: "ours", mod: "takt" }];
  timers.shift()();
  assert.deepEqual(commands.slice(1), [["pane.rename", "ours", "⁄⁄⁄⁄  Takt"]]);
});

test("scratch review is read-only and confirmation is bound to the selected host", async () => {
  const { host, view, cx, commands, tasks } = await setup({ view: "accounts" });
  host.result = { code: 0, stdout: JSON.stringify({ dry_run: true, folders: [{ removed: true }, { removed: false }] }) };
  view.reviewScratch(cx);
  await Promise.all(tasks);
  assert.match(view.pending.impact, /^1 eligible/);
  const action = view.pending;
  view.pending = null;
  host.name = null;
  view.fetchData(cx, action);
  assert.deepEqual(commands.slice(1), [["takt", "gc", "--dry-run", "--json", "remote"]]);
  const demo = await setup({view:"accounts", demo:true});
  demo.view.reviewScratch(demo.cx);
  assert.equal(demo.commands.length, 1);
});

test("shared dock has a mark and palette splits use the native title", async () => {
  assert.equal((await setup()).view.docked, true);
  assert.equal((await setup()).view.view, "fleet");
  for (const view of ["accounts", "fleet"]) {
    assert.equal((await setup({ view })).view.docked, false);
  }
  assert.equal((await setup({ view: "fleet", docked: true })).view.docked, true);
});

test("failed filter includes lost jobs, sorts by time and respects search", async () => {
  const {view} = await setup();
  view.data.log = [
    {badge:"failed", title:"Package", at:1},
    {badge:"done", title:"Build", at:3},
    {badge:"lost", title:"Tests", detail:"Studio", at:2}
  ];
  assert.deepEqual(view.filteredLog().map(j => j.title), ["Tests", "Package"]);
  view.search = {value: () => " studio "};
  assert.deepEqual(view.filteredLog().map(j => j.title), ["Tests"]);
  view.reset(null,"fleet");
  assert.equal(view.search,null);
});

test("fleet changes need confirmation and cannot follow the user to another host", async () => {
  const {view, host, commands, cx, timers} = await setup();
  const machine = {kind:"machine",title:"mini"};
  view.data.rows = [machine];
  view.machineAction(machine, "Wake", ["wake","mini"], cx);
  assert.equal(view.pending.host, "remote");
  assert.equal(commands.length, 1);
  host.name = null;
  timers.pop()();
  assert.equal(view.pending,null);
  assert.equal(commands.length, 1);
  const demo = await setup({demo:true});
  demo.view.data.rows = [machine];
  demo.view.machineAction(machine,"Wake",["wake","mini"],demo.cx);
  assert.equal(demo.view.pending,null);
});

test("event actions require a supported coordinator and a current retryable event", async () => {
  const {view, cx, commands} = await setup();
  const event = {id:"13",kind:"event",title:"image",retryable:true};
  view.data.log = [event];
  view.eventAction(event,"retry",cx);
  assert.equal(view.pending,null);
  view.data.panel_actions = true;
  view.eventAction({...event},"retry",cx);
  view.eventAction(event,"remove",cx);
  assert.equal(view.pending,null);
  view.eventAction(event,"retry",cx);
  assert.deepEqual([...view.pending.args], ["panel","retry","13"]);
  assert.equal(commands.length,1);
});

test("Fleet follows Herdr theme changes and picks contrasting badge text", async () => {
  const {helpers} = await setup();
  const theme = {surface:"#181818", foreground:"#eeeeee", background:"#101010", accent_foreground:"#ffffff",
    accent:"#ccbbaa", ansi1:"#110022", ansi6:"#aaddcc", muted:"#888888", border:"#242424", done:"#00ff88", blocked:"#ffcc00"};
  const t = helpers.dashboardTheme(theme);
  assert.deepEqual([...t.priorities], [theme.ansi1,theme.accent,theme.ansi6,theme.muted]);
  assert.equal(t.green,theme.done);
  assert.equal(t.amber,theme.blocked);
  assert.equal(helpers.badgeInk(t.ansi1,t),theme.accent_foreground);
  assert.equal(helpers.badgeInk(t.accent,t),theme.background);
  assert.equal(helpers.dashboardTheme({...theme,accent:"#000000"}).priorities[1],"#000000");
});
