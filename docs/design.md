# Design decisions

## Rex integration

The installed Rex 1.1.0-preview.4 CLI and server executable reports Go 1.27.4 through `go version -m`. Its dependencies include gopher-lua and libghostty. That evidence covers this executable. Client implementations can differ.

Bront uses [Lua configuration](https://www.superlogical.com/rex/docs/customize/config), [actions](https://www.superlogical.com/rex/docs/customize/actions) and the [self-describing API](https://www.superlogical.com/rex/docs/automate/server-api). Rex also manages block plugins through `rex.plugin`. Bront operates existing terminal blocks, so it needs no custom block type. The Go command invokes the installed CLI with automatic startup disabled. No private Rex protocol or socket implementation is required.

The UI uses [Bubble Tea](https://github.com/charmbracelet/bubbletea) in the existing Go process. [Vaxis](https://github.com/rockorager/libvaxis) supports Zig on the target systems and includes fuzzy search examples. A separate Zig component would add another compiler and require an interface for passing search results and cancellation. The Go picker needs neither Zig nor fzf. Matching is literal, word-based or regex.

## SQL engine

A local comparison on an M4 Max used 52 synthetic buffers, each containing 2,000 build lines. A literal needle was appended to every fourth buffer. Timings below cover connection, schema and loading, then the median of 25 queries selecting the 13 matching IDs. The comparison used the Python bindings on the same data. It measures engine tradeoffs for this workload only.

| In-memory store | Setup and load | Median query |
| --- | ---: | ---: |
| DuckDB 2.0.1, four threads | 21.8 ms | 2.02 ms |
| SQLite 3.53.1, plain substring | 1.2 ms | 3.66 ms |
| SQLite FTS5, trigram | 77.3 ms | 0.057 ms |

Bront uses SQLite in memory with parameterized substring filters and Go line matching. The pure Go SQLite dependency is already required for Codex identity. It allows the same CGO-disabled build on all six target pairs. [DuckDB's Go bindings](https://github.com/duckdb/duckdb-go#linking-a-static-library) add a native toolchain and require additional Windows ARM64 setup. A long-lived index would change the tradeoff.

Run `go test -bench=BenchmarkQuery -benchmem ./internal/grep` to measure Bront's actual filter and preview on the same generated data. This includes returning matching lines and excludes terminal capture. The first local run took about 9 ms per query.

## Related projects

- [rex-goto](https://github.com/sfrieds3/rex-goto) offers fzf search over pane lines and agent transcripts, including multi-host scrollback.
- [rex-tracks](https://github.com/xeind/rex-tracks) combines Go with a Lua picker for session discovery, summaries and recovery.
- [RexAgentRestore](https://github.com/pattont/RexAgentRestore) audits coverage and defers to trusted [native records](https://www.superlogical.com/rex/docs/features/session-restore).
- [raptorpack](https://github.com/evgeny-golubev/raptorpack) includes a recovery extension named rex-resume.

Bront can be used alongside a preferred launcher, search picker or recovery tool. Disable overlapping features in setup and run only one fallback daemon. A future provider can supply named conversations without moving history collection or analysis into Bront.
