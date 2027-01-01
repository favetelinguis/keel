---
name: ask-keel
description: Ask which skill or flow fits your situation. A router over the embedded keel skills.
disable-model-invocation: true
---

# Ask Keel

You don't remember every skill, so ask.

Before stating what a skill does or recommending a step be skipped, read that skill's `SKILL.md`: the summaries here are for orientation only.

A **flow** is a path through the skills. Most paths run along one **main flow**, and three **on-ramps** merge onto it. Everything else is standalone, or a vocabulary layer that runs underneath.

## The main flow: idea → ship

The route most work travels. You have an idea and want it built.

1. **`/grill-with-docs`** sharpens the idea by interview. It is stateful, recording **Terms**, **ADRs**, **Requirements**, and **Systems** in `keel` as decisions crystallise.
2. **Branch: can you settle every question in conversation?** If a question needs a runnable answer (state, business logic, a UI you have to see), detour through a prototype, bridged by **`/handoff`** in both directions:
   - **`/handoff`** out, then open a fresh session against that handoff,
   - **`/prototype`** to answer the question with throwaway code,
   - **`/handoff`** back what you learned, and record the verdict on the `keel` issue.
3. **Branch: is this a multi-session build?**
   - **Yes** → **`/to-spec`** (turn the thread into a spec issue in `keel`), then **`/to-tickets`** to split it into tracer-bullet `keel` issues, each declaring its native **blocking edges**. Then work the tickets one of two ways:
     - **`/implement`** per ticket, **`/clear`ing context between each one**. Use `keel ready` to grab the next unblocked ticket. Each run needs only its ticket and `keel context --issue <id>`, so the last one's context is disposable.
     - **`/implement-spec`** for the whole spec in one run. It reads the `keel` task graph, runs implementer subagents across the ready **frontier** in parallel, and lands everything on one **integration branch**.
   - **No** → **`/implement`** right here, in the same context window.

   Either way, the code gets built by driving **`/tdd`** (one red-green slice at a time) and closes out with **`/code-review`**, a two-axis review (Standards + Spec) of the diff. `/implement` runs both per ticket; `/implement-spec`'s implementers each drive `/tdd`, and it runs one `/code-review` over the integration branch. Reach for **`/tdd`** on its own when you just want to build a concrete behaviour test-first without a full spec, and **`/code-review`** on its own whenever you want to review a branch or PR against a fixed point.

   When the work goes up as a pull request, **`/pr`** shapes the body: the smallest visual that shows the change, before/after evidence that it works, and a one-way or two-way door call.

4. **`/retro`** closes the loop. After a build, and especially one that went sideways, it looks back over the session and suggests changes to the agent's **environment**, not the code: navigation pointers, automated checks, `keel` requirements, skills, and tooling. Mechanical mistakes become deterministic checks; keep workflow judgement calls in skills and binding product rules in **Requirements**.

### Context hygiene

Keep steps 1–3 in **one unbroken context window** (don't compact or clear until after `/to-tickets`) so the grilling, spec, and tickets all build on the same thinking. Each `/implement` then starts fresh, working from the `keel` issue and its context packet. Run `/retro` in the session it's looking back on, before you clear.

The limit on this is the **smart zone** (~150k tokens on state-of-the-art models). If a session approaches it before `/to-tickets`, `/compact` at the nearest phase boundary and carry on (see [PHASE-BOUNDARIES.md](PHASE-BOUNDARIES.md)).

## On-ramps

A starting situation that generates work, then merges onto the main flow.

- **Bugs and requests piling up** → **`/triage`**. It moves `keel` issues through triage states (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`) and produces agent-ready briefs, which **`/implement`** later picks up. Triage is for raw incoming issues; tickets from `/to-tickets` are already `ready-for-agent`.
- **Something's broken** → **`/diagnosing-bugs`**. For the hard ones: the bug that resists a first glance, the intermittent flake, the regression. It refuses to theorise until it has a **tight feedback loop** (one command that already goes red on *this* bug), then fixes with a regression test.
- **A huge, foggy effort: too big for one session** → **`/wayfinder`**. When the way from here to the destination isn't visible yet, it charts a **shared map** of **decision tickets** in `keel` and resolves them one at a time, producing **decisions, not deliverables**, until the fog clears. Then hand off to **`/to-spec`** → **`/to-tickets`** → **`/implement`**.

## Codebase health

- **`/improve-codebase-architecture`** surfaces **deepening opportunities**; picking one generates an idea you can take into `/grill-with-docs`. **`/codebase-design`** is the bench you design the chosen one on.

## Vocabulary underneath

Two model-invoked references that run *beneath* the other skills:

- **`/domain-modeling`**: sharpen the project's *domain* language and record **Terms**, **ADRs**, **Requirements**, and **Systems** in `keel`.
- **`/codebase-design`**: the deep-module vocabulary (module, interface, depth, seam, adapter, leverage, locality) for designing a module's *shape*.

## Phase boundaries

At the boundary between two phases you have five options: **Continue**, **`/clear`**, **`/handoff`**, **Subagent**, or **`/compact`**. Read [PHASE-BOUNDARIES.md](PHASE-BOUNDARIES.md) for the ordered decision tree.

## Standalone

- **`/grilling`**: the interview primitive itself (rounds, frontier, facts vs decisions) with no wrapper around it.
- **`/prototype`**: a small throwaway program that answers one design question (logic or UI), captured on a `prototype/<name>` branch and linked from the `keel` issue.
- **`/research`**: delegate primary-source reading legwork to a background agent, attaching cited findings as a `keel` issue comment with `sources[]`.
- **`/wait-what`**: re-pitch the last message in plain English using the project's `keel` domain **Terms**.
- **`/writing-for-agents`**: reference for writing skills, `AGENTS.md`, and `.keel/` knowledge records.

## Precondition

Run `keel init` (and `keel install`) so `.keel/` and `.agents/skills/` are initialized in the repository.
