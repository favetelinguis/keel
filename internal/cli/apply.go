package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/graph"
	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func newApplyCommand(opts Options) *cobra.Command {
	var filePath string

	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Create or update a record from canonical YAML (stdin or file)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if filePath == "" {
				return failErr(opts, 2, errors.New("flag -f/--file is required (use `-f -` for stdin)"))
			}

			var data []byte
			var err error
			if filePath == "-" {
				data, err = io.ReadAll(opts.Stdin)
			} else {
				data, err = os.ReadFile(filePath)
			}
			if err != nil {
				return failErr(opts, 1, fmt.Errorf("read %s: %w", filePath, err))
			}

			var header struct {
				Type string `yaml:"type"`
			}
			if err := yaml.Unmarshal(data, &header); err != nil {
				return failErr(opts, 1, fmt.Errorf("parse YAML: %w", err))
			}

			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			cfg, err := st.LoadConfig()
			if err != nil {
				return failErr(opts, 1, err)
			}

			now := opts.Clock().UTC().Truncate(time.Second)

			switch model.EntityType(header.Type) {
			case model.TypeTerm:
				var term model.Term
				if err := yaml.Unmarshal(data, &term); err != nil {
					return failErr(opts, 1, fmt.Errorf("parse term YAML: %w", err))
				}
				if term.ID == "" {
					id, err := model.GenerateID(model.TypeTerm, now, opts.Rand)
					if err != nil {
						return failErr(opts, 1, err)
					}
					term.ID = id
				}
				action := "Created"
				if existing, err := st.LoadTerm(term.ID); err == nil {
					action = "Updated"
					if term.CreatedAt.IsZero() {
						term.CreatedAt = existing.CreatedAt
					}
				}
				if term.CreatedAt.IsZero() {
					term.CreatedAt = now
				}
				term.UpdatedAt = now

				if err := term.Validate(cfg); err != nil {
					return failErr(opts, 1, err)
				}
				path, err := st.SaveTerm(term)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s term %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
					action, term.ID, term.Name, st.RelPath(path), term.ID)
				return nil
			case model.TypeIssue:
				pol, err := st.LoadPolicy()
				if err != nil {
					return failErr(opts, 1, err)
				}
				var iss model.Issue
				if err := yaml.Unmarshal(data, &iss); err != nil {
					return failErr(opts, 1, fmt.Errorf("parse issue YAML: %w", err))
				}
				if iss.ID == "" {
					id, err := model.GenerateID(model.TypeIssue, now, opts.Rand)
					if err != nil {
						return failErr(opts, 1, err)
					}
					iss.ID = id
				}
				if iss.Status == "" {
					iss.Status = "open"
				}
				if iss.Triage == "" && model.MatchingNonTriageLabel(iss.Labels, pol) == "" {
					iss.Triage = "needs-triage"
				}
				action := "Created"
				if existing, err := st.LoadIssue(iss.ID); err == nil {
					action = "Updated"
					if iss.CreatedAt.IsZero() {
						iss.CreatedAt = existing.CreatedAt
					}
				}
				if iss.CreatedAt.IsZero() {
					iss.CreatedAt = now
				}
				iss.UpdatedAt = now

				if err := iss.Validate(cfg, pol); err != nil {
					return failErr(opts, 1, err)
				}
				allIssues, err := st.LoadAllIssues()
				if err != nil {
					return failErr(opts, 1, err)
				}
				if err := graph.CheckCandidate(allIssues, iss, pol); err != nil {
					return failErr(opts, 1, err)
				}
				path, err := st.SaveIssue(iss)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s issue %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
					action, iss.ID, iss.Title, st.RelPath(path), iss.ID)
				return nil
			case model.TypeADR:
				var adr model.ADR
				if err := yaml.Unmarshal(data, &adr); err != nil {
					return failErr(opts, 1, fmt.Errorf("parse adr YAML: %w", err))
				}
				if adr.ID == "" {
					id, err := model.GenerateID(model.TypeADR, now, opts.Rand)
					if err != nil {
						return failErr(opts, 1, err)
					}
					adr.ID = id
				}
				action := "Created"
				if existing, err := st.LoadADR(adr.ID); err == nil {
					if existing.Status == model.ADRStatusAccepted {
						return failErr(opts, 1, &store.AcceptedADRImmutableError{ID: adr.ID})
					}
					action = "Updated"
					if adr.CreatedAt.IsZero() {
						adr.CreatedAt = existing.CreatedAt
					}
				}
				if adr.Status == "" {
					adr.Status = model.ADRStatusDraft
				}
				if adr.Status == model.ADRStatusAccepted {
					return failErr(opts, 1, fmt.Errorf("cannot set status: accepted via apply; run `keel update %s --accept` to validate and seal the ADR", adr.ID))
				}
				if adr.CreatedAt.IsZero() {
					adr.CreatedAt = now
				}
				adr.UpdatedAt = now

				if err := adr.Validate(cfg); err != nil {
					return failErr(opts, 1, err)
				}
				path, err := st.SaveADR(adr)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s adr %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel update %s --accept` when ready to seal.\n",
					action, adr.ID, adr.Title, st.RelPath(path), adr.ID, adr.ID)
				return nil
			case model.TypeReq:
				var req model.Requirement
				if err := yaml.Unmarshal(data, &req); err != nil {
					return failErr(opts, 1, fmt.Errorf("parse req YAML: %w", err))
				}
				if req.ID == "" {
					id, err := model.GenerateID(model.TypeReq, now, opts.Rand)
					if err != nil {
						return failErr(opts, 1, err)
					}
					req.ID = id
				}
				action := "Created"
				if existing, err := st.LoadReq(req.ID); err == nil {
					action = "Updated"
					if req.CreatedAt.IsZero() {
						req.CreatedAt = existing.CreatedAt
					}
				}
				if req.Status == "" {
					req.Status = model.ReqStatusActive
				}
				if req.Level == "" {
					req.Level = model.ReqLevelSystem
				}
				if req.Verification == "" {
					req.Verification = model.ReqVerificationAutomated
				}
				if req.CreatedAt.IsZero() {
					req.CreatedAt = now
				}
				req.UpdatedAt = now

				if err := req.Validate(cfg); err != nil {
					return failErr(opts, 1, err)
				}
				path, err := st.SaveReq(req)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "%s req %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
					action, req.ID, req.Title, st.RelPath(path), req.ID)
				return nil
			default:
				return failErr(opts, 1, fmt.Errorf("unsupported or missing entity type %q", header.Type))
			}
		},
	}

	cmd.Flags().StringVarP(&filePath, "file", "f", "", "YAML file path or '-' for stdin")
	return cmd
}
