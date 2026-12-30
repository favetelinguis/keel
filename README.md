# Keel

**Keel** is a Git-native, single-binary Go CLI (`CGO_ENABLED=0`) that unifies issue tracking, dependency-graph triage, and a typed, mechanically verified repository knowledge base.

It stores every record as its own canonical YAML file under `.keel/`, maintains an ephemeral gitignored SQLite FTS5 **Index** (`.keel/index.db`) rebuilt incrementally on every CLI run, and ships with embedded engineering skills and `AGENTS.md` steering.

---

## Why Keel Exists

Modern repositories — especially those developed with coding agents and parallel Git worktrees — hit four recurring failure modes:

1. **Markdown drift**: Glossaries (`GLOSSARY.md`), `docs/adr/`, `CODING_STANDARDS.md`, and `.out-of-scope/` silently rot. ADRs get edited after acceptance, standards point to deleted files, and terminology diverges across prose and code.
2. **JSONL worktree conflicts**: Single-file JSONL issue trackers collide across parallel `wt` worktrees, produce unreadable multiline diffs, and force fragile `pre-start`/`post-merge` sync hooks to keep SQLite and JSONL aligned.
3. **Scattered tools**: Work tracking, architectural decisions, domain vocabulary, review standards, and agent skills live in five disconnected places with no shared graph or verification gate.
4. **Small-model context overload**: Dumping entire `docs/` trees into prompts wastes context window and degrades reasoning. Agents need a single, deterministic, token-budgeted **Context Packet** containing only the relevant **Requirements**, parent **ADRs**, and referenced **Terms** for the files or issue at hand.

Keel solves all four with one static binary, zero sync commands, and mechanical verification via `keel check`.

---

## The 4-Layer Documentation Philosophy

Keel is intentionally scoped to **five typed entities** (`issue`, `term`, `adr`, `req`, `system`) rather than becoming a sprawling wiki:

| Layer                         | Location                                 | What lives here                                                                                                          | How it stays honest                                                                                           |
| ----------------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------- |
| **1. Typed Knowledge & Work** | `.keel/` (`issue`, `term`, `adr`, `req`, `system`) | Priority-free issues, canonical domain terms (`avoid[]` synonyms), immutable sealed ADRs, code-anchored requirements, and a system topology | `keel check` verifies SHA-256 ADR seals, Git base-ref immutability, file/symbol anchors, and glossary hygiene |
| **2. Procedural Workflows**   | `.agents/skills/`                        | Runbooks, engineering workflows, and tool recipes (installed via `keel install`)                                         | Embedded in the `keel` binary and updated idempotently                                                        |
| **3. Mechanical Rules**       | Linters & CI (`golangci-lint`, tests)    | Formatting, import boundaries, type safety, and style rules                                                              | Enforced automatically on every build and commit                                                              |
| **4. Human Orientation**      | Root `README.md` + `AGENTS.md`           | Project overview, quickstart, and a marker-fenced `keel` steering block                                                  | Zero internal Markdown docs (`docs/`, `GLOSSARY.md`, `.out-of-scope/`)                                        |

---

## Installation & Quickstart

### Build / Install

Keel uses pure-Go SQLite (`modernc.org/sqlite`) and compiles as a static binary with no C toolchain:

```bash
CGO_ENABLED=0 go install ./cmd/keel
# or build locally:
CGO_ENABLED=0 go build -o keel ./cmd/keel
```

### Initialize a Repository

```bash
# 1. Create the .keel/ store (config.yaml, policy.yaml, .gitignore for index.db)
keel init

# 2. Install embedded engineering skills (.agents/skills/) and the marker-fenced
#    AGENTS.md steering block (use --global for ~/.agents/skills/ or --no-agents-md)
keel install
```

### Create Your First Records

```bash
# Define a canonical domain Term with avoided synonyms
keel new term "Frontier" \
  -d "Open, unblocked, unassigned **Issue** records eligible to be worked next." \
  --avoid "backlog" --avoid "priority queue"

# Draft and seal an immutable ADR
keel new adr "Use per-entity YAML with ephemeral SQLite index" \
  -d "Store one YAML file per record under .keel/ and rebuild .keel/index.db incrementally." \
  --option "Single JSONL file:Merge conflicts across parallel worktrees" \
  --consequence "Zero sync hooks and clean multiline Git diffs"
keel update <ADR-ID> --accept

# Anchor a living Requirement to source files and tests
keel new req "Incremental SQLite FTS5 Index" \
  --level behavior \
  --derived-from <ADR-ID> \
  --scope "internal/index/**" \
  --implemented-by "internal/index/index.go|Rebuilds FTS5 cache from file mtimes and hashes" \
  --verified-by "internal/cli/term_test.go|Synonym-aware FTS5 search tests"

# Map a System: what it owns and what it relies on (reverse edges are derived)
keel new system "Search Index" --slug index \
  --summary "Ephemeral FTS5 cache rebuilt from the YAML store." \
  --scope "internal/index/**" \
  --depends-on "store|Reads canonical entity YAML"

# Track a priority-free Issue sequenced by Triage State and blocking DAG
keel new issue "Add symbol anchor verification" --triage ready-for-agent

# Verify store integrity, ADR seals, and requirement anchors
keel check
```

---

## CLI Overview

### Setup & Verification

- `keel init [--install]` — Initialize `.keel/` in the current repository.
- `keel install [--global] [--force] [--no-agents-md]` — Install embedded skills and maintain the `<!-- keel:begin -->` ... `<!-- keel:end -->` block in `AGENTS.md`.
- `keel check [--base <ref>] [--json]` — Verify YAML schema, Layer 1 SHA-256 ADR seals, Layer 2 Git base-ref ADR immutability, Requirement file/Go-symbol anchors, System scope and `depends_on` integrity, and glossary/policy rules.
- `keel affected [--base <ref>] [--tsv]` — List active Systems (plus 1-hop dependents) and Requirements affected by current Git diff changes.

### Knowledge & Context Packets

- `keel context --map` — Show every active **System**, its scope, and its contracts.
- `keel context --for <path>...` / `--diff [--base <ref>]` — Assemble a deterministic, token-budgeted **Context Packet** for specific files or your Git diff.
- `keel context --issue <id>` / `--system <slug>` / `--review` — Assemble a Context Packet for an issue, subsystem, or code review.
- `keel search <query> [--tsv]` — Full-text FTS5 search across all entities, including `term.avoid[]` synonyms.
- `keel show <id|slug|term-name>` — Inspect any record by ID, System slug, or canonical Term name.
- `keel list [--type issue|term|adr|req|system] [--tsv]` — List records (with uncapped `--tsv` for scripting and `fzf`).

### Work Tracking & Dependency-Graph Triage

- `keel new <issue|term|adr|req|system>` — Create a new record (supports `--edit` and `--template`).
- `keel update <id>` — Mutate an Issue (`--triage`, `--claim --actor`, `--unclaim`, `--block-by`, `--check-ac`, `--comment`), update a System (`--status`, `--summary`, `--scope`, `--depends-on`), or update/seal a draft ADR (`--accept`). Use `--unclaim --triage ready-for-human --comment '…'` to release a claim while recording a human handoff; the Issue stays open and continues to block its dependents.
- `keel close <id> --reason "<why>"` — Close an Issue with policy gate enforcement (open blockers, unchecked acceptance criteria).
- `keel ready [--tsv]` — Show the actionable **Frontier** (open, unblocked, unassigned issues, oldest-first).
- `keel triage [--brief | --next | --tsv]` — Show attention buckets (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`), compact summary, or next highest-leverage item.
- `keel plan` — Group open work into parallel execution tracks, blocked chains, or epic rollups.

### Editing

- `keel edit <id>` — Open a record in `$EDITOR` with `visudo`-style validation on save (re-prompts on schema or policy errors).
- `keel apply <file|->` — Create or update a record from canonical YAML via file or stdin.

---

## Copy-Paste `fzf` + `$EDITOR` Recipes

Every `--tsv` command (`list`, `ready`, `triage`, `search`, `affected`) emits an uncapped, stable 7-column schema:

```text
1:id   2:type   3:kind   4:status   5:meta   6:system   7:title
```

Keel reads the current Git worktree’s `.keel/` records. The single-worktree triage recipe identifies its branch and path; `keel plan --epic <id>` shows the rollup, and `keel list --type issue --status in_progress` shows active claims that no longer appear on the Frontier.

For a launcher that spans a repository’s local worktrees, use [`scripts/keel-frontier-worktrees`](scripts/keel-frontier-worktrees) (requires `wt`, `jq`, and `keel`). It emits JSON groups with each worktree’s branch, absolute path, actionable `ready --tsv` rows, and full Issue list. Use `(path, issue ID)` as the row identity and run actions from that path; the same ID can have different state on different branches. Worktrees without a Keel store are skipped. If your launcher expects an installed helper, run this from the Keel checkout:

```bash
install -Dm755 scripts/keel-frontier-worktrees "${XDG_BIN_HOME:-$HOME/.local/bin}/keel-frontier-worktrees"
```

Hide opaque IDs (`{1}`) from the picker list with `--with-nth` so you scan by title/name while keeping `{1}` available for previews, editing (`become`), and `--accept-nth=1` output (requires `fzf` 0.59+ for `{N}` templates):

```bash
# Browse all records by [type] and title, preview in color, and edit in $EDITOR
keel list --tsv | \
  fzf --delimiter='\t' --with-nth='[{2}] {7}' \
      --preview 'keel show --color always {1}' \
      --preview-window='right:60%:wrap-word' \
      --preview-wrap-sign='' \
      --bind 'enter:become(keel edit {1})'

# Glossary lookup: scan canonical Term names only, preview definitions & Avoid lists
keel list --type term --tsv | \
  fzf --delimiter='\t' --with-nth=7 \
      --preview 'keel show --color always {1}' \
      --preview-window='right:65%:wrap-word' \
      --preview-wrap-sign='' \
      --bind 'enter:become(keel edit {1})'

# Live FTS5 search-as-you-type (searches full bodies, ADR decisions, and term.avoid[] synonyms)
keel list --tsv | \
  fzf --disabled --delimiter='\t' --with-nth='[{2}] {7}  {5}' \
      --bind 'change:reload:[ -n {q} ] && keel search {q} --tsv || keel list --tsv' \
      --preview 'keel show --color always {1}' \
      --preview-window='right:60%:wrap-word' \
      --preview-wrap-sign='' \
      --bind 'enter:become(keel edit {1})'

# Triage & claim open Issues in this worktree
worktree=$(git rev-parse --show-toplevel)
branch=$(git branch --show-current)
keel triage --tsv | \
  fzf --delimiter='\t' --with-nth='[{3}] [{4} · {5}] {7}' \
      --header="${branch:-detached HEAD} · ${worktree}"$'\nEnter: edit | Alt-X: claim | Alt-P: context packet' \
      --preview 'keel show --color always {1}' \
      --preview-window='right:60%:wrap-word' \
      --preview-wrap-sign='' \
      --bind "alt-x:execute-silent(keel update {1} --claim --actor \"$USER\")+reload(keel triage --tsv)" \
      --bind 'alt-p:preview(keel context --issue {1})' \
      --bind 'enter:become(keel edit {1})'

# Inspect active Systems and Requirements affected by your current Git diff
keel affected --tsv | \
  fzf --delimiter='\t' --with-nth='[{5}] {7}' \
      --preview 'keel show --color always {1}' \
      --preview-window='right:60%:wrap-word' \
      --preview-wrap-sign='' \
      --bind 'enter:become(keel edit {1})'

# Preview a Context Packet for any tracked file (Alt-R: --review invariants, Enter: edit file)
git ls-files | \
  fzf --header='Enter: edit file | Alt-R: --review invariants' \
      --preview 'keel context --for {}' \
      --preview-window='right:65%:wrap-word' \
      --preview-wrap-sign='' \
      --bind 'alt-r:preview(keel context --for {} --review)' \
      --bind 'enter:become(${EDITOR:-vi} {})'

# Pick any record by title and print its ID (pipe to wl-copy / pbcopy or command substitution)
keel list --tsv | \
  fzf --delimiter='\t' --with-nth='[{2}] {7}' --accept-nth=1 \
      --preview 'keel show --color always {1}' \
      --preview-window='right:60%:wrap-word' \
      --preview-wrap-sign=''
```

> **Tip:** For cleaner Markdown layout in the preview pane (margins, rendered headings/bold/code, and comfortable line width), install [`glow`](https://github.com/charmbracelet/glow) and pipe previews through it—for example `--preview 'keel show {1} | glow -w "$FZF_PREVIEW_COLUMNS" -'` or `--preview 'keel context --for {} | glow -w "$FZF_PREVIEW_COLUMNS" -'`.

---

## License & Credits

See `NOTICE` and `skills/pr/CREDITS.md` for MIT attribution of the adapted engineering skills.
