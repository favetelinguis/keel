# 04: Issue DAG & workflow triage commands (`ready`, `triage`, `plan`)

**What to build:** Deliver priority-free dependency-graph triage and execution planning commands replacing `beads_viewer`'s workflow surface with deterministic oldest-first **Frontier** ordering, unblock counts, critical-path depth, parallel execution tracks, epic progress rollups, and cycle detection.

**Blocked by:** 03: Issue lifecycle, priority-free Triage States, and closure policy

**Status:** ready-for-agent

- [ ] `keel ready` returns the actionable **Frontier**: open, unassigned **Issues** with zero open `blocked_by` dependencies that are either `triage: ready-for-agent` or active discovery workflow items (non-triage-labeled), ordered oldest-first by `created_at`
- [ ] `keel ready` supports filtering by `--parent <id>`, `--system`, `--label`, `--all-triage`, `--limit`, `--tsv`, and `--json`
- [ ] `keel triage` outputs Matt's four attention buckets in oldest-first order: (1) `needs-triage`, (2) `needs-info` highlighting items with comment activity since the latest triage note, (3) `ready-for-agent` **Frontier** annotated with direct/transitive unblock count and critical-path depth, and (4) `ready-for-human`
- [ ] `keel triage --brief` prints a compact summary for small models, and `keel triage --next` returns the single highest-leverage next **Frontier** item deterministically
- [ ] `keel plan` groups open work into parallel execution tracks (independent branches safe for concurrent worktrees), supports `--blocked` (listing blocked issues with their open blockers), and `--epic <id>` (showing child completion rollup and frontier within that epic)
- [ ] Attempting to introduce a cycle via `--block-by` or `--parent` is rejected at write time, and any manually introduced cycle is detected and reported cleanly by graph commands
