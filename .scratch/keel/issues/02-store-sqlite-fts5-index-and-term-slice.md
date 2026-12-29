# 02: Core Store, ephemeral SQLite FTS5 Index, and `term` vertical slice

**What to build:** Prove the complete vertical pipeline — canonical YAML **Store** → incremental SQLite FTS5 **Index** → pure Unix CLI — through **Term** records. Users and small models can create, upsert, list, inspect, and search canonical domain **Terms** with uniform creation-time IDs (`TERM-YYYYMMDD-4hex`), synonym-aware FTS5 search over `avoid[]`, `fzf`-ready `--tsv` output, and lossless automatic **Index** rebuilds across worktrees.

**Blocked by:** 01: Repo scaffold, `keel init`, and CLI test harness

**Status:** ready-for-agent

- [ ] `keel new term` creates a **Term** with a uniform creation-time ID (`TERM-<YYYYMMDD>-<4-hex>`), RFC3339 `created_at`/`updated_at`, canonical YAML atomic persistence, and enforces the `definition` brevity cap (≤280 chars) and declared **System** validation (when `systems` is configured)
- [ ] `keel new term --template` prints a valid starter **Term** YAML document to stdout without writing to the **Store**
- [ ] `keel apply -f -` reads canonical YAML from stdin (or a file path), validates schema and caps, and atomically creates or updates the record
- [ ] Every CLI read transparently updates `.keel/index.db` incrementally from YAML file mtimes and hashes; deleting `.keel/index.db` or starting with a corrupt/stale index rebuilds losslessly on the next command
- [ ] `keel list` supports `--type`, `--system`, `--limit` (default 20 with explicit truncation hint), `--tsv` (`id\ttype\tstatus\tmeta\tsystem\ttitle`), and `--json`
- [ ] `keel show <id-or-term-name>` resolves **Terms** by ID or canonical name, supports `--color=always`, `--json`, and `--path` (printing the YAML path), and emits fuzzy "did you mean?" suggestions on stderr with non-zero exit code for unknown IDs
- [ ] `keel search <query>` queries FTS5 including `term.avoid[]` so searching an avoided synonym returns and steers to the canonical **Term**
- [ ] Human-mode stdout includes concise 1-line `NEXT:` workflow footers that are suppressed in `--tsv` and `--json` modes, with strict stdout/stderr separation verified via `execCLI`
