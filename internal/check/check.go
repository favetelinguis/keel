package check

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/favetelinguis/keel/internal/graph"
	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

// Severity represents the severity of a check diagnostic.
type Severity string

const (
	SeverityError Severity = "error"
	SeverityWarn  Severity = "warn"
)

// Diagnostic is a single actionable finding reported by keel check.
type Diagnostic struct {
	Severity Severity `json:"severity"`
	Rule     string   `json:"rule"`
	ID       string   `json:"id,omitempty"`
	Path     string   `json:"path,omitempty"`
	Message  string   `json:"message"`
	Hint     string   `json:"hint,omitempty"`
}

// Options configures a keel check run.
type Options struct {
	BaseRef string
}

// Report summarizes all diagnostics produced by keel check.
type Report struct {
	BaseRef     string       `json:"base_ref,omitempty"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	ErrorCount  int          `json:"error_count"`
	WarnCount   int          `json:"warn_count"`
}

// Add appends a diagnostic to the report and updates counts.
func (r *Report) Add(d Diagnostic) {
	r.Diagnostics = append(r.Diagnostics, d)
	switch d.Severity {
	case SeverityError:
		r.ErrorCount++
	case SeverityWarn:
		r.WarnCount++
	}
}

type loadedStore struct {
	terms   []loadedTerm
	issues  []loadedIssue
	adrs    []loadedADR
	reqs    []loadedReq
	systems []loadedSystem

	termByID  map[string]loadedTerm
	issueByID map[string]loadedIssue
	adrByID   map[string]loadedADR
	reqByID   map[string]loadedReq
}

type loadedTerm struct {
	path string
	term model.Term
}

type loadedIssue struct {
	path  string
	issue model.Issue
}

type loadedADR struct {
	path string
	adr  model.ADR
}

type loadedReq struct {
	path string
	req  model.Requirement
}

type loadedSystem struct {
	path   string
	system model.System
}

// Run executes the full keel check verification suite against st.
func Run(st *store.Store, opts Options) (*Report, error) {
	cfg, err := st.LoadConfig()
	if err != nil {
		return nil, err
	}
	pol, err := st.LoadPolicy()
	if err != nil {
		return nil, err
	}

	report := &Report{}
	ls, err := loadAndValidateStore(st, pol, report)
	if err != nil {
		return nil, err
	}

	checkEdgeTargets(ls, report)
	checkIssueCycles(ls, pol, report)
	checkADRSeals(ls, report)
	if err := checkADRGitImmutability(st, cfg, ls, opts.BaseRef, report); err != nil {
		return nil, err
	}
	if err := checkRequirementsDisk(st, ls, report); err != nil {
		return nil, err
	}
	if err := checkSystems(st, ls, pol, report); err != nil {
		return nil, err
	}
	checkPolicyLints(ls, pol, report)

	sortDiagnostics(report.Diagnostics)
	return report, nil
}

func loadAndValidateStore(st *store.Store, pol model.Policy, report *Report) (*loadedStore, error) {
	files, err := st.ScanEntityFiles()
	if err != nil {
		return nil, err
	}

	ls := &loadedStore{
		termByID:  make(map[string]loadedTerm),
		issueByID: make(map[string]loadedIssue),
		adrByID:   make(map[string]loadedADR),
		reqByID:   make(map[string]loadedReq),
	}
	seenIDs := make(map[string]string) // id -> first relPath

	recordID := func(id, relPath string) {
		if id == "" {
			return
		}
		baseName := strings.TrimSuffix(filepath.Base(relPath), ".yaml")
		if baseName != id {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "id_filename_mismatch",
				ID:       id,
				Path:     relPath,
				Message:  fmt.Sprintf("record ID %q does not match filename %q", id, filepath.Base(relPath)),
				Hint:     fmt.Sprintf("rename file to %s.yaml or fix the id field", id),
			})
		}
		if prev, dup := seenIDs[id]; dup {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "duplicate_id",
				ID:       id,
				Path:     relPath,
				Message:  fmt.Sprintf("duplicate record ID %q (also defined in %s)", id, prev),
				Hint:     "assign a unique ID or remove the duplicate file",
			})
			return
		}
		seenIDs[id] = relPath
	}

	// Systems first: every other record validates its system: against their slugs.
	var slugs []string
	seenSlugs := make(map[string]string)
	for _, f := range files {
		if f.Type != model.TypeSystem {
			continue
		}
		rel := st.RelPath(f.Path)
		sys, err := store.LoadSystemFile(f.Path)
		if err != nil {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "yaml_parse",
				Path:     rel,
				Message:  err.Error(),
				Hint:     "fix invalid YAML syntax in " + rel,
			})
			continue
		}
		recordID(sys.ID, rel)
		if err := sys.Validate(); err != nil {
			rule := "schema"
			if errors.Is(err, model.ErrSystemUnanchored) {
				rule = "system_unanchored"
			}
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     rule,
				ID:       sys.ID,
				Path:     rel,
				Message:  err.Error(),
				Hint:     "fix schema violation in " + rel,
			})
		}
		if prev, dup := seenSlugs[sys.Slug]; dup {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "duplicate_system_slug",
				ID:       sys.ID,
				Path:     rel,
				Message:  fmt.Sprintf("duplicate system slug %q (also defined in %s)", sys.Slug, prev),
				Hint:     "give each System a unique slug",
			})
		} else {
			seenSlugs[sys.Slug] = rel
			slugs = append(slugs, sys.Slug)
		}
		ls.systems = append(ls.systems, loadedSystem{path: rel, system: sys})
	}

	for _, f := range files {
		rel := st.RelPath(f.Path)
		switch f.Type {
		case model.TypeTerm:
			t, err := store.LoadTermFile(f.Path)
			if err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "yaml_parse",
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix invalid YAML syntax in " + rel,
				})
				continue
			}
			recordID(t.ID, rel)
			if err := t.Validate(slugs); err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "schema",
					ID:       t.ID,
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix schema violation in " + rel,
				})
			}
			lt := loadedTerm{path: rel, term: t}
			ls.terms = append(ls.terms, lt)
			if t.ID != "" {
				ls.termByID[t.ID] = lt
			}

		case model.TypeIssue:
			iss, err := store.LoadIssueFile(f.Path)
			if err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "yaml_parse",
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix invalid YAML syntax in " + rel,
				})
				continue
			}
			recordID(iss.ID, rel)
			if err := iss.Validate(slugs, pol); err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "schema",
					ID:       iss.ID,
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix schema or triage violation in " + rel,
				})
			}
			li := loadedIssue{path: rel, issue: iss}
			ls.issues = append(ls.issues, li)
			if iss.ID != "" {
				ls.issueByID[iss.ID] = li
			}

		case model.TypeADR:
			a, err := store.LoadADRFile(f.Path)
			if err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "yaml_parse",
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix invalid YAML syntax in " + rel,
				})
				continue
			}
			recordID(a.ID, rel)
			if err := a.Validate(slugs); err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "schema",
					ID:       a.ID,
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix schema violation in " + rel,
				})
			}
			la := loadedADR{path: rel, adr: a}
			ls.adrs = append(ls.adrs, la)
			if a.ID != "" {
				ls.adrByID[a.ID] = la
			}

		case model.TypeReq:
			r, err := store.LoadReqFile(f.Path)
			if err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "yaml_parse",
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix invalid YAML syntax in " + rel,
				})
				continue
			}
			recordID(r.ID, rel)
			if err := r.Validate(slugs); err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "schema",
					ID:       r.ID,
					Path:     rel,
					Message:  err.Error(),
					Hint:     "fix schema violation in " + rel,
				})
			}
			lr := loadedReq{path: rel, req: r}
			ls.reqs = append(ls.reqs, lr)
			if r.ID != "" {
				ls.reqByID[r.ID] = lr
			}
		}
	}

	return ls, nil
}

func checkEdgeTargets(ls *loadedStore, report *Report) {
	for _, li := range ls.issues {
		iss := li.issue
		checkIssueRef := func(field, target string) {
			if target == "" {
				return
			}
			if _, ok := ls.issueByID[target]; !ok {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "dangling_edge",
					ID:       iss.ID,
					Path:     li.path,
					Message:  fmt.Sprintf("%s references unknown issue %q", field, target),
					Hint:     fmt.Sprintf("remove or update %s in %s", field, li.path),
				})
			}
		}
		checkIssueRef("parent", iss.Parent)
		checkIssueRef("discovered_from", iss.DiscoveredFrom)
		checkIssueRef("duplicates", iss.Duplicates)
		checkIssueRef("caused_by", iss.CausedBy)
		for _, b := range iss.BlockedBy {
			checkIssueRef("blocked_by", b)
		}
	}

	for _, la := range ls.adrs {
		for _, sup := range la.adr.Supersedes {
			if _, ok := ls.adrByID[sup]; !ok {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "dangling_edge",
					ID:       la.adr.ID,
					Path:     la.path,
					Message:  fmt.Sprintf("supersedes references unknown ADR %q", sup),
					Hint:     "remove or update supersedes in " + la.path,
				})
			}
		}
	}

	for _, lr := range ls.reqs {
		for _, adrID := range lr.req.DerivedFrom {
			if _, ok := ls.adrByID[adrID]; !ok {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "dangling_edge",
					ID:       lr.req.ID,
					Path:     lr.path,
					Message:  fmt.Sprintf("derived_from references unknown ADR %q", adrID),
					Hint:     "remove or update derived_from in " + lr.path,
				})
			}
		}
	}
}

func checkIssueCycles(ls *loadedStore, pol model.Policy, report *Report) {
	issues := make([]model.Issue, 0, len(ls.issues))
	for _, li := range ls.issues {
		issues = append(issues, li.issue)
	}
	if _, err := graph.Build(issues, pol); err != nil {
		report.Add(Diagnostic{
			Severity: SeverityError,
			Rule:     "cycle",
			Message:  err.Error(),
			Hint:     "break the cycle by updating parent or blocked_by edges",
		})
	}
}

func sortDiagnostics(diags []Diagnostic) {
	sort.SliceStable(diags, func(i, j int) bool {
		if diags[i].Severity != diags[j].Severity {
			return diags[i].Severity == SeverityError
		}
		if diags[i].Path != diags[j].Path {
			return diags[i].Path < diags[j].Path
		}
		if diags[i].Rule != diags[j].Rule {
			return diags[i].Rule < diags[j].Rule
		}
		return diags[i].Message < diags[j].Message
	})
}
