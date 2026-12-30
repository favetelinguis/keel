package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/contextpkt"
	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/store"
)

func newContextCommand(opts Options) *cobra.Command {
	var (
		forPaths []string
		diffMode bool
		baseRef  string
		issueID  string
		system   string
		review   bool
		mapOut   bool
		budget   int
		jsonOut  bool
	)

	cmd := &cobra.Command{
		Use:   "context",
		Short: "Assemble a deterministic, token-budgeted Context Packet",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			selected := len(forPaths) > 0 || diffMode || baseRef != "" || issueID != "" || system != "" || review
			if !selected && !mapOut {
				return failErr(opts, 1, errors.New("specify at least one of --for, --diff, --base, --issue, --system, --review, or --map"))
			}
			if selected && mapOut {
				return failErr(opts, 2, errors.New("--map cannot be combined with --for, --diff, --base, --issue, --system, or --review"))
			}

			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			idx, err := index.Open(st)
			if err != nil {
				return failErr(opts, 1, err)
			}
			defer func() { _ = idx.Close() }()

			pkt, err := contextpkt.Assemble(st, idx, contextpkt.Request{
				ForPaths:     forPaths,
				Diff:         diffMode,
				BaseRef:      baseRef,
				IssueID:      issueID,
				System:       system,
				Review:       review,
				Map:          mapOut,
				BudgetTokens: budget,
			})
			if err != nil {
				return failErr(opts, 1, err)
			}

			rendered := contextpkt.Render(pkt)

			if jsonOut {
				payload := struct {
					Packet   contextpkt.Packet         `json:"packet"`
					Rendered contextpkt.RenderedPacket `json:"rendered"`
				}{
					Packet:   pkt,
					Rendered: rendered,
				}
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(payload)
			}

			if mapOut && len(pkt.Systems) == 0 {
				_, _ = fmt.Fprint(opts.Stdout, "No active systems.\n")
				return nil
			}
			if len(pkt.Requirements) == 0 && len(pkt.ADRs) == 0 && len(pkt.Systems) == 0 {
				_, _ = fmt.Fprint(opts.Stdout, "No matching active requirements.\n")
				return nil
			}

			_, _ = fmt.Fprint(opts.Stdout, rendered.Text)
			return nil
		},
	}

	cmd.Flags().StringSliceVar(&forPaths, "for", nil, "file path(s) to assemble context for (repeatable or comma-separated)")
	cmd.Flags().BoolVar(&diffMode, "diff", false, "assemble context for files changed in Git diff")
	cmd.Flags().StringVar(&baseRef, "base", "", "git ref to diff against (implies --diff)")
	cmd.Flags().StringVar(&issueID, "issue", "", "issue ID to dynamically assemble context for")
	cmd.Flags().StringVar(&system, "system", "", "System slug to assemble contracts and active requirements for")
	cmd.Flags().BoolVar(&review, "review", false, "filter to verification: review standards and affected invariants")
	cmd.Flags().BoolVar(&mapOut, "map", false, "render the topology of all active Systems")
	cmd.Flags().IntVar(&budget, "budget", contextpkt.DefaultBudgetTokens, "token budget cap for the context packet")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}
