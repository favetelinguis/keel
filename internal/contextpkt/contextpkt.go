package contextpkt

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/favetelinguis/keel/internal/check"
	"github.com/favetelinguis/keel/internal/model"
)

// DefaultBudgetTokens is the default token cap for a Context Packet.
const DefaultBudgetTokens = 1000

const omissionMarker = "...\n"

// RankedRequirement pairs a Requirement with its match reason.
type RankedRequirement struct {
	Requirement model.Requirement `json:"requirement"`
	MatchReason string            `json:"match_reason"`
}

// ADRSummary is a 1-line rationale summary for an ADR.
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
	ID             string             `json:"id"`
	Slug           string             `json:"slug"`
	Title          string             `json:"title"`
	Summary        string             `json:"summary"`
	Scope          []string           `json:"scope,omitempty"`
	DependsOn      []model.Dependency `json:"depends_on,omitempty"`
	UsedBy         []model.Dependency `json:"used_by,omitempty"`
	Implementation bool               `json:"implementation,omitempty"`
}

// Packet holds the assembled Context Packet before budget rendering.
type Packet struct {
	Heading          string                  `json:"heading,omitempty"`
	KnowledgeChanges []check.KnowledgeChange `json:"knowledge_changes,omitempty"`
	Systems          []SystemSummary         `json:"systems,omitempty"`
	Requirements     []RankedRequirement     `json:"requirements"`
	ADRs             []ADRSummary            `json:"adrs,omitempty"`
	Terms            []TermDefinition        `json:"terms,omitempty"`
	BudgetTokens     int                     `json:"budget_tokens"`
	emptyMessage     string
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

	if pkt.emptyMessage != "" {
		text := pkt.emptyMessage
		if EstimateTokens(text) > budget {
			text = omissionMarker
		}
		return RenderedPacket{Text: text, Tokens: EstimateTokens(text), BudgetTokens: budget}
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
	changeModes := full(len(pkt.KnowledgeChanges))

	text := buildPacketText(pkt, sysModes, reqModes, adrModes, termModes, changeModes)
	tokens := EstimateTokens(text)

	// Degrade lowest-priority content first so ADRs and Terms never starve Requirements.
	degrade := func(m []renderMode, to renderMode, keep int) {
		for i := len(m) - 1; i >= keep && tokens > budget; i-- {
			m[i] = to
			text = buildPacketText(pkt, sysModes, reqModes, adrModes, termModes, changeModes)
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
	degrade(changeModes, renderCompact, 0)
	degrade(changeModes, renderOmitted, 1)

	// Prefer keeping records and actionable notices over the selector heading.
	if tokens > budget && pkt.Heading != "" {
		pkt.Heading = ""
		text = buildPacketText(pkt, sysModes, reqModes, adrModes, termModes, changeModes)
		tokens = EstimateTokens(text)
	}

	// At very small budgets even the shortest sectioned packet can overflow.
	// Use a single omission notice (or just its marker) instead of breaking the cap.
	if tokens > budget {
		clear(sysModes)
		clear(reqModes)
		text = fmt.Sprintf("%d records omitted; raise --budget\n", uniqueRecordCount(pkt))
		tokens = EstimateTokens(text)
		if tokens > budget {
			text = omissionMarker
			tokens = EstimateTokens(text)
		}
	}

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

func uniqueRecordCount(pkt Packet) int {
	seen := make(map[string]bool)
	count := 0
	add := func(id string) {
		if id == "" || !seen[id] {
			count++
			seen[id] = true
		}
	}
	for _, s := range pkt.Systems {
		add(s.ID)
	}
	for _, r := range pkt.Requirements {
		add(r.Requirement.ID)
	}
	for _, a := range pkt.ADRs {
		add(a.ID)
	}
	for _, t := range pkt.Terms {
		add(t.ID)
	}
	for _, c := range pkt.KnowledgeChanges {
		add(c.ID)
	}
	return count
}

func writeSystems(b *strings.Builder, systems []SystemSummary, modes []renderMode) {
	if len(systems) == 0 {
		return
	}
	b.WriteString("## Systems\n")
	omitted, first := 0, ""
	for i, s := range systems {
		var label string
		if s.Implementation {
			label = " [implementation]"
		}
		switch modes[i] {
		case renderFull:
			_, _ = fmt.Fprintf(b, "- %s: %s — %s%s\n", s.Slug, s.Title, s.Summary, label)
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
			_, _ = fmt.Fprintf(b, "- %s%s", s.Slug, label)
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

func buildPacketText(pkt Packet, sysModes, reqModes, adrModes, termModes, changeModes []renderMode) string {
	var b strings.Builder
	if pkt.Heading != "" {
		b.WriteString(pkt.Heading)
		b.WriteString("\n\n")
	}

	var labels map[string]string
	if len(pkt.KnowledgeChanges) > 0 {
		inline := make(map[string]bool)
		for i, r := range pkt.Requirements {
			inline[r.Requirement.ID] = reqModes[i] != renderOmitted
		}
		for i, a := range pkt.ADRs {
			inline[a.ID] = adrModes[i] != renderOmitted
		}
		for i, t := range pkt.Terms {
			inline[t.ID] = termModes[i] != renderOmitted
		}
		labels = writeKnowledgeChanges(&b, pkt.KnowledgeChanges, changeModes, inline)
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
				writeFullReq(&b, r, labels[r.Requirement.ID])
			case renderCompact:
				writeCompactReq(&b, r, labels[r.Requirement.ID])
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
		b.WriteString("## ADRs\n")
		for i, a := range pkt.ADRs {
			switch adrModes[i] {
			case renderFull:
				_, _ = fmt.Fprintf(&b, "- %s: %s%s — %s\n", a.ID, a.Title, labels[a.ID], a.Rationale)
			case renderCompact:
				_, _ = fmt.Fprintf(&b, "- %s: %s%s\n", a.ID, a.Title, labels[a.ID])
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
				_, _ = fmt.Fprintf(&b, "- %s **%s**%s: %s\n", t.ID, t.Name, labels[t.ID], t.Definition)
			case renderCompact:
				def := strings.TrimSpace(t.Definition)
				if len(def) > 60 {
					def = strings.TrimSpace(def[:57]) + "..."
				}
				if label := labels[t.ID]; label != "" {
					_, _ = fmt.Fprintf(&b, "- %s **%s**%s: %s\n", t.ID, t.Name, label, def)
				} else {
					_, _ = fmt.Fprintf(&b, "- **%s**: %s\n", t.Name, def)
				}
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

// Show each changed record once: annotate current context inline and give
// changes without a visible body (including deletions) their own section.
func writeKnowledgeChanges(b *strings.Builder, changes []check.KnowledgeChange, modes []renderMode, inline map[string]bool) map[string]string {
	labels := make(map[string]string)
	wroteHeader := false
	omitted := 0
	for i, c := range changes {
		if inline[c.ID] {
			labels[c.ID] = " (knowledge: " + c.Change + c.AssociationSuffix() + ")"
			continue
		}
		if !wroteHeader {
			b.WriteString("## Knowledge Changes\n")
			wroteHeader = true
		}
		if modes[i] == renderOmitted {
			omitted++
			continue
		}
		_, _ = fmt.Fprintf(b, "- %s %s%s", c.Change, c.ID, c.AssociationSuffix())
		if modes[i] == renderFull {
			_, _ = fmt.Fprintf(b, ": %s", c.Title)
		}
		b.WriteString("\n")
	}
	if omitted > 0 {
		_, _ = fmt.Fprintf(b, "+%d knowledge changes omitted; run keel affected or raise --budget\n", omitted)
	}
	if wroteHeader {
		b.WriteString("\n")
	}
	return labels
}

func writeFullReq(b *strings.Builder, r RankedRequirement, label string) {
	req := r.Requirement
	_, _ = fmt.Fprintf(b, "### %s: %s%s\n", req.ID, req.Title, label)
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

func writeCompactReq(b *strings.Builder, r RankedRequirement, label string) {
	req := r.Requirement
	sum := strings.TrimSpace(req.Summary)
	if len(sum) > 80 {
		sum = strings.TrimSpace(sum[:77]) + "..."
	}
	_, _ = fmt.Fprintf(b, "- %s: %s%s — %s\n", req.ID, req.Title, label, sum)
}
