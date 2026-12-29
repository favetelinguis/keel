package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func newShowCommand(opts Options) *cobra.Command {
	var (
		colorMode string
		jsonOut   bool
		pathOnly  bool
	)

	cmd := &cobra.Command{
		Use:   "show <id-or-term-name>",
		Short: "Inspect a record by ID or canonical Term name",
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

			row, err := idx.Resolve(args[0])
			if err != nil {
				return failErr(opts, 1, err)
			}

			if pathOnly {
				_, _ = fmt.Fprintln(opts.Stdout, row.YAMLPath)
				return nil
			}

			if row.Type == string(model.TypeTerm) {
				term, err := st.LoadTerm(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(term)
				}
				useColor := colorMode == "always"
				bold := func(s string) string {
					if !useColor {
						return s
					}
					return "\x1b[1m" + s + "\x1b[0m"
				}
				cyan := func(s string) string {
					if !useColor {
						return s
					}
					return "\x1b[36m" + s + "\x1b[0m"
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s %s\n", cyan(term.ID), bold(term.Name))
				if term.System != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "System:     %s\n", term.System)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Definition: %s\n", term.Definition)
				if len(term.Avoid) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Avoid:      %s\n", strings.Join(term.Avoid, ", "))
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Path:       %s\n", row.YAMLPath)
				_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel list --type term` to browse terms or `keel search <query>` to search.\n")
				return nil
			}

			if row.Type == string(model.TypeIssue) {
				iss, err := st.LoadIssue(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(iss)
				}
				useColor := colorMode == "always"
				bold := func(s string) string {
					if !useColor {
						return s
					}
					return "\x1b[1m" + s + "\x1b[0m"
				}
				cyan := func(s string) string {
					if !useColor {
						return s
					}
					return "\x1b[36m" + s + "\x1b[0m"
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s %s\n", cyan(iss.ID), bold(iss.Title))
				_, _ = fmt.Fprintf(opts.Stdout, "Kind:       %s\n", iss.Kind)
				_, _ = fmt.Fprintf(opts.Stdout, "Status:     %s\n", iss.Status)
				if iss.Triage != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "Triage:     %s\n", iss.Triage)
				}
				if iss.Assignee != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "Assignee:   %s\n", iss.Assignee)
				}
				if iss.System != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "System:     %s\n", iss.System)
				}
				if len(iss.Labels) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Labels:     %s\n", strings.Join(iss.Labels, ", "))
				}
				if iss.Parent != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "Parent:     %s\n", iss.Parent)
				}
				if len(iss.BlockedBy) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "BlockedBy:  %s\n", strings.Join(iss.BlockedBy, ", "))
				}
				if iss.DiscoveredFrom != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "Discovered: %s\n", iss.DiscoveredFrom)
				}
				if iss.Duplicates != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "Duplicates: %s\n", iss.Duplicates)
				}
				if iss.CausedBy != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "CausedBy:   %s\n", iss.CausedBy)
				}
				if iss.Description != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "\n%s\n", iss.Description)
				}
				if len(iss.AcceptanceCriteria) > 0 {
					_, _ = fmt.Fprintln(opts.Stdout, "\nAcceptance Criteria:")
					for i, ac := range iss.AcceptanceCriteria {
						box := "[ ]"
						if ac.Done {
							box = "[x]"
						}
						_, _ = fmt.Fprintf(opts.Stdout, "  %d. %s %s\n", i+1, box, ac.Text)
					}
				}
				if len(iss.Comments) > 0 {
					_, _ = fmt.Fprintln(opts.Stdout, "\nComments:")
					for _, c := range iss.Comments {
						author := c.Author
						if author == "" {
							author = "anonymous"
						}
						_, _ = fmt.Fprintf(opts.Stdout, "  - [%s] %s: %s\n", c.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"), author, c.Body)
					}
				}
				if iss.CloseReason != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "CloseReason: %s\n", iss.CloseReason)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Path:       %s\n", row.YAMLPath)
				_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel update %s` to mutate or `keel close %s --reason \"...\"` to close.\n", iss.ID, iss.ID)
				return nil
			}

			return failErr(opts, 1, fmt.Errorf("unsupported entity type %q", row.Type))
		},
	}

	cmd.Flags().StringVar(&colorMode, "color", "auto", "colorize output (auto, always, never)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	cmd.Flags().BoolVar(&pathOnly, "path", false, "print the canonical YAML file path")
	return cmd
}
