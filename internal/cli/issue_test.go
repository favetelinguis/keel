package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/favetelinguis/keel/internal/cli"
)

func TestNewIssueAndTriagePolicy(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	t.Run("creates issue with defaults and no priority field", func(t *testing.T) {
		res := execCLICustom(t, cli.Options{
			WorkDir: dir,
			Rand:    bytes.NewReader([]byte{0xab, 0xcd}),
		}, "new", "issue", "Add OAuth login", "--kind", "feature")
		assertExitCode(t, res, 0)

		if !strings.Contains(res.Stdout, "ISS-20260405-abcd") {
			t.Fatalf("expected issue ID in stdout, got:\n%s", res.Stdout)
		}

		raw, err := os.ReadFile(filepath.Join(dir, ".keel", "issue", "ISS-20260405-abcd.yaml"))
		assertNoError(t, err)
		yamlText := string(raw)
		if strings.Contains(yamlText, "priority:") {
			t.Fatalf("issue YAML must not contain priority field:\n%s", yamlText)
		}
		if !strings.Contains(yamlText, "status: open") {
			t.Fatalf("expected status: open in YAML:\n%s", yamlText)
		}
		if !strings.Contains(yamlText, "triage: needs-triage") {
			t.Fatalf("expected triage: needs-triage in YAML:\n%s", yamlText)
		}
	})

	t.Run("supports template flag without writing", func(t *testing.T) {
		res := execCLICustom(t, cli.Options{
			WorkDir: dir,
			Rand:    bytes.NewReader([]byte{0x11, 0x22}),
		}, "new", "issue", "--template")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "type: issue") || !strings.Contains(res.Stdout, "acceptance_criteria:") {
			t.Fatalf("expected starter issue YAML, got:\n%s", res.Stdout)
		}
	})

	t.Run("non-triage label omits triage by default and rejects explicit --triage", func(t *testing.T) {
		res := execCLICustom(t, cli.Options{
			WorkDir: dir,
			Rand:    bytes.NewReader([]byte{0x33, 0x44}),
		}, "new", "issue", "Discovery map", "--kind", "spike", "--label", "wayfinder:map")
		assertExitCode(t, res, 0)

		showRes := execCLI(t, dir, "show", "ISS-20260405-3344", "--json")
		assertExitCode(t, showRes, 0)
		var got map[string]any
		assertNoError(t, json.Unmarshal([]byte(showRes.Stdout), &got))
		if _, hasTriage := got["triage"]; hasTriage {
			t.Fatalf("expected triage to be omitted for wayfinder:* issue, got %v", got["triage"])
		}

		badRes := execCLI(t, dir, "new", "issue", "Bad discovery", "--kind", "spike", "--label", "wayfinder:map", "--triage", "ready-for-agent")
		assertExitCode(t, badRes, 1)
		if !strings.Contains(badRes.Stderr, "non-triage label") {
			t.Fatalf("expected self-correcting non-triage label error, got:\n%s", badRes.Stderr)
		}
	})

	t.Run("rejects invalid kind and invalid triage enum", func(t *testing.T) {
		badKind := execCLI(t, dir, "new", "issue", "Bad kind", "--kind", "story")
		assertExitCode(t, badKind, 1)

		badTriage := execCLI(t, dir, "new", "issue", "Bad triage", "--kind", "task", "--triage", "p0")
		assertExitCode(t, badTriage, 1)
	})
}

func assertIssueSystems(t *testing.T, dir, id string, want ...string) {
	t.Helper()
	var got struct {
		Systems []string        `json:"systems"`
		System  json.RawMessage `json:"system"`
	}
	out := mustCLI(t, dir, "show", id, "--json")
	assertNoError(t, json.Unmarshal([]byte(out), &got))
	if !slices.Equal(got.Systems, want) || got.System != nil {
		t.Fatalf("expected systems %v and no singular system: %s", want, out)
	}
}

func TestIssueMembershipWrites(t *testing.T) {
	dir := initGitRepo(t)
	mustCLI(t, dir, "init")
	bad := execCLI(t, dir, "new", "issue", "No catalog", "--system", "alpha")
	assertExitCode(t, bad, 1)
	assertContains(t, bad.Stderr, "alpha", "keel new system")

	for _, slug := range []string{"alpha", "beta"} {
		mustCLI(t, dir, "new", "system", slug, "--slug", slug, "--summary", "Owns work")
	}
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"zero", nil}, {"one", []string{"alpha"}}, {"several", []string{"alpha", "beta"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var flags []string
			for _, slug := range tc.want {
				flags = append(flags, "--system", slug)
			}
			id := extractCreatedID(t, mustCLI(t, dir, append([]string{"new", "issue", tc.name}, flags...)...), "ISS")
			assertIssueSystems(t, dir, id, tc.want...)

			template := mustCLI(t, dir, append([]string{"new", "issue", "--template"}, flags...)...)
			created := execCLIWithInput(t, dir, strings.NewReader(template), "apply", "-f", "-")
			assertExitCode(t, created, 0)
			assertIssueSystems(t, dir, extractCreatedID(t, created.Stdout, "ISS"), tc.want...)

			// Update replaces the set, and an empty argument clears it.
			mustCLI(t, dir, "update", id, "--system", "beta")
			if len(flags) == 0 {
				flags = []string{"--system="}
			}
			mustCLI(t, dir, append([]string{"update", id}, flags...)...)
			assertIssueSystems(t, dir, id, tc.want...)

			path := filepath.Join(dir, ".keel", "issue", id+".yaml")
			raw, err := os.ReadFile(path)
			assertNoError(t, err)
			if len(tc.want) != 0 {
				assertContains(t, string(raw), "\nsystems:\n")
			}
			mustCLI(t, dir, "update", id, "--system", "beta")
			applied := execCLIWithInput(t, dir, bytes.NewReader(raw), "apply", "-f", "-")
			assertExitCode(t, applied, 0)
			assertIssueSystems(t, dir, id, tc.want...)

			mustCLI(t, dir, "update", id, "--system", "beta")
			// Replace the editor buffer with the earlier canonical document and a new title.
			writeRepoFile(t, dir, "replacement.yaml", strings.Replace(string(raw), "title: "+tc.name, "title: Edited issue", 1))
			editor := writeFakeEditor(t, t.TempDir(), "edit.sh", `cp replacement.yaml "$1"`)
			edited := execCLIWithEnv(t, dir, append(os.Environ(), "EDITOR="+editor), "edit", id)
			assertExitCode(t, edited, 0)
			assertIssueSystems(t, dir, id, tc.want...)
			assertContains(t, mustCLI(t, dir, "show", id), "Edited issue")
		})
	}

	id := extractCreatedID(t, mustCLI(t, dir, "new", "issue", "Keep original", "--system", "alpha"), "ISS")
	path := filepath.Join(dir, ".keel", "issue", id+".yaml")
	original, err := os.ReadFile(path)
	assertNoError(t, err)
	for _, tc := range []struct {
		flags []string
		yaml  string
		want  string
	}{
		{[]string{"--system", "no-such"}, "systems: [no-such]", "unknown system"},
		{[]string{"--system", "Not a slug"}, "systems: [Not a slug]", "kebab-case"},
		{[]string{"--system", "alpha", "--system", "alpha"}, "systems: [alpha, alpha]", "duplicate system"},
		{nil, "systems: [alpha, null]", "must be a System slug"},
		{nil, "system: alpha", "field system not found"},
	} {
		if tc.flags != nil {
			badNew := execCLI(t, dir, append([]string{"new", "issue", "Invalid"}, tc.flags...)...)
			assertExitCode(t, badNew, 1)
			assertContains(t, badNew.Stderr, tc.want)
			badUpdate := execCLI(t, dir, append([]string{"update", id}, tc.flags...)...)
			assertExitCode(t, badUpdate, 1)
			assertContains(t, badUpdate.Stderr, tc.want)
		}
		invalid := strings.Replace(string(original), "systems:\n  - alpha", tc.yaml, 1)
		badApply := execCLIWithInput(t, dir, strings.NewReader(invalid), "apply", "-f", "-")
		assertExitCode(t, badApply, 1)
		assertContains(t, badApply.Stderr, tc.want)
		writeRepoFile(t, dir, "replacement.yaml", invalid)
		editor := writeFakeEditor(t, t.TempDir(), "edit.sh", `cp replacement.yaml "$1"`)
		badEdit := execCLIWithEnv(t, dir, append(os.Environ(), "EDITOR="+editor), "edit", id)
		assertExitCode(t, badEdit, 1)
		assertContains(t, badEdit.Stderr, tc.want)
		after, err := os.ReadFile(path)
		assertNoError(t, err)
		if !bytes.Equal(after, original) {
			t.Fatalf("invalid write modified issue: %s", after)
		}
	}
}

func TestCheckRejectsRetiredIssueSystem(t *testing.T) {
	dir := initGitRepo(t)
	mustCLI(t, dir, "init")
	declareSystems(t, dir, "alpha")
	id := extractCreatedID(t, mustCLI(t, dir, "new", "issue", "Legacy membership"), "ISS")
	path := filepath.Join(dir, ".keel", "issue", id+".yaml")
	raw, err := os.ReadFile(path)
	assertNoError(t, err)
	assertNoError(t, os.WriteFile(path, append(raw, "system: alpha\n"...), 0o644))
	res := execCLI(t, dir, "check")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stdout+res.Stderr, id, "field system not found")
}

func TestIssueMembershipQueries(t *testing.T) {
	dir := initGitRepo(t)
	mustCLI(t, dir, "init")
	declareSystems(t, dir, "alpha", "beta", "unrelated")
	id := extractCreatedID(t, mustCLI(t, dir, "new", "issue", "Orchard rollout",
		"--triage", "ready-for-agent", "--system", "alpha", "--system", "beta"), "ISS")
	assertContains(t, mustCLI(t, dir, "show", id), "Systems:    alpha, beta")

	for _, stage := range []string{"warm", "rebuilt", "updated"} {
		t.Run(stage, func(t *testing.T) {
			members := []string{"alpha", "beta"}
			switch stage {
			case "rebuilt":
				assertNoError(t, os.Remove(filepath.Join(dir, ".keel", "index.db")))
			case "updated":
				mustCLI(t, dir, "update", id, "--system", "beta")
				members = []string{"beta"}
			}
			for _, command := range [][]string{{"list", "--type", "issue"}, {"search", "orchard", "--type", "issue"}, {"ready"}} {
				for _, slug := range []string{"alpha", "beta", "unrelated"} {
					args := append(slices.Clone(command), "--system", slug)
					var hits []struct {
						ID      string   `json:"id"`
						Systems []string `json:"systems"`
						System  string   `json:"system"`
					}
					out := mustCLI(t, dir, append(args, "--json")...)
					assertNoError(t, json.Unmarshal([]byte(out), &hits))
					if !slices.Contains(members, slug) {
						if len(hits) != 0 {
							t.Fatalf("%v: unexpected match: %s", args, out)
						}
						continue
					}
					if len(hits) != 1 || hits[0].ID != id || !slices.Equal(hits[0].Systems, members) || hits[0].System != "" {
						t.Fatalf("%v: expected one issue with all systems: %s", args, out)
					}
					assertContains(t, mustCLI(t, dir, append(args, "--tsv")...), id, "\t"+strings.Join(members, ",")+"\t")
					assertContains(t, mustCLI(t, dir, args...), id, strings.Join(members, ","))
				}
			}
		})
	}
	mustCLI(t, dir, "update", id, "--system", "alpha", "--system", "beta")
	assertContains(t, mustCLI(t, dir, "triage", "--tsv"), id, "\talpha,beta\t")
}

func TestUpdateIssueAndAcceptanceCriteria(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	// Create parent, blocker, and provenance target issues.
	parentRes := execCLICustom(t, cli.Options{WorkDir: dir, Rand: bytes.NewReader([]byte{0x01, 0x01})},
		"new", "issue", "Auth epic", "--kind", "epic")
	assertExitCode(t, parentRes, 0)
	parentID := "ISS-20260405-0101"

	blockerRes := execCLICustom(t, cli.Options{WorkDir: dir, Rand: bytes.NewReader([]byte{0x02, 0x02})},
		"new", "issue", "Provision OAuth app", "--kind", "chore")
	assertExitCode(t, blockerRes, 0)
	blockerID := "ISS-20260405-0202"

	originRes := execCLICustom(t, cli.Options{WorkDir: dir, Rand: bytes.NewReader([]byte{0x03, 0x03})},
		"new", "issue", "Security audit", "--kind", "spike")
	assertExitCode(t, originRes, 0)
	originID := "ISS-20260405-0303"

	// Create issue with structured AC via apply -f -.
	issueYAML := `id: ISS-20260405-0404
type: issue
kind: feature
title: Implement PKCE flow
status: open
triage: needs-triage
acceptance_criteria:
  - text: Generate S256 code challenge
    done: false
  - text: Verify state parameter on callback
    done: false
  - text: Write integration test for token exchange
    done: false
`
	applyRes := execCLIWithInput(t, dir, strings.NewReader(issueYAML), "apply", "-f", "-")
	assertExitCode(t, applyRes, 0)
	id := "ISS-20260405-0404"

	// Verify [ ] rendering in show before checking AC.
	showBefore := execCLI(t, dir, "show", id)
	assertExitCode(t, showBefore, 0)
	if !strings.Contains(showBefore.Stdout, "[ ] Generate S256 code challenge") {
		t.Fatalf("expected unchecked AC in show output:\n%s", showBefore.Stdout)
	}

	// Mutate with flat flags: triage, claim+actor, check-ac by index and substring, comment, labels, parent, block-by, provenance.
	updRes := execCLI(t, dir, "update", id,
		"--triage", "ready-for-agent",
		"--claim", "--actor", "agent-1",
		"--check-ac", "1,callback",
		"--comment", "Starting PKCE implementation",
		"--add-label", "auth", "--add-label", "temp",
		"--parent", parentID,
		"--block-by", blockerID,
		"--discovered-from", originID,
	)
	assertExitCode(t, updRes, 0)

	// Remove temp label.
	rmLblRes := execCLI(t, dir, "update", id, "--rm-label", "temp")
	assertExitCode(t, rmLblRes, 0)

	// Write-once provenance link cannot be overwritten.
	overwriteRes := execCLI(t, dir, "update", id, "--discovered-from", parentID)
	assertExitCode(t, overwriteRes, 1)
	if !strings.Contains(overwriteRes.Stderr, "write-once") {
		t.Fatalf("expected write-once error, got:\n%s", overwriteRes.Stderr)
	}

	// Verify show renders [x] and [ ] plus mutated fields.
	showAfter := execCLI(t, dir, "show", id)
	assertExitCode(t, showAfter, 0)
	for _, want := range []string{
		"Status:     in_progress",
		"Triage:     ready-for-agent",
		"Assignee:   agent-1",
		"Labels:     auth",
		"Parent:     " + parentID,
		"BlockedBy:  " + blockerID,
		"Discovered: " + originID,
		"[x] Generate S256 code challenge",
		"[x] Verify state parameter on callback",
		"[ ] Write integration test for token exchange",
		"agent-1: Starting PKCE implementation",
	} {
		if !strings.Contains(showAfter.Stdout, want) {
			t.Fatalf("expected %q in show output:\n%s", want, showAfter.Stdout)
		}
	}
	if strings.Contains(showAfter.Stdout, "temp") {
		t.Fatalf("expected removed label 'temp' to be absent:\n%s", showAfter.Stdout)
	}
}

func TestClosePolicyGatesAndWontfix(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	// Create parent epic with an unchecked AC.
	parentYAML := `id: ISS-20260405-a101
type: issue
kind: epic
title: Billing subsystem
status: open
triage: ready-for-agent
acceptance_criteria:
  - text: All billing endpoints ship with tests
    done: false
`
	assertExitCode(t, execCLIWithInput(t, dir, strings.NewReader(parentYAML), "apply", "-f", "-"), 0)

	// Create open child issue under parent.
	assertExitCode(t, execCLICustom(t, cli.Options{WorkDir: dir, Rand: bytes.NewReader([]byte{0xa1, 0x02})},
		"new", "issue", "Stripe webhook handler", "--kind", "task", "--parent", "ISS-20260405-a101"), 0)

	// Gate 1: short reason (<20 chars) rejected.
	shortRes := execCLI(t, dir, "close", "ISS-20260405-a102", "--reason", "too short")
	assertExitCode(t, shortRes, 1)
	if !strings.Contains(shortRes.Stderr, "20") {
		t.Fatalf("expected min close reason length error, got:\n%s", shortRes.Stderr)
	}

	// Gate 2: unchecked AC rejected on parent.
	uncheckedRes := execCLI(t, dir, "close", "ISS-20260405-a101", "--reason", "Attempting to close before AC is checked")
	assertExitCode(t, uncheckedRes, 1)
	if !strings.Contains(uncheckedRes.Stderr, "acceptance criteria") {
		t.Fatalf("expected unchecked AC error, got:\n%s", uncheckedRes.Stderr)
	}

	// Check AC on parent, then Gate 3: open child issue rejected.
	assertExitCode(t, execCLI(t, dir, "update", "ISS-20260405-a101", "--check-ac", "1"), 0)
	openChildRes := execCLI(t, dir, "close", "ISS-20260405-a101", "--reason", "Attempting to close while child is still open")
	assertExitCode(t, openChildRes, 1)
	if !strings.Contains(openChildRes.Stderr, "ISS-20260405-a102") {
		t.Fatalf("expected open child issue error mentioning child ID, got:\n%s", openChildRes.Stderr)
	}

	// Close child cleanly, then close parent cleanly.
	assertExitCode(t, execCLI(t, dir, "close", "ISS-20260405-a102", "--reason", "Implemented webhook signature verification and tests"), 0)
	assertExitCode(t, execCLI(t, dir, "close", "ISS-20260405-a101", "--reason", "All child tasks completed and verified in CI"), 0)

	// Verify --bypass works when allow_bypass: true, and is rejected when allow_bypass: false.
	bypassYAML := `id: ISS-20260405-a103
type: issue
kind: task
title: Emergency hotfix
status: open
triage: ready-for-agent
acceptance_criteria:
  - text: Full load test
    done: false
`
	assertExitCode(t, execCLIWithInput(t, dir, strings.NewReader(bypassYAML), "apply", "-f", "-"), 0)
	assertExitCode(t, execCLI(t, dir, "close", "ISS-20260405-a103", "--bypass", "--reason", "Emergency production hotfix"), 0)

	// Disable allow_bypass in policy.yaml and verify --bypass is rejected.
	policyPath := filepath.Join(dir, ".keel", "policy.yaml")
	polBytes, err := os.ReadFile(policyPath)
	assertNoError(t, err)
	updatedPol := strings.Replace(string(polBytes), "allow_bypass: true", "allow_bypass: false", 1)
	assertNoError(t, os.WriteFile(policyPath, []byte(updatedPol), 0o644))

	noBypassYAML := `id: ISS-20260405-a104
type: issue
kind: task
title: Blocked bypass test
status: open
triage: ready-for-agent
acceptance_criteria:
  - text: Unchecked item
    done: false
`
	assertExitCode(t, execCLIWithInput(t, dir, strings.NewReader(noBypassYAML), "apply", "-f", "-"), 0)
	noBypassRes := execCLI(t, dir, "close", "ISS-20260405-a104", "--bypass", "--reason", "Trying to bypass when disallowed")
	assertExitCode(t, noBypassRes, 1)
	if !strings.Contains(noBypassRes.Stderr, "allow_bypass") {
		t.Fatalf("expected allow_bypass policy error, got:\n%s", noBypassRes.Stderr)
	}

	// Verify --wontfix atomically sets triage: wontfix and status: closed without requiring AC satisfaction, and remains searchable.
	wontfixYAML := `id: ISS-20260405-a105
type: issue
kind: feature
title: GraphQL federation gateway
status: open
triage: needs-triage
acceptance_criteria:
  - text: Build federation schema router
    done: false
`
	assertExitCode(t, execCLIWithInput(t, dir, strings.NewReader(wontfixYAML), "apply", "-f", "-"), 0)
	wfRes := execCLI(t, dir, "close", "ISS-20260405-a105", "--wontfix", "--reason", "Out of scope: keeping REST API simple for v1")
	assertExitCode(t, wfRes, 0)

	showWF := execCLI(t, dir, "show", "ISS-20260405-a105", "--json")
	assertExitCode(t, showWF, 0)
	var wfGot map[string]any
	assertNoError(t, json.Unmarshal([]byte(showWF.Stdout), &wfGot))
	if wfGot["status"] != "closed" || wfGot["triage"] != "wontfix" {
		t.Fatalf("expected status=closed and triage=wontfix, got status=%v triage=%v", wfGot["status"], wfGot["triage"])
	}

	searchWF := execCLI(t, dir, "search", "federation")
	assertExitCode(t, searchWF, 0)
	if !strings.Contains(searchWF.Stdout, "ISS-20260405-a105") {
		t.Fatalf("expected wontfix issue to remain searchable, got:\n%s", searchWF.Stdout)
	}
}

func TestIssueDescriptionCapAndFilters(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	// 32 KB description succeeds via apply -f -.
	desc32KB := strings.Repeat("a", 32*1024)
	okYAML := "id: ISS-20260405-b101\ntype: issue\nkind: feature\ntitle: Full spec storage\nstatus: open\ntriage: ready-for-agent\nlabels:\n  - spec\n  - backend\ndescription: " + desc32KB + "\n"
	assertExitCode(t, execCLIWithInput(t, dir, strings.NewReader(okYAML), "apply", "-f", "-"), 0)

	// >32 KB description is rejected.
	descTooBig := strings.Repeat("b", 32*1024+1)
	badYAML := "id: ISS-20260405-b102\ntype: issue\nkind: feature\ntitle: Oversized spec\nstatus: open\ntriage: needs-triage\ndescription: " + descTooBig + "\n"
	badRes := execCLIWithInput(t, dir, strings.NewReader(badYAML), "apply", "-f", "-")
	assertExitCode(t, badRes, 1)
	if !strings.Contains(badRes.Stderr, "32768") {
		t.Fatalf("expected 32KB cap error, got:\n%s", badRes.Stderr)
	}

	// Create a second issue with different status, triage, and label.
	assertExitCode(t, execCLICustom(t, cli.Options{WorkDir: dir, Rand: bytes.NewReader([]byte{0xb1, 0x03})},
		"new", "issue", "Frontend spec polish", "--kind", "task", "--triage", "ready-for-human", "--label", "frontend"), 0)
	assertExitCode(t, execCLI(t, dir, "update", "ISS-20260405-b103", "--claim", "--actor", "human-1"), 0)

	// list --status, --triage, --label
	listStatus := execCLI(t, dir, "list", "--type", "issue", "--status", "in_progress")
	assertExitCode(t, listStatus, 0)
	if !strings.Contains(listStatus.Stdout, "ISS-20260405-b103") || strings.Contains(listStatus.Stdout, "ISS-20260405-b101") {
		t.Fatalf("unexpected --status filter output:\n%s", listStatus.Stdout)
	}

	listTriage := execCLI(t, dir, "list", "--type", "issue", "--triage", "ready-for-agent")
	assertExitCode(t, listTriage, 0)
	if !strings.Contains(listTriage.Stdout, "ISS-20260405-b101") || strings.Contains(listTriage.Stdout, "ISS-20260405-b103") {
		t.Fatalf("unexpected --triage filter output:\n%s", listTriage.Stdout)
	}

	listLabel := execCLI(t, dir, "list", "--type", "issue", "--label", "backend")
	assertExitCode(t, listLabel, 0)
	if !strings.Contains(listLabel.Stdout, "ISS-20260405-b101") || strings.Contains(listLabel.Stdout, "ISS-20260405-b103") {
		t.Fatalf("unexpected --label filter output:\n%s", listLabel.Stdout)
	}

	// search --status, --triage, --label
	searchFiltered := execCLI(t, dir, "search", "spec", "--type", "issue", "--status", "in_progress", "--triage", "ready-for-human", "--label", "frontend")
	assertExitCode(t, searchFiltered, 0)
	if !strings.Contains(searchFiltered.Stdout, "ISS-20260405-b103") || strings.Contains(searchFiltered.Stdout, "ISS-20260405-b101") {
		t.Fatalf("unexpected search filter output:\n%s", searchFiltered.Stdout)
	}
}
