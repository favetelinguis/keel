package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmptyContextHonorsBudget(t *testing.T) {
	repo := initSystemRepo(t)
	for _, tc := range []struct{ selector, message string }{
		{"--map", "No active systems.\n"},
		{"--diff", "No matching active requirements.\n"},
	} {
		t.Run(tc.selector, func(t *testing.T) {
			if got := mustCLI(t, repo, "context", tc.selector); got != tc.message {
				t.Errorf("default empty output = %q, want %q", got, tc.message)
			}
			args := []string{"context", tc.selector, "--budget", "1"}
			text := mustCLI(t, repo, args...)
			if text != "...\n" {
				t.Errorf("empty output at budget 1 = %q, want bounded marker", text)
			}
			var payload struct {
				Rendered struct {
					Text   string
					Tokens int
				}
			}
			assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, append(args, "--json")...)), &payload))
			if payload.Rendered.Text != text || payload.Rendered.Tokens != 1 {
				t.Errorf("JSON rendering does not match bounded text: %+v", payload.Rendered)
			}
		})
	}
}

func setupContextFixture(t *testing.T) (repo string, ids map[string]string) {
	t.Helper()
	repo = initGitRepo(t)
	ids = make(map[string]string)

	res := execCLI(t, repo, "init")
	if res.ExitCode != 0 {
		t.Fatalf("init failed: %s", res.Stderr)
	}

	// Create source files, then declare their owners.
	for _, rel := range []string{"internal/auth/login.go", "internal/auth/token.go", "internal/billing/invoice.go"} {
		abs := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(abs, []byte("package sample\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	addSystem(t, repo, "auth", "internal/auth")
	addSystem(t, repo, "billing", "internal/billing")

	// Terms: one referenced ("Session Token", avoid: ["cookie"]), one unreferenced ("Ledger Entry").
	termRefYAML := `type: term
name: Session Token
definition: Signed bearer credential proving an authenticated user session.
avoid:
  - cookie
`
	res = execCLIWithInput(t, repo, strings.NewReader(termRefYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply termRef failed: %s", res.Stderr)
	}
	ids["term_ref"] = extractID(t, res.Stdout, "TERM-")

	termUnrefYAML := `type: term
name: Ledger Entry
definition: Immutable double-entry accounting record in billing.
`
	res = execCLIWithInput(t, repo, strings.NewReader(termUnrefYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply termUnref failed: %s", res.Stderr)
	}
	ids["term_unref"] = extractID(t, res.Stdout, "TERM-")

	// Billing ADR for explicit ADR mention in --issue.
	adrBillingYAML := `type: adr
title: Idempotent invoice generation
systems: [billing]
decision: Require caller-supplied idempotency keys on all invoice creation calls.
`
	res = execCLIWithInput(t, repo, strings.NewReader(adrBillingYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply adrBilling failed: %s", res.Stderr)
	}
	ids["adr_billing"] = extractID(t, res.Stdout, "ADR-")

	rules := []struct{ key, title, summary, system string }{
		{"req_token", "Authenticate with a token", "Verify the **Session Token** before serving requests.", "auth"},
		{"req_errors", "Uniform authentication errors", "Use one response for all credential failures.", "auth"},
		{"req_billing", "Persist invoices", "Keep posted invoices immutable.", "billing"},
	}
	for _, r := range rules {
		ids[r.key] = extractID(t, mustCLI(t, repo, "new", "req", r.title, "--system", r.system, "--summary", r.summary), "REQ-")
	}
	return repo, ids
}

func TestContextForPathShowsReferencedTerms(t *testing.T) {
	repo, ids := setupContextFixture(t)
	out := mustCLI(t, repo, "context", "--for", "internal/auth/login.go")
	assertContains(t, out, ids["req_token"], ids["req_errors"], "**Session Token**:")
	for _, absent := range []string{ids["req_billing"], "Ledger Entry"} {
		if strings.Contains(out, absent) {
			t.Fatalf("unrelated %q in context:\n%s", absent, out)
		}
	}
}

func TestContextIssueDynamicAssembly(t *testing.T) {
	repo, ids := setupContextFixture(t)

	// Issue mentions "cookie" (avoid[] synonym for "Session Token") and explicit ADR ID for billing,
	// with no stored touches[] links.
	issueYAML := `type: issue
kind: task
title: Rotate expired cookie credentials
status: open
triage: ready-for-agent
description: Refresh expired cookie values and align with ` + ids["adr_billing"] + `.
`
	res := execCLIWithInput(t, repo, strings.NewReader(issueYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply issue failed: %s", res.Stderr)
	}
	issueID := extractID(t, res.Stdout, "ISS-")

	res = execCLI(t, repo, "context", "--issue", issueID)
	if res.ExitCode != 0 {
		t.Fatalf("context --issue failed: %s", res.Stderr)
	}

	// Synonym expansion ("cookie" -> "Session Token") matches req_token.
	if !strings.Contains(res.Stdout, ids["req_token"]) {
		t.Errorf("expected synonym-expanded match %s:\n%s", ids["req_token"], res.Stdout)
	}
	// Explicit ADR mentions do not imply Requirement membership.
	if strings.Contains(res.Stdout, ids["req_billing"]) || !strings.Contains(res.Stdout, ids["adr_billing"]) {
		t.Errorf("expected the explicit ADR, not an unrelated rule:\n%s", res.Stdout)
	}
}

func TestContextIssueUsesEveryMembership(t *testing.T) {
	repo, ids := setupContextFixture(t)
	declareSystems(t, repo, "unrelated")
	textID := extractID(t, mustCLI(t, repo, "new", "req", "Session Token rotation",
		"--system", "unrelated", "--summary", "Rotate credentials after expiry."), "REQ-")
	billingID := extractID(t, mustCLI(t, repo, "new", "req", "Monthly invoicing",
		"--system", "billing", "--summary", "Send invoices monthly."), "REQ-")
	explicitID := extractID(t, mustCLI(t, repo, "new", "req", "Cold storage",
		"--system", "unrelated", "--summary", "Freeze the archive."), "REQ-")
	unrelatedID := extractID(t, mustCLI(t, repo, "new", "req", "Orchard layout",
		"--system", "unrelated", "--summary", "Space trees evenly."), "REQ-")
	res := execCLIWithInput(t, repo, strings.NewReader(`type: issue
kind: task
title: Replace cookie
systems: [auth, billing]
description: See `+ids["req_token"]+`, `+explicitID+` and `+ids["adr_billing"]+`.
`), "apply", "-f", "-")
	assertExitCode(t, res, 0)
	id := extractID(t, res.Stdout, "ISS-")
	out := mustCLI(t, repo, "context", "--issue", id)
	assertContains(t, out, "- auth:", "- billing:", "- "+ids["adr_billing"]+":")
	for _, record := range []string{ids["req_errors"], ids["req_token"], ids["req_billing"], billingID, explicitID, textID} {
		if strings.Count(out, "### "+record+":") != 1 {
			t.Fatalf("expected one record %s in:\n%s", record, out)
		}
	}
	if strings.Contains(out, unrelatedID) || strings.Contains(out, "- unrelated:") {
		t.Fatalf("unrelated membership leaked into:\n%s", out)
	}

	// A path and an explicit Issue reference can reach the same Requirement.
	// The explicit reference still wins the ranking for that record.
	combined := mustCLI(t, repo, "context", "--for", "internal/auth/login.go", "--issue", id, "--json")
	assertContains(t, combined, `"match_reason": "explicit:`+ids["req_token"]+`"`)
}

func TestContextBudgetTruncationFooter(t *testing.T) {
	repo, _ := setupContextFixture(t)

	res := execCLI(t, repo, "context", "--for", "internal/auth/login.go", "--budget", "80")
	if res.ExitCode != 0 {
		t.Fatalf("context --budget failed: %s", res.Stderr)
	}
	if !strings.Contains(res.Stdout, "more omitted; run keel show") || !strings.Contains(res.Stdout, "or raise --budget") {
		t.Errorf("expected truncation footer under tight budget:\n%s", res.Stdout)
	}

	for _, budget := range []struct {
		flag  string
		bytes int
	}{{"10", 40}, {"1", 4}} {
		args := []string{"context", "--for", "internal/auth/login.go", "--budget", budget.flag}
		out := mustCLI(t, repo, args...)
		if len(out) > budget.bytes {
			t.Fatalf("output exceeded budget %s: %q", budget.flag, out)
		}
		if !strings.Contains(out, "omitted") && out != "...\n" {
			t.Fatalf("missing omission marker: %q", out)
		}
		if again := mustCLI(t, repo, args...); again != out {
			t.Fatalf("unstable budgeted output: %q then %q", out, again)
		}
	}
}

func TestContextDiffAndBase(t *testing.T) {
	repo, ids := setupContextFixture(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.email=a@b", "-c", "user.name=n"}, args...)...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("add", "-A")
	git("commit", "-qm", "base")

	// Modify internal/auth/login.go in working tree -> --diff picks it up.
	assertNoError(t, os.WriteFile(filepath.Join(repo, "internal/auth/login.go"), []byte("package sample\n// edited\n"), 0o644))

	res := execCLI(t, repo, "context", "--diff")
	assertExitCode(t, res, 0)
	if !strings.Contains(res.Stdout, ids["req_token"]) {
		t.Fatalf("expected --diff to include auth req:\n%s", res.Stdout)
	}
	if strings.Contains(res.Stdout, ids["req_billing"]) {
		t.Fatalf("did not expect untouched billing req in --diff:\n%s", res.Stdout)
	}

	// Commit and verify --base HEAD~1 (which implies --diff) and combining with --for.
	git("add", "internal/auth/login.go")
	git("commit", "-qm", "edit auth")

	res = execCLI(t, repo, "context", "--base", "HEAD~1", "--for", "internal/billing/invoice.go")
	assertExitCode(t, res, 0)
	if !strings.Contains(res.Stdout, ids["req_token"]) || !strings.Contains(res.Stdout, ids["req_billing"]) {
		t.Fatalf("expected --base + --for union to include auth and billing reqs:\n%s", res.Stdout)
	}

	// --map cannot be combined with --diff or --base.
	res = execCLI(t, repo, "context", "--map", "--diff")
	assertExitCode(t, res, 2)
}
