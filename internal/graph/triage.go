package graph

import (
	"sort"
	"strings"
	"time"

	"github.com/favetelinguis/keel/internal/model"
)

// TriageItem is a summary of an issue in a triage bucket.
type TriageItem struct {
	ID                  string    `json:"id"`
	Kind                string    `json:"kind"`
	Title               string    `json:"title"`
	Status              string    `json:"status"`
	Systems             []string  `json:"systems,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	HasNewActivity      bool      `json:"has_new_activity,omitempty"`
	CommentsSinceTriage int       `json:"comments_since_triage,omitempty"`
}

// TriageReport contains Matt's four attention buckets in oldest-first order.
type TriageReport struct {
	NeedsTriage   []TriageItem   `json:"needs_triage"`
	NeedsInfo     []TriageItem   `json:"needs_info"`
	ReadyForAgent []FrontierItem `json:"ready_for_agent"`
	ReadyForHuman []TriageItem   `json:"ready_for_human"`
}

// Triage computes the four attention buckets in oldest-first order.
func (g *Graph) Triage() TriageReport {
	rep := TriageReport{
		NeedsTriage:   []TriageItem{},
		NeedsInfo:     []TriageItem{},
		ReadyForAgent: []FrontierItem{},
		ReadyForHuman: []TriageItem{},
	}

	for _, iss := range g.issues {
		if iss.Status == "closed" {
			continue
		}
		switch iss.Triage {
		case "needs-triage":
			rep.NeedsTriage = append(rep.NeedsTriage, toTriageItem(iss))
		case "needs-info":
			item := toTriageItem(iss)
			item.CommentsSinceTriage = commentsSinceLatestTriageNote(iss.Comments)
			item.HasNewActivity = item.CommentsSinceTriage > 0
			rep.NeedsInfo = append(rep.NeedsInfo, item)
		case "ready-for-agent":
			if g.isActionable(iss, false) {
				rep.ReadyForAgent = append(rep.ReadyForAgent, g.toFrontierItem(iss))
			}
		case "ready-for-human":
			rep.ReadyForHuman = append(rep.ReadyForHuman, toTriageItem(iss))
		}
	}
	return rep
}

// NextFrontier returns the single highest-leverage next Frontier item deterministically.
func (g *Graph) NextFrontier() (FrontierItem, bool) {
	items, _ := g.Frontier(FrontierFilter{})
	if len(items) == 0 {
		return FrontierItem{}, false
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.TransitiveUnblocks != b.TransitiveUnblocks {
			return a.TransitiveUnblocks > b.TransitiveUnblocks
		}
		if a.CriticalPathDepth != b.CriticalPathDepth {
			return a.CriticalPathDepth > b.CriticalPathDepth
		}
		if a.DirectUnblocks != b.DirectUnblocks {
			return a.DirectUnblocks > b.DirectUnblocks
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})
	return items[0], true
}

func toTriageItem(iss model.Issue) TriageItem {
	return TriageItem{
		ID:        iss.ID,
		Kind:      iss.Kind,
		Title:     iss.Title,
		Status:    iss.Status,
		Systems:   iss.Systems,
		CreatedAt: iss.CreatedAt,
	}
}

func commentsSinceLatestTriageNote(comments []model.Comment) int {
	lastTriageIdx := -1
	for i, c := range comments {
		lower := strings.ToLower(c.Body)
		if strings.Contains(lower, "triage note") || strings.Contains(lower, "triage:") {
			lastTriageIdx = i
		}
	}
	if lastTriageIdx == -1 || lastTriageIdx == len(comments)-1 {
		return 0
	}
	return len(comments) - 1 - lastTriageIdx
}
