# Keel

Pre-production Git-native Go CLI unifying issue tracking, dependency-graph triage, and a typed repository knowledge base. Prefer clean breaking changes to schemas, CLI flags, and internals over backwards-compatibility shims or added ceremony.

- **Verify**: run `mise run check` before finishing any issue.
- **Tests**: exercise observable CLI behavior in external Go stdlib tests at `execCLI`, using real temporary Git repositories. Use narrow unit tests for dense logic such as Context Packet budgeting.
- **Writing**: load `writing-for-agents` before editing skills, steering, or knowledge records.
- **Skills**: edit `skills/` (embedded via `go:embed`), then sync `.agents/skills/` with `go run ./cmd/keel install --force`.
- **Scope**: stay inside this repository; leave `go-agent` untouched.

<!-- keel:begin -->
## Knowledge, Issues & Documentation (Keel)

Store all project knowledge and work in `.keel/` (`issue`, `term`, `adr`, `req`, `system`) via `keel`; keep human-facing prose in root `README.md` only.

- **Orient first** (unfamiliar area or cross-cutting task): run `keel context --map` before browsing files to see active **Systems**, owned paths, and contracts.
- **Before editing** (known path, issue, or subsystem): load **Requirements**, **ADRs**, **Terms**, and 1-hop **System** contracts with `keel context --for <path>`, `keel context --issue <id>`, or `keel context --system <slug>`.
- **Find work or records**: run `keel ready` for unblocked issues and `keel search <query>` for synonym-aware lookup across `.keel/`.
- **Before finishing** (after code or `.keel/` edits): run `keel affected` for impacted **Systems** and **Requirements**, and `keel check` to verify topology, membership, seals, and glossary rules.
- **Workflows & CLI**: procedural workflows live in `.agents/skills/` (route via `/ask-keel`); discover other commands and flags with `keel --help` or `keel <cmd> --help`.
<!-- keel:end -->
