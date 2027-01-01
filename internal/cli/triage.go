package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newTriageCommand(opts Options) *cobra.Command {
	var (
		brief   bool
		next    bool
		tsv     bool
		jsonOut bool
	)

	cmd := &cobra.Command{
		Use:   "triage",
		Short: "Show Matt's four triage attention buckets, compact summary, or next highest-leverage item",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			_, g, err := loadIssueGraph(opts)
			if err != nil {
				return failErr(opts, 1, err)
			}

			if next {
				item, ok := g.NextFrontier()
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					if !ok {
						_, _ = fmt.Fprintln(opts.Stdout, "null")
						return nil
					}
					return enc.Encode(item)
				}
				if tsv {
					if !ok {
						return nil
					}
					meta := item.Triage
					if meta == "" && len(item.Labels) > 0 {
						meta = item.Labels[0]
					}
					if item.TransitiveUnblocks > 0 {
						meta = fmt.Sprintf("%s (unblocks %d)", meta, item.TransitiveUnblocks)
					}
					_, _ = fmt.Fprintf(opts.Stdout, "%s\tissue\t%s\t%s\t%s\t%s\t%s\n",
						item.ID, item.Kind, item.Status, meta, strings.Join(item.Systems, ","), item.Title)
					return nil
				}
				if !ok {
					_, _ = fmt.Fprintf(opts.Stdout, "No actionable Frontier items available.\nNEXT: run `keel triage` to review pending triage buckets.\n")
					return nil
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s  %s  (unblocks %d/%d, depth %d)\nNEXT: run `keel update %s --claim --actor <name>` to claim it.\n",
					item.ID, titleWithSystems(item.Title, item.Systems), item.DirectUnblocks, item.TransitiveUnblocks, item.CriticalPathDepth, item.ID)
				return nil
			}

			rep := g.Triage()

			if jsonOut {
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(rep)
			}

			if tsv {
				for _, it := range rep.NeedsTriage {
					_, _ = fmt.Fprintf(opts.Stdout, "%s\tissue\t%s\t%s\tneeds-triage\t%s\t%s\n",
						it.ID, it.Kind, it.Status, strings.Join(it.Systems, ","), it.Title)
				}
				for _, it := range rep.NeedsInfo {
					meta := "needs-info"
					if it.HasNewActivity {
						meta = fmt.Sprintf("needs-info (+%d)", it.CommentsSinceTriage)
					}
					_, _ = fmt.Fprintf(opts.Stdout, "%s\tissue\t%s\t%s\t%s\t%s\t%s\n",
						it.ID, it.Kind, it.Status, meta, strings.Join(it.Systems, ","), it.Title)
				}
				for _, it := range rep.ReadyForAgent {
					meta := "ready-for-agent"
					if it.TransitiveUnblocks > 0 {
						meta = fmt.Sprintf("ready-for-agent (unblocks %d)", it.TransitiveUnblocks)
					}
					_, _ = fmt.Fprintf(opts.Stdout, "%s\tissue\t%s\t%s\t%s\t%s\t%s\n",
						it.ID, it.Kind, it.Status, meta, strings.Join(it.Systems, ","), it.Title)
				}
				for _, it := range rep.ReadyForHuman {
					_, _ = fmt.Fprintf(opts.Stdout, "%s\tissue\t%s\t%s\tready-for-human\t%s\t%s\n",
						it.ID, it.Kind, it.Status, strings.Join(it.Systems, ","), it.Title)
				}
				return nil
			}

			if brief {
				activeInfo := 0
				for _, it := range rep.NeedsInfo {
					if it.HasNewActivity {
						activeInfo++
					}
				}
				_, _ = fmt.Fprintf(opts.Stdout, "needs-triage: %d | needs-info: %d (%d new activity) | ready-for-agent: %d | ready-for-human: %d\n",
					len(rep.NeedsTriage), len(rep.NeedsInfo), activeInfo, len(rep.ReadyForAgent), len(rep.ReadyForHuman))
				if nextItem, ok := g.NextFrontier(); ok {
					_, _ = fmt.Fprintf(opts.Stdout, "next: %s %s (unblocks %d/%d, depth %d)\n",
						nextItem.ID, titleWithSystems(nextItem.Title, nextItem.Systems), nextItem.DirectUnblocks, nextItem.TransitiveUnblocks, nextItem.CriticalPathDepth)
				}
				return nil
			}

			_, _ = fmt.Fprintf(opts.Stdout, "1. needs-triage (%d)\n", len(rep.NeedsTriage))
			for _, it := range rep.NeedsTriage {
				_, _ = fmt.Fprintf(opts.Stdout, "  %-19s %s\n", it.ID, titleWithSystems(it.Title, it.Systems))
			}

			_, _ = fmt.Fprintf(opts.Stdout, "\n2. needs-info (%d)\n", len(rep.NeedsInfo))
			for _, it := range rep.NeedsInfo {
				badge := ""
				if it.HasNewActivity {
					badge = fmt.Sprintf(" [NEW ACTIVITY +%d]", it.CommentsSinceTriage)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "  %-19s %s%s\n", it.ID, titleWithSystems(it.Title, it.Systems), badge)
			}

			_, _ = fmt.Fprintf(opts.Stdout, "\n3. ready-for-agent Frontier (%d)\n", len(rep.ReadyForAgent))
			for _, it := range rep.ReadyForAgent {
				_, _ = fmt.Fprintf(opts.Stdout, "  %-19s %s  (unblocks %d/%d, depth %d)\n",
					it.ID, titleWithSystems(it.Title, it.Systems), it.DirectUnblocks, it.TransitiveUnblocks, it.CriticalPathDepth)
			}

			_, _ = fmt.Fprintf(opts.Stdout, "\n4. ready-for-human (%d)\n", len(rep.ReadyForHuman))
			for _, it := range rep.ReadyForHuman {
				_, _ = fmt.Fprintf(opts.Stdout, "  %-19s %s\n", it.ID, titleWithSystems(it.Title, it.Systems))
			}

			_, _ = fmt.Fprintf(opts.Stdout, "\nNEXT: run `keel triage --next` for the highest-leverage item or `keel ready` for the Frontier.\n")
			return nil
		},
	}

	cmd.Flags().BoolVar(&brief, "brief", false, "print a compact summary for small models")
	cmd.Flags().BoolVar(&next, "next", false, "return the single highest-leverage next Frontier item")
	cmd.Flags().BoolVar(&tsv, "tsv", false, "output fzf-ready TSV (id\\ttype\\tkind\\tstatus\\tmeta\\tsystem\\ttitle)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}

func titleWithSystems(title string, systems []string) string {
	if len(systems) == 0 {
		return title
	}
	return title + " [" + strings.Join(systems, ",") + "]"
}
