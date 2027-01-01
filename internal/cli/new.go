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
		newNewADRCommand(opts),
		newNewReqCommand(opts),
		newNewSystemCommand(opts),
	)
	return cmd
}

func newNewIssueCommand(opts Options) *cobra.Command {
	var (
		kind     string
		parent   string
		members  []string
		labels   []string
		triage   string
		template bool
		editFlag bool
	)

	cmd := &cobra.Command{
		Use:   "issue [title]",
		Short: "Create a new priority-free Issue",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template || editFlag {
				id, err := model.GenerateID(model.TypeIssue, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sampleKind := kind
				if sampleKind == "" {
					sampleKind = "task"
				}
				sampleTitle := "Example issue title"
				if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
					sampleTitle = strings.TrimSpace(args[0])
				}
				sample := model.Issue{
					ID:          id,
					Type:        string(model.TypeIssue),
					Kind:        sampleKind,
					Title:       sampleTitle,
					Status:      "open",
					Triage:      "needs-triage",
					Systems:     members,
					Labels:      cleanStrings(labels),
					Parent:      strings.TrimSpace(parent),
					Description: "Problem statement and implementation notes (<=32 KB).",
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
				if editFlag {
					return runNewWithEditor(opts, model.TypeIssue, data)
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
			systems, err := st.SystemSlugs()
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
				Systems:   members,
				Labels:    cleanedLabels,
				Parent:    strings.TrimSpace(parent),
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := iss.Validate(systems, pol); err != nil {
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
	cmd.Flags().StringArrayVar(&members, "system", nil, "declared System slug (repeatable)")
	cmd.Flags().StringSliceVar(&labels, "label", nil, "label(s) (repeatable or comma-separated)")
	cmd.Flags().StringVar(&triage, "triage", "", "triage state (needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix)")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter Issue YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter Issue YAML template in $EDITOR and validate on save")
	return cmd
}

func newNewTermCommand(opts Options) *cobra.Command {
	var (
		definition string
		avoid      []string
		template   bool
		editFlag   bool
	)

	cmd := &cobra.Command{
		Use:   "term [name]",
		Short: "Create a global glossary Term",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template || editFlag {
				id, err := model.GenerateID(model.TypeTerm, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sampleName := "Example Term"
				if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
					sampleName = strings.TrimSpace(args[0])
				}
				sample := model.Term{
					ID:         id,
					Type:       string(model.TypeTerm),
					Name:       sampleName,
					Definition: "Concise definition (<=280 chars), bolding related **Terms**.",
					Avoid:      []string{"retired synonym"},
					CreatedAt:  now,
					UpdatedAt:  now,
				}
				data, err := model.MarshalCanonicalYAML(sample)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if editFlag {
					return runNewWithEditor(opts, model.TypeTerm, data)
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
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			if err := term.Validate(); err != nil {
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
	cmd.Flags().BoolVar(&template, "template", false, "print a starter Term YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter Term YAML template in $EDITOR and validate on save")
	return cmd
}

func newNewADRCommand(opts Options) *cobra.Command {
	var (
		decision     string
		members      []string
		options      []string
		consequences []string
		template     bool
		editFlag     bool
	)

	cmd := &cobra.Command{
		Use:   "adr [title]",
		Short: "Create an Architectural Decision Record (ADR)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template || editFlag {
				id, err := model.GenerateID(model.TypeADR, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sampleTitle := "Short title of the decision"
				if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
					sampleTitle = strings.TrimSpace(args[0])
				}
				sample := model.ADR{
					ID:        id,
					Type:      string(model.TypeADR),
					Title:     sampleTitle,
					Systems:   model.SystemMembership(append([]string{}, members...)),
					Decision:  "1-3 sentences: what's the context, what did we decide, and why.",
					CreatedAt: now,
					UpdatedAt: now,
				}
				data, err := model.MarshalCanonicalYAML(sample)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if editFlag {
					return runNewWithEditor(opts, model.TypeADR, data)
				}
				_, _ = opts.Stdout.Write(data)
				return nil
			}

			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return failErr(opts, 2, errors.New("adr title is required (or pass --template)"))
			}

			parsedOpts, err := parseADROptions(options)
			if err != nil {
				return failErr(opts, 2, err)
			}
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			systems, err := st.SystemSlugs()
			if err != nil {
				return failErr(opts, 1, err)
			}

			id, err := model.GenerateID(model.TypeADR, now, opts.Rand)
			if err != nil {
				return failErr(opts, 1, err)
			}

			adr := model.ADR{
				ID:           id,
				Type:         string(model.TypeADR),
				Title:        strings.TrimSpace(args[0]),
				Systems:      members,
				Decision:     strings.TrimSpace(decision),
				Options:      parsedOpts,
				Consequences: cleanStrings(consequences),
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			if err := adr.Validate(systems); err != nil {
				return failErr(opts, 1, err)
			}

			path, err := st.SaveADR(adr)
			if err != nil {
				return failErr(opts, 1, err)
			}

			_, _ = fmt.Fprintf(opts.Stdout, "Created adr %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
				adr.ID, adr.Title, st.RelPath(path), adr.ID)
			return nil
		},
	}

	cmd.Flags().StringVarP(&decision, "decision", "d", "", "concise decision rationale (<=1200 chars)")
	cmd.Flags().StringArrayVar(&members, "system", nil, "declared System slug (required; repeatable)")
	cmd.Flags().StringArrayVar(&options, "option", nil, "considered option in 'name:rationale' format (repeatable)")
	cmd.Flags().StringArrayVar(&consequences, "consequence", nil, "consequence of the decision (repeatable)")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter ADR YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter ADR YAML template in $EDITOR and validate on save")
	return cmd
}

func parseADROptions(raw []string) ([]model.ADROption, error) {
	var out []model.ADROption
	for _, item := range raw {
		name, rationale, ok := strings.Cut(item, ":")
		if !ok || strings.TrimSpace(name) == "" || strings.TrimSpace(rationale) == "" {
			return nil, fmt.Errorf("invalid --option %q: expected 'name:rationale'", item)
		}
		out = append(out, model.ADROption{
			Name:      strings.TrimSpace(name),
			Rationale: strings.TrimSpace(rationale),
		})
	}
	return out, nil
}

func newNewReqCommand(opts Options) *cobra.Command {
	var (
		members  []string
		status   string
		summary  string
		flow     []string
		must     []string
		dont     []string
		template bool
		editFlag bool
	)

	cmd := &cobra.Command{
		Use:   "req [title]",
		Short: "Create a binding Requirement for one or more Systems",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template || editFlag {
				id, err := model.GenerateID(model.TypeReq, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sampleTitle := "Example requirement title"
				if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
					sampleTitle = strings.TrimSpace(args[0])
				}
				sample := model.Requirement{
					ID:        id,
					Type:      string(model.TypeReq),
					Title:     sampleTitle,
					Systems:   model.SystemMembership(append([]string{}, members...)),
					Status:    model.ReqStatus(status),
					Summary:   "State the binding rule (<=400 chars).",
					Flow:      []string{"Step 1: Describe the first step in the flow (<=160 chars)"},
					Must:      []string{"Required behavioral invariant (<=200 chars)"},
					Dont:      []string{"Prohibited behavior or anti-pattern (<=200 chars)"},
					CreatedAt: now,
					UpdatedAt: now,
				}
				data, err := model.MarshalCanonicalYAML(sample)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if editFlag {
					return runNewWithEditor(opts, model.TypeReq, data)
				}
				_, _ = opts.Stdout.Write(data)
				return nil
			}

			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				return failErr(opts, 2, errors.New("req title is required (or pass --template)"))
			}

			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			systems, err := st.SystemSlugs()
			if err != nil {
				return failErr(opts, 1, err)
			}

			id, err := model.GenerateID(model.TypeReq, now, opts.Rand)
			if err != nil {
				return failErr(opts, 1, err)
			}

			req := model.Requirement{
				ID:        id,
				Type:      string(model.TypeReq),
				Title:     strings.TrimSpace(args[0]),
				Systems:   model.SystemMembership(members),
				Status:    model.ReqStatus(strings.TrimSpace(status)),
				Summary:   strings.TrimSpace(summary),
				Flow:      cleanStrings(flow),
				Must:      cleanStrings(must),
				Dont:      cleanStrings(dont),
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := req.Validate(systems); err != nil {
				return failErr(opts, 1, err)
			}

			path, err := st.SaveReq(req)
			if err != nil {
				return failErr(opts, 1, err)
			}

			_, _ = fmt.Fprintf(opts.Stdout, "Created req %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
				req.ID, req.Title, st.RelPath(path), req.ID)
			return nil
		},
	}

	cmd.Flags().StringArrayVar(&members, "system", nil, "declared System slug (required, repeatable)")
	cmd.Flags().StringVar(&status, "status", string(model.ReqStatusActive), "requirement status (active, deprecated)")
	cmd.Flags().StringVar(&summary, "summary", "", "concise summary (<=400 chars)")
	cmd.Flags().StringArrayVar(&flow, "flow", nil, "ordered flow step (repeatable, <=12 steps, <=160 chars each)")
	cmd.Flags().StringArrayVar(&must, "must", nil, "behavioral requirement (repeatable, <=10 items, <=200 chars each)")
	cmd.Flags().StringArrayVar(&dont, "dont", nil, "prohibited behavior (repeatable, <=10 items, <=200 chars each)")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter Requirement YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter Requirement YAML template in $EDITOR and validate on save")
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
