package check

import (
	"slices"
	"sort"
	"strings"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

// AffectedRecord is a record with implementation impact, a knowledge change, or both.
type AffectedRecord struct {
	ID            string   `json:"id"`
	Type          string   `json:"type"`
	Status        string   `json:"status"`
	Meta          string   `json:"meta,omitempty"`
	Systems       []string `json:"systems,omitempty"`
	System        string   `json:"system,omitempty"`
	Title         string   `json:"title"`
	MatchedFiles  []string `json:"matched_files"`
	DownstreamOf  []string `json:"downstream_of,omitempty"`
	Change        string   `json:"change,omitempty"`
	BeforeSystems []string `json:"before_systems,omitempty"`
	AfterSystems  []string `json:"after_systems,omitempty"`
}

// IncludeKnowledge annotates records already reported for implementation impact
// and appends the remaining changes, keeping one row per record.
func IncludeKnowledge(affected []AffectedRecord, changes []KnowledgeChange) []AffectedRecord {
	byID := make(map[string]int, len(affected))
	for i, r := range affected {
		byID[r.ID] = i
	}
	for _, c := range changes {
		i, ok := byID[c.ID]
		if !ok {
			i = len(affected)
			affected = append(affected, AffectedRecord{ID: c.ID, Type: string(c.Type), Title: c.Title, MatchedFiles: []string{}})
		}
		r := &affected[i]
		r.Change, r.BeforeSystems, r.AfterSystems = c.Change, c.BeforeSystems, c.AfterSystems
		r.Systems = c.Systems
	}
	return affected
}

// FindAffectedRequirements matches active rules of directly affected Systems.
func FindAffectedRequirements(st *store.Store, systems []AffectedRecord) ([]AffectedRecord, error) {
	filesBySystem := make(map[string][]string)
	for _, system := range systems {
		if len(system.MatchedFiles) > 0 {
			filesBySystem[system.System] = system.MatchedFiles
		}
	}
	if len(filesBySystem) == 0 {
		return nil, nil
	}
	files, err := st.ScanEntityFiles()
	if err != nil {
		return nil, err
	}

	var affected []AffectedRecord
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
		var matched []string
		for _, slug := range req.Systems {
			matched = append(matched, filesBySystem[slug]...)
		}
		slices.Sort(matched)
		matched = slices.Compact(matched)
		if len(matched) == 0 {
			continue
		}
		affected = append(affected, AffectedRecord{
			ID:           req.ID,
			Type:         string(model.TypeReq),
			Status:       string(req.Status),
			Systems:      req.Systems,
			Title:        req.Title,
			MatchedFiles: matched,
		})
	}

	sort.Slice(affected, func(i, j int) bool {
		return affected[i].ID < affected[j].ID
	})
	return affected, nil
}

// FindAffectedSystems returns active Systems whose scope[] covers a changed file
// (meta "direct"), followed by their 1-hop dependents (meta "used_by=<slugs>").
func FindAffectedSystems(st *store.Store, changedFiles []string) ([]AffectedRecord, error) {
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

	entry := func(s model.System, meta string) AffectedRecord {
		return AffectedRecord{
			ID:     s.ID,
			Type:   string(model.TypeSystem),
			Status: string(s.Status),
			Meta:   meta,
			System: s.Slug,
			Title:  s.Title,
		}
	}

	var direct, downstream []AffectedRecord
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
