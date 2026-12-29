package cli

import (
	"errors"
	"io"
	"os"

	"github.com/spf13/cobra"
)

// Options configures I/O streams and execution context for the CLI.
type Options struct {
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	WorkDir string
	Env     []string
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

	root := &cobra.Command{
		Use:           "keel",
		Short:         "Git-native typed issue tracker and knowledge-base CLI",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetIn(opts.Stdin)
	root.SetOut(opts.Stdout)
	root.SetErr(opts.Stderr)

	root.AddCommand(newInitCommand(opts))
	root.AddCommand(newInstallCommand(opts))

	return root
}
