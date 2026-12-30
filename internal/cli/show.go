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
		Use:   "show <id|slug|term-name>",
		Short: "Inspect a record by ID, System slug, or canonical Term name",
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

			switch row.Type {
			case string(model.TypeTerm):
				term, err := st.LoadTerm(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(term)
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

			case string(model.TypeIssue):
				iss, err := st.LoadIssue(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(iss)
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

			case string(model.TypeADR):
				adr, err := st.LoadADR(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				effectiveStatus := string(adr.Status)
				if len(row.SupersededBy) > 0 {
					effectiveStatus = "superseded"
				}
				if jsonOut {
					type adrShowView struct {
						model.ADR
						EffectiveStatus string   `json:"effective_status"`
						SupersededBy    []string `json:"superseded_by,omitempty"`
					}
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(adrShowView{
						ADR:             adr,
						EffectiveStatus: effectiveStatus,
						SupersededBy:    row.SupersededBy,
					})
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s %s\n", cyan(adr.ID), bold(adr.Title))
				statusLine := string(adr.Status)
				if len(row.SupersededBy) > 0 {
					statusLine = fmt.Sprintf("%s (superseded by %s)", adr.Status, strings.Join(row.SupersededBy, ", "))
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Status:       %s\n", statusLine)
				if adr.System != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "System:       %s\n", adr.System)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Decision:     %s\n", adr.Decision)
				if len(adr.Options) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Options:\n")
					for _, opt := range adr.Options {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s: %s\n", opt.Name, opt.Rationale)
					}
				}
				if len(adr.Consequences) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Consequences:\n")
					for _, c := range adr.Consequences {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s\n", c)
					}
				}
				if len(adr.Supersedes) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Supersedes:   %s\n", strings.Join(adr.Supersedes, ", "))
				}
				if len(row.SupersededBy) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "SupersededBy: %s\n", strings.Join(row.SupersededBy, ", "))
				}
				if len(adr.Sources) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Sources:\n")
					for _, s := range adr.Sources {
						if s.Note != "" {
							_, _ = fmt.Fprintf(opts.Stdout, "  - %s (%s)\n", s.URL, s.Note)
						} else {
							_, _ = fmt.Fprintf(opts.Stdout, "  - %s\n", s.URL)
						}
					}
				}
				if adr.AcceptedAt != nil && !adr.AcceptedAt.IsZero() {
					_, _ = fmt.Fprintf(opts.Stdout, "AcceptedAt:   %s\n", adr.AcceptedAt.UTC().Format("2006-01-02T15:04:05Z"))
				}
				if adr.Seal != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "Seal:         %s\n", adr.Seal)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Path:         %s\n", row.YAMLPath)
				if adr.Status == model.ADRStatusDraft {
					_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel update %s --accept` when ready to seal this ADR.\n", adr.ID)
				} else {
					_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel list --type adr` to browse ADRs or `keel new adr --supersedes %s` to supersede.\n", adr.ID)
				}
				return nil

			case string(model.TypeReq):
				req, err := st.LoadReq(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(req)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s %s\n", cyan(req.ID), bold(req.Title))
				_, _ = fmt.Fprintf(opts.Stdout, "Status:       %s\n", req.Status)
				_, _ = fmt.Fprintf(opts.Stdout, "Level:        %s\n", req.Level)
				_, _ = fmt.Fprintf(opts.Stdout, "Verification: %s\n", req.Verification)
				if req.System != "" {
					_, _ = fmt.Fprintf(opts.Stdout, "System:       %s\n", req.System)
				}
				if len(req.DerivedFrom) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "DerivedFrom:  %s\n", strings.Join(req.DerivedFrom, ", "))
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Summary:      %s\n", req.Summary)
				if len(req.Flow) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Flow:\n")
					for i, step := range req.Flow {
						_, _ = fmt.Fprintf(opts.Stdout, "  %d. %s\n", i+1, step)
					}
				}
				if len(req.Must) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Must:\n")
					for _, m := range req.Must {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s\n", m)
					}
				}
				if len(req.Dont) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Dont:\n")
					for _, d := range req.Dont {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s\n", d)
					}
				}
				if len(req.Scope) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Scope:\n")
					for _, g := range req.Scope {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s\n", g)
					}
				}
				if len(req.ImplementedBy) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "ImplementedBy:\n")
					for _, a := range req.ImplementedBy {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s (%s)\n", formatAnchorTarget(a), a.How)
					}
				}
				if len(req.VerifiedBy) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "VerifiedBy:\n")
					for _, a := range req.VerifiedBy {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s (%s)\n", formatAnchorTarget(a), a.How)
					}
				}
				if len(req.Sources) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Sources:\n")
					for _, s := range req.Sources {
						if s.Note != "" {
							_, _ = fmt.Fprintf(opts.Stdout, "  - %s (%s)\n", s.URL, s.Note)
						} else {
							_, _ = fmt.Fprintf(opts.Stdout, "  - %s\n", s.URL)
						}
					}
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Path:         %s\n", row.YAMLPath)
				_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel list --type req` to browse requirements or `keel affected` to check your diff.\n")
				return nil

			case string(model.TypeSystem):
				sys, err := st.LoadSystem(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				all, err := st.ListSystems()
				if err != nil {
					return failErr(opts, 1, err)
				}
				usedBy := model.UsedBy(all, sys.Slug)
				if jsonOut {
					enc := json.NewEncoder(opts.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(struct {
						model.System
						UsedBy []model.Dependency `json:"used_by,omitempty"`
					}{sys, usedBy})
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s %s\n", cyan(sys.ID), bold(sys.Title))
				_, _ = fmt.Fprintf(opts.Stdout, "Slug:       %s\nStatus:     %s\nSummary:    %s\n", sys.Slug, sys.Status, sys.Summary)
				if len(sys.Scope) > 0 {
					_, _ = fmt.Fprintf(opts.Stdout, "Scope:\n")
					for _, g := range sys.Scope {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s\n", g)
					}
				}
				for _, group := range []struct {
					name  string
					edges []model.Dependency
				}{{"DependsOn", sys.DependsOn}, {"UsedBy", usedBy}} {
					if len(group.edges) == 0 {
						continue
					}
					_, _ = fmt.Fprintf(opts.Stdout, "%s:\n", group.name)
					for _, d := range group.edges {
						_, _ = fmt.Fprintf(opts.Stdout, "  - %s: %s\n", d.System, d.Contract)
					}
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Path:       %s\n", row.YAMLPath)
				_, _ = fmt.Fprintf(opts.Stdout, "NEXT: run `keel context --system %s` for its Context Packet or `keel context --map` for the topology.\n", sys.Slug)
				return nil

			default:
				return failErr(opts, 1, fmt.Errorf("unsupported entity type %q", row.Type))
			}
		},
	}

	cmd.Flags().StringVar(&colorMode, "color", "auto", "colorize output (auto, always, never)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	cmd.Flags().BoolVar(&pathOnly, "path", false, "print the canonical YAML file path")
	return cmd
}

func formatAnchorTarget(a model.CodeAnchor) string {
	if a.Symbol != "" {
		return a.Path + "#" + a.Symbol
	}
	return a.Path
}
