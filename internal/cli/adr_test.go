package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var retiredADRFields = []string{"system", "status", "accepted_at", "seal", "supersedes", "superseded_by", "effective_status", "sources"}

func TestADRBeforeImplementation(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	create := func(extra ...string) cliResult {
		return execCLI(t, repo, append([]string{"new", "adr", "Dispatch through a queue", "--decision", "Dispatch asynchronously so requests can finish before jobs execute."}, extra...)...)
	}
	reject := func(res cliResult, want string) {
		t.Helper()
		if res.ExitCode == 0 {
			t.Fatal("invalid ADR was accepted")
		}
		assertContains(t, res.Stderr, want)
		files, err := filepath.Glob(filepath.Join(repo, ".keel/adr/*.yaml"))
		assertNoError(t, err)
		if len(files) != 0 {
			t.Fatalf("unexpected ADR writes: %v", files)
		}
	}
	reject(create(), "create one with `keel new system`")
	reject(create("--system", "api"), "create one with `keel new system`")
	mustCLI(t, repo, "new", "system", "API", "--summary", "Accepts requests.")
	mustCLI(t, repo, "new", "system", "Worker", "--summary", "Executes jobs.", "--depends-on", "api|Supplies queued requests.")
	mustCLI(t, repo, "new", "system", "Console", "--summary", "Displays jobs.", "--depends-on", "api|Supplies job details.")
	reject(create(), "systems requires at least one declared System slug")
	reject(create("--system", "api", "--system", "api"), `duplicate system "api"`)
	reject(create("--system", "unknown"), `unknown system "unknown"`)
	res := create("--system", "api")
	assertExitCode(t, res, 0)
	id := extractID(t, res.Stdout, "ADR-")
	read := func(want ...any) {
		t.Helper()
		var doc map[string]any
		assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, "show", id, "--json")), &doc))
		assertADRRecord(t, doc, want...)
		persisted, err := os.ReadFile(filepath.Join(repo, ".keel/adr", id+".yaml"))
		assertNoError(t, err)
		doc = nil
		assertNoError(t, yaml.Unmarshal(persisted, &doc))
		assertADRRecord(t, doc, want...)
		if len(want) == 1 && (doc["options"] != nil || doc["consequences"] != nil) {
			t.Fatalf("minimal ADR contains optional sections: %v", doc)
		}
	}
	read("api")
	mustCLI(t, repo, "update", id, "--system", "api", "--system", "worker", "--option", "Synchronous calls:Increase request latency.", "--consequence", "Jobs can finish out of order.")
	read("api", "worker")
	mustCLI(t, repo, "check")
	assertContains(t, mustCLI(t, repo, "show", id), "api, worker", "Dispatch asynchronously", "Considered Options", "Increase request latency.", "Jobs can finish out of order.")
	assertContains(t, mustCLI(t, repo, "context", "--map"), "-> api: Supplies queued requests.")
	for _, slug := range []string{"api", "worker", "console"} {
		want := 1
		if slug == "console" {
			want = 0
		}
		for _, args := range [][]string{{"context", "--system", slug}, {"list", "--type", "adr", "--system", slug}, {"search", "dispatch", "--type", "adr", "--system", slug}} {
			out := mustCLI(t, repo, args...)
			if strings.Count(out, id) != want {
				t.Fatalf("%v: want %d matches for %s:\n%s", args, want, id, out)
			}
		}
	}
	req := extractID(t, mustCLI(t, repo, "new", "req", "Retain completed jobs", "--system", "api", "--system", "worker", "--summary", "Keep completed jobs available for inspection."), "REQ-")
	mustCLI(t, repo, "check")
	assertContains(t, mustCLI(t, repo, "context", "--system", "worker"), req, id, "-> api: Supplies queued requests.")
	issueRes := execCLIWithInput(t, repo, strings.NewReader("type: issue\nkind: task\ntitle: Check jobs\nsystems: [api, worker]\ndescription: Consider "+id+".\n"), "apply", "-f", "-")
	assertExitCode(t, issueRes, 0)
	issue := extractID(t, issueRes.Stdout, "ISS-")
	if out := mustCLI(t, repo, "context", "--issue", issue); strings.Count(out, id) != 1 || strings.Count(out, req) != 1 {
		t.Fatalf("shared records should appear once despite multiple matches:\n%s", out)
	}
	for _, args := range [][]string{{"list", "--type", "adr"}, {"search", "latency", "--type", "adr"}} {
		var rows []map[string]any
		assertNoError(t, json.Unmarshal([]byte(mustCLI(t, repo, append(args, "--system", "worker", "--json")...)), &rows))
		if len(rows) != 1 || rows[0]["id"] != id || rows[0]["meta"] != nil {
			t.Fatalf("unexpected rows: %v", rows)
		}
		assertADRRecord(t, rows[0], "api", "worker")
		if out := strings.TrimSpace(mustCLI(t, repo, append(args, "--tsv")...)); out != id+"\tadr\t\t\t\tapi,worker\tDispatch through a queue" {
			t.Fatalf("unexpected TSV: %q", out)
		}
	}
}

func TestADRReplacementLeavesHistoryInGit(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	writeRepoFile(t, repo, "dispatch.go", "package dispatch\n")
	addSystem(t, repo, "dispatcher", "dispatch.go")
	old := extractID(t, mustCLI(t, repo, "new", "adr", "Dispatch synchronously", "--system", "dispatcher", "--decision", "Use direct calls for the prototype."), "ADR-")
	path := ".keel/adr/" + old + ".yaml"
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "Record the prototype decision")
	base := runGit(t, repo, "rev-parse", "HEAD")
	assertContains(t, mustCLI(t, repo, "search", "prototype", "--type", "adr"), old)
	current := extractID(t, mustCLI(t, repo, "new", "adr", "Dispatch from a queue", "--system", "dispatcher", "--decision", "Use a durable queue so jobs survive restarts.", "--option", "Direct calls:Dropped because a restart could lose jobs."), "ADR-")
	runGit(t, repo, "rm", path)
	mustCLI(t, repo, "check")
	assertContains(t, runGit(t, repo, "show", base+":"+path), "Use direct calls for the prototype.")
	writeRepoFile(t, repo, "dispatch.go", "package dispatch\n// Queued dispatch.\n")
	runGit(t, repo, "add", "dispatch.go")
	verify := func() {
		t.Helper()
		for _, args := range [][]string{{"search", "dispatch", "--type", "adr"}, {"context", "--system", "dispatcher"}, {"context", "--diff"}, {"context", "--base", base}} {
			out := mustCLI(t, repo, args...)
			if strings.Count(out, current) != 1 || strings.Contains(out, "Use direct calls for the prototype.") {
				t.Fatalf("%v: want only the current decision's rationale:\n%s", args, out)
			}
			if args[1] == "--diff" || args[1] == "--base" {
				assertContains(t, out, "deleted "+old+" [dispatcher]")
			} else if strings.Contains(out, old) {
				t.Fatalf("%v: deleted decision leaked into current knowledge:\n%s", args, out)
			}
		}
	}
	verify()
	assertNoError(t, os.Remove(filepath.Join(repo, ".keel/index.db")))
	verify()
}

func TestADRRetiredLifecycleInputs(t *testing.T) {
	repo := initGitRepo(t)
	mustCLI(t, repo, "init")
	declareSystems(t, repo, "dispatch")
	starter := mustCLI(t, repo, "new", "adr", "--system", "dispatch", "--template")
	var doc map[string]any
	assertNoError(t, yaml.Unmarshal([]byte(starter), &doc))
	assertADRRecord(t, doc, "dispatch")
	res := execCLIWithInput(t, repo, strings.NewReader(starter), "apply", "-f", "-")
	assertExitCode(t, res, 0)
	id := extractID(t, res.Stdout, "ADR-")
	path := filepath.Join(repo, ".keel/adr", id+".yaml")
	original, err := os.ReadFile(path)
	assertNoError(t, err)
	for _, tc := range []struct{ members, diagnostic string }{
		{"systems: []", "systems requires at least one declared System slug"},
		{"systems: [dispatch, dispatch]", `duplicate system "dispatch"`},
		{"systems: [missing]", `unknown system "missing"`},
	} {
		invalid := strings.Replace(starter, "systems:\n  - dispatch", tc.members, 1)
		res := execCLIWithInput(t, repo, strings.NewReader(invalid), "apply", "-f", "-")
		assertExitCode(t, res, 1)
		assertContains(t, res.Stderr, tc.diagnostic)
	}
	res = execCLI(t, repo, "update", id, "--system", "missing")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, `unknown system "missing"`)
	for _, key := range retiredADRFields {
		invalid := starter + key + ": unused\n"
		res := execCLIWithInput(t, repo, strings.NewReader(invalid), "apply", "-f", "-")
		assertExitCode(t, res, 1)
		assertContains(t, res.Stderr, "field "+key+" not found")
	}
	for _, args := range [][]string{
		{"new", "adr", "--supersedes", id}, {"new", "adr", "--source", "example"}, {"new", "adr", "--status", "draft"},
		{"update", id, "--accept"}, {"update", id, "--source", "example"}, {"update", id, "--supersedes", id}, {"check", "--base", "HEAD"},
	} {
		res := execCLI(t, repo, args...)
		if res.ExitCode == 0 {
			t.Fatalf("obsolete input accepted: %v", args)
		}
		assertContains(t, res.Stderr, "unknown flag")
	}
	res = execCLI(t, repo, "update", id, "--status", "draft")
	assertExitCode(t, res, 2)
	assertContains(t, res.Stderr, "--status does not apply to ADRs")
	for _, args := range [][]string{{"new", "adr", "--help"}, {"update", "--help"}, {"check", "--help"}, {"show", id}, {"list", "--type", "adr"}} {
		out := mustCLI(t, repo, args...)
		for _, stale := range []string{"--accept", "--source", "--supersedes", "draft ADR", "immutability", "Seal:", "Supersedes:", "AcceptedAt:"} {
			if strings.Contains(out, stale) {
				t.Fatalf("%v exposes retired %q:\n%s", args, stale, out)
			}
		}
	}
	unchanged, err := os.ReadFile(path)
	assertNoError(t, err)
	if string(original) != string(unchanged) {
		t.Fatal("rejected updates changed the ADR")
	}
	assertNoError(t, os.WriteFile(path, append(original, []byte("seal: retired\n")...), 0o644))
	res = execCLI(t, repo, "check")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, "yaml_parse", id, "field seal not found")
	assertNoError(t, os.WriteFile(path, []byte(strings.Replace(string(original), "  - dispatch", "  - missing", 1)), 0o644))
	res = execCLI(t, repo, "check")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, "schema", id, `unknown system "missing"`)
}

func assertADRRecord(t *testing.T, doc map[string]any, want ...any) {
	t.Helper()
	members, ok := doc["systems"].([]any)
	if !ok || !slices.Equal(members, want) {
		t.Fatalf("unexpected membership: %v", doc)
	}
	for _, key := range retiredADRFields {
		if _, ok := doc[key]; ok {
			t.Fatalf("retired field %q appeared in %v", key, doc)
		}
	}
}
