package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func newCloseCommand(opts Options) *cobra.Command {
	var (
		reason  string
		wontfix bool
		bypass  bool
	)

	cmd := &cobra.Command{
		Use:   "close <id>",
		Short: "Close an Issue with policy gate enforcement",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			systems, err := st.SystemSlugs()
			if err != nil {
				return failErr(opts, 1, err)
			}
			pol, err := st.LoadPolicy()
			if err != nil {
				return failErr(opts, 1, err)
			}
			idx, err := index.Open(st)
			if err != nil {
				return failErr(opts, 1, err)
			}
			defer func() { _ = idx.Close() }()

			row, err := idx.Resolve(args[0])
			if err != nil {
				return failErr(opts, 1, err)
			}
			if row.Type != string(model.TypeIssue) {
				return failErr(opts, 1, fmt.Errorf("close supports issues only (got %s %s)", row.Type, row.ID))
			}

			iss, err := st.LoadIssue(row.ID)
			if err != nil {
				return failErr(opts, 1, err)
			}

			if bypass && !pol.ClosePolicy.AllowBypass {
				return failErr(opts, 1, errors.New("--bypass is forbidden by policy (close_policy.allow_bypass is false)"))
			}

			trimmedReason := strings.TrimSpace(reason)
			if !bypass {
				if pol.ClosePolicy.MinCloseReasonLength > 0 && utf8.RuneCountInString(trimmedReason) < pol.ClosePolicy.MinCloseReasonLength {
					return failErr(opts, 1, fmt.Errorf("close reason must be at least %d characters (got %d); pass --reason \"...\"",
						pol.ClosePolicy.MinCloseReasonLength, utf8.RuneCountInString(trimmedReason)))
				}
				if !wontfix && pol.ClosePolicy.RequireAllAC {
					var unchecked int
					for _, ac := range iss.AcceptanceCriteria {
						if !ac.Done {
							unchecked++
						}
					}
					if unchecked > 0 {
						return failErr(opts, 1, fmt.Errorf("cannot close %s: %d acceptance criteria remain unchecked (use `keel update %s --check-ac ...` or `--wontfix`)",
							iss.ID, unchecked, iss.ID))
					}
				}
				if pol.ClosePolicy.ForbidOpenChildIssues {
					openChildren, err := idx.OpenChildIssues(iss.ID)
					if err != nil {
						return failErr(opts, 1, err)
					}
					if len(openChildren) > 0 {
						return failErr(opts, 1, fmt.Errorf("cannot close %s: open child issues remain (%s)",
							iss.ID, strings.Join(openChildren, ", ")))
					}
				}
			}

			now := opts.Clock().UTC().Truncate(time.Second)
			iss.Status = "closed"
			if wontfix {
				iss.Triage = "wontfix"
			}
			iss.CloseReason = trimmedReason
			iss.ClosedAt = &now
			iss.UpdatedAt = now

			if err := iss.Validate(systems, pol); err != nil {
				return failErr(opts, 1, err)
			}

			path, err := st.SaveIssue(iss)
			if err != nil {
				return failErr(opts, 1, err)
			}

			_, _ = fmt.Fprintf(opts.Stdout, "Closed issue %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel list --type issue --status open` to see remaining work.\n",
				iss.ID, iss.Title, st.RelPath(path), iss.ID)
			return nil
		},
	}

	cmd.Flags().StringVar(&reason, "reason", "", "explanation for closing the issue")
	cmd.Flags().BoolVar(&wontfix, "wontfix", false, "atomically set triage: wontfix and status: closed without requiring AC satisfaction")
	cmd.Flags().BoolVar(&bypass, "bypass", false, "bypass closure policy gates (only when policy allow_bypass is true)")
	return cmd
}
