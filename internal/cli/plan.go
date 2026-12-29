package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newPlanCommand(opts Options) *cobra.Command {
	var (
		blocked bool
		epicID  string
		jsonOut bool
	)

	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Group open work into parallel execution tracks, blocked chains, or epic rollups",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			_, g, err := loadIssueGraph(opts)
			if err != nil {
				return failErr(opts, 1, err)
			}

			if epicID != "" {
				rep, err := g.EpicPlan(strings.TrimSpace(epicID))
				if err != nil {
					return failErr(opts, 1, err)
				}
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(rep)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Epic %s: %s (%d/%d done, %d%%)\n",
					rep.EpicID, rep.Title, rep.Done, rep.Total, rep.PercentDone)
				_, _ = fmt.Fprintf(opts.Stdout, "\nFrontier (%d):\n", len(rep.Frontier))
				for _, it := range rep.Frontier {
					_, _ = fmt.Fprintf(opts.Stdout, "  %-19s %s\n", it.ID, it.Title)
				}
				if len(rep.OpenChildren) > len(rep.Frontier) {
					_, _ = fmt.Fprintf(opts.Stdout, "\nOther Open Children:\n")
					for _, it := range rep.OpenChildren {
						if it.OnFrontier {
							continue
						}
						extra := ""
						if len(it.OpenBlockers) > 0 {
							extra = fmt.Sprintf(" (blocked by %s)", strings.Join(it.OpenBlockers, ", "))
						}
						_, _ = fmt.Fprintf(opts.Stdout, "  %-19s %s%s\n", it.ID, it.Title, extra)
					}
				}
				_, _ = fmt.Fprintf(opts.Stdout, "\nNEXT: run `keel ready --parent %s` to list actionable issues in this epic.\n", rep.EpicID)
				return nil
			}

			if blocked {
				items := g.Blocked()
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(items)
				}
				if len(items) == 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "No blocked issues.\n")
					return nil
				}
				for _, it := range items {
					_, _ = fmt.Fprintf(opts.Stdout, "%-19s %s  (blocked by: %s)\n",
						it.ID, it.Title, strings.Join(it.OpenBlockers, ", "))
				}
				_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel ready` to work on the unblocked Frontier.\n")
				return nil
			}

			rep := g.Plan()
			if jsonOut {
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(rep)
			}
			if len(rep.Tracks) == 0 {
				_, _ = fmt.Fprintf(opts.Stdout, "No open work to plan.\n")
				return nil
			}
			for _, tr := range rep.Tracks {
				_, _ = fmt.Fprintf(opts.Stdout, "Track %d (%d issues):\n", tr.TrackID, len(tr.Items))
				for _, it := range tr.Items {
					marker := " "
					if it.OnFrontier {
						marker = "*"
					}
					extra := ""
					if len(it.OpenBlockers) > 0 {
						extra = fmt.Sprintf(" (blocked by %s)", strings.Join(it.OpenBlockers, ", "))
					}
					_, _ = fmt.Fprintf(opts.Stdout, "  %s %-19s %s%s\n", marker, it.ID, it.Title, extra)
				}
			}
			_, _ = fmt.Fprintf(opts.Stdout, "\n(* = on actionable Frontier)\nNEXT: run `keel triage --next` to pick the highest-leverage item.\n")
			return nil
		},
	}

	cmd.Flags().BoolVar(&blocked, "blocked", false, "list blocked issues with their open blockers")
	cmd.Flags().StringVar(&epicID, "epic", "", "show child completion rollup and frontier within an epic")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}
