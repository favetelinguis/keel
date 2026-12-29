# 05: Immutable ADRs with Seal and forward-only supersession

**What to build:** Deliver the complete **ADR** vertical slice with draft authoring, cryptographic sealing upon acceptance, write guards preventing modification of accepted **ADRs**, and forward-only supersession whose effective status is computed dynamically by the **Index**.

**Blocked by:** 02: Core Store, ephemeral SQLite FTS5 Index, and `term` vertical slice

**Status:** ready-for-agent

- [ ] `keel new adr` (flags and `--template`) and `keel apply -f -` create `status: draft` **ADRs** (`ADR-<YYYYMMDD>-<4-hex>`) with `title`, optional `system`, `decision` (≤1200 chars), `options[]` (`{name, rationale}`), `consequences[]`, `supersedes[]`, and inline `sources[]` (`{url, note}`)
- [ ] Draft **ADRs** can be freely updated via `apply` and `update` before acceptance
- [ ] `keel update <id> --accept` validates the draft **ADR**, transitions it to `status: accepted`, stamps `accepted_at`, computes and embeds `seal: sha256:<hex>` over canonical YAML with `seal` omitted, and writes it atomically
- [ ] Any attempt to mutate an `accepted` **ADR** through `apply` or `update` is refused with a non-zero exit code and a self-correcting stderr hint instructing the caller to create a new **ADR** with `supersedes: [<id>]`
- [ ] The **Index** computes effective `superseded_by[]` from incoming `supersedes[]` edges without modifying older accepted **ADR** files, and `keel list` / `keel show` clearly display both `accepted` and effective `superseded` state
