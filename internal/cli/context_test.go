package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setupContextFixture(t *testing.T) (repo string, ids map[string]string) {
	t.Helper()
	repo = initGitRepo(t)
	ids = make(map[string]string)

	res := execCLI(t, repo, "init")
	if res.ExitCode != 0 {
		t.Fatalf("init failed: %s", res.Stderr)
	}
	declareSystems(t, repo, "auth", "billing")

	// Create source files so anchors/scopes are grounded.
	for _, rel := range []string{"internal/auth/login.go", "internal/auth/token.go", "internal/billing/invoice.go"} {
		abs := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(abs, []byte("package sample\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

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

	// Parent ADR for auth requirements.
	adrAuthYAML := `type: adr
title: Use stateless Session Token signing
status: draft
system: auth
decision: Sign every Session Token with Ed25519 so verification needs no database lookup.
`
	res = execCLIWithInput(t, repo, strings.NewReader(adrAuthYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply adrAuth failed: %s", res.Stderr)
	}
	ids["adr_auth"] = extractID(t, res.Stdout, "ADR-")

	// Billing ADR for explicit ADR mention in --issue.
	adrBillingYAML := `type: adr
title: Idempotent invoice generation
status: draft
system: billing
decision: Require caller-supplied idempotency keys on all invoice creation calls.
`
	res = execCLIWithInput(t, repo, strings.NewReader(adrBillingYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply adrBilling failed: %s", res.Stderr)
	}
	ids["adr_billing"] = extractID(t, res.Stdout, "ADR-")

	// REQ 1: exact implemented_by match on internal/auth/login.go (invariant/automated, derived_from adr_auth)
	reqExactYAML := `type: req
title: Verify Session Token on login
system: auth
status: active
level: invariant
verification: automated
derived_from:
  - ` + ids["adr_auth"] + `
summary: Login must issue a signed Session Token after password verification.
must:
  - Issue a signed Session Token with short expiry.
implemented_by:
  - path: internal/auth/login.go
    how: issues signed session token
verified_by:
  - path: internal/auth/login.go
    how: login test verifies signature
`
	res = execCLIWithInput(t, repo, strings.NewReader(reqExactYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply reqExact failed: %s", res.Stderr)
	}
	ids["req_exact"] = extractID(t, res.Stdout, "REQ-")

	// REQ 2: narrow glob scope internal/auth/*.go (invariant/review)
	reqNarrowYAML := `type: req
title: Auth package error hygiene
system: auth
status: active
level: invariant
verification: review
summary: Auth handlers must never leak internal crypto errors to callers.
scope:
  - internal/auth/*.go
`
	res = execCLIWithInput(t, repo, strings.NewReader(reqNarrowYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply reqNarrow failed: %s", res.Stderr)
	}
	ids["req_narrow"] = extractID(t, res.Stdout, "REQ-")

	// REQ 3: broad glob scope internal/**/*.go (invariant/review)
	reqBroadYAML := `type: req
title: Repo-wide Go review standard
system: auth
status: active
level: invariant
verification: review
summary: Keep exported Go functions documented and concise.
scope:
  - internal/**/*.go
`
	res = execCLIWithInput(t, repo, strings.NewReader(reqBroadYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply reqBroad failed: %s", res.Stderr)
	}
	ids["req_broad"] = extractID(t, res.Stdout, "REQ-")

	// REQ 4: system-level auth flow (system/automated)
	reqSysYAML := `type: req
title: Auth system lifecycle flow
system: auth
status: active
level: behavior
verification: automated
summary: End-to-end authentication flow across login and refresh endpoints.
scope:
  - internal/auth/token.go
verified_by:
  - path: internal/auth/token.go
    how: token lifecycle test
`
	res = execCLIWithInput(t, repo, strings.NewReader(reqSysYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply reqSys failed: %s", res.Stderr)
	}
	ids["req_sys"] = extractID(t, res.Stdout, "REQ-")

	// REQ 5: billing req derived from adr_billing
	reqBillingYAML := `type: req
title: Billing invoice idempotency
system: billing
status: active
level: invariant
verification: automated
derived_from:
  - ` + ids["adr_billing"] + `
summary: Invoice creation must deduplicate by idempotency key.
implemented_by:
  - path: internal/billing/invoice.go
    how: checks idempotency key
verified_by:
  - path: internal/billing/invoice.go
    how: idempotency test
`
	res = execCLIWithInput(t, repo, strings.NewReader(reqBillingYAML), "apply", "-f", "-")
	if res.ExitCode != 0 {
		t.Fatalf("apply reqBilling failed: %s", res.Stderr)
	}
	ids["req_billing"] = extractID(t, res.Stdout, "REQ-")

	return repo, ids
}

func TestContextForPathSpecificityADRAndTerms(t *testing.T) {
	repo, ids := setupContextFixture(t)

	res := execCLI(t, repo, "context", "--for", "internal/auth/login.go")
	if res.ExitCode != 0 {
		t.Fatalf("context --for failed (code %d): %s", res.ExitCode, res.Stderr)
	}

	out := res.Stdout
	// Strict specificity order: exact -> narrow glob -> broad glob -> system-level
	posExact := strings.Index(out, ids["req_exact"])
	posNarrow := strings.Index(out, ids["req_narrow"])
	posBroad := strings.Index(out, ids["req_broad"])
	posSys := strings.Index(out, ids["req_sys"])
	if posExact < 0 || posNarrow < 0 || posBroad < 0 || posSys < 0 {
		t.Fatalf("missing expected reqs in output:\n%s", out)
	}
	if posExact >= posNarrow || posNarrow >= posBroad || posBroad >= posSys {
		t.Errorf("wrong specificity order (exact=%d narrow=%d broad=%d sys=%d):\n%s",
			posExact, posNarrow, posBroad, posSys, out)
	}

	// 1-line parent ADR rationale included.
	if !strings.Contains(out, ids["adr_auth"]) || !strings.Contains(out, "Ed25519") {
		t.Errorf("expected parent ADR %s rationale in output:\n%s", ids["adr_auth"], out)
	}

	// Referenced Term included, unreferenced Term excluded.
	if !strings.Contains(out, "Session Token") {
		t.Errorf("expected referenced Term 'Session Token' in output:\n%s", out)
	}
	if strings.Contains(out, "Ledger Entry") {
		t.Errorf("did not expect unreferenced Term 'Ledger Entry' in output:\n%s", out)
	}
}

func TestContextSystemAndReviewFilter(t *testing.T) {
	repo, ids := setupContextFixture(t)

	// --system billing returns only billing reqs.
	res := execCLI(t, repo, "context", "--system", "billing")
	if res.ExitCode != 0 {
		t.Fatalf("context --system failed: %s", res.Stderr)
	}
	if !strings.Contains(res.Stdout, ids["req_billing"]) {
		t.Errorf("expected billing req %s:\n%s", ids["req_billing"], res.Stdout)
	}
	if strings.Contains(res.Stdout, ids["req_exact"]) {
		t.Errorf("did not expect auth req %s in billing context:\n%s", ids["req_exact"], res.Stdout)
	}

	// --for ... --review keeps review standards & invariants, excludes level: behavior automated.
	res = execCLI(t, repo, "context", "--for", "internal/auth/login.go", "--review")
	if res.ExitCode != 0 {
		t.Fatalf("context --review failed: %s", res.Stderr)
	}
	if !strings.Contains(res.Stdout, ids["req_narrow"]) || !strings.Contains(res.Stdout, ids["req_exact"]) {
		t.Errorf("expected review standard and invariant in --review output:\n%s", res.Stdout)
	}
	if strings.Contains(res.Stdout, ids["req_sys"]) {
		t.Errorf("did not expect system/automated req %s in --review output:\n%s", ids["req_sys"], res.Stdout)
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

	// Synonym expansion ("cookie" -> "Session Token") matches req_exact.
	if !strings.Contains(res.Stdout, ids["req_exact"]) {
		t.Errorf("expected synonym-expanded match %s:\n%s", ids["req_exact"], res.Stdout)
	}
	// Explicit ADR mention pulls in billing req derived from adr_billing and adr_billing itself.
	if !strings.Contains(res.Stdout, ids["req_billing"]) || !strings.Contains(res.Stdout, ids["adr_billing"]) {
		t.Errorf("expected explicit ADR-derived req %s and ADR %s:\n%s", ids["req_billing"], ids["adr_billing"], res.Stdout)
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
description: See `+ids["req_sys"]+`, `+explicitID+` and `+ids["adr_billing"]+`.
`), "apply", "-f", "-")
	assertExitCode(t, res, 0)
	id := extractID(t, res.Stdout, "ISS-")
	out := mustCLI(t, repo, "context", "--issue", id)
	assertContains(t, out, "- auth:", "- billing:", "- "+ids["adr_billing"]+":")
	for _, record := range []string{ids["req_narrow"], ids["req_sys"], ids["req_billing"], billingID, explicitID, textID} {
		if strings.Count(out, "### "+record+":") != 1 {
			t.Fatalf("expected one record %s in:\n%s", record, out)
		}
	}
	if strings.Contains(out, unrelatedID) || strings.Contains(out, "- unrelated:") {
		t.Fatalf("unrelated membership leaked into:\n%s", out)
	}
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
	if !strings.Contains(res.Stdout, ids["req_exact"]) || !strings.Contains(res.Stdout, ids["adr_auth"]) {
		t.Fatalf("expected --diff to include auth req and ADR:\n%s", res.Stdout)
	}
	if strings.Contains(res.Stdout, ids["req_billing"]) {
		t.Fatalf("did not expect untouched billing req in --diff:\n%s", res.Stdout)
	}

	// Commit and verify --base HEAD~1 (which implies --diff) and combining with --for.
	git("add", "internal/auth/login.go")
	git("commit", "-qm", "edit auth")

	res = execCLI(t, repo, "context", "--base", "HEAD~1", "--for", "internal/billing/invoice.go")
	assertExitCode(t, res, 0)
	if !strings.Contains(res.Stdout, ids["req_exact"]) || !strings.Contains(res.Stdout, ids["req_billing"]) {
		t.Fatalf("expected --base + --for union to include auth and billing reqs:\n%s", res.Stdout)
	}

	// --map cannot be combined with --diff or --base.
	res = execCLI(t, repo, "context", "--map", "--diff")
	assertExitCode(t, res, 2)
}
