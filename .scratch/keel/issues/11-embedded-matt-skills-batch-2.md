# 11: Embedded Matt engineering skills (batch 2)

**What to build:** Copy, adapt to `keel` CLI and **Context Packets**, and embed the remaining 11 upstream MIT-licensed Matt Pocock build, review, and architecture skills (strictly upstream `vendor/matt` skills, zero personal custom skills) so `keel install` ships the complete 22-skill self-contained engineering workflow.

**Blocked by:** 10: Zero-Markdown steering template, `keel install` (`//go:embed`), and embedded Matt skills (batch 1)

**Status:** ready-for-agent

- [ ] The remaining 11 upstream Matt Pocock skills are stored as standard Markdown, adapted to `keel` natively, and embedded: `implement`, `implement-spec`, `tdd`, `code-review` (consuming `keel context --review` and `keel affected` instead of `CODING_STANDARDS.md`), `pr` (retaining `CREDITS.md` attribution), `retro` (routing judgment-call rules to `keel` **Requirements**), `improve-codebase-architecture`, `codebase-design`, `diagnosing-bugs`, `handoff`, and `wait-what`
- [ ] Every adapted skill uses `keel` commands and **Context Packets** for **Issues**, **Terms**, **ADRs**, and **Requirements**, with zero references to `setup-matt-pocock-skills`, `GLOSSARY.md`, `CODING_STANDARDS.md`, `docs/adr/`, or `.out-of-scope/` as target-repo storage
- [ ] `keel install` installs all 22 embedded skills cleanly under canonical short names with intact MIT attribution and `pr` credits, verified by automated tests checking the installed skill inventory and absence of stale tracker/doc instructions
