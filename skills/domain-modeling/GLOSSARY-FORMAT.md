# Term & Requirement Format (Keel)

Domain terms and requirements live in `.keel/` as typed `term` and `req` records. Never create `GLOSSARY.md` or `GLOSSARY-MAP.md`.

## Terms

Create with:

```bash
keel new --type term --title "<Canonical Term>" --system "<system>" --avoid "<synonym1>" --avoid "<synonym2>"
```

### Rules

- **Be opinionated.** When multiple words exist for the same concept, pick the best one and list the others in `avoid[]` so `keel search` steers readers to the canonical term.
- **Keep definitions tight.** One or two sentences max. Define what it IS, not what it does.
- **Bold other Terms inside a definition.** When a definition mentions another term, write it as `**Order**`, and let the sentence around it say how the two relate.
- **Only include terms specific to this project's domain.** General programming concepts (timeouts, error types, utility patterns) don't belong.
- **Scope with `--system`** when a repository has multiple bounded contexts or subsystems.

## Requirements

Create with:

```bash
keel new --type req --title "<Requirement>" --system "<system>" --anchor "<path>::<symbol>"
```

### Rules

- **State a verifiable invariant**, not an implementation recipe.
- **Anchor to real code** (`path` or `path::symbol`) so `keel check` detects drift when anchored code moves or disappears and `keel context --for <path>` surfaces the requirement before edits.
