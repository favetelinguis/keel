package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/check"
	"github.com/favetelinguis/keel/internal/store"
)

func newCheckCommand(opts Options) *cobra.Command {
	var (
		baseRef string
		jsonOut bool
	)

	cmd := &cobra.Command{
		Use:   "check",
		Short: "Verify store integrity, ADR immutability, requirement anchors, and policy lints",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}

			report, err := check.Run(st, check.Options{BaseRef: baseRef})
			if err != nil {
				return failErr(opts, 1, err)
			}

			if jsonOut {
				if report.Diagnostics == nil {
					report.Diagnostics = []check.Diagnostic{}
				}
				enc := json.NewEncoder(opts.Stdout)
				enc.SetIndent("", "  ")
				if err := enc.Encode(report); err != nil {
					return failErr(opts, 1, err)
				}
				if report.ErrorCount > 0 {
					return &ExitError{Code: 1, Err: errors.New("keel check failed")}
				}
				return nil
			}

			for _, d := range report.Diagnostics {
				loc := d.Path
				if loc == "" {
					loc = d.ID
				}
				if loc != "" {
					_, _ = fmt.Fprintf(opts.Stderr, "[%s] %s (%s): %s\n", d.Severity, loc, d.Rule, d.Message)
				} else {
					_, _ = fmt.Fprintf(opts.Stderr, "[%s] (%s): %s\n", d.Severity, d.Rule, d.Message)
				}
				if d.Hint != "" {
					_, _ = fmt.Fprintf(opts.Stderr, "  hint: %s\n", d.Hint)
				}
			}

			if report.ErrorCount > 0 {
				_, _ = fmt.Fprintf(opts.Stderr, "keel check failed: %d error(s), %d warning(s)\n", report.ErrorCount, report.WarnCount)
				return &ExitError{Code: 1, Err: fmt.Errorf("keel check failed with %d error(s)", report.ErrorCount)}
			}

			if report.WarnCount > 0 {
				_, _ = fmt.Fprintf(opts.Stdout, "keel check passed with %d warning(s).\n", report.WarnCount)
				return nil
			}

			_, _ = fmt.Fprintf(opts.Stdout, "keel check passed (0 errors, 0 warnings).\n")
			return nil
		},
	}

	cmd.Flags().StringVar(&baseRef, "base", "", "git base ref for Layer 2 ADR immutability check")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON report")
	return cmd
}
