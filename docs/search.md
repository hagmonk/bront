# Search

```sh
bront grep --pick
bront grep --session project --words 'build "connection refused"'
bront grep --json --regex 'timeout|refused'
bront grep --case-sensitive --context 2 'HTTP 409'
bront grep --panes-only 'migration'
```

Each invocation takes a fresh snapshot of placed terminal panes on the selected Rex server. The header contains session, tab, pane label, terminal title and working directory. Screen text includes retained scrollback. A full-screen application can hide the primary buffer. Results include the source and one-based line number. Repeated words on one line count as one matching line.

The default query is a case-insensitive literal. With `--words`, every term must occur in the same **pane**. Different terms can match different lines or sources. Single or double quotes group a phrase. Regex mode uses Go's regular expression syntax. CLI exit codes are 0 for matches, 1 for none, and 2 for errors including partial searches.

## Interactive search

Type words or quoted phrases, or start with `--regex`. The top line shows matching panes, matching lines and query time after capture. Each result includes a highlighted excerpt. Wide terminals show a side-by-side preview with source and line numbers. Narrow terminals stack the preview below the list.

**Best match** favors direct evidence over tool output alone. Within direct matches it compares the number of terms together on one line, then prefers pane names and paths, conversation text and terminal text in that order. Ties favor more whole-word lines, then more direct lines, then more total lines. An exact tie retains Rex order. Regex mode skips the whole-word comparison. A whole-word line has a standalone occurrence of each term found on that line. Repetitions on one line count once.

| Keys | Action |
| --- | --- |
| ↑ / ↓ | Select a pane |
| ← / → or Shift+Tab / Tab | Step through up to 24 of the strongest matching lines in this pane |
| Ctrl+T | Toggle between best match and most matching lines |
| Ctrl+R | Capture panes again and reuse unchanged text |
| Ctrl+U | Clear the query |
| Ctrl+S | Toggle tool output when a provider is configured |
| Enter / Esc | Jump to the selected pane or close search |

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
