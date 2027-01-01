package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStagedSystemSummaryIsKnowledgeNotImplementation(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	writeRepoFile(t, repo, "worker.go", "package worker\n")
	id := addSystem(t, repo, "worker", ".")
	rule := extractID(t, mustCLI(t, repo, "new", "req", "Retain completed jobs",
		"--system", "worker", "--summary", "Keep completed jobs available."), "REQ-")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "baseline")
	mustCLI(t, repo, "update", id, "--summary", "Schedules and retries jobs.")
	runGit(t, repo, "add", ".keel/system")

	out := mustCLI(t, repo, "affected")
	assertContains(t, out, id, "modified", "worker")
	for _, absent := range []string{"direct", "downstream of", rule, "worker.go"} {
		if strings.Contains(out, absent) {
			t.Fatalf("knowledge-only change reported implementation impact %q:\n%s", absent, out)
		}
	}
	out = mustCLI(t, repo, "context", "--diff")
	assertContains(t, out, "## Knowledge Changes", id, "modified", "Schedules and retries jobs.", rule)
}

func TestKnowledgeDiffMembershipDeletionAndMixedImpact(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	writeRepoFile(t, repo, "worker.go", "package worker\n")
	worker := addSystem(t, repo, "worker", ".")
	for _, slug := range []string{"oldpeer", "newpeer", "frontend"} {
		mustCLI(t, repo, "new", "system", slug, "--summary", "Owns "+slug+".")
	}
	mustCLI(t, repo, "update", "frontend", "--depends-on", "worker|Submits jobs")
	shared := extractID(t, mustCLI(t, repo, "new", "req", "Retain completed jobs",
		"--system", "worker", "--system", "oldpeer", "--summary", "Keep all completed jobs available."), "REQ-")
	oldADR := extractID(t, mustCLI(t, repo, "new", "adr", "Dispatch synchronously",
		"--system", "worker", "--system", "oldpeer", "--decision", "Use direct calls for the prototype."), "ADR-")
	term := extractID(t, mustCLI(t, repo, "new", "term", "Receipt", "--definition", "Confirmation of a completed job."), "TERM-")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "baseline")

	termPath := filepath.Join(".keel", "term", term+".yaml")
	termYAML, err := os.ReadFile(filepath.Join(repo, termPath))
	assertNoError(t, err)
	writeRepoFile(t, repo, termPath, strings.Replace(string(termYAML), "Confirmation of a completed job.", "Confirmation that a job was accepted.", 1))
	for _, command := range [][]string{{"affected"}, {"context", "--diff"}} {
		out := mustCLI(t, repo, command...)
		assertContains(t, out, term, "Receipt", "modified")
		for _, absent := range []string{"worker", "oldpeer", "newpeer", "frontend", "## Systems", "implementation"} {
			if strings.Contains(out, absent) {
				t.Fatalf("global Term was given ownership by %v:\n%s", command, out)
			}
		}
	}

	mustCLI(t, repo, "update", shared, "--summary", "Keep recent completed jobs available.")
	runGit(t, repo, "add", ".keel/req")
	mustCLI(t, repo, "update", shared, "--system", "worker", "--system", "newpeer")
	assertNoError(t, os.Remove(filepath.Join(repo, ".keel", "adr", oldADR+".yaml"))) // unstaged deletion
	newADR := extractID(t, mustCLI(t, repo, "new", "adr", "Dispatch from a queue",
		"--system", "worker", "--system", "newpeer", "--decision", "Use a durable queue so jobs survive restarts."), "ADR-")
	runGit(t, repo, "add", ".keel/adr/"+newADR+".yaml") // only tracked additions count
	writeRepoFile(t, repo, "worker.go", "package worker\n// Queued dispatch.\n")
	writeRepoFile(t, repo, "untracked.go", "package worker\n")

	type row struct {
		ID, Change, System, Meta string
		Systems                  []string
		Before                   []string `json:"before_systems"`
		After                    []string `json:"after_systems"`
		Files                    []string `json:"matched_files"`
		Downstream               []string `json:"downstream_of"`
	}
	expected := []row{
		{ID: shared, Change: "modified", Before: []string{"oldpeer", "worker"}, After: []string{"newpeer", "worker"}, Systems: []string{"newpeer", "oldpeer", "worker"}},
		{ID: oldADR, Change: "deleted", Before: []string{"oldpeer", "worker"}, Systems: []string{"oldpeer", "worker"}},
		{ID: newADR, Change: "added", After: []string{"newpeer", "worker"}, Systems: []string{"newpeer", "worker"}},
		{ID: term, Change: "modified"},
	}
	assertChanges := func(got map[string]row) {
		t.Helper()
		for _, want := range expected {
			r := got[want.ID]
			if r.Change != want.Change || !slices.Equal(r.Before, want.Before) || !slices.Equal(r.After, want.After) || !slices.Equal(r.Systems, want.Systems) {
				t.Errorf("change %s = %+v, want %+v", want.ID, r, want)
			}
		}
	}
	byID := func(rows []row) map[string]row {
		t.Helper()
		got := make(map[string]row)
		for _, r := range rows {
			if _, ok := got[r.ID]; ok {
				t.Fatalf("duplicate %s in %+v", r.ID, rows)
			}
			got[r.ID] = r
		}
		return got
	}
	verify := func(affectedArgs, contextArgs []string) {
		t.Helper()
		affected := func(flags ...string) string {
			return mustCLI(t, repo, append(append([]string{"affected"}, affectedArgs...), flags...)...)
		}
		context := func(flags ...string) string {
			return mustCLI(t, repo, append(append([]string{"context"}, contextArgs...), flags...)...)
		}
		var rows []row
		assertNoError(t, json.Unmarshal([]byte(affected("--json")), &rows))
		got := byID(rows)
		assertChanges(got)
		if len(got) != 6 || got[worker].Meta != "direct" || !slices.Equal(got[worker].Files, []string{"worker.go"}) || !slices.Equal(got[shared].Files, []string{"worker.go"}) {
			t.Fatalf("wrong implementation impact: %+v", rows)
		}
		var downstream []row
		for _, r := range rows {
			if len(r.Downstream) > 0 {
				downstream = append(downstream, r)
			}
		}
		if len(downstream) != 1 || downstream[0].System != "frontend" || !slices.Equal(downstream[0].Downstream, []string{"worker"}) || len(downstream[0].Files) != 0 {
			t.Fatalf("wrong downstream impact: %+v", downstream)
		}
		assertContains(t, affected(), "downstream of worker", "worker.go", "knowledge: modified [oldpeer, worker → newpeer, worker]", "knowledge: deleted [oldpeer, worker]")
		assertContains(t, affected("--tsv"), "\tdirect\tworker\t", "\tused_by=worker\tfrontend\t",
			"\timplementation;knowledge:modified\toldpeer,worker->newpeer,worker\t", "\tknowledge:deleted\toldpeer,worker\t", "\tknowledge:modified\t\tReceipt")

		var payload struct {
			Packet struct {
				Changes []row `json:"knowledge_changes"`
				Systems []struct {
					Slug           string
					Implementation bool
				}
			}
		}
		assertNoError(t, json.Unmarshal([]byte(context("--json")), &payload))
		assertChanges(byID(payload.Packet.Changes))
		var selected, implementation []string
		for _, s := range payload.Packet.Systems {
			selected = append(selected, s.Slug)
			if s.Implementation {
				implementation = append(implementation, s.Slug)
			}
		}
		if !slices.Equal(selected, []string{"newpeer", "oldpeer", "worker"}) || !slices.Equal(implementation, []string{"worker"}) {
			t.Fatalf("wrong context selection: %v (implementation %v)", selected, implementation)
		}
		out := context()
		assertContains(t, out, "[implementation]", "<- frontend: Submits jobs", "deleted "+oldADR, "Use a durable queue", "Keep recent completed jobs available.")
		for _, r := range expected {
			if strings.Count(out, r.ID) != 1 {
				t.Errorf("expected one mention of %s in:\n%s", r.ID, out)
			}
		}
		if strings.Contains(out, "Use direct calls for the prototype.") {
			t.Fatalf("deleted decision leaked into current rationale:\n%s", out)
		}
	}
	verify(nil, []string{"--diff"})
	runGit(t, repo, "add", "-u")
	runGit(t, repo, "commit", "-qm", "mixed changes")
	verify([]string{"--base", "HEAD^"}, []string{"--base", "HEAD^"})
	tightArgs := []string{"context", "--base", "HEAD^", "--budget", "10"}
	tight := mustCLI(t, repo, tightArgs...)
	if len(tight) > 40 || !strings.Contains(tight, "omitted") || tight != mustCLI(t, repo, tightArgs...) {
		t.Fatalf("knowledge diff did not produce bounded deterministic omissions: %q", tight)
	}
}

func TestStagedMoveAcrossKnowledgeBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, change string
		intoStore    bool
	}{
		{name: "into Store", change: "added", intoStore: true},
		{name: "out of Store", change: "deleted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initGitRepo(t)
			mustCLI(t, repo, "init")
			writeRepoFile(t, repo, "worker/worker.go", "package worker\n")
			system := addSystem(t, repo, "worker", "worker/**")
			req := extractID(t, mustCLI(t, repo, "new", "req", "Retain completed jobs",
				"--system", "worker", "--summary", "Keep completed jobs available."), "REQ-")
			ownedPath, reqPath := "worker/rule.yaml", ".keel/req/"+req+".yaml"
			from, to := reqPath, ownedPath
			if tc.intoStore {
				assertNoError(t, os.Rename(filepath.Join(repo, reqPath), filepath.Join(repo, ownedPath)))
				from, to = ownedPath, reqPath
			}
			runGit(t, repo, "add", "-A")
			runGit(t, repo, "commit", "-qm", "baseline")
			runGit(t, repo, "mv", from, to)

			for _, renames := range []string{"true", "false"} {
				t.Run("renames="+renames, func(t *testing.T) {
					runGit(t, repo, "config", "diff.renames", renames)
					t.Run("affected", func(t *testing.T) {
						for _, args := range [][]string{{"affected"}, {"affected", "--base", "HEAD"}} {
							out := mustCLI(t, repo, args...)
							assertContains(t, out, system, "direct", ownedPath, req, "knowledge: "+tc.change)
						}
					})
					t.Run("context", func(t *testing.T) {
						for _, args := range [][]string{{"context", "--diff"}, {"context", "--base", "HEAD"}} {
							out := mustCLI(t, repo, args...)
							knowledge := "deleted " + req + " [worker]: Retain completed jobs"
							if tc.intoStore {
								knowledge = req + ": Retain completed jobs (knowledge: added [worker])"
							}
							assertContains(t, out, "[implementation]", knowledge)
						}
					})
				})
			}
		})
	}
}

func TestKnowledgeDiffKeepsIntermediateStagedMembership(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	for _, slug := range []string{"alpha", "beta", "gamma"} {
		mustCLI(t, repo, "new", "system", slug, "--summary", "Owns "+slug+".")
	}
	betaRule := extractID(t, mustCLI(t, repo, "new", "req", "Beta rule",
		"--system", "beta", "--summary", "Keep beta available."), "REQ-")
	id := extractID(t, mustCLI(t, repo, "new", "req", "Moved rule",
		"--system", "alpha", "--summary", "Keep jobs available."), "REQ-")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "alpha baseline")
	mustCLI(t, repo, "update", id, "--system", "beta")
	runGit(t, repo, "add", ".keel/req")
	mustCLI(t, repo, "update", id, "--system", "gamma")

	type row struct {
		ID, Change string
		Systems    []string
		Before     []string `json:"before_systems"`
		After      []string `json:"after_systems"`
	}
	for _, tc := range []struct {
		name                       string
		affected, context, systems []string
		association, tsv           string
		includeBeta                bool
	}{
		{"default", nil, []string{"--diff"}, []string{"alpha", "beta", "gamma"}, "alpha → gamma; staged: beta", "alpha->gamma; staged: beta", true},
		{"explicit base", []string{"--base", "HEAD"}, []string{"--base", "HEAD"}, []string{"alpha", "gamma"}, "alpha → gamma", "alpha->gamma", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertRow := func(rows []row) {
				t.Helper()
				if len(rows) != 1 || rows[0].ID != id || rows[0].Change != "modified" ||
					!slices.Equal(rows[0].Before, []string{"alpha"}) || !slices.Equal(rows[0].After, []string{"gamma"}) ||
					!slices.Equal(rows[0].Systems, tc.systems) {
					t.Errorf("want one alpha → gamma row with systems %v, got %+v", tc.systems, rows)
				}
			}
			affected := append([]string{"affected"}, tc.affected...)
			context := append([]string{"context"}, tc.context...)
			var rows []row
			assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, append(affected, "--json")...)), &rows))
			assertRow(rows)
			var payload struct {
				Packet struct {
					Changes []row `json:"knowledge_changes"`
				}
			}
			assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, append(context, "--json")...)), &payload))
			assertRow(payload.Packet.Changes)
			assertContains(t, mustCLI(t, repo, append(affected, "--tsv")...), "\t"+tc.tsv+"\t")
			for _, args := range [][]string{affected, context} {
				out := mustCLI(t, repo, args...)
				assertContains(t, out, "knowledge: modified ["+tc.association+"]")
				if strings.Count(out, id) != 1 {
					t.Errorf("expected one mention of %s in:\n%s", id, out)
				}
				if args[0] == "context" && strings.Contains(out, betaRule) != tc.includeBeta {
					t.Errorf("wrong selection of beta's rule in:\n%s", out)
				}
			}
		})
	}
}

func TestStagedKnowledgeAdditionSurvivesUnstagedRemoval(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "baseline")
	term := extractID(t, mustCLI(t, repo, "new", "term", "Receipt", "--definition", "Confirmation of a completed job."), "TERM-")
	path := ".keel/term/" + term + ".yaml"
	runGit(t, repo, "add", path)
	assertNoError(t, os.Remove(filepath.Join(repo, path)))
	assertContains(t, mustCLI(t, repo, "affected"), term, "Receipt", "knowledge: added")
	assertContains(t, mustCLI(t, repo, "context", "--diff"), "added "+term+": Receipt")
}
