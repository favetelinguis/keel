package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/cli"
)

func TestNewReqTemplate(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	res := execCLI(t, repo, "new", "req", "--template")
	assertExitCode(t, res, 0)
	if res.Stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", res.Stderr)
	}

	var doc map[string]any
	if err := yaml.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("template output is not valid YAML: %v\n%s", err, res.Stdout)
	}
	if doc["type"] != "req" {
		t.Fatalf("expected type=req, got %v", doc["type"])
	}
	if doc["status"] != "active" {
		t.Fatalf("expected status=active, got %v", doc["status"])
	}
	if doc["level"] != "system" {
		t.Fatalf("expected level=system, got %v", doc["level"])
	}
	if doc["verification"] != "automated" {
		t.Fatalf("expected verification=automated, got %v", doc["verification"])
	}

	reqDir := filepath.Join(repo, ".keel", "req")
	if _, err := os.Stat(reqDir); err == nil {
		entries, _ := os.ReadDir(reqDir)
		if len(entries) > 0 {
			t.Fatalf("expected no files in .keel/req/, found %d", len(entries))
		}
	}
}

func TestNewReqCreateAndApply(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	cfgPath := filepath.Join(repo, ".keel", "config.yaml")
	assertNoError(t, os.WriteFile(cfgPath, []byte("default_branch: main\nsystems:\n  - core\n  - cli\n"), 0o644))

	t.Run("new req creates canonical YAML with creation-time ID", func(t *testing.T) {
		res := execCLICustom(t, cli.Options{
			WorkDir: repo,
			Clock:   func() time.Time { return time.Date(2026, 4, 5, 14, 30, 0, 0, time.UTC) },
			Rand:    bytes.NewReader([]byte{0x12, 0x34}),
		}, "new", "req", "Incremental SQLite Index Sync",
			"--system", "core",
			"--level", "system",
			"--verification", "automated",
			"--derived-from", "ADR-20260405-abcd",
			"--summary", "Index rebuilds incrementally from YAML file mtimes and SHA-256 hashes.",
			"--flow", "Scan .keel/<type>/*.yaml files",
			"--flow", "Upsert changed entities into SQLite in a single transaction",
			"--must", "Never require a manual sync command",
			"--dont", "Do not store source-of-truth state only in SQLite",
			"--scope", "internal/index/**/*.go",
			"--implemented-by", "internal/index/index.go#Sync|Incremental sync loop",
			"--verified-by", "internal/cli/term_test.go|End-to-end index rebuild test",
			"--source", "https://sqlite.org/fts5.html|FTS5 documentation",
		)
		assertExitCode(t, res, 0)
		if res.Stderr != "" {
			t.Fatalf("expected empty stderr, got: %s", res.Stderr)
		}
		if !strings.Contains(res.Stdout, "REQ-20260405-1234") {
			t.Fatalf("expected ID REQ-20260405-1234 in stdout:\n%s", res.Stdout)
		}

		yamlPath := filepath.Join(repo, ".keel", "req", "REQ-20260405-1234.yaml")
		data, err := os.ReadFile(yamlPath)
		assertNoError(t, err)

		var doc map[string]any
		assertNoError(t, yaml.Unmarshal(data, &doc))
		if doc["title"] != "Incremental SQLite Index Sync" {
			t.Fatalf("unexpected title: %v", doc["title"])
		}
		if doc["level"] != "system" || doc["verification"] != "automated" || doc["status"] != "active" {
			t.Fatalf("unexpected metadata: level=%v verification=%v status=%v", doc["level"], doc["verification"], doc["status"])
		}
	})

	t.Run("apply -f - creates invariant requirement and updates existing requirement", func(t *testing.T) {
		input := `type: req
title: External Black-Box Tests Only
system: cli
status: active
level: invariant
verification: review
summary: Tests must use package <pkg>_test and pure Go stdlib testing.
must:
  - Use table-driven t.Run subtests with t.Helper() utilities
dont:
  - Do not import assertion frameworks
scope:
  - "internal/**/*_test.go"
`
		res := execCLIWithInput(t, repo, strings.NewReader(input), "apply", "-f", "-")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "Created req REQ-") {
			t.Fatalf("expected Created req in stdout:\n%s", res.Stdout)
		}

		// Update existing REQ-20260405-1234 via apply -f -
		updateInput := `id: REQ-20260405-1234
type: req
title: Incremental SQLite Index Sync (Updated)
system: core
status: deprecated
level: system
verification: automated
derived_from:
  - ADR-20260405-abcd
summary: Updated summary for incremental index sync.
scope:
  - "internal/index/**/*.go"
`
		res = execCLIWithInput(t, repo, strings.NewReader(updateInput), "apply", "-f", "-")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "Updated req REQ-20260405-1234") {
			t.Fatalf("expected Updated req in stdout:\n%s", res.Stdout)
		}
	})

	t.Run("validation rejects cap violations and invalid enums", func(t *testing.T) {
		tooLongSummary := strings.Repeat("a", 401)
		res := execCLI(t, repo, "new", "req", "Bad Summary", "--summary", tooLongSummary)
		assertExitCode(t, res, 1)
		if !strings.Contains(res.Stderr, "400") {
			t.Fatalf("expected 400 char cap error, got: %s", res.Stderr)
		}

		res = execCLI(t, repo, "new", "req", "Bad Level", "--summary", "ok", "--level", "bogus")
		assertExitCode(t, res, 1)

		res = execCLI(t, repo, "new", "req", "Bad Verification", "--summary", "ok", "--verification", "manual")
		assertExitCode(t, res, 1)

		res = execCLI(t, repo, "new", "req", "Bad Derived", "--summary", "ok", "--derived-from", "ISSUE-20260405-1234")
		assertExitCode(t, res, 1)
	})
}

func TestReqShowListAndSearch(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	cfgPath := filepath.Join(repo, ".keel", "config.yaml")
	assertNoError(t, os.WriteFile(cfgPath, []byte("default_branch: main\nsystems:\n  - core\n  - cli\n"), 0o644))

	// Create a system-level active req
	sysRes := execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 14, 0, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0xaa, 0x01}),
	}, "new", "req", "Index Rebuild Flow",
		"--system", "core",
		"--level", "system",
		"--verification", "automated",
		"--derived-from", "ADR-20260405-abcd",
		"--summary", "Rebuilds SQLite FTS5 index from canonical YAML files.",
		"--flow", "Scan YAML files",
		"--flow", "Upsert changed rows",
		"--must", "Recover automatically if index.db is deleted",
		"--dont", "Never require manual sync",
		"--implemented-by", "internal/index/index.go#Open|Opens and syncs DB",
		"--verified-by", "internal/cli/term_test.go|Tests index recovery",
	)
	assertExitCode(t, sysRes, 0)

	// Create an invariant-level review req (deprecated)
	invRes := execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 14, 5, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0xbb, 0x02}),
	}, "new", "req", "Pure Stdlib Testing",
		"--system", "cli",
		"--status", "deprecated",
		"--level", "invariant",
		"--verification", "review",
		"--summary", "Use pure Go stdlib testing without assertion frameworks.",
		"--must", "Write external black-box tests",
		"--dont", "Do not import testify",
		"--scope", "internal/**/*_test.go",
	)
	assertExitCode(t, invRes, 0)

	t.Run("show renders system flow, parent ADR, and code anchors", func(t *testing.T) {
		res := execCLI(t, repo, "show", "REQ-20260405-aa01")
		assertExitCode(t, res, 0)
		for _, want := range []string{
			"REQ-20260405-aa01",
			"Index Rebuild Flow",
			"system",
			"automated",
			"ADR-20260405-abcd",
			"Scan YAML files",
			"Upsert changed rows",
			"Recover automatically if index.db is deleted",
			"Never require manual sync",
			"internal/index/index.go#Open",
			"internal/cli/term_test.go",
		} {
			if !strings.Contains(res.Stdout, want) {
				t.Fatalf("expected %q in show output:\n%s", want, res.Stdout)
			}
		}
	})

	t.Run("show renders invariant rules and scope", func(t *testing.T) {
		res := execCLI(t, repo, "show", "REQ-20260405-bb02")
		assertExitCode(t, res, 0)
		for _, want := range []string{
			"REQ-20260405-bb02",
			"Pure Stdlib Testing",
			"invariant",
			"review",
			"deprecated",
			"Write external black-box tests",
			"Do not import testify",
			"internal/**/*_test.go",
		} {
			if !strings.Contains(res.Stdout, want) {
				t.Fatalf("expected %q in show output:\n%s", want, res.Stdout)
			}
		}
	})

	t.Run("list filters requirements by --type, --system, and --status", func(t *testing.T) {
		res := execCLI(t, repo, "list", "--type", "req", "--system", "core", "--status", "active", "--tsv")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "REQ-20260405-aa01") {
			t.Fatalf("expected aa01 in list:\n%s", res.Stdout)
		}
		if strings.Contains(res.Stdout, "REQ-20260405-bb02") {
			t.Fatalf("did not expect bb02 in core/active list:\n%s", res.Stdout)
		}

		res = execCLI(t, repo, "list", "--type", "req", "--status", "deprecated", "--tsv")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "REQ-20260405-bb02") || strings.Contains(res.Stdout, "REQ-20260405-aa01") {
			t.Fatalf("unexpected deprecated list:\n%s", res.Stdout)
		}
	})

	t.Run("search indexes requirement flows and rules and filters by --system and --status", func(t *testing.T) {
		res := execCLI(t, repo, "search", "testify", "--type", "req", "--system", "cli")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "REQ-20260405-bb02") {
			t.Fatalf("expected bb02 in search results:\n%s", res.Stdout)
		}

		res = execCLI(t, repo, "search", "FTS5", "--type", "req", "--status", "active")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "REQ-20260405-aa01") {
			t.Fatalf("expected aa01 in search results:\n%s", res.Stdout)
		}
	})
}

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

func TestAffected(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	// Create initial source files and commit them as base
	assertNoError(t, os.MkdirAll(filepath.Join(repo, "internal", "index"), 0o755))
	assertNoError(t, os.MkdirAll(filepath.Join(repo, "internal", "cli"), 0o755))
	assertNoError(t, os.WriteFile(filepath.Join(repo, "internal", "index", "index.go"), []byte("package index\n"), 0o644))
	assertNoError(t, os.WriteFile(filepath.Join(repo, "internal", "cli", "cli_test.go"), []byte("package cli_test\n"), 0o644))
	assertNoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("# readme\n"), 0o644))

	// Create 3 requirements:
	// 1. Active req matching internal/index/index.go via implemented_by
	res := execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 15, 0, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0x11, 0x01}),
	}, "new", "req", "Index Sync",
		"--summary", "Index sync requirement",
		"--implemented-by", "internal/index/index.go|Sync loop",
	)
	assertExitCode(t, res, 0)

	// 2. Active req matching internal/**/*_test.go via scope glob
	res = execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 15, 1, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0x22, 0x02}),
	}, "new", "req", "Stdlib Tests",
		"--level", "invariant",
		"--verification", "review",
		"--summary", "Use stdlib testing",
		"--scope", "internal/**/*_test.go",
	)
	assertExitCode(t, res, 0)

	// 3. Deprecated req matching internal/index/index.go (must be excluded)
	res = execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 15, 2, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0x33, 0x03}),
	}, "new", "req", "Deprecated Index Rule",
		"--status", "deprecated",
		"--summary", "Old rule",
		"--implemented-by", "internal/index/index.go|Old",
	)
	assertExitCode(t, res, 0)

	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial commit")
	baseSHA := runGit(t, repo, "rev-parse", "HEAD")

	t.Run("no changes exits 0 with empty output", func(t *testing.T) {
		res := execCLI(t, repo, "affected", "--json")
		assertExitCode(t, res, 0)
		var items []map[string]any
		assertNoError(t, json.Unmarshal([]byte(res.Stdout), &items))
		if len(items) != 0 {
			t.Fatalf("expected 0 affected reqs, got %d: %s", len(items), res.Stdout)
		}
	})

	t.Run("staged and unstaged changes match implemented_by and scope glob, excluding deprecated", func(t *testing.T) {
		// Unstaged change to internal/index/index.go
		assertNoError(t, os.WriteFile(filepath.Join(repo, "internal", "index", "index.go"), []byte("package index\n// changed\n"), 0o644))
		// Staged change to internal/cli/cli_test.go
		assertNoError(t, os.WriteFile(filepath.Join(repo, "internal", "cli", "cli_test.go"), []byte("package cli_test\n// staged\n"), 0o644))
		runGit(t, repo, "add", "internal/cli/cli_test.go")

		tsvRes := execCLI(t, repo, "affected", "--tsv")
		assertExitCode(t, tsvRes, 0)
		if !strings.Contains(tsvRes.Stdout, "REQ-20260405-1101") {
			t.Fatalf("expected 1101 in tsv:\n%s", tsvRes.Stdout)
		}
		if !strings.Contains(tsvRes.Stdout, "REQ-20260405-2202") {
			t.Fatalf("expected 2202 in tsv:\n%s", tsvRes.Stdout)
		}
		if strings.Contains(tsvRes.Stdout, "REQ-20260405-3303") {
			t.Fatalf("did not expect deprecated 3303 in tsv:\n%s", tsvRes.Stdout)
		}

		jsonRes := execCLI(t, repo, "affected", "--json")
		assertExitCode(t, jsonRes, 0)
		var items []struct {
			ID           string   `json:"id"`
			MatchedFiles []string `json:"matched_files"`
		}
		assertNoError(t, json.Unmarshal([]byte(jsonRes.Stdout), &items))
		if len(items) != 2 {
			t.Fatalf("expected 2 affected reqs, got %d:\n%s", len(items), jsonRes.Stdout)
		}
	})

	t.Run("--base diffs against committed ref", func(t *testing.T) {
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "second commit")

		// Working tree is now clean, so without --base there are 0 affected
		cleanRes := execCLI(t, repo, "affected", "--tsv")
		assertExitCode(t, cleanRes, 0)
		if strings.TrimSpace(cleanRes.Stdout) != "" {
			t.Fatalf("expected empty tsv on clean tree, got:\n%s", cleanRes.Stdout)
		}

		// With --base <baseSHA>, both reqs are affected
		baseRes := execCLI(t, repo, "affected", "--base", baseSHA)
		assertExitCode(t, baseRes, 0)
		if !strings.Contains(baseRes.Stdout, "REQ-20260405-1101") || !strings.Contains(baseRes.Stdout, "REQ-20260405-2202") {
			t.Fatalf("expected both active reqs with --base:\n%s", baseRes.Stdout)
		}
	})
}
