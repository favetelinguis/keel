# Build Keel in Go with pure-Go SQLite (CGO_ENABLED=0)

Implement `keel` in Go using `modernc.org/sqlite` (with FTS5 enabled) compiled with `CGO_ENABLED=0` so it distributes as a single static binary with no C toolchain dependency.

## Considered Options

- **Rust with bundled `rusqlite`**: Slightly faster cold start (~2ms vs ~8ms) and stronger sum types, but slower compile loops and heavier C cross-compilation setup.
- **Go with CGO `mattn/go-sqlite3`**: Slightly faster SQLite throughput, but breaks `CGO_ENABLED=0` static builds and complicates cross-platform distribution via `go install` and `mise`.

## Consequences

- Sub-second local rebuilds, trivial static cross-compilation, and alignment with the primary adopter (`go-agent`).
- All SQLite queries and FTS5 schemas must stay compatible with `modernc.org/sqlite`'s bundled SQLite build.
