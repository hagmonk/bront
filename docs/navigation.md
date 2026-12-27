# Tab history and input order

The navigation and reorder modules work independently. Each installs actions in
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

`bront_back` and `bront_forward` walk distinct tabs across sessions on the
current server. Changing splits in a tab preserves the forward path.
Navigating to another tab outside the history actions starts a new trail.
Each client has its own trail, cleared on configuration reload or server restart.

Rex exposes history via `server.focus_history.reverse`, a call that changes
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

## Reorder

Supply the reorder module with explicit input bindings. For example, to rank
tabs by pressing Return and apply the order with a shortcut, use these options.

```lua
{ input_keys = { "enter" }, reorder_key = "ctrl+shift+o" }
```

`bront_reorder` moves recently used tabs to the front of the current session.
For each tab the newest observed press in any of its current panes wins.
Untouched tabs keep their previous relative order at the end. Sorting happens
on demand. Focus and the active tab remain unchanged. A failed or interrupted
sequence of moves may leave a partially sorted session. Running the action
again computes the remaining moves from the current layout.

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
