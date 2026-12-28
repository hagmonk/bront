# Bront for agents

Use the noninteractive CLI on the machine that runs the intended Rex server. Keep session and block IDs explicit. A background agent's environment can refer to another pane.

## Install or upgrade

1. Check `rex version`, `rex --autostart=false config check --json` and `rex --autostart=false keymap --json`. Look for existing Bront actions and conflicting bindings. Leave manual configurations intact unless their owner requests migration.
2. Choose a release from [hagmonk/bront](https://github.com/hagmonk/bront/releases). Match the **server** OS (`darwin`, `linux`, `windows`) and CPU (`amd64` or `arm64`). Pin a tag. Download the archive and `SHA256SUMS` from that tag. Verify the archive before extracting into a fresh directory. Checksums detect damaged downloads. Authenticate the source separately.
3. Run the extracted executable's `version`, then `install`. Use `./bront` on Unix or `.\bront.exe` in PowerShell. Keep the executable path printed by the installer. Nothing is added to PATH.
4. Run `bront settings` and verify the returned JSON. Check that `rex --autostart=false keymap --json` includes `bront_preferences` and the requested actions with no new diagnostics. Do not open the palette or move focus as a test.

Here and below, substitute the full executable path for `bront`. The following is a download example for an Apple silicon Mac with GitHub CLI access.

```sh
set -e
tag=v0.3.1
name=bront-$tag-darwin-arm64
cd "$(mktemp -d)"
gh release download "$tag" --repo hagmonk/bront -p "$name.tar.gz" -p SHA256SUMS
grep -F "  $name.tar.gz" SHA256SUMS | shasum -a 256 -c -
tar -xzf "$name.tar.gz"
codesign --verify --strict "$name/bront"
"$name/bront" version
"$name/bront" install
```

## Change only requested settings

```sh
bront settings
bront settings order=newest sort=relevance 'search_key=ctrl+b>/'
bront settings search_key=
```

Each write updates the named fields together and prints the resulting settings. The last example clears the shortcut while keeping search in the palette. Quote key sequences to prevent shell redirection.

- Feature booleans take `true` or `false`. Defaults are `search=true launch=true navigation=true cleanup=true inspect=true reorder=false audit=false yolo=false`. Cleanup exposes a manual review action. `reorder=true` continuously moves the tab receiving Enter to the front of its session. Set `reorder_paused=true` to pause movement while retaining input tracking. The field is omitted when false. Setting `reorder` alone clears the pause. `reorder_key` toggles pause and resume. Audit only exposes the coverage check.
- `sort` accepts `relevance`, `lines`, `recent` or `oldest`. The last two require `reorder=true`. `order` accepts `best`, `newest` or `oldest`.
- Shortcuts are `search_key`, `split_key`, `tab_key`, `back_key`, `forward_key` and `reorder_key`. All start empty.
- Keep `yolo` unchanged unless explicitly requested. It bypasses supported agents' approval prompts and disables the Codex sandbox. A fork creates a persistent conversation. Never retry an ambiguous fork automatically.

## Inspect a terminal

Run `rex block call -s SESSION -b BLOCK process` with explicit IDs. For remote panes, add `-S HOST` after `rex`. Use `foreground` for the running program and `child` for the process Rex started. Rex withholds other arguments. The [interactive reveal action](launch.md#reveal-running-command) never returns arguments to the caller. Avoid recording secret-bearing command lines in reports.

## Preview empty sessions

With cleanup enabled, request the read-only list from the intended server.

```sh
rex --autostart=false api call client.action '{"action":"bront_close_empty","args":{"preview":true}}'
```

Read `result.count`, `result.sessions` and `result.skipped`. Each candidate includes the full session ID, label and revision. An empty collection may encode as `{}`. This snapshot can become stale. Use [Close empty sessions](navigation.md#close-empty-sessions) for interactive review and revalidation.

## Inspect panes

```sh
bront grep --session "$session_id" --json --words 'build "connection refused"'
bront identify --session "$session_id" --block "$block_id"
bront recover audit
```

Search exits 0 for matches, 1 for no match and 2 on error, including partial results. Search JSON can contain private scrollback. Scope queries narrowly and avoid copying transcripts into reports. A recovery audit is read-only. Automatic restore can type into terminals and requires explicit authorization.

Use [configuration and troubleshooting](configuration.md) for manual setup or removal. [Search](search.md) describes query modes and [recovery](recovery.md) describes ownership and restart behavior.
