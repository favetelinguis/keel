# Keel

A lightweight, Git-native tool for humans and agents to design, understand, and evolve software together. Keel makes project knowledge structured, discoverable, and actionable where ordinary Markdown falls short.

Two equally important workflows:

- **Design first.** Model Systems, Terms, Requirements, and decisions before code exists. Implement the design incrementally through Issues.
- **Evolve existing software.** Capture knowledge as it emerges from existing code, new features, and design discussions.

Knowledge records express the current design intent, which may be ahead of implementation. Issues track the work needed to close that gap. Change the knowledge when the intent changes, not merely because the implementation is incomplete.

## Development

Pre-production Go CLI. Prefer clean breaking changes to schemas, CLI flags, and internals over backwards-compatibility shims or added ceremony.

- **Verify**: run `mise run check` before finishing any issue.
- **Tests**: exercise observable CLI behavior in external Go stdlib tests at `execCLI`, using real temporary Git repositories. Use narrow unit tests for dense logic such as Context Packet budgeting.
- **Writing**: load `writing-for-agents` before editing skills, steering, or knowledge records.
- **Skills**: edit `skills/` (embedded via `go:embed`), then sync `.agents/skills/` with `go run ./cmd/keel install --force`.
- **Scope**: stay inside this repository; leave `go-agent` untouched.

<!-- keel:begin -->
## Knowledge, Issues & Documentation (Keel)

Store all project knowledge and work in `.keel/` (`issue`, `term`, `adr`, `req`, `system`) via `keel`; keep human-facing prose in root `README.md` only.

**Design intent.** Knowledge records describe the agreed design, which may be ahead of implementation. **Issues** track delivery. A gap between design and code is not necessarily knowledge drift.

- **Orient first** (unfamiliar area or cross-cutting task): run `keel context --map` before browsing files to see active **Systems**, owned paths, and contracts.
- **Before editing** (known path, issue, or subsystem): load **Requirements**, **ADRs**, **Terms**, and 1-hop **System** contracts with `keel context --for <path>`, `keel context --issue <id>`, or `keel context --system <slug>`.
- **Find work or records**: run `keel ready` for unblocked issues and `keel search <query>` for synonym-aware lookup across `.keel/`.
- **Before finishing** (code or knowledge edits): use `keel affected` and `keel context --diff` to review knowledge drift alongside code; run `keel check` to validate the Store.
- **Workflows & CLI**: procedural workflows live in `.agents/skills/` (route via `/ask-keel`); discover other commands and flags with `keel --help` or `keel <cmd> --help`.
<!-- keel:end -->
