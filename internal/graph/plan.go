package graph

import (
	"fmt"
	"sort"
	"time"

	"github.com/favetelinguis/keel/internal/model"
)

// TrackItem is an open issue belonging to a parallel execution track.
type TrackItem struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	Triage       string    `json:"triage,omitempty"`
	OnFrontier   bool      `json:"on_frontier"`
	OpenBlockers []string  `json:"open_blockers,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Track is an independent connected component of open work safe for a parallel worktree.
type Track struct {
	TrackID int         `json:"track_id"`
	Items   []TrackItem `json:"items"`
}

// PlanReport groups all open issues into independent parallel execution tracks.
type PlanReport struct {
	Tracks []Track `json:"tracks"`
}

// BlockedItem is a non-closed issue with its non-closed blockers.
type BlockedItem struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	Triage       string   `json:"triage,omitempty"`
	OpenBlockers []string `json:"open_blockers"`
}

// EpicReport shows child completion rollup and actionable Frontier within an epic.
type EpicReport struct {
	EpicID       string         `json:"epic_id"`
	Title        string         `json:"title"`
	Total        int            `json:"total"`
	Done         int            `json:"done"`
	PercentDone  int            `json:"percent_done"`
	Frontier     []FrontierItem `json:"frontier"`
	OpenChildren []TrackItem    `json:"open_children"`
}

// Plan groups non-closed issues into independent connected components (parallel execution tracks).
func (g *Graph) Plan() PlanReport {
	openSet := make(map[string]model.Issue)
	for _, iss := range g.issues {
		if iss.Status != "closed" {
			openSet[iss.ID] = iss
		}
	}

	// Build undirected adjacency among open issues across parent and blocked_by edges.
	adj := make(map[string][]string, len(openSet))
	addEdge := func(a, b string) {
		if _, okA := openSet[a]; !okA {
			return
		}
		if _, okB := openSet[b]; !okB {
			return
		}
		adj[a] = append(adj[a], b)
		adj[b] = append(adj[b], a)
	}
	for _, iss := range g.issues {
		if iss.Status == "closed" {
			continue
		}
		if iss.Parent != "" {
			addEdge(iss.ID, iss.Parent)
		}
		for _, b := range iss.BlockedBy {
			addEdge(iss.ID, b)
		}
	}

	visited := make(map[string]bool, len(openSet))
	var components [][]model.Issue

	for _, iss := range g.issues {
		if iss.Status == "closed" || visited[iss.ID] {
			continue
		}
		var comp []model.Issue
		queue := []string{iss.ID}
		visited[iss.ID] = true
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			comp = append(comp, openSet[curr])
			for _, nxt := range adj[curr] {
				if !visited[nxt] {
					visited[nxt] = true
					queue = append(queue, nxt)
				}
			}
		}
		sortOldestFirst(comp)
		components = append(components, comp)
	}

	// Sort tracks deterministically by oldest issue created_at, then ID.
	sort.Slice(components, func(i, j int) bool {
		a, b := components[i][0], components[j][0]
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})

	tracks := make([]Track, 0, len(components))
	for i, comp := range components {
		items := make([]TrackItem, 0, len(comp))
		for _, iss := range comp {
			items = append(items, g.toTrackItem(iss))
		}
		tracks = append(tracks, Track{
			TrackID: i + 1,
			Items:   items,
		})
	}
	return PlanReport{Tracks: tracks}
}

// Blocked returns all non-closed issues that have at least one non-closed blocker.
func (g *Graph) Blocked() []BlockedItem {
	res := []BlockedItem{}
	for _, iss := range g.issues {
		if iss.Status == "closed" {
			continue
		}
		open := g.openBlockers(iss)
		if len(open) == 0 {
			continue
		}
		res = append(res, BlockedItem{
			ID:           iss.ID,
			Title:        iss.Title,
			Status:       iss.Status,
			Triage:       iss.Triage,
			OpenBlockers: open,
		})
	}
	return res
}

// EpicPlan computes child completion rollup and actionable Frontier for the given epic ID.
func (g *Graph) EpicPlan(epicID string) (EpicReport, error) {
	epic, ok := g.byID[epicID]
	if !ok {
		return EpicReport{}, fmt.Errorf("epic %s not found", epicID)
	}

	var total, done int
	openChildren := []TrackItem{}
	for _, iss := range g.issues {
		if !g.isDescendantOf(iss.ID, epicID) {
			continue
		}
		total++
		if iss.Status == "closed" {
			done++
		} else {
			openChildren = append(openChildren, g.toTrackItem(iss))
		}
	}

	frontier, _ := g.Frontier(FrontierFilter{Parent: epicID})
	if frontier == nil {
		frontier = []FrontierItem{}
	}

	pct := 0
	if total > 0 {
		pct = (done * 100) / total
	}

	return EpicReport{
		EpicID:       epic.ID,
		Title:        epic.Title,
		Total:        total,
		Done:         done,
		PercentDone:  pct,
		Frontier:     frontier,
		OpenChildren: openChildren,
	}, nil
}

func (g *Graph) toTrackItem(iss model.Issue) TrackItem {
	return TrackItem{
		ID:           iss.ID,
		Kind:         iss.Kind,
		Title:        iss.Title,
		Status:       iss.Status,
		Triage:       iss.Triage,
		OnFrontier:   g.isActionable(iss, false),
		OpenBlockers: g.openBlockers(iss),
		CreatedAt:    iss.CreatedAt,
	}
}
