package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func newNewCommand(opts Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "new",
		Short: "Create a new keel record",
	}
	cmd.AddCommand(
		newNewTermCommand(opts),
		newNewIssueCommand(opts),
	)
	return cmd
}

func newNewIssueCommand(opts Options) *cobra.Command {
	var (
		kind     string
		parent   string
		system   string
		labels   []string
		triage   string
		template bool
	)

	cmd := &cobra.Command{
		Use:   "issue [title]",
		Short: "Create a new priority-free Issue",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template {
				id, err := model.GenerateID(model.TypeIssue, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sampleKind := kind
				if sampleKind == "" {
					sampleKind = "task"
				}
				sample := model.Issue{
					ID:          id,
					Type:        string(model.TypeIssue),
					Kind:        sampleKind,
					Title:       "Example issue title",
					Status:      "open",
					Triage:      "needs-triage",
					System:      system,
					Labels:      cleanStrings(labels),
					Parent:      strings.TrimSpace(parent),
					Description: "Problem statement and implementation notes (<=16 KB).",
					AcceptanceCriteria: []model.AcceptanceCriterion{
						{Text: "First verifiable acceptance criterion", Done: false},
					},
					CreatedAt: now,
					UpdatedAt: now,
				}
				data, err := model.MarshalCanonicalYAML(sample)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = opts.Stdout.Write(data)
				return nil
			}

			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return failErr(opts, 2, errors.New("issue title is required (or pass --template)"))
			}

			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			cfg, err := st.LoadConfig()
			if err != nil {
				return failErr(opts, 1, err)
			}
			pol, err := st.LoadPolicy()
			if err != nil {
				return failErr(opts, 1, err)
			}

			id, err := model.GenerateID(model.TypeIssue, now, opts.Rand)
			if err != nil {
				return failErr(opts, 1, err)
			}

			cleanedLabels := cleanStrings(labels)
			resolvedTriage := strings.TrimSpace(triage)
			if resolvedTriage == "" && model.MatchingNonTriageLabel(cleanedLabels, pol) == "" {
				resolvedTriage = "needs-triage"
			}

			iss := model.Issue{
				ID:        id,
				Type:      string(model.TypeIssue),
				Kind:      strings.TrimSpace(kind),
				Title:     strings.TrimSpace(args[0]),
				Status:    "open",
				Triage:    resolvedTriage,
				System:    strings.TrimSpace(system),
				Labels:    cleanedLabels,
				Parent:    strings.TrimSpace(parent),
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := iss.Validate(cfg, pol); err != nil {
				return failErr(opts, 1, err)
			}

			path, err := st.SaveIssue(iss)
			if err != nil {
				return failErr(opts, 1, err)
			}

			_, _ = fmt.Fprintf(opts.Stdout, "Created issue %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel update %s --triage ready-for-agent` to triage.\n",
				iss.ID, iss.Title, st.RelPath(path), iss.ID, iss.ID)
			return nil
		},
	}

	cmd.Flags().StringVar(&kind, "kind", "task", "issue kind (epic, feature, bug, task, chore, spike)")
	cmd.Flags().StringVar(&parent, "parent", "", "optional parent issue ID")
	cmd.Flags().StringVar(&system, "system", "", "optional declared system")
	cmd.Flags().StringSliceVar(&labels, "label", nil, "label(s) (repeatable or comma-separated)")
	cmd.Flags().StringVar(&triage, "triage", "", "triage state (needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix)")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter Issue YAML document to stdout without writing")
	return cmd
}

func newNewTermCommand(opts Options) *cobra.Command {
	var (
		definition string
		avoid      []string
		system     string
		template   bool
	)

	cmd := &cobra.Command{
		Use:   "term [name]",
		Short: "Create a new canonical domain Term",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template {
				id, err := model.GenerateID(model.TypeTerm, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sample := model.Term{
					ID:         id,
					Type:       string(model.TypeTerm),
					Name:       "Example Term",
					Definition: "Concise definition (<=280 chars), bolding related **Terms**.",
					Avoid:      []string{"retired synonym"},
					System:     system,
					CreatedAt:  now,
					UpdatedAt:  now,
				}
				data, err := model.MarshalCanonicalYAML(sample)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = opts.Stdout.Write(data)
				return nil
			}

			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return failErr(opts, 2, errors.New("term name is required (or pass --template)"))
			}

			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			cfg, err := st.LoadConfig()
			if err != nil {
				return failErr(opts, 1, err)
			}

			id, err := model.GenerateID(model.TypeTerm, now, opts.Rand)
			if err != nil {
				return failErr(opts, 1, err)
			}

			term := model.Term{
				ID:         id,
				Type:       string(model.TypeTerm),
				Name:       strings.TrimSpace(args[0]),
				Definition: strings.TrimSpace(definition),
				Avoid:      cleanStrings(avoid),
				System:     strings.TrimSpace(system),
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			if err := term.Validate(cfg); err != nil {
				return failErr(opts, 1, err)
			}

			path, err := st.SaveTerm(term)
			if err != nil {
				return failErr(opts, 1, err)
			}

			_, _ = fmt.Fprintf(opts.Stdout, "Created term %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel list --type term` to list terms.\n",
				term.ID, term.Name, st.RelPath(path), term.ID)
			return nil
		},
	}

	cmd.Flags().StringVarP(&definition, "definition", "d", "", "concise term definition (<=280 chars)")
	cmd.Flags().StringSliceVar(&avoid, "avoid", nil, "avoided synonym(s) (repeatable or comma-separated)")
	cmd.Flags().StringVar(&system, "system", "", "optional declared system")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter Term YAML document to stdout without writing")
	return cmd
}

func failErr(opts Options, code int, err error) error {
	_, _ = fmt.Fprintf(opts.Stderr, "error: %v\n", err)
	return &ExitError{Code: code, Err: err}
}

func cleanStrings(in []string) []string {
	var out []string
	for _, s := range in {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
