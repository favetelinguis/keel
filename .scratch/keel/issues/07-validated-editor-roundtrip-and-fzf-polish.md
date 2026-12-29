# 07: Validated `$EDITOR` round-trip (`keel edit`) and `fzf` workflow polish

**What to build:** Deliver `visudo`-style validated editing via `keel edit <id>` (and `keel new <type> --edit`) across all four entity types so terminal users can compose `fzf` + `$EDITOR` safely without ever writing invalid YAML, exceeding brevity caps, or corrupting accepted **ADRs**.

**Blocked by:** 03: Issue lifecycle, priority-free Triage States, and closure policy; 05: Immutable ADRs with Seal and forward-only supersession; 06: Living Requirements (`req`), symbol verification, and `keel affected`

**Status:** ready-for-agent

- [ ] `keel edit <id>` copies the record's canonical YAML to a temp file, opens `$EDITOR` (injectable in tests), parses and validates YAML syntax, schema, brevity caps, and policy rules on exit, and writes back atomically only when valid
- [ ] If the edited YAML is invalid, `keel edit` reports exact validation diagnostics to stderr and prompts to re-edit or abort (or aborts cleanly in non-interactive mode) without modifying the existing file in the **Store**
- [ ] `keel edit <adr-id>` refuses to open an `accepted` **ADR** upfront with a clear self-correcting `supersedes[]` hint
- [ ] `keel new <type> --edit` opens a valid starter template in `$EDITOR`, validates on save, and commits the new record (or cancels cleanly if unchanged/aborted)
- [ ] End-to-end `execCLI` tests verify `fzf` composition primitives across all 4 entities: stable `keel list --tsv` columns, `keel show <id> --color=always` preview formatting, `keel show <id> --path`, and `keel edit <id>` with fake `$EDITOR` scripts
