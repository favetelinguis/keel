## Knowledge, Issues & Documentation (Keel)

Store all project knowledge and work in `.keel/` (`issue`, `term`, `adr`, `req`, `system`) via `keel`; keep human-facing prose in root `README.md` only.

- **Orient first** (unfamiliar area or cross-cutting task): run `keel context --map` before browsing files to see active **Systems**, owned paths, and contracts.
- **Before editing** (known path, issue, or subsystem): load **Requirements**, **ADRs**, **Terms**, and 1-hop **System** contracts with `keel context --for <path>`, `keel context --issue <id>`, or `keel context --system <slug>`.
- **Find work or records**: run `keel ready` for unblocked issues and `keel search <query>` for synonym-aware lookup across `.keel/`.
- **Before finishing** (after code or `.keel/` edits): run `keel affected` for impacted **Systems** and **Requirements**, and `keel check` to verify topology, membership, seals, and glossary rules.
- **Workflows & CLI**: procedural workflows live in `.agents/skills/` (route via `/ask-keel`); discover other commands and flags with `keel --help` or `keel <cmd> --help`.
