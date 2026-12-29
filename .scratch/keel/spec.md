# Keel: Git-Native Typed Issue Tracker & Knowledge-Base CLI

Status: ready-for-agent

## Problem Statement

Developers and coding agents working in Git repositories currently juggle fragmented, drift-prone tools and prose files:

- **Scattered, unverified Markdown docs** (`GLOSSARY.md`, `CODING_STANDARDS.md`, `docs/adr/`, `.out-of-scope/`, and ad-hoc `docs/*.md`) silently rot as code evolves. Retired terms linger in standards, living implementation flows pile up inside historical ADRs that should be immutable, and there is no mechanical check linking documented behavior to real source files and tests.
- **Single-file JSONL issue trackers and manual DB syncs** (`beads_rust` + `beads_viewer`) cause merge conflicts across parallel Git worktrees, produce unreadable multiline diffs, require worktree sync hooks, clutter repos with sidecar files, and force noisy numeric priorities (`P0..P4`) and fragile mutually exclusive triage labels that small models get wrong.
- **Context overload for small, cheap models**: agents either ingest huge Markdown files or raw minified JSON dumps, or miss critical invariants, system flows, and canonical terms for the exact files they are editing.
- **Friction between docs, skills, and repo setup**: there is no self-contained binary that gives any repository both a drift-proof work/knowledge CLI and the matching agent engineering skills and documentation-steering rules out of the box.

## Solution

Build **Keel** (`keel`), a self-contained, zero-CGO Go static CLI that unifies issue tracking, dependency-graph triage, and a mechanically verified repository knowledge base in a single Git-tracked **Store** (`.keel/`):

- **Per-entity canonical YAML + ephemeral SQLite FTS5 Index**: one canonical YAML file per record under `.keel/`, paired with a gitignored local **Index** (`.keel/index.db`) rebuilt incrementally from file mtimes and hashes on every CLI run — zero sync commands, zero worktree hooks, clean Git diffs, and near-zero merge conflicts.
- **Four sharply scoped entities** that complement rather than duplicate project-local `.agents/skills/` and executable linters: **Issue**, **Term**, **ADR**, and **Requirement**.
- **Anti-drift enforcement**: two-layer immutable **ADR** sealing (canonical SHA-256 **Seal** + Git base-ref verification), zero unverified mutable-to-mutable edges, filesystem and symbol verification for **Requirement** anchors, superseded-ADR alarms on active **Requirements**, and in-store glossary `avoid[]` linting.
- **Priority-free workflow**: first-class mutually exclusive **Triage State** (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`, or omitted for discovery workflows) sequenced by blocking DAG and oldest-first **Frontier** ordering with unblock-count and critical-path insights.
- **Pure Unix CLI for humans and small models**: flat verbs, `--tsv` for `fzf` + `$EDITOR` (`visudo`-style validated `edit`), stdin YAML (`apply -f -`), flat-flag `update`, and budget-capped **Context Packets** (`keel context --for`, `--issue`, `--system`, `--review`).
- **Self-contained embedded engineering skills & steering**: embeds adapted upstream MIT-licensed Matt Pocock engineering skills and a `writing-for-agents` zero-Markdown `AGENTS.md` steering template via Go compile-time embedding, installable into any repo with `keel install`, plus a clear human-facing root `README.md`.

## User Stories

### Repository Initialization & Self-Contained Installation

1. As a developer, I want to run `keel init` in a Git repository, so that `.keel/` is scaffolded with default configuration, policy, and a `.gitignore` excluding the local **Index**.
2. As a developer, I want `keel init` to print a compact `AGENTS.md` router snippet without overwriting my existing `AGENTS.md`, so that I stay in control of repo-specific agent instructions.
3. As a developer, I want to run `keel install` (or `keel init --install`), so that `keel`'s embedded Matt Pocock engineering skills are installed into `.agents/skills/` using canonical short names (`ask-keel` replacing `ask-matt`).
4. As a developer, I want `keel install --global`, so that I can install the embedded skills into `~/.agents/skills/` when I prefer global skill installation.
5. As a developer, I want `keel install` to skip locally modified skill files unless `--force` is passed, so that intentional customizations are never silently overwritten.
6. As a developer, I want `keel install` to idempotently insert or update a marker-fenced (`<!-- keel:begin -->` ... `<!-- keel:end -->`) zero-Markdown documentation steering block in `AGENTS.md` (creating `AGENTS.md` if absent and preserving everything outside the markers, with `--no-agents-md` to skip), so that agents reliably use `keel` instead of creating internal Markdown docs while leaving the human-facing root `README.md` intact.
7. As a human adopter discovering `keel`, I want a clear root `README.md` explaining why `keel` exists, what problems it solves, its four-layer documentation philosophy, quickstart commands, and `fzf` + `$EDITOR` recipes, so that I can evaluate and adopt the tool quickly.

### Store, Index & Worktree Safety

8. As a developer using parallel Git worktrees, I want every record stored in its own canonical YAML file with a uniform creation-time ID (`<TYPE>-<YYYYMMDD>-<4-hex>`), so that parallel branches never collide on sequential numbers or dotted child IDs and files sort chronologically in `ls` and `git diff`.
9. As a developer, I want renaming a **Term**'s canonical name or a **Requirement**'s title to never rename its file or break IDs, so that references stay stable over time.
10. As a developer using parallel Git worktrees, I want the local SQLite FTS5 **Index** to rebuild incrementally and transparently on every CLI invocation from YAML file mtimes and hashes, so that I never run manual sync commands or maintain worktree hooks.
11. As a developer, I want deleting `.keel/index.db` to be completely safe and lossless, so that the YAML files in the **Store** remain the single source of truth.
12. As a developer in a multi-subsystem repo, I want to declare valid **Systems** in repository config and filter any query by `--system`, while small single-context repos can omit **Systems** entirely, so that scoping stays optional and flat.

### Issue Tracking, Triage States & Dependency-Graph Workflow

13. As a maintainer, I want to capture new **Issues** with flat flags (`keel new issue "Title" --kind task`), starter YAML templates (`keel new issue --template`), or interactive editing (`--edit`), so that both humans and small models can create valid issues with zero friction.
14. As a maintainer, I want newly created standard **Issues** to default to `status: open` and `triage: needs-triage` with no numeric priorities, so that triage starts from a single clean queue without stale `P0..P4` noise.
15. As a maintainer, I want `triage` to be a first-class mutually exclusive enum (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`, or omitted for discovery labels such as `wayfinder:*`), so that conflicting triage states are mechanically impossible.
16. As a maintainer running discovery workflows (`wayfinder:map`, `wayfinder:*`), I want `keel` policy to forbid setting a **Triage State** on issues carrying configured non-triage labels, so that discovery maps and decision tickets stay cleanly separated from the implementation triage queue.
17. As a maintainer rejecting an out-of-scope enhancement, I want `keel close <id> --wontfix --reason "..."` to set `triage: wontfix` and `status: closed` in one step, so that rejected decisions remain searchable in the **Store** and replace separate `.out-of-scope/*.md` files.
18. As a maintainer or agent, I want structured `{text, done}` acceptance criteria on **Issues** and `keel update <id> --check-ac 1,2` or `--check-ac "<substring>"`, so that acceptance criteria are ticked reliably without brittle Markdown checkbox parsing.
19. As a coding agent, I want `keel update <id> --claim --actor "$AGENT_NAME"` to set `status: in_progress` and `assignee`, and `--comment "..."` to append timestamped comments (such as Agent Briefs or Triage Notes), so that parallel agents coordinate cleanly.
20. As a maintainer, I want `keel close <id> --reason "..."` to enforce configurable closure gates (all acceptance criteria satisfied, minimum close-reason length, and no open child issues under `parent`), with an explicit `--bypass` escape hatch when policy permits, so that incomplete work is not silently closed.
21. As a developer or agent, I want `keel ready` to return the actionable **Frontier** (open, unblocked, unassigned `ready-for-agent` issues plus active unblocked discovery frontier items), ordered oldest-first by creation time and filterable by `--parent`, `--system`, `--label`, or `--all-triage`, so that I immediately know what can be picked up next.
22. As a maintainer, I want `keel triage` (with `--brief` and `--next`) to display the exact triage attention buckets (`needs-triage`, `needs-info` with activity since the latest triage note, `ready-for-agent` **Frontier** annotated with unblock count and critical-path depth, and `ready-for-human`), so that triage and bottleneck spotting take one command.
23. As a developer planning parallel agent runs, I want `keel plan` (with `--epic <id>` and `--blocked`) to show parallel execution tracks, blocked chains, and epic completion rollups, so that independent worktrees can run without stepping on each other.
24. As a maintainer, I want write-once historical provenance edges (`discovered_from`, `duplicates`, `caused_by`) alongside active `parent` and `blocked_by` DAG edges, so that issue lineage is preserved without creating mutable maintenance burden.

### Domain Vocabulary (`Term`) & Synonym-Aware Search

25. As a domain modeler, I want to store canonical **Terms** with concise definitions (≤280 chars, bolding related `**Terms**`) and explicit `avoid[]` synonyms, so that the repository shares one unambiguous vocabulary.
26. As a small coding model searching for a retired or avoided word, I want `keel search <query>` to index `term.avoid[]` synonyms in FTS5 and steer me directly to the canonical **Term** and matching records, so that outdated wording never hides relevant truth.
27. As a user running `keel show <term-name>`, I want convenience resolution by canonical **Term** name in addition to `TERM-...` ID, so that checking a definition is effortless.
28. As a maintainer, I want `keel check` to flag any `avoid[]` synonym appearing in mutable `.keel/` records (skipping `term.avoid[]` itself, immutable accepted **ADRs**, and source code files) and warn on undefined bolded `**Terms**`, so that glossary drift is caught mechanically without false positives on third-party code identifiers.

### Immutable Architectural Decision Records (`ADR`)

29. As an architect, I want to draft **ADRs** (`status: draft`) capturing concise decision rationale, considered options, consequences, and inline `sources[]`, and edit them freely until ready.
30. As an architect, I want `keel update <id> --accept` to transition an **ADR** from `draft` to `accepted`, record `accepted_at`, and embed a canonical-YAML SHA-256 **Seal**, so that accepted decisions are cryptographically tamper-evident.
31. As a maintainer, I want `keel edit` and `keel apply` to refuse any mutation to an `accepted` **ADR** with a clear self-correcting hint telling me to create a new **ADR** with `supersedes: [<old-id>]`, so that historical decisions stay immutable and old files never need editing.
32. As a maintainer, I want the **Index** to compute effective superseded status from incoming `supersedes[]` edges and surface it in `keel list` and `keel show`, so that readers immediately see when an **ADR** has been replaced.
33. As a maintainer running `keel check` locally or in CI, I want two-layer **ADR** immutability verification — Layer 1 validating every accepted **ADR**'s canonical content against its embedded **Seal**, and Layer 2 comparing against a Git base ref (`--base <ref>`, defaulting to `merge-base(HEAD, <default_branch>)` on branches or `HEAD` on the default branch) to reject any modification, re-sealing, or deletion of previously accepted **ADRs**.

### Living System Flows, Invariants & Review Standards (`Requirement`)

34. As a developer, I want **Requirements** with `level: system` to capture high-level subsystem architecture and important ordered implementation flows (`summary`, `flow[]`, `must[]`, `dont[]`) anchored to real code and tests, so that living behavior no longer bloats immutable **ADRs**.
35. As a developer, I want **Requirements** with `level: invariant` and `verification: review` to hold judgment-call coding standards anchored via `scope[]` file/directory globs without requiring fake test links, so that review-time standards replace `CODING_STANDARDS.md` and stay tied to the codebase.
36. As a developer, I want active `verification: automated` **Requirements** to require at least one `verified_by[]` entry (pointing to a test file or external check script) and every active **Requirement** to have at least one `implemented_by[]` entry or `scope[]` glob, so that living contracts stay grounded in real files.
37. As a maintainer, I want `keel check` to verify every `implemented_by[]` and `verified_by[]` file path exists on disk, every optional `symbol` exists in that file (using lightweight language-aware regex matching across Go, Rust, TypeScript/JavaScript, Python, Kotlin/Java, SQL, and Bash with word-boundary fallback), every `how` explanation is non-empty, and every `scope[]` glob matches at least one real file.
38. As a maintainer, I want `keel check` to flag any active **Requirement** whose `derived_from[]` points to a superseded **ADR** (configurable `error | warn | off`, defaulting to `error`), so that architectural changes immediately surface living requirements needing review.
39. As a developer or code reviewer, I want `keel affected [--base <ref>]` to inspect `git diff --name-only` and list every **Requirement** whose `implemented_by[]`, `verified_by[]`, or `scope[]` overlaps the changed files, so that I know which system flows and invariants my diff may affect.

### Budgeted Context Packets, Unix Composability & Small-Model Ergonomics

40. As a small coding model editing files, I want `keel context --for <path>...` (with `--budget 1000` default) to return a single pre-assembled **Context Packet** ranked deterministically (exact-path **Requirements** → narrowest `scope[]` glob **Requirements** → **System**-level **Requirements** → 1-line parent **ADR** rationales → definitions only for **Terms** appearing in the packet), so that I get exact behavioral truth in one call without blowing my context window.
41. As a coding agent starting an **Issue**, I want `keel context --issue <ID>` to dynamically assemble relevant **Requirements**, parent **ADRs**, and **Terms** from the issue's `system`, synonym-expanded FTS5 matches, and explicit IDs mentioned in the issue text — with zero manual `Issue → Knowledge` links to maintain.
42. As a code reviewer running `/code-review`, I want `keel context --for <path>... --review` to filter specifically to `verification: review` standards and affected invariants, so that implementation context stays lean while code review gets every judgment-call standard.
43. As a small coding model hitting the token budget, I want lower-ranked **Requirements** in a **Context Packet** to compact gracefully to 1-line summaries with an explicit truncation footer (`+N more omitted; run keel show <ID> or raise --budget`), so that high-priority rules are never cut off mid-sentence.
44. As a terminal user composing `fzf` + `$EDITOR`, I want `keel list --tsv` (stable `id\ttype\tstatus\tmeta\tsystem\ttitle` columns), `keel show <id> --color=always` for `fzf --preview`, `keel show <id> --path`, and `keel edit <id>` (`visudo`-style `$EDITOR` round-trip that validates YAML, schema, caps, and immutability before writing and re-opens on error).
45. As a small coding model writing structured records, I want `keel apply -f -` to accept validated canonical YAML on stdin (supporting create or update without nested JSON shell flags), paired with `keel new <type> --template`, fuzzy "did you mean?" ID errors, clean `stdout`/`stderr` separation, predictable exit codes, and 1-line `NEXT:` workflow footers.

### Embedded Engineering Skills

46. As an agent user, I want the 22 embedded upstream MIT-licensed Matt Pocock engineering and supporting skills (`ask-keel`, `grill-with-docs`, `wayfinder`, `triage`, `to-spec`, `to-tickets`, `implement`, `implement-spec`, `tdd`, `code-review`, `pr`, `retro`, `improve-codebase-architecture`, `codebase-design`, `diagnosing-bugs`, `prototype`, `research`, `domain-modeling`, `grilling`, `writing-for-agents`, `handoff`, `wait-what`) adapted so every tracker, glossary, ADR, standards, and research touchpoint uses `keel` natively and never creates internal Markdown docs in the target repo.
47. As an open-source steward, I want the embedded skills stored as standard reviewable Markdown in the `keel` repository with full MIT copyright attribution (`NOTICE` and `pr` credits) preserved in both the repository and the installed output.

## Implementation Decisions

### Go Repository Structure & Tooling (Modeled on `go-agent`)

- **Module & Toolchain**: Go 1.27.5 (`github.com/favetelinguis/keel`), compiled with `CGO_ENABLED=0`. Direct dependencies kept minimal: `cobra`/`pflag` for CLI routing, `gopkg.in/yaml.v3` for canonical YAML encoding/decoding, and `modernc.org/sqlite` (with FTS5) for the ephemeral **Index**.
- **Task Runner (`mise`)**: Configure `mise` with `go`, `golangci-lint`, `gopls`, and `gotestsum`, providing standard tasks: `build`, `test` (`gotestsum --format pkgname-and-test-fails -- -race ./...`), `test-v` (`go test -race -v ./...`), `lint` (`golangci-lint run`), and `check` (full verification pipeline: build + lint + race tests, plus `keel check` once dogfooded).
- **Linter & Boundary Enforcement (`.golangci.yml` v2)**: Enable `default: standard` plus `depguard`, `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`, and `gofmt`. Enforce strict layered module boundaries via `depguard` so leaf domain/store/index packages cannot import the CLI presentation layer or higher orchestrators.
- **Git Hooks**: Provide a pre-commit hook mirroring `go-agent` that runs `golangci-lint --new-from-rev=HEAD`, `go build ./...`, and (once dogfooded) `keel check`.

### Module Architecture & Interfaces

1. **Model & Schema Module** (leaf package):
   - Defines strongly typed Go structs and enums for the 4 entities (`Issue`, `Term`, `ADR`, `Requirement`), repository config (`systems`, `default_branch`), and policy config (`check` severities, `close_policy`, `non_triage_labels`).
   - Owns uniform creation-time ID generation (`<TYPE>-<YYYYMMDD>-<4-hex>` with injectable clock/random source), field brevity caps (`term.definition` ≤280 chars; `adr.decision` ≤1200 chars; `req.summary` ≤400 chars, `flow[]` ≤12×160, `must[]`/`dont[]` ≤10×200, `how` ≤160; `issue.description` ≤16 KB), and deterministic canonical YAML serialization.
   - Owns **ADR** **Seal** calculation: SHA-256 hex digest over the canonical YAML serialization of the accepted **ADR** with `seal` omitted.

2. **Store Module** (YAML filesystem persistence):
   - Reads and writes individual canonical YAML files under `.keel/<type>/<id>.yaml`, performing atomic writes (temp file + rename) and refusing writes to sealed `accepted` **ADRs**.
   - Loads `.keel/config.yaml` and `.keel/policy.yaml` with sensible defaults when optional keys are omitted.

3. **Index Module** (ephemeral SQLite + FTS5 cache):
   - Manages `.keel/index.db` (WAL mode, gitignored). On open, scans `.keel/` YAML file mtimes and content hashes, incrementally upserting changed records and deleting removed ones in a single transaction. If the DB is missing, corrupt, or schema-version-mismatched, transparently recreates it from the **Store**.
   - Maintains relational tables for entities, issue DAG edges (`parent`, `blocked_by`, `discovered_from`, `duplicates`, `caused_by`), `adr.supersedes`, `req.derived_from`, `req` code anchors (`implemented_by`, `verified_by`, `scope`), and auto-extracted `**Term**` mentions.
   - Maintains an FTS5 virtual table indexing titles/names, definitions, `term.avoid[]` synonyms, summaries, flows, rules, and issue bodies, enabling synonym-aware search that resolves avoided words to canonical **Terms**.
   - Computes derived views: effective `adr.superseded_by[]` from incoming `supersedes` edges.

4. **Graph & Triage Engine**:
   - Computes the priority-free **Frontier** (`status == open`, zero open `blocked_by` blockers, `assignee == ""`, matching `triage == ready-for-agent` or active discovery workflow), ordered oldest-first by `created_at`.
   - Computes deterministic unblock counts (direct + transitive dependents unlocked), critical-path depth, cycle detection across `parent` and `blocked_by`, parallel execution tracks (`plan`), epic completion rollups, and Matt's 4 triage attention buckets (`needs-triage`, `needs-info` with activity after latest triage note, `ready-for-agent` **Frontier**, `ready-for-human`).

5. **Context Packet Engine**:
   - Accepts `--for <path>...`, `--issue <id>`, `--system <sys>`, `--review`, and `--budget <tokens>` (default 1000 tokens, deterministic char-to-token approximation).
   - For `--for`, matches `req`s against normalized repo-relative paths via exact `implemented_by`/`verified_by` match first, then `scope[]` glob match ordered by glob specificity (narrowest first).
   - For `--issue`, merges active `req`s for the issue's `system`, synonym-expanded FTS5 matches over the issue text, and any explicit `REQ-`/`ADR-` IDs appearing in the issue text — never storing manual `touches[]` links.
   - Traverses 1-hop `req.derived_from[] → ADR` for 1-line rationale summaries and extracts only the **Terms** whose canonical name or bolded mention appears in the assembled packet.
   - Enforces the token budget with deterministic priority order, compacting overflow `req`s to 1-line summaries and appending a truncation footer with exact follow-up commands.

6. **Validator, Symbol Matcher & Git Guard Module** (`keel check` & `keel affected`):
   - **Structural & policy checks**: YAML/schema/cap validation, unique IDs, valid edge targets, zero DAG cycles, triage/label invariants (`wontfix → closed`, `non_triage_labels` forbid `triage`), `req` anchor rules (`implemented_by` or `scope` required; `verification: automated` requires ≥1 `verified_by`; `how` non-empty; every `scope[]` glob matches ≥1 repo file).
   - **Symbol matcher**: Lightweight, zero-CGO, language-aware regex definition matchers for Go, Rust, TypeScript/JavaScript, Python, Kotlin/Java, SQL, and Bash, falling back to word-boundary token matching for unknown extensions.
   - **Two-layer ADR immutability**: Layer 1 checks every `accepted` **ADR**'s canonical YAML against its `seal`. Layer 2 shells out cleanly to `git` against `--base <ref>` (defaulting to `merge-base(HEAD, <default_branch>)` on feature branches, or `HEAD` when on `<default_branch>`, gracefully skipping Layer 2 only if the repo has no commits yet) to verify no previously accepted **ADR** was modified, re-sealed, or deleted.
   - **Configurable anti-drift lints** (`error | warn | off` in policy): `superseded_adr_ref` (default `error`), in-store `glossary_avoid` skipping `term.avoid[]` and accepted **ADRs** and never scanning source code (default `error`), `undefined_bold_term` (default `warn`).
   - **`affected`**: Runs `git diff --name-only` (against `--base` or working tree + staged changes) and matches changed paths against active **Requirement** anchors and globs as an advisory report.

7. **Embedded Assets & Installer Module** (`//go:embed`):
   - Embeds the 22 adapted upstream MIT-licensed Matt Pocock skills (stored as standard Markdown in the repo with `NOTICE` + `pr` credits) and the `writing-for-agents`-crafted zero-Markdown steering Markdown template.
   - `keel install` writes skills to `.agents/skills/` (or `~/.agents/skills/` with `--global`), detects local modifications via content comparison before overwriting (requiring `--force`), and idempotently inserts/replaces the `<!-- keel:begin -->` ... `<!-- keel:end -->` fenced section in `AGENTS.md`.
   - Skill adaptations ensure: `domain-modeling` manages **Terms**, **ADRs**, and **Requirements** via `keel`; `research` records cited findings as issue comments + inline `sources[]` instead of repo Markdown files; `triage`, `to-spec`, `to-tickets`, `wayfinder`, `implement`, `implement-spec`, `code-review`, `retro`, `improve-codebase-architecture`, `diagnosing-bugs`, `tdd`, `pr`, `prototype`, and `wait-what` read/write via `keel` CLI and **Context Packets**; `ask-keel` routes across the embedded bundle.

8. **CLI Presentation & Editor Round-Trip Layer**:
   - Flat Cobra command tree (`init`, `install`, `list`, `show`, `search`, `context`, `affected`, `ready`, `triage`, `plan`, `new`, `edit`, `apply`, `update`, `close`, `check`) with uniform flags (`--type`, `--system`, `--status`, `--triage`, `--label`, `--limit`, `--tsv`, `--json`, `--color`).
   - `edit` copies the target YAML to a temp file, opens `$EDITOR` (configurable/injectable), re-parses and validates schema/caps/immutability on save, and prompts/re-opens or aborts cleanly without corrupting the **Store**.
   - Clean `stdout` (data) vs `stderr` (diagnostics, fuzzy "did you mean?" ID suggestions, exact self-correcting next-command hints), deterministic exit codes (`0` success, `1` validation/check failure, `2` usage/CLI error), default `--limit 20`, and concise 1-line `NEXT:` footers in human mode (suppressed in `--tsv`/`--json`).

## Testing Decisions

### What Makes a Good Test

- Test **external observable behavior** (CLI stdout/stderr/exit codes, on-disk YAML state, Git immutability rejection, SQLite Index rebuild recovery, skill & `AGENTS.md` installation idempotency), never internal SQL table layouts or private helper calls.
- Follow `go-agent` test conventions: pure Go stdlib `testing` (no `testify`), external black-box test packages (`package <pkg>_test`), custom `t.Helper()` assertion utilities, table-driven `t.Run` subtests, and all tests passing under `go test -race ./...`.

### Test Seams

1. **Primary seam (ideal single end-to-end seam) — Root CLI Command against real temp Git repos**:
   - Mirror `go-agent`'s `execCLI(t, opts, args...)` pattern: inject `Stdin`, `Stdout`, `Stderr`, `WorkDir`, `Env` (for fake `$EDITOR` scripts and isolated `HOME`), and deterministic `Clock`/`Rand` into CLI options, invoking the root Cobra command against a real `t.TempDir()` (initialized with `git init` and commits for Git-aware tests).
   - Exercises every verb end-to-end: `init`/`install` (including idempotent `AGENTS.md` fencing and `--force` conflict handling), `new`/`apply`/`edit`/`update`/`close` (closure policy gates & bypass), `list --tsv`/`show`/`search` (including `avoid[]` synonym steering), `ready`/`triage`/`plan` (DAG cycles, unblock counts, priority-free oldest-first **Frontier**, Matt triage buckets), `context` (`--for`, `--issue`, `--system`, `--review`, budget compaction), `affected` (`git diff`), `check` (two-layer **ADR** immutability across commits/branches, symbol verification, superseded-ADR alarm, glossary lints), and transparent **Index** rebuild after deleting `.keel/index.db`.
2. **Focused secondary unit seams** (only for dense combinatorial edge cases):
   - **Symbol Matcher**: table-driven black-box tests across Go, Rust, TypeScript/JavaScript, Python, Kotlin/Java, SQL, Bash, and unknown-extension fallback.
   - **Context Packet Budgeter**: table-driven tests verifying exact specificity tie-breaking and token-budget truncation boundaries.

### Prior Art

- `go-agent`'s CLI test harness (`execCLI` injecting `bytes.Buffer` streams into `NewRootCommand(opts).ExecuteContext(...)`) and black-box stdlib table-driven tests executed via `gotestsum --format pkgname-and-test-fails -- -race ./...`.

## Out of Scope

- Touching or migrating `go-agent` (or shipping legacy `beads_rust` JSONL / `GLOSSARY.md` importers inside the `keel` binary).
- Embedded interactive TUI or web GUI (terminal navigation composes `fzf` + `$EDITOR` over `keel`'s Unix primitives).
- Numeric priority scales (`P0..P4`) or heuristic graph centrality scores (PageRank, HITS, betweenness).
- Scanning source code files for glossary `avoid[]` terms, or building general-purpose AST/Dockerfile/SQL/XML linters (those remain in external repo linters).
- Storing procedural runbooks, operational guides, or tooling gotchas inside `.keel/` (those belong in `.agents/skills/`).
- Embedding personal non-upstream skills (`goal`, `explain-diff`, `dotfiles`, `ai-ops`, `worktrunk`, or parked production-readiness skills).
- Cloud sync, daemon processes, or external Jira/Linear/GitHub tracker bridges.

## Further Notes

- During initial development in this repository, `GLOSSARY.md`, `docs/adr/0001..0008`, and `.scratch/keel/` serve as bootstrap artifacts; once `keel` is functional, `keel` will dogfood `.keel/` by migrating its own domain terms and ADRs into `.keel/` and running `keel check` in its own pre-commit and `mise check` pipeline.
- All 22 embedded skills must strictly originate from Matt Pocock's MIT-licensed upstream skills (`vendor/matt`), retaining full copyright notices and credits.
- The root `README.md` is a required deliverable alongside the binary so human adopters clearly understand `keel`'s rationale, problem statement, workflows, and `fzf` + `$EDITOR` ergonomics.
