# 10: Zero-Markdown steering template, `keel install` (`//go:embed`), and embedded Matt skills (batch 1)

**What to build:** Author the `writing-for-agents`-crafted zero-Markdown `AGENTS.md` steering template, implement `keel install` (and `keel init --install`) backed by Go compile-time embedding (`//go:embed`), and copy, adapt, and embed the first 11 upstream MIT-licensed Matt Pocock discovery, triage, and domain-modeling skills (strictly upstream `vendor/matt` skills with MIT attribution).

**Blocked by:** 01: Repo scaffold, `keel init`, and CLI test harness

**Status:** ready-for-agent

- [ ] A concise, `writing-for-agents`-crafted zero-Markdown steering template is stored as standard Markdown in the repo and embedded via `//go:embed`, explicitly forbidding internal Markdown docs (`docs/`, `GLOSSARY.md`, `CODING_STANDARDS.md`, `docs/adr/`, `.out-of-scope/`), preserving the human-facing root `README.md`, routing between `keel`, `.agents/skills/`, and executable linters, and providing compact copy-paste `keel` CLI recipes
- [ ] `keel install` (and `keel init --install`) installs embedded skills under canonical short names into `.agents/skills/` by default (or `~/.agents/skills/` with `--global`), skipping locally modified files with a clear warning unless `--force` is passed
- [ ] `keel install` idempotently inserts or updates a marker-fenced section (`<!-- keel:begin -->` ... `<!-- keel:end -->`) in the repo's `AGENTS.md` (creating `AGENTS.md` if missing, preserving all surrounding user content, and skipping when `--no-agents-md` is set)
- [ ] MIT attribution (`NOTICE`) preserving Matt Pocock's copyright notice is stored in the repo and embedded alongside the skills
- [ ] The first 11 upstream Matt Pocock skills are stored as standard Markdown, adapted to target `keel` natively (zero internal Markdown doc writes), and embedded: `ask-keel` (replacing `ask-matt`), `grilling`, `domain-modeling` (expanded to manage **Terms**, **ADRs**, and **Requirements** via `keel`), `grill-with-docs`, `triage` (using `keel` **Triage State** and `wontfix` issues instead of `.out-of-scope/`), `wayfinder`, `to-spec`, `to-tickets`, `research` (attaching cited findings to `keel` issue comments + `sources[]` instead of repo Markdown files), `prototype`, and `writing-for-agents`
- [ ] Black-box `execCLI` tests verify `keel install`, `--global`, local-edit protection, `--force`, `--no-agents-md`, and idempotent `AGENTS.md` marker replacement
