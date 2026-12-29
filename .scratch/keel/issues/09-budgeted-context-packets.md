# 09: Budgeted Context Packets (`keel context`)

**What to build:** Deliver `keel context`, which dynamically assembles a single deterministic, token-budgeted **Context Packet** for specific file paths (`--for`), an **Issue** (`--issue`), a **System** (`--system`), or code review (`--review`), combining matched **Requirements**, 1-line parent **ADR** rationales, and only the glossary **Terms** actually referenced in the packet — with zero manual `Issue → Knowledge` edges.

**Blocked by:** 03: Issue lifecycle, priority-free Triage States, and closure policy; 06: Living Requirements (`req`), symbol verification, and `keel affected`

**Status:** ready-for-agent

- [ ] `keel context --for <path>...` matches active **Requirements** in strict specificity order: (1) exact `implemented_by`/`verified_by` path matches, (2) `scope[]` glob matches ordered narrowest-first, (3) matching **System** `level: system` requirements
- [ ] `keel context --issue <id>` dynamically gathers relevant **Requirements** from the issue's `system`, synonym-expanded FTS5 matches over the issue text, and any explicit `REQ-`/`ADR-` IDs mentioned in the issue text without requiring stored `touches[]` links
- [ ] `keel context --system <sys>` returns active **Requirements** for that declared **System**
- [ ] `keel context --review` filters the packet specifically to `verification: review` standards and affected invariants so `/code-review` gets review-only standards without bloating implementation context
- [ ] Every **Context Packet** appends 1-line parent **ADR** rationale summaries reached via 1-hop `req.derived_from[]` and includes definitions strictly for **Terms** appearing in the assembled packet
- [ ] `--budget <tokens>` (default 1000) enforces a deterministic token cap by compacting lower-ranked **Requirements** to 1-line summaries and emitting an explicit truncation footer (`+N more omitted; run keel show <ID> or raise --budget`), verified by both focused unit tests and end-to-end `execCLI` tests
