# Self-contained binary embedding Matt Pocock engineering skills and AGENTS.md steering

Copy and adapt Matt Pocock's MIT-licensed engineering and supporting skills (strictly upstream `vendor/matt` skills, not personal custom skills) plus a `writing-for-agents` documentation steering template as standard Markdown inside the `keel` repository, embed them via `//go:embed`, and install/update them via `keel install`.

## Considered Options

- **Keep skills in a separate external skills repo (`favetelinguis-skills`)**: Breaks self-containment, creates version drift between `keel`'s CLI surface and installed skills, and requires separate setup steps per adopter repository.
- **Prefix all installed skills with `keel-`**: Avoids shadowing global skills, but breaks slash-command muscle memory (`/triage`, `/to-spec`, `/implement`, `/grill-with-docs`) and requires rewriting internal cross-skill calls.

## Consequences

- `keel` ships as a single self-contained binary: `keel install` populates `.agents/skills/` (or `~/.agents/skills/` with `--global`) using canonical short names (`ask-keel` replacing `ask-matt`) and idempotently maintains a marker-fenced (`<!-- keel:begin -->` ... `<!-- keel:end -->`) zero-Markdown steering block in `AGENTS.md`.
- Adapted skills live as plain, reviewable Markdown under `skills/` and `templates/AGENTS-STEERING.md` with full MIT attribution (`NOTICE` + `pr/CREDITS.md`).
- `domain-modeling` is expanded to manage `Term`, `ADR`, and `Requirement` records; `research` is adapted to attach findings to `keel` issue comments and `sources[]` rather than writing repo Markdown files.
