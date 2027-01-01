package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestInitCreatesStoreAndPrintsRouterSnippet(t *testing.T) {
	dir := initGitRepo(t)

	res := execCLI(t, dir, "init")
	assertExitCode(t, res, 0)

	if _, err := os.Stat(filepath.Join(dir, ".keel", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("obsolete config.yaml should not be created: %v", err)
	}

	// Verify .keel/policy.yaml exists and is valid YAML.
	polPath := filepath.Join(dir, ".keel", "policy.yaml")
	polBytes, err := os.ReadFile(polPath)
	assertNoError(t, err)
	var pol map[string]any
	assertNoError(t, yaml.Unmarshal(polBytes, &pol))
	if pol["check"] == nil {
		t.Fatalf("policy.yaml missing check section: %s", polBytes)
	}

	// Verify .keel/.gitignore ignores index.db*.
	giPath := filepath.Join(dir, ".keel", ".gitignore")
	giBytes, err := os.ReadFile(giPath)
	assertNoError(t, err)
	if !strings.Contains(string(giBytes), "index.db*") {
		t.Fatalf(".keel/.gitignore does not ignore index.db*: %q", string(giBytes))
	}

	// Verify AGENTS.md was NOT created.
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("expected AGENTS.md not to be created, stat err = %v", err)
	}

	// Verify stdout contains a concise AGENTS.md router snippet mentioning keel.
	if !strings.Contains(res.Stdout, "keel") {
		t.Fatalf("expected stdout to contain AGENTS.md router snippet mentioning keel, got:\n%s", res.Stdout)
	}
}

func TestInitDoesNotAlterExistingAgentsMD(t *testing.T) {
	dir := initGitRepo(t)
	agentsPath := filepath.Join(dir, "AGENTS.md")
	original := "# Existing Repo Instructions\n\nKeep this untouched.\n"
	assertNoError(t, os.WriteFile(agentsPath, []byte(original), 0o644))

	res := execCLI(t, dir, "init")
	assertExitCode(t, res, 0)

	got, err := os.ReadFile(agentsPath)
	assertNoError(t, err)
	if string(got) != original {
		t.Fatalf("AGENTS.md was modified:\ngot:\n%s\nwant:\n%s", string(got), original)
	}
}

func TestInitFailsSafelyWhenAlreadyInitialized(t *testing.T) {
	dir := initGitRepo(t)

	res := execCLI(t, dir, "init")
	assertExitCode(t, res, 0)

	// Customize policy.yaml to ensure it is not overwritten.
	polPath := filepath.Join(dir, ".keel", "policy.yaml")
	customPol := "non_triage_labels:\n  - custom:*\n"
	assertNoError(t, os.WriteFile(polPath, []byte(customPol), 0o644))

	// Second init without --force must fail safely.
	res2 := execCLI(t, dir, "init")
	assertExitCode(t, res2, 1)
	if !strings.Contains(res2.Stderr, ".keel") {
		t.Fatalf("expected stderr to mention .keel already exists, got:\n%s", res2.Stderr)
	}

	gotPol, err := os.ReadFile(polPath)
	assertNoError(t, err)
	if string(gotPol) != customPol {
		t.Fatalf("policy.yaml was overwritten:\ngot:\n%s\nwant:\n%s", string(gotPol), customPol)
	}
}

func TestInitForceReinitializesStore(t *testing.T) {
	dir := initGitRepo(t)

	res := execCLI(t, dir, "init")
	assertExitCode(t, res, 0)

	polPath := filepath.Join(dir, ".keel", "policy.yaml")
	assertNoError(t, os.WriteFile(polPath, []byte("check: {}\n"), 0o644))

	res2 := execCLI(t, dir, "init", "--force")
	assertExitCode(t, res2, 0)

	gotPol, err := os.ReadFile(polPath)
	assertNoError(t, err)
	if !strings.Contains(string(gotPol), "glossary_avoid: error") {
		t.Fatalf("expected --force to restore default policy, got:\n%s", string(gotPol))
	}
}
