package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/check"
	"github.com/favetelinguis/keel/internal/store"
)

func newAffectedCommand(opts Options) *cobra.Command {
	var (
		baseRef string
		tsv     bool
		jsonOut bool
	)

	cmd := &cobra.Command{
		Use:   "affected",
		Short: "List active Requirements affected by Git diff changes (advisory)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}

			changed, err := check.GitChangedFiles(st.RootDir(), baseRef)
			if err != nil {
				return failErr(opts, 1, err)
			}

			affected, err := check.FindAffectedRequirements(st, changed)
			if err != nil {
				return failErr(opts, 1, err)
			}

			if jsonOut {
				if affected == nil {
					affected = []check.AffectedRequirement{}
				}
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(affected)
			}

			if tsv {
				for _, r := range affected {
					_, _ = fmt.Fprintf(opts.Stdout, "%s\t%s\t\t%s\t%s\t%s\t%s\n",
						r.ID, r.Type, r.Status, r.Meta, r.System, r.Title)
				}
				return nil
			}

			if len(affected) == 0 {
				_, _ = fmt.Fprintf(opts.Stdout, "No active requirements affected.\nNEXT: run `keel list --type req` to browse all requirements.\n")
				return nil
			}

			for _, r := range affected {
				_, _ = fmt.Fprintf(opts.Stdout, "%-19s %-16s %s (%s)\n",
					r.ID, r.Meta, r.Title, strings.Join(r.MatchedFiles, ", "))
			}
			_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel show <id>` to inspect an affected requirement.\n")
			return nil
		},
	}

	cmd.Flags().StringVar(&baseRef, "base", "", "git ref to diff against (defaults to staged + unstaged working tree changes)")
	cmd.Flags().BoolVar(&tsv, "tsv", false, "output fzf-ready TSV (id\\ttype\\tkind\\tstatus\\tmeta\\tsystem\\ttitle)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}
