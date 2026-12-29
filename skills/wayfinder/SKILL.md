---
name: wayfinder
description: Plan a huge chunk of work (more than one agent session can hold) as a shared map of decision tickets in keel, and resolve them one at a time until the way to the destination is clear.
disable-model-invocation: true
---

A loose idea has arrived, too big for one agent session, and wrapped in fog: the way from here to the **destination** isn't visible yet. Wayfinding is about finding that way, not charging at the destination. This skill charts the way as a **shared map** in `keel`, then works its **decision tickets** (questions whose resolution is a decision, not slices of a build to execute) one at a time until the route is clear.

## Plan, don't do

Wayfinder is **planning** by default: each ticket resolves a decision, and the map is done when the way is clear, with nothing left to decide before someone goes and does the thing. Produce decisions, not deliverables (unless overridden in the map's **Notes**).

## Refer by name

Every map and ticket is a `keel` issue, so it has a **name**: its title. In everything the human reads (narration, the map's Decisions so far), refer to it by that name with its ID alongside (`<title> (<id>)`), never by a bare ID alone.

## The Map

The map is a single `keel` issue labelled `wayfinder:map`, the canonical artifact. Its tickets are `keel` issues referencing the map as parent (`--parent <map-id>`).

The map is an **index**, not a store. It lists the decisions made and points at the `keel` issue IDs that hold their detail; a decision lives in exactly one place, its ticket.

### The map body

```markdown
## Destination

<what reaching the end of this map looks like: the spec, decision, or change this effort is finding its way to. One or two lines.>

## Notes

<domain; skills every session should consult; standing preferences for this effort>

## Decisions so far

- <closed ticket title> (`<id>`): <one-line gist of the answer>

## Not yet specified

<!-- in-scope fog you can't ticket yet; graduates as the frontier advances -->

## Out of scope

<!-- work ruled beyond the destination; closed, never graduates -->
```

### Tickets

Each ticket is a `keel` issue (`keel new --type issue --label wayfinder:<type> --parent <map-id>`). Its body is the question, sized to one 100K-token agent session:

```markdown
## Question

<the decision or investigation this ticket resolves>
```

Each ticket carries a `wayfinder:<type>` label: `research`, `prototype`, `grilling`, or `task`. Never apply implementation triage states like `ready-for-agent` to wayfinder decision tickets.

Use `keel`'s native blocking edges (`--blocked-by <id>`). Query the unblocked **frontier** with `keel ready` and `keel plan`.

## Ticket Types

- **Research** (AFK): Reading primary sources to surface a fact a decision waits on. Resolved by a subagent that calls the Skill tool with "research", attaching cited findings as a comment + `sources[]` on the `keel` ticket.
- **Prototype** (HITL): Call the Skill tool with "prototype". Links the throwaway prototype branch from the `keel` ticket.
- **Grilling** (HITL): Conversation. The default case. Call the Skill tool twice, for "grilling" and "domain-modeling".
- **Task** (HITL or AFK): Manual work that must happen before a decision can be made. Resolved when the work is done; the comment records what was done and any resulting facts.

## Fog of war & Out of scope

- **Ticket when** the question is already sharp, even if blocked.
- **Not yet specified when** you can't yet phrase it sharply; graduate patches as the frontier advances.
- **Out of scope** is work ruled beyond the destination: close any mis-scoped ticket (`keel close <id> --reason "Out of scope: ..."`) and record one line under `## Out of scope` on the map.

## Invocation

Two modes. Never resolve more than one ticket per session (except parallel research tickets).

### Chart the map

1. **Name the destination.** Call the Skill tool twice, for "grilling" and "domain-modeling", to pin down the destination.
2. **Map the frontier.** Grill breadth-first across the space. If no fog surfaces (the whole journey fits in one session), stop and ask the user how they'd like to proceed.
3. **Create the map**: `keel new --type issue --title "<map title>" --label wayfinder:map`.
4. **Create specifiable tickets** (`keel new --type issue --label wayfinder:<type> --parent <map-id>`), then wire blocking edges in a second pass (`keel update <id> --blocked-by <blocker-id>`).
5. **Fire research subagents** in parallel for each `wayfinder:research` ticket, attaching cited findings + `sources[]` to each ticket.
6. Stop: charting is one session's work.

### Work through the map

1. Load the map (`keel show <map-id>`) and inspect the frontier (`keel ready` / `keel plan`).
2. Pick the named ticket or the first frontier ticket.
3. Resolve it per its `wayfinder:<type>` label (`grilling` + `domain-modeling`, `research`, `prototype`, or `task`).
4. Record the resolution as a comment on the ticket, close it (`keel close <id> --reason "<one-line gist>"`), and add a pointer under `## Decisions so far` on the map.
5. Add newly-surfaced tickets, wire blockers, and graduate cleared fog from `## Not yet specified`.
