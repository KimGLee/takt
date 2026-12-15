---
layout: default
title: Takt for Herdr
nav_order: 4
description: See accounts, sessions and fleet activity in Herdr or any terminal. Use your existing Herdr Core connection to switch accounts on the host running your agents.
---

# Takt for Herdr

Open one pane beside your code, then choose **Accounts**, **Agents** or
**Fleet**. Open a second copy to keep two views side by side. Accounts
and Agents work on a single computer without a coordinator.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="{{ '/assets/images/herdr-dark.png' | relative_url }}">
  <img src="{{ '/assets/images/herdr-light.png' | relative_url }}" alt="Three Takt panes in Herdr with sample account limits, protected agents and fleet activity">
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

In Herdr's command palette, search for **Takt Accounts**, **Takt Agents**
or **Takt Fleet**. Each opens a split beside the selected pane. On layouts
that automatically dock new mods you may already have a copy on the right.

The panel follows the selected space. Its header shows the target machine.
For a remote space, install Takt on that agent host too. Check which Takt
version the existing Herdr Core connection can reach.

```sh
hc exec --on my-host -- takt version
hc exec --on my-host -- takt panel --demo --json accounts
```

If the second command fails, check that the host's login shell can find
the updated Takt binary. A disconnected host shows an error. When you
move to another host, an outstanding switch confirmation is discarded.

## Herdr TUI

Run the following on the computer running the Herdr TUI server.
The plugin requires Herdr TUI 0.9.5 or later.

```sh
takt panel install tui
herdr plugin pane open --plugin takt --entrypoint accounts --focus
```

Replace `accounts` with `agents` or `fleet` to open a different view.
Add `--placement tab` to use a whole tab.

## Any terminal

```sh
takt panel
takt panel agents
takt panel fleet
```

Use **1**, **2** or **3** to switch views. **Tab** cycles through them.
Use the arrow keys to select rows and move between views.
Press **r** to refresh and **q** to close. When piped, the command
prints a single snapshot. Use `takt panel --json fleet` for JSON.

## What you see

- **Accounts** shows usage and reset times. A tick on Weekly marks a
  separate model allowance such as Fable Weekly. Hover the bar for the
  model percentage and both reset times. The terminal prints the model
  below the bar. After five minutes Takt shows the age of the reading.
  An additional warning means the source marked it stale, a refresh
  failed or a reset passed. Refresh rereads Omarchy’s local records.
  It does not force a new Claude request.
- **Agents** in Herdr desktop lists conversations on the selected machine.
  Agents waiting for input come first. Use **Open** to focus their terminals.
  Herdr supplies these states independently of Takt’s protection records.
  The protection section shows session memory, account and process ID
  where available. Unprotected sessions come first. Use **Copy path** to
  copy the scratch location on that host. Expand retained scratch to
  find a previous session. The terminal version lists Takt sessions only.
- **Fleet** groups running jobs under their machines in Herdr desktop.
  The queue sits alongside them in a wide pane and above them in a
  narrow split. Colors match the dashboard priorities. The thin bars show
  total host usage. The segmented bars show job usage where measured
  and reservations otherwise. Choose **Compact** to hide resource details.
  The web dashboard remains the place for machine controls. If the
  coordinator is unavailable, check `takt status` on the agent host.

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
and requests confirmed account changes on the same host. The TUI plugin
runs `takt panel` in a terminal on its server. The panels require no extra
listening port, SSH keys, password manager or fleet membership changes.

Displayed data includes profile names, limits, job names, process IDs and
scratch paths. Account refreshes can contact configured providers. Account
tokens and job environment variables stay out of the panel response.
[Job secrets]({{ '/secrets/' | relative_url }}) still go to the worker selected for that job.
