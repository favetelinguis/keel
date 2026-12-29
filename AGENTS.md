# Keel

Pre-1.0 Git-native Go CLI unifying issue tracking, dependency-graph triage, and a typed repository knowledge base. Change schemas, CLI flags, and internals directly without backwards-compatibility shims.

## Context Pointers

- **Domain language** (`GLOSSARY.md`): read before naming types, flags, errors, or docs; use canonical terms and avoid listed synonyms.
- **Architectural decisions** (`docs/adr/`): read before touching storage, SQLite/CGO, IDs, triage states, graph edges, ADR sealing, or embedded skills.
- **Spec & tickets** (`.scratch/keel/spec.md`, `.scratch/keel/issues/`): read the spec and target ticket before implementing a slice.

## Conventions

- **Build**: Go 1.27.5 with `CGO_ENABLED=0` and pure-Go `modernc.org/sqlite` (FTS5). Keep direct dependencies minimal (`cobra`, `yaml.v3`, `modernc.org/sqlite`).
- **Verify**: Run `mise run check` (build, `golangci-lint`, and `-race` tests) and confirm green before finishing any ticket.
- **Tests**: Write external black-box tests (`package <pkg>_test`) using pure Go stdlib `testing` (custom `t.Helper()` helpers, table-driven subtests, no assertion frameworks). Test observable CLI behavior through the top-level `execCLI` seam against real temp Git repos; reserve narrow unit tests for combinatorial logic (symbol matcher, context budgeter).
- **Boundaries**: Keep leaf domain, Store, and Index packages decoupled from the CLI layer (enforced by `.golangci.yml` `depguard`).
- **Embedded skills**: Source embedded skills strictly from upstream MIT-licensed Matt Pocock skills (`vendor/matt`), preserving MIT copyright notices and `pr` credits.
- **Worktrees**: Use `wt` (Worktrunk) for all worktree operations.
- **Scope**: Stay strictly inside this repository; leave `go-agent` untouched.
