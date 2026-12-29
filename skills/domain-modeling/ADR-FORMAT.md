# ADR Format (Keel)

ADRs live in `.keel/` as typed `adr` records created via `keel new --type adr`. Never create standalone ADR Markdown files.

## Body structure

Keep the body tight:

```markdown
{1-3 sentences: what's the context, what did we decide, and why.}
```

That's it. An ADR can be a single paragraph. The value is in recording *that* a decision was made and *why*, not in filling out sections.

## Optional sections

Only include these when they add genuine value. Most ADRs won't need them.

- **Considered Options**: only when the rejected alternatives are worth remembering
- **Consequences**: only when non-obvious downstream effects need to be called out

## Accepting and superseding

Accepted ADRs are cryptographically sealed (`keel update <id> --accept`) and immutable under `keel check`.

When a decision changes:

1. Create a new ADR recording the new decision (`keel new --type adr --title "<new decision>" --supersedes <old-id>`).
2. List the old approach in **Considered Options** ("we did this, and dropped it, because...").
3. Accept and seal the new ADR (`keel update <new-id> --accept`).
4. Never edit or delete a previously accepted ADR.

## When to offer an ADR

All three of these must be true:

1. **Hard to reverse**: the cost of changing your mind later is meaningful
2. **Surprising without context**: a future reader will look at the code and wonder "why on earth did they do it this way?"
3. **The result of a real trade-off**: there were genuine alternatives and you picked one for specific reasons

### What qualifies

- **Architectural shape.** "The write model is event-sourced, the read model is projected into Postgres."
- **Integration patterns between systems.** "Ordering and Billing communicate via domain events, not synchronous HTTP."
- **Technology choices that carry lock-in.** Database, message bus, auth provider, deployment target.
- **Boundary and scope decisions.** "Customer data is owned by the Customer system; other systems reference it by ID only."
- **Deliberate deviations from the obvious path.** "We're using manual SQL instead of an ORM because X."
- **Constraints not visible in the code.** Compliance requirements, partner API latency contracts.
- **Rejected alternatives when the rejection is non-obvious.**
