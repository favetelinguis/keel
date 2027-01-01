package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel/internal/check"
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

// saveSystem checks local invariants before writing. Cross-record topology is checked by keel check.
func saveSystem(st *store.Store, sys model.System) (string, error) {
	if err := sys.Validate(); err != nil {
		return "", err
	}
	if len(sys.Scope) > 0 {
		tree, err := check.ScanRepoTree(st.RootDir())
		if err != nil {
			return "", fmt.Errorf("scan repository for System scope: %w", err)
		}
		for _, pattern := range sys.Scope {
			if err := tree.ValidateScope(pattern); err != nil {
				return "", err
			}
		}
	}
	return st.SaveSystem(sys)
}

func newNewSystemCommand(opts Options) *cobra.Command {
	var (
		slug, summary, status string
		scope, dependsOn      []string
		template, editFlag    bool
	)

	cmd := &cobra.Command{
		Use:   "system [title]",
		Short: "Create a System with optional navigation scope and directed contracts",
		Long:  "Create a System to describe ownership before code exists. Omit scope until real files, directories, or submodules exist; .git and .keel are excluded.",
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
				Scope:     scope,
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
				data, err := model.MarshalCanonicalYAML(sys)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if len(sys.Scope) == 0 {
					data = append(data, "# Optional: add real paths as implementation appears (.git and .keel are excluded).\n# scope: [path/to/dir/**]\n"...)
				}
				if len(sys.DependsOn) == 0 {
					data = append(data, "# Optional: declare each contract from consumer to provider.\n# depends_on:\n#   - system: provider-slug\n#     contract: What this System relies on\n"...)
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
			path, err := saveSystem(st, sys)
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
	cmd.Flags().StringArrayVar(&scope, "scope", nil, "optional repository file, directory, glob (*, ?, **), or submodule (repeatable)")
	cmd.Flags().StringArrayVar(&dependsOn, "depends-on", nil, "dependency edge in 'slug|contract' format (repeatable)")
	cmd.Flags().BoolVar(&template, "template", false, "print a starter System YAML document to stdout without writing")
	cmd.Flags().BoolVar(&editFlag, "edit", false, "open a starter System YAML template in $EDITOR and validate on save")
	return cmd
}
