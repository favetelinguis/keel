# Coding Standards

Judgment-call standards for `keel` (mechanical checks live in `.golangci.yml` and `mise.toml`).

## Pre-Production Bias

- Prefer clean breaking changes to schemas, CLI flags, and internals over backwards-compatibility shims, deprecation layers, or migration ceremony.

## Dependencies

- Keep direct Go dependencies minimal: `github.com/spf13/cobra`, `gopkg.in/yaml.v3`, and `modernc.org/sqlite` (pure-Go, `CGO_ENABLED=0`).

## Tests

- Write external black-box tests (`package <pkg>_test`) using pure Go stdlib `testing` with custom `t.Helper()` helpers and table-driven `t.Run` subtests (no assertion frameworks).
- Test observable CLI behavior through the top-level `execCLI` seam against real temp Git repos.
- Reserve narrow unit tests for dense combinatorial logic (symbol matcher, context packet budgeter).

## Embedded Skills

- Source embedded skills strictly from upstream MIT-licensed Matt Pocock skills (`vendor/matt`), preserving MIT copyright notices and `pr` credits.
