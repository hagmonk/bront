# Recovery

Start with `bront recover audit`. It lists local agent panes and reports
whether Rex owns the restart, Bront has a fallback or identification failed.
It prints no command line, environment, chat ID or working directory.

Use **one** fallback tool per server. Leave the daemon off if another plugin
already restores these agents. Search and launch can still identify a live
conversation on demand.

| Command | Behavior |
| --- | --- |
| `bront recover snapshot` | Save the current local pane map once. |
| `bront recover daemon` | Watch Rex and save the map. On restart print a plan without typing. |
| `bront recover daemon --apply` | Watch and automatically submit eligible fallback commands after a restart. |
| `bront recover restore` | Preview recovery from the previous server instance. |
| `bront recover restore --apply` | Submit eligible commands once. |

Run the daemon as the Rex user's own process outside the server it watches.
There is no automatic startup installation. Stop the daemon before a manual
write. Only one writer can lock a state directory at a time. All commands
use the installed `rex` on PATH with automatic server startup disabled.

## How ownership works

Bront reads [Rex resume records](https://www.superlogical.com/rex/docs/features/session-restore)
over the local Unix socket or Windows named pipe. A chosen, trusted record
reserves its pane for Rex, even if the saved command is unfamiliar. Bront
also leaves a pane alone when Rex rejects a report or cannot return records.
No OSC credentials are collected for reporting. Remote blocks are excluded.

If Rex has no report, Bront checks the local foreground process.

| Agent | Additional evidence |
| --- | --- |
| Claude Code | PID registry, process start time and transcript existence. |
| Codex | Resume ID, title, thread index and launch time. A fork needs child metadata in a plain or zstd rollout. |
| Pi | Explicit full UUID after `--session` or `--session-id`. A fork parent is never a substitute for a missing child. |
| Hermes | A unique active lease matching the foreground PID or its descendant. |
| Antigravity | Open conversation presence lock via macOS libproc (requires cgo) or Linux procfs. Windows requires an explicit `--conversation` UUID or native record. |

On Windows, inspection reads process start time, ancestry and arguments,
using default storage locations. It cannot read per-process profile overrides.
Custom profiles, aliases and wrappers may need Rex's own
[trust rules](https://www.superlogical.com/rex/docs/customize/resume-rules).
A conversation switch without a corresponding title, process or native
resume event can leave a saved mapping stale. Run a fresh audit if in doubt.
A live lookup returns JSON for integrations with
`bront identify --session SESSION_ID --block BLOCK_ID`.

## Safety and state

The fallback types a command into the restored pane. Reserve `--apply` for
trusted local shells with no pending input, wrappers or external sandbox
requirements. Rex exposes the foreground process but cannot prove the prompt
is empty. A process can still change after the final check. Fallback runs
the standard agent command with its resume ID, using the new shell's
defaults. Antigravity's explicit sandbox flag is retained. Other launch
flags, permission overrides, credentials and shell setup are never replayed.
An unused Claude or Codex pane may reopen as a fresh agent.

Rex events trigger captures. A 90-second shutdown grace period retains
recently disappeared agents, so an intentional exit just before a restart
can also come back. Pending panes have a five-minute recovery window.
Reconnection after a lost server is bounded to five minutes. A changed
directory, occupied pane, duplicate session or unverifiable owner prevents
automatic dispatch. A durable per-pane marker precedes each write. A crash
or lost acknowledgement can require manual recovery because resending risks
launching twice. A dispatch marker records an attempt, never proof of success.

State includes local directories, IDs and dispatch outcomes in plaintext.
The store retains up to 20 prior snapshots alongside the current map,
restore ledger and append-only journal. Choose a private directory with
`--state-dir DIR` for each independently managed server. Defaults are
`~/Library/Application Support/bront/recovery` on macOS,
`$XDG_STATE_HOME/bront/recovery` (or `~/.local/state/bront/recovery`) on Linux
and `%AppData%\bront\recovery` on Windows. Use the same directory for each
command on that server.
