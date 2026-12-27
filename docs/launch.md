# Launch and fork

Use **Bront · Launch or fork in a split** or **Bront · Launch or fork in a tab** from the Rex palette. To bind Command-Return or Command-T, set `split_key = "cmd+enter"` or `tab_key = "cmd+t"` in the launch options. Both shortcuts replace Rex defaults. Omit either key to leave its default alone.

The [Rex picker](https://www.superlogical.com/rex/docs/customize/custom-ui) offers a fresh instance of the detected agent first, then a fork when available, a shell, and other agents. Only the conversation in the invoking pane can be forked. The other agents always start fresh. After creating a split or tab, Bront focuses the returned pane ID and queues selection of its window on the invoking client. The launch uses the source terminal's directory and the host's usual executable search path. Direct forks need a verified conversation ID from `bront identify`. Check that the configured binary is reachable by Rex if the direct option is missing. A foreground process change, a changed ID or a changed directory during selection cancels a direct fork.

| Program | Fork this conversation |
| --- | --- |
| [Pi](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/cli.md) | `pi --fork UUID` |
| [Claude Code](https://code.claude.com/docs/en/cli-reference) | `claude --fork-session --resume UUID` |
| [Codex](https://developers.openai.com/codex/cli/reference/) | `codex fork UUID` |
| [Hermes](https://github.com/NousResearch/hermes-agent/blob/main/apps/docs/content/en/reference/slash-commands.md) | Insert `/branch` in the source pane |
| [Antigravity](https://antigravity.google/docs/fork/) | Insert `/fork` in the source pane |

Hermes and Antigravity expose interactive, in-place forks. Select **Insert** only at an empty, idle agent prompt. It pastes the command at the cursor and leaves submission to you. Rex cannot verify that an interactive prompt is empty. Bront hides this choice while another program, such as an editor, runs in front of the agent. These two actions leave the conversation in the original pane and never open the same chat for concurrent writes.

## Permission prompts

`launch.yolo` defaults to `false`. To opt in, add `yolo = true` to the existing `launch` table in Rex's `init.lua`. Reload the configuration after changing it. Set it to `false` or remove it to return to normal agent defaults on subsequent launches.

| Agent | Added argument for fresh chats and direct forks |
| --- | --- |
| Codex | `--dangerously-bypass-approvals-and-sandbox` |
| Claude Code and Antigravity | `--dangerously-skip-permissions` |
| Hermes | `--yolo` |
| Pi | No built-in equivalent |

These options bypass permission prompts. [Codex also disables command sandboxing](https://developers.openai.com/codex/cli/reference/). Only opt in for isolated environments where the agent can safely act without confirmation. This setting applies to Bront's built-in tab and split launches. Existing processes, in-place forks, shells, custom programs and recovery keep their own permission settings.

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
