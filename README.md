# Keel

**Keel** is a Git-native, single-binary Go CLI (`CGO_ENABLED=0`) that unifies issue tracking, dependency-graph triage, and a typed, mechanically verified repository knowledge base.

It stores every record as its own canonical YAML file under `.keel/`, maintains an ephemeral gitignored SQLite FTS5 **Index** (`.keel/index.db`) rebuilt incrementally on every CLI run, and ships with embedded engineering skills and `AGENTS.md` steering.

---

## Why Keel Exists

Modern repositories — especially those developed with coding agents and parallel Git worktrees — hit four recurring failure modes:

1. **Markdown drift**: Glossaries (`GLOSSARY.md`), `docs/adr/`, `CODING_STANDARDS.md`, and `.out-of-scope/` silently rot. Historical decisions crowd out current rationale, standards point to deleted files, and terminology diverges across prose and code.
2. **JSONL worktree conflicts**: Single-file JSONL issue trackers collide across parallel `wt` worktrees, produce unreadable multiline diffs, and force fragile `pre-start`/`post-merge` sync hooks to keep SQLite and JSONL aligned.
3. **Scattered tools**: Work tracking, architectural decisions, domain vocabulary, binding rules, and agent skills live in disconnected places, leaving reviewers to find the relevant guidance by hand.
4. **Small-model context overload**: Dumping entire `docs/` trees into prompts wastes context window and degrades reasoning. Agents need a single, deterministic, token-budgeted **Context Packet** containing only the relevant **Requirements**, current **ADRs**, and referenced **Terms** for the files or issue at hand.

Keel solves all four with one static binary, zero sync commands, and mechanical verification via `keel check`.

---

## The 4-Layer Documentation Philosophy

Keel is intentionally scoped to **five typed entities** (`issue`, `term`, `adr`, `req`, `system`) rather than becoming a sprawling wiki:

| Layer                         | Location                                 | What lives here                                                                                                          | How it stays honest                                                                                           |
| ----------------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------- |
| **1. Typed Knowledge & Work** | `.keel/` (`issue`, `term`, `adr`, `req`, `system`) | Priority-free issues, canonical domain terms (`avoid[]` synonyms), current ADRs, binding System-based requirements, and a system topology | `keel check` verifies record structure, System membership and topology, and glossary hygiene |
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
# 1. Create the .keel/ store (policy.yaml and .gitignore for index.db)
keel init

# 2. Install embedded engineering skills (.agents/skills/) and the marker-fenced
#    AGENTS.md steering block (use --global for ~/.agents/skills/ or --no-agents-md)
keel install
```

### Plan Systems Before Implementation

```bash
keel new system "Store" --summary "Owns canonical knowledge records."
keel new system "Search Index" --slug index \
  --summary "Owns the search cache." --depends-on "store|Reads canonical entity YAML"
keel context --map
keel check
```

System scope is optional and only used for path navigation. Add or move scope on the owning System as real files appear: for example, `keel update index --scope 'internal/index/**'` once that glob matches. Scope is checked against the working directory, including untracked files, but excluding `.git` and `.keel`. Use `keel update index --scope ''` to clear it.

### Create Other Records

Record Terms as vocabulary settles in conversation. Each Term is global and can be found by its canonical name or avoided synonyms.

```bash
keel new term "Frontier" \
  --definition "Open, unblocked, unassigned issues eligible to be worked next." \
  --avoid "backlog" --avoid "priority queue"

# Record a decision after confirming it in conversation
keel new adr "Separate canonical YAML from the search cache" \
  --system store --system index \
  --decision "Keep one YAML file per record for clean Git merges and use a disposable SQLite cache for search." \
  --option "Single JSONL file:Parallel worktrees would edit the same file."

# State a binding rule shared by two Systems
keel new req "Rebuildable Index" --system store --system index \
  --summary "Rebuild the search cache from canonical records without manual sync."

# Track an Issue independently of the rule
keel new issue "Exercise search recovery" --triage ready-for-agent

# Verify Store integrity and System topology
keel check
```

### Review the Diff

After staging the new records, use the same commands you would use after changing implementation:

```bash
keel affected
keel context --diff
```

`keel affected` separates changed knowledge from implementation impact. Read the diff Context Packet for applicable rules and rationale. When intended behavior changes, revise the affected Requirement in the same change; when only paths move, update System scope instead.

---

## CLI Overview

### Setup & Verification

- `keel init [--install]` — Initialize `.keel/` in the current repository.
- `keel install [--global] [--force] [--no-agents-md]` — Install embedded skills and maintain the `<!-- keel:begin -->` ... `<!-- keel:end -->` block in `AGENTS.md`.
- `keel check [--json]` — Verify record structure, references, System membership, scope and contracts, and glossary policy.
- `keel affected [--base <ref>] [--tsv]` — Report changed knowledge and its System memberships separately from implementation impact (direct Systems, one-hop dependents, and affected Requirements).

### Knowledge & Context Packets

- `keel context --map` — Show every active **System**, its scope, and its contracts.
- `keel context --for <path>` (repeatable) / `--diff [--base <ref>]` — Assemble a deterministic, token-budgeted **Context Packet** for specific files or your Git diff.
- `keel context --issue <id>` / `--system <slug>` — Assemble a Context Packet for an Issue or a System.
- `keel search <query> [--tsv]` — Full-text FTS5 search across all entities, including `term.avoid[]` synonyms.
- `keel show <id|slug|term-name>` — Inspect any record by ID, System slug, or canonical Term name.
- `keel list [--type issue|term|adr|req|system] [--tsv]` — List records (with uncapped `--tsv` for scripting and `fzf`).

Requirements and ADRs name every applicable System with repeated `--system` flags. Context finds each independently. When adding a System, consider whether an existing rule also applies to it. Filter `list` or `search` by any member with `--system`.

Offer ADRs for hard-to-reverse, surprising choices that involved a real trade-off. Confirm the choice in conversation before recording it. See [ADR Format](skills/domain-modeling/ADR-FORMAT.md) for the template and how to replace a decision. Git retains historical decisions.

### Work Tracking & Dependency-Graph Triage

- `keel new <issue|term|adr|req|system>` — Create a new record (supports `--edit` and `--template`).
- `keel update <id>` — Mutate an Issue (`--triage`, `--claim --actor`, `--unclaim`, `--block-by`, `--check-ac`, `--comment`), update a System (`--status`, `--summary`, `--scope`, `--depends-on`), update a Requirement (`--title`, `--system`, `--status`, `--summary`), or update an ADR (`--title`, `--system`, `--decision`). Use `--unclaim --triage ready-for-human --comment '…'` to release a claim while recording a human handoff; the Issue stays open and continues to block its dependents.
- Issues can omit `systems` or name multiple declared **Systems** with repeated `--system <slug>` on `new issue` and `update`. On update, these flags replace the whole list; `--system ''` clears it. `list`, `search`, and `ready` match any member with `--system <slug>` and use a comma-separated membership column in TSV.
- `keel close <id> --reason "<why>"` — Close an Issue with policy gate enforcement (open children, unchecked acceptance criteria).
- `keel ready [--tsv]` — Show the actionable **Frontier** (open, unblocked, unassigned issues, oldest-first).
- `keel triage [--brief | --next | --tsv]` — Show attention buckets (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`), compact summary, or next highest-leverage item.
- `keel plan` — Group open work into parallel execution tracks, blocked chains, or epic rollups.

### Editing

- `keel edit <id>` — Open a record in `$EDITOR` with `visudo`-style validation on save (re-prompts on schema or policy errors).
- `keel apply -f <file|->` — Create or update a record from canonical YAML via file or stdin.

---

## Interactive TUI (`keel-tui`)

Keel ships with a standalone `fzf`-based interactive workbench in [`scripts/keel-tui`](scripts/keel-tui) (also included alongside the `keel` binary in release archives). It runs in any terminal with no multiplexer dependency and spans all local Git worktrees automatically via `git worktree list`—the same Issue ID can have different state across branches, and previews and mutations always execute in the selected row's worktree.

### Requirements

- Required: `keel`, `fzf` (0.59+), `jq`, `awk`, and `git` (optional if running in a non-Git `.keel/` directory)
- Optional: [`glow`](https://github.com/charmbracelet/glow) for rendered Markdown previews, `$EDITOR`, and a clipboard tool (`wl-copy`, `xclip`, or `pbcopy`) for yanking IDs

### Install & Launch

If you built from source rather than extracting a release archive, install the script onto your `PATH`:

```bash
install -Dm755 scripts/keel-tui "${XDG_BIN_HOME:-$HOME/.local/bin}/keel-tui"
```

Run it from any repository with a `.keel/` store:

```bash
keel-tui           # opens in Worktree Frontier view (default)
keel-tui triage    # or jump straight into: ready, triage, systems, all, issues, terms, docs, affected, files, search
```

### Views & Keybindings

- **Views**: `Alt-1` Worktree Frontier · `Alt-2` Triage · `Alt-3` Systems · `Alt-4` All · `Alt-5` Terms · `Alt-6` ADR/Req · `Alt-7` Affected · `Alt-8` Files · `Alt-S` Live FTS5 search
- **Actions**: `Enter` edit in `$EDITOR` · `Alt-X` claim open Issue · `Alt-T` set Triage State · `Alt-N` create new record · `Alt-P` preview Context Packet / YAML · `Alt-M` preview System map · `Alt-Y` yank record ID

`keel-tui` defaults to a Modus Operandi Tinted light palette; set `KEEL_TUI_FZF_COLOR` or `GLOW_STYLE` to customize `fzf` and `glow` styling.

> **Scripting**: Every `--tsv` command (`list`, `ready`, `triage`, `search`, `affected`) emits an uncapped, stable 7-column schema (`id`, `type`, `kind`, `status`, `meta`, `systems`, `title`).

---

## License & Credits

See `NOTICE` and `skills/pr/CREDITS.md` for MIT attribution of the adapted engineering skills.
