---
layout: default
title: Network and privacy
nav_order: 6
description: Takt sends nothing to us. Every connection Takt makes, when it happens, where it goes, and how to turn it off.
---

# Network and privacy

Takt sends nothing to us. It has no telemetry, no analytics, no crash reporting, no accounts and no licence checks, and it never checks for new versions on its own.

Everything else it sends goes between your own machines, or fetches something a feature you turned on needs.

## Between your machines

| Connection | When | Where | Turn off or change |
| :--- | :--- | :--- | :--- |
| Workers to the coordinator | Always, one connection kept open | TCP 7743 on the coordinator, TLS pinned to the coordinator's key at join time | |
| The coordinator listens | While it runs | TCP 7743 on every interface: workers, joining, its image registry | `takt serve --link <addr>` |
| The dashboard | While the coordinator runs | `http://127.0.0.1:7742`, this machine only | `TAKT_WEB_ADDR`, or `--web` |
| The CLI and MCP server | Each command | A local socket on the coordinator's machine, pinned TLS on port 7743 from other machines | |
| Fleet discovery | The coordinator advertises; the installer listens for about 3 seconds | mDNS (`_takt._tcp.local`, UDP 5353) on your LAN | `TAKT_NO_ADVERTISE=1` on the coordinator |
| Tailnet discovery | When the installer looks for a fleet | Runs `tailscale status` locally, then TCP 7743 on each online peer | `--fleet <name>` or `--join <code>` |
| Wake-on-LAN | When work needs a sleeping machine, or you wake one | UDP port 9, broadcast on the sleeping machine's network | Auto-sleep off |
| `takt join <host>` | When you run it | Your own `ssh`, with your config and keys. When the host refuses SSH, one TCP connection each to its ports 445 and 135, opened and closed, to tell whether it's a Windows PC | |
| `takt join --tunnel` | While the machine is in the fleet | `ssh -R` from the coordinator to the host, with a key that may only listen on the host's `127.0.0.1:7743` | `takt remove <machine>` |
| `takt connect <machine>` | When OpenSSH opens a connection, the target enabled it, and the coordinator allowed the pair | Through the coordinator and the worker's existing link to the target's `127.0.0.1:22` | `takt connect --disable` on the target, or `takt connect --revoke SOURCE TARGET` on the coordinator |
| Worker updates | Each minute, the worker asks the coordinator's version | The coordinator, over the pinned connection. A worker never installs a build its coordinator didn't serve. | |
| Project images | When a machine needs an image another one built | The coordinator's registry, over the pinned connection | |

Workers open no ports. A worker's only listeners are local to its own machine.

A coordinator installed for the whole machine on Windows adds two Windows Firewall rules, "Takt coordinator (TCP 7743)" and "Takt coordinator discovery (UDP 5353)", on private and domain networks only, never public ones, and removes them when Takt is uninstalled. The Windows installer looks for fleets through Windows' own network discovery, so it opens no port of its own. On Linux, one installed for the whole machine opens TCP 7743, and only that port, in firewalld or ufw when either is on, and the uninstall closes it again. Takt changes no firewall on macOS.

## SSH through Takt

Use an OpenSSH `ProxyCommand` when you can reach the coordinator and the target worker is linked to it. Run `takt connect --enable` on the target, with administrator privileges if it is a whole-machine install. It needs an SSH server accepting connections on `127.0.0.1:22`. On the coordinator, run `takt connect --allow SOURCE TARGET`, using the fleet's machine names in that order. `takt connect --list` shows the allowed pairs.

Add an entry to your SSH configuration. Use the remote login for `User` and an entry for the target's verified host key under `HostKeyAlias` in your known hosts file.

```sshconfig
Host build-box-via-takt
    HostName build-box
    User remote-user
    HostKeyAlias build-box
    StrictHostKeyChecking yes
    ProxyCommand takt connect build-box
```

SSH checks the host key and authenticates the user. The SSH server sees a connection from `127.0.0.1`, so its source-address rules and logs see that address. The Takt event log identifies the two fleet machines for each opened stream. There are limits on concurrent connections and connection attempts, and a stream closes after five minutes without traffic. Revoking a pair closes its streams. Removing or replacing a machine clears its permissions. Job VM credentials cannot open SSH streams.

### Herdr Core

Install [Herdr Core](https://github.com/herdrdev/herdr-core) and make sure `hc` is on your PATH. The interactive Takt installer offers to set up protected terminals. You can also run `takt herdr setup` as the user who runs Herdr Core. This adds the `takt-claude` and `takt-codex` templates and registers Takt's session hooks for those agents when installed. Keep Takt and the agents on Herdr Core's PATH. If Codex asks, trust the new hooks so its session start hook can allocate scratch space.

```sh
hc run --bg --keep takt-claude
hc run --bg --keep takt-codex
```

You can also run `takt agent --herdr -- claude` or `takt agent --herdr -- codex`. Takt adds `--no-daemon` for Codex. In an interactive terminal, press Ctrl+\ to detach and use `hc attach ADDRESS` to return. When input or output is redirected, Takt prints the address immediately. Use `hc wait ADDRESS` to wait for the program.

Herdr Core keeps the terminal. If the program is lost, `--keep` uses its OSC 7577 resume command when available. Otherwise the terminal recovers into a shell. Takt launches the agent and gives it a protected scope on Linux. The session hooks give the agent its own scratch folder and apply the usual cleanup rules.

On the target, use a dedicated SSH key and restrict its `authorized_keys` entry to the absolute path of the installed `hc` executable. The `restrict` option disables SSH forwarding, PTYs, and user startup scripts.

```text
restrict,command="/absolute/path/to/hc connect" ssh-ed25519 YOUR_PUBLIC_KEY takt-herdr
```

Set `IdentityFile` and `IdentitiesOnly yes` in the SSH entry to select that key. The key grants access to the Herdr Core account, including the programs and files it can reach. On the client, name the SSH entry `MACHINE-via-takt` as above. Verify the host key independently and configure the dedicated key before enabling sync. The background task needs access to that key without a password prompt.

Run `takt herdr setup --sync` on each client that should follow the fleet. On Windows, run the PowerShell line it prints as your normal user. On Linux this uses a systemd user timer, on macOS a LaunchAgent, and on Windows a Scheduled Task. Every two minutes, Takt asks the coordinator for this machine's outgoing SSH grants. It uses OpenSSH with strict host key checking and `takt connect` as the proxy. Setup never edits SSH keys or grants access.

- A new machine appears after you enable SSH through Takt on the target, grant access from the client, and Herdr Core can connect. A sleeping target keeps its entry.
- Pausing a machine hides it from other clients after sync. It can still control other machines. Pausing leaves SSH permissions intact. To cut off access immediately, run `takt connect --revoke SOURCE TARGET` on the coordinator.
- Takt removes its own entries for paused, removed or revoked targets. It identifies them by the exact connection command and machine name. It leaves other entries alone and reports name conflicts. If the coordinator is unavailable the list stays intact.
- Use `takt doctor` to check the default templates and compare the list with the fleet when sync is configured. Run `takt herdr sync` for a single refresh. Run `takt herdr unsync` to stop the schedule and forget managed entries without killing remote programs.

The client needs a route to the coordinator. A phone client that connects directly to SSH needs its own route to the target.

### Moving conversations from Herdr TUI

Run the migration on the machine that holds the conversations, with both `herdr` and `hc` installed. Herdr Core starts new terminals. It cannot take over a running TUI process, copy scrollback or restore unsaved shell state.

1. Run `takt herdr migrate` to preview. Add `--session NAME` for a named TUI session.
2. Run `takt herdr migrate --save move.json` before closing agents. Keep this private file outside your repository. It contains paths, terminal names and conversation IDs. Review the entries, remove any you want to leave behind and fill in missing `resume` values with the agent's exact conversation UUID. A project can have several conversations.
3. Finish active turns and exit the old agents normally. Leave the TUI server running. Check `takt herdr migrate --apply move.json --dry-run` and run `takt herdr migrate --apply move.json` when ready. Occupied source panes are skipped. A retry skips live terminals already created by this helper.
4. Open the new tabs in the desktop app or run `hc attach NAME`. From another machine use `hc attach MACHINE/NAME`. Check the conversation and respond to any trust prompts before retiring the old workspace.

Takt assigns desktop space and tab labels so agents and shells from one tab appear together. The app chooses the display names for new tabs. The helper starts fresh shells and resumes Claude Code and Codex through `takt agent` with their normal permissions. A shared Codex server may still own the conversation, so migration uses the normal `codex resume` command. It never runs arbitrary commands from the previous pane.

## To the internet

| Connection | When | Where | Turn off or change |
| :--- | :--- | :--- | :--- |
| The installer | When you run it | Takt's release archive and checksums from `github.com/crmne/takt/releases` | `TAKT_RELEASE_URL`, or `TAKT_FROM_DIR` for local files |
| A build for another platform | When a worker on a platform the coordinator has no build for asks for one | The coordinator downloads that platform's archive from GitHub releases once, and checks its checksum | `TAKT_RELEASE_URL` |
| Apple's Command Line Tools, on a Mac | When a Mac joins or is set up without them | Apple's software update servers | Install them yourself first |
| Tart, on a Mac | When the worker starts and Tart isn't installed | `github.com/cirruslabs/tart` releases | Install Tart yourself first |
| macOS VM images | On a Mac with macOS VMs on | `ghcr.io/cirruslabs`: one macOS image with Xcode (about 71 GB) | `takt machine set <machine> --macos off` |
| The Linux VM, on a Mac | With the Linux VM on (off by default) | `ghcr.io/cirruslabs/ubuntu`, then Ubuntu's package mirrors for Docker inside it | `--linux-vm off` |
| The Linux VM, on Windows | With the Linux VM on (off by default) | Alpine Linux's mirrors (`dl-cdn.alpinelinux.org`), checked against a pinned checksum | `--linux-vm off` |
| The Windows image | On one Linux machine with KVM, when Windows VMs are on | Microsoft's download servers, `fedorapeople.org` for the virtio drivers, and GitHub for Git for Windows and OpenSSH | `--windows off`, or `TAKT_WINDOWS_VMS=off` |
| A project's Windows image | The first Windows job after its `setup` changes | `cdn.winget.microsoft.com`, then whatever its `setup` installs | |
| Windows machine setup | When a Windows machine joins | winget for Git for Windows and QEMU, and Microsoft for WSL | |
| Container images | When a job's image is built or pulled | Whatever registry its Dockerfile or devcontainer names | |
| Your jobs | While they run | Whatever the job's own command reaches | |

## What leaves your machine, and what doesn't

- **Your code** goes to the coordinator as a git snapshot, and from there to the worker that runs the job. It never leaves your fleet.
- **Secrets** go to the coordinator sealed to the one worker that runs the job. The coordinator can't read them. See [Keep secrets](/secrets/).
- **Machine statistics** (CPU, memory, disk, network) go from each worker to its own coordinator, for the dashboard and the scheduler. Nowhere else.
- **Agents.** Teaching your agents runs their own CLIs (`claude mcp add`, `codex mcp add`) and writes files in their folders. Takt itself sends nothing. `--no-agents` skips it.

## The dashboard and the website

The dashboard page loads its fonts from Google Fonts in the browser that opens it. This site, takt.now, serves its own fonts and counts page views with [Plausible](https://plausible.io/data-policy), hosted at stats.paolino.me, which sets no cookies and stores no personal data.

## Checking Herdr Core reconnects

On Linux with OpenSSH client and server binaries installed, set `TAKT_TEST_HC` and `TAKT_TEST_CLI` to absolute paths to `hc` and the Takt build under test. Run `go test ./internal/coord -run '^TestHerdrCoreReconnect$' -count=1`.

The test uses two temporary Herdr Core instances, a private coordinator, temporary SSH keys and a private sshd over the worker stream. It checks host key rejection, registration, recovery after the client restarts and removal on revocation. It leaves live SSH grants and terminal sessions alone.
