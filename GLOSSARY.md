# Keel

A Git-native CLI that unifies issue tracking, dependency-graph triage, and a typed, mechanically verified repository knowledge base.

## Language

**ADR**:
An immutable historical record of a hard-to-reverse architectural decision, sealed upon acceptance and superseded only by a newer **ADR**.
_Avoid_: RFC, design doc, living spec

**Context Packet**:
A single budget-capped summary assembled dynamically by the **Index** for specific file paths, an **Issue**, a **System**, or code review, combining matched **Requirements**, parent **ADR** rationales, and only the referenced **Terms**.
_Avoid_: Prompt dump, doc bundle, context file

**Frontier**:
The set of open, unblocked, unassigned **Issues** eligible to be worked next, ordered oldest-first by creation time.
_Avoid_: Backlog, sprint, priority queue

**Index**:
The gitignored local SQLite and FTS5 cache (`.keel/index.db`) rebuilt incrementally from the **Store** on each CLI invocation.
_Avoid_: Database, source of truth, sync DB

**Issue**:
A tracked unit of work, spec, epic, discovery map, or `wontfix` rejection stored in the **Store** and sequenced by dependencies and **Triage State** rather than numeric priority.
_Avoid_: Ticket, bead, card

**Requirement**:
A living record (`req`) describing either a high-level **System** implementation flow or a targeted behavioral invariant/review standard, anchored to source files, globs, or verification checks.
_Avoid_: Coding standard, living ADR, doc page

**Seal**:
The canonical SHA-256 digest embedded in an accepted **ADR** so tampering can be detected without consulting Git history.
_Avoid_: Signature, checksum, lock

**Store**:
The Git-tracked `.keel/` directory holding one canonical YAML file per record plus repository configuration.
_Avoid_: Vault, wiki, beads dir

**System**:
An optional subsystem or bounded-context identifier declared in repository config to scope and filter records across a flat **Store**.
_Avoid_: Module, package, component, sub-repo

**Term**:
A canonical domain concept with a tight definition and explicit `avoid[]` synonyms, used to keep language consistent across the **Store** and enable synonym-aware search.
_Avoid_: Glossary entry, keyword, tag

**Triage State**:
A first-class, mutually exclusive readiness state on an **Issue** (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`, or omitted for discovery workflows).
_Avoid_: Priority, status label, stage
