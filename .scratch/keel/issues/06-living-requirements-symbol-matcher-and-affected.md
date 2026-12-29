# 06: Living Requirements (`req`), symbol verification, and `keel affected`

**What to build:** Deliver the living **Requirement** vertical slice covering both high-level `level: system` implementation flows and `level: invariant` behavioral rules / review-time standards, along with lightweight cross-language regex `symbol` verification and advisory `keel affected` diff matching.

**Blocked by:** 05: Immutable ADRs with Seal and forward-only supersession

**Status:** ready-for-agent

- [ ] `keel new req` (flags and `--template`) and `keel apply -f -` create and update **Requirements** (`REQ-<YYYYMMDD>-<4-hex>`) with `title`, optional `system`, `status` (`active | deprecated`), `level` (`system | invariant`), `verification` (`automated | review`), `derived_from[]` (**ADR** IDs), `summary` (≤400 chars), `flow[]` (≤12 steps, ≤160 chars each), `must[]` (≤10×200 chars), `dont[]` (≤10×200 chars), `scope[]` globs, `implemented_by[]` / `verified_by[]` (`{path, symbol?, how ≤160 chars}`), and inline `sources[]`
- [ ] `keel show <req-id>` renders `level: system` flows and `level: invariant` rules cleanly (including parent **ADR** references and code/verification anchors), and `keel list` / `keel search` index and filter **Requirements** by `--system` and `--status`
- [ ] A zero-CGO cross-language symbol matcher verifies optional `symbol` definitions via language-aware regex patterns for Go, Rust, TypeScript/JavaScript, Python, Kotlin/Java, SQL, and Bash, falling back to word-boundary token matching for unknown extensions, backed by thorough table-driven unit tests
- [ ] `keel affected [--base <ref>]` inspects `git diff --name-only` (staged + unstaged working tree changes, or diff against `--base`) and outputs every active **Requirement** whose `implemented_by[]`, `verified_by[]`, or `scope[]` glob matches a changed file (supporting `--tsv` and `--json`), exiting 0 as an advisory helper
