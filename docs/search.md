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

The interactive picker uses word mode unless given `--regex`. Type to filter, use arrows to choose, Enter to jump and Esc to cancel. Ctrl+R rereads all selected panes and reuses the index for unchanged text. Typing during capture updates the pending query. A new query cancels the previous search. Enter is disabled until the current results are ready. Ctrl+S toggles tool context from a provider. The picker previews up to eight matching lines per pane. Use the CLI for complete output. The Rex action passes the originating client ID. On the command line use `--client ID` when the correct client is ambiguous.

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
