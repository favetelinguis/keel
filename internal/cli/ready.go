package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/graph"
	"github.com/favetelinguis/keel/internal/store"
)

func loadIssueGraph(opts Options) (*store.Store, *graph.Graph, error) {
	st, err := store.Open(opts.WorkDir)
	if err != nil {
		return nil, nil, err
	}
	pol, err := st.LoadPolicy()
	if err != nil {
		return nil, nil, err
	}
	issues, err := st.LoadAllIssues()
	if err != nil {
		return nil, nil, err
	}
	g, err := graph.Build(issues, pol)
	if err != nil {
		return nil, nil, err
	}
	return st, g, nil
}

func newReadyCommand(opts Options) *cobra.Command {
	var (
		parent    string
		system    string
		label     string
		allTriage bool
		limit     int
		tsv       bool
		jsonOut   bool
	)

	cmd := &cobra.Command{
		Use:   "ready",
		Short: "Show the actionable Frontier of unblocked, unassigned issues",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, g, err := loadIssueGraph(opts)
			if err != nil {
				return failErr(opts, 1, err)
			}

			effectiveLimit := limit
			if tsv && !cmd.Flags().Changed("limit") {
				effectiveLimit = 0
			}

			items, total := g.Frontier(graph.FrontierFilter{
				Parent:    parent,
				System:    system,
				Label:     label,
				AllTriage: allTriage,
				Limit:     effectiveLimit,
			})

			if jsonOut {
				if items == nil {
					items = []graph.FrontierItem{}
				}
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(items)
			}

			if tsv {
				for _, it := range items {
					meta := it.Triage
					if meta == "" && len(it.Labels) > 0 {
						meta = it.Labels[0]
					}
					if it.TransitiveUnblocks > 0 {
						if meta != "" {
							meta = fmt.Sprintf("%s (unblocks %d)", meta, it.TransitiveUnblocks)
						} else {
							meta = fmt.Sprintf("unblocks %d", it.TransitiveUnblocks)
						}
					}
					_, _ = fmt.Fprintf(opts.Stdout, "%s\tissue\t%s\t%s\t%s\t%s\t%s\n",
						it.ID, it.Kind, it.Status, meta, strings.Join(it.Systems, ","), it.Title)
				}
				return nil
			}

			if len(items) == 0 {
				_, _ = fmt.Fprintf(opts.Stdout, "No ready issues on the Frontier.\nNEXT: run `keel triage` to review pending triage buckets.\n")
				return nil
			}

			for _, it := range items {
				sys := strings.Join(it.Systems, ",")
				if sys == "" {
					sys = "-"
				}
				meta := it.Triage
				if meta == "" {
					meta = "discovery"
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%-19s %-16s %-8s %s\n", it.ID, meta, sys, it.Title)
			}
			if total > len(items) {
				_, _ = fmt.Fprintf(opts.Stdout, "(showing %d of %d; pass --limit %d to see all)\n", len(items), total, total)
			}
			_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel update <id> --claim --actor <name>` to start an issue.\n")
			return nil
		},
	}

	cmd.Flags().StringVar(&parent, "parent", "", "filter by parent issue ID (includes descendants)")
	cmd.Flags().StringVar(&system, "system", "", "filter by declared system")
	cmd.Flags().StringVar(&label, "label", "", "filter by label")
	cmd.Flags().BoolVar(&allTriage, "all-triage", false, "include all open unblocked unassigned issues regardless of triage state")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of items to return (0 for unlimited; --tsv defaults to unlimited)")
	cmd.Flags().BoolVar(&tsv, "tsv", false, "output fzf-ready TSV (id\\ttype\\tkind\\tstatus\\tmeta\\tsystem\\ttitle)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}
