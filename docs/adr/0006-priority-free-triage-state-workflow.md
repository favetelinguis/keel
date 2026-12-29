# Priority-free issue workflow driven by triage states and blocking DAG

Omit numeric priorities (`P0..P4`) completely; model issue readiness via a first-class mutually exclusive `triage` enum (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`, or omitted for discovery labels) and sequence actionable work strictly by blocking DAG, frontier eligibility, and oldest-first creation time.

## Considered Options

- **Numeric priorities `P0..P4` + free-form triage labels (`beads_rust` pattern)**: Priorities go stale or cluster at P1/P2, add noise to small-model decisions, and free-form labels allow conflicting states (e.g., both `needs-triage` and `ready-for-agent`).
- **Hardcode skill-specific kinds (`goal`, `map`, `wayfinder:*`) as core issue types**: Couples `keel` tightly to one skill pack instead of keeping workflow tags extensible via `labels[]` and policy config.

## Consequences

- Conflicting triage states are mechanically impossible, and policy prevents discovery items (`goal:brief`, `wayfinder:*`) from carrying triage states.
- `keel ready` and `keel triage` stay deterministic and fast without heuristic PageRank/HITS scoring, annotating frontier items with unblock counts and critical-path depth.
- Matches the exact workflow semantics of Matt Pocock's engineering skills without forcing numeric priority guesswork.
