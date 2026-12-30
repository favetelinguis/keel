---
name: to-tickets
description: Break a plan, spec, or the current conversation into tracer-bullet keel issues, each declaring native blocking edges.
disable-model-invocation: true
---

# To Tickets

Break a plan, spec, or conversation into a set of **tickets**: tracer-bullet vertical slices published as `keel` issues with native **blocking edges** (`--block-by`). Never write `.scratch/` or standalone ticket Markdown files.

## Process

### 1. Gather context

Work from the conversation and the full source spec. If the user passes a Keel **Issue** ID, read the body, criteria, and comments with `keel show <id>` and load `keel context --issue <id>`.

### 2. Explore the codebase (optional)

If you have not already explored the codebase, do so to understand the current state of the code. Use canonical **Terms** from `keel list --type term --tsv` and respect accepted **ADRs** (`keel list --type adr --tsv`).

Look for opportunities to prefactor the code to make the implementation easier. "Make the change easy, then make the easy change."

### 3. Draft vertical slices

Break the work into **tracer bullet** tickets:

- Each slice cuts a narrow but COMPLETE path through every layer (schema, API, CLI/UI, tests): vertical, NOT a horizontal slice of one layer.
- A completed slice is demoable or verifiable on its own.
- Each slice is sized to fit in a single fresh context window.
- Any prefactoring comes first.

Give each ticket its **blocking edges**: the other tickets that must complete before it can start. Map each parent story or acceptance criterion to an owning slice; identify any deliberately deferred outcome. For each slice, capture its own boundary cases and name the evidence that closes it. Separate automated delivery from operator, hardware, or live-service sign-off when they need different owners or prerequisites.

**Wide refactors** (a single mechanical change whose blast radius fans across the whole codebase) are the exception: sequence them as **expand–contract** (expand beside old → migrate call sites in green batches blocked by expand → contract/delete old blocked by every migrate batch).

### 4. Quiz the user

Present the proposed breakdown as a numbered list showing **Title**, **Blocked by**, **What it delivers**, and **Parent outcomes covered** when there is a parent. Flag any human verification. Ask whether granularity and blocking edges feel right, and iterate until approved.

### 5. Publish to `keel`

Publish one `keel` issue per ticket in dependency order (blockers first) via `keel apply -f -` so `description` and structured `acceptance_criteria[]` land in one call (omit `id` to auto-generate it), then wire `--block-by` edges referencing real `keel` IDs:

```bash
keel apply -f - <<'EOF'
type: issue
kind: task
title: <Ticket title>
triage: ready-for-agent
parent: <spec-id>
description: |
  <What to build>
acceptance_criteria:
  - text: <verifiable criterion>
    done: false
EOF
keel update <ticket-id> --block-by <blocker-id>
```

Omit `parent` when there is no parent spec issue; when linking to an existing parent spec issue, leave the parent issue unmodified. Put acceptance criteria in `acceptance_criteria[]` (not as Markdown checkboxes in `description`) so `keel update --check-ac` and `keel close` enforce them.

<issue-template>

## What to build

The end-to-end behavior this Issue delivers, including the failure or lifecycle cases that change it. Refer to shared decisions in the parent rather than copying them.

## Parent outcomes covered (when there is a parent)

Identify the relevant stories or criteria by number and short name. Distinguish criteria this Issue can finish from ones it only contributes to.

</issue-template>

Write each structured acceptance criterion as an observable outcome with the required evidence (for example, an automated test at the API boundary or an operator walkthrough on real hardware). A simulated pass does not satisfy a live verification criterion.

Avoid specific file paths or line numbers that go stale fast. After publishing, run `keel plan` to verify the dependency graph and confirm the initial **Frontier** (`keel ready`).
