# Takt

Check the time left on a subscription, choose another account and see what
your agents and jobs are doing on the selected Herdr machine. Use one pane
with three tabs or several panes side by side.

<!-- The release packager places the synthetic preview here. -->

## What you see

The panel opens on the right at 354 logical pixels on layouts that dock
mods automatically. A compact header shows Takt's four-stroke mark, the
machine and a refresh button. Three equal tabs sit above a scrollable list
of rows separated by hairlines. The footer shows counts for the selected
view. Use Herdr's surface, text, raised and border colors, 13px body type,
11.5px meter labels, green status badges and an amber warning for a meter at
90% or more. Below 300px, shorten the meter labels and reduce padding.

Accounts groups profiles by provider, with the built-in agent icon, name,
profile and plan above a line per allowance. Each line shows the percentage
used and the time until reset. Agents puts live tracked sessions before
retained scratch folders. Fleet lists machines, running jobs and the queue.

## How it behaves

Choose a tab to change views. The command palette opens each view in a new
right split. Hover meters for reset details and hover unavailable usage to
read the reason. Select Switch or Auto switch to review the host and impact.
Confirm to apply or cancel to leave it alone. Automatic switching starts off
and is offered only for eligible providers with multiple profiles.

Changing machines discards stale results and confirmations. The panel
reports protected or unprotected sessions and retained scratch. Herdr's
built-in Agents view owns working, blocked, done and idle indicators.
Refreshing a remote host that cannot be reached shows an error on that host.

## Built from

Use one GPUI Kit view in `mods/takt/main.js` and three palette entries in
`mod.json`. Read `props().view` for `accounts`, `agents` or `fleet`.
Use `theme()`, `spaces()`, `window()`, `checking()` and `exec()` from
`herdr`. The two bundled SVG marks are Takt's. Provider icons come from
Herdr. The mod uses no browser and requires no new server.

The selected space's machine supplies `exec`'s `on` option. Run
`takt panel --json VIEW` as separate arguments and render the returned
summary and rows. A confirmed change runs `takt accounts use PROVIDER ID`
or `takt accounts auto PROVIDER on|off`. Reread the view afterwards.
Refresh accounts roughly once a minute and other views roughly every
ten seconds while the window is visible. The optional boolean `demo` prop
adds `--demo` and disables account actions.

## Watch out

Install a Takt build with the panel command on each agent host. Takt reads
local profile and session data, may query provider usage sources and
contacts the coordinator for Fleet. The desktop mod runs commands with
your local or remote user's permissions. Never pass shell strings, read
credentials in the mod, show raw command errors or fall back from a remote
machine to the local one. A pending action belongs to one machine and one
snapshot. Switching a profile can affect providers sharing a sign-in.

## Done when

Check the mod with `herdr-app check`. In an isolated test layout, try
all three views with `demo` enabled in light and dark themes. Verify that
selecting a different machine discards the old results. With synthetic
profiles and two test Core instances, cancel a switch and verify both
defaults, then confirm and verify that only the target default changed.
