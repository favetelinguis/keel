---
name: implement
description: "Implement a piece of work based on a spec or set of tickets."
disable-model-invocation: true
---

Implement the work described by the user in the spec or tickets.

1. If the user passes a ticket reference, fetch it with `keel show <id>` and load its Context Packet with `keel context --issue <id>` (if any **Requirement** is omitted, raise `--budget` or run `keel show <req-id>` before editing). State the ticket's title, and claim it with `keel update <id> --claim --actor <name>`. If the reference is ambiguous, ask.

2. Call the Skill tool with `tdd` at the pre-agreed seams. Work in vertical slices: run each test **red** before writing the minimal implementation to turn it green.

3. Run typechecking and single test files regularly, and the full test suite once before committing. Mutate `.keel/` records via `keel` (`keel new`, `keel update`, `keel apply`) rather than editing YAML files directly.

4. Commit your work to the current branch, then call the Skill tool with `code-review` and commit any fixes on top.

5. For a `keel` ticket, verify each acceptance criterion and check it off (`keel update <id> --check-ac <n>`), close the issue (`keel close <id> --reason "<why>"`), and commit the closed issue record.
