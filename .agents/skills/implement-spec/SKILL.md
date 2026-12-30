---
name: implement-spec
description: "Implement the result of /to-spec and /to-tickets in code."
disable-model-invocation: true
---

You have been provided a spec or parent issue. It has `keel` **Issues** associated with it, describing how to implement the work.

Implement the epic on one **integration branch**. Work its dependency graph from the integration worktree: the **frontier** is the set of runnable, unclaimed child Issues. The coordinator owns Issue updates; follow [Issue lifecycle](../implement/ISSUE-LIFECYCLE.md) for claims, evidence, closure, and handoffs.

Delegate all hands-on work, including debugging, to subagents, each started with a fresh context window.

Communication to and from subagents should be sparse. Communicate primarily through **context pointers**: to the spec, tickets, research notes, and previous commits. Don't duplicate information already available via pointers.

**Implementer subagents** should be run in the background where possible for maximum concurrency.

## Steps

1. Read the spec and `keel` **Issues** (`keel show <epic-id>`, `keel plan --epic <epic-id>`, `keel ready --parent <epic-id>`) to understand the task graph.

2. (optional) Use an **exploration subagent** to conduct any exploration required by the tickets - relevant codebase files or external documentation. Ensure the exploration subagent can save files - it should save its markdown notes in a directory outside the repo, accessible by all future subagents. This lets **implementer subagents** focus on implementation rather than exploration.

3. Create or resume the integration branch and worktree. Tell the user its branch and absolute path. Select work with `keel ready --parent <epic-id>` there. Claim and commit each selected child before dispatch, according to the lifecycle. Leave blocked children untouched. If asked for a PR, open a draft after the first implementation merge.

4. Dispatch a fresh **implementer subagent** per claimed Issue, in a separate worktree based on the integration tip containing its claim. The implementer confirms its base and claim, loads `keel context --issue <id>`, uses `tdd`, and commits its changes. Before reporting, incorporate the latest integration tip and report verification evidence for each criterion, plus any unmet ones. The worker leaves Issue state unchanged.

5. Review and integrate accepted changes with a **merger subagent**. Serialize merges and Issue updates on the integration branch. Follow the lifecycle to record evidence, check verified child and epic criteria, and close or hand off each child. Commit before reading `keel ready --parent <epic-id>` again; dispatch newly unblocked children from that tip. If nothing is runnable, use `keel plan --epic <epic-id>` to distinguish active work from unmet dependencies or human checks.

6. Review the integrated change with `code-review` before completing the run; delegate fixes to a fresh implementer. Close the epic only when every child is closed, all epic criteria are verified, and final review is resolved. If a draft PR exists, update its body and include the review reports; mark it ready only when the declared merge criteria are met. If human checks remain, keep the epic open and report the exact handoff.

7. Clean up integrated worker worktrees. Report the integration branch, path, frontier, and unresolved checks. When asked to land the change, merge the reviewed code and `.keel/` commits together into the target branch, then verify the epic plan from the target worktree.
