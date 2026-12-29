# Uniform creation-time IDs across all entities

Assign every record a creation-time ID of the form `<TYPE>-<YYYYMMDD>-<4-hex>` (`ISS-`, `ADR-`, `REQ-`, `TERM-`), storing exact RFC3339 `created_at` inside the YAML for sub-day ordering.

## Considered Options

- **Sequential ADR numbers (`ADR-0009-slug`) and readable slugs for `req`/`term`**: Causes numbering collisions across parallel Git worktrees and forces file renames (breaking links) when titles or term names evolve.
- **Dotted hierarchical child IDs (`epic.1`, `epic.2`)**: Collides when parallel worktrees add children to the same epic and breaks on reparenting.
- **Second-level timestamps (`YYYYMMDD-HHMMSS-<4-hex>`)**: Longer to read and cite (24+ chars) while `created_at` inside YAML already gives sub-second tie-breaking.

## Consequences

- Files naturally sort chronologically in `ls`, `git diff`, and directory listings with zero parallel-worktree collisions across all four entity types.
- Renaming a record's title or canonical term name never renames its file or invalidates references.
- Human-readable browsing relies on `keel list --tsv` (or top YAML fields) piped into `fzf` + `$EDITOR`.
