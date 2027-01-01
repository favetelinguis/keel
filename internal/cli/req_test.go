package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func runGit(t *testing.T, dir string, args ...string) string {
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

var retiredReqFields = []string{"system", "level", "verification", "implemented_by", "verified_by", "scope", "derived_from", "sources"}

func TestReqBeforeImplementation(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	run := func(extra ...string) cliResult {
		return execCLI(t, repo, append([]string{"new", "req", "Redact credentials", "--summary", "Exclude credentials from logs."}, extra...)...)
	}
	assertRejected := func(res cliResult, want string) {
		t.Helper()
		if res.ExitCode == 0 {
			t.Fatal("invalid Requirement was accepted")
		}
		assertContains(t, res.Stderr, want)
		matches, err := filepath.Glob(filepath.Join(repo, ".keel/req/*.yaml"))
		assertNoError(t, err)
		if len(matches) != 0 {
			t.Fatalf("invalid writes: %v", matches)
		}
	}
	assertRejected(run("--system", "api"), "create one with `keel new system`")
	mustCLI(t, repo, "new", "system", "API", "--summary", "Accepts requests.")
	mustCLI(t, repo, "new", "system", "Worker", "--summary", "Executes jobs.", "--depends-on", "api|Supplies queued requests.")
	mustCLI(t, repo, "new", "system", "Console", "--summary", "Displays jobs.", "--depends-on", "api|Supplies job details.")
	assertRejected(run(), "systems requires at least one declared System slug")
	assertRejected(run("--system", "api", "--system", "api"), `duplicate system "api"`)
	assertRejected(run("--system", "missing"), `unknown system "missing"`)
	res := run("--system", "api", "--system", "worker")
	assertExitCode(t, res, 0)
	id := extractID(t, res.Stdout, "REQ-")
	retired := extractID(t, mustCLI(t, repo, "new", "req", "Credentials in old logs", "--summary", "Legacy rule.", "--system", "api", "--status", "deprecated"), "REQ-")
	mustCLI(t, repo, "check")
	for _, slug := range []string{"api", "worker", "console"} {
		want := 1
		if slug == "console" {
			want = 0
		}
		for _, args := range [][]string{
			{"context", "--system", slug},
			{"list", "--type", "req", "--system", slug, "--status", "active"},
			{"search", "credentials", "--type", "req", "--system", slug, "--status", "active"},
		} {
			out := mustCLI(t, repo, args...)
			if strings.Count(out, id) != want || strings.Contains(out, retired) {
				t.Fatalf("%v: want %d matches for %s and no deprecated rule:\n%s", args, want, id, out)
			}
		}
	}
	assertContains(t, mustCLI(t, repo, "context", "--system", "console"), "-> api: Supplies job details.")
	assertContains(t, mustCLI(t, repo, "show", id), "Systems:      api, worker", "Exclude credentials from logs.")
	for _, args := range [][]string{{"list", "--type", "req"}, {"search", "redact", "--type", "req"}} {
		out := mustCLI(t, repo, append(args, "--system", "worker", "--tsv")...)
		if strings.TrimSuffix(out, "\n") != id+"\treq\t\tactive\t\tapi,worker\tRedact credentials" {
			t.Fatalf("unexpected TSV: %q", out)
		}
		var rows []map[string]any
		assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, append(args, "--system", "worker", "--json")...)), &rows))
		if len(rows) != 1 || rows[0]["id"] != id || rows[0]["meta"] != nil {
			t.Fatalf("unexpected rows: %v", rows)
		}
		assertReqRecord(t, rows[0])
	}
	var doc map[string]any
	assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, "show", id, "--json")), &doc))
	assertReqRecord(t, doc)
	persisted, err := os.ReadFile(filepath.Join(repo, ".keel/req", id+".yaml"))
	assertNoError(t, err)
	var canonical map[string]any
	assertNoError(t, yaml.Unmarshal(persisted, &canonical))
	assertReqRecord(t, canonical)
}

func assertReqRecord(t *testing.T, doc map[string]any) {
	t.Helper()
	members, ok := doc["systems"].([]any)
	if !ok || !slices.Equal(members, []any{"api", "worker"}) {
		t.Fatalf("unexpected membership: %v", doc)
	}
	for _, field := range retiredReqFields {
		if _, ok := doc[field]; ok {
			t.Fatalf("retired field %q appeared in %v", field, doc)
		}
	}
}

func TestReqApplyEditAndRetiredInputs(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	mustCLI(t, repo, "new", "system", "API", "--summary", "Owns the API.")
	template := mustCLI(t, repo, "new", "req", "--template", "--system", "api")
	var doc map[string]any
	assertNoError(t, yaml.Unmarshal([]byte(template), &doc))
	for _, field := range retiredReqFields {
		if _, ok := doc[field]; ok {
			t.Fatalf("retired field %q appeared in template", field)
		}
	}
	apply := func(body string) cliResult {
		return execCLIWithInput(t, repo, strings.NewReader(body), "apply", "-f", "-")
	}
	res := apply(`type: req
title: Authenticate requests
systems: [api]
summary: Authenticate every request.
flow: [Read credentials, Validate credentials]
must: [Accept only valid credentials]
dont: [Log credential values]
`)
	assertExitCode(t, res, 0)
	id := extractID(t, res.Stdout, "REQ-")
	editor := writeFakeEditor(t, t.TempDir(), "edit-req.sh", `sed -i.bak 's/Validate credentials/Verify credentials/' "$1"`)
	assertExitCode(t, execCLIWithEnv(t, repo, append(os.Environ(), "EDITOR="+editor), "edit", id), 0)
	mustCLI(t, repo, "update", id, "--summary", "Authenticate each request.")
	assertContains(t, mustCLI(t, repo, "show", id), "Authenticate each request.", "2. Verify credentials", "Accept only valid credentials", "Log credential values")
	path := filepath.Join(repo, ".keel/req", id+".yaml")
	before, err := os.ReadFile(path)
	assertNoError(t, err)
	for _, field := range retiredReqFields {
		bad := apply(string(before) + field + ": retired\n")
		assertExitCode(t, bad, 1)
		assertContains(t, bad.Stderr, "field "+field+" not found")
	}
	for _, tc := range []struct{ body, diagnostic string }{
		{"systems: []", "at least one declared System"},
		{"systems: [api, api]", `duplicate system "api"`},
		{"systems: [absent]", `unknown system "absent"`},
	} {
		bad := apply(strings.Replace(string(before), "systems:\n  - api", tc.body, 1))
		assertExitCode(t, bad, 1)
		assertContains(t, bad.Stderr, tc.diagnostic)
	}
	help := mustCLI(t, repo, "new", "req", "--help")
	for _, flag := range []string{"--level", "--verification", "--implemented-by", "--verified-by", "--scope", "--derived-from", "--source"} {
		if strings.Contains(help, flag) {
			t.Fatalf("retired help flag %s", flag)
		}
		bad := execCLI(t, repo, "new", "req", "Bad", flag, "old")
		if bad.ExitCode == 0 {
			t.Fatalf("accepted %s", flag)
		}
		assertContains(t, bad.Stderr, "unknown flag: "+flag)
	}
	for _, flag := range []string{"--scope", "--source", "--level"} {
		if bad := execCLI(t, repo, "update", id, flag, "old"); bad.ExitCode == 0 {
			t.Fatalf("accepted %s", flag)
		}
	}
	bad := execCLI(t, repo, "update", id, "--system", "absent")
	assertExitCode(t, bad, 1)
	assertContains(t, bad.Stderr, `unknown system "absent"`)
	bad = execCLI(t, repo, "context", "--review")
	if bad.ExitCode == 0 {
		t.Fatal("accepted retired --review")
	}
	assertContains(t, bad.Stderr, "unknown flag: --review")
	after, err := os.ReadFile(path)
	assertNoError(t, err)
	if string(before) != string(after) {
		t.Fatal("failed writes changed the rule")
	}
	mustCLI(t, repo, "check")
	for _, tc := range []struct{ document, diagnostic string }{
		{strings.Replace(string(before), "systems:\n  - api", "systems: [absent]", 1), `unknown system "absent"`},
		{string(before) + "level: obsolete\n", "field level not found"},
	} {
		writeRepoFile(t, repo, ".keel/req/"+id+".yaml", tc.document)
		bad = execCLI(t, repo, "check")
		assertExitCode(t, bad, 1)
		assertContains(t, bad.Stderr, tc.diagnostic)
	}
}

func TestReqPathAndDiffFollowSystemScope(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	mustCLI(t, repo, "new", "system", "API", "--summary", "Owns the API.")
	id := extractID(t, mustCLI(t, repo, "new", "req", "Redact credentials", "--system", "api", "--summary", "Redact credentials from all logs."), "REQ-")
	path := filepath.Join(repo, ".keel/req", id+".yaml")
	before, err := os.ReadFile(path)
	assertNoError(t, err)
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "planning")
	writeRepoFile(t, repo, "old/handler.go", "package sample\n")
	runGit(t, repo, "add", "old/handler.go")
	if out := mustCLI(t, repo, "context", "--diff"); strings.Contains(out, id) {
		t.Fatal(out)
	}
	mustCLI(t, repo, "update", "api", "--scope", "old")
	assertContains(t, mustCLI(t, repo, "context", "--for", "old/handler.go"), id)
	assertContains(t, mustCLI(t, repo, "context", "--diff"), id)
	assertContains(t, mustCLI(t, repo, "affected", "--tsv"), id+"\treq\t\tactive\t\tapi\t")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "implement API")
	writeRepoFile(t, repo, "new/handler.go", "package sample\n// moved\n")
	assertNoError(t, os.Remove(filepath.Join(repo, "old/handler.go")))
	mustCLI(t, repo, "update", "api", "--scope", "new")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "move API")
	if out := mustCLI(t, repo, "context", "--for", "old/handler.go"); strings.Contains(out, id) {
		t.Fatal(out)
	}
	assertContains(t, mustCLI(t, repo, "context", "--for", "new/handler.go"), id)
	assertContains(t, mustCLI(t, repo, "context", "--base", "HEAD~1"), id)
	var impacted []struct {
		ID           string
		MatchedFiles []string `json:"matched_files"`
	}
	assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, "affected", "--base", "HEAD~1", "--json")), &impacted))
	var matched []string
	for _, r := range impacted {
		if r.ID == id {
			matched = append(matched, r.MatchedFiles...)
		}
	}
	if !slices.Equal(matched, []string{"new/handler.go"}) {
		t.Fatalf("unexpected impact: %v", impacted)
	}
	after, err := os.ReadFile(path)
	assertNoError(t, err)
	if string(before) != string(after) {
		t.Fatal("scope change rewrote the Requirement")
	}
	mustCLI(t, repo, "check")
}
