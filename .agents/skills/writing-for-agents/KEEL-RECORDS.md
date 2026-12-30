# Keel records

The keel-specific branch of [`writing-for-agents`](SKILL.md): how its levers apply when authoring `.keel/` knowledge records (`term`, `adr`, `req`, `system`) and issue acceptance criteria. Everything else is the universal reference in `SKILL.md`.

`keel` enforces hard field-length caps mechanically on save and `keel check`. These rules cover the judgement calls those caps cannot catch, because `keel context` injects matched records directly into an agent's token-budgeted **Context Packet**.

## Front-load sentence 1

`keel context` compacts lower-ranked `req.summary` entries to a short prefix and collapses parent `adr.decision` entries to a single line. Put the core invariant or decision in the first sentence so compacted packets stay self-contained without opening the full record.

A `system.summary` names what the **System** owns; each `depends_on[].contract` names what the consumer relies on.

## Positive framing (`must[]` vs `dont[]`)

Write target behaviour in `req.must[]`. Reserve `req.dont[]` for hard guardrails that cannot be phrased positively, and pair each `dont` with a `must` stating what to do instead so attention lands on the desired action.

## Terms as leading words

Use canonical domain **Terms** bolded as `**Term**` inside `term.definition`, `adr.decision`, and `req` prose. `keel context` auto-extracts only referenced **Term** definitions, and `keel check` flags avoided synonyms (`avoid[]`) and undefined bolded terms. Keep each `term.definition` to one or two sentences stating what the concept *is*, free of implementation details.

## No environment caches

Leave CLI flags (`keel --help`), file layouts, and line numbers to the environment. Anchor `req` records with `scope[]`, `implemented_by[]`, and `verified_by[]` instead of restating code structure in prose.

## Hunt no-ops and sediment

Cut any `req.must[]` or `req.dont[]` rule the model already obeys by default. Keep each invariant in one authoritative record rather than repeating the same rule across multiple `req` files or `AGENTS.md`.

## Checkable completion criteria

Write `issue.acceptance_criteria[]` and `req.must[]` as binary, observable checks (command output, state change, or invariant) rather than fuzzy goals.
