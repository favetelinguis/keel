# 03: Issue lifecycle, priority-free Triage States, and closure policy

**What to build:** Deliver full **Issue** creation, mutation, and closure workflows with zero numeric priorities, using a first-class mutually exclusive **Triage State**, structured `{text, done}` acceptance criteria, agent claiming, timestamped comments, dependency/provenance edges, and configurable closure policy gates.

**Blocked by:** 02: Core Store, ephemeral SQLite FTS5 Index, and `term` vertical slice

**Status:** ready-for-agent

- [ ] `keel new issue "Title" --kind <kind>` (supporting `epic | feature | bug | task | chore | spike`, `--parent`, `--system`, `--label`, `--triage`, `--template`) creates an **Issue** (`ISS-<YYYYMMDD>-<4-hex>`) defaulting to `status: open` and `triage: needs-triage` with no priority field
- [ ] `triage` is enforced as a single mutually exclusive enum (`needs-triage | needs-info | ready-for-agent | ready-for-human | wontfix`, or omitted for issues carrying configured `non_triage_labels` such as `wayfinder:*`); setting `triage` on a non-triage-labeled issue is rejected with a self-correcting error
- [ ] `keel update <id>` supports flat-flag mutations: `--status`, `--triage`, `--claim --actor <name>` (setting `status: in_progress` and `assignee`), `--check-ac <indices-or-substring>`, `--comment "<text>"`, `--add-label`/`--rm-label`, `--parent`, `--block-by`, and write-once provenance links (`--discovered-from`, `--duplicates`, `--caused-by`)
- [ ] Acceptance criteria are stored as structured `{text, done: bool}` YAML objects and rendered as `[ ]` / `[x]` in `keel show`
- [ ] `keel close <id> --reason "..."` enforces configured policy gates: all acceptance criteria marked `done`, minimum close-reason length (default 20 chars), and no open child issues under `parent`, with `--bypass` permitted only when policy sets `allow_bypass: true`
- [ ] `keel close <id> --wontfix --reason "..."` atomically sets `triage: wontfix` and `status: closed` (allowing closure of rejected enhancements without requiring AC satisfaction) so rejected work remains searchable in the **Store**
- [ ] `issue.description` supports up to 16 KB so full `/to-spec` specifications store cleanly via `apply -f -`, and `list`/`show`/`search` filter issues by `--status`, `--triage`, and `--label`
