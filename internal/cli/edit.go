package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/graph"
	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func newEditCommand(opts Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "edit <id-or-term-name>",
		Short: "Edit a record in $EDITOR with visudo-style validation",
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
			row, err := idx.Resolve(args[0])
			_ = idx.Close()
			if err != nil {
				return failErr(opts, 1, err)
			}

			entityType := model.EntityType(row.Type)
			initial, err := loadCanonicalForEdit(st, entityType, row.ID)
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

			saved, summary, err := runValidatedEditorLoop(opts, "keel-edit-"+row.ID+"-*.yaml", initial, func(edited []byte) (string, error) {
				return validateAndSaveEdited(st, cfg, pol, opts.Clock().UTC().Truncate(time.Second), entityType, row.ID, "Updated", edited)
			})
			if err != nil {
				return failErr(opts, 1, err)
			}
			if !saved {
				_, _ = fmt.Fprintf(opts.Stdout, "No changes made to %s.\n", row.ID)
				return nil
			}
			_, _ = fmt.Fprint(opts.Stdout, summary)
			return nil
		},
	}
	return cmd
}

func loadCanonicalForEdit(st *store.Store, entityType model.EntityType, id string) ([]byte, error) {
	switch entityType {
	case model.TypeTerm:
		rec, err := st.LoadTerm(id)
		if err != nil {
			return nil, err
		}
		return model.MarshalCanonicalYAML(rec)
	case model.TypeIssue:
		rec, err := st.LoadIssue(id)
		if err != nil {
			return nil, err
		}
		return model.MarshalCanonicalYAML(rec)
	case model.TypeADR:
		rec, err := st.LoadADR(id)
		if err != nil {
			return nil, err
		}
		if rec.Status == model.ADRStatusAccepted {
			return nil, &store.AcceptedADRImmutableError{ID: rec.ID}
		}
		return model.MarshalCanonicalYAML(rec)
	case model.TypeReq:
		rec, err := st.LoadReq(id)
		if err != nil {
			return nil, err
		}
		return model.MarshalCanonicalYAML(rec)
	default:
		return nil, fmt.Errorf("unsupported entity type %q", entityType)
	}
}

func runNewWithEditor(opts Options, entityType model.EntityType, starter []byte) error {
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

	saved, summary, err := runValidatedEditorLoop(opts, "keel-new-"+string(entityType)+"-*.yaml", starter, func(edited []byte) (string, error) {
		return validateAndSaveEdited(st, cfg, pol, opts.Clock().UTC().Truncate(time.Second), entityType, "", "Created", edited)
	})
	if err != nil {
		return failErr(opts, 1, err)
	}
	if !saved {
		_, _ = fmt.Fprintf(opts.Stdout, "Cancelled creating %s (no changes).\n", entityType)
		return nil
	}
	_, _ = fmt.Fprint(opts.Stdout, summary)
	return nil
}

func validateAndSaveEdited(
	st *store.Store,
	cfg model.Config,
	pol model.Policy,
	now time.Time,
	expectedType model.EntityType,
	expectedID string,
	action string,
	data []byte,
) (string, error) {
	var header struct {
		ID   string `yaml:"id"`
		Type string `yaml:"type"`
	}
	if err := yaml.Unmarshal(data, &header); err != nil {
		return "", fmt.Errorf("parse YAML: %w", err)
	}
	if header.Type != string(expectedType) {
		return "", fmt.Errorf("cannot change entity type from %q to %q", expectedType, header.Type)
	}
	if expectedID != "" && header.ID != expectedID {
		return "", fmt.Errorf("cannot change record id from %q to %q", expectedID, header.ID)
	}

	switch expectedType {
	case model.TypeTerm:
		var term model.Term
		if err := yaml.Unmarshal(data, &term); err != nil {
			return "", fmt.Errorf("parse term YAML: %w", err)
		}
		if existing, err := st.LoadTerm(term.ID); err == nil && term.CreatedAt.IsZero() {
			term.CreatedAt = existing.CreatedAt
		}
		if term.CreatedAt.IsZero() {
			term.CreatedAt = now
		}
		term.UpdatedAt = now
		if err := term.Validate(cfg); err != nil {
			return "", err
		}
		path, err := st.SaveTerm(term)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s term %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
			action, term.ID, term.Name, st.RelPath(path), term.ID), nil

	case model.TypeIssue:
		var iss model.Issue
		if err := yaml.Unmarshal(data, &iss); err != nil {
			return "", fmt.Errorf("parse issue YAML: %w", err)
		}
		if existing, err := st.LoadIssue(iss.ID); err == nil && iss.CreatedAt.IsZero() {
			iss.CreatedAt = existing.CreatedAt
		}
		if iss.CreatedAt.IsZero() {
			iss.CreatedAt = now
		}
		iss.UpdatedAt = now
		if err := iss.Validate(cfg, pol); err != nil {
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
			action, iss.ID, iss.Title, st.RelPath(path), iss.ID), nil

	case model.TypeADR:
		var adr model.ADR
		if err := yaml.Unmarshal(data, &adr); err != nil {
			return "", fmt.Errorf("parse adr YAML: %w", err)
		}
		if existing, err := st.LoadADR(adr.ID); err == nil {
			if existing.Status == model.ADRStatusAccepted {
				return "", &store.AcceptedADRImmutableError{ID: adr.ID}
			}
			if adr.CreatedAt.IsZero() {
				adr.CreatedAt = existing.CreatedAt
			}
		}
		if adr.Status == model.ADRStatusAccepted {
			return "", fmt.Errorf("cannot set status: accepted via edit; run `keel update %s --accept` to validate and seal the ADR", adr.ID)
		}
		if adr.CreatedAt.IsZero() {
			adr.CreatedAt = now
		}
		adr.UpdatedAt = now
		if err := adr.Validate(cfg); err != nil {
			return "", err
		}
		path, err := st.SaveADR(adr)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s adr %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel update %s --accept` when ready to seal.\n",
			action, adr.ID, adr.Title, st.RelPath(path), adr.ID, adr.ID), nil

	case model.TypeReq:
		var req model.Requirement
		if err := yaml.Unmarshal(data, &req); err != nil {
			return "", fmt.Errorf("parse req YAML: %w", err)
		}
		if existing, err := st.LoadReq(req.ID); err == nil && req.CreatedAt.IsZero() {
			req.CreatedAt = existing.CreatedAt
		}
		if req.CreatedAt.IsZero() {
			req.CreatedAt = now
		}
		req.UpdatedAt = now
		if err := req.Validate(cfg); err != nil {
			return "", err
		}
		path, err := st.SaveReq(req)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s req %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
			action, req.ID, req.Title, st.RelPath(path), req.ID), nil

	default:
		return "", fmt.Errorf("unsupported entity type %q", expectedType)
	}
}

func runValidatedEditorLoop(
	opts Options,
	tempPattern string,
	initial []byte,
	validateAndSave func(edited []byte) (string, error),
) (bool, string, error) {
	editorCmd := resolveEditor(opts.Env)
	if editorCmd == "" {
		return false, "", errors.New("no editor configured (set $EDITOR or $VISUAL)")
	}

	tmpFile, err := os.CreateTemp("", tempPattern)
	if err != nil {
		return false, "", fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := tmpFile.Write(initial); err != nil {
		_ = tmpFile.Close()
		return false, "", fmt.Errorf("write temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return false, "", fmt.Errorf("close temp file: %w", err)
	}

	stdinReader := bufio.NewReader(opts.Stdin)

	for {
		if err := invokeEditor(opts, editorCmd, tmpPath); err != nil {
			return false, "", err
		}

		edited, err := os.ReadFile(tmpPath)
		if err != nil {
			return false, "", fmt.Errorf("read edited file: %w", err)
		}

		if bytes.Equal(edited, initial) || len(bytes.TrimSpace(edited)) == 0 {
			return false, "", nil
		}

		summary, err := validateAndSave(edited)
		if err == nil {
			return true, summary, nil
		}

		_, _ = fmt.Fprintf(opts.Stderr, "validation error: %v\n", err)
		_, _ = fmt.Fprintf(opts.Stderr, "Re-edit or abort? [e/a]: ")

		line, readErr := stdinReader.ReadString('\n')
		choice := strings.ToLower(strings.TrimSpace(line))
		if choice == "e" || choice == "edit" || choice == "y" || choice == "yes" || choice == "r" || choice == "retry" {
			continue
		}
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return false, "", fmt.Errorf("validation failed (aborted): %w", err)
		}
		return false, "", fmt.Errorf("aborted without modifying store: %w", err)
	}
}

func resolveEditor(env []string) string {
	lookup := func(key string) string {
		if len(env) > 0 {
			prefix := key + "="
			var found string
			for _, kv := range env {
				if strings.HasPrefix(kv, prefix) {
					found = strings.TrimPrefix(kv, prefix)
				}
			}
			return strings.TrimSpace(found)
		}
		return strings.TrimSpace(os.Getenv(key))
	}
	if ed := lookup("EDITOR"); ed != "" {
		return ed
	}
	if vis := lookup("VISUAL"); vis != "" {
		return vis
	}
	return "vi"
}

func invokeEditor(opts Options, editorCmd, filePath string) error {
	parts := strings.Fields(editorCmd)
	if len(parts) == 0 {
		return errors.New("empty $EDITOR command")
	}
	args := append(parts[1:], filePath)
	cmd := exec.Command(parts[0], args...)
	cmd.Dir = opts.WorkDir
	if len(opts.Env) > 0 {
		cmd.Env = opts.Env
	}
	// Only attach real OS files to the editor subprocess so non-file test readers
	// (e.g. strings.Reader for re-edit/abort prompts) are not drained by exec.Cmd.
	if f, ok := opts.Stdin.(*os.File); ok {
		cmd.Stdin = f
	}
	if f, ok := opts.Stdout.(*os.File); ok {
		cmd.Stdout = f
	}
	if f, ok := opts.Stderr.(*os.File); ok {
		cmd.Stderr = f
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor %q exited with error: %w", editorCmd, err)
	}
	return nil
}
