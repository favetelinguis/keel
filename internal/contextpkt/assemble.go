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
		if err := model.ValidateSystem(req.System, slugs); err != nil {
			return Packet{}, err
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
	adrByID := make(map[string]model.ADR, len(allADRs))
	for _, a := range allADRs {
		adrByID[a.ID] = a
	}

	var ranked []RankedRequirement
	extraADRIDs := make(map[string]bool)
	var headingParts []string

	var tree check.RepoTree
	if len(systems) > 0 {
		if tree, err = check.ScanRepoTree(st.RootDir()); err != nil {
			return Packet{}, err
		}
	}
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

	if len(effectivePaths) > 0 {
		var owners []string
		for _, s := range systems {
			if s.Status != model.SystemStatusActive {
				continue
			}
			for _, p := range effectivePaths {
				if tree.Owns(s.Scope, p) {
					owners = append(owners, s.Slug)
					matched[s.Slug] = true
					break
				}
			}
		}
		ranked = appendRankedUnique(ranked, RankForPaths(allReqs, effectivePaths, owners...))
		if len(req.ForPaths) > 0 {
			headingParts = append(headingParts, "for "+strings.Join(req.ForPaths, ", "))
		}
	}

	if req.IssueID != "" {
		iss, err := st.LoadIssue(req.IssueID)
		if err != nil {
			return Packet{}, fmt.Errorf("load issue %s: %w", req.IssueID, err)
		}
		for _, slug := range iss.Systems {
			matched[slug] = true
		}
		issueReqs, issueADRs, err := gatherForIssue(idx, iss, allReqs, reqByID, allTerms, systems, tree)
		if err != nil {
			return Packet{}, err
		}
		ranked = appendRankedUnique(ranked, issueReqs)
		for _, id := range issueADRs {
			extraADRIDs[id] = true
		}
		headingParts = append(headingParts, "issue "+req.IssueID)
	}

	if req.System != "" {
		matched[req.System] = true
		ranked = appendRankedUnique(ranked, rankForSystem(allReqs, req.System, systems, tree))
		headingParts = append(headingParts, "system "+req.System)
	}

	if len(req.ForPaths) == 0 && !useDiff && req.IssueID == "" && req.System == "" && req.Review {
		for _, r := range allReqs {
			if r.Status != model.ReqStatusActive {
				continue
			}
			ranked = append(ranked, RankedRequirement{
				Requirement: r,
				MatchReason: "review",
				tier:        1,
			})
		}
		sort.Slice(ranked, func(i, j int) bool {
			return ranked[i].Requirement.ID < ranked[j].Requirement.ID
		})
		headingParts = append(headingParts, "review")
	}

	if req.Review {
		ranked = FilterForReview(ranked)
		if len(headingParts) > 0 && headingParts[len(headingParts)-1] != "review" {
			headingParts = append(headingParts, "review")
		}
	}

	// Collect 1-hop parent ADRs from req.derived_from[] + explicit ADR mentions.
	adrIDSet := make(map[string]bool)
	for id := range extraADRIDs {
		adrIDSet[id] = true
	}
	for _, r := range ranked {
		for _, adrID := range r.Requirement.DerivedFrom {
			adrIDSet[adrID] = true
		}
	}
	var adrSummaries []ADRSummary
	for adrID := range adrIDSet {
		if a, ok := adrByID[adrID]; ok {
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

// rankForSystem ranks the System's own active Requirements (tier 1), then
// unscoped ones whose scope[] intersects the files the System covers (tier 2).
func rankForSystem(allReqs []model.Requirement, system string, systems []model.System, tree check.RepoTree) []RankedRequirement {
	var covered []string
	for _, s := range systems {
		if s.Slug == system && s.Status == model.SystemStatusActive {
			covered = tree.Covered(s.Scope)
		}
	}
	intersects := func(scope []string) bool {
		return slices.ContainsFunc(scope, func(g string) bool {
			return slices.ContainsFunc(covered, func(f string) bool { return check.MatchGlob(g, f) })
		})
	}

	var out []RankedRequirement
	for _, r := range allReqs {
		if r.Status != model.ReqStatusActive {
			continue
		}
		switch {
		case r.System == system:
			out = append(out, RankedRequirement{Requirement: r, MatchReason: "system:" + system, tier: 1})
		case r.System == "" && intersects(r.Scope):
			out = append(out, RankedRequirement{Requirement: r, MatchReason: "cross-system:" + system, tier: 2})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].tier != out[j].tier {
			return out[i].tier < out[j].tier
		}
		return out[i].Requirement.ID < out[j].Requirement.ID
	})
	return out
}

func gatherForIssue(
	idx *index.Index,
	iss model.Issue,
	allReqs []model.Requirement,
	reqByID map[string]model.Requirement,
	allTerms []model.Term,
	systems []model.System,
	tree check.RepoTree,
) ([]RankedRequirement, []string, error) {
	issueText := collectIssueText(iss)
	var out []RankedRequirement
	seen := make(map[string]bool)

	addReq := func(r model.Requirement, reason string, tier int) {
		if r.Status != model.ReqStatusActive || seen[r.ID] {
			return
		}
		seen[r.ID] = true
		out = append(out, RankedRequirement{
			Requirement: r,
			MatchReason: reason,
			tier:        tier,
		})
	}

	// 1. Explicit REQ- IDs mentioned in issue text.
	for _, id := range reqIDPattern.FindAllString(issueText, -1) {
		if r, ok := reqByID[id]; ok {
			addReq(r, "explicit:"+id, 1)
		}
	}

	// 2. Explicit ADR- IDs mentioned in issue text -> include ADR + active reqs derived from it.
	explicitADRs := adrIDPattern.FindAllString(issueText, -1)
	if len(explicitADRs) > 0 {
		adrSet := make(map[string]bool, len(explicitADRs))
		for _, id := range explicitADRs {
			adrSet[id] = true
		}
		var derived []model.Requirement
		for _, r := range allReqs {
			if r.Status != model.ReqStatusActive {
				continue
			}
			for _, d := range r.DerivedFrom {
				if adrSet[d] {
					derived = append(derived, r)
					break
				}
			}
		}
		sort.Slice(derived, func(i, j int) bool { return derived[i].ID < derived[j].ID })
		for _, r := range derived {
			addReq(r, "adr-derived", 1)
		}
	}

	// 3. Issue's declared Systems -> active requirements for each membership.
	for _, slug := range iss.Systems {
		for _, r := range rankForSystem(allReqs, slug, systems, tree) {
			addReq(r.Requirement, "issue-system:"+slug, 2)
		}
	}

	// 4. Synonym-expanded FTS5 matches over issue text.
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
				addReq(r, "fts", 3)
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
