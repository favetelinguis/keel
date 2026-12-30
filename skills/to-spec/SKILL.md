---
name: to-spec
description: "Turn the current conversation into a spec and publish it as a keel issue: no interview, just synthesis of what you've already discussed."
disable-model-invocation: true
---

This skill takes the current conversation context and codebase understanding and produces a spec in `keel`. Do NOT interview the user; just synthesize what you already know. Never write standalone spec Markdown files in the repository.

## Process

1. Explore the repo to understand the current state of the codebase, if you haven't already. Load domain vocabulary, ADRs, and requirements via `keel list --type term --tsv`, `keel list --type adr --tsv`, and `keel context --for <path>`, and use the project's canonical **Terms** throughout the spec.

2. Record the agreed test seams. Prefer existing seams at the highest observable boundary. If a seam or decision is unresolved, label it as open rather than inventing agreement.

3. Draft the spec using the template below. Before publishing, account for each agreed behavior and constraint in the stories, decisions, or acceptance criteria. A fresh agent should not need the original conversation to recover a decision or tell what counts as done. Publish in one call via `keel apply -f -` as a `kind: epic` **Issue** with `triage: ready-for-agent`, `labels: [spec]`, `description`, and binary, checkable `acceptance_criteria[]` (`{text, done: false}`). State the required evidence in each criterion and separate automated outcomes from operator, hardware, or live-service verification. Omit `id` so `keel apply` generates one:

```bash
keel apply -f - <<'EOF'
type: issue
kind: epic
title: <spec title>
triage: ready-for-agent
labels:
  - spec
description: |
  <spec body>
acceptance_criteria:
  - text: <verifiable outcome>
    done: false
EOF
```

<spec-template>

## Problem Statement

The problem that the user is facing, from the user's perspective.

## Solution

The solution to the problem, from the user's perspective.

## User Stories

An extensive, numbered list of user stories covering all agreed aspects of the feature, not just the happy path. Include distinct actors and applicable denial, interruption, recovery, lifecycle, privacy, and operational behavior. Give distinct outcomes their own stories so they can be mapped to child Issues.

1. As an <actor>, I want a <feature>, so that <benefit>

## Implementation Decisions

A list of implementation decisions that were made:

- Modules that will be built/modified and their interfaces
- Technical clarifications and architectural decisions
- Schema changes, API contracts, and specific interactions
- Boundaries that change behavior: what is enforced versus inferred or best effort, and what happens when work is denied, canceled, or completes late

Avoid specific line numbers or fragile code snippets. Exception: if a prototype produced a snippet that encodes a decision more precisely than prose can (state machine, reducer, schema, type shape), inline the decision-rich parts and note it came from a prototype.

## Testing Decisions

- What makes a good test (external behavior at seams, not implementation details)
- Which seams/modules will be tested
- Prior art for tests in the codebase

## Out of Scope

Things explicitly out of scope for this spec.

## Further Notes

Any further notes about the feature.

</spec-template>
