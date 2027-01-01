---
name: implement
description: "Implement a piece of work based on a spec or set of tickets."
disable-model-invocation: true
---

Implement the work described by the user in the spec or tickets.

1. For a referenced **Issue**, fetch it with `keel show <id>` and load `keel context --issue <id>` (if any **Requirement** is omitted, raise `--budget` or run `keel show <req-id>` before editing). If the reference is ambiguous, ask. Use **Requirements** to guide the design and the **Issue** to set delivery scope. Respect the broader design without expanding the slice to fulfill every applicable Requirement. Follow [Issue lifecycle](ISSUE-LIFECYCLE.md): confirm the worktree and commit the claim before coding. If working as a delegated `/implement-spec` implementer, verify the coordinator’s claim and leave Issue updates to the coordinator.

2. Call the Skill tool with `tdd` at the pre-agreed seams. Work in vertical slices: run each test **red** before writing the minimal implementation to turn it green.

3. As paths appear or move, update the owning **System**. Revise affected **Requirements** when intended behavior changes; keep acceptance evidence on the **Issue**. Use `keel affected` and `keel context --diff` to review knowledge drift alongside code. Run typechecking and single test files regularly, and the full test suite once before committing. Mutate `.keel/` records via `keel` (`keel new`, `keel update`, `keel apply`) rather than editing YAML files directly.

4. Commit your work to the current branch, then call the Skill tool with `code-review` and commit any fixes on top.

5. For a Keel **Issue**, apply the lifecycle’s verify and close-or-handoff steps on the branch receiving the work. Delegated implementers return per-criterion evidence instead. Report what passed, what remains, and the branch and worktree path.
