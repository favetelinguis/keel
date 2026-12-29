package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/store"
)

const agentsRouterSnippet = `## Knowledge & Issues (Keel)

Use ` + "`keel`" + ` for issues, domain terms, ADRs, and requirements (stored in ` + "`.keel/`" + `):
- ` + "`keel context --for <path>`" + ` — load relevant requirements, ADRs, and terms before editing
- ` + "`keel ready`" + ` / ` + "`keel triage`" + ` — view actionable work and triage queues
- ` + "`keel search <query>`" + ` — search issues, terms (including avoided synonyms), ADRs, and requirements
- ` + "`keel check`" + ` — verify store integrity, ADR seals, and requirement anchors
`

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

			_, _ = fmt.Fprintf(opts.Stdout, "Initialized .keel/ store.\n\nCopy into AGENTS.md:\n\n%s\nNEXT: run `keel check` or add your first term, ADR, requirement, or issue.\n", agentsRouterSnippet)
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
