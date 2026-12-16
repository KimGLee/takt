---
layout: default
title: Your first job
nav_order: 3
description: Run a build or a test suite through Takt, see where it ran and what it used, and name it in takt.yml.
---

# Your first job

Run this from a Git project with a `.devcontainer/` or a `Dockerfile`. See [No image yet?](#no-image-yet) for projects without one.

```sh
takt run --name "webapp: tests" -- bin/rails test
```

Takt snapshots your checkout, uncommitted changes included, and runs the command in the project's image on whichever machine has the most room. `takt run` streams the log, then prints what the job used and exits with its code:

```text
takt: 20261201-142210-8c1f3a2e done (exit 0; used 3.1G of 8G asked, 4.7 of 6 cores, 1m36s, [ship 0.4s, checkout 0.9s, run 1m35s] on build-box)
```

Open `http://127.0.0.1:7742` on the coordinator to watch it on the dashboard. Select a job to see who requested it, what it needs and why it might be waiting. Select a machine's name or readings to expand its charts. CPU and memory bars show usage where measured and reservations elsewhere.

**GPU activity and memory are separate.** A nearly idle card can still be full. On machines with measured dedicated GPU memory, each VRAM bar shows usage and the space available for new work. Stripes show what Takt keeps free or holds for jobs still loading. A job must fit on one eligible card. VRAM 2 belongs to GPU 2. Where Takt only tracks reservations across a pool, each card shows its own usage without an estimate of available capacity. GPUs that share system memory use the regular memory bar.

While the fleet has run only a few jobs, its event log starts open, with each job, the machine it ran on and how it ended.

## Say what it needs

Never name a machine. Say what the job needs, and Takt finds one:

```sh
takt run --name "ios: tests" --feature xcode -- xcodebuild test
takt run --name "cli: windows" --feature windows -- cargo test
takt run --name "video: render" --feature nvenc --gpu-mem 8000 -- script/render
```

Leave out `--mem` and `--cores` for a job you run often: Takt sizes it from its past runs. `--priority P0` to `P3` sets its class; `P1` is the default.

## Name it

Put the jobs a project runs again and again in a [`takt.yml`](/takt-yml/), then run them by name:

```yaml
jobs:
  test: { run: bin/rails test, mem: 6G }
  ios:  { run: xcodebuild test, runs-on: [darwin, xcode] }
```

```sh
takt run test
```

`takt init` writes a commented `takt.yml` for the project.

## No image yet?

Without a devcontainer, Dockerfile or configured image, portable projects need a Linux worker with an offline MXC sandbox. Run `takt capabilities` to check availability. See [Project images](/images/).

Next: [Use Takt with agents](/agents/).
