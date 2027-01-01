# Term & Requirement Format (Keel)

Domain terms and requirements live in `.keel/` as typed `term` and `req` records. Never create standalone glossary Markdown files.

## Terms

Terms define global vocabulary. Create one record per concept:

```bash
keel new term "<Canonical Term>" --definition "<what it is>" --avoid "<synonym1>" --avoid "<synonym2>"
```

### Rules

- **Be opinionated.** When multiple words exist for the same concept, pick the best one and list the others in `avoid[]` so `keel search` steers readers to the canonical term.
- **Keep definitions tight.** One or two sentences max. Define what it IS, not what it does.
- **Bold other Terms inside a definition.** When a definition mentions another term, write it as `**Order**`, and let the sentence around it say how the two relate.
- **Only include terms specific to this project's domain.** General programming concepts (timeouts, error types, utility patterns) don't belong.

## Requirements

```bash
keel new req "<title>" --system "<one-slug>" --system "<another-slug>" --summary "<binding rule>"
```

Name every applicable **System** on the rule. When updating membership, pass the full list. Add flow, must, or dont only when the summary is insufficient. Put delivery evidence in the **Issue** and file scope on the owning **System**.
