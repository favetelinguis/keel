# 08: `keel check` verification suite & two-layer Git ADR immutability

**What to build:** Deliver the full `keel check [--base <ref>]` mechanical verification command that guarantees structural integrity, enforces two-layer **ADR** immutability against Git history, validates **Requirement** disk/symbol/glob anchors, and runs policy-configurable anti-drift lints across the **Store**.

**Blocked by:** 04: Issue DAG & workflow triage commands (`ready`, `triage`, `plan`); 06: Living Requirements (`req`), symbol verification, and `keel affected`

**Status:** ready-for-agent

- [ ] `keel check` validates every record in `.keel/` for valid YAML, schema conformance, brevity caps, unique IDs, valid edge targets, zero `parent`/`blocked_by` cycles, and **Triage State** invariants (`wontfix` requires `closed`; `non_triage_labels` forbid `triage`)
- [ ] **ADR** Layer 1 check verifies every `accepted` **ADR**'s canonical YAML matches its embedded `seal`, catching manual edits without needing Git
- [ ] **ADR** Layer 2 check compares against `--base <ref>` (defaulting to `merge-base(HEAD, <default_branch>)` on branches, `HEAD` on `<default_branch>`, and gracefully skipping Layer 2 on repos with zero commits), failing if any previously `accepted` **ADR** was modified, re-sealed, or deleted
- [ ] **Requirement** disk checks verify every `implemented_by[]` and `verified_by[]` path exists on disk, every optional `symbol` resolves via the symbol matcher, every `how` is non-empty, every `scope[]` glob matches ≥1 repo file, every active `req` has ≥1 `implemented_by` or `scope`, and every active `verification: automated` `req` has ≥1 `verified_by`
- [ ] Configurable policy checks (`error | warn | off` in `.keel/policy.yaml`) enforce: `superseded_adr_ref` (default `error` when an active `req.derived_from[]` points to a superseded **ADR**), `glossary_avoid` (default `error` when an `avoid[]` synonym appears in mutable `.keel/` records — skipping `term.avoid[]`, accepted **ADRs**, and never scanning source code), and `undefined_bold_term` (default `warn` for unknown `**Term**` mentions in `term`, `req`, or draft `adr`)
- [ ] `keel check` exits `0` when no errors exist (even with warnings), exits `1` on any error with actionable file/ID diagnostics and self-correcting hints, and is verified against real multi-commit and branched temp Git repos
