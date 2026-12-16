---
title: Agent cleanup
nav_order: 7
seo:
  title: "Clean up Claude Code and Codex scratch files safely"
description: "Preview temporary files Takt can reclaim after an agent session. See why a worktree with local changes, unpushed commits or a running job stays on disk."
---

# Clean up after Claude Code and Codex

A test run leaves a build directory. A second agent clones the repository to
check an older version. A week later, which folders can you delete?

[Launch your agents with Takt]({{ '/agents/' | relative_url }}) to give each
session its own scratch directory. To preview cleanup on that computer, run

```sh
takt sessions
takt gc --dry-run
```

The first command helps you identify active sessions. The second lets you
check what Takt would remove before you run `takt gc`. Existing folders
scattered around your home directory remain yours to review.

## Which files stay?

| Situation | What happens |
| --- | --- |
| The agent is still running | Its scratch directory stays. |
| A detached local job still needs the folder | Takt keeps it while the job is queued or running. |
| A checkout has uncommitted changes or commits on no remote | Takt keeps the folder and reports it. Review the checkout before deciding what to keep. |
| The process is gone and the folder has been inactive for three days | A new session or `takt gc` can remove it if no other protection applies. |

## Keep work you need

Save important exports outside the scratch directory. A report, database
dump or screenshot outside a checkout can expire even if you still need it.
Move it into your project or another permanent location before cleanup.

On your next session, check the path reported at startup. The
[session hook]({{ '/hook/#a-scratch-folder-for-each-session' | relative_url }})
explains how temporary directories are set and how to put scratch on a larger disk.
