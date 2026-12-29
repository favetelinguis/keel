# 01: Repo scaffold, `keel init`, and CLI test harness

**What to build:** Establish the Go 1.27.5 (`CGO_ENABLED=0`) repository tooling modeled on `go-agent` (`mise` tasks, `.golangci.yml` v2 with `depguard` architectural layer rules, pre-commit hook), the root Cobra CLI entrypoint with a reusable `execCLI` temp-Git-repo test harness, and a working `keel init` command that scaffolds `.keel/` (default repository config, default policy config, and a `.gitignore` excluding the local **Index**) and prints a concise copy-paste `AGENTS.md` router snippet to stdout without modifying `AGENTS.md`.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] `go build ./...` builds a static `CGO_ENABLED=0` `keel` binary with Go 1.27.5 and minimal direct dependencies (`cobra`, `yaml.v3`, `modernc.org/sqlite`)
- [ ] `mise` configuration defines `build`, `test` (`gotestsum` with `-race`), `test-v`, `lint`, and `check` tasks, and `mise run check` passes green
- [ ] `.golangci.yml` v2 enforces standard Go checks, `gofmt`, and `depguard` boundaries preventing leaf domain/store/index packages from importing the CLI layer
- [ ] A pre-commit hook runs incremental `golangci-lint` and `go build ./...`
- [ ] Running `keel init` in an empty or existing Git repo creates `.keel/` with default config, default policy, and `.keel/.gitignore` ignoring `.keel/index.db*`, and prints a compact `AGENTS.md` router snippet without creating or altering `AGENTS.md`
- [ ] Running `keel init` when `.keel/` already exists fails safely without overwriting existing config or policy unless explicitly re-initialized
- [ ] Black-box CLI tests via `execCLI` verify `keel init` stdout, stderr, exit codes, and on-disk files in an isolated temp directory under `-race`
