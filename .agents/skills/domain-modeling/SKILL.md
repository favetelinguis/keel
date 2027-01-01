---
name: domain-modeling
description: Build and sharpen a project's domain model in keel. Use when discussing codebase terminology, managing Terms, recording or superseding ADRs, mapping Systems, or anchoring Requirements.
---

# Domain Modeling

Actively build and sharpen the project's domain model in `keel` as you design. This is the *active* discipline: challenging terms, inventing edge-case scenarios, and capturing **Terms** inline as they settle, then recording qualifying **ADRs** and anchoring **Requirements** once decisions crystallise. Domain modeling manages knowledge records (`term`, `adr`, `req`, `system`) only — leave `issue` creation to `/to-spec`, `/to-tickets`, or `/triage`. Never write separate internal Markdown docs; `.keel/` is the single source of truth.

## Querying the existing model

Before introducing new vocabulary or decisions, inspect what already exists:

```bash
keel list --type term --tsv
keel list --type adr --tsv
keel list --type req --tsv
keel context --map           # every System, its scope, and its contracts
keel search <query>          # also matches avoided synonyms
keel context --for <path>    # requirements, ADRs, and terms relevant to a path
```

## During the session

### Challenge against existing Terms

When the user uses a term that conflicts with an existing `keel` **Term** (or hits an `avoid[]` synonym), call it out immediately. "Your model defines 'Cancellation' as X, but you seem to mean Y. Which is it?"

### Sharpen fuzzy language

When the user uses vague or overloaded terms, propose a precise canonical **Term**. "You're saying 'account': do you mean the Customer or the User? Those are different things."

### Discuss concrete scenarios

When domain relationships are being discussed, stress-test them with specific scenarios. Invent scenarios that probe edge cases and force the user to be precise about the boundaries between concepts.

### Cross-reference with code

When the user states how something works, check whether the code agrees. If you find a contradiction, surface it: "Your code cancels entire Orders, but you just said partial cancellation is possible. Which is right?"

### Record Terms inline

When a term is resolved or refined during a session, create or update it in `keel` right in that round — do not batch Terms until the end. Use the rules in [GLOSSARY-FORMAT.md](./GLOSSARY-FORMAT.md).

```bash
keel new term "<Term>" --definition "<what it is>" --avoid "<synonym>"
keel apply -f -   # update an existing Term inline
```

Terms should be devoid of implementation details: define what a concept *is*, not how it is implemented.

### Offer ADRs sparingly

Record **ADRs** once design decisions settle (for example, right after a grilling session confirms shared understanding) rather than mid-interview while trade-offs are still shifting. Only offer an **ADR** when all three are true:

1. **Hard to reverse**: the cost of changing your mind later is meaningful
2. **Surprising without context**: a future reader will wonder "why did they do it this way?"
3. **The result of a real trade-off**: there were genuine alternatives and you picked one for specific reasons

If any of the three is missing, skip the ADR. Confirm before sealing (`--accept`), since accepted ADRs are immutable. Use the rules in [ADR-FORMAT.md](./ADR-FORMAT.md).

```bash
keel new adr "<decision>" --system "<system>"
keel update <id> --accept    # seal once finalized
```

### Map Systems when ownership or a contract settles

When a bounded context gains a clear owner, or two of them turn out to talk (API, event, queue, submodule, document hand-off), record it on a **System**. `scope[]` takes files, directories, globs, or submodules; `depends_on[]` points from consumer to provider. Reverse edges are derived, so declare each contract once.

```bash
keel new system "<title>" --slug "<slug>" --summary "<what it owns>" --scope "<path>" --depends-on "<slug>|<contract>"
keel update <slug> --status deprecated   # retire; sealed ADRs may keep naming it
```

Once any **System** exists, every `--system` value must be a declared slug.

### Anchor Requirements when invariants crystallise

When a durable behavioral invariant or constraint emerges that must stay verified against the codebase, record it as a **Requirement** anchored to real files/symbols:

```bash
keel new req "<requirement>" --system "<system>" --implemented-by "<path>[#<symbol>]|<how>" --verified-by "<path>[#<symbol>]|<how>"
```

Run `keel check` after adding or updating records to verify seals, anchors, and glossary integrity.
