package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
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

func runGitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestCheckADRImmutability(t *testing.T) {
	t.Run("layer 1 catches manual edit to accepted ADR without git commits", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		res := execCLI(t, dir, "new", "adr", "Use SQLite", "--decision", "Use pure-Go SQLite.")
		assertExitCode(t, res, 0)
		adrID := extractID(t, res.Stdout, "ADR-")
		assertExitCode(t, execCLI(t, dir, "update", adrID, "--accept"), 0)

		// Valid accepted ADR passes on zero-commit repo (Layer 2 gracefully skipped).
		assertExitCode(t, execCLI(t, dir, "check"), 0)

		// Manually tamper with decision without updating seal.
		adrPath := filepath.Join(dir, ".keel", "adr", adrID+".yaml")
		data, err := os.ReadFile(adrPath)
		assertNoError(t, err)
		tampered := strings.Replace(string(data), "Use pure-Go SQLite.", "Use Postgres instead.", 1)
		assertNoError(t, os.WriteFile(adrPath, []byte(tampered), 0o644))

		chk := execCLI(t, dir, "check")
		assertExitCode(t, chk, 1)
		if !strings.Contains(chk.Stderr, "seal") || !strings.Contains(chk.Stderr, adrID) {
			t.Fatalf("expected layer 1 seal error for %s, got:\n%s", adrID, chk.Stderr)
		}
	})

	t.Run("layer 2 catches re-sealing and deletion across branches and on default branch", func(t *testing.T) {
		dir := initGitRepo(t)
		runGitOut(t, dir, "checkout", "-b", "main")
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		res := execCLI(t, dir, "new", "adr", "Use Canonical YAML", "--decision", "Store records as YAML.")
		assertExitCode(t, res, 0)
		adrID := extractID(t, res.Stdout, "ADR-")
		assertExitCode(t, execCLI(t, dir, "update", adrID, "--accept"), 0)
		adrPath := filepath.Join(dir, ".keel", "adr", adrID+".yaml")

		runGitOut(t, dir, "add", ".")
		runGitOut(t, dir, "commit", "-m", "initial commit with accepted ADR")
		baseCommit := runGitOut(t, dir, "rev-parse", "HEAD")

		// Clean on main passes.
		assertExitCode(t, execCLI(t, dir, "check"), 0)

		// Helper to tamper + re-seal the accepted ADR (bypasses Layer 1, caught by Layer 2).
		resealADR := func(newDecision string) {
			adr, err := store.LoadADRFile(adrPath)
			assertNoError(t, err)
			adr.Decision = newDecision
			newSeal, err := adr.ComputeSeal()
			assertNoError(t, err)
			adr.Seal = newSeal
			raw, err := model.MarshalCanonicalYAML(adr)
			assertNoError(t, err)
			assertNoError(t, os.WriteFile(adrPath, raw, 0o644))
		}

		// On main, uncommitted re-seal is caught against HEAD.
		resealADR("Store records as JSON.")
		chkMain := execCLI(t, dir, "check")
		assertExitCode(t, chkMain, 1)
		if !strings.Contains(chkMain.Stderr, adrID) {
			t.Fatalf("expected layer 2 error on main for %s, got:\n%s", adrID, chkMain.Stderr)
		}

		// Restore on main, switch to feature branch, commit re-sealed ADR.
		runGitOut(t, dir, "checkout", "--", ".")
		runGitOut(t, dir, "checkout", "-b", "feat/tamper")
		resealADR("Store records as TOML.")
		runGitOut(t, dir, "add", ".")
		runGitOut(t, dir, "commit", "-m", "tamper and reseal ADR")

		// Default base on branch is merge-base(HEAD, main) -> catches committed re-seal.
		chkBranch := execCLI(t, dir, "check")
		assertExitCode(t, chkBranch, 1)
		if !strings.Contains(chkBranch.Stderr, adrID) {
			t.Fatalf("expected layer 2 error on branch for %s, got:\n%s", adrID, chkBranch.Stderr)
		}

		// Explicit --base <ref> also catches it.
		chkBase := execCLI(t, dir, "check", "--base", baseCommit)
		assertExitCode(t, chkBase, 1)

		// Deleting previously accepted ADR on branch is caught.
		assertNoError(t, os.Remove(adrPath))
		runGitOut(t, dir, "add", ".")
		runGitOut(t, dir, "commit", "-m", "delete accepted ADR")
		chkDel := execCLI(t, dir, "check")
		assertExitCode(t, chkDel, 1)
		if !strings.Contains(chkDel.Stderr, adrID) || !strings.Contains(strings.ToLower(chkDel.Stderr), "delet") {
			t.Fatalf("expected layer 2 deletion error for %s, got:\n%s", adrID, chkDel.Stderr)
		}
	})
}

func TestCheckRequirementDiskAnchors(t *testing.T) {
	t.Run("valid active automated and review requirements pass", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		assertNoError(t, os.MkdirAll(filepath.Join(dir, "pkg", "auth"), 0o755))
		assertNoError(t, os.WriteFile(filepath.Join(dir, "pkg", "auth", "token.go"), []byte("package auth\n\nfunc VerifyToken() bool { return true }\n"), 0o644))
		assertNoError(t, os.WriteFile(filepath.Join(dir, "pkg", "auth", "token_test.go"), []byte("package auth\n\nfunc TestVerifyToken() {}\n"), 0o644))

		assertNoError(t, os.MkdirAll(filepath.Join(dir, ".keel", "req"), 0o755))
		validAuto := `id: REQ-20260405-1111
type: req
title: Verify Auth Tokens
status: active
level: invariant
verification: automated
summary: All tokens must be verified before use.
scope:
  - pkg/auth/*.go
implemented_by:
  - path: pkg/auth/token.go
    symbol: VerifyToken
    how: Validates token signature and expiry.
verified_by:
  - path: pkg/auth/token_test.go
    symbol: TestVerifyToken
    how: Asserts valid and expired token handling.
created_at: 2026-04-05T12:00:00Z
updated_at: 2026-04-05T12:00:00Z
`
		validReview := `id: REQ-20260405-2222
type: req
title: Review Auth Standards
status: active
level: invariant
verification: review
summary: Auth package follows review checklist.
scope:
  - pkg/auth/**
created_at: 2026-04-05T12:00:00Z
updated_at: 2026-04-05T12:00:00Z
`
		assertNoError(t, os.WriteFile(filepath.Join(dir, ".keel", "req", "REQ-20260405-1111.yaml"), []byte(validAuto), 0o644))
		assertNoError(t, os.WriteFile(filepath.Join(dir, ".keel", "req", "REQ-20260405-2222.yaml"), []byte(validReview), 0o644))

		assertExitCode(t, execCLI(t, dir, "check"), 0)
	})

	t.Run("catches missing paths, unresolved symbols, unmatched globs, and missing active coverage", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		assertNoError(t, os.MkdirAll(filepath.Join(dir, "pkg", "auth"), 0o755))
		assertNoError(t, os.WriteFile(filepath.Join(dir, "pkg", "auth", "token.go"), []byte("package auth\n\nfunc VerifyToken() bool { return true }\n"), 0o644))

		assertNoError(t, os.MkdirAll(filepath.Join(dir, ".keel", "req"), 0o755))

		// Bad paths, bad symbol, unmatched glob, missing verified_by on automated req
		badReq1 := `id: REQ-20260405-aaaa
type: req
title: Broken Anchors
status: active
level: behavior
verification: automated
summary: Broken anchors test.
scope:
  - nonexistent/**/*.go
implemented_by:
  - path: pkg/auth/missing.go
    how: Does not exist on disk.
  - path: pkg/auth/token.go
    symbol: MissingSymbol
    how: Symbol does not exist in file.
created_at: 2026-04-05T12:00:00Z
updated_at: 2026-04-05T12:00:00Z
`
		// Active req with neither implemented_by nor scope
		badReq2 := `id: REQ-20260405-bbbb
type: req
title: Unanchored Active Req
status: active
level: invariant
verification: review
summary: Active req without scope or implemented_by.
created_at: 2026-04-05T12:00:00Z
updated_at: 2026-04-05T12:00:00Z
`
		assertNoError(t, os.WriteFile(filepath.Join(dir, ".keel", "req", "REQ-20260405-aaaa.yaml"), []byte(badReq1), 0o644))
		assertNoError(t, os.WriteFile(filepath.Join(dir, ".keel", "req", "REQ-20260405-bbbb.yaml"), []byte(badReq2), 0o644))

		res := execCLI(t, dir, "check")
		assertExitCode(t, res, 1)

		for _, want := range []string{
			"pkg/auth/missing.go",
			"MissingSymbol",
			"nonexistent/**/*.go",
			"verified_by",
			"REQ-20260405-bbbb",
		} {
			if !strings.Contains(res.Stderr, want) {
				t.Errorf("expected diagnostic containing %q in stderr:\n%s", want, res.Stderr)
			}
		}
	})
}

func TestCheckPolicyLints(t *testing.T) {
	t.Run("superseded_adr_ref defaults to error and respects warn/off policy", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		assertNoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644))

		// Create & accept ADR1, then create & accept ADR2 superseding ADR1.
		r1 := execCLI(t, dir, "new", "adr", "Use JSON", "--decision", "Use JSON.")
		assertExitCode(t, r1, 0)
		adr1 := extractID(t, r1.Stdout, "ADR-")
		assertExitCode(t, execCLI(t, dir, "update", adr1, "--accept"), 0)

		r2 := execCLI(t, dir, "new", "adr", "Use YAML", "--decision", "Use YAML.", "--supersedes", adr1)
		assertExitCode(t, r2, 0)
		adr2 := extractID(t, r2.Stdout, "ADR-")
		assertExitCode(t, execCLI(t, dir, "update", adr2, "--accept"), 0)

		// Active req derived_from superseded ADR1.
		assertNoError(t, os.MkdirAll(filepath.Join(dir, ".keel", "req"), 0o755))
		reqYAML := "id: REQ-20260405-1111\ntype: req\ntitle: Storage Format\nstatus: active\nlevel: invariant\nverification: review\nderived_from:\n  - " + adr1 + "\nsummary: Must follow storage format.\nscope:\n  - main.go\ncreated_at: 2026-04-05T12:00:00Z\nupdated_at: 2026-04-05T12:00:00Z\n"
		assertNoError(t, os.WriteFile(filepath.Join(dir, ".keel", "req", "REQ-20260405-1111.yaml"), []byte(reqYAML), 0o644))

		// Default policy: error -> exit 1
		resErr := execCLI(t, dir, "check")
		assertExitCode(t, resErr, 1)
		if !strings.Contains(resErr.Stderr, "superseded_adr_ref") || !strings.Contains(resErr.Stderr, adr1) {
			t.Fatalf("expected superseded_adr_ref error for %s, got:\n%s", adr1, resErr.Stderr)
		}

		// Policy: warn -> exit 0 with warning
		polPath := filepath.Join(dir, ".keel", "policy.yaml")
		assertNoError(t, os.WriteFile(polPath, []byte("check:\n  superseded_adr_ref: warn\n  glossary_avoid: error\n  undefined_bold_term: warn\n"), 0o644))
		resWarn := execCLI(t, dir, "check")
		assertExitCode(t, resWarn, 0)
		if !strings.Contains(resWarn.Stderr, "superseded_adr_ref") {
			t.Fatalf("expected superseded_adr_ref warning on stderr, got:\n%s", resWarn.Stderr)
		}

		// Policy: off -> exit 0 with no warning
		assertNoError(t, os.WriteFile(polPath, []byte("check:\n  superseded_adr_ref: off\n  glossary_avoid: error\n  undefined_bold_term: warn\n"), 0o644))
		resOff := execCLI(t, dir, "check")
		assertExitCode(t, resOff, 0)
		if strings.Contains(resOff.Stderr, "superseded_adr_ref") {
			t.Fatalf("expected no superseded_adr_ref diagnostic when off, got:\n%s", resOff.Stderr)
		}
	})

	t.Run("glossary_avoid flags mutable records, skips term.avoid, accepted ADRs, and source code", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		// Define term Ledger with avoid: [journal]
		assertExitCode(t, execCLI(t, dir, "new", "term", "Ledger", "--definition", "Canonical append-only store.", "--avoid", "journal"), 0)

		// Source code containing "journal" must NOT be flagged.
		assertNoError(t, os.WriteFile(filepath.Join(dir, "journal.go"), []byte("package main\n// journal comment\nfunc journal() {}\n"), 0o644))

		// Accepted ADR containing "journal" must NOT be flagged.
		rADR := execCLI(t, dir, "new", "adr", "Legacy Journal", "--decision", "Historical journal note.")
		assertExitCode(t, rADR, 0)
		adrID := extractID(t, rADR.Stdout, "ADR-")
		assertExitCode(t, execCLI(t, dir, "update", adrID, "--accept"), 0)

		// Clean so far (term.avoid[], accepted ADR, and source code all skipped).
		assertExitCode(t, execCLI(t, dir, "check"), 0)

		// Mutable issue using avoided synonym "journal" MUST be flagged (default: error).
		assertExitCode(t, execCLI(t, dir, "new", "issue", "Refactor journal writer", "--kind", "task"), 0)
		res := execCLI(t, dir, "check")
		assertExitCode(t, res, 1)
		if !strings.Contains(res.Stderr, "glossary_avoid") || !strings.Contains(res.Stderr, "journal") {
			t.Fatalf("expected glossary_avoid error for 'journal', got:\n%s", res.Stderr)
		}
	})

	t.Run("undefined_bold_term warns by default, passes for known terms, and respects error/off", func(t *testing.T) {
		dir := initGitRepo(t)
		assertExitCode(t, execCLI(t, dir, "init"), 0)

		assertExitCode(t, execCLI(t, dir, "new", "term", "Ledger", "--definition", "Canonical store."), 0)
		// Draft ADR referencing known **Ledger** and unknown **GhostTerm**.
		assertExitCode(t, execCLI(t, dir, "new", "adr", "Draft Decision", "--decision", "Uses **Ledger** and **GhostTerm**."), 0)

		// Default: warn -> exit 0, warns on GhostTerm, not on Ledger.
		resWarn := execCLI(t, dir, "check")
		assertExitCode(t, resWarn, 0)
		if !strings.Contains(resWarn.Stderr, "GhostTerm") || strings.Contains(resWarn.Stderr, "Ledger") {
			t.Fatalf("expected warning only for GhostTerm, got:\n%s", resWarn.Stderr)
		}

		// Policy: error -> exit 1
		polPath := filepath.Join(dir, ".keel", "policy.yaml")
		assertNoError(t, os.WriteFile(polPath, []byte("check:\n  superseded_adr_ref: error\n  glossary_avoid: error\n  undefined_bold_term: error\n"), 0o644))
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
