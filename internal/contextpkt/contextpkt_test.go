package contextpkt_test

import (
	"strings"
	"testing"

	"github.com/favetelinguis/keel/internal/check"
	"github.com/favetelinguis/keel/internal/contextpkt"
	"github.com/favetelinguis/keel/internal/model"
)

func TestFormatPacketBudgetCompactionAndTruncation(t *testing.T) {
	reqs := []contextpkt.RankedRequirement{
		{
			Requirement: model.Requirement{
				ID:      "REQ-20260418-aaaa",
				Title:   "Primary Exact Invariant",
				Summary: "Primary invariant that must always be preserved in full when possible.",
				Must:    []string{"Always validate input tokens before proceeding."},
			},
			MatchReason: "explicit:REQ-20260418-0001",
		},
		{
			Requirement: model.Requirement{
				ID:      "REQ-20260418-bbbb",
				Title:   "Secondary Glob Standard",
				Summary: strings.Repeat("Secondary rule detail explaining review expectations. ", 6),
				Must:    []string{"Keep error messages actionable and concise."},
			},
			MatchReason: "system:auth",
		},
		{
			Requirement: model.Requirement{
				ID:      "REQ-20260418-cccc",
				Title:   "Tertiary System Flow",
				Summary: strings.Repeat("Tertiary system flow description with many words. ", 6),
			},
			MatchReason: "system:auth",
		},
	}

	pkt := contextpkt.Packet{
		Requirements: reqs,
		BudgetTokens: 120,
	}

	rendered := contextpkt.Render(pkt)
	if rendered.Tokens > 120 {
		t.Errorf("rendered tokens %d exceeded budget 120:\n%s", rendered.Tokens, rendered.Text)
	}
	if !strings.Contains(rendered.Text, "REQ-20260418-aaaa") {
		t.Errorf("expected highest-ranked req in output:\n%s", rendered.Text)
	}
	if rendered.OmittedCount == 0 && rendered.CompactedCount == 0 {
		t.Errorf("expected compaction or omission under tight budget 120:\n%s", rendered.Text)
	}

	// Tighter budget forces omission and explicit truncation footer.
	pkt.BudgetTokens = 60
	tight := contextpkt.Render(pkt)
	if tight.OmittedCount == 0 {
		t.Fatalf("expected omitted reqs under budget 60, got 0:\n%s", tight.Text)
	}
	if !strings.Contains(tight.Text, "more omitted; run keel show") || !strings.Contains(tight.Text, "or raise --budget") {
		t.Errorf("expected explicit truncation footer, got:\n%s", tight.Text)
	}
}

func TestRenderFallbackCountsUniqueOmittedRecords(t *testing.T) {
	pkt := contextpkt.Packet{
		BudgetTokens: 10,
		Systems:      []contextpkt.SystemSummary{{ID: "SYS-20260418-0001", Slug: "worker"}},
		Requirements: []contextpkt.RankedRequirement{{Requirement: model.Requirement{ID: "REQ-20260418-0001"}}},
		ADRs:         []contextpkt.ADRSummary{{ID: "ADR-20260418-0001"}},
		Terms:        []contextpkt.TermDefinition{{ID: "TERM-20260418-0001"}},
		KnowledgeChanges: []check.KnowledgeChange{
			{ID: "SYS-20260418-0001"},
			{ID: "REQ-20260418-0001"},
			{ID: "ADR-20260418-0001"},
			{ID: "TERM-20260418-0001"},
			{ID: "TERM-20260418-0002", Change: "deleted"},
		},
	}
	out := contextpkt.Render(pkt)
	if out.Text != "5 records omitted; raise --budget\n" || out.Tokens > pkt.BudgetTokens ||
		out.OmittedSystems != 1 || out.OmittedCount != 1 || out.FirstOmittedID != "REQ-20260418-0001" {
		t.Fatalf("expected bounded fallback counting each record once: %+v", out)
	}
}

func TestRenderCompactsThenOmitsSystems(t *testing.T) {
	var systems []contextpkt.SystemSummary
	for _, slug := range []string{"alpha", "beta", "gamma"} {
		systems = append(systems, contextpkt.SystemSummary{
			Slug: slug, Title: slug, Summary: strings.Repeat("s", 120),
			DependsOn: []model.Dependency{{System: "base", Contract: "calls"}},
		})
	}

	compact := contextpkt.Render(contextpkt.Packet{Systems: systems, BudgetTokens: 40})
	if compact.CompactedSystems != 3 || compact.OmittedSystems != 0 || !strings.Contains(compact.Text, "- gamma -> base\n") {
		t.Fatalf("expected compaction only: %+v", compact)
	}
	omitted := contextpkt.Render(contextpkt.Packet{Systems: systems, BudgetTokens: 1})
	if omitted.OmittedSystems != 3 || omitted.Tokens != 1 || omitted.Text != "...\n" {
		t.Fatalf("expected a bounded omission marker: %+v", omitted)
	}
}

func TestRenderDoesNotLetADRsAndTermsStarveRequirements(t *testing.T) {
	var reqs []contextpkt.RankedRequirement
	for _, id := range []string{"REQ-20260418-0001", "REQ-20260418-0002", "REQ-20260418-0003", "REQ-20260418-0004"} {
		reqs = append(reqs, contextpkt.RankedRequirement{
			Requirement: model.Requirement{
				ID: id, Title: "Requirement " + id, Summary: "Concise invariant summary.",
			},
		})
	}
	var adrs []contextpkt.ADRSummary
	for _, id := range []string{"ADR-20260418-0001", "ADR-20260418-0002", "ADR-20260418-0003", "ADR-20260418-0004", "ADR-20260418-0005"} {
		adrs = append(adrs, contextpkt.ADRSummary{
			ID: id, Title: "Decision " + id, Rationale: strings.Repeat("Long architectural decision rationale text. ", 4),
		})
	}
	var terms []contextpkt.TermDefinition
	for _, id := range []string{"TERM-20260418-0001", "TERM-20260418-0002", "TERM-20260418-0003", "TERM-20260418-0004", "TERM-20260418-0005"} {
		terms = append(terms, contextpkt.TermDefinition{
			ID: id, Name: "Term" + id[len(id)-1:], Definition: strings.Repeat("Detailed domain definition prose for this concept. ", 4),
		})
	}

	rendered := contextpkt.Render(contextpkt.Packet{
		Heading:      "# Context Packet (issue ISS-20260418-0001)",
		Requirements: reqs,
		ADRs:         adrs,
		Terms:        terms,
		BudgetTokens: 280,
	})
	if rendered.OmittedCount > 0 {
		t.Fatalf("expected ADRs/Terms to compact or omit before dropping requirements, got %d omitted reqs:\n%s",
			rendered.OmittedCount, rendered.Text)
	}
	for _, r := range reqs {
		if !strings.Contains(rendered.Text, r.Requirement.ID) {
			t.Fatalf("expected %s to remain visible:\n%s", r.Requirement.ID, rendered.Text)
		}
	}
	if rendered.Tokens > 280 {
		t.Fatalf("rendered tokens %d exceeded budget 280:\n%s", rendered.Tokens, rendered.Text)
	}
}
