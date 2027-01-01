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
		Short: "Report knowledge changes and implementation impact from a Git diff (advisory)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}

			changed, knowledge, err := check.GitImpact(st.RootDir(), baseRef)
			if err != nil {
				return failErr(opts, 1, err)
			}

			systems, err := check.FindAffectedSystems(st, changed)
			if err != nil {
				return failErr(opts, 1, err)
			}
			reqs, err := check.FindAffectedRequirements(st, systems)
			if err != nil {
				return failErr(opts, 1, err)
			}
			affected := check.IncludeKnowledge(append(systems, reqs...), knowledge)

			if jsonOut {
				if affected == nil {
					affected = []check.AffectedRecord{}
				}
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(affected)
			}

			if tsv {
				for _, r := range affected {
					membership := r.System
					if len(r.Systems) > 0 {
						membership = strings.Join(r.Systems, ",")
					}
					meta := r.Meta
					if r.Change != "" {
						if before, after := strings.Join(r.BeforeSystems, ","), strings.Join(r.AfterSystems, ","); r.Change == "modified" && before != after {
							membership = before + "->" + after
						}
						switch {
						case meta != "":
							meta += ";"
						case len(r.MatchedFiles) > 0:
							meta = "implementation;"
						}
						meta += "knowledge:" + r.Change
					}
					_, _ = fmt.Fprintf(opts.Stdout, "%s\t%s\t\t%s\t%s\t%s\t%s\n",
						r.ID, r.Type, r.Status, meta, membership, r.Title)
				}
				return nil
			}

			if len(affected) == 0 {
				_, _ = fmt.Fprint(opts.Stdout, "No knowledge changes or implementation impact.\n")
				return nil
			}

			for _, r := range affected {
				var details []string
				if len(r.MatchedFiles) > 0 {
					details = append(details, strings.Join(r.MatchedFiles, ", "))
				}
				if len(r.DownstreamOf) > 0 {
					details = append(details, "downstream of "+strings.Join(r.DownstreamOf, ", "))
				}
				if r.Change != "" {
					c := check.KnowledgeChange{Change: r.Change, Systems: r.Systems, BeforeSystems: r.BeforeSystems, AfterSystems: r.AfterSystems}
					details = append(details, "knowledge: "+r.Change+c.AssociationSuffix())
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%-19s %-16s %s (%s)\n", r.ID, r.Meta, r.Title, strings.Join(details, "; "))
			}
			_, _ = fmt.Fprint(opts.Stdout, "NEXT: run `keel show <id>` for current records or use Git for deleted records.\n")
			return nil
		},
	}

	cmd.Flags().StringVar(&baseRef, "base", "", "git ref to diff against (defaults to staged + unstaged working tree changes)")
	cmd.Flags().BoolVar(&tsv, "tsv", false, "output fzf-ready TSV (id\\ttype\\tkind\\tstatus\\tmeta\\tsystems\\ttitle)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}
