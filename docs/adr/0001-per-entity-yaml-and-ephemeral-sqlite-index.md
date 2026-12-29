# Per-entity canonical YAML store with ephemeral SQLite FTS5 index

Store each record as its own canonical YAML file under `.keel/<type>/`, and treat `.keel/index.db` as a gitignored local SQLite FTS5 cache rebuilt incrementally from file mtimes and hashes on every CLI run.

## Considered Options

- **Single JSONL file + manual sync (`beads_rust` pattern)**: Causes merge conflicts across parallel `wt` worktrees, unreadable multiline diffs, and requires `pre-start`/`post-merge` sync hooks to keep SQLite and JSONL aligned.
- **Pure YAML scanning without an index**: Avoids SQLite, but degrades full-text search, synonym matching, and graph traversal as repositories grow.
- **Tracked SQLite binary**: Unmergeable in Git and opaque in diffs.

## Consequences

- Zero sync commands and zero worktree hooks are required; every worktree transparently maintains its own local index.
- Every record change produces a clean, reviewable multiline Git diff with near-zero merge conflicts across parallel branches.
- The YAML files are the sole source of truth; deleting `.keel/index.db` is always safe and lossless.
