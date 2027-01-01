package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestTUIAffectedShowsKnowledgeTypeAndAssociations(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("keel-tui requires a POSIX shell")
	}
	repo := initSystemRepo(t)
	for _, slug := range []string{"alpha", "beta"} {
		mustCLI(t, repo, "new", "system", slug, "--summary", "Owns "+slug+".")
	}
	req := extractID(t, mustCLI(t, repo, "new", "req", "Moved rule",
		"--system", "alpha", "--summary", "Keep jobs available."), "REQ-")
	term := extractID(t, mustCLI(t, repo, "new", "term", "Receipt", "--definition", "Confirms a completed job."), "TERM-")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "baseline")
	mustCLI(t, repo, "update", req, "--system", "beta")
	assertNoError(t, os.Remove(filepath.Join(repo, ".keel", "term", term+".yaml")))

	script, err := filepath.Abs("../../scripts/keel-tui")
	assertNoError(t, err)
	bin := buildKeelCLI(t)
	cmd := exec.CommandContext(t.Context(), "sh", script, "--_list", "affected")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	assertNoError(t, err)

	ansi := regexp.MustCompile("\x1b\\[[0-9;]*m")
	visible := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 9 {
			t.Fatalf("expected a TUI row, got %q", line)
		}
		visible[fields[0]] = ansi.ReplaceAllString(fields[7], "")
	}
	if len(visible) != 2 || visible[req] != "[req · knowledge:modified] Moved rule (alpha->beta)" ||
		visible[term] != "[term · knowledge:deleted] Receipt" {
		t.Fatalf("unexpected visible affected rows: %#v", visible)
	}
}
