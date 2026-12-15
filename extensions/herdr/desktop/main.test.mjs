// Exercise the real mod with Herdr's command and timer boundary stubbed out.
// The native host still owns GPUI rendering, see ../README.md for that check.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { createContext, SourceTextModule, SyntheticModule } from "node:vm";

const source = await readFile(new URL("mods/takt/main.js", import.meta.url), "utf8");

async function setup(props = {}, checking = false) {
  const commands = [], tasks = [], timers = [];
  const host = { name: "remote", result: null, agents: [] };
  const cx = {
    spawn(task) { tasks.push(task(cx)); },
    notify() {},
    timer: { every() {}, after(ms, callback) { timers.push(() => callback(cx)); } },
  };
  const imports = {
    "gpui-kit": { View: class {}, div: null, svg: null, image: null },
    "gpui-base": { h_flex: null, v_flex: null },
    "herdr": {
      checking: () => checking,
      window: () => ({ visible: true }),
      theme: () => ({}),
      props: () => props,
      spaces: () => [{ id: "s1", active: true, machine: host.name }, { id: "s2", machine: "other" }],
      agents: () => host.agents,
      run: (cmd, opts) => commands.push([cmd, opts.terminal]),
      exec: async (cmd, argv, options) => {
        commands.push([cmd, ...argv, options.on]);
        const data = { view: props.view || "accounts", rows: [
          { title: "Test", provider: "claude", account: "Work", switch: true, auto: false }
        ] };
        return host.result || { code: 0, stdout: JSON.stringify(data) };
      },
    },
  };
  const context = createContext();
  const mod = new SourceTextModule(source, { context });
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
  return { view, cx, commands, host, timers, tasks };
}

test("view props reach the chosen remote host and demo controls cannot act", async () => {
  for (const name of ["accounts", "agents", "fleet"]) {
    const { view, cx, commands } = await setup({ view: name, demo: true });
    assert.deepEqual(commands, [["takt", "panel", "--demo", "--json", name, "remote"]]);
    view.ask(view.data.rows[0], false, cx);
    assert.equal(view.pending, null);
  }
  assert.deepEqual((await setup({}, true)).commands, []);
});

test("a hidden split loses its pending action when the machine changes", async () => {
  const { view, cx, commands, host, timers } = await setup();
  view.ask(view.data.rows[0], false, cx);
  assert.ok(view.pending);
  host.name = null;
  timers.shift()();
  assert.equal(view.pending, null);
  assert.equal(commands.length, 1);
});

test("confirming a switch uses argv on its original host, then refreshes", async () => {
  for (const auto of [false, true]) {
    const { view, cx, commands, tasks } = await setup();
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
  const { view, cx, commands, tasks, host } = await setup();
  host.result = { code: 1, stderr: "private failure detail" };
  view.fetchData(cx);
  await Promise.all(tasks);
  assert.ok(view.problem);
  assert.doesNotMatch(view.problem, /private/);
  assert.equal(view.data, null);
  assert.deepEqual(commands.map(c => c.at(-1)), ["remote", "remote"]);
});

test("focus only a current conversation on the selected machine, blocked first", async () => {
  const { view, host, commands } = await setup({ view: "agents" });
  host.agents = [
    { address: "a", space: "s1", status: "working" },
    { address: "b", space: "s2", status: "blocked" },
    { address: "c", space: "s1", status: "blocked" }
  ];
  const list = view.conversations();
  assert.equal(list.length, 2);
  assert.equal(list[0].address, "c");
  view.focusAgent(list[0]);
  assert.deepEqual(commands.at(-1), ["agent.focus", "c"]);
  host.agents.pop();
  view.focusAgent(list[0]);
  host.name = "elsewhere";
  view.focusAgent(list[1]);
  assert.equal(commands.length, 2);
});
