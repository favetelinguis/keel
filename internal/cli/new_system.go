package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

var nonSlugRun = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(title string) string {
	return strings.Trim(nonSlugRun.ReplaceAllString(strings.ToLower(title), "-"), "-")
}

func parseDependencies(raw []string) ([]model.Dependency, error) {
	var out []model.Dependency
	for _, item := range raw {
		slug, contract, ok := strings.Cut(item, "|")
		if !ok || strings.TrimSpace(slug) == "" || strings.TrimSpace(contract) == "" {
			return nil, fmt.Errorf("invalid --depends-on %q: expected 'slug|contract'", item)
		}
		out = append(out, model.Dependency{System: strings.TrimSpace(slug), Contract: strings.TrimSpace(contract)})
	}
	return out, nil
}

func newNewSystemCommand(opts Options) *cobra.Command {
	var (
		slug, summary, status string
		scope, dependsOn      []string
		template, editFlag    bool
	)

	cmd := &cobra.Command{
		Use:   "system [title]",
		Short: "Create a new System (bounded context with scope and contracts)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := opts.Clock().UTC().Truncate(time.Second)
			title := ""
			if len(args) > 0 {
				title = strings.TrimSpace(args[0])
			}
			deps, err := parseDependencies(dependsOn)
			if err != nil {
				return failErr(opts, 2, err)
			}
			id, err := model.GenerateID(model.TypeSystem, now, opts.Rand)
			if err != nil {
				return failErr(opts, 1, err)
			}
			sys := model.System{
				ID:        id,
				Type:      string(model.TypeSystem),
				Slug:      strings.TrimSpace(slug),
				Title:     title,
				Status:    model.SystemStatus(strings.TrimSpace(status)),
				Summary:   strings.TrimSpace(summary),
				Scope:     cleanStrings(scope),
				DependsOn: deps,
				CreatedAt: now,
				UpdatedAt: now,
			}

			if template || editFlag {
				if sys.Title == "" {
					sys.Title = "Example System"
				}
				if sys.Slug == "" {
					sys.Slug = slugify(sys.Title)
				}
				if sys.Summary == "" {
					sys.Summary = "One-line ownership summary (<=200 chars)."
				}
				if len(sys.Scope) == 0 {
					sys.Scope = []string{"path/to/dir/**"}
				}
				if len(sys.DependsOn) == 0 {
					sys.DependsOn = []model.Dependency{{System: "other-system", Contract: "What this System relies on (<=160 chars)"}}
				}
				data, err := model.MarshalCanonicalYAML(sys)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if editFlag {
					return runNewWithEditor(opts, model.TypeSystem, data)
				}
				_, _ = opts.Stdout.Write(data)
				return nil
			}

			if title == "" {
				return failErr(opts, 2, errors.New("system title is required (or pass --template)"))
			}
			if sys.Slug == "" {
				sys.Slug = slugify(title)
			}
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			if err := sys.Validate(); err != nil {
				return failErr(opts, 1, err)
			}
			path, err := st.SaveSystem(sys)
			if err != nil {
				return failErr(opts, 1, err)
			}
			_, _ = fmt.Fprintf(opts.Stdout, "Created system %s (%s) at %s\nNEXT: run `keel show %s` to inspect or `keel context --map` to view the topology.\n",
				sys.ID, sys.Slug, st.RelPath(path), sys.Slug)
			return nil
		},
	}

	cmd.Flags().StringVar(&slug, "slug", "", "unique kebab-case slug (defaults to the slugified title)")
	cmd.Flags().StringVar(&summary, "summary", "", "one-line ownership summary (<=200 chars)")
	cmd.Flags().StringVar(&status, "status", string(model.SystemStatusActive), "system status (active, deprecated)")
	cmd.Flags().StringArrayVar(&scope, "scope", nil, "owned file, directory, glob, or submodule (repeatable)")
	cmd.Flags().StringArrayVar(&dependsOn, "depends-on", nil, "dependency edge in 'slug|contract' format (repeatable)")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter System YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter System YAML template in $EDITOR and validate on save")
	return cmd
}
