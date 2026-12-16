---
title: Claude Code usage monitor
image:
  path: /assets/images/workspace/accounts-dark.png
  width: 2680
  height: 1592
  alt: "Takt in Herdr showing sample Claude Code and Codex accounts, usage limits and reset times"
nav_order: 6
description: "Monitor Claude Code subscription usage and reset times with a status line. Check several profiles in one terminal and diagnose missing or stale limits."
---

# Claude Code usage monitor

To see Claude Code usage limits alongside your other agents, run
`takt panel accounts` on the computer where Claude starts. If your Claude
row already has current meters from Omarchy or a status line, you're done.

If you want to explore before signing in, [install Takt]({{ '/installing/' | relative_url }})
and run `takt panel --demo`. The demo uses sample data and disables switching.

## Show Claude Code limits in Takt

Claude Code can send a usage reading to a status line when it receives
an eligible API response. Takt records the meters from that message.
If you have no status line, merge this setting into your Claude profile's
`settings.json`, keeping your other settings.

```json
{
  "statusLine": {
    "type": "command",
    "command": "takt accounts record claude"
  }
}
```

Already have a [Claude Code status line](https://code.claude.com/docs/en/statusline)?
Keep it. In your existing script, pass a copy of the JSON input to
`takt accounts record claude` and continue rendering your usual output.

Open Claude Code with that profile. After your next eligible response,
run `takt accounts` in another terminal. Compare the used percentage and
reset time for each reported window. These meters tell you about your
subscription allowance. They do not measure how full the current chat is.

{% include takt/figure.html name="workspace/accounts" format="png" width="2680" height="1592" alt="Example Claude Code profiles with usage meters and account selection in Takt for Herdr" %}

## Why does a new profile show no limits?

A new login may have no sample yet. Check that the active profile has the
status line installed and that its script can find `takt`. With multiple
accounts Takt uses `CLAUDE_CONFIG_DIR` to identify the profile. Running
`takt accounts refresh` rereads local records. It cannot create a missing
Claude status line response.

## Use multiple Claude Code accounts

[Add and sign in to a second profile]({{ '/accounts/#add-a-second-account' | relative_url }})
before selecting it for a new session. Check each profile separately.
Automatic switching is optional. For Omarchy-managed profiles, Omarchy handles
switching and a running Claude session can change login on the next message.

[Keep the monitor beside your code in Herdr]({{ '/herdr-panels/' | relative_url }})
or [check Codex usage in the same dashboard]({{ '/codex-usage-dashboard/' | relative_url }}).
