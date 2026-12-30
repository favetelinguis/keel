---
name: to-spec
description: "Turn the current conversation into a spec and publish it as a keel issue: no interview, just synthesis of what you've already discussed."
disable-model-invocation: true
---

This skill takes the current conversation context and codebase understanding and produces a spec in `keel`. Do NOT interview the user; just synthesize what you already know. Never write standalone spec Markdown files in the repository.

## Process

1. Explore the repo to understand the current state of the codebase, if you haven't already. Load domain vocabulary, ADRs, and requirements via `keel list --type term --tsv`, `keel list --type adr --tsv`, and `keel context --for <path>`, and use the project's canonical **Terms** throughout the spec.

2. Sketch out the seams at which you're going to test the feature. Existing seams should be preferred to new ones. Use the highest seam possible. Check with the user that these seams match their expectations.

3. Write the spec using the template below, then publish it in one call via `keel apply -f -` as a `kind: epic` **Issue** with `triage: ready-for-agent`, `labels: [spec]`, `description`, and binary, checkable `acceptance_criteria[]` (`{text, done: false}`). Omit `id` so `keel apply` generates one:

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

A numbered list of user stories in the format:

1. As an <actor>, I want a <feature>, so that <benefit>

## Implementation Decisions

A list of implementation decisions that were made:

- Modules that will be built/modified and their interfaces
- Technical clarifications and architectural decisions
- Schema changes, API contracts, and specific interactions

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
