package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var sysIDPattern = regexp.MustCompile(`SYS-\d{8}-[0-9a-f]{4}`)

func initSystemRepo(t *testing.T, files ...string) string {
	t.Helper()
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)
	for _, f := range files {
		writeRepoFile(t, repo, f, "content\n")
	}
	return repo
}

func writeRepoFile(t *testing.T, repo, rel, body string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	assertNoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	assertNoError(t, os.WriteFile(p, []byte(body), 0o644))
}

func mustCLI(t *testing.T, repo string, args ...string) string {
	t.Helper()
	res := execCLI(t, repo, args...)
	assertExitCode(t, res, 0)
	return res.Stdout
}

func addSystem(t *testing.T, repo, slug, scope string, extra ...string) string {
	t.Helper()
	args := append([]string{"new", "system", strings.ToUpper(slug[:1]) + slug[1:] + " area", "--slug", slug,
		"--summary", "Owns " + slug, "--scope", scope}, extra...)
	return sysIDPattern.FindString(mustCLI(t, repo, args...))
}

func assertContains(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Fatalf("missing %q in:\n%s", w, got)
		}
	}
}

func TestSystemLifecycle(t *testing.T) {
	repo := initSystemRepo(t, "store/a.go", "index/b.go")
	storeID := addSystem(t, repo, "store", "store/**")
	idxID := addSystem(t, repo, "index", "index", "--depends-on", "store|Reads canonical zebrafish YAML")
	if storeID == "" || idxID == "" {
		t.Fatal("expected SYS ids")
	}

	assertContains(t, mustCLI(t, repo, "show", "index"), idxID, "DependsOn:", "store: Reads canonical zebrafish YAML")
	assertContains(t, mustCLI(t, repo, "show", storeID), "UsedBy:", "index: Reads canonical zebrafish YAML")

	tsv := mustCLI(t, repo, "list", "--type", "system", "--tsv")
	assertContains(t, tsv, idxID+"\tsystem\t\tactive\tdeps=1\tindex\tIndex area")
	assertContains(t, mustCLI(t, repo, "search", "zebrafish"), idxID)

	mustCLI(t, repo, "update", "index", "--status", "deprecated", "--summary", "Gone")
	assertContains(t, mustCLI(t, repo, "show", "index"), "deprecated", "Gone")

	t.Run("edit by slug", func(t *testing.T) {
		script := filepath.Join(t.TempDir(), "ed.sh")
		assertNoError(t, os.WriteFile(script, []byte("#!/bin/sh\nsed -i 's/Owns store/Owns files/' \"$1\"\n"), 0o755))
		res := execCLIWithEnv(t, repo, []string{"EDITOR=" + script, "PATH=" + os.Getenv("PATH")}, "edit", "store")
		assertExitCode(t, res, 0)
		assertContains(t, mustCLI(t, repo, "show", "store"), "Owns files")
	})

	t.Run("apply creates and updates", func(t *testing.T) {
		yml := "type: system\nslug: cli\ntitle: CLI\nsummary: Commands\nscope: [store/a.go]\n"
		res := execCLIWithInput(t, repo, strings.NewReader(yml), "apply", "-f", "-")
		assertExitCode(t, res, 0)
		id := sysIDPattern.FindString(res.Stdout)
		res = execCLIWithInput(t, repo, strings.NewReader("id: "+id+"\n"+strings.Replace(yml, "Commands", "Verbs", 1)), "apply", "-f", "-")
		assertExitCode(t, res, 0)
		assertContains(t, mustCLI(t, repo, "show", "cli"), "Verbs")
	})

	t.Run("template", func(t *testing.T) {
		yml := mustCLI(t, repo, "new", "system", "--template")
		assertContains(t, yml, "type: system", "# depends_on:", "# scope:")
		planningRepo := initSystemRepo(t)
		assertExitCode(t, execCLIWithInput(t, planningRepo, strings.NewReader(yml), "apply", "-f", "-"), 0)
		assertContains(t, mustCLI(t, planningRepo, "check"), "0 errors, 0 warnings")
	})
}

func TestSystemPlanningWithoutScope(t *testing.T) {
	repo := initSystemRepo(t)
	mustCLI(t, repo, "new", "system", "Consumer", "--summary", "Owns requests", "--depends-on", "provider|Supplies records")
	res := execCLI(t, repo, "check")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, "dangling_edge", `unknown system "provider"`)

	mustCLI(t, repo, "new", "system", "Provider", "--summary", "Owns records")
	assertContains(t, mustCLI(t, repo, "check"), "0 errors, 0 warnings")
	assertContains(t, mustCLI(t, repo, "context", "--map"), "consumer: Consumer", "provider: Provider", "-> provider: Supplies records")
	assertContains(t, mustCLI(t, repo, "context", "--system", "consumer"), "-> provider: Supplies records")
	assertContains(t, mustCLI(t, repo, "context", "--system", "provider"), "<- consumer: Supplies records")
}

func TestSystemScopeWrites(t *testing.T) {
	for _, tc := range []struct {
		name, scope, diagnostic string
	}{
		{name: "omitted"},
		{name: "tracked file", scope: "tracked.txt"},
		{name: "untracked file", scope: "local/draft.txt"},
		{name: "directory", scope: "local/"},
		{name: "glob", scope: "local/**/*.txt"},
		{name: "submodule", scope: "deps/module"},
		{name: "malformed blank", scope: " ", diagnostic: "must not be blank"},
		{name: "malformed absolute", scope: "/tracked.txt", diagnostic: "repository-relative"},
		{name: "malformed traversal", scope: "../tracked.txt", diagnostic: "repository-relative"},
		{name: "missing path", scope: "missing.txt", diagnostic: "matches nothing"},
		{name: "unmatched glob", scope: "local/**/missing?.txt", diagnostic: "matches nothing"},
		{name: "git metadata", scope: ".git/**", diagnostic: ".git and .keel are excluded"},
		{name: "keel metadata", scope: "./.keel", diagnostic: ".git and .keel are excluded"},
		{name: "nested Git marker", scope: "deps/module/.git", diagnostic: ".git and .keel are excluded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initSystemRepo(t, "tracked.txt", "local/draft.txt")
			runGit(t, repo, "add", "tracked.txt")
			runGit(t, repo, "commit", "-qm", "tracked baseline")
			if tc.name == "submodule" || tc.name == "nested Git marker" {
				module := initGitRepo(t)
				runGit(t, module, "commit", "--allow-empty", "-qm", "module baseline")
				runGit(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "--", module, "deps/module")
			}

			var scopeArgs []string
			var scopeYAML string
			if tc.scope != "" {
				scopeArgs = []string{"--scope", tc.scope}
				scopeYAML = "scope: [" + strconv.Quote(tc.scope) + "]\n"
			}
			id := sysIDPattern.FindString(mustCLI(t, repo, "new", "system", "Existing", "--summary", "Owns existing work"))
			dir := filepath.Join(repo, ".keel", "system")
			file := filepath.Join(dir, id+".yaml")
			before, err := os.ReadFile(file)
			assertNoError(t, err)

			for _, write := range []struct {
				name string
				run  func() cliResult
			}{
				{"new", func() cliResult {
					return execCLI(t, repo, append([]string{"new", "system", "New", "--summary", "Owns new work"}, scopeArgs...)...)
				}},
				{"update", func() cliResult {
					return execCLI(t, repo, append([]string{"update", "existing", "--summary", "Owns updated work"}, scopeArgs...)...)
				}},
				{"apply create", func() cliResult {
					return execCLIWithInput(t, repo, strings.NewReader("type: system\nslug: applied\ntitle: Applied\nsummary: Owns applied work\n"+scopeYAML), "apply", "-f", "-")
				}},
				{"apply update", func() cliResult {
					return execCLIWithInput(t, repo, strings.NewReader("id: "+id+"\ntype: system\nslug: existing\ntitle: Existing\nsummary: Owns applied changes\n"+scopeYAML), "apply", "-f", "-")
				}},
			} {
				t.Run(write.name, func(t *testing.T) {
					res := write.run()
					if tc.diagnostic == "" {
						assertExitCode(t, res, 0)
						if tc.scope != "" {
							writtenID := sysIDPattern.FindString(res.Stdout)
							assertContains(t, mustCLI(t, repo, "show", writtenID), "Scope:", tc.scope)
						}
						return
					}
					assertExitCode(t, res, 1)
					assertContains(t, res.Stderr, strconv.Quote(tc.scope), tc.diagnostic, "correct the path or omit scope")
					files, err := os.ReadDir(dir)
					assertNoError(t, err)
					after, err := os.ReadFile(file)
					assertNoError(t, err)
					if len(files) != 1 || string(after) != string(before) {
						t.Fatalf("failed write changed canonical System files: %v\n%s", files, after)
					}
				})
			}
			mustCLI(t, repo, "check")
		})
	}
}

func TestSystemScopeRejectsInvalidYAMLTypes(t *testing.T) {
	for _, tc := range []struct{ scope, diagnostic string }{
		{"[null]", "scope[0] must be a string"},
		{"[tracked.txt, null]", "scope[1] must be a string"},
		{"[true]", "scope[0] must be a string"},
		{"[123]", "scope[0] must be a string"},
		{"[[tracked.txt]]", "scope[0] must be a string"},
		{"[{path: tracked.txt}]", "scope[0] must be a string"},
		{"tracked.txt", "scope must be a sequence"},
		{"{path: tracked.txt}", "scope must be a sequence"},
		{"null", "scope must be a sequence"},
	} {
		t.Run(tc.scope, func(t *testing.T) {
			repo := initSystemRepo(t, "tracked.txt", "true", "123")
			id := addSystem(t, repo, "reader", "tracked.txt")
			path := ".keel/system/" + id + ".yaml"
			before, err := os.ReadFile(filepath.Join(repo, path))
			assertNoError(t, err)
			bad := strings.Replace(string(before), "scope:\n  - tracked.txt\n", "scope: "+tc.scope+"\n", 1)
			if bad == string(before) {
				t.Fatalf("fixture substitution failed:\n%s", before)
			}

			t.Run("apply", func(t *testing.T) {
				res := execCLIWithInput(t, repo, strings.NewReader(bad), "apply", "-f", "-")
				assertExitCode(t, res, 1)
				assertContains(t, res.Stderr, tc.diagnostic, "omit scope")
				after, err := os.ReadFile(filepath.Join(repo, path))
				assertNoError(t, err)
				if string(after) != string(before) {
					t.Fatalf("failed apply changed the prior record:\n%s", after)
				}
			})
			t.Run("check", func(t *testing.T) {
				writeRepoFile(t, repo, path, bad)
				res := execCLI(t, repo, "check")
				assertExitCode(t, res, 1)
				assertContains(t, res.Stderr, id, tc.diagnostic, "omit scope")
			})
		})
	}
}

func TestSystemScopeRecoveryAfterMove(t *testing.T) {
	repo := initSystemRepo(t, "before.txt")
	addSystem(t, repo, "reader", "before.txt")
	mustCLI(t, repo, "check")

	assertNoError(t, os.Rename(filepath.Join(repo, "before.txt"), filepath.Join(repo, "after.txt")))
	res := execCLI(t, repo, "check")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, "system_scope_invalid", `"before.txt" matches nothing`, "correct the path or omit scope", "--scope ''")
	res = execCLI(t, repo, "update", "reader", "--summary", "Should not persist")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, `"before.txt" matches nothing`, "correct the path or omit scope")
	assertContains(t, mustCLI(t, repo, "show", "reader"), "Owns reader")

	mustCLI(t, repo, "update", "reader", "--scope", "after.txt")
	mustCLI(t, repo, "check")
	assertContains(t, mustCLI(t, repo, "context", "--for", "after.txt"), "reader:")

	assertNoError(t, os.Remove(filepath.Join(repo, "after.txt")))
	assertExitCode(t, execCLI(t, repo, "check"), 1)
	mustCLI(t, repo, "update", "reader", "--scope", "")
	assertContains(t, mustCLI(t, repo, "check"), "0 errors, 0 warnings")
	if out := mustCLI(t, repo, "show", "reader"); strings.Contains(out, "Scope:") {
		t.Fatalf("cleared scope still present:\n%s", out)
	}
}

func TestSystemValidation(t *testing.T) {
	repo := initSystemRepo(t, "a.md")
	addSystem(t, repo, "docs", "a.md")
	base := []string{"new", "system", "X", "--summary", "s", "--scope", "a.md"}
	cases := map[string]struct {
		args []string
		want string
	}{
		"bad slug":      {[]string{"--slug", "Not_Kebab"}, "kebab-case"},
		"duplicate":     {[]string{"--slug", "docs"}, "already used"},
		"long summary":  {[]string{"--slug", "x", "--summary", strings.Repeat("a", 201)}, "200"},
		"self edge":     {[]string{"--slug", "x", "--depends-on", "x|loop"}, "itself"},
		"bad edge":      {[]string{"--slug", "x", "--depends-on", "docs"}, "slug|contract"},
		"long contract": {[]string{"--slug", "x", "--depends-on", "docs|" + strings.Repeat("a", 161)}, "160"},
		"bad status":    {[]string{"--slug", "x", "--status", "retired"}, "status"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			res := execCLI(t, repo, append(append([]string{}, base...), tc.args...)...)
			if res.ExitCode == 0 {
				t.Fatalf("expected failure, got:\n%s", res.Stdout)
			}
			assertContains(t, res.Stderr, tc.want)
		})
	}
	t.Run("unknown system rejected once systems exist", func(t *testing.T) {
		res := execCLI(t, repo, "new", "issue", "t", "--system", "nope")
		assertExitCode(t, res, 1)
		assertContains(t, res.Stderr, "unknown system")
	})
}

func TestSystemCheck(t *testing.T) {
	t.Run("anchors: file, dir, glob, submodule", func(t *testing.T) {
		repo := initSystemRepo(t, "plan/q1.md", "notes.md", "lib/x/y.go")
		assertNoError(t, os.MkdirAll(filepath.Join(repo, "vendor/empty"), 0o755))
		writeRepoFile(t, repo, ".gitmodules", "[submodule \"r\"]\n\tpath = remote/mod\n\turl = x\n")
		addSystem(t, repo, "files", "notes.md")
		addSystem(t, repo, "dirs", "plan")
		addSystem(t, repo, "globs", "lib/**/*.go")
		addSystem(t, repo, "subs", "vendor/empty", "--scope", "remote/mod")
		assertContains(t, mustCLI(t, repo, "check"), "0 errors, 0 warnings")
	})

	t.Run("diagnostics and policies", func(t *testing.T) {
		repo := initSystemRepo(t, "a/f.go", "b/f.go")
		addSystem(t, repo, "a", "a", "--depends-on", "b|x", "--depends-on", "ghost|y")
		addSystem(t, repo, "b", "b/**", "--depends-on", "a|z", "--scope", "a/f.go")
		writeRepoFile(t, repo, ".keel/system/SYS-20260101-dead.yaml",
			"id: SYS-20260101-dead\ntype: system\nslug: a\ntitle: dup\nstatus: active\nsummary: s\ncreated_at: 2026-01-01T00:00:00Z\nupdated_at: 2026-01-01T00:00:00Z\n")
		res := execCLI(t, repo, "check")
		assertExitCode(t, res, 1)
		assertContains(t, res.Stderr, "duplicate_system_slug", "dangling_edge",
			"[warn]", "system_cycle", "system_scope_overlap")

		for _, sev := range []string{"error", "off"} {
			writeRepoFile(t, repo, ".keel/policy.yaml", "check:\n  system_cycle: "+sev+"\n  system_scope_overlap: "+sev+"\n")
			out := execCLI(t, repo, "check").Stderr
			for _, rule := range []string{"system_cycle", "system_scope_overlap"} {
				got := regexp.MustCompile(`\[(\w+)\][^\n]*\(` + rule + `\)`).FindStringSubmatch(out)
				if sev == "off" && got != nil || sev == "error" && (got == nil || got[1] != "error") {
					t.Fatalf("%s at %s: %v\n%s", rule, sev, got, out)
				}
			}
		}
		// Coordinated repairs can pass through an inconsistent graph under strict policy.
		writeRepoFile(t, repo, ".keel/policy.yaml", "check:\n  system_cycle: error\n  system_scope_overlap: error\n")
		assertNoError(t, os.Remove(filepath.Join(repo, ".keel/system/SYS-20260101-dead.yaml")))
		mustCLI(t, repo, "update", "a", "--depends-on", "b|x")
		res = execCLI(t, repo, "check")
		assertExitCode(t, res, 1)
		assertContains(t, res.Stderr, "system_cycle", "system_scope_overlap")
		mustCLI(t, repo, "update", "b", "--scope", "b/**", "--depends-on", "")
		assertContains(t, mustCLI(t, repo, "check"), "0 errors, 0 warnings")
	})

	t.Run("membership and deprecation", func(t *testing.T) {
		repo := initSystemRepo(t, "a/f.go")
		writeRepoFile(t, repo, "old/f.go", "x")
		addSystem(t, repo, "old", "old")
		mustCLI(t, repo, "new", "issue", "Old task", "--system", "old")
		out := mustCLI(t, repo, "new", "adr", "Old choice", "--decision", "d", "--system", "old")
		adrID := regexp.MustCompile(`ADR-\d{8}-[0-9a-f]{4}`).FindString(out)
		mustCLI(t, repo, "update", "old", "--status", "deprecated")
		res := execCLI(t, repo, "check")
		assertExitCode(t, res, 0)
		assertContains(t, res.Stderr, "deprecated_system_ref", "ISS-", adrID)
	})

	t.Run("lints scan system prose", func(t *testing.T) {
		repo := initSystemRepo(t, "a.md")
		mustCLI(t, repo, "new", "term", "Widget", "--definition", "A thing", "--avoid", "gizmo")
		mustCLI(t, repo, "new", "term", "Spindle", "--definition", "An unreferenced concept")
		mustCLI(t, repo, "new", "system", "A", "--slug", "a", "--summary", "Owns the **Widget** and **Unknown** gizmo", "--scope", "a.md")
		out := mustCLI(t, repo, "context", "--system", "a")
		assertContains(t, out, "## Terms", "**Widget**: A thing")
		if strings.Contains(out, "Spindle") {
			t.Fatalf("unreferenced Term leaked into context:\n%s", out)
		}
		writeRepoFile(t, repo, ".keel/policy.yaml", "check:\n  glossary_avoid: warn\n  undefined_bold_term: error\n")
		res := execCLI(t, repo, "check")
		assertExitCode(t, res, 1)
		for _, want := range []string{`\[warn\][^\n]*\(glossary_avoid\)[^\n]*gizmo`, `\[error\][^\n]*\(undefined_bold_term\)[^\n]*Unknown`} {
			if !regexp.MustCompile(want).MatchString(res.Stderr) {
				t.Fatalf("missing diagnostic matching %q:\n%s", want, res.Stderr)
			}
		}
	})
}

func TestSystemContext(t *testing.T) {
	repo := initSystemRepo(t, "store/a.go", "index/b.go", "web/c.go")
	addSystem(t, repo, "web", "web", "--depends-on", "index|Queries search")
	addSystem(t, repo, "index", "index/**", "--depends-on", "store|Reads YAML")
	addSystem(t, repo, "store", "store/**")

	t.Run("map is sorted and budgeted", func(t *testing.T) {
		out := mustCLI(t, repo, "context", "--map")
		assertContains(t, out, "index/**", "-> store: Reads YAML", "-> index: Queries search", "Owns web")
		if strings.Index(out, "index:") > strings.Index(out, "store:") {
			t.Fatalf("not sorted by slug:\n%s", out)
		}
		if again := mustCLI(t, repo, "context", "--map"); again != out {
			t.Fatal("map not deterministic")
		}
		tight := mustCLI(t, repo, "context", "--map", "--budget", "10")
		assertContains(t, tight, "omitted", "--budget")
		if len(tight) > 40 {
			t.Fatalf("map exceeded the 10-token budget: %q", tight)
		}
	})

	t.Run("for path without requirements", func(t *testing.T) {
		out := mustCLI(t, repo, "context", "--for", "index/b.go")
		assertContains(t, out, "## Systems", "index:", "-> store: Reads YAML", "<- web: Queries search")
	})

	mustCLI(t, repo, "new", "req", "Index flow", "--system", "index", "--summary", "behaves")
	mustCLI(t, repo, "new", "req", "Shared rule", "--system", "store", "--system", "index", "--summary", "shared")
	mustCLI(t, repo, "new", "req", "Web only", "--system", "web", "--summary", "web")

	t.Run("for path pulls rules of its owner", func(t *testing.T) {
		assertContains(t, mustCLI(t, repo, "context", "--for", "index/b.go"), "Index flow", "Shared rule")
	})

	t.Run("system pulls shared rules, not rules of dependents", func(t *testing.T) {
		out := mustCLI(t, repo, "context", "--system", "index")
		assertContains(t, out, "Index flow", "Shared rule", "## Systems")
		if strings.Contains(out, "Web only") {
			t.Fatalf("unrelated rule leaked:\n%s", out)
		}
	})

	t.Run("issue", func(t *testing.T) {
		out := mustCLI(t, repo, "new", "issue", "Tweak", "--system", "store")
		id := regexp.MustCompile(`ISS-\d{8}-[0-9a-f]{4}`).FindString(out)
		assertContains(t, mustCLI(t, repo, "context", "--issue", id), "## Systems", "<- index: Reads YAML", "Shared rule")
	})

	t.Run("affected", func(t *testing.T) {
		git := func(args ...string) {
			cmd := exec.Command("git", append([]string{"-c", "user.email=a@b", "-c", "user.name=n"}, args...)...)
			cmd.Dir = repo
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		git("add", "-A")
		git("commit", "-qm", "init")
		writeRepoFile(t, repo, "store/a.go", "changed\n")
		out := mustCLI(t, repo, "affected", "--tsv")
		assertContains(t, out, "\tsystem\t\tactive\tdirect\tstore\t", "\tsystem\t\tactive\tused_by=store\tindex\t")
		if strings.Contains(out, "\tweb\t") || strings.Contains(out, "Index flow") {
			t.Fatalf("transitive dependent or downstream-only rule leaked:\n%s", out)
		}
		assertContains(t, mustCLI(t, repo, "affected"), "downstream of store", "Shared rule")
	})
}

// declareSystems adds one anchored System per slug.
func declareSystems(t *testing.T, repo string, slugs ...string) {
	t.Helper()
	for _, slug := range slugs {
		writeRepoFile(t, repo, "sys/"+slug+".txt", slug+"\n")
		addSystem(t, repo, slug, "sys/"+slug+".txt")
	}
}

func TestSystemEdgeCases(t *testing.T) {
	repo := initSystemRepo(t, "a.md")
	assertNoError(t, os.MkdirAll(filepath.Join(repo, "vendor/mod"), 0o755))
	writeRepoFile(t, repo, ".gitmodules", "[submodule \"m\"]\n\tpath = vendor/mod\n\turl = x\n")

	t.Run("glob over uninitialized submodule anchors", func(t *testing.T) {
		addSystem(t, repo, "sub", "vendor/mod/**")
		assertContains(t, mustCLI(t, repo, "check"), "0 errors, 0 warnings")
	})

	t.Run("dot scopes the whole repository", func(t *testing.T) {
		other := initSystemRepo(t, "plan.md")
		addSystem(t, other, "all", ".")
		assertContains(t, mustCLI(t, other, "check"), "0 errors, 0 warnings")
		assertContains(t, mustCLI(t, other, "context", "--for", "plan.md"), "- all:")
	})

	t.Run("re-apply keeps deprecated status", func(t *testing.T) {
		yml := "type: system\nslug: old\ntitle: Old\nsummary: s\nscope: [a.md]\n"
		res := execCLIWithInput(t, repo, strings.NewReader(yml+"status: deprecated\n"), "apply", "-f", "-")
		assertExitCode(t, res, 0)
		id := sysIDPattern.FindString(res.Stdout)
		assertExitCode(t, execCLIWithInput(t, repo, strings.NewReader("id: "+id+"\n"+yml), "apply", "-f", "-"), 0)
		assertContains(t, mustCLI(t, repo, "show", id), "deprecated")
	})

	t.Run("update rejects flags a System does not have", func(t *testing.T) {
		res := execCLI(t, repo, "update", "sub", "--triage", "ready-for-agent")
		assertExitCode(t, res, 2)
		assertContains(t, res.Stderr, "--triage")
	})

	t.Run("check reports a hand-written self-loop", func(t *testing.T) {
		writeRepoFile(t, repo, ".keel/system/SYS-20260101-beef.yaml",
			"id: SYS-20260101-beef\ntype: system\nslug: loop\ntitle: L\nstatus: active\nsummary: s\nscope: [a.md]\ndepends_on: [{system: loop, contract: c}]\ncreated_at: 2026-01-01T00:00:00Z\nupdated_at: 2026-01-01T00:00:00Z\n")
		res := execCLI(t, repo, "check")
		assertExitCode(t, res, 1)
		assertContains(t, res.Stderr, "cannot depend on itself")
	})

	t.Run("edit by id", func(t *testing.T) {
		id := sysIDPattern.FindString(mustCLI(t, repo, "show", "sub"))
		res := execCLIWithEnv(t, repo, []string{"EDITOR=true", "PATH=" + os.Getenv("PATH")}, "edit", id)
		assertExitCode(t, res, 0)
		assertContains(t, res.Stdout, "No changes")
	})
}
