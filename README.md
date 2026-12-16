<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="brand/final/logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="brand/final/logo-light.svg">
    <img alt="Takt" src="brand/final/logo-light.svg" height="40">
  </picture>
</p>

**Run more coding agents. Keep your computer fast.**

Your fifth agent has no idea what the first four are doing. Takt gives Claude Code, Codex and other coding agents one queue for builds and tests. It checks CPU, memory and GPU capacity before starting work, on one computer or across every machine you own.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/images/dashboard-dark.webp">
  <img alt="The Takt dashboard: machines with live stats, what their jobs use, running jobs by priority, and the queue (example data)" src="docs/assets/images/dashboard-light.webp">
</picture>

- **Protects agent sessions.** Launch [agents through Takt](docs/_agents/agents.md) for per-session memory protection on Linux with systemd, macOS and Windows, plus a private scratch directory. Takt cleans up old scratch and keeps checkouts with unsaved work.
- **Shows why jobs wait.** Open the [dashboard](docs/_start/dashboard.md) or keep [Fleet in the Herdr sidebar](docs/_agents/herdr-panels.md) to see which agent started a job and what it needs.
- **Tracks accounts.** See the [Codex usage dashboard](https://takt.now/codex-usage-dashboard/) or [set up Claude Code usage monitoring](https://takt.now/claude-code-usage-monitor/). Open `takt panel` to check subscription limits, select an account for the next launch and see when usage resets. Try `takt panel --demo` without signing in.
- **Protects your machine.** On Linux, jobs share one memory budget the kernel enforces and start by measured memory and CPU. Under pressure the newest job goes back to the queue, before your sessions are touched.
- **Uses all your machines.** Linux, macOS and Windows join with one line. Jobs spread to the machine with the most room.
- **Choose how jobs run.** Portable jobs use the project image or an offline Linux MXC sandbox. Automatic macOS and Windows jobs use MXC or a configured VM. On a Windows machine, Linux containers run in WSL2.
- **Sleeps and wakes machines.** Idle machines sleep after 10 minutes; Wake-on-LAN brings them back for work.
- **Interactive mode.** Keep using a machine while it runs jobs at the lowest priority.
- **Learns job sizes.** Leave out `--mem` and Takt forecasts from history; over-ask and it tells the agent what the job really uses. A job that hits its limit runs again with more.
- **Any GPU.** Jobs ask for a capability (`cuda`, `nvenc`, `vaapi`, `vulkan`, `metal`...), not a vendor.
- **Agent-native.** A CLI that blocks until the job ends, an MCP server, and hooks that move heavy commands into jobs and give each session a scratch folder Takt cleans up.

## Takt in Herdr

Start an agent in [Herdr](docs/_agents/herdr-panels.md) and follow its jobs in the sidebar. In this demo, Claude Code sends an Xcode build to the Mac mini while Linux runs the API tests.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/images/workspace/fleet-dark.png">
  <img alt="Herdr demo with eight agents, an Xcode build on a Mac mini and a job waiting for GPU memory" src="docs/assets/images/workspace/fleet-light.png">
</picture>

<details>
<summary>See usage limits and account switching</summary>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/images/workspace/accounts-dark.png">
  <img alt="Takt Accounts in Herdr with sample usage limits, reset times and account switching" src="docs/assets/images/workspace/accounts-light.png">
</picture>

</details>

## Install

```sh
curl -fsSL https://takt.now/install | sh
```

Run it on each machine. On Linux it installs the `takt` package from Takt's signed repository, with Docker, Git and bubblewrap; on a Mac it uses Homebrew. The first machine starts your fleet; the next ones find it on your network or tailnet and join once you approve the code they show (`takt approve <code>`, or the dashboard).

## Run

```sh
takt run --name "webapp: tests" -- bin/rails test
takt run --name "ios: tests" --feature xcode -- xcodebuild test
```

Say what a job needs, never which machine. Name recurring jobs in an optional [`takt.yml`](https://takt.now/takt-yml/).

## Learn more

[takt.now](https://takt.now): [install](https://takt.now/installing/), [your first job](https://takt.now/first-job/), [add machines](https://takt.now/add-machines/), [run Takt safely](https://takt.now/safety/), [how scheduling works](https://takt.now/scheduling/), [FAQ](https://takt.now/faq/). Design notes: [DESIGN.md](DESIGN.md).

Build from source and release steps: [CONTRIBUTING.md](CONTRIBUTING.md).

AGPL-3.0. Copyright Carmine Paolino.
