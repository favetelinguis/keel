package check

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

// AffectedRequirement is one affected record: an active Requirement or System.
type AffectedRequirement struct {
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	Status       string   `json:"status"`
	Meta         string   `json:"meta"`
	System       string   `json:"system,omitempty"`
	Title        string   `json:"title"`
	MatchedFiles []string `json:"matched_files"`
	DownstreamOf []string `json:"downstream_of,omitempty"`
}

// GitChangedFiles returns sorted, deduplicated repo-relative paths from git diff --name-only.
// When baseRef is empty, it unions staged (--cached) and unstaged working tree changes.
// When baseRef is non-empty, it diffs against baseRef (including working tree changes).
func GitChangedFiles(repoRoot, baseRef string) ([]string, error) {
	seen := make(map[string]bool)
	var cmds [][]string
	if strings.TrimSpace(baseRef) != "" {
		cmds = append(cmds, []string{"diff", "--name-only", strings.TrimSpace(baseRef)})
	} else {
		cmds = append(cmds,
			[]string{"diff", "--name-only"},
			[]string{"diff", "--name-only", "--cached"},
		)
	}

	for _, args := range cmds {
		cmd := exec.Command("git", args...)
		cmd.Dir = repoRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
		for _, line := range strings.Split(string(out), "\n") {
			norm := NormalizeRepoPath(line)
			if norm != "" {
				seen[norm] = true
			}
		}
	}

	files := make([]string, 0, len(seen))
	for f := range seen {
		files = append(files, f)
	}
	sort.Strings(files)
	return files, nil
}

// FindAffectedRequirements returns all active Requirements whose implemented_by,
// verified_by, or scope globs match at least one path in changedFiles.
func FindAffectedRequirements(st *store.Store, changedFiles []string) ([]AffectedRequirement, error) {
	if len(changedFiles) == 0 {
		return nil, nil
	}
	files, err := st.ScanEntityFiles()
	if err != nil {
		return nil, err
	}

	var affected []AffectedRequirement
	for _, f := range files {
		if f.Type != model.TypeReq {
			continue
		}
		req, err := store.LoadReqFile(f.Path)
		if err != nil {
			return nil, err
		}
		if req.Status != model.ReqStatusActive {
			continue
		}
		matched := matchReqAgainstFiles(req, changedFiles)
		if len(matched) == 0 {
			continue
		}
		affected = append(affected, AffectedRequirement{
			ID:           req.ID,
			Type:         string(model.TypeReq),
			Status:       string(req.Status),
			Meta:         string(req.Level) + "/" + string(req.Verification),
			System:       req.System,
			Title:        req.Title,
			MatchedFiles: matched,
		})
	}

	sort.Slice(affected, func(i, j int) bool {
		return affected[i].ID < affected[j].ID
	})
	return affected, nil
}

func matchReqAgainstFiles(req model.Requirement, changedFiles []string) []string {
	matchedSet := make(map[string]bool)
	for _, changed := range changedFiles {
		normChanged := NormalizeRepoPath(changed)
		if normChanged == "" {
			continue
		}
		for _, a := range req.ImplementedBy {
			if NormalizeRepoPath(a.Path) == normChanged {
				matchedSet[normChanged] = true
			}
		}
		for _, a := range req.VerifiedBy {
			if NormalizeRepoPath(a.Path) == normChanged {
				matchedSet[normChanged] = true
			}
		}
		for _, g := range req.Scope {
			if MatchGlob(g, normChanged) {
				matchedSet[normChanged] = true
			}
		}
	}
	if len(matchedSet) == 0 {
		return nil
	}
	out := make([]string, 0, len(matchedSet))
	for f := range matchedSet {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// FindAffectedSystems returns active Systems whose scope[] covers a changed file
// (meta "direct"), followed by their 1-hop dependents (meta "used_by=<slugs>").
func FindAffectedSystems(st *store.Store, changedFiles []string) ([]AffectedRequirement, error) {
	if len(changedFiles) == 0 {
		return nil, nil
	}
	systems, err := st.ListSystems()
	if err != nil {
		return nil, err
	}
	tree, err := ScanRepoTree(st.RootDir())
	if err != nil {
		return nil, err
	}

	entry := func(s model.System, meta string) AffectedRequirement {
		return AffectedRequirement{
			ID:     s.ID,
			Type:   string(model.TypeSystem),
			Status: string(s.Status),
			Meta:   meta,
			System: s.Slug,
			Title:  s.Title,
		}
	}

	var direct, downstream []AffectedRequirement
	hit := make(map[string]bool)
	for _, s := range systems {
		if s.Status != model.SystemStatusActive {
			continue
		}
		var matched []string
		for _, f := range changedFiles {
			if tree.Owns(s.Scope, f) {
				matched = append(matched, f)
			}
		}
		if len(matched) == 0 {
			continue
		}
		e := entry(s, "direct")
		e.MatchedFiles = matched
		direct = append(direct, e)
		hit[s.Slug] = true
	}
	for _, s := range systems {
		if s.Status != model.SystemStatusActive || hit[s.Slug] {
			continue
		}
		var of []string
		for _, d := range s.DependsOn {
			if hit[d.System] {
				of = append(of, d.System)
			}
		}
		if len(of) == 0 {
			continue
		}
		sort.Strings(of)
		e := entry(s, "used_by="+strings.Join(of, ","))
		e.DownstreamOf = of
		e.MatchedFiles = []string{}
		downstream = append(downstream, e)
	}
	return append(direct, downstream...), nil
}
