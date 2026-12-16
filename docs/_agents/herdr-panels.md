---
layout: default
title: Takt for Herdr
nav_order: 4
description: See accounts and fleet activity in Herdr or any terminal. Use your existing Herdr Core connection to switch accounts on the host running your agents.
---

# Takt for Herdr

Open one pane beside your code, then choose **Accounts** or
**Fleet**. Open a second copy to keep two views side by side. Accounts
works on a single computer without a coordinator.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="{{ '/assets/images/herdr-dark.png' | relative_url }}">
  <img src="{{ '/assets/images/herdr-light.png' | relative_url }}" alt="Two Takt panes in Herdr with sample account limits and fleet activity">
</picture>

Try the terminal version with sample data. This preview reads no accounts,
sessions or fleet information and disables switching.

```sh
takt panel --demo
```

## Herdr desktop

Run this on the computer with the Herdr window.

```sh
takt panel install desktop
```

In Herdr's command palette, search for **Takt Accounts**
or **Takt Fleet**. Each opens a split beside the selected pane. On layouts
that automatically dock new mods you may already have a copy on the right.

The panel follows the selected space. Confirmations show the target machine.
For a remote space, install Takt on that agent host too. Check which Takt
version the existing Herdr Core connection can reach.

```sh
hc exec --on my-host -- takt version
hc exec --on my-host -- takt panel --demo --json accounts
```

If the second command fails, check that the host's login shell can find
the updated Takt binary. A disconnected host shows an error. When you
move to another host, an outstanding switch confirmation is discarded.

### Keep one panel across tabs

A split belongs to one tab. To keep the panel visible across tabs, use
**Duplicate layout** in Herdr on the layout you use. This carries over
your saved sizes, visibility and options. Herdr switches to the copy and
keeps the original available. The copy no longer gets automatic layout
updates. If you already have a personal layout, you can edit it directly.

For a layout with a row at its root, add this block after the workspace
in that row’s `children` array. Check for an existing Takt block first.

```json
{
  "id": "takt", "type": "block", "size": {"px": 354},
  "min": 260, "max": 800, "resizable": true,
  "content": {"mod": "takt"}
}
```

The dock opens on Fleet, shows the Takt logo beside the tabs and follows the selected space. Toggle it with
`herdr-app do layout.toggle '{"id":"takt"}'`. Switch back to the main
layout at any time.

## Herdr TUI

Run the following on the computer running the Herdr TUI server.
The plugin requires Herdr TUI 0.9.5 or later.

```sh
takt panel install tui
herdr plugin pane open --plugin takt --entrypoint accounts --focus
```

Replace `accounts` with `fleet` to open a different view.
Add `--placement tab` to use a whole tab.

## Any terminal

```sh
takt panel
takt panel fleet
```

Use **1** or **2** to switch views. **Tab** cycles through them.
Use the arrow keys to select rows and move between views.
Press **r** to refresh and **q** to close. When piped, the command
prints a single snapshot. Use `takt panel --json fleet` for JSON.

## What you see

- **Accounts** shows profiles with usage readings, including 0%. Use
  `takt accounts` for the full list. A tick on Weekly marks a
  separate model allowance such as Fable Weekly. Hover the bar for the
  model percentage and both reset times. The terminal prints the model
  below the bar. After five minutes Takt shows the age of the reading.
  If new usage is unavailable, you’ll see saved limits with a warning.
  The desktop panel checks for updates about once a minute.
- **Clean scratch** at the bottom of Accounts on desktop previews how
  many expired folders qualify on the selected host. Confirm to run
  `takt gc`, which checks eligibility again. This leaves live sessions
  alone. In a terminal, use `takt sessions` to inspect protection and
  `takt gc --dry-run` to preview cleanup.
- **Fleet** groups running jobs under their machines in Herdr desktop.
  Each job takes one line. The colored edge shows priority. Select the job
  for its full name, requester, resources and any wait reason. A nonempty
  queue sits alongside the machines above 980 px and below them otherwise.
  Select a machine to see CPU, memory and dedicated GPU memory (VRAM)
  bars, per-core activity, swap, disk and network readings. Measured VRAM
  shows what is in use, with stripes for memory kept free or held for
  jobs still loading. Older coordinators may show usage alone.
  Where Takt schedules by reservation, the bar says **reserved**.
  GPUs that share system RAM need no separate memory bar.
  The event log opens automatically for fleets with 1 to 19 recent jobs.
  Once you close it, refreshing the data leaves it closed.
  Open **Event log** to search recent jobs and machine events. **Failed**
  includes lost jobs. If the coordinator is unavailable, check `takt status`
  on the agent host.

### Manage the fleet from Herdr Desktop

Select **•••** beside a machine to change settings. Review the selected
host, the target machine and the exact command before confirming. Settings
use the permissions of the selected host. Some changes require the
coordinator. Switching hosts cancels an outstanding confirmation.

On a coordinator with panel support, use the arrows to change the order
within an availability group. The web dashboard and `takt status` use the
same order. The event log can dismiss machine events and retry those
marked retryable. These controls are hidden on older coordinators.

Review join requests on the coordinator. Enter the code from the installer
on the machine you intend to add and check it before approving.

### Switch accounts

Select **Switch**, or select the desired row in the terminal and press
**Enter**. Review the host, profile and effect on existing sessions
before confirming. In the terminal, **y** confirms and **n** cancels.
The panel never restarts a conversation. A provider with a shared sign-in
can affect existing sessions, so read the displayed warning.

Automatic switching starts off. Where supported, choose **Auto switch**
on the provider's first row or press **a** there, then confirm. It stays
within that provider. See [Agent accounts]({{ '/accounts/' | relative_url }}) to add profiles,
choose their order and understand when Takt can switch.

### Install, update or remove

`takt panel install` sets up both clients on this computer when Herdr
TUI is available. If it is missing, install the TUI plugin later with
`takt panel install tui`. Rerun the same command after upgrading Takt.
The installer refuses to overwrite an existing personal mod or edited
files. It leaves Herdr's generated editor files alone.

Close open Takt panes before removing the extension. Keep the Herdr TUI
server running while unlinking its plugin.

```sh
takt panel uninstall desktop
takt panel uninstall tui
```

The desktop mod lives in `~/.config/herdr-app/mods/takt` or under
`HERDR_APP_HOME`. Herdr TUI links a local plugin in the user's configuration
folder under `takt/herdr-tui`. Uninstalling the panels keeps your accounts,
sessions and scratch folders.

## Access and privacy

The desktop mod runs Takt commands with your permissions through Herdr's
local or remote command API. It reads a summary for the displayed view
and requests confirmed fleet changes, account changes or scratch cleanup on the same host. The TUI plugin
runs `takt panel` in a terminal on its server. The panels require no extra
listening port, SSH keys, password manager or fleet membership changes.

Displayed data includes profile names, limits, job names, requesters, machine events and host metrics.
Cleanup returns folder paths to the client and displays only counts. Account refreshes can contact configured providers. Account
tokens and job environment variables stay out of the panel response.
[Job secrets]({{ '/secrets/' | relative_url }}) still go to the worker selected for that job.
