package contextpkt

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/favetelinguis/keel/internal/check"
	"github.com/favetelinguis/keel/internal/model"
)

// DefaultBudgetTokens is the default token cap for a Context Packet.
const DefaultBudgetTokens = 1000

// RankedRequirement pairs a Requirement with its match tier/reason.
type RankedRequirement struct {
	Requirement model.Requirement `json:"requirement"`
	MatchReason string            `json:"match_reason"`
	tier        int
	globScore   globSpecificity
}

// ADRSummary is a 1-line rationale summary for a parent ADR.
type ADRSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Rationale string `json:"rationale"`
}

// TermDefinition is a compact glossary entry for a Term referenced in the packet.
type TermDefinition struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Definition string `json:"definition"`
}

// SystemSummary is a System with its 1-hop contracts, as rendered in a packet.
type SystemSummary struct {
	ID        string             `json:"id"`
	Slug      string             `json:"slug"`
	Title     string             `json:"title"`
	Summary   string             `json:"summary"`
	Scope     []string           `json:"scope,omitempty"`
	DependsOn []model.Dependency `json:"depends_on,omitempty"`
	UsedBy    []model.Dependency `json:"used_by,omitempty"`
}

// Packet holds the assembled Context Packet before budget rendering.
type Packet struct {
	Heading      string              `json:"heading,omitempty"`
	Systems      []SystemSummary     `json:"systems,omitempty"`
	Requirements []RankedRequirement `json:"requirements"`
	ADRs         []ADRSummary        `json:"adrs,omitempty"`
	Terms        []TermDefinition    `json:"terms,omitempty"`
	BudgetTokens int                 `json:"budget_tokens"`
}

// RenderedPacket holds the final budgeted text and accounting metadata.
type RenderedPacket struct {
	Text           string `json:"text"`
	Tokens         int    `json:"tokens"`
	BudgetTokens   int    `json:"budget_tokens"`
	CompactedCount int    `json:"compacted_count"`
	OmittedCount   int    `json:"omitted_count"`
	FirstOmittedID string `json:"first_omitted_id,omitempty"`

	CompactedSystems int `json:"compacted_systems,omitempty"`
	OmittedSystems   int `json:"omitted_systems,omitempty"`
}

type globSpecificity struct {
	doubleStars int
	literalSegs int
	wildcards   int
	literalLen  int
	pattern     string
}

func scoreGlob(pattern string) globSpecificity {
	pat := filepath.ToSlash(strings.TrimSpace(pattern))
	pat = strings.TrimPrefix(pat, "./")
	pat = strings.TrimSuffix(pat, "/")

	s := globSpecificity{pattern: pat}
	for _, seg := range strings.Split(pat, "/") {
		if seg == "" {
			continue
		}
		if !strings.ContainsAny(seg, "*?") {
			s.literalSegs++
		}
	}
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '*':
			if i+1 < len(pat) && pat[i+1] == '*' {
				s.doubleStars++
				s.wildcards++
				i++
			} else {
				s.wildcards++
			}
		case '?':
			s.wildcards++
		default:
			if pat[i] != '/' {
				s.literalLen++
			}
		}
	}
	return s
}

func (a globSpecificity) narrowerThan(b globSpecificity) bool {
	if a.doubleStars != b.doubleStars {
		return a.doubleStars < b.doubleStars
	}
	if a.literalSegs != b.literalSegs {
		return a.literalSegs > b.literalSegs
	}
	if a.wildcards != b.wildcards {
		return a.wildcards < b.wildcards
	}
	if a.literalLen != b.literalLen {
		return a.literalLen > b.literalLen
	}
	return a.pattern < b.pattern
}

// RankForPaths matches active Requirements against repo-relative paths in strict
// specificity order:
//  1. exact implemented_by / verified_by path matches
//  2. scope[] glob matches ordered narrowest-first
//  3. level: behavior requirements of matching Systems, including owners
func RankForPaths(reqs []model.Requirement, paths []string, owners ...string) []RankedRequirement {
	normPaths := make([]string, 0, len(paths))
	for _, p := range paths {
		if np := check.NormalizeRepoPath(p); np != "" {
			normPaths = append(normPaths, np)
		}
	}
	if len(normPaths) == 0 {
		return nil
	}

	matched := make(map[string]RankedRequirement)
	matchedSystems := make(map[string]bool)
	for _, o := range owners {
		matchedSystems[o] = true
	}

	for _, req := range reqs {
		if req.Status != model.ReqStatusActive {
			continue
		}
		if exactPath := matchExactAnchor(req, normPaths); exactPath != "" {
			matched[req.ID] = RankedRequirement{
				Requirement: req,
				MatchReason: "exact:" + exactPath,
				tier:        1,
			}
			if req.System != "" {
				matchedSystems[req.System] = true
			}
			continue
		}
		if bestGlob, ok := matchBestScopeGlob(req, normPaths); ok {
			matched[req.ID] = RankedRequirement{
				Requirement: req,
				MatchReason: "scope:" + bestGlob.pattern,
				tier:        2,
				globScore:   bestGlob,
			}
			if req.System != "" {
				matchedSystems[req.System] = true
			}
		}
	}

	// Tier 3: level: behavior requirements of matching Systems
	for _, req := range reqs {
		if req.Status != model.ReqStatusActive {
			continue
		}
		if _, exists := matched[req.ID]; exists {
			continue
		}
		if req.Level == model.ReqLevelBehavior && req.System != "" && matchedSystems[req.System] {
			matched[req.ID] = RankedRequirement{
				Requirement: req,
				MatchReason: "system:" + req.System,
				tier:        3,
			}
		}
	}

	out := make([]RankedRequirement, 0, len(matched))
	for _, r := range matched {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].tier != out[j].tier {
			return out[i].tier < out[j].tier
		}
		if out[i].tier == 2 && out[i].globScore != out[j].globScore {
			return out[i].globScore.narrowerThan(out[j].globScore)
		}
		return out[i].Requirement.ID < out[j].Requirement.ID
	})
	return out
}

func matchExactAnchor(req model.Requirement, normPaths []string) string {
	for _, np := range normPaths {
		for _, a := range req.ImplementedBy {
			if check.NormalizeRepoPath(a.Path) == np {
				return np
			}
		}
		for _, a := range req.VerifiedBy {
			if check.NormalizeRepoPath(a.Path) == np {
				return np
			}
		}
	}
	return ""
}

func matchBestScopeGlob(req model.Requirement, normPaths []string) (globSpecificity, bool) {
	var best globSpecificity
	found := false
	for _, g := range req.Scope {
		for _, np := range normPaths {
			if check.MatchGlob(g, np) {
				sc := scoreGlob(g)
				if !found || sc.narrowerThan(best) {
					best = sc
					found = true
				}
			}
		}
	}
	return best, found
}

// FilterForReview filters ranked requirements to verification: review standards
// and level: invariant requirements.
func FilterForReview(reqs []RankedRequirement) []RankedRequirement {
	out := make([]RankedRequirement, 0, len(reqs))
	for _, r := range reqs {
		if r.Requirement.Verification == model.ReqVerificationReview || r.Requirement.Level == model.ReqLevelInvariant {
			out = append(out, r)
		}
	}
	return out
}

// SummarizeADR produces a 1-line rationale summary from an ADR.
func SummarizeADR(a model.ADR) ADRSummary {
	dec := strings.TrimSpace(a.Decision)
	if idx := strings.IndexByte(dec, '\n'); idx >= 0 {
		dec = strings.TrimSpace(dec[:idx])
	}
	const maxLen = 160
	if len(dec) > maxLen {
		dec = strings.TrimSpace(dec[:maxLen-3]) + "..."
	}
	return ADRSummary{
		ID:        a.ID,
		Title:     a.Title,
		Rationale: dec,
	}
}

// ExtractReferencedTerms returns sorted TermDefinitions for Terms whose canonical
// name appears in text (case-insensitive whole-word or bolded mention).
func ExtractReferencedTerms(text string, terms []model.Term) []TermDefinition {
	if strings.TrimSpace(text) == "" || len(terms) == 0 {
		return nil
	}
	var out []TermDefinition
	for _, t := range terms {
		name := strings.TrimSpace(t.Name)
		if name == "" {
			continue
		}
		if containsTerm(text, name) {
			out = append(out, TermDefinition{
				ID:         t.ID,
				Name:       t.Name,
				Definition: t.Definition,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

func containsTerm(text, term string) bool {
	pat := `(?i)(?:^|[^a-zA-Z0-9_])` + regexp.QuoteMeta(term) + `(?:$|[^a-zA-Z0-9_])`
	re, err := regexp.Compile(pat)
	if err != nil {
		return strings.Contains(strings.ToLower(text), strings.ToLower(term))
	}
	return re.MatchString(text)
}

// EstimateTokens returns a deterministic char-to-token approximation (4 chars/token).
func EstimateTokens(s string) int {
	if len(s) == 0 {
		return 0
	}
	return (len(s) + 3) / 4
}

type renderMode int

const (
	renderOmitted renderMode = iota
	renderCompact
	renderFull
)

// Render formats a Context Packet within pkt.BudgetTokens, compacting and
// omitting lower-priority sections deterministically with explicit footers.
func Render(pkt Packet) RenderedPacket {
	budget := pkt.BudgetTokens
	if budget <= 0 {
		budget = DefaultBudgetTokens
	}

	full := func(n int) []renderMode {
		m := make([]renderMode, n)
		for i := range m {
			m[i] = renderFull
		}
		return m
	}
	reqModes := full(len(pkt.Requirements))
	sysModes := full(len(pkt.Systems))
	adrModes := full(len(pkt.ADRs))
	termModes := full(len(pkt.Terms))

	text := buildPacketText(pkt, sysModes, reqModes, adrModes, termModes)
	tokens := EstimateTokens(text)

	// Degrade lowest-priority content first so ADRs and Terms never starve Requirements.
	degrade := func(m []renderMode, to renderMode, keep int) {
		for i := len(m) - 1; i >= keep && tokens > budget; i-- {
			m[i] = to
			text = buildPacketText(pkt, sysModes, reqModes, adrModes, termModes)
			tokens = EstimateTokens(text)
		}
	}
	degrade(reqModes, renderCompact, 0)
	degrade(adrModes, renderCompact, 0)
	degrade(termModes, renderCompact, 0)
	degrade(termModes, renderOmitted, 0)
	degrade(adrModes, renderOmitted, 0)
	degrade(reqModes, renderOmitted, 1)
	degrade(sysModes, renderCompact, 0)
	degrade(sysModes, renderOmitted, 1)

	out := RenderedPacket{
		Text:         text,
		Tokens:       tokens,
		BudgetTokens: budget,
	}
	for i, m := range reqModes {
		switch m {
		case renderCompact:
			out.CompactedCount++
		case renderOmitted:
			out.OmittedCount++
			if out.FirstOmittedID == "" {
				out.FirstOmittedID = pkt.Requirements[i].Requirement.ID
			}
		}
	}
	for _, m := range sysModes {
		switch m {
		case renderCompact:
			out.CompactedSystems++
		case renderOmitted:
			out.OmittedSystems++
		}
	}
	return out
}

func writeSystems(b *strings.Builder, systems []SystemSummary, modes []renderMode) {
	if len(systems) == 0 {
		return
	}
	b.WriteString("## Systems\n")
	omitted, first := 0, ""
	for i, s := range systems {
		switch modes[i] {
		case renderFull:
			_, _ = fmt.Fprintf(b, "- %s: %s — %s\n", s.Slug, s.Title, s.Summary)
			if len(s.Scope) > 0 {
				_, _ = fmt.Fprintf(b, "  scope: %s\n", strings.Join(s.Scope, ", "))
			}
			for _, d := range s.DependsOn {
				_, _ = fmt.Fprintf(b, "  -> %s: %s\n", d.System, d.Contract)
			}
			for _, d := range s.UsedBy {
				_, _ = fmt.Fprintf(b, "  <- %s: %s\n", d.System, d.Contract)
			}
		case renderCompact:
			_, _ = fmt.Fprintf(b, "- %s", s.Slug)
			for _, group := range []struct {
				arrow string
				edges []model.Dependency
			}{{"->", s.DependsOn}, {"<-", s.UsedBy}} {
				if len(group.edges) == 0 {
					continue
				}
				names := make([]string, len(group.edges))
				for j, d := range group.edges {
					names[j] = d.System
				}
				_, _ = fmt.Fprintf(b, " %s %s", group.arrow, strings.Join(names, ", "))
			}
			b.WriteString("\n")
		default:
			omitted++
			if first == "" {
				first = s.Slug
			}
		}
	}
	if omitted > 0 {
		_, _ = fmt.Fprintf(b, "+%d more omitted; run keel show %s or raise --budget\n", omitted, first)
	}
}

func buildPacketText(pkt Packet, sysModes, reqModes, adrModes, termModes []renderMode) string {
	var b strings.Builder
	if pkt.Heading != "" {
		b.WriteString(pkt.Heading)
		b.WriteString("\n\n")
	}

	writeSystems(&b, pkt.Systems, sysModes)

	omittedCount := 0
	firstOmittedID := ""
	if len(pkt.Requirements) > 0 {
		if len(pkt.Systems) > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## Requirements\n")
		for i, r := range pkt.Requirements {
			switch reqModes[i] {
			case renderFull:
				writeFullReq(&b, r)
			case renderCompact:
				writeCompactReq(&b, r)
			case renderOmitted:
				omittedCount++
				if firstOmittedID == "" {
					firstOmittedID = r.Requirement.ID
				}
			}
		}
		if omittedCount > 0 {
			_, _ = fmt.Fprintf(&b, "+%d more omitted; run keel show %s or raise --budget\n", omittedCount, firstOmittedID)
		}
	}

	if len(pkt.ADRs) > 0 {
		omittedADRs, firstADR := 0, ""
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## Parent ADRs\n")
		for i, a := range pkt.ADRs {
			switch adrModes[i] {
			case renderFull:
				_, _ = fmt.Fprintf(&b, "- %s: %s — %s\n", a.ID, a.Title, a.Rationale)
			case renderCompact:
				_, _ = fmt.Fprintf(&b, "- %s: %s\n", a.ID, a.Title)
			case renderOmitted:
				omittedADRs++
				if firstADR == "" {
					firstADR = a.ID
				}
			}
		}
		if omittedADRs > 0 {
			_, _ = fmt.Fprintf(&b, "+%d more omitted; run keel show %s or raise --budget\n", omittedADRs, firstADR)
		}
	}

	if len(pkt.Terms) > 0 {
		omittedTerms, firstTerm := 0, ""
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## Terms\n")
		for i, t := range pkt.Terms {
			switch termModes[i] {
			case renderFull:
				_, _ = fmt.Fprintf(&b, "- %s **%s**: %s\n", t.ID, t.Name, t.Definition)
			case renderCompact:
				def := strings.TrimSpace(t.Definition)
				if len(def) > 60 {
					def = strings.TrimSpace(def[:57]) + "..."
				}
				_, _ = fmt.Fprintf(&b, "- **%s**: %s\n", t.Name, def)
			case renderOmitted:
				omittedTerms++
				if firstTerm == "" {
					firstTerm = t.ID
				}
			}
		}
		if omittedTerms > 0 {
			_, _ = fmt.Fprintf(&b, "+%d more omitted; run keel show %s or raise --budget\n", omittedTerms, firstTerm)
		}
	}

	return strings.TrimRightFunc(b.String(), unicode.IsSpace) + "\n"
}

func writeFullReq(b *strings.Builder, r RankedRequirement) {
	req := r.Requirement
	_, _ = fmt.Fprintf(b, "### %s: %s [%s/%s]\n", req.ID, req.Title, req.Level, req.Verification)
	_, _ = fmt.Fprintf(b, "%s\n", strings.TrimSpace(req.Summary))
	if len(req.Flow) > 0 {
		b.WriteString("Flow: ")
		b.WriteString(strings.Join(req.Flow, " -> "))
		b.WriteString("\n")
	}
	for _, m := range req.Must {
		_, _ = fmt.Fprintf(b, "- MUST: %s\n", m)
	}
	for _, d := range req.Dont {
		_, _ = fmt.Fprintf(b, "- DONT: %s\n", d)
	}
}

func writeCompactReq(b *strings.Builder, r RankedRequirement) {
	req := r.Requirement
	sum := strings.TrimSpace(req.Summary)
	if len(sum) > 80 {
		sum = strings.TrimSpace(sum[:77]) + "..."
	}
	_, _ = fmt.Fprintf(b, "- %s [%s/%s]: %s — %s\n", req.ID, req.Level, req.Verification, req.Title, sum)
}
