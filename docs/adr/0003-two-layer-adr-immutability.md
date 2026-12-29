# Two-layer ADR immutability with forward-only supersession

Once an ADR transitions from `draft` to `accepted`, embed a canonical SHA-256 `seal` and forbid any subsequent modification or deletion; supersession is recorded solely via `supersedes[]` on the newer ADR so accepted ADR files never need to be edited.

## Considered Options

- **Mutable ADR status headers (mark old ADR `superseded_by`)**: Forces editing historical files whenever decisions evolve, muddying Git blame and inviting silent edits to rationale.
- **Delete old ADRs on supersession (relying on Git history)**: Loses in-repo queryability, breaks graph edges from requirements and issues, and hides historical context from offline agents.
- **Embedded seal only (no Git check)**: Cannot stop someone from editing an accepted ADR and recomputing its seal, or deleting the file outright.

## Consequences

- `keel check` enforces Layer 1 (canonical content matches `seal`) locally without Git, and Layer 2 (no accepted ADR from the Git base ref is modified, re-sealed, or deleted) against `merge-base(HEAD, <default_branch>)` (or `HEAD` on the default branch, overridable via `--base`).
- Effective superseded status is computed by the index from incoming `supersedes` edges.
- Unmerged drafts accepted on a feature branch can still be amended before landing on the default branch, after which they are immutable forever.
