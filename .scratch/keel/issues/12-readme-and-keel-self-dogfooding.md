# 12: Human-facing `README.md` and `keel` self-dogfooding migration

**What to build:** Deliver the human-facing root `README.md` explaining why `keel` was created and how to use it, migrate `keel`'s own bootstrap `GLOSSARY.md` and `docs/adr/0001..0008` into `.keel/` (dogfooding `keel` on its own repository), install `keel`'s `AGENTS.md` steering block, and wire `keel check` into `mise check` and the pre-commit hook.

**Blocked by:** 07: Validated `$EDITOR` round-trip (`keel edit`) and `fzf` workflow polish; 08: `keel check` verification suite & two-layer Git ADR immutability; 09: Budgeted Context Packets (`keel context`); 11: Embedded Matt engineering skills (batch 2)

**Status:** ready-for-agent

- [ ] Root `README.md` clearly explains why `keel` was created, the exact problems it solves (Markdown drift, JSONL worktree conflicts, scattered tools, small-model context overload), the 4-layer documentation philosophy, installation and quickstart (`keel init`, `keel install`), CLI overview, and copy-paste `fzf` + `$EDITOR` recipes
- [ ] `keel`'s own 11 domain **Terms** from `GLOSSARY.md` and 8 **ADRs** from `docs/adr/0001..0008` are migrated into `.keel/` (with accepted **ADRs** sealed via `--accept`), plus high-signal `level: system` **Requirements** anchored to `keel`'s own core modules and tests
- [ ] Bootstrap `GLOSSARY.md` and `docs/adr/` Markdown files are removed once migrated, and `keel install` installs the marker-fenced steering block into `keel`'s own `AGENTS.md`
- [ ] `mise run check` and the pre-commit hook execute `keel check` alongside build, lint, and `-race` tests, and the entire pipeline passes green on the `keel` repository
