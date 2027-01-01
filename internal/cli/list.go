package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/store"
)

func newListCommand(opts Options) *cobra.Command {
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
		Use:   "list",
		Short: "List records in the .keel/ store",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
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

			rows, total, err := idx.List(index.ListFilter{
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
				if rows == nil {
					rows = []index.EntityRow{}
				}
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(rows)
			}

			if tsv {
				for _, r := range rows {
					_, _ = fmt.Fprintf(opts.Stdout, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
						r.ID, r.Type, r.Kind, r.Status, r.Meta, r.SystemColumn(), r.Title)
				}
				return nil
			}

			if len(rows) == 0 {
				_, _ = fmt.Fprintf(opts.Stdout, "No records found.\nNEXT: run `keel new term <name> --definition \"...\"` to add a term.\n")
				return nil
			}

			for _, r := range rows {
				sys := r.SystemColumn()
				if sys == "" {
					sys = "-"
				}
				status := r.Status
				if len(r.SupersededBy) > 0 {
					status = status + " (superseded)"
				}
				if status != "" && r.Type != "term" {
					_, _ = fmt.Fprintf(opts.Stdout, "%-19s %-6s %-22s %-8s %s\n", r.ID, r.Type, status, sys, r.Title)
				} else {
					_, _ = fmt.Fprintf(opts.Stdout, "%-19s %-6s %-8s %s\n", r.ID, r.Type, sys, r.Title)
				}
			}
			if total > len(rows) {
				_, _ = fmt.Fprintf(opts.Stdout, "(showing %d of %d; pass --limit %d to see all)\n", len(rows), total, total)
			}
			_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel show <id>` to inspect a record or `keel search <query>` to search.\n")
			return nil
		},
	}

	cmd.Flags().StringVar(&entityType, "type", "", "filter by entity type (term, issue, adr, req, system)")
	cmd.Flags().StringVar(&system, "system", "", "filter by System slug")
	cmd.Flags().StringVar(&status, "status", "", "filter by status (open, in_progress, closed)")
	cmd.Flags().StringVar(&triage, "triage", "", "filter by triage state")
	cmd.Flags().StringVar(&label, "label", "", "filter by label")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of records to return (0 for unlimited; --tsv defaults to unlimited)")
	cmd.Flags().BoolVar(&tsv, "tsv", false, "output fzf-ready TSV (id\\ttype\\tkind\\tstatus\\tmeta\\tsystem\\ttitle)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}
