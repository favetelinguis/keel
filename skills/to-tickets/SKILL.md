---
name: to-tickets
description: Break a plan, spec, or the current conversation into tracer-bullet keel issues, each declaring native blocking edges.
disable-model-invocation: true
---

# To Tickets

Break a plan, spec, or conversation into a set of **tickets**: tracer-bullet vertical slices published as `keel` issues with native **blocking edges** (`--block-by`). Never write `.scratch/` or standalone ticket Markdown files.

## Process

### 1. Gather context

Work from whatever is already in the conversation context. If the user passes a `keel` issue ID as an argument, read it with `keel show <id>` and `keel context --issue <id>`.

### 2. Explore the codebase (optional)

If you have not already explored the codebase, do so to understand the current state of the code. Use canonical **Terms** from `keel list --type term --tsv` and respect accepted **ADRs** (`keel list --type adr --tsv`).

Look for opportunities to prefactor the code to make the implementation easier. "Make the change easy, then make the easy change."

### 3. Draft vertical slices

Break the work into **tracer bullet** tickets:

- Each slice cuts a narrow but COMPLETE path through every layer (schema, API, CLI/UI, tests): vertical, NOT a horizontal slice of one layer.
- A completed slice is demoable or verifiable on its own.
- Each slice is sized to fit in a single fresh context window.
- Any prefactoring comes first.

Give each ticket its **blocking edges**: the other tickets that must complete before it can start.

**Wide refactors** (a single mechanical change whose blast radius fans across the whole codebase) are the exception: sequence them as **expand–contract** (expand beside old → migrate call sites in green batches blocked by expand → contract/delete old blocked by every migrate batch).

### 4. Quiz the user

Present the proposed breakdown as a numbered list showing **Title**, **Blocked by**, and **What it delivers**. Ask whether granularity and blocking edges feel right, and iterate until approved.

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

The end-to-end behaviour this ticket makes work, from the user's perspective, not a layer-by-layer implementation list.

</issue-template>

Avoid specific file paths or line numbers that go stale fast. After publishing, run `keel plan` to verify the dependency graph and confirm the initial **Frontier** (`keel ready`).
