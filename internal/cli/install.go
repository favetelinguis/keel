package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/install"
)

func newInstallCommand(opts Options) *cobra.Command {
	var global bool
	var force bool
	var noAgentsMD bool

	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install embedded agent skills and AGENTS.md steering block",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInstall(opts, global, force, noAgentsMD)
		},
	}

	cmd.Flags().BoolVar(&global, "global", false, "install skills into ~/.agents/skills/ instead of .agents/skills/")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite locally modified skill files")
	cmd.Flags().BoolVar(&noAgentsMD, "no-agents-md", false, "skip creating or updating AGENTS.md")
	return cmd
}

func runInstall(opts Options, global, force, noAgentsMD bool) error {
	res, err := install.Run(install.Options{
		WorkDir:    opts.WorkDir,
		Global:     global,
		HomeDir:    envValue(opts.Env, "HOME"),
		Force:      force,
		NoAgentsMD: noAgentsMD,
	})
	if err != nil {
		_, _ = fmt.Fprintf(opts.Stderr, "error: %v\n", err)
		return &ExitError{Code: 1, Err: err}
	}

	for _, rel := range res.Skipped {
		_, _ = fmt.Fprintf(opts.Stderr, "warning: skipped locally modified %s (pass --force to overwrite)\n", rel)
	}

	_, _ = fmt.Fprintf(opts.Stdout, "Installed skills into %s (written: %d, skipped: %d, AGENTS.md: %s).\n",
		res.SkillsDir, res.Installed, len(res.Skipped), res.AgentsMDAction)
	return nil
}

func envValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return ""
}
