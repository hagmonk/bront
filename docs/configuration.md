# Configuration and troubleshooting

## Where are the settings?

Open the [Rex command palette](https://www.superlogical.com/rex/docs/reference/mac-actions) and choose **Bront · Preferences**. You can also run `./bront preferences` from the extracted release. Choose a row, press Enter to change it and save with Ctrl+S. For shortcuts, type [Rex key syntax](https://www.superlogical.com/rex/docs/customize/keyboard-shortcuts) such as `ctrl+b>/`, then press Enter. An empty shortcut clears the binding. Check existing bindings before assigning a key.

Preferences are per Rex server. A reload resets tab history and observed input order. **Skip permissions** affects future [agent launches and forks](launch.md#permission-prompts). Leave it off unless you intend to bypass approval prompts and, in Codex, sandboxing.

Rex currently documents [configuration through Lua](https://www.superlogical.com/rex/docs/customize/config) and [palette actions](https://www.superlogical.com/rex/docs/customize/actions). Its [Mac Settings](https://www.superlogical.com/rex/docs/reference/mac-settings) have no documented extension point for a Bront page.

## Upgrade or remove

- **Upgrade** by extracting a new release and running its `./bront install` again. On Windows use `.\bront.exe install`. Existing settings carry over. Keep the previous release for rollback.
- **Roll back** by running the previous release's installer. Check the output of `bront settings` and `rex keymap` after switching.
- **Remove** with `./bront uninstall`. This removes the managed section and reloads Rex. Executables, backups and recovery data stay on disk. Any separately installed recovery process has its own lifecycle.

The installer copies the binary and its embedded Lua module into a versioned directory under `bront/` beside the active `init.lua`. It keeps the original config as a backup on first installation and prints its path. The marked section holds settings and the path to the matching copy. Keep other customizations outside that section. No shell startup file or global PATH is changed.

## Something went wrong

- **No Bront actions** — confirm that the Rex CLI is on PATH, the server is running locally and `rex config check --json` reports the intended file. For custom paths set `REX_CONFIG` consistently for the server and CLI. Install on each server where you want Bront.
- **Fork is missing** — check the subtitle under the current agent. Bront needs a verified conversation ID. If lookup fails, rerun `./bront install` from a terminal where `rex version` works. The installer records that CLI path for actions, even if Rex started with a smaller PATH. Reinstall after moving the CLI.
- **Shortcut has no effect** — check `rex keymap` for conflicts, including client shortcuts. Leave the field blank if another plugin owns it.
- **Changed file** — reopen Preferences after any other edits. Bront checks a candidate with `rex config check` before replacing the file and attempts rollback on reload failure. After an interrupted write, inspect the config and any backup. Only remove a leftover `init.lua.bront-lock` directory after confirming no update is running.
- **Manual setup detected** — save your existing setup and remove only that call before running the installer. Reapply desired options in Preferences or with [the CLI](agents.md). Keep manual setup if you need custom callbacks, a transcript provider, custom input keys or a symlinked config.

## Manual Lua setup

For advanced setups, keep the executable and bundled `bront.lua` together in a permanent directory. Put this in the server's [init.lua](https://www.superlogical.com/rex/docs/customize/config) and change the path. Use forward slashes and `bront.exe` on Windows.

```lua
local dir = "/absolute/path/to/bront"
dofile(dir .. "/bront.lua").setup{
  binary = dir .. "/bront",
  -- rex_cli = "/absolute/path/to/rex",  -- if the server cannot find rex
  grep = { key = "ctrl+b>/", sort = "relevance", order = "newest" },
  launch = { split_key = "cmd+enter", tab_key = "cmd+t", yolo = false },
  navigation = { back_key = "alt+cmd+[", forward_key = "alt+cmd+]" },
  reorder = false,
  recover = false,
}
```

This example replaces Mac shortcuts. Set a feature to `false` to omit it or remove its shortcut to leave a palette action. Run `rex config check` followed by `rex config reload`. Manual setup leaves settings under Lua control and omits the Preferences editor. To uninstall, remove the setup call and reload.
