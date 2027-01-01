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

			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			pol, err := st.LoadPolicy()
			if err != nil {
				return failErr(opts, 1, err)
			}

			summary, err := applyRecordYAML(st, pol, opts.Clock().UTC().Truncate(time.Second), data, applyYAMLOptions{
				Verb:            "apply",
				AllowGenerateID: true,
				ApplyDefaults:   true,
				Rand:            opts.Rand,
			})
			if err != nil {
				return failErr(opts, 1, err)
			}
			_, _ = fmt.Fprint(opts.Stdout, summary)
			return nil
		},
	}

	cmd.Flags().StringVarP(&filePath, "file", "f", "", "YAML file path or '-' for stdin")
	return cmd
}

type applyYAMLOptions struct {
	ExpectedType    model.EntityType
	ExpectedID      string
	Action          string
	Verb            string
	AllowGenerateID bool
	ApplyDefaults   bool
	Rand            io.Reader
}

func applyRecordYAML(
	st *store.Store,
	pol model.Policy,
	now time.Time,
	data []byte,
	ao applyYAMLOptions,
) (string, error) {
	var header struct {
		ID   string `yaml:"id"`
		Type string `yaml:"type"`
	}
	if err := yaml.Unmarshal(data, &header); err != nil {
		return "", fmt.Errorf("parse YAML: %w", err)
	}
	if ao.ExpectedType != "" && header.Type != string(ao.ExpectedType) {
		return "", fmt.Errorf("cannot change entity type from %q to %q", ao.ExpectedType, header.Type)
	}
	if ao.ExpectedID != "" && header.ID != ao.ExpectedID {
		return "", fmt.Errorf("cannot change record id from %q to %q", ao.ExpectedID, header.ID)
	}

	var systems []string
	switch model.EntityType(header.Type) {
	case model.TypeIssue, model.TypeADR, model.TypeReq:
		var err error
		systems, err = st.SystemSlugs()
		if err != nil {
			return "", err
		}
	}

	verb := ao.Verb
	if verb == "" {
		verb = "apply"
	}

	resolveAction := func(existed bool) string {
		if ao.Action != "" {
			return ao.Action
		}
		if existed {
			return "Updated"
		}
		return "Created"
	}

	switch model.EntityType(header.Type) {
	case model.TypeTerm:
		term, err := store.DecodeTermYAML(data)
		if err != nil {
			return "", fmt.Errorf("parse term YAML: %w", err)
		}
		if term.ID == "" && ao.AllowGenerateID {
			id, err := model.GenerateID(model.TypeTerm, now, ao.Rand)
			if err != nil {
				return "", err
			}
			term.ID = id
		}
		existed := false
		if existing, err := st.LoadTerm(term.ID); err == nil {
			existed = true
			if term.CreatedAt.IsZero() {
				term.CreatedAt = existing.CreatedAt
			}
		}
		if term.CreatedAt.IsZero() {
			term.CreatedAt = now
		}
		term.UpdatedAt = now
		if err := term.Validate(); err != nil {
			return "", err
		}
		path, err := st.SaveTerm(term)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s term %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
			resolveAction(existed), term.ID, term.Name, st.RelPath(path), term.ID), nil

	case model.TypeIssue:
		var iss model.Issue
		if err := yaml.Unmarshal(data, &iss); err != nil {
			return "", fmt.Errorf("parse issue YAML: %w", err)
		}
		if iss.ID == "" && ao.AllowGenerateID {
			id, err := model.GenerateID(model.TypeIssue, now, ao.Rand)
			if err != nil {
				return "", err
			}
			iss.ID = id
		}
		if ao.ApplyDefaults {
			if iss.Status == "" {
				iss.Status = "open"
			}
			if iss.Triage == "" && model.MatchingNonTriageLabel(iss.Labels, pol) == "" {
				iss.Triage = "needs-triage"
			}
		}
		existed := false
		if existing, err := st.LoadIssue(iss.ID); err == nil {
			existed = true
			if iss.CreatedAt.IsZero() {
				iss.CreatedAt = existing.CreatedAt
			}
		}
		if iss.CreatedAt.IsZero() {
			iss.CreatedAt = now
		}
		iss.UpdatedAt = now
		if err := iss.Validate(systems, pol); err != nil {
			return "", err
		}
		allIssues, err := st.LoadAllIssues()
		if err != nil {
			return "", err
		}
		if err := graph.CheckCandidate(allIssues, iss, pol); err != nil {
			return "", err
		}
		path, err := st.SaveIssue(iss)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s issue %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
			resolveAction(existed), iss.ID, iss.Title, st.RelPath(path), iss.ID), nil

	case model.TypeADR:
		var adr model.ADR
		if err := yaml.Unmarshal(data, &adr); err != nil {
			return "", fmt.Errorf("parse adr YAML: %w", err)
		}
		if adr.ID == "" && ao.AllowGenerateID {
			id, err := model.GenerateID(model.TypeADR, now, ao.Rand)
			if err != nil {
				return "", err
			}
			adr.ID = id
		}
		existed := false
		if existing, err := st.LoadADR(adr.ID); err == nil {
			if existing.Status == model.ADRStatusAccepted {
				return "", &store.AcceptedADRImmutableError{ID: adr.ID}
			}
			existed = true
			if adr.CreatedAt.IsZero() {
				adr.CreatedAt = existing.CreatedAt
			}
		}
		if ao.ApplyDefaults && adr.Status == "" {
			adr.Status = model.ADRStatusDraft
		}
		if adr.Status == model.ADRStatusAccepted {
			return "", fmt.Errorf("cannot set status: accepted via %s; run `keel update %s --accept` to validate and seal the ADR", verb, adr.ID)
		}
		if adr.CreatedAt.IsZero() {
			adr.CreatedAt = now
		}
		adr.UpdatedAt = now
		if err := adr.Validate(systems); err != nil {
			return "", err
		}
		path, err := st.SaveADR(adr)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s adr %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel update %s --accept` when ready to seal.\n",
			resolveAction(existed), adr.ID, adr.Title, st.RelPath(path), adr.ID, adr.ID), nil

	case model.TypeReq:
		var req model.Requirement
		if err := yaml.Unmarshal(data, &req); err != nil {
			return "", fmt.Errorf("parse req YAML: %w", err)
		}
		if req.ID == "" && ao.AllowGenerateID {
			id, err := model.GenerateID(model.TypeReq, now, ao.Rand)
			if err != nil {
				return "", err
			}
			req.ID = id
		}
		existed := false
		if existing, err := st.LoadReq(req.ID); err == nil {
			existed = true
			if req.CreatedAt.IsZero() {
				req.CreatedAt = existing.CreatedAt
			}
		}
		if ao.ApplyDefaults {
			if req.Status == "" {
				req.Status = model.ReqStatusActive
			}
			if req.Level == "" {
				req.Level = model.ReqLevelBehavior
			}
			if req.Verification == "" {
				req.Verification = model.ReqVerificationAutomated
			}
		}
		if req.CreatedAt.IsZero() {
			req.CreatedAt = now
		}
		req.UpdatedAt = now
		if err := req.Validate(systems); err != nil {
			return "", err
		}
		path, err := st.SaveReq(req)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s req %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
			resolveAction(existed), req.ID, req.Title, st.RelPath(path), req.ID), nil

	case model.TypeSystem:
		var sys model.System
		if err := yaml.Unmarshal(data, &sys); err != nil {
			return "", fmt.Errorf("parse system YAML: %w", err)
		}
		if sys.ID == "" && ao.AllowGenerateID {
			id, err := model.GenerateID(model.TypeSystem, now, ao.Rand)
			if err != nil {
				return "", err
			}
			sys.ID = id
		}
		existed := false
		if existing, err := st.LoadSystem(sys.ID); err == nil {
			existed = true
			if sys.Status == "" {
				sys.Status = existing.Status
			}
			if sys.CreatedAt.IsZero() {
				sys.CreatedAt = existing.CreatedAt
			}
		}
		if ao.ApplyDefaults && sys.Status == "" {
			sys.Status = model.SystemStatusActive
		}
		if sys.CreatedAt.IsZero() {
			sys.CreatedAt = now
		}
		sys.UpdatedAt = now
		if err := sys.Validate(); err != nil {
			return "", err
		}
		path, err := st.SaveSystem(sys)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s system %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
			resolveAction(existed), sys.ID, sys.Title, st.RelPath(path), sys.Slug), nil

	default:
		return "", fmt.Errorf("unsupported or missing entity type %q", header.Type)
	}
}
