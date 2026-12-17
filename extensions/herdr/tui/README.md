# Takt for Herdr TUI

Watch provider limits and reset times, switch accounts
and see what your fleet is running. Works with one computer.

![Takt terminal panels with sample account limits on the left and builds on the right](preview.png)

Open two panes to keep both views visible, or press **1** for Accounts and
**2** for Fleet in a single pane. The screenshot uses `takt panel --demo`.

[Install Takt](https://takt.now/installing/) 0.2 or later on the machine that runs Herdr TUI 0.9.5 or later. Try
`takt panel --demo` for a read-only preview using synthetic data.
For the bundled version run `takt panel install tui`. For the marketplace version, run
`herdr plugin install crmne/takt/extensions/herdr/tui`. For a checkout of
this plugin, use `herdr plugin link /absolute/path/to/plugin --enabled`.
Use only one installation method.

```sh
herdr plugin pane open --plugin takt --entrypoint accounts --focus
herdr plugin pane open --plugin takt --entrypoint fleet --focus
```

Open one pane and press 1 or 2 for each view. Use arrows to select.
Enter asks to switch and **a** asks to toggle automatic switching where
available. Review the impact, then press **y** to confirm or **n** to
cancel. Press **r** to refresh and **q** to quit.

The plugin runs `takt panel` on the Herdr server with the current user's
permissions. The panel reads local account summaries and may
query configured usage sources. Fleet uses Takt's coordinator. No build,
startup hook or separate service is required.

For the bundled version, run `takt panel uninstall tui` with Herdr TUI
running. For a manually linked plugin, run `herdr plugin unlink takt`.
See [Takt for Herdr](https://takt.now/herdr-panels/) for setup details.
