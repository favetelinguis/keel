## Knowledge, Issues & Documentation (Keel)

Store all project knowledge and work in `.keel/` (`issue`, `term`, `adr`, `req`, `system`) via `keel`; keep human-facing prose in root `README.md` only.

**Design intent.** Knowledge records describe the agreed design, which may be ahead of implementation. **Issues** track delivery. A gap between design and code is not necessarily knowledge drift.

- **Orient first** (unfamiliar area or cross-cutting task): run `keel context --map` before browsing files to see active **Systems**, owned paths, and contracts.
- **Before editing** (known path, issue, or subsystem): load **Requirements**, **ADRs**, **Terms**, and 1-hop **System** contracts with `keel context --for <path>`, `keel context --issue <id>`, or `keel context --system <slug>`.
- **Find work or records**: run `keel ready` for unblocked issues and `keel search <query>` for synonym-aware lookup across `.keel/`.
- **Before finishing** (code or knowledge edits): use `keel affected` and `keel context --diff` to review knowledge drift alongside code; run `keel check` to validate the Store.
- **Workflows & CLI**: procedural workflows live in `.agents/skills/` (route via `/ask-keel`); discover other commands and flags with `keel --help` or `keel <cmd> --help`.
