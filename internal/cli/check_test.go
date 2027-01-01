package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckStructuralIntegrity(t *testing.T) {
	t.Run("clean initialized repo passes keel check", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)
		assertExitCode(t, execCLI(t, dir, "new", "term", "Ledger", "--definition", "Canonical append-only journal."), 0)
		assertExitCode(t, execCLI(t, dir, "new", "issue", "Implement ledger", "--kind", "task"), 0)

		res := execCLI(t, dir, "check")
		assertExitCode(t, res, 0)
	})

	t.Run("catches invalid YAML, schema caps, mismatched IDs, dangling edges, cycles, and triage invariants", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		assertNoError(t, os.MkdirAll(filepath.Join(dir, ".keel", "term"), 0o755))
		assertNoError(t, os.MkdirAll(filepath.Join(dir, ".keel", "issue"), 0o755))

		// 1. Invalid YAML file
		badYAMLPath := filepath.Join(dir, ".keel", "term", "TERM-20260405-aaaa.yaml")
		assertNoError(t, os.WriteFile(badYAMLPath, []byte(":\n  - [unclosed"), 0o644))

		// 2. Brevity cap violation (term definition > 280 chars)
		longDef := strings.Repeat("a", 281)
		capPath := filepath.Join(dir, ".keel", "term", "TERM-20260405-bbbb.yaml")
		assertNoError(t, os.WriteFile(capPath, []byte(
			"id: TERM-20260405-bbbb\ntype: term\nname: TooLong\ndefinition: "+longDef+"\ncreated_at: 2026-04-05T12:00:00Z\nupdated_at: 2026-04-05T12:00:00Z\n",
		), 0o644))

		// 3. Mismatched filename vs ID (and duplicate ID)
		dupPath := filepath.Join(dir, ".keel", "term", "TERM-20260405-cccc.yaml")
		assertNoError(t, os.WriteFile(dupPath, []byte(
			"id: TERM-20260405-bbbb\ntype: term\nname: Dup\ndefinition: Short def.\ncreated_at: 2026-04-05T12:00:00Z\nupdated_at: 2026-04-05T12:00:00Z\n",
		), 0o644))

		// 4. Dangling edge target + triage invariant violation (wontfix on open issue)
		iss1Path := filepath.Join(dir, ".keel", "issue", "ISS-20260405-1111.yaml")
		assertNoError(t, os.WriteFile(iss1Path, []byte(
			"id: ISS-20260405-1111\ntype: issue\nkind: task\ntitle: Bad issue\nstatus: open\ntriage: wontfix\nparent: ISS-20260405-9999\ncreated_at: 2026-04-05T12:00:00Z\nupdated_at: 2026-04-05T12:00:00Z\n",
		), 0o644))

		// 5. non_triage_labels forbidding triage
		iss2Path := filepath.Join(dir, ".keel", "issue", "ISS-20260405-2222.yaml")
		assertNoError(t, os.WriteFile(iss2Path, []byte(
			"id: ISS-20260405-2222\ntype: issue\nkind: task\ntitle: Non triage\nstatus: open\ntriage: needs-triage\nlabels:\n  - wayfinder:sync\ncreated_at: 2026-04-05T12:00:00Z\nupdated_at: 2026-04-05T12:00:00Z\n",
		), 0o644))

		// 6. blocked_by cycle between ISS-3333 and ISS-4444
		iss3Path := filepath.Join(dir, ".keel", "issue", "ISS-20260405-3333.yaml")
		assertNoError(t, os.WriteFile(iss3Path, []byte(
			"id: ISS-20260405-3333\ntype: issue\nkind: task\ntitle: Cycle A\nstatus: open\ntriage: needs-triage\nblocked_by:\n  - ISS-20260405-4444\ncreated_at: 2026-04-05T12:00:00Z\nupdated_at: 2026-04-05T12:00:00Z\n",
		), 0o644))
		iss4Path := filepath.Join(dir, ".keel", "issue", "ISS-20260405-4444.yaml")
		assertNoError(t, os.WriteFile(iss4Path, []byte(
			"id: ISS-20260405-4444\ntype: issue\nkind: task\ntitle: Cycle B\nstatus: open\ntriage: needs-triage\nblocked_by:\n  - ISS-20260405-3333\ncreated_at: 2026-04-05T12:00:00Z\nupdated_at: 2026-04-05T12:00:00Z\n",
		), 0o644))

		res := execCLI(t, dir, "check")
		assertExitCode(t, res, 1)

		out := res.Stdout + res.Stderr
		for _, want := range []string{
			"TERM-20260405-aaaa",
			"TERM-20260405-bbbb",
			"TERM-20260405-cccc",
			"ISS-20260405-1111",
			"ISS-20260405-9999",
			"ISS-20260405-2222",
			"cycle",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("expected diagnostic containing %q in output:\n%s", want, out)
			}
		}
	})
}

func TestCheckRejectsRetiredPolicyField(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	policyPath := filepath.Join(dir, ".keel", "policy.yaml")
	assertNoError(t, os.WriteFile(policyPath, []byte("check:\n  superseded_adr_ref: error\n"), 0o644))
	res := execCLI(t, dir, "check")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, "policy.yaml", "superseded_adr_ref")

	assertNoError(t, os.WriteFile(policyPath, []byte("check:\n  glossary_avoid: error\n"), 0o644))
	assertExitCode(t, execCLI(t, dir, "check"), 0)
}

func TestCheckPolicyLints(t *testing.T) {
	t.Run("glossary_avoid flags current ADRs and Issues, skips term.avoid and source code", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		// Define term Ledger with avoid: [journal]
		assertExitCode(t, execCLI(t, dir, "new", "term", "Ledger", "--definition", "Canonical append-only store.", "--avoid", "journal"), 0)

		// Source code containing "journal" must NOT be flagged.
		assertNoError(t, os.WriteFile(filepath.Join(dir, "journal.go"), []byte("package main\n// journal comment\nfunc journal() {}\n"), 0o644))

		// Source code and term.avoid are not lint targets.
		assertExitCode(t, execCLI(t, dir, "check"), 0)

		declareSystems(t, dir, "ledger")
		adrID := extractID(t, mustCLI(t, dir, "new", "adr", "Journal choice", "--system", "ledger", "--decision", "Historical journal note."), "ADR-")

		// Mutable issue using avoided synonym "journal" MUST be flagged (default: error).
		assertExitCode(t, execCLI(t, dir, "new", "issue", "Refactor journal writer", "--kind", "task"), 0)
		res := execCLI(t, dir, "check")
		assertExitCode(t, res, 1)
		assertContains(t, res.Stderr, adrID, "ISS-")
		if !strings.Contains(res.Stderr, "glossary_avoid") || !strings.Contains(res.Stderr, "journal") {
			t.Fatalf("expected glossary_avoid error for 'journal', got:\n%s", res.Stderr)
		}
	})

	t.Run("undefined_bold_term warns by default, passes for known terms, and respects error/off", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		assertExitCode(t, execCLI(t, dir, "new", "term", "Ledger", "--definition", "Canonical store."), 0)
		declareSystems(t, dir, "ledger")
		// ADR referencing known **Ledger** and unknown **GhostTerm**.
		assertExitCode(t, execCLI(t, dir, "new", "adr", "Ledger decision", "--system", "ledger", "--decision", "Uses **Ledger** and **GhostTerm**."), 0)

		// Default: warn -> exit 0, warns on GhostTerm, not on Ledger.
		resWarn := execCLI(t, dir, "check")
		assertExitCode(t, resWarn, 0)
		if !strings.Contains(resWarn.Stderr, "GhostTerm") || strings.Contains(resWarn.Stderr, "Ledger") {
			t.Fatalf("expected warning only for GhostTerm, got:\n%s", resWarn.Stderr)
		}

		// Policy: error -> exit 1
		polPath := filepath.Join(dir, ".keel", "policy.yaml")
		assertNoError(t, os.WriteFile(polPath, []byte("check:\n  glossary_avoid: error\n  undefined_bold_term: error\n"), 0o644))
		resErr := execCLI(t, dir, "check")
		assertExitCode(t, resErr, 1)
		if !strings.Contains(resErr.Stderr, "GhostTerm") {
			t.Fatalf("expected error for GhostTerm, got:\n%s", resErr.Stderr)
		}
	})
}

func extractID(t *testing.T, output, prefix string) string {
	t.Helper()
	for _, field := range strings.Fields(output) {
		clean := strings.Trim(field, ".,:;()[]{}")
		if strings.HasPrefix(clean, prefix) {
			return clean
		}
	}
	t.Fatalf("could not find ID with prefix %q in:\n%s", prefix, output)
	return ""
}
