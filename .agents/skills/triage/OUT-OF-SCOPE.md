# Out-of-Scope Knowledge Base (Keel `wontfix` Issues)

In `keel`, closed `wontfix` issues serve as the persistent out-of-scope knowledge base. Never create standalone out-of-scope Markdown files.

This serves two purposes:

1. **Institutional memory**: why a feature was rejected, preserved directly in `.keel/` alongside the rest of the project's knowledge
2. **Deduplication**: when a new issue matches a prior rejection, `keel search` and `keel list --type issue --triage wontfix --tsv` surface the previous decision instead of re-litigating it

## Checking prior rejections during triage

During Step 1 (Gather context), search closed `wontfix` issues by concept:

```bash
keel list --type issue --triage wontfix --tsv
keel search <concept>
```

Matching is by concept similarity, not exact keyword ("night theme" matches a rejected "dark mode" issue). If there is a match, surface it to the maintainer:

> "This is similar to `<id>` (*Dark mode support*). We rejected this before because [reason]. Do you still feel the same way?"

The maintainer may:

- **Confirm**: close the new issue as `wontfix` referencing the original `<id>`
- **Reconsider**: proceed with normal triage on the new issue
- **Disagree**: the issues are distinct; proceed with normal triage

## Recording a rejection

Only record a substantive out-of-scope rationale when an **enhancement** (not a bug) is *rejected* as `wontfix`. Do **not** frame an **already implemented** `wontfix` as a rejection; point to where the behavior already lives instead.

When recording a rejected enhancement:

1. Post a comment explaining the durable reason (project scope/philosophy, technical constraints, or strategic trade-off — not temporary "too busy").
2. Set triage state and close:
   ```bash
   keel update <id> --triage wontfix --add-label enhancement
   keel close <id> --reason "Out of scope: <concise durable rationale>"
   ```
