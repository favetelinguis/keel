package contextpkt_test

import (
	"strings"
	"testing"

	"github.com/favetelinguis/keel/internal/contextpkt"
	"github.com/favetelinguis/keel/internal/model"
)

func TestRankForPathsSpecificity(t *testing.T) {
	reqs := []model.Requirement{
		{
			ID:           "REQ-20260418-0004",
			Title:        "System-level auth flow",
			System:       "auth",
			Status:       model.ReqStatusActive,
			Level:        model.ReqLevelBehavior,
			Verification: model.ReqVerificationAutomated,
			Summary:      "Auth system overview.",
			Scope:        []string{"docs/**"},
		},
		{
			ID:           "REQ-20260418-0003",
			Title:        "Broad glob standard",
			System:       "auth",
			Status:       model.ReqStatusActive,
			Level:        model.ReqLevelInvariant,
			Verification: model.ReqVerificationReview,
			Summary:      "Applies to all internal go files.",
			Scope:        []string{"internal/**/*.go"},
		},
		{
			ID:           "REQ-20260418-0002",
			Title:        "Narrow glob standard",
			System:       "auth",
			Status:       model.ReqStatusActive,
			Level:        model.ReqLevelInvariant,
			Verification: model.ReqVerificationReview,
			Summary:      "Applies to auth package go files.",
			Scope:        []string{"internal/auth/*.go"},
		},
		{
			ID:           "REQ-20260418-0001",
			Title:        "Exact path login invariant",
			System:       "auth",
			Status:       model.ReqStatusActive,
			Level:        model.ReqLevelInvariant,
			Verification: model.ReqVerificationAutomated,
			Summary:      "Login must hash passwords.",
			ImplementedBy: []model.CodeAnchor{
				{Path: "internal/auth/login.go", How: "verifies password hash"},
			},
		},
		{
			ID:           "REQ-20260418-0005",
			Title:        "Deprecated req should be ignored",
			System:       "auth",
			Status:       model.ReqStatusDeprecated,
			Level:        model.ReqLevelInvariant,
			Verification: model.ReqVerificationAutomated,
			Summary:      "Old rule.",
			ImplementedBy: []model.CodeAnchor{
				{Path: "internal/auth/login.go", How: "old"},
			},
		},
	}

	ranked := contextpkt.RankForPaths(reqs, []string{"internal/auth/login.go"})
	wantIDs := []string{
		"REQ-20260418-0001", // exact implemented_by
		"REQ-20260418-0002", // narrowest scope glob (internal/auth/*.go)
		"REQ-20260418-0003", // broader scope glob (internal/**/*.go)
		"REQ-20260418-0004", // matching system level: behavior
	}
	if len(ranked) != len(wantIDs) {
		t.Fatalf("got %d ranked reqs, want %d: %+v", len(ranked), len(wantIDs), ranked)
	}
	for i, want := range wantIDs {
		if ranked[i].Requirement.ID != want {
			t.Errorf("ranked[%d].ID = %s, want %s", i, ranked[i].Requirement.ID, want)
		}
	}
}

func TestFormatPacketBudgetCompactionAndTruncation(t *testing.T) {
	reqs := []contextpkt.RankedRequirement{
		{
			Requirement: model.Requirement{
				ID:           "REQ-20260418-aaaa",
				Title:        "Primary Exact Invariant",
				Level:        model.ReqLevelInvariant,
				Verification: model.ReqVerificationAutomated,
				Summary:      "Primary invariant that must always be preserved in full when possible.",
				Must:         []string{"Always validate input tokens before proceeding."},
			},
			MatchReason: "exact:internal/auth/login.go",
		},
		{
			Requirement: model.Requirement{
				ID:           "REQ-20260418-bbbb",
				Title:        "Secondary Glob Standard",
				Level:        model.ReqLevelInvariant,
				Verification: model.ReqVerificationReview,
				Summary:      strings.Repeat("Secondary rule detail explaining review expectations. ", 6),
				Must:         []string{"Keep error messages actionable and concise."},
			},
			MatchReason: "scope:internal/auth/*.go",
		},
		{
			Requirement: model.Requirement{
				ID:           "REQ-20260418-cccc",
				Title:        "Tertiary System Flow",
				Level:        model.ReqLevelBehavior,
				Verification: model.ReqVerificationAutomated,
				Summary:      strings.Repeat("Tertiary system flow description with many words. ", 6),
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
	if omitted.OmittedSystems != 2 || !strings.Contains(omitted.Text, "+2 more omitted; run keel show beta") {
		t.Fatalf("expected omission footer: %+v", omitted)
	}
}
