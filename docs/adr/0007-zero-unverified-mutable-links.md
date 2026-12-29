# Zero unverified mutable-to-mutable links in the Store

Forbid manual edges between mutable knowledge and work records (such as `issue.touches` or manual `term` links); store only edges that are immutable-targeted, execution-enforced, or mechanically verified against the filesystem, and derive all other relationships dynamically in the Index.

## Considered Options

- **Manual `issue.touches[]` links to `req`/`adr`/`term`**: Silently rot when requirements split, deprecate, or implementation touches different files, reintroducing the exact documentation drift `keel` exists to eliminate.
- **Store explicit `term` reference lists on every record**: Duplicates text mentions and drifts whenever prose is edited.

## Consequences

- Stored edges are strictly limited to: `adr.supersedes[] → adr` (immutable), `req.derived_from[] → adr` (immutable target; `keel check` alerts when a referenced ADR is superseded), `issue.parent` / `issue.blocked_by[]` (enforced by frontier and closure gates) plus write-once provenance (`discovered_from`, `duplicates`, `caused_by`), and `req.implemented_by[]` / `verified_by[]` / `scope[]` (verified on disk by `keel check`).
- `keel context --issue <ID>` assembles context dynamically from `system`, synonym-expanded FTS5 matches, explicit IDs mentioned in text, 1-hop `req.derived_from[] → adr`, and auto-extracted `**Term**` definitions.
- Every stored reference in `.keel/` is either frozen by immutability or actively policed by `keel check`.
