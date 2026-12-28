# Tab history, input order and session cleanup

Navigation, reorder and cleanup work independently. Each installs actions in
the Rex command palette when enabled. Bindings are optional. For example, the
navigation options can map Back and Forward to these shortcuts.

```lua
{ back_key = "alt+cmd+[", forward_key = "alt+cmd+]" }
```

Map mouse buttons 4 and 5 to the two shortcuts in the Rex profile of the mouse
driver or remapper. Use any unclaimed pair on Windows or Linux, such as
`alt+left` and `alt+right`. Rex documents
[keyboard bindings](https://www.superlogical.com/rex/docs/customize/keyboard-shortcuts).
No native side-button binding was found in the tested version. Bront does
not install a system mouse handler or change other applications.

## Back and Forward

**From a remote session**, Bront asks the desktop app to [navigate back or forward](https://www.superlogical.com/rex/docs/reference/mac-actions) through its history across hosts. If Back lands on the local machine, an immediate Forward uses that same history. The reverse trip works the same way. Rex can stop at other splits in the same tab. Its navigation actions have no option to skip them.

**On the local server**, Bront walks distinct tabs across sessions. Changing splits in a tab preserves the forward path. Clients without native navigation use this same behavior within the current server.
Navigating to another tab outside the history actions starts a new trail.
Each client has its own trail, cleared on configuration reload or server restart.

Rex exposes server history via `server.focus_history.reverse` (formerly
`focus_history.reverse`), a call that changes
focus. When it crosses another pane in an already visited tab, Bront restores
the remembered panes and queues just the destination for the app. A single
press examines up to 256 reverse steps. Another press can continue from the
saved cursor.

When returning to a saved stop, Bront resolves its full window ID again.
A transferred tab can now belong to a different session. A closed split leaves
the rest of the tab usable. A deleted tab or session removes that stop and the
same press continues to the next live stop. Failures unrelated to deletion
remain visible. The actions target an app client. From the CLI, select one
with `-C` when invoking client actions. Separate CLI connections have separate
client IDs, so use the app for a continuous history.

## Close empty sessions

Choose **Bront · Close empty sessions** in the Rex command palette. The [multi-select picker](https://www.superlogical.com/rex/docs/customize/custom-ui) starts with every eligible session checked. Uncheck any you want to keep. Choose **Close selected** (⌘Return on Mac) to confirm, or press **Esc** to cancel. Treat closing an empty session as permanent.

Bront considers only sessions on this server with zero tabs and zero blocks. A detached block can be running even if its session looks empty. A blank shell, a hidden layer or a non-terminal block also keeps its session.

Before closing each selected session, Bront rechecks its full ID, revision, label, windows and block list. Changed or unavailable sessions are skipped. Rex has separate block-list and destroy calls, so another client can still add a block between the final check and close. Avoid adding panes to selected sessions during cleanup.

**Session cleanup** in Preferences controls the palette action. It has no default shortcut and never runs automatically. In a manual Lua setup, set `cleanup = false` to hide it or `cleanup = {key = "ctrl+shift+e"}` to assign an unused shortcut.

## Reorder

Turn on **Reorder tabs** in **Bront · Preferences** and save. Each time you press **Enter** in a pane, its tab moves to the front of that session. Other tabs keep their relative order. Focus stays put. The tab order itself records recency, so normal use needs at most one move per key and no timer.

**Bront · Toggle automatic tab sorting** pauses or resumes sorting across the server. The optional **Toggle tab sorting** shortcut does the same. While paused, Bront still observes input for search. Resuming catches up the current session, then other sessions on their next observed input. To stop observing Enter altogether, turn off **Reorder tabs**. If search sorts by input, switch it to relevance or lines first.

Managed installs remember the mode across Rex reloads and restarts. Existing tab order stays in Rex. The in-memory input history used for search and catching up resets on reload.

### Remote sessions

Sorting runs on the Rex server that owns the session. If local tabs move but remote tabs stay put, check the host above the session in the sidebar. Each server has its own switch and pause state.

In a terminal **on that host**, [install Bront](../README.md#start-here) if needed, then enable or resume sorting with `./bront settings reorder=true` from the extracted directory. On Windows use `.\bront.exe settings reorder=true`. For a fresh Windows install dedicated to sorting, run these commands in PowerShell.

```powershell
.\bront.exe install
.\bront.exe settings search=false launch=false navigation=false cleanup=false inspect=false reorder=true
```

From the client machine, run `rex -S HOST keymap --json` with the server name from `rex hosts`. Look for an `enter` binding with action `client.key.forward` and a source ending in `bront.lua` plus a line number. A paused server still has the binding. Check `bront settings` on that host for `reorder_paused`. Sorting starts with the next Enter press.

### Custom input keys

Manual Lua setups can specify which keys count and an optional shortcut. A reload restores the configured starting mode. Set `paused = true` to start paused.

```lua
reorder = { input_keys = { "enter" }, reorder_key = "ctrl+shift+o" },
```

**Only the selected keys count.** Rex 1.1.0-preview.4 (API 69) exposes
`session.move_window` but no last-input timestamp on windows or blocks and
no general [input event](https://www.superlogical.com/rex/docs/reference/events).
An empty key list records nothing. The callback stores only the block ID and
a sequence number in memory and returns `false` so normal dispatch continues.
Input order is shared across clients of the server until configuration reload
or restart. The plugin never reads or replays the text of a key.

Use unclaimed keys. Rex can prioritize other shortcuts or block actions, and
a bound key requires a call to the Rex server. Binding every printable key
can add latency to interactive typing. Paste, mouse activity, tab focus and
program output do not count. A client that sends a matching `client.key`
programmatically can also advance the order.

The [Rex API](https://www.superlogical.com/rex/docs/automate/server-api)
on the installed server describes these capabilities with
`rex api describe client.key`, `rex api describe session.move_window` and
`rex api describe server.focus_history.reverse`.
