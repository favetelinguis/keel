package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/favetelinguis/keel/internal/cli"
)

func createIssueAt(t *testing.T, dir string, ts time.Time, randBytes [2]byte, args ...string) string {
	t.Helper()
	fullArgs := append([]string{"new", "issue"}, args...)
	res := execCLICustom(t, cli.Options{
		WorkDir: dir,
		Clock:   func() time.Time { return ts },
		Rand:    bytes.NewReader(randBytes[:]),
	}, fullArgs...)
	assertExitCode(t, res, 0)
	// Extract ID from "Created issue ISS-YYYYMMDD-xxxx (...)"
	fields := strings.Fields(res.Stdout)
	if len(fields) < 3 || !strings.HasPrefix(fields[2], "ISS-") {
		t.Fatalf("unexpected new issue stdout: %q", res.Stdout)
	}
	return fields[2]
}

func TestReadyFrontierAndFilters(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)
	declareSystems(t, dir, "auth", "billing")

	base := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)

	// 1. Epic parent
	epicID := createIssueAt(t, dir, base, [2]byte{0x00, 0x01},
		"Auth rollout epic", "--kind", "epic", "--system", "auth")

	// 2. Older ready-for-agent issue under epic (auth, label: backend)
	olderID := createIssueAt(t, dir, base.Add(1*time.Hour), [2]byte{0x00, 0x02},
		"Older ready task", "--kind", "task", "--system", "auth", "--label", "backend", "--parent", epicID)
	assertExitCode(t, execCLI(t, dir, "update", olderID, "--triage", "ready-for-agent"), 0)

	// 3. Newer ready-for-agent issue (billing, label: api)
	newerID := createIssueAt(t, dir, base.Add(2*time.Hour), [2]byte{0x00, 0x03},
		"Newer ready task", "--kind", "task", "--system", "billing", "--label", "api")
	assertExitCode(t, execCLI(t, dir, "update", newerID, "--triage", "ready-for-agent"), 0)

	// 4. Discovery workflow item (non-triage label wayfinder:map, no triage state) — should be on Frontier
	discID := createIssueAt(t, dir, base.Add(3*time.Hour), [2]byte{0x00, 0x04},
		"Map auth flows", "--kind", "spike", "--system", "auth", "--label", "wayfinder:map")

	// 5. Blocked ready-for-agent issue — excluded from Frontier
	blockedID := createIssueAt(t, dir, base.Add(4*time.Hour), [2]byte{0x00, 0x05},
		"Blocked task", "--kind", "task", "--system", "auth")
	assertExitCode(t, execCLI(t, dir, "update", blockedID, "--triage", "ready-for-agent", "--block-by", olderID), 0)

	// 6. Claimed (in_progress + assignee) ready-for-agent issue — excluded from Frontier
	claimedID := createIssueAt(t, dir, base.Add(5*time.Hour), [2]byte{0x00, 0x06},
		"Claimed task", "--kind", "task", "--system", "auth")
	assertExitCode(t, execCLI(t, dir, "update", claimedID, "--triage", "ready-for-agent", "--claim", "--actor", "agent-1"), 0)

	// 7. needs-triage issue — excluded from default Frontier, included with --all-triage
	needsTriageID := createIssueAt(t, dir, base.Add(6*time.Hour), [2]byte{0x00, 0x07},
		"Untriaged task", "--kind", "task", "--system", "billing")

	t.Run("default frontier oldest-first", func(t *testing.T) {
		res := execCLI(t, dir, "ready", "--json")
		assertExitCode(t, res, 0)

		var got []struct {
			ID string `json:"id"`
		}
		assertNoError(t, json.Unmarshal([]byte(res.Stdout), &got))
		want := []string{olderID, newerID, discID}
		if len(got) != len(want) {
			t.Fatalf("ready count = %d (%v), want %d (%v)", len(got), got, len(want), want)
		}
		for i, id := range want {
			if got[i].ID != id {
				t.Fatalf("ready[%d] = %s, want %s", i, got[i].ID, id)
			}
		}
	})

	t.Run("filters parent, system, label, limit, all-triage, tsv", func(t *testing.T) {
		// --parent
		res := execCLI(t, dir, "ready", "--parent", epicID, "--tsv")
		assertExitCode(t, res, 0)
		lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		if len(lines) != 1 || !strings.HasPrefix(lines[0], olderID+"\tissue\ttask\topen\t") {
			t.Fatalf("unexpected --parent --tsv output:\n%s", res.Stdout)
		}

		// --system
		res = execCLI(t, dir, "ready", "--system", "billing", "--tsv")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, newerID) || strings.Contains(res.Stdout, olderID) {
			t.Fatalf("unexpected --system output:\n%s", res.Stdout)
		}

		// --label
		res = execCLI(t, dir, "ready", "--label", "wayfinder:map", "--tsv")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, discID) || strings.Contains(res.Stdout, olderID) {
			t.Fatalf("unexpected --label output:\n%s", res.Stdout)
		}

		// --limit
		res = execCLI(t, dir, "ready", "--limit", "1", "--tsv")
		assertExitCode(t, res, 0)
		lines = strings.Split(strings.TrimSpace(res.Stdout), "\n")
		if len(lines) != 1 || !strings.HasPrefix(lines[0], olderID+"\t") {
			t.Fatalf("unexpected --limit output:\n%s", res.Stdout)
		}

		// --all-triage includes needs-triage and epic
		res = execCLI(t, dir, "ready", "--all-triage", "--tsv")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, needsTriageID) || !strings.Contains(res.Stdout, epicID) {
			t.Fatalf("expected --all-triage to include %s and %s, got:\n%s", needsTriageID, epicID, res.Stdout)
		}
		if strings.Contains(res.Stdout, blockedID) || strings.Contains(res.Stdout, claimedID) {
			t.Fatalf("--all-triage should still exclude blocked/claimed, got:\n%s", res.Stdout)
		}
	})
}

func TestIssueHandoffKeepsDependentsBlockedUntilVerifiedClosure(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)
	const epic = "ISS-20260405-c100"
	const first = "ISS-20260405-c101"
	const next = "ISS-20260405-c102"
	for _, record := range []string{
		"id: " + epic + "\ntype: issue\nkind: epic\ntitle: Example rollout\n",
		"id: " + first + "\ntype: issue\nkind: task\ntitle: Verify first slice\ntriage: ready-for-agent\nparent: " + epic +
			"\nacceptance_criteria:\n  - text: Automated checks pass\n    done: false\n  - text: Operator verifies deployment\n    done: false\n",
		"id: " + next + "\ntype: issue\nkind: task\ntitle: Start dependent slice\ntriage: ready-for-agent\nparent: " + epic +
			"\nblocked_by: [" + first + "]\n",
	} {
		assertExitCode(t, execCLIWithInput(t, dir, strings.NewReader(record), "apply", "-f", "-"), 0)
	}
	assertFrontier := func(want, absent string) {
		t.Helper()
		res := execCLI(t, dir, "ready", "--parent", epic, "--tsv")
		assertExitCode(t, res, 0)
		if want != "" && !strings.Contains(res.Stdout, want) ||
			absent != "" && strings.Contains(res.Stdout, absent) {
			t.Fatalf("frontier = %q; want %q, exclude %q", res.Stdout, want, absent)
		}
	}
	assertFrontier(first, next)
	assertExitCode(t, execCLI(t, dir, "update", first, "--claim", "--actor", "worker"), 0)
	assertFrontier("", first)
	assertFrontier("", next)

	assertExitCode(t, execCLI(t, dir, "update", first, "--check-ac", "1", "--unclaim",
		"--triage", "ready-for-human", "--actor", "worker", "--comment", "Operator must verify the deployment."), 0)
	res := execCLI(t, dir, "show", first)
	assertExitCode(t, res, 0)
	for _, want := range []string{"Status:     open", "ready-for-human", "[x] Automated checks pass", "[ ] Operator verifies deployment"} {
		if !strings.Contains(res.Stdout, want) {
			t.Fatalf("show after handoff = %q; want %q", res.Stdout, want)
		}
	}
	assertExitCode(t, execCLI(t, dir, "close", first, "--reason", "Automated evidence only"), 1)
	assertFrontier("", next)

	// Returning a released issue to agent triage needs no manual assignee edit.
	assertExitCode(t, execCLI(t, dir, "update", first, "--triage", "ready-for-agent"), 0)
	assertFrontier(first, next)
	assertExitCode(t, execCLI(t, dir, "update", first, "--check-ac", "2"), 0)
	assertExitCode(t, execCLI(t, dir, "close", first, "--reason", "Automated checks and operator verification passed"), 0)
	assertFrontier(next, first)
	assertExitCode(t, execCLI(t, dir, "update", first, "--unclaim"), 2)
	assertFrontier(next, first)
}

func TestTriageBucketsBriefAndNext(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	base := time.Date(2026, 4, 2, 9, 0, 0, 0, time.UTC)

	// Bucket 1: needs-triage
	ntID := createIssueAt(t, dir, base, [2]byte{0x10, 0x01}, "Fresh bug report", "--kind", "bug")

	// Bucket 2: needs-info (one with activity after triage note, one without)
	niActiveID := createIssueAt(t, dir, base.Add(1*time.Hour), [2]byte{0x10, 0x02}, "Needs info with reply", "--kind", "bug")
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: dir,
		Clock:   func() time.Time { return base.Add(2 * time.Hour) },
	}, "update", niActiveID, "--triage", "needs-info", "--actor", "maintainer", "--comment", "Triage Note: please share repro steps"), 0)
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: dir,
		Clock:   func() time.Time { return base.Add(3 * time.Hour) },
	}, "update", niActiveID, "--actor", "reporter", "--comment", "Here are the repro steps"), 0)

	niQuietID := createIssueAt(t, dir, base.Add(4*time.Hour), [2]byte{0x10, 0x03}, "Needs info quiet", "--kind", "bug")
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: dir,
		Clock:   func() time.Time { return base.Add(5 * time.Hour) },
	}, "update", niQuietID, "--triage", "needs-info", "--actor", "maintainer", "--comment", "Triage Note: awaiting logs"), 0)

	// Bucket 3: ready-for-agent Frontier
	// Low-leverage older issue (0 unblocks, depth 1)
	lowLevID := createIssueAt(t, dir, base.Add(6*time.Hour), [2]byte{0x10, 0x04}, "Standalone tweak", "--kind", "task")
	assertExitCode(t, execCLI(t, dir, "update", lowLevID, "--triage", "ready-for-agent"), 0)

	// High-leverage newer issue: highLevID -> midID -> leafID (direct=1, transitive=2, depth=3)
	highLevID := createIssueAt(t, dir, base.Add(7*time.Hour), [2]byte{0x10, 0x05}, "Core schema migration", "--kind", "feature")
	assertExitCode(t, execCLI(t, dir, "update", highLevID, "--triage", "ready-for-agent"), 0)

	midID := createIssueAt(t, dir, base.Add(8*time.Hour), [2]byte{0x10, 0x06}, "API layer on new schema", "--kind", "feature")
	assertExitCode(t, execCLI(t, dir, "update", midID, "--triage", "ready-for-agent", "--block-by", highLevID), 0)

	leafID := createIssueAt(t, dir, base.Add(9*time.Hour), [2]byte{0x10, 0x07}, "UI using new API", "--kind", "feature")
	assertExitCode(t, execCLI(t, dir, "update", leafID, "--triage", "ready-for-agent", "--block-by", midID), 0)

	// Bucket 4: ready-for-human
	humanID := createIssueAt(t, dir, base.Add(10*time.Hour), [2]byte{0x10, 0x08}, "Approve security exception", "--kind", "chore")
	assertExitCode(t, execCLI(t, dir, "update", humanID, "--triage", "ready-for-human"), 0)

	t.Run("full triage report shows 4 buckets with annotations", func(t *testing.T) {
		res := execCLI(t, dir, "triage")
		assertExitCode(t, res, 0)

		for _, want := range []string{
			"needs-triage",
			ntID,
			"needs-info",
			niActiveID,
			"NEW ACTIVITY",
			niQuietID,
			"ready-for-agent",
			lowLevID,
			highLevID,
			"unblocks 1/2",
			"depth 3",
			"ready-for-human",
			humanID,
		} {
			if !strings.Contains(res.Stdout, want) {
				t.Fatalf("expected %q in triage output, got:\n%s", want, res.Stdout)
			}
		}
		// Blocked items midID and leafID should not be in the ready-for-agent Frontier bucket.
		if strings.Contains(res.Stdout, midID) || strings.Contains(res.Stdout, leafID) {
			t.Fatalf("blocked items should not appear in ready-for-agent frontier:\n%s", res.Stdout)
		}
	})

	t.Run("triage --brief prints compact summary", func(t *testing.T) {
		res := execCLI(t, dir, "triage", "--brief")
		assertExitCode(t, res, 0)

		for _, want := range []string{"needs-triage: 1", "needs-info: 2", "ready-for-agent: 2", "ready-for-human: 1"} {
			if !strings.Contains(res.Stdout, want) {
				t.Fatalf("expected %q in --brief output, got:\n%s", want, res.Stdout)
			}
		}
	})

	t.Run("triage --next returns single highest-leverage frontier item deterministically", func(t *testing.T) {
		res := execCLI(t, dir, "triage", "--next", "--json")
		assertExitCode(t, res, 0)

		var got struct {
			ID                 string `json:"id"`
			DirectUnblocks     int    `json:"direct_unblocks"`
			TransitiveUnblocks int    `json:"transitive_unblocks"`
			CriticalPathDepth  int    `json:"critical_path_depth"`
		}
		assertNoError(t, json.Unmarshal([]byte(res.Stdout), &got))
		if got.ID != highLevID || got.DirectUnblocks != 1 || got.TransitiveUnblocks != 2 || got.CriticalPathDepth != 3 {
			t.Fatalf("unexpected --next item: %+v (want %s, direct=1, transitive=2, depth=3)", got, highLevID)
		}
	})

	t.Run("triage --tsv emits 7-column rows across buckets with kind, activity, and unblock metadata", func(t *testing.T) {
		res := execCLI(t, dir, "triage", "--tsv")
		assertExitCode(t, res, 0)
		if strings.Contains(res.Stdout, "NEXT:") {
			t.Fatalf("NEXT: footer must be suppressed in --tsv mode:\n%s", res.Stdout)
		}
		lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		if len(lines) != 6 {
			t.Fatalf("expected 6 triage --tsv rows, got %d:\n%s", len(lines), res.Stdout)
		}
		wantOrder := []struct {
			id   string
			kind string
			meta string
		}{
			{ntID, "bug", "needs-triage"},
			{niActiveID, "bug", "needs-info (+1)"},
			{niQuietID, "bug", "needs-info"},
			{lowLevID, "task", "ready-for-agent"},
			{highLevID, "feature", "ready-for-agent (unblocks 2)"},
			{humanID, "chore", "ready-for-human"},
		}
		for i, want := range wantOrder {
			cols := strings.Split(lines[i], "\t")
			if len(cols) != 7 {
				t.Fatalf("row %d: expected 7 TSV columns, got %d: %q", i, len(cols), lines[i])
			}
			if cols[0] != want.id || cols[1] != "issue" || cols[2] != want.kind || cols[4] != want.meta {
				t.Fatalf("row %d: got id=%q type=%q kind=%q meta=%q, want id=%q type=issue kind=%q meta=%q",
					i, cols[0], cols[1], cols[2], cols[4], want.id, want.kind, want.meta)
			}
		}

		nextRes := execCLI(t, dir, "triage", "--next", "--tsv")
		assertExitCode(t, nextRes, 0)
		nextLines := strings.Split(strings.TrimSpace(nextRes.Stdout), "\n")
		if len(nextLines) != 1 {
			t.Fatalf("expected 1 line from triage --next --tsv, got %d:\n%s", len(nextLines), nextRes.Stdout)
		}
		nextCols := strings.Split(nextLines[0], "\t")
		if len(nextCols) != 7 || nextCols[0] != highLevID || nextCols[2] != "feature" || nextCols[4] != "ready-for-agent (unblocks 2)" {
			t.Fatalf("unexpected triage --next --tsv columns: %#v", nextCols)
		}
	})
}

func TestPlanTracksBlockedAndEpic(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	base := time.Date(2026, 4, 3, 9, 0, 0, 0, time.UTC)

	// Track 1 (Epic with 3 children: 1 closed, 1 ready, 1 blocked by ready)
	epicID := createIssueAt(t, dir, base, [2]byte{0x20, 0x01}, "Payments epic", "--kind", "epic")
	childDoneID := createIssueAt(t, dir, base.Add(1*time.Hour), [2]byte{0x20, 0x02}, "Setup Stripe client", "--kind", "task", "--parent", epicID)
	assertExitCode(t, execCLI(t, dir, "close", childDoneID, "--reason", "Implemented and verified Stripe client setup"), 0)

	childReadyID := createIssueAt(t, dir, base.Add(2*time.Hour), [2]byte{0x20, 0x03}, "Add checkout endpoint", "--kind", "task", "--parent", epicID)
	assertExitCode(t, execCLI(t, dir, "update", childReadyID, "--triage", "ready-for-agent"), 0)

	childBlockedID := createIssueAt(t, dir, base.Add(3*time.Hour), [2]byte{0x20, 0x04}, "Add webhook handler", "--kind", "task", "--parent", epicID)
	assertExitCode(t, execCLI(t, dir, "update", childBlockedID, "--triage", "ready-for-agent", "--block-by", childReadyID), 0)

	// Track 2 (Independent branch safe for parallel worktree)
	track2ID := createIssueAt(t, dir, base.Add(4*time.Hour), [2]byte{0x20, 0x05}, "Refactor CLI help text", "--kind", "chore")
	assertExitCode(t, execCLI(t, dir, "update", track2ID, "--triage", "ready-for-agent"), 0)

	t.Run("parallel execution tracks", func(t *testing.T) {
		res := execCLI(t, dir, "plan", "--json")
		assertExitCode(t, res, 0)

		var got struct {
			Tracks []struct {
				TrackID int `json:"track_id"`
				Items   []struct {
					ID string `json:"id"`
				} `json:"items"`
			} `json:"tracks"`
		}
		assertNoError(t, json.Unmarshal([]byte(res.Stdout), &got))
		if len(got.Tracks) != 2 {
			t.Fatalf("expected 2 parallel tracks, got %d:\n%s", len(got.Tracks), res.Stdout)
		}
	})

	t.Run("plan --blocked lists blocked issues with open blockers", func(t *testing.T) {
		res := execCLI(t, dir, "plan", "--blocked")
		assertExitCode(t, res, 0)

		if !strings.Contains(res.Stdout, childBlockedID) || !strings.Contains(res.Stdout, childReadyID) {
			t.Fatalf("expected blocked issue %s and blocker %s in output:\n%s", childBlockedID, childReadyID, res.Stdout)
		}
		if strings.Contains(res.Stdout, track2ID) {
			t.Fatalf("unblocked issue %s should not appear in --blocked:\n%s", track2ID, res.Stdout)
		}
	})

	t.Run("plan --epic shows child completion rollup and frontier within epic", func(t *testing.T) {
		res := execCLI(t, dir, "plan", "--epic", epicID)
		assertExitCode(t, res, 0)

		for _, want := range []string{epicID, "1/3", childReadyID} {
			if !strings.Contains(res.Stdout, want) {
				t.Fatalf("expected %q in --epic output, got:\n%s", want, res.Stdout)
			}
		}
	})
}

func TestCycleDetectionWriteAndRead(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	base := time.Date(2026, 4, 4, 9, 0, 0, 0, time.UTC)
	aID := createIssueAt(t, dir, base, [2]byte{0x30, 0x01}, "Issue A", "--kind", "task")
	bID := createIssueAt(t, dir, base.Add(1*time.Hour), [2]byte{0x30, 0x02}, "Issue B", "--kind", "task")

	t.Run("rejects blocked_by cycle at write time", func(t *testing.T) {
		assertExitCode(t, execCLI(t, dir, "update", bID, "--block-by", aID), 0)

		// Self-loop rejected
		selfRes := execCLI(t, dir, "update", aID, "--block-by", aID)
		assertExitCode(t, selfRes, 1)
		if !strings.Contains(selfRes.Stderr, "cycle") {
			t.Fatalf("expected cycle error in stderr, got: %q", selfRes.Stderr)
		}

		// 2-node cycle A -> B -> A rejected
		cycRes := execCLI(t, dir, "update", aID, "--block-by", bID)
		assertExitCode(t, cycRes, 1)
		if !strings.Contains(cycRes.Stderr, "cycle") {
			t.Fatalf("expected cycle error in stderr, got: %q", cycRes.Stderr)
		}
	})

	t.Run("rejects parent cycle at write time", func(t *testing.T) {
		assertExitCode(t, execCLI(t, dir, "update", bID, "--parent", aID), 0)

		// 2-node parent cycle A -> B -> A rejected
		cycRes := execCLI(t, dir, "update", aID, "--parent", bID)
		assertExitCode(t, cycRes, 1)
		if !strings.Contains(cycRes.Stderr, "cycle") {
			t.Fatalf("expected parent cycle error in stderr, got: %q", cycRes.Stderr)
		}
	})

	t.Run("reports manually introduced cycle cleanly in ready, triage, and plan", func(t *testing.T) {
		// Manually inject blocked_by: [bID] into Issue A's YAML file on disk (B is already blocked_by A).
		aPath := filepath.Join(dir, ".keel", "issue", aID+".yaml")
		raw, err := os.ReadFile(aPath)
		assertNoError(t, err)
		mutated := string(raw) + "blocked_by:\n  - " + bID + "\n"
		assertNoError(t, os.WriteFile(aPath, []byte(mutated), 0o644))

		for _, cmdArgs := range [][]string{{"ready"}, {"triage"}, {"plan"}} {
			res := execCLI(t, dir, cmdArgs...)
			assertExitCode(t, res, 1)
			if !strings.Contains(res.Stderr, "cycle") {
				t.Fatalf("expected cycle error from %v, got stderr: %q", cmdArgs, res.Stderr)
			}
		}
	})
}
