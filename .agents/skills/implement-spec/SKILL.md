---
name: implement-spec
description: "Implement the result of /to-spec and /to-tickets in code."
disable-model-invocation: true
---

You have been provided a spec or parent issue. It has `keel` **Issues** associated with it, describing how to implement the work.

The goal is the entire spec implemented on a single **integration branch**, with every `keel` **Issue** closed via `keel close <id> --reason "<why>"` once merged.

The tickets are not a list of steps. They are a **task graph** with blocking relationships (`blocked_by`) between them. This means there is always a **frontier** of tickets ready to be grabbed (`keel ready --parent <epic-id>` or `keel ready`).

Delegate all hands-on work, including debugging, to subagents, each started with a fresh context window.

Communication to and from subagents should be sparse. Communicate primarily through **context pointers**: to the spec, tickets, research notes, and previous commits. Don't duplicate information already available via pointers.

**Implementer subagents** should be run in the background where possible for maximum concurrency.

## Steps

1. Read the spec and `keel` **Issues** (`keel show <epic-id>`, `keel plan --epic <epic-id>`, `keel ready --parent <epic-id>`) to understand the task graph.

2. (optional) Use an **exploration subagent** to conduct any exploration required by the tickets - relevant codebase files or external documentation. Ensure the exploration subagent can save files - it should save its markdown notes in a directory outside the repo, accessible by all future subagents. This lets **implementer subagents** focus on implementation rather than exploration.

3. Create the integration branch. If the user asks for a PR, open a draft PR after the first merge in step 5 (a branch with no commits ahead of main can't open one).

4. Use a fresh **implementer subagent** for each ticket, each in its own worktree on its own branch. Each implementer subagent:
   - confirms its worktree is based on the integration branch before starting, and resets onto it if not;
   - loads its Context Packet with `keel context --issue <id>`;
   - calls the Skill tool with `tdd` to build the ticket;
   - merges the integration branch tip into its own branch before reporting done

5. Once an **implementer subagent** completes, merge its work to the integration branch with a **merger subagent**.

6. If this changes the **frontier** of available tickets (`keel ready --parent <epic-id>`), kick off more **implementer subagents** to work on the new tickets. This allows for maximum concurrency.

7. Once all tickets are complete, call the Skill tool with `code-review` on the integration branch. Fix all issues raised by the code review in a single fresh **implementer subagent**.

8. If a draft PR exists, rewrite its body, comment the code review's reports on it and mark it ready for review. Check off verified acceptance criteria (`keel update <id> --check-ac <n>`) and close each completed **Issue** — including the parent spec epic once its children are closed — with `keel close <id> --reason "<why>"`, then report the integration branch.

9. Clean up all **implementer subagent** worktrees.
