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
		system   string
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
					System:      system,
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
				System:    strings.TrimSpace(system),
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
	cmd.Flags().StringVar(&system, "system", "", "optional declared System slug")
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
		system     string
		template   bool
		editFlag   bool
	)

	cmd := &cobra.Command{
		Use:   "term [name]",
		Short: "Create a new canonical domain Term",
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
					System:     system,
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
			systems, err := st.SystemSlugs()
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
			if err := term.Validate(systems); err != nil {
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
	cmd.Flags().StringVar(&system, "system", "", "optional declared System slug")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter Term YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter Term YAML template in $EDITOR and validate on save")
	return cmd
}

func newNewADRCommand(opts Options) *cobra.Command {
	var (
		decision     string
		system       string
		options      []string
		consequences []string
		supersedes   []string
		sources      []string
		template     bool
		editFlag     bool
	)

	cmd := &cobra.Command{
		Use:   "adr [title]",
		Short: "Create a new draft Architectural Decision Record (ADR)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template || editFlag {
				id, err := model.GenerateID(model.TypeADR, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sampleTitle := "Example Architectural Decision"
				if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
					sampleTitle = strings.TrimSpace(args[0])
				}
				sample := model.ADR{
					ID:       id,
					Type:     string(model.TypeADR),
					Title:    sampleTitle,
					Status:   model.ADRStatusDraft,
					System:   system,
					Decision: "Concise decision rationale (<=1200 chars).",
					Options: []model.ADROption{
						{Name: "Alternative A", Rationale: "Why this option was rejected or chosen."},
					},
					Consequences: []string{"Key trade-off or operational consequence."},
					Supersedes:   []string{},
					Sources: []model.Source{
						{URL: "https://example.com/reference", Note: "Supporting reference"},
					},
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
			parsedSources, err := parseSources(sources)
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
				Status:       model.ADRStatusDraft,
				System:       strings.TrimSpace(system),
				Decision:     strings.TrimSpace(decision),
				Options:      parsedOpts,
				Consequences: cleanStrings(consequences),
				Supersedes:   cleanStrings(supersedes),
				Sources:      parsedSources,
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

			_, _ = fmt.Fprintf(opts.Stdout, "Created adr %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel update %s --accept` when ready to seal.\n",
				adr.ID, adr.Title, st.RelPath(path), adr.ID, adr.ID)
			return nil
		},
	}

	cmd.Flags().StringVarP(&decision, "decision", "d", "", "concise decision rationale (<=1200 chars)")
	cmd.Flags().StringVar(&system, "system", "", "optional declared System slug")
	cmd.Flags().StringArrayVar(&options, "option", nil, "considered option in 'name:rationale' format (repeatable)")
	cmd.Flags().StringArrayVar(&consequences, "consequence", nil, "consequence of the decision (repeatable)")
	cmd.Flags().StringSliceVar(&supersedes, "supersedes", nil, "superseded ADR ID(s) (repeatable or comma-separated)")
	cmd.Flags().StringArrayVar(&sources, "source", nil, "inline source in 'url' or 'url|note' format (repeatable)")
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

func parseSources(raw []string) ([]model.Source, error) {
	var out []model.Source
	for _, item := range raw {
		url, note, _ := strings.Cut(item, "|")
		url = strings.TrimSpace(url)
		if url == "" {
			return nil, fmt.Errorf("invalid --source %q: URL is required", item)
		}
		out = append(out, model.Source{
			URL:  url,
			Note: strings.TrimSpace(note),
		})
	}
	return out, nil
}

func newNewReqCommand(opts Options) *cobra.Command {
	var (
		system        string
		status        string
		level         string
		verification  string
		derivedFrom   []string
		summary       string
		flow          []string
		must          []string
		dont          []string
		scope         []string
		implementedBy []string
		verifiedBy    []string
		sources       []string
		template      bool
		editFlag      bool
	)

	cmd := &cobra.Command{
		Use:   "req [title]",
		Short: "Create a new living Requirement (behavioral flow or invariant)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)

			if template || editFlag {
				id, err := model.GenerateID(model.TypeReq, now, opts.Rand)
				if err != nil {
					return failErr(opts, 1, err)
				}
				sampleLevel := model.ReqLevel(level)
				if sampleLevel == "" {
					sampleLevel = model.ReqLevelBehavior
				}
				sampleVerification := model.ReqVerification(verification)
				if sampleVerification == "" {
					sampleVerification = model.ReqVerificationAutomated
				}
				sampleTitle := "Example requirement title"
				if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
					sampleTitle = strings.TrimSpace(args[0])
				}
				sample := model.Requirement{
					ID:           id,
					Type:         string(model.TypeReq),
					Title:        sampleTitle,
					System:       system,
					Status:       model.ReqStatusActive,
					Level:        sampleLevel,
					Verification: sampleVerification,
					Summary:      "Concise summary of the behavioral flow or invariant (<=400 chars).",
					Flow:         []string{"Step 1: Describe the first step in the flow (<=160 chars)"},
					Must:         []string{"Required behavioral invariant (<=200 chars)"},
					Dont:         []string{"Prohibited behavior or anti-pattern (<=200 chars)"},
					Scope:        []string{"internal/**/*.go"},
					ImplementedBy: []model.CodeAnchor{
						{Path: "internal/example/example.go", Symbol: "ExampleFunc", How: "Implements the core behavior"},
					},
					VerifiedBy: []model.CodeAnchor{
						{Path: "internal/example/example_test.go", Symbol: "TestExample", How: "Verifies the requirement end-to-end"},
					},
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

			parsedImpl, err := parseCodeAnchors("--implemented-by", implementedBy)
			if err != nil {
				return failErr(opts, 1, err)
			}
			parsedVer, err := parseCodeAnchors("--verified-by", verifiedBy)
			if err != nil {
				return failErr(opts, 1, err)
			}
			parsedSources, err := parseSources(sources)
			if err != nil {
				return failErr(opts, 1, err)
			}

			req := model.Requirement{
				ID:            id,
				Type:          string(model.TypeReq),
				Title:         strings.TrimSpace(args[0]),
				System:        strings.TrimSpace(system),
				Status:        model.ReqStatus(strings.TrimSpace(status)),
				Level:         model.ReqLevel(strings.TrimSpace(level)),
				Verification:  model.ReqVerification(strings.TrimSpace(verification)),
				DerivedFrom:   cleanStrings(derivedFrom),
				Summary:       strings.TrimSpace(summary),
				Flow:          cleanStrings(flow),
				Must:          cleanStrings(must),
				Dont:          cleanStrings(dont),
				Scope:         cleanStrings(scope),
				ImplementedBy: parsedImpl,
				VerifiedBy:    parsedVer,
				Sources:       parsedSources,
				CreatedAt:     now,
				UpdatedAt:     now,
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

	cmd.Flags().StringVar(&system, "system", "", "optional declared System slug")
	cmd.Flags().StringVar(&status, "status", string(model.ReqStatusActive), "requirement status (active, deprecated)")
	cmd.Flags().StringVar(&level, "level", string(model.ReqLevelBehavior), "requirement level (behavior, invariant)")
	cmd.Flags().StringVar(&verification, "verification", string(model.ReqVerificationAutomated), "verification mode (automated, review)")
	cmd.Flags().StringSliceVar(&derivedFrom, "derived-from", nil, "parent ADR ID(s) (repeatable or comma-separated)")
	cmd.Flags().StringVar(&summary, "summary", "", "concise summary (<=400 chars)")
	cmd.Flags().StringArrayVar(&flow, "flow", nil, "ordered flow step (repeatable, <=12 steps, <=160 chars each)")
	cmd.Flags().StringArrayVar(&must, "must", nil, "behavioral requirement (repeatable, <=10 items, <=200 chars each)")
	cmd.Flags().StringArrayVar(&dont, "dont", nil, "prohibited behavior (repeatable, <=10 items, <=200 chars each)")
	cmd.Flags().StringArrayVar(&scope, "scope", nil, "file/directory glob pattern (repeatable)")
	cmd.Flags().StringArrayVar(&implementedBy, "implemented-by", nil, "code anchor in 'path[#symbol]|how' format (repeatable)")
	cmd.Flags().StringArrayVar(&verifiedBy, "verified-by", nil, "verification anchor in 'path[#symbol]|how' format (repeatable)")
	cmd.Flags().StringArrayVar(&sources, "source", nil, "inline source in 'url' or 'url|note' format (repeatable)")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter Requirement YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter Requirement YAML template in $EDITOR and validate on save")
	return cmd
}

func parseCodeAnchors(flagName string, raw []string) ([]model.CodeAnchor, error) {
	var out []model.CodeAnchor
	for _, item := range raw {
		target, how, ok := strings.Cut(item, "|")
		if !ok || strings.TrimSpace(target) == "" || strings.TrimSpace(how) == "" {
			return nil, fmt.Errorf("invalid %s %q: expected 'path[#symbol]|how'", flagName, item)
		}
		pathPart, symPart, _ := strings.Cut(target, "#")
		out = append(out, model.CodeAnchor{
			Path:   strings.TrimSpace(pathPart),
			Symbol: strings.TrimSpace(symPart),
			How:    strings.TrimSpace(how),
		})
	}
	return out, nil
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
