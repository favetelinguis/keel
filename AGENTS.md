# Keel

Pre-production Git-native Go CLI unifying issue tracking, dependency-graph triage, and a typed repository knowledge base. Prefer clean breaking changes to schemas, CLI flags, and internals over backwards-compatibility shims or added ceremony.

- **Verify**: run `mise run check` before finishing any issue.
- **Skills**: edit `skills/` (embedded via `go:embed`), then sync `.agents/skills/` with `go run ./cmd/keel install --force`.
- **Scope**: stay inside this repository; leave `go-agent` untouched.

<!-- keel:begin -->
## Knowledge, Issues & Documentation (Keel)

Store all project knowledge and work tracking in `.keel/` via `keel`; keep human-facing prose in root `README.md` only (no internal Markdown docs).

- **`.keel/` (`issue`, `term`, `adr`, `req`, `system`)**: load relevant **Requirements**, **ADRs**, and **Terms** before editing with `keel context --for <path>` or `keel context --issue <id>`, see ownership and cross-**System** contracts with `keel context --map`, and verify integrity with `keel check`.
- **`.agents/skills/`**: procedural workflows and engineering skills (invoke `/ask-keel` to route).
- **CLI discovery**: run `keel --help` or `keel <cmd> --help` for flags (`ready`, `triage`, `plan`, `list --tsv`, `search`, `show`, `new`, `update`, `close`, `affected`, `edit`).
<!-- keel:end -->
