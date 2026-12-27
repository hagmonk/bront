# Design decisions

## Rex integration

The installed Rex 1.1.0-preview.4 CLI and server executable reports Go 1.27.4 through `go version -m`. Its dependencies include gopher-lua and libghostty. That evidence covers this executable. Client implementations can differ.

Bront uses [Lua configuration](https://www.superlogical.com/rex/docs/customize/config), [actions](https://www.superlogical.com/rex/docs/customize/actions) and the [self-describing API](https://www.superlogical.com/rex/docs/automate/server-api). Rex also manages block plugins through `rex.plugin`. Bront operates existing terminal blocks, so it needs no custom block type. The Go command invokes the installed CLI with automatic startup disabled. No private Rex protocol or socket implementation is required.

The UI uses [Bubble Tea](https://github.com/charmbracelet/bubbletea) in the existing Go process. [Vaxis](https://github.com/rockorager/libvaxis) supports Zig on the target systems and includes fuzzy search examples. A separate Zig component would add another compiler and require an interface for passing search results and cancellation. The Go picker needs neither Zig nor fzf. Matching is literal, word-based or regex.

## Live search

The picker keeps an immutable snapshot in Go. Each source has its original text, a lowercase version for literal searches and byte offsets for line previews. Lowercasing can change UTF-8 byte lengths, so previews always use the original offsets. Already lowercase sources share both text and offsets. Memory grows with retained text and line count.

Each query scans the snapshot using up to four workers, bounded by available Go processors and pane count. Workers claim whole panes and write to separate slots in capture order. They check for cancellation between panes and every 128 lines. A single long line must finish matching before cancellation takes effect. The picker cancels old queries, serializes worker pools and rejects late answers. It counts every matching line and retains up to 24 candidates per pane for the list excerpt. Only the selected pane gets a complete occurrence index. Adjacent identical matches share a location range. List excerpts carry match offsets through whitespace normalization and path shortening. The preview keeps the captured text. The same matcher supplies field highlights, ranking evidence and occurrence positions. The picker accepts a program title from Rex only when the owner PID and name match the foreground process and its reported titles agree. See [interactive search](search.md#interactive-search) for the ranking rules.

Rex supplies a layout revision but no reliable per-pane scrollback revision in the reference API. On refresh, Bront reads all selected panes and compares each source with the last capture by full block ID and exact text. Unchanged screen and provider text reuse their offsets and lowercase text. Small metadata fields are rebuilt. Removed panes disappear. A failed provider batch contributes no conversation text. Bront keeps no persistent transcript index.

### Measurements

Local Apple M4 Max, 64 synthetic panes with 128-byte log lines, mean of five searches per case. The original scan benchmark includes counts and up to eight previews per pane. It excludes the picker ranking added later. The baseline used Bront's in-memory SQLite filter and Go line matcher at `790b1f5` with the same benchmark inputs. Capture, snapshot construction and rendering are excluded.

| Query | Go, 8 MiB | Go, 64 MiB | Go, 256 MiB | SQLite baseline, 256 MiB |
| --- | ---: | ---: | ---: | ---: |
| Rare term | 0.41 ms | 2.74 ms | 10.92 ms | 296.90 ms |
| Common term | 0.38 ms | 2.61 ms | 10.35 ms | 437.86 ms |
| Header term and quoted phrase | 0.63 ms | 4.60 ms | 18.24 ms | 759.89 ms |
| Case-sensitive regex | 0.50 ms | 3.67 ms | 14.60 ms | 108.63 ms |

At 256 MiB the common query allocated about 51 KB per search, down from 571 MB. These are cumulative allocations per operation. The snapshot itself also consumes memory. Indexing 256 MiB of already decoded mixed-case text took 314 ms and allocated another 303 MB. Comparing a fresh copy of identical text took 5.6 ms. Replacing one 4 MiB pane took 9.3 ms. These refresh measurements exclude Rex transport and JSON decoding.

With distinct-line ranking, the picker search took 12.6 ms for the 256 MiB common query with up to 24 excerpt candidates per pane. This excludes selected-pane occurrence indexing and rendering. Run `go test -run ^$ -bench BenchmarkRankedPicker -benchtime=5x -benchmem ./internal/grep` for this case.

Reproduce the Go measurements with `go test -run '^$' -bench 'Benchmark(Search|Index)$' -benchtime=5x -benchmem ./internal/grep`.

The scan cost grows roughly linearly with bytes and query terms on these inputs. Persistent history and analytical queries have different requirements and belong to a separate provider. [DuckDB's Go bindings](https://github.com/duckdb/duckdb-go#linking-a-static-library) would introduce native linking for the six release targets. The Go SQLite dependency remains for reading Codex identity records.

## Onboarding and distribution

[rex-workspaces](https://github.com/babarot/rex-workspaces) demonstrates a task before showing setup and includes an agent skill in its releases. [RexAgentRestore](https://github.com/pattont/RexAgentRestore) illustrates what changes after restart and provides a dedicated install command. [rex-tracks](https://github.com/xeind/rex-tracks) describes which actions appear in the palette after the Lua plugin loads.

Bront shows the same search in two terminal sizes. The [first run](../README.md) ends with a useful query. [Agents](agents.md) get a noninteractive path with version, checksum, machine-readable settings and verification steps. The [installer](configuration.md) keeps the Lua module and executable together. A palette action opens a terminal layer for Preferences. Rex prevents a running Lua key handler from reloading its own configuration, so the editor performs validation and reload in a separate process.

## Related projects

- [rex-goto](https://github.com/sfrieds3/rex-goto) offers fzf search over pane lines and agent transcripts, including multi-host scrollback.
- [rex-tracks](https://github.com/xeind/rex-tracks) combines Go with a Lua picker for session discovery, summaries and recovery.
- [RexAgentRestore](https://github.com/pattont/RexAgentRestore) audits coverage and defers to trusted [native records](https://www.superlogical.com/rex/docs/features/session-restore).
- [raptorpack](https://github.com/evgeny-golubev/raptorpack) includes a recovery extension named rex-resume.

Bront can be used alongside a preferred launcher, search picker or recovery tool. Disable overlapping features in setup and run only one fallback daemon. A future provider can supply named conversations without moving history collection or analysis into Bront.
