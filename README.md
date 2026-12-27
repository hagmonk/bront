# Bront

A configurable [Rex](https://www.superlogical.com/rex) extension for people who keep many terminals and agent conversations open. One Go binary supplies a Lua module, an interactive picker, and optional recovery commands. Each feature can run independently.

| Feature | What it does | Default |
| --- | --- | --- |
| [Search](docs/search.md) | Find a tab by text anywhere in its panes, preview matching lines and jump to the matching pane. | Palette |
| [Launch and fork](docs/launch.md) | Open a shell, a coding agent or a custom program in a split or tab. Fork supported conversations. | Palette |
| [History](docs/navigation.md) | Navigate between distinct tabs and sessions. Skip other splits in the same tab and closed destinations. | Palette |
| [Reorder](docs/navigation.md#reorder) | Sort this session's tabs by the last configured key pressed in any of their panes. | Off |
| [Recovery](docs/recovery.md) | Inspect native coverage and optionally recover missing agent sessions after a Rex server restart. | Off |

Bront is under development. The reference server is Rex 1.1.0-preview.4, API revision 69. Run it on the server host. No background service, global mouse handler, agent hook, or shortcut is installed on import.

## Try it

Use Go 1.27 and the Rex CLI. Build from the repository root. These commands write to a fresh directory outside the checkout.

```sh
dest=$(mktemp -d)
go build -trimpath -o "$dest/bront" ./cmd/bront
"$dest/bront" grep --words 'build "connection refused"'
"$dest/bront" recover audit
"$dest/bront" lua > "$dest/bront.lua"
```

On Windows, use PowerShell 7 with UTF-8 output.

```powershell
$dest = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
go build -trimpath -o "$dest/bront.exe" ./cmd/bront
& "$dest/bront.exe" lua | Set-Content -Encoding utf8NoBOM "$dest/bront.lua"
```

## Configure Rex

Keep the binary and generated Lua file in a directory you control. Add the following to [Rex's init.lua](https://www.superlogical.com/rex/docs/customize/config). Replace the directory with its absolute path. On Windows use a path such as `C:/Tools/bront` and the executable name `bront.exe`. Ensure Rex can find `rex` on PATH when running commands.

```lua
local dir = "/absolute/path/to/bront"
dofile(dir .. "/bront.lua").setup{
  binary = dir .. "/bront",
  grep = { key = "ctrl+b>/" },
  launch = { split_key = "cmd+enter", tab_key = "cmd+t", yolo = false },
  navigation = { back_key = "alt+cmd+[", forward_key = "alt+cmd+]" },
  reorder = { input_keys = { "enter" }, reorder_key = "ctrl+shift+o" },
  recover = true,
}
```

The example opts into macOS bindings. Choose different keys for other clients. Set any feature to `false` to omit its actions and bindings. Omit a shortcut to keep the action in the palette. For example, `launch = false` leaves an existing launcher alone. Use `reorder = false` to leave Return completely untouched. With reorder enabled, Return is the default observed key and passes through to the terminal. Rex exposes no general last-input timestamp.

Run `rex config check` before `rex config reload`. Update the binary and regenerate the Lua file together. Remove the setup call and reload to unregister Bront.

**Recovery is a separate opt-in.** The Lua option exposes the audit action only. Start `bront recover daemon` outside Rex to record fallback sessions. It prints plans by default. Only `--apply` permits shell input. Never run two fallback restorers for the same panes. Read [the limitations](docs/recovery.md) before enabling automatic recovery.

## Development

```sh
go vet ./...
go test -count=1 ./...
go test -race ./...
for suite in tests/*.lua internal/recovery/rexcli/*_test.lua; do lua "$suite" || exit 1; done
sh tests/scratch.sh
sh tests/mouse.sh
```

The scratch test requires a Unix host with Rex, jq, awk and a shell. It creates and restarts a disposable server on a private socket. It exercises the bundled configuration, chunked scrollback search, a simulated Pi session and the recovery plan. The mouse test also requires uv and an installed Python interpreter. It verifies native Rex clicks, wheel events and Kitty keyboard input on a separate private socket. The remaining tests require no Rex server.

See [design decisions and related projects](docs/design.md).
