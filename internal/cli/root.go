package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"time"

	"github.com/spf13/cobra"
)

// Build metadata overridden at link time via -ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func versionString() string {
	v := Version
	if v == "dev" {
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
	}
	if Commit == "none" && Date == "unknown" {
		return v
	}
	return fmt.Sprintf("%s (commit %s, built %s)", v, Commit, Date)
}

// Options configures I/O streams and execution context for the CLI.
type Options struct {
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	WorkDir string
	Env     []string
	Clock   func() time.Time
	Rand    io.Reader
}

// DefaultOptions returns standard OS-backed CLI options.
func DefaultOptions() Options {
	wd, _ := os.Getwd()
	return Options{
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		WorkDir: wd,
		Env:     os.Environ(),
		Clock:   time.Now,
		Rand:    rand.Reader,
	}
}

// ExitError wraps an error with a specific process exit code.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error {
	return e.Err
}

// ExitCode returns the exit code for err (0 for nil, explicit code for ExitError, 1 otherwise).
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	return 1
}

// NewRootCommand constructs the root keel Cobra command.
func NewRootCommand(opts Options) *cobra.Command {
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.WorkDir == "" {
		opts.WorkDir, _ = os.Getwd()
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.Rand == nil {
		opts.Rand = rand.Reader
	}

	root := &cobra.Command{
		Use:           "keel",
		Short:         "Git-native typed issue tracker and knowledge-base CLI",
		Version:       versionString(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetIn(opts.Stdin)
	root.SetOut(opts.Stdout)
	root.SetErr(opts.Stderr)

	root.AddCommand(
		newInitCommand(opts),
		newInstallCommand(opts),
		newNewCommand(opts),
		newEditCommand(opts),
		newApplyCommand(opts),
		newUpdateCommand(opts),
		newCloseCommand(opts),
		newListCommand(opts),
		newShowCommand(opts),
		newSearchCommand(opts),
		newReadyCommand(opts),
		newTriageCommand(opts),
		newPlanCommand(opts),
		newAffectedCommand(opts),
		newCheckCommand(opts),
		newContextCommand(opts),
	)

	return root
}

// Execute builds and runs the root keel command, writing non-ExitError failures
// (such as Cobra flag or argument parsing errors) to opts.Stderr so they are never swallowed.
func Execute(ctx context.Context, opts Options, args []string) error {
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	cmd := NewRootCommand(opts)
	if args != nil {
		cmd.SetArgs(args)
	}
	err := cmd.ExecuteContext(ctx)
	if err != nil {
		var exitErr *ExitError
		if !errors.As(err, &exitErr) {
			_, _ = fmt.Fprintf(opts.Stderr, "error: %v\n", err)
		}
	}
	return err
}
