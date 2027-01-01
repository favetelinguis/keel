---
name: domain-modeling
description: Build and sharpen a project's domain model in keel. Use when discussing codebase terminology, managing Terms, recording or replacing ADRs, mapping Systems, or defining Requirements.
---

# Domain Modeling

Build the domain model as you design: challenge vocabulary, test it with scenarios, and capture **Terms**, **Systems**, and binding **Requirements** as they settle. Confirm qualifying **ADRs** at the end of the discussion. Domain modeling manages knowledge records (`term`, `adr`, `req`, `system`) only — leave `issue` creation to `/to-spec`, `/to-tickets`, or `/triage`. Never write separate internal Markdown docs; `.keel/` is the single source of truth.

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

Check existing behavior against the code. When it differs from the intended behavior, clarify whether the difference is an implementation gap, a design change, or a misunderstanding. Record the agreed intent even when implementation follows later.

### Record Terms inline

When vocabulary settles or changes, create or update the global **Term** in that round. Use [GLOSSARY-FORMAT.md](./GLOSSARY-FORMAT.md) for what belongs in the definition.

```bash
keel new term "<Term>" --definition "<what it is>" --avoid "<synonym>"
keel edit "<Term>"   # refine an existing Term inline
```

### Map Systems when ownership or a contract settles

Record ownership as soon as it settles, before choosing a file layout. Declare each contract once, from consumer to provider; Keel derives the reverse edge. Add scope for navigation as real paths appear.

```bash
keel new system "<title>" --slug "<slug>" --summary "<what it owns>" --depends-on "<provider>|<contract>"
keel update "<slug>" --scope "<existing-path>"
```

When a **System** is added, consider whether an existing shared **Requirement** applies to it. If so, extend that record's membership.

### Record binding Requirements

State what must be true, even before code exists. Name every **System** the rule applies to in one record. See [GLOSSARY-FORMAT.md](GLOSSARY-FORMAT.md#requirements) for the creation example.

### Confirm decisions at the end

When you recap the design, offer **ADRs** only for choices that meet all three criteria in [ADR-FORMAT.md](./ADR-FORMAT.md). Confirm the choices in conversation before recording them. Use the same reference when replacing a decision.

Run `keel check` after adding or updating records to verify membership, topology, and glossary integrity.
