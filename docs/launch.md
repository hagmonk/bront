# Launch and fork

Use **Bront · Launch or fork in a split** or **Bront · Launch or fork in a tab** from the Rex palette. To bind Command-Return or Command-T, set `split_key = "cmd+enter"` or `tab_key = "cmd+t"` in the launch options. Both shortcuts replace Rex defaults. Omit either key to leave its default alone.

The [Rex picker](https://www.superlogical.com/rex/docs/customize/custom-ui) offers a fresh instance of the detected agent first, then a fork when available, a shell, and other agents. Only the conversation in the invoking pane can be forked. The other agents always start fresh. Rex.app selects the new tab by ID after the picker closes, even when tabs are sorted by recent input. Splits and clients without native tab selection use server-side pane focus. The launch uses the source terminal's directory and the host's usual executable search path. Direct forks need a verified conversation ID from `bront identify`. Check that the configured binary is reachable by Rex if the direct option is missing. A foreground process change, a changed ID or a changed directory during selection cancels a direct fork.

| Program | Fork this conversation |
| --- | --- |
| [Pi](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/cli.md) | `pi --fork UUID` |
| [Claude Code](https://code.claude.com/docs/en/cli-reference) | `claude --fork-session --resume UUID` |
| [Codex](https://developers.openai.com/codex/cli/reference/) | `codex fork UUID` |
| Hermes | Branch via ACP, then `hermes --resume CHILD_ID` |
| Antigravity | Branch via ACP, then `agy --conversation CHILD_ID` |

Hermes and Antigravity require a CLI with Agent Client Protocol (ACP) `session/fork` support and access to the source conversation. Bront asks the agent to branch the saved history, verifies that the returned ID differs from the parent, then opens the child in the requested split or tab. The original pane and its input stay untouched. An unfinished turn may be absent from the saved history.

If the agent cannot confirm an independent fork, Bront stops. After a timeout, check the agent's history before retrying to avoid creating a second fork. If Rex fails to create the pane after a successful branch, the error includes the child ID for manual recovery.

## Permission prompts

In **Bront · Preferences**, **Skip permissions** starts off. Enabling it requires confirmation. For manual Lua installations, `launch.yolo` defaults to `false`. To opt in, add `yolo = true` to the existing `launch` table in Rex's `init.lua`. Reload the configuration after changing it. Set it to `false` or remove it to return to normal agent defaults on subsequent launches.

| Agent | Added argument for fresh chats and direct forks |
| --- | --- |
| Codex | `--dangerously-bypass-approvals-and-sandbox` |
| Claude Code and Antigravity | `--dangerously-skip-permissions` |
| Hermes | `--yolo` |
| Pi | No built-in equivalent |

These options bypass permission prompts. [Codex also disables command sandboxing](https://developers.openai.com/codex/cli/reference/). Only opt in for isolated environments where the agent can safely act without confirmation. This setting applies to Bront's built-in tab and split launches. Existing processes, shells, custom programs and recovery keep their own permission settings.

## Run a command

Choose **Run command…** below **Shell** in either launcher. Type a single line and press **Enter**. **Esc** or an empty line cancels without opening anything.

Bront opens a focused interactive shell on the session host using the source pane’s working directory when available. Rex sends the line to that new shell as [initial input](https://www.superlogical.com/rex/docs/reference/lua). Quotes, pipes, aliases and variables follow the new shell’s rules. Its environment can differ from the original pane. The shell stays open after the command finishes. Normal shell history applies, so avoid typing secrets into the command line.

## Additional programs

Add entries to `programs` in the launch options. Each command is an argument list. A callback may return an argument list or `nil` to cancel. Supply the application's own fork command. A conversation fork normally shares the same working tree.

```lua
programs = {
  { title = "Git status", command = { "git", "status" } },
  {
    title = "Editor",
    command = { "nvim" },
    match = function(source) return source.foreground.name == "nvim" end,
    fork = function(source) return { "nvim", "--", source.cwd } end,
  },
},
```

This example opens an independent editor in the same directory. It leaves unsaved buffers in the source editor. Custom forks require a `match` predicate that identifies the source program. Bront checks it again before launching. A `command` entry remains available for a fresh start in any pane. Callbacks receive `foreground` (Rex process metadata), `cwd`, and, when known, `agent` and `id`. Keep command names fixed and validate dynamic arguments against the application's syntax.

## Reveal running command

Focus a terminal and choose **Bront · Reveal running command…** in the Rex palette. The title identifies the foreground program and PID. Select a script, executable or working directory to see the full path in a selectable field.

Choose **Reveal arguments…** to see the command line. Arguments can contain passwords or tokens. Avoid revealing them while sharing your screen. Use your usual copy shortcut to copy a selection. **Done** and **Esc** both discard edits. Bront never runs the displayed command.

Rex reports the live foreground process. At an idle prompt that means the shell. Bront checks that the same process is still in front before and after looking up arguments. The [session host](https://www.superlogical.com/rex/docs/reference/lua#where-lua-runs) runs a short-lived lookup using `ps` on macOS and Linux or PowerShell on Windows. Remote panes need no extra Bront installation for this lookup. Permissions and program changes can limit what the OS reports. The displayed line may omit original quoting, shell expansions or redirections.

The action has no default shortcut. Disable **Reveal command** in Preferences or set `inspect=false`. Manual Lua setups can use `inspect = {key = "ctrl+shift+i"}` with an unused shortcut.
