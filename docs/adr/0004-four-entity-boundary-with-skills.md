# Four-entity Store scoped away from agent skills and linters

Restrict `.keel/` to four typed entities (`issue`, `term`, `adr`, `req`) and keep procedural runbooks, operational recipes, and tooling gotchas in project-local `.agents/skills/`, mechanical rules in executable linters, and minimal orientation in `AGENTS.md`.

## Considered Options

- **Seven-entity all-in-one KB (`+ brief`, `gotcha`, `source`)**: Overlaps with `.agents/skills/` (which coding agents are natively trained to discover and load progressively), risks turning `brief` into an unstructured prose dumping ground, and splits where agents look for workflows.
- **Keep `CODING_STANDARDS.md` and `.out-of-scope/*.md` as separate Markdown files**: Preserves drift between glossary vocabulary, review standards, and rejected work instead of verifying and querying them in one graph.

## Consequences

- `req` absorbs both high-level system implementation flows (previously stuffed into ADRs) and review-time standards (`verification: review`), with code-level traps stored in `req.dont[]` and citations in inline `sources[]`.
- Rejected enhancements live as closed `issue` records with `triage: wontfix`, eliminating `.out-of-scope/*.md`.
- `keel` stays complementary to the agent harness rather than duplicating skills or linters.
