# Bront for Rex

Keep track of open terminals and agent conversations across [Rex](https://www.superlogical.com/rex) sessions. Enable just the features you use in [Bront Preferences](#make-it-yours).

- **[Search all panes](docs/search.md)** by conversation title, project, command or scrollback. Press **F2** to narrow results to likely prompts, output or visible thinking summaries.
- **[Launch or fork](docs/launch.md)** in a new split or tab. Run a shell command, start an agent or branch the current Pi, Hermes, Antigravity, Claude Code or Codex conversation.
- **[Go back and forward](docs/navigation.md#back-and-forward)** between distinct local tabs. From a remote session, use Rex’s history to return across hosts.
- **[Reveal the running command](docs/launch.md#reveal-running-command)** in a local or remote pane. See the foreground program and working directory, then reveal its arguments on demand.
- **[Reorder tabs](docs/navigation.md#reorder)** automatically. Press **Enter** in a pane to move its tab to the front of the session. Enable sorting separately on each Rex server.
- **[Close empty sessions](docs/navigation.md#close-empty-sessions)** after moving or closing tabs. Review the list and keep any sessions you still need.
- **[Check recovery coverage](docs/recovery.md)** before a restart. See which conversations Rex can resume and optionally set up fallback recovery.

![Bront searching nine Rex panes for KiCad. The symbol font conversation is first, with the original request and its surrounding lines visible.](docs/images/search.png)

The symbol font conversation has five matching lines. The build monitor has twelve. Bront puts the conversation first because its title and the original request match. Repeating a log line adds little weight.

[Download Bront](https://github.com/hagmonk/bront/releases/latest) · [Guide for agents](docs/agents.md) · [Preferences](#make-it-yours) · [Upgrade or remove](docs/configuration.md)

## Start here

1. **Download** the archive for the machine running your Rex **server**. On a Mac, choose `darwin-arm64` for Apple silicon or `darwin-amd64` for Intel. For Linux or Windows, choose `amd64` for an Intel or AMD processor, or `arm64` for Arm.
2. **Extract** the archive. With Rex running, open a terminal in the extracted folder. Run **`./bront install`** on Mac or Linux, or **`.\bront.exe install`** in PowerShell. Bront installs a matching copy of its executable and Lua module, checks the configuration and reloads Rex.
3. **Open the command palette** ([⌘⇧P on Mac](https://www.superlogical.com/rex/docs/reference/mac-actions)). Type **Bront** and choose **Search all panes**. Try a project name or a phrase from your last request.

Use **↑ ↓** to preview a different pane. **Ctrl+N** and **Ctrl+P** move between occurrences inside it. Press **Enter** to focus the live pane at its existing scroll position, or **Esc** to leave it alone.

## Make it yours

Open **Bront · Preferences** in the command palette. Click a row or press **Enter** to change it. **Ctrl+S** saves and reloads Rex. **Esc** cancels.

![Bront Preferences showing feature switches, search order and example Mac shortcuts](docs/images/preferences.png)

Start with the palette. The shortcuts above are examples you can add later. Leave a shortcut blank to keep the existing Rex binding. Turn off any feature another plugin already handles.

## When you remember the last line

Press **Ctrl+D** to change where the preview starts. **Ctrl+O** hides surrounding lines and **Ctrl+L** fits more results on screen. The same search on a narrower terminal puts the preview underneath.

![Compact search with newest occurrence selected and only matching lines in the preview](docs/images/occurrences.png)

[Search and ranking](docs/search.md) · [Configuration and troubleshooting](docs/configuration.md) · [CLI for agents](docs/agents.md) · [Design and related projects](docs/design.md) · [Build and release](docs/releasing.md)

Screenshots use synthetic panes in an isolated Rex server. Tested with Rex 1.1.0-preview.4, API revision 69.
