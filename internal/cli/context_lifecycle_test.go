package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/favetelinguis/keel/internal/cli"
)

func TestContextFromPlanningThroughScopeMove(t *testing.T) {
	repo := initGitRepo(t)
	runGit(t, repo, "config", "core.quotePath", "true")
	mustCLI(t, repo, "init")
	// Keep fixture IDs distinct without relying on random 16-bit suffixes.
	var suffix byte
	create := func(args ...string) string {
		t.Helper()
		suffix++
		res := execCLICustom(t, cli.Options{WorkDir: repo, Rand: bytes.NewReader([]byte{0, suffix})}, append([]string{"new"}, args...)...)
		assertExitCode(t, res, 0)
		return res.Stdout
	}
	newSystem := func(slug string, extra ...string) string {
		t.Helper()
		args := append([]string{"system", slug + " services", "--slug", slug, "--summary", "Owns " + slug + " processing."}, extra...)
		return extractID(t, create(args...), "SYS-")
	}
	beta := newSystem("beta")
	alpha := newSystem("alpha", "--depends-on", "beta|Reads finalized batches")
	relay := newSystem("relay", "--depends-on", "alpha|Receives a **Receipt**")

	for _, term := range []struct{ name, definition string }{
		{"Quorum", "The minimum number of responses required to finalize a batch."},
		{"Receipt", "A confirmation returned when processing finishes."},
		{"Archive", "Historical storage for retained records."},
	} {
		create("term", term.name, "--definition", term.definition)
	}
	shared := extractID(t, create("req", "Validate responses",
		"--system", "alpha", "--system", "beta", "--summary", "Require a **Quorum** before finalizing a batch."), "REQ-")
	retired := extractID(t, create("req", "Accept partial responses", "--system", "alpha",
		"--summary", "Legacy batch rule.", "--status", "deprecated"), "REQ-")
	unrelated := extractID(t, create("req", "Rotate retained records", "--system", "relay",
		"--summary", "Prune the **Archive** each winter."), "REQ-")
	decision := extractID(t, create("adr", "Keep processing local", "--system", "alpha", "--system", "beta",
		"--decision", "Co-locate worker processes to avoid transport failures during startup."), "ADR-")
	otherDecision := extractID(t, create("adr", "Ship logs weekly", "--system", "relay",
		"--decision", "Batch delivery to avoid traffic spikes."), "ADR-")
	res := execCLIWithInput(t, repo, strings.NewReader(`type: issue
kind: task
title: Introduce workers
systems: [alpha, beta]
description: Follow `+shared+` and `+decision+`.
`), "apply", "-f", "-")
	assertExitCode(t, res, 0)
	issue := extractID(t, res.Stdout, "ISS-")

	assertPacket := func(args ...string) string {
		t.Helper()
		out := mustCLI(t, repo, append([]string{"context"}, args...)...)
		assertContains(t, out, "Reads finalized batches", "Receives a **Receipt**", "**Quorum**:", "**Receipt**:")
		for _, id := range []string{shared, decision} {
			if strings.Count(out, id) != 1 {
				t.Fatalf("expected one %s for %v:\n%s", id, args, out)
			}
		}
		for _, absent := range []string{retired, unrelated, otherDecision, "**Archive**:", "\n- relay:"} {
			if strings.Contains(out, absent) {
				t.Fatalf("unexpected %q for %v:\n%s", absent, args, out)
			}
		}
		return out
	}

	mustCLI(t, repo, "check")
	mapOut := mustCLI(t, repo, "context", "--map")
	assertContains(t, mapOut, "- alpha:", "- beta:", "- relay:", "Reads finalized batches", "Receives a **Receipt**")
	if strings.Index(mapOut, "- alpha:") > strings.Index(mapOut, "- beta:") || strings.Index(mapOut, "- beta:") > strings.Index(mapOut, "- relay:") {
		t.Fatalf("map not sorted by slug:\n%s", mapOut)
	}
	assertPacket("--system", "alpha")
	full := assertPacket("--issue", issue)
	if again := assertPacket("--issue", issue); again != full {
		t.Fatalf("repeated Issue context changed:\n%s\n%s", full, again)
	}
	tightArgs := []string{"context", "--issue", issue, "--budget", "125"}
	tight := mustCLI(t, repo, tightArgs...)
	assertContains(t, tight, "- "+shared+":", "more omitted; run keel show", "or raise --budget")
	if len(tight) > 125*4 || tight != mustCLI(t, repo, tightArgs...) {
		t.Fatalf("tight packet exceeded its budget or changed between calls:\n%s", tight)
	}

	unchanged := make(map[string]string)
	for _, rel := range []string{"req/" + shared, "req/" + retired, "req/" + unrelated, "adr/" + decision, "adr/" + otherDecision} {
		p := filepath.Join(repo, ".keel", rel+".yaml")
		data, err := os.ReadFile(p)
		assertNoError(t, err)
		unchanged[p] = string(data)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "plan before code")

	const old = "code/worker.go"
	const peer = "code/peer/peer.go"
	const moved = "réorganisé/worker.go"
	writeRepoFile(t, repo, old, "package worker\n")
	writeRepoFile(t, repo, peer, "package peer\n")
	mustCLI(t, repo, "update", "alpha", "--scope", "code")
	mustCLI(t, repo, "update", "beta", "--scope", "code/peer")
	assertContains(t, assertPacket("--for", peer, "--for", old), "\n- beta:")
	assertPacket("--for", peer, "--for", old, "--issue", issue)
	runGit(t, repo, "add", "-A")
	assertPacket("--diff")
	runGit(t, repo, "commit", "-qm", "implement workers")

	assertNoError(t, os.Mkdir(filepath.Join(repo, filepath.Dir(moved)), 0o755))
	runGit(t, repo, "mv", old, moved)
	mustCLI(t, repo, "update", "alpha", "--scope", filepath.Dir(moved))
	mustCLI(t, repo, "check")
	assertContains(t, mustCLI(t, repo, "context", "--for", old), "No matching active requirements.")
	assertPacket("--for", moved)
	assertPacket("--diff") // staged rename
	writeRepoFile(t, repo, moved, "package worker\n// Unstaged follow-up.\n")
	assertPacket("--diff") // staged and unstaged changes
	assertImpact := func(args ...string) {
		t.Helper()
		out := mustCLI(t, repo, append([]string{"affected"}, args...)...)
		assertContains(t, out, alpha, relay, shared, "("+moved+")", "downstream of alpha")
		for _, absent := range []string{old, beta, unrelated} {
			if strings.Contains(out, absent) {
				t.Fatalf("unexpected impact %q:\n%s", absent, out)
			}
		}
	}
	assertImpact()
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "move worker")
	assertPacket("--base", "HEAD~1")
	assertImpact("--base", "HEAD~1")
	assertContains(t, mustCLI(t, repo, "context", "--diff"), "No matching active requirements.")
	writeRepoFile(t, repo, moved, "package worker\n// Unstaged only.\n")
	assertPacket("--diff")
	assertImpact()
	for p, before := range unchanged {
		data, err := os.ReadFile(p)
		assertNoError(t, err)
		if string(data) != before {
			t.Errorf("scope changes rewrote %s", p)
		}
	}
}
