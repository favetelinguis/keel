# Keel

Pre-production Git-native Go CLI unifying issue tracking, dependency-graph triage, and a typed repository knowledge base. Prefer clean breaking changes to schemas, CLI flags, and internals over backwards-compatibility shims or added ceremony.

- **Verify**: run `mise run check` before finishing any ticket.
- **Coding standards**: see `CODING_STANDARDS.md`.
- **Scope**: stay inside this repository; leave `go-agent` untouched.

## Agent skills

### Issue tracker

Local markdown files under `.scratch/<feature>/` (specs and one file per ticket). See `docs/agents/issue-tracker.md`.

### Triage labels

Default five canonical triage roles (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

<!-- keel:begin -->
## Knowledge, Issues & Documentation (Keel)

Store all project knowledge and work tracking in `.keel/` via `keel`. Keep the human-facing root `README.md`; never create internal Markdown docs (`docs/`, `GLOSSARY.md`, `CODING_STANDARDS.md`, `docs/adr/`, `.out-of-scope/`).

### Where things live

- **`keel` (`.keel/`)**: issues, domain **Terms**, **ADRs**, and **Requirements** (including research findings attached as issue comments with `sources[]`).
- **`.agents/skills/`**: procedural workflows, runbooks, and engineering skills (invoke `/ask-keel` to route).
- **Executable linters & CI**: mechanical style, import boundaries, and formatting rules.
- **Root `README.md`**: human-facing project overview and quickstart only.

### `keel` CLI recipes

```bash
# Load relevant requirements, ADRs, and domain terms before editing
keel context --for <path>
keel context --issue <id>

# Inspect work queues and dependency frontier
keel ready
keel triage
keel plan

# Search across issues, terms (including avoided synonyms), ADRs, and requirements
keel search <query>
keel list --type <issue|term|adr|req> --tsv
keel show <id>

# Create and update records
keel new --type issue --title "<title>" --triage needs-triage
keel new --type term --title "<term>" --avoid "<synonym>"
keel new --type adr --title "<decision>"
keel new --type req --title "<requirement>" --anchor "<path>::<symbol>"
keel update <id> --triage ready-for-agent
keel update <id> --accept          # seal an ADR
keel close <id> --reason "<why>"

# Verify store integrity, ADR seals, and requirement anchors
keel check
```
<!-- keel:end -->
