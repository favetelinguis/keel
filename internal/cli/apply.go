package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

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
			default:
				return failErr(opts, 1, fmt.Errorf("unsupported or missing entity type %q", header.Type))
			}
		},
	}

	cmd.Flags().StringVarP(&filePath, "file", "f", "", "YAML file path or '-' for stdin")
	return cmd
}
