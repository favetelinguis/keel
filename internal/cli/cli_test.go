package cli_test

import (
	"bytes"
	"context"
	"os/exec"
	"testing"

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
	return execCLIWithEnv(t, workDir, nil, args...)
}

func execCLIWithEnv(t *testing.T, workDir string, env []string, args ...string) cliResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	opts := cli.Options{
		Stdin:   bytes.NewReader(nil),
		Stdout:  &stdout,
		Stderr:  &stderr,
		WorkDir: workDir,
		Env:     env,
	}
	cmd := cli.NewRootCommand(opts)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())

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
