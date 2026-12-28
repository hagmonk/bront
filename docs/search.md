# Search

```sh
bront grep --pick
bront grep --scope input --words 'symbol font'
bront grep --session project --words 'build "connection refused"'
bront grep --json --regex 'timeout|refused'
bront grep --case-sensitive --context 2 'HTTP 409'
bront grep --panes-only 'migration'
```

Each invocation takes a fresh snapshot of placed terminal panes on the selected Rex server. The header contains the session, tab number, window name, pane label, terminal title and working directory. It also includes a program title when Rex reports one for the foreground process. Screen text includes retained scrollback. A full-screen application can hide the primary buffer. Results include the source and one-based line number. Repeated words on one line count as one matching line.

The default query is a case-insensitive literal. With `--words`, every term must occur in the same **pane**. Different terms can match different lines or sources. Single or double quotes group a phrase. Regex mode uses Go's regular expression syntax. CLI exit codes are 0 for matches, 1 for none, and 2 for errors including partial searches.

## Interactive search

Type words or quoted phrases, or start with `--regex`. The picker searches each name and path separately. A pane can match by name alone. **Lines** counts matching content lines, excluding metadata. **Occurrence** tracks individual matches across names, paths and content. For example, a matching title and two hits on one screen line give one matching line and three occurrences.

The heading leads with a matching title or window name when available. **Project** comes from a recognizable checkout in the working directory, falling back to the directory name. When at least three quarters of results share a project value, the list drops that column to make room for longer titles. The preview shows the working directory beneath the title. Paths found in output stay in the excerpt. A suffix such as `8.2` identifies the second split of tab 8 in Rex layer order. Results use a blank separator when the whole list fits with spacing. Narrow terminals stack the preview below the list.

By default the preview opens on the strongest matching field or excerpt. Lines appear in source order with a numbered gutter. Overlapping context is merged and gaps are marked with ⋯. Consecutive identical matches share a row marked ×N. Use the match keys to reach each occurrence, including repeats and multiple matches on a single line. The active occurrence is underlined and reversed. Bront preserves the text and indentation of the captured buffer, without replaying terminal escape sequences. Rex supplies no reliable timestamps for these lines.

### Find a prompt

Press **F2** or click **All text** beside the pane count. Press again to cycle through the filters without changing the query.

| Scope | What can match |
| --- | --- |
| All text | Scrollback, pane metadata and any configured conversation provider |
| Input | Likely user requests and recognizable shell commands |
| Output | Replies, tool results and other unclassified terminal lines |
| Thinking | Visible status or summary lines with markers such as `○ Thought for` |

![Bront filtering KiCad results to three prompts and a shell command](images/input.png)

In the example, **Input** narrows six panes to four. The library sync log disappears and the symbol font pane has one matching prompt. Surrounding context stays visible. Press **Ctrl+O** for matching lines alone.

These are estimates from visible scrollback. Unmarked input can end up in Output, and a program can print text that looks like a prompt. No keystrokes or hidden reasoning are collected. Headers and mixed-author provider records cannot satisfy a filtered query. All terms must occur within the selected scope, possibly on different lines. The CLI accepts `--scope all|input|output|thinking`.

The preview uses bold for likely input, regular weight for output and muted italics for visible thinking summaries. The opening occurrence follows the selected order. A stronger prompt matching more query terms can supply the list excerpt even when the newest or oldest line matches only part of the query.

### Mouse and ordering

Click a result to select it. Double-click it to focus the live pane. Click a highlighted occurrence to select it, or click the query to move the caret. The wheel over the list moves one pane at a time. Over the preview it scrolls the rendered text one row at a time without changing the selected match. The same regions work when stacked. Match navigation recenters the preview. Keyboard shortcuts in the footer are clickable.

Click the pane sort or the match order in the list heading to cycle them independently. Set persistent defaults under **Bront · Preferences → Search defaults**. For manual Lua installations, edit the existing `grep` options and reload the configuration.

```lua
grep = { key = "ctrl+b>/", sort = "relevance", order = "newest" },
```

- `order` controls the excerpt, opening occurrence and next-match direction. `best` (default) uses the ranking evidence. `newest` starts at the last matching occurrence in the screen and steps backward. `oldest` starts at the first and steps forward. Context always reads in the original line order. When no screen lines match, provider text or the matching metadata supplies the preview.
- `sort` orders panes by `relevance` (default), `lines`, `recent` or `oldest`. The last two use the last key observed by the optional reorder feature in each pane, typically Return. Unknown panes follow in relevance order. Observations start over on Rex configuration reload. The picker takes a snapshot of up to 12 KiB of recent block IDs when opened. No keystroke content is passed. Without observations the picker falls back to relevance and skips input sorting when cycling.
- The CLI accepts `bront grep --pick --order newest --sort relevance`. Input observations come from the Rex launcher. Rex supplies no timestamps for individual scrollback lines.

| Keys | Action |
| --- | --- |
| ← / → or Ctrl+B / Ctrl+F | Move by one character |
| Home / End or Ctrl+A / Ctrl+E | Move to the start or end |
| Option+← / → or Alt+B / Alt+F | Move by word |
| Option+Delete or Alt+Backspace | Cut the previous word |
| Ctrl+W | Cut the previous whitespace-delimited token |
| Alt+D | Cut the next word |
| Ctrl+U / Ctrl+K | Cut to the start or end |
| Ctrl+Y | Insert the last cut from this picker |
| F2 | Cycle All text, Input, Output and Thinking |
| ↑ / ↓ | Select a pane |
| Ctrl+N / Ctrl+P or F3 / Shift+F3 | Next / previous occurrence in the preview |
| Ctrl+O | Toggle context or matches only |
| Ctrl+L | Toggle compact or two-line results |
| Ctrl+T | Cycle pane sort, including observed input when available |
| Ctrl+D | Cycle best match, newest first and oldest first |
| PgUp / PgDn | Scroll the preview |
| Ctrl+R | Capture panes again and reuse unchanged text |
| Ctrl+E then Ctrl+U | Clear the entire query |
| Ctrl+S | Toggle tool output when a provider is configured |
| F1 | Show keys, ranking details, query time and diagnostics |
| Enter | Focus the live pane at its existing scroll position |
| Esc | Close help or dismiss search |

Tab and Shift+Tab leave the search unchanged. The floating picker also dismisses when Rex reports that focus moved to another pane or tab in the same session. A click that leaves Rex focus unchanged is invisible to the picker. Standalone `--pick` runs without this listener. The reference Rex API has no terminal action to scroll to a captured line.

**Relevance** favors direct matches over tool output alone, then more terms together on a line. At equal coverage, an exact program, terminal or window title comes first, followed by title words and prefixes, projects, other title fragments, directories and session or pane names. Matching requests precede commands and ordinary output. The earliest equally strong matching request supplies the excerpt, including when the match is on a wrapped line. For ties between requests, Bront counts distinct words of at least four characters from the conversation title within six words of the match on either side. This favors a request about the topic over a passing example.

Rex supplies plain text without author information. Prompt detection uses markers such as `›`, `❯` and Antigravity's `>`. Bront treats indented quotations as output. Numbered diff additions and deletions, tool tree markers and their indented continuations remain searchable and count toward **Lines**, but do not increase the count of distinct direct lines.

Distinct whole-word lines and distinct direct lines break ties, each capped at 256. Repeated lines lose ties, even when a leading clock or ISO timestamp changes. Raw line sorting includes all repetitions. Regex mode skips the word-boundary test.

Typing during capture updates the pending query. A new query cancels the previous search. Enter is disabled until current results are ready. The Rex action passes the originating client ID. On the command line use `--client ID` when the correct client is ambiguous.

Use the CLI without `--pick` for complete output in capture order.

## Optional conversation provider

Bront owns live terminal search. An external executable can supply conversation text for identified live panes, leaving transcript parsing, indexing, retention and history search outside Bront. No transcript provider is bundled. The picker and CLI work without one.

Set `grep = {provider = "/path/to/provider"}` or pass `--provider /path/to/provider`. Only configure a trusted local executable. It runs once per capture. It receives one JSON object per line on stdin, followed by EOF.

```json
{"block_id":"block:example","agent":"pi","id":"12345678-1234-1234-1234-123456789abc"}
```

Return one object per request in any order on stdout, then exit successfully. Return empty strings for an identified session with no available text.

```json
{"block_id":"block:example","agent":"pi","id":"12345678-1234-1234-1234-123456789abc","said":"user and assistant text","context":"tool calls and results"}
```

Missing, duplicate or unexpected identities and failed commands invalidate the provider batch. Screen results remain available with an incomplete-search warning. `--said` excludes provider context. It cannot remove tool text already visible in the terminal.

The search snapshot lives in memory for one invocation. Scrollback, provider content and CLI JSON can include sensitive information. Bront never sends screen text to the provider. The provider runs with the user's permissions and controls its own storage.
