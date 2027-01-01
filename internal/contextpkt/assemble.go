package contextpkt

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/favetelinguis/keel/internal/check"
	"github.com/favetelinguis/keel/internal/index"
	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

// Request specifies the selectors and options for assembling a Context Packet.
type Request struct {
	ForPaths     []string
	Diff         bool
	BaseRef      string
	IssueID      string
	System       string
	Review       bool
	Map          bool // whole-repository System topology; excludes other selectors
	BudgetTokens int
}

var (
	reqIDPattern = regexp.MustCompile(`REQ-\d{8}-[0-9a-f]{4}`)
	adrIDPattern = regexp.MustCompile(`ADR-\d{8}-[0-9a-f]{4}`)
	wordPattern  = regexp.MustCompile(`[a-zA-Z0-9_-]{3,}`)
)

var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true,
	"that": true, "this": true, "into": true, "over": true, "when": true,
	"must": true, "should": true, "will": true, "have": true, "been": true,
	"are": true, "not": true, "but": true, "all": true, "any": true,
	"can": true, "has": true, "had": true, "its": true, "our": true,
	"use": true, "using": true, "via": true, "without": true,
}

// Assemble loads entities from st/idx and builds a deterministic Context Packet.
func Assemble(st *store.Store, idx *index.Index, req Request) (Packet, error) {
	systems, err := st.ListSystems()
	if err != nil {
		return Packet{}, err
	}
	if req.Map {
		return assembleMap(systems, req.BudgetTokens), nil
	}
	if req.System != "" {
		var slugs []string
		for _, s := range systems {
			slugs = append(slugs, s.Slug)
		}
		if !slices.Contains(slugs, req.System) {
			return Packet{}, fmt.Errorf("unknown system %q (declared systems: %s)", req.System, strings.Join(slugs, ", "))
		}
	}

	allReqs, allADRs, allTerms, err := loadKnowledgeEntities(st)
	if err != nil {
		return Packet{}, err
	}

	reqByID := make(map[string]model.Requirement, len(allReqs))
	for _, r := range allReqs {
		reqByID[r.ID] = r
	}
	var ranked []RankedRequirement
	explicitADRIDs := make(map[string]bool)
	var headingParts []string

	matched := make(map[string]bool) // slugs shown in the Systems section

	useDiff := req.Diff || strings.TrimSpace(req.BaseRef) != ""
	effectivePaths := append([]string(nil), req.ForPaths...)
	if useDiff {
		changed, err := check.GitChangedFiles(st.RootDir(), req.BaseRef)
		if err != nil {
			return Packet{}, err
		}
		for _, p := range changed {
			if !slices.Contains(effectivePaths, p) {
				effectivePaths = append(effectivePaths, p)
			}
		}
		if base := strings.TrimSpace(req.BaseRef); base != "" {
			headingParts = append(headingParts, "diff vs "+base)
		} else {
			headingParts = append(headingParts, "diff")
		}
	}

	if len(effectivePaths) > 0 && len(systems) > 0 {
		tree, err := check.ScanRepoTree(st.RootDir())
		if err != nil {
			return Packet{}, err
		}
		for _, s := range systems {
			if s.Status != model.SystemStatusActive {
				continue
			}
			for _, p := range effectivePaths {
				if tree.Owns(s.Scope, p) {
					matched[s.Slug] = true
					break
				}
			}
		}
		ranked = requirementsForSystems(allReqs, matched)
	}
	if len(req.ForPaths) > 0 {
		headingParts = append(headingParts, "for "+strings.Join(req.ForPaths, ", "))
	}

	if req.IssueID != "" {
		iss, err := st.LoadIssue(req.IssueID)
		if err != nil {
			return Packet{}, fmt.Errorf("load issue %s: %w", req.IssueID, err)
		}
		for _, slug := range iss.Systems {
			matched[slug] = true
		}
		issueReqs, issueADRs, err := gatherForIssue(idx, iss, allReqs, reqByID, allTerms)
		if err != nil {
			return Packet{}, err
		}
		ranked = appendRankedUnique(ranked, issueReqs)
		for _, id := range issueADRs {
			explicitADRIDs[id] = true
		}
		headingParts = append(headingParts, "issue "+req.IssueID)
	}

	if req.System != "" {
		matched[req.System] = true
		ranked = appendRankedUnique(ranked, requirementsForSystems(allReqs, map[string]bool{req.System: true}))
		headingParts = append(headingParts, "system "+req.System)
	}

	var adrSummaries []ADRSummary
	for _, a := range allADRs {
		if explicitADRIDs[a.ID] || slices.ContainsFunc(a.Systems, func(slug string) bool { return matched[slug] }) {
			adrSummaries = append(adrSummaries, SummarizeADR(a))
		}
	}
	sort.Slice(adrSummaries, func(i, j int) bool {
		return adrSummaries[i].ID < adrSummaries[j].ID
	})

	// Build corpus of assembled requirements + ADRs to extract strictly referenced Terms.
	var summaries []SystemSummary
	for _, s := range systems {
		if s.Status != model.SystemStatusActive || !matched[s.Slug] {
			continue
		}
		sum := summarizeSystem(s)
		sum.UsedBy = model.UsedBy(systems, s.Slug)
		summaries = append(summaries, sum)
	}
	corpus := buildTermScanCorpus(ranked, adrSummaries) + systemCorpus(summaries)
	referencedTerms := ExtractReferencedTerms(corpus, allTerms)

	heading := "# Context Packet"
	if len(headingParts) > 0 {
		heading += " (" + strings.Join(headingParts, "; ") + ")"
	}

	budget := req.BudgetTokens
	if budget <= 0 {
		budget = DefaultBudgetTokens
	}

	return Packet{
		Heading:      heading,
		Systems:      summaries,
		Requirements: ranked,
		ADRs:         adrSummaries,
		Terms:        referencedTerms,
		BudgetTokens: budget,
	}, nil
}

func loadKnowledgeEntities(st *store.Store) ([]model.Requirement, []model.ADR, []model.Term, error) {
	files, err := st.ScanEntityFiles()
	if err != nil {
		return nil, nil, nil, err
	}
	var reqs []model.Requirement
	var adrs []model.ADR
	var terms []model.Term
	for _, f := range files {
		switch f.Type {
		case model.TypeReq:
			r, err := store.LoadReqFile(f.Path)
			if err != nil {
				return nil, nil, nil, err
			}
			reqs = append(reqs, r)
		case model.TypeADR:
			a, err := store.LoadADRFile(f.Path)
			if err != nil {
				return nil, nil, nil, err
			}
			adrs = append(adrs, a)
		case model.TypeTerm:
			t, err := store.LoadTermFile(f.Path)
			if err != nil {
				return nil, nil, nil, err
			}
			terms = append(terms, t)
		}
	}
	return reqs, adrs, terms, nil
}

func summarizeSystem(s model.System) SystemSummary {
	return SystemSummary{ID: s.ID, Slug: s.Slug, Title: s.Title, Summary: s.Summary, DependsOn: s.DependsOn}
}

func assembleMap(systems []model.System, budget int) Packet {
	if budget <= 0 {
		budget = DefaultBudgetTokens
	}
	pkt := Packet{Heading: "# Context Packet (map)", BudgetTokens: budget}
	for _, s := range systems {
		if s.Status != model.SystemStatusActive {
			continue
		}
		sum := summarizeSystem(s)
		sum.Scope = s.Scope
		pkt.Systems = append(pkt.Systems, sum)
	}
	return pkt
}

func systemCorpus(systems []SystemSummary) string {
	var b strings.Builder
	for _, s := range systems {
		b.WriteString("\n" + s.Title + "\n" + s.Summary)
		for _, d := range append(slices.Clone(s.DependsOn), s.UsedBy...) {
			b.WriteString("\n" + d.Contract)
		}
	}
	return b.String()
}

// requirementsForSystems matches each active rule once, by direct membership only.
func requirementsForSystems(reqs []model.Requirement, systems map[string]bool) []RankedRequirement {
	var out []RankedRequirement
	for _, r := range reqs {
		if r.Status != model.ReqStatusActive {
			continue
		}
		for _, slug := range r.Systems {
			if systems[slug] {
				out = append(out, RankedRequirement{Requirement: r, MatchReason: "system:" + slug})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Requirement.ID < out[j].Requirement.ID })
	return out
}

func gatherForIssue(
	idx *index.Index,
	iss model.Issue,
	allReqs []model.Requirement,
	reqByID map[string]model.Requirement,
	allTerms []model.Term,
) ([]RankedRequirement, []string, error) {
	issueText := collectIssueText(iss)
	var out []RankedRequirement
	seen := make(map[string]bool)

	addReq := func(r model.Requirement, reason string) {
		if r.Status != model.ReqStatusActive || seen[r.ID] {
			return
		}
		seen[r.ID] = true
		out = append(out, RankedRequirement{
			Requirement: r,
			MatchReason: reason,
		})
	}

	// 1. Explicit REQ- IDs mentioned in issue text.
	for _, id := range reqIDPattern.FindAllString(issueText, -1) {
		if r, ok := reqByID[id]; ok {
			addReq(r, "explicit:"+id)
		}
	}

	// 2. Membership of the Issue's Systems, independent of explicit ADR references.
	explicitADRs := adrIDPattern.FindAllString(issueText, -1)
	members := make(map[string]bool, len(iss.Systems))
	for _, slug := range iss.Systems {
		members[slug] = true
	}
	for _, r := range requirementsForSystems(allReqs, members) {
		addReq(r.Requirement, r.MatchReason)
	}

	// 3. Synonym-expanded FTS5 matches over issue text.
	tokens := extractExpandedTokens(issueText, allTerms)
	if len(tokens) > 0 {
		results, err := idx.SearchAny(tokens, index.ListFilter{
			Type:   string(model.TypeReq),
			Status: string(model.ReqStatusActive),
			Limit:  30,
		})
		if err != nil {
			return nil, nil, err
		}
		for _, res := range results {
			if r, ok := reqByID[res.ID]; ok {
				addReq(r, "fts")
			}
		}
	}

	return out, explicitADRs, nil
}

func collectIssueText(iss model.Issue) string {
	var b strings.Builder
	b.WriteString(iss.Title)
	b.WriteString("\n")
	b.WriteString(iss.Description)
	b.WriteString("\n")
	for _, ac := range iss.AcceptanceCriteria {
		b.WriteString(ac.Text)
		b.WriteString("\n")
	}
	for _, c := range iss.Comments {
		b.WriteString(c.Body)
		b.WriteString("\n")
	}
	return b.String()
}

func extractExpandedTokens(text string, terms []model.Term) []string {
	var tokens []string
	seen := make(map[string]bool)
	add := func(tok string) {
		t := strings.TrimSpace(tok)
		if t == "" {
			return
		}
		key := strings.ToLower(t)
		if stopWords[key] || seen[key] {
			return
		}
		seen[key] = true
		tokens = append(tokens, t)
	}

	for _, w := range wordPattern.FindAllString(text, -1) {
		add(w)
	}

	// Expand term.avoid[] synonyms found in text to canonical term.Name.
	for _, t := range terms {
		for _, syn := range t.Avoid {
			s := strings.TrimSpace(syn)
			if s != "" && containsTerm(text, s) {
				add(t.Name)
				for _, w := range wordPattern.FindAllString(t.Name, -1) {
					add(w)
				}
			}
		}
	}

	return tokens
}

func appendRankedUnique(dst, src []RankedRequirement) []RankedRequirement {
	seen := make(map[string]bool, len(dst))
	for _, r := range dst {
		seen[r.Requirement.ID] = true
	}
	for _, r := range src {
		if !seen[r.Requirement.ID] {
			seen[r.Requirement.ID] = true
			dst = append(dst, r)
		}
	}
	return dst
}

func buildTermScanCorpus(reqs []RankedRequirement, adrs []ADRSummary) string {
	var b strings.Builder
	for _, r := range reqs {
		b.WriteString(r.Requirement.Title)
		b.WriteString("\n")
		b.WriteString(r.Requirement.Summary)
		b.WriteString("\n")
		for _, s := range r.Requirement.Flow {
			b.WriteString(s)
			b.WriteString("\n")
		}
		for _, m := range r.Requirement.Must {
			b.WriteString(m)
			b.WriteString("\n")
		}
		for _, d := range r.Requirement.Dont {
			b.WriteString(d)
			b.WriteString("\n")
		}
	}
	for _, a := range adrs {
		b.WriteString(a.Title)
		b.WriteString("\n")
		b.WriteString(a.Rationale)
		b.WriteString("\n")
	}
	return b.String()
}
