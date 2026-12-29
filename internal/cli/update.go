package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func newUpdateCommand(opts Options) *cobra.Command {
	var (
		title        string
		decision     string
		system       string
		options      []string
		consequences []string
		supersedes   []string
		sources      []string
		accept       bool
	)

	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Update a record (or accept and seal a draft ADR)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			cfg, err := st.LoadConfig()
			if err != nil {
				return failErr(opts, 1, err)
			}
			now := opts.Clock().UTC().Truncate(time.Second)

			if !strings.HasPrefix(id, "ADR-") {
				return failErr(opts, 1, fmt.Errorf("update currently supports ADR records (got %q)", id))
			}

			adr, err := st.LoadADR(id)
			if err != nil {
				return failErr(opts, 1, fmt.Errorf("load adr %s: %w", id, err))
			}
			if adr.Status == model.ADRStatusAccepted {
				return failErr(opts, 1, &store.AcceptedADRImmutableError{ID: adr.ID})
			}

			if cmd.Flags().Changed("title") {
				adr.Title = strings.TrimSpace(title)
			}
			if cmd.Flags().Changed("decision") {
				adr.Decision = strings.TrimSpace(decision)
			}
			if cmd.Flags().Changed("system") {
				adr.System = strings.TrimSpace(system)
			}
			if cmd.Flags().Changed("option") {
				parsedOpts, err := parseADROptions(options)
				if err != nil {
					return failErr(opts, 2, err)
				}
				adr.Options = parsedOpts
			}
			if cmd.Flags().Changed("consequence") {
				adr.Consequences = cleanStrings(consequences)
			}
			if cmd.Flags().Changed("supersedes") {
				adr.Supersedes = cleanStrings(supersedes)
			}
			if cmd.Flags().Changed("source") {
				parsedSources, err := parseSources(sources)
				if err != nil {
					return failErr(opts, 2, err)
				}
				adr.Sources = parsedSources
			}

			adr.UpdatedAt = now

			if accept {
				adr.Status = model.ADRStatusAccepted
				acc := now
				adr.AcceptedAt = &acc
				seal, err := adr.ComputeSeal()
				if err != nil {
					return failErr(opts, 1, err)
				}
				adr.Seal = seal
			}

			if err := adr.Validate(cfg); err != nil {
				return failErr(opts, 1, err)
			}

			path, err := st.SaveADR(adr)
			if err != nil {
				return failErr(opts, 1, err)
			}

			if accept {
				_, _ = fmt.Fprintf(opts.Stdout, "Accepted and sealed adr %s (%s) at %s\nSeal: %s\nNEXT: run `keel show %s` to inspect.\n",
					adr.ID, adr.Title, st.RelPath(path), adr.Seal, adr.ID)
				return nil
			}
			_, _ = fmt.Fprintf(opts.Stdout, "Updated adr %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel update %s --accept` to seal.\n",
				adr.ID, adr.Title, st.RelPath(path), adr.ID, adr.ID)
			return nil
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "updated ADR title")
	cmd.Flags().StringVarP(&decision, "decision", "d", "", "updated ADR decision (<=1200 chars)")
	cmd.Flags().StringVar(&system, "system", "", "updated declared system")
	cmd.Flags().StringArrayVar(&options, "option", nil, "replace considered options ('name:rationale', repeatable)")
	cmd.Flags().StringArrayVar(&consequences, "consequence", nil, "replace consequences (repeatable)")
	cmd.Flags().StringSliceVar(&supersedes, "supersedes", nil, "replace superseded ADR ID(s)")
	cmd.Flags().StringArrayVar(&sources, "source", nil, "replace inline sources ('url' or 'url|note', repeatable)")
	cmd.Flags().BoolVar(&accept, "accept", false, "validate, transition draft ADR to accepted, and embed SHA-256 seal")
	return cmd
}
