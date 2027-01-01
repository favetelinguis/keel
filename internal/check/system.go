package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func checkSystems(st *store.Store, ls *loadedStore, pol model.Policy, report *Report) error {
	var tree RepoTree
	if slices.ContainsFunc(ls.systems, func(l loadedSystem) bool { return len(l.system.Scope) > 0 }) {
		var err error
		tree, err = ScanRepoTree(st.RootDir())
		if err != nil {
			return err
		}
	}

	bySlug := make(map[string]model.System, len(ls.systems))
	for _, l := range ls.systems {
		bySlug[l.system.Slug] = l.system
	}

	var active []loadedSystem
	for _, l := range ls.systems {
		sys := l.system
		for _, g := range sys.Scope {
			if err := tree.ValidateScope(g); err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "system_scope_invalid",
					ID:       sys.ID,
					Path:     l.path,
					Message:  err.Error(),
					Hint:     fmt.Sprintf("run `keel update %s --scope <path>` to replace scope or `keel update %s --scope ''` to clear it", sys.Slug, sys.Slug),
				})
			}
		}
		for _, d := range sys.DependsOn {
			if _, ok := bySlug[d.System]; !ok {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "dangling_edge",
					ID:       sys.ID,
					Path:     l.path,
					Message:  fmt.Sprintf("depends_on references unknown system %q", d.System),
					Hint:     "remove or update depends_on in " + l.path,
				})
			}
		}
		if sys.Status == model.SystemStatusActive {
			active = append(active, l)
		}
	}

	if sev, on := parsePolicySeverity(pol.Check.SystemCycle, SeverityWarn); on {
		checkSystemCycles(active, sev, report)
	}
	if sev, on := parsePolicySeverity(pol.Check.SystemScopeOverlap, SeverityWarn); on {
		checkSystemOverlap(tree, active, sev, report)
	}
	checkDeprecatedSystemRefs(ls, bySlug, report)
	return nil
}

func checkSystemCycles(active []loadedSystem, sev Severity, report *Report) {
	bySlug := make(map[string]loadedSystem, len(active))
	for _, l := range active {
		bySlug[l.system.Slug] = l
	}
	const visiting, done = 1, 2
	state := make(map[string]int)
	var stack []string
	var visit func(slug string)
	visit = func(slug string) {
		state[slug] = visiting
		stack = append(stack, slug)
		for _, d := range bySlug[slug].system.DependsOn {
			if _, ok := bySlug[d.System]; !ok || d.System == slug {
				continue
			}
			switch state[d.System] {
			case 0:
				visit(d.System)
			case visiting:
				cycle := append(slices.Clone(stack[slices.Index(stack, d.System):]), d.System)
				report.Add(Diagnostic{
					Severity: sev,
					Rule:     "system_cycle",
					ID:       bySlug[slug].system.ID,
					Path:     bySlug[slug].path,
					Message:  "system dependency cycle: " + strings.Join(cycle, " -> "),
					Hint:     "break the cycle in depends_on or set policy check.system_cycle",
				})
			}
		}
		stack = stack[:len(stack)-1]
		state[slug] = done
	}
	for _, l := range active {
		if state[l.system.Slug] == 0 {
			visit(l.system.Slug)
		}
	}
}

func checkSystemOverlap(tree RepoTree, active []loadedSystem, sev Severity, report *Report) {
	owners := make(map[string][]int)
	for i, l := range active {
		for _, p := range tree.Covered(l.system.Scope) {
			owners[p] = append(owners[p], i)
		}
	}
	type pair struct{ a, b int }
	shared := make(map[pair][]string)
	for p, idx := range owners {
		for i := range idx {
			for _, j := range idx[i+1:] {
				shared[pair{idx[i], j}] = append(shared[pair{idx[i], j}], p)
			}
		}
	}
	for k, paths := range shared {
		slices.Sort(paths)
		a, b := active[k.a], active[k.b]
		report.Add(Diagnostic{
			Severity: sev,
			Rule:     "system_scope_overlap",
			ID:       a.system.ID,
			Path:     a.path,
			Message:  fmt.Sprintf("systems %q and %q both cover %d path(s), e.g. %s", a.system.Slug, b.system.Slug, len(paths), paths[0]),
			Hint:     "narrow one scope[] or set policy check.system_scope_overlap",
		})
	}
}

// checkDeprecatedSystemRefs warns on live records that name deprecated Systems.
func checkDeprecatedSystemRefs(ls *loadedStore, bySlug map[string]model.System, report *Report) {
	warn := func(id, path, slug string) {
		if sys, ok := bySlug[slug]; ok && sys.Status == model.SystemStatusDeprecated {
			report.Add(Diagnostic{
				Severity: SeverityWarn,
				Rule:     "deprecated_system_ref",
				ID:       id,
				Path:     path,
				Message:  fmt.Sprintf("%s references deprecated system %q", id, slug),
				Hint:     "move the record to an active System in " + path,
			})
		}
	}
	for _, l := range ls.issues {
		if l.issue.Status != "closed" {
			for _, slug := range l.issue.Systems {
				warn(l.issue.ID, l.path, slug)
			}
		}
	}
	for _, l := range ls.adrs {
		for _, slug := range l.adr.Systems {
			warn(l.adr.ID, l.path, slug)
		}
	}
	for _, l := range ls.reqs {
		if l.req.Status == model.ReqStatusActive {
			for _, slug := range l.req.Systems {
				warn(l.req.ID, l.path, slug)
			}
		}
	}
}
