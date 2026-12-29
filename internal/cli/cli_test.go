package cli_test

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/favetelinguis/keel/internal/cli"
)

type cliResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Err      error
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-q", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init failed: %v\n%s", err, out)
	}
	return dir
}

func execCLI(t *testing.T, workDir string, args ...string) cliResult {
	t.Helper()
	return execCLIWithInput(t, workDir, nil, args...)
}

func execCLIWithInput(t *testing.T, workDir string, stdin io.Reader, args ...string) cliResult {
	t.Helper()
	return execCLICustom(t, cli.Options{
		Stdin:   stdin,
		WorkDir: workDir,
	}, args...)
}

func execCLIWithEnv(t *testing.T, workDir string, env []string, args ...string) cliResult {
	t.Helper()
	return execCLICustom(t, cli.Options{
		WorkDir: workDir,
		Env:     env,
	}, args...)
}

func execCLICustom(t *testing.T, opts cli.Options, args ...string) cliResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if opts.Stdin == nil {
		opts.Stdin = bytes.NewReader(nil)
	}
	opts.Stdout = &stdout
	opts.Stderr = &stderr
	if opts.Clock == nil {
		opts.Clock = func() time.Time {
			return time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC)
		}
	}
	err := cli.Execute(context.Background(), opts, args)

	exitCode := 0
	if err != nil {
		exitCode = cli.ExitCode(err)
	}
	return cliResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
		Err:      err,
	}
}

func assertExitCode(t *testing.T, res cliResult, want int) {
	t.Helper()
	if res.ExitCode != want {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s\nerr: %v",
			res.ExitCode, want, res.Stdout, res.Stderr, res.Err)
	}
}

func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVersionFlag(t *testing.T) {
	origVersion, origCommit, origDate := cli.Version, cli.Commit, cli.Date
	t.Cleanup(func() {
		cli.Version, cli.Commit, cli.Date = origVersion, origCommit, origDate
	})

	cli.Version = "0.1.0"
	cli.Commit = "abc1234"
	cli.Date = "2026-12-29T00:00:00Z"

	res := execCLI(t, t.TempDir(), "--version")
	assertExitCode(t, res, 0)

	want := "keel version 0.1.0 (commit abc1234, built 2026-12-29T00:00:00Z)"
	if got := strings.TrimSpace(res.Stdout); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestUnknownFlagPrintsStderrDiagnostic(t *testing.T) {
	res := execCLI(t, t.TempDir(), "new", "adr", "--json")
	assertExitCode(t, res, 1)
	if !strings.Contains(res.Stderr, "unknown flag: --json") {
		t.Fatalf("expected stderr to report unknown flag, got %q", res.Stderr)
	}
}
