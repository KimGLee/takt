---
layout: default
title: Project images
nav_order: 1
description: Each project needs an image, a devcontainer or a Dockerfile, so its jobs can run on any of your machines.
---

# Project images

Each project needs an image: a `.devcontainer/` or a `Dockerfile` with its build and test tools. Takt runs the project's Linux jobs in it, on any of your machines.

You don't have to write it. Each agent session starts knowing whether the project has one, and the agent adds one when it's missing: Takt's skill tells it how.

## Without one

Portable Git jobs without an image require a Linux worker offering an offline [MXC sandbox](/safety/#execution-choices). If none is available, Takt stops and explains what is missing.

To fix it, ask your agent: "Give this project a devcontainer for Takt." Or write `.devcontainer/devcontainer.json` and `.devcontainer/Dockerfile` yourself, with the tools the project's build and tests use, for amd64 and arm64. Tools only tests need, such as a browser, belong there rather than in a production image.

## Which image Takt uses

| Takt looks for | Notes |
| :--- | :--- |
| `image` in [`takt.yml`](/takt-yml/) | An image name, a Dockerfile path, or `.devcontainer`. |
| `.devcontainer/devcontainer.json` or `.devcontainer.json` | Also `.devcontainer/<name>/devcontainer.json` when there is exactly one. Its compose services start beside the job. |
| A `Dockerfile` at the repository's root | |

One machine builds the image and pushes it to the coordinator. The others pull it from there. A job's output says in one line when the image is ready.

Package and build caches (cargo, Gradle, npm, Go and others) persist per project on each machine. A Rust project's jobs that run at once each get a cargo target dir of their own, so they neither wait for cargo's lock nor overwrite each other's crates.

## macOS and Windows jobs

They don't use the project's image. macOS jobs run directly on new per-user installs or in a fresh macOS VM when enabled. Windows jobs run in a fresh Windows 11 VM, with the tools a project declares in `takt.yml` baked into an image of its own. See [Run Windows and macOS jobs](/windows-and-macos/).
