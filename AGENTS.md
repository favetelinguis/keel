# Keel

Pre-production Git-native Go CLI unifying issue tracking, dependency-graph triage, and a typed repository knowledge base. Prefer clean breaking changes to schemas, CLI flags, and internals over backwards-compatibility shims or added ceremony.

- **Verify**: run `mise run check` before finishing any ticket.
- **Coding standards**: see `CODING_STANDARDS.md`.
- **Scope**: stay inside this repository; leave `go-agent` untouched.

## Agent skills

### Issue tracker

Local markdown files under `.scratch/<feature>/` (specs and one file per ticket). See `docs/agents/issue-tracker.md`.

### Triage labels

Default five canonical triage roles (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context layout (`GLOSSARY.md` and `docs/adr/` at repo root). See `docs/agents/domain.md`.
