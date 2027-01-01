package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/favetelinguis/keel/internal/graph"
	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func newUpdateCommand(opts Options) *cobra.Command {
	var (
		// Issue flags
		status         string
		triage         string
		claim          bool
		unclaim        bool
		actor          string
		checkAC        []string
		comment        string
		addLabels      []string
		rmLabels       []string
		parent         string
		blockBy        []string
		discoveredFrom string
		duplicates     string
		causedBy       string

		// Shared flags
		members []string
		title   string

		// ADR flags
		decision     string
		options      []string
		consequences []string
		supersedes   []string
		sources      []string
		accept       bool

		// Requirement flags
		flow, must, dont []string

		// System and Requirement flags
		summary   string
		scope     []string
		dependsOn []string
	)

	cmd := &cobra.Command{
		Use:   "update <id|slug>",
		Short: "Update an Issue, System, Requirement, or draft ADR",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(opts.WorkDir)
			if err != nil {
				return failErr(opts, 1, err)
			}
			systems, err := st.SystemSlugs()
			if err != nil {
				return failErr(opts, 1, err)
			}
			idx, err := index.Open(st)
			if err != nil {
				return failErr(opts, 1, err)
			}
			defer func() { _ = idx.Close() }()

			row, err := idx.Resolve(strings.TrimSpace(args[0]))
			if err != nil {
				return failErr(opts, 1, err)
			}
			if unclaim && row.Type != string(model.TypeIssue) {
				return failErr(opts, 2, errors.New("--unclaim applies to issues only"))
			}

			if row.Type != string(model.TypeReq) {
				for _, flag := range []string{"flow", "must", "dont"} {
					if cmd.Flags().Changed(flag) {
						return failErr(opts, 2, fmt.Errorf("--%s applies to Requirements only", flag))
					}
				}
			}
			now := opts.Clock().UTC().Truncate(time.Second)

			switch row.Type {
			case string(model.TypeIssue):
				pol, err := st.LoadPolicy()
				if err != nil {
					return failErr(opts, 1, err)
				}
				iss, err := st.LoadIssue(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}

				if unclaim {
					if claim || cmd.Flags().Changed("status") {
						return failErr(opts, 2, errors.New("--unclaim cannot be combined with --claim or --status"))
					}
					if iss.Status == "closed" {
						return failErr(opts, 2, errors.New("--unclaim cannot reopen a closed issue"))
					}
					iss.Status = "open"
					iss.Assignee = ""
				}
				if claim {
					if strings.TrimSpace(actor) == "" {
						return failErr(opts, 2, errors.New("--claim requires --actor <name>"))
					}
					iss.Status = "in_progress"
					iss.Assignee = strings.TrimSpace(actor)
				}
				if cmd.Flags().Changed("status") {
					iss.Status = strings.TrimSpace(status)
				}
				if cmd.Flags().Changed("triage") {
					iss.Triage = strings.TrimSpace(triage)
				}
				if cmd.Flags().Changed("system") {
					iss.Systems = members
					if len(members) == 1 && members[0] == "" {
						iss.Systems = nil
					}
				}
				for _, lbl := range cleanStrings(addLabels) {
					if !slices.Contains(iss.Labels, lbl) {
						iss.Labels = append(iss.Labels, lbl)
					}
				}
				for _, lbl := range cleanStrings(rmLabels) {
					iss.Labels = slices.DeleteFunc(iss.Labels, func(s string) bool { return s == lbl })
				}
				if cmd.Flags().Changed("parent") {
					iss.Parent = strings.TrimSpace(parent)
				}
				for _, b := range cleanStrings(blockBy) {
					if !slices.Contains(iss.BlockedBy, b) {
						iss.BlockedBy = append(iss.BlockedBy, b)
					}
				}

				if err := setWriteOnce(&iss.DiscoveredFrom, discoveredFrom, "discovered_from"); err != nil {
					return failErr(opts, 1, err)
				}
				if err := setWriteOnce(&iss.Duplicates, duplicates, "duplicates"); err != nil {
					return failErr(opts, 1, err)
				}
				if err := setWriteOnce(&iss.CausedBy, causedBy, "caused_by"); err != nil {
					return failErr(opts, 1, err)
				}

				if len(checkAC) > 0 {
					if err := applyCheckAC(&iss, checkAC); err != nil {
						return failErr(opts, 1, err)
					}
				}

				if cmd.Flags().Changed("comment") {
					body := strings.TrimSpace(comment)
					if body == "" {
						return failErr(opts, 1, errors.New("comment text cannot be empty"))
					}
					iss.Comments = append(iss.Comments, model.Comment{
						Author:    strings.TrimSpace(actor),
						Body:      body,
						CreatedAt: now,
					})
				}

				iss.UpdatedAt = now
				if err := iss.Validate(systems, pol); err != nil {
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

				_, _ = fmt.Fprintf(opts.Stdout, "Updated issue %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
					iss.ID, iss.Title, st.RelPath(path), iss.ID)
				return nil

			case string(model.TypeADR):
				adr, err := st.LoadADR(row.ID)
				if err != nil {
					return failErr(opts, 1, fmt.Errorf("load adr %s: %w", row.ID, err))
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
					if len(members) != 1 {
						return failErr(opts, 2, errors.New("ADR update accepts only one --system"))
					}
					adr.System = strings.TrimSpace(members[0])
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

				if err := adr.Validate(systems); err != nil {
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

			case string(model.TypeReq):
				var unsupported []string
				cmd.Flags().Visit(func(f *pflag.Flag) {
					if !slices.Contains([]string{"title", "system", "status", "summary", "flow", "must", "dont"}, f.Name) {
						unsupported = append(unsupported, "--"+f.Name)
					}
				})
				if len(unsupported) > 0 {
					return failErr(opts, 2, fmt.Errorf("flag(s) not applicable to a Requirement: %s", strings.Join(unsupported, ", ")))
				}
				req, err := st.LoadReq(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				if cmd.Flags().Changed("title") {
					req.Title = strings.TrimSpace(title)
				}
				if cmd.Flags().Changed("system") {
					req.Systems = members
				}
				if cmd.Flags().Changed("status") {
					req.Status = model.ReqStatus(strings.TrimSpace(status))
				}
				if cmd.Flags().Changed("summary") {
					req.Summary = strings.TrimSpace(summary)
				}
				if cmd.Flags().Changed("flow") {
					req.Flow = cleanStrings(flow)
				}
				if cmd.Flags().Changed("must") {
					req.Must = cleanStrings(must)
				}
				if cmd.Flags().Changed("dont") {
					req.Dont = cleanStrings(dont)
				}
				req.UpdatedAt = now
				if err := req.Validate(systems); err != nil {
					return failErr(opts, 1, err)
				}
				path, err := st.SaveReq(req)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Updated req %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
					req.ID, req.Title, st.RelPath(path), req.ID)
				return nil

			case string(model.TypeSystem):
				sys, err := st.LoadSystem(row.ID)
				if err != nil {
					return failErr(opts, 1, err)
				}
				var unsupported []string
				cmd.Flags().Visit(func(f *pflag.Flag) {
					if !slices.Contains([]string{"title", "status", "summary", "scope", "depends-on"}, f.Name) {
						unsupported = append(unsupported, "--"+f.Name)
					}
				})
				if len(unsupported) > 0 {
					return failErr(opts, 2, fmt.Errorf("flag(s) not applicable to a System: %s", strings.Join(unsupported, ", ")))
				}
				if cmd.Flags().Changed("title") {
					sys.Title = strings.TrimSpace(title)
				}
				if cmd.Flags().Changed("status") {
					sys.Status = model.SystemStatus(strings.TrimSpace(status))
				}
				if cmd.Flags().Changed("summary") {
					sys.Summary = strings.TrimSpace(summary)
				}
				if cmd.Flags().Changed("scope") {
					sys.Scope = scope
					if len(scope) == 1 && scope[0] == "" {
						sys.Scope = nil
					}
				}
				if cmd.Flags().Changed("depends-on") {
					deps, err := parseDependencies(cleanStrings(dependsOn))
					if err != nil {
						return failErr(opts, 2, err)
					}
					sys.DependsOn = deps
				}
				sys.UpdatedAt = now
				path, err := saveSystem(st, sys)
				if err != nil {
					return failErr(opts, 1, err)
				}
				_, _ = fmt.Fprintf(opts.Stdout, "Updated system %s (%s) at %s\nNEXT: run `keel show %s` to inspect.\n",
					sys.ID, sys.Slug, st.RelPath(path), sys.Slug)
				return nil

			default:
				return failErr(opts, 1, fmt.Errorf("update does not support this record type (got %s %s)", row.Type, row.ID))
			}
		},
	}

	// Issue flags
	cmd.Flags().StringVar(&status, "status", "", "set status (issue: open, in_progress, closed; req/system: active, deprecated)")
	cmd.Flags().StringVar(&triage, "triage", "", "set triage state (needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix)")
	cmd.Flags().BoolVar(&claim, "claim", false, "claim issue (sets status: in_progress and assignee; requires --actor)")
	cmd.Flags().BoolVar(&unclaim, "unclaim", false, "release an open or in-progress issue (clears assignee and sets status: open)")
	cmd.Flags().StringVar(&actor, "actor", "", "actor name for --claim or --comment")
	cmd.Flags().StringSliceVar(&checkAC, "check-ac", nil, "mark acceptance criteria done by 1-based index or substring (repeatable or comma-separated)")
	cmd.Flags().StringVar(&comment, "comment", "", "append a timestamped comment")
	cmd.Flags().StringSliceVar(&addLabels, "add-label", nil, "add label(s)")
	cmd.Flags().StringSliceVar(&rmLabels, "rm-label", nil, "remove label(s)")
	cmd.Flags().StringVar(&parent, "parent", "", "set parent issue ID")
	cmd.Flags().StringSliceVar(&blockBy, "block-by", nil, "add blocking issue ID(s)")
	cmd.Flags().StringVar(&discoveredFrom, "discovered-from", "", "set write-once discovered_from issue ID")
	cmd.Flags().StringVar(&duplicates, "duplicates", "", "set write-once duplicates issue ID")
	cmd.Flags().StringVar(&causedBy, "caused-by", "", "set write-once caused_by issue ID")

	// ADR flags
	cmd.Flags().StringVar(&title, "title", "", "updated ADR, Requirement or System title")
	cmd.Flags().StringVarP(&decision, "decision", "d", "", "updated ADR decision (<=1200 chars)")
	cmd.Flags().StringArrayVar(&members, "system", nil, "replace declared System membership (repeatable for Issues and Requirements); use --system '' to clear an Issue")
	cmd.Flags().StringArrayVar(&options, "option", nil, "replace considered options ('name:rationale', repeatable)")
	cmd.Flags().StringArrayVar(&consequences, "consequence", nil, "replace consequences (repeatable)")
	cmd.Flags().StringSliceVar(&supersedes, "supersedes", nil, "replace superseded ADR ID(s)")
	cmd.Flags().StringArrayVar(&sources, "source", nil, "replace inline sources ('url' or 'url|note', repeatable)")
	cmd.Flags().BoolVar(&accept, "accept", false, "validate, transition draft ADR to accepted, and embed SHA-256 seal")

	// Requirement flags
	cmd.Flags().StringArrayVar(&flow, "flow", nil, "replace Requirement flow (repeatable); pass an empty value to clear")
	cmd.Flags().StringArrayVar(&must, "must", nil, "replace Requirement must rules (repeatable); pass an empty value to clear")
	cmd.Flags().StringArrayVar(&dont, "dont", nil, "replace Requirement dont rules (repeatable); pass an empty value to clear")

	// System and Requirement flags
	cmd.Flags().StringVar(&summary, "summary", "", "updated summary (System <=200 chars; Requirement <=400 chars)")
	cmd.Flags().StringArrayVar(&scope, "scope", nil, "replace System scope[] (repeatable); use --scope '' to clear")
	cmd.Flags().StringArrayVar(&dependsOn, "depends-on", nil, "replace System depends_on[] ('slug|contract', repeatable)")
	return cmd
}

func setWriteOnce(target *string, incoming, field string) error {
	val := strings.TrimSpace(incoming)
	if val == "" {
		return nil
	}
	if *target != "" && *target != val {
		return fmt.Errorf("%s is write-once (already set to %s; cannot overwrite with %s)", field, *target, val)
	}
	*target = val
	return nil
}

func applyCheckAC(iss *model.Issue, selectors []string) error {
	if len(iss.AcceptanceCriteria) == 0 {
		return errors.New("issue has no acceptance criteria to check")
	}
	for _, raw := range cleanStrings(selectors) {
		if idx, err := strconv.Atoi(raw); err == nil {
			if idx < 1 || idx > len(iss.AcceptanceCriteria) {
				return fmt.Errorf("acceptance criterion index %d out of range (1..%d)", idx, len(iss.AcceptanceCriteria))
			}
			iss.AcceptanceCriteria[idx-1].Done = true
			continue
		}
		needle := strings.ToLower(raw)
		matched := false
		for i := range iss.AcceptanceCriteria {
			if strings.Contains(strings.ToLower(iss.AcceptanceCriteria[i].Text), needle) {
				iss.AcceptanceCriteria[i].Done = true
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("no acceptance criterion matches %q", raw)
		}
	}
	return nil
}
