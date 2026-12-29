## Knowledge, Issues & Documentation (Keel)

Store all project knowledge and work tracking in `.keel/` via `keel`; keep human-facing prose in root `README.md` only (no internal Markdown docs).

- **`.keel/` (`issue`, `term`, `adr`, `req`)**: load relevant **Requirements**, **ADRs**, and **Terms** before editing with `keel context --for <path>` or `keel context --issue <id>`, and verify integrity with `keel check`.
- **`.agents/skills/`**: procedural workflows and engineering skills (invoke `/ask-keel` to route).
- **CLI discovery**: run `keel --help` or `keel <cmd> --help` for flags (`ready`, `triage`, `plan`, `list --tsv`, `search`, `show`, `new`, `update`, `close`, `affected`, `edit`).
