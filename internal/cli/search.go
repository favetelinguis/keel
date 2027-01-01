package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/store"
)

func newSearchCommand(opts Options) *cobra.Command {
	var (
		entityType string
		system     string
		status     string
		triage     string
		label      string
		limit      int
		tsv        bool
		jsonOut    bool
	)

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search records via FTS5 (including term.avoid[] synonyms)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			idx, err := index.Open(st)
			if err != nil {
				return failErr(opts, 1, err)
			}
			defer func() { _ = idx.Close() }()

			effectiveLimit := limit
			if tsv && !cmd.Flags().Changed("limit") {
				effectiveLimit = 0
			}

			results, total, err := idx.Search(args[0], index.ListFilter{
				Type:   entityType,
				System: system,
				Status: status,
				Triage: triage,
				Label:  label,
				Limit:  effectiveLimit,
			})
			if err != nil {
				return failErr(opts, 1, err)
			}

			if jsonOut {
				if results == nil {
					results = []index.SearchResult{}
				}
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(results)
			}

			if tsv {
				for _, r := range results {
					meta := r.Meta
					if r.MatchedAvoid != "" {
						if meta != "" {
							meta += ", "
						}
						meta += "avoid=" + r.MatchedAvoid
					}
					_, _ = fmt.Fprintf(opts.Stdout, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
						r.ID, r.Type, r.Kind, r.Status, meta, r.SystemColumn(), r.Title)
				}
				return nil
			}

			if len(results) == 0 {
				_, _ = fmt.Fprintf(opts.Stdout, "No matches for %q.\nNEXT: run `keel list` to browse all records.\n", args[0])
				return nil
			}

			for _, r := range results {
				if r.MatchedAvoid != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "%-19s %-6s %s (avoid %q -> use %q)\n",
						r.ID, r.Type, r.Title, r.MatchedAvoid, r.Title)
				} else {
					_, _ = fmt.Fprintf(opts.Stdout, "%-19s %-6s %s\n", r.ID, r.Type, titleWithSystems(r.Title, r.Systems))
				}
			}
			if total > len(results) {
				_, _ = fmt.Fprintf(opts.Stdout, "(showing %d of %d; pass --limit %d to see all)\n", len(results), total, total)
			}
			_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel show <id>` to inspect a matching record.\n")
			return nil
		},
	}

	cmd.Flags().StringVar(&entityType, "type", "", "filter by entity type (term, issue, adr, req, system)")
	cmd.Flags().StringVar(&system, "system", "", "filter by System slug")
	cmd.Flags().StringVar(&status, "status", "", "filter by status (open, in_progress, closed)")
	cmd.Flags().StringVar(&triage, "triage", "", "filter by triage state")
	cmd.Flags().StringVar(&label, "label", "", "filter by label")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of results to return (0 for unlimited; --tsv defaults to unlimited)")
	cmd.Flags().BoolVar(&tsv, "tsv", false, "output fzf-ready TSV (id\\ttype\\tkind\\tstatus\\tmeta\\tsystem\\ttitle)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}
