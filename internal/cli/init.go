package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel"
	"github.com/favetelinguis/keel/internal/store"
)

func newInitCommand(opts Options) *cobra.Command {
	var force bool
	var withInstall bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a .keel/ store in the current repository",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := store.Init(opts.WorkDir, force); err != nil {
				_, _ = fmt.Fprintf(opts.Stderr, "error: %v\n", err)
				return &ExitError{Code: 1, Err: err}
			}

			_, _ = fmt.Fprintf(opts.Stdout, "Initialized .keel/ store.\n\nCopy into AGENTS.md:\n\n%s\nNEXT: run `keel check` or add your first term, ADR, requirement, or issue.\n", keel.AgentsSteeringTemplate)
			if withInstall {
				return runInstall(opts, false, force, false)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "re-initialize .keel/ overwriting existing config and policy")
	cmd.Flags().BoolVar(&withInstall, "install", false, "also install embedded agent skills and AGENTS.md steering block")
	return cmd
}
