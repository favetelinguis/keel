package graph

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/favetelinguis/keel/internal/model"
)

// CycleError is returned when a dependency or parent cycle is detected in the issue DAG.
type CycleError struct {
	EdgeKind string
	Path     []string
}

func (e *CycleError) Error() string {
	return fmt.Sprintf("cycle detected in %s graph: %s", e.EdgeKind, strings.Join(e.Path, " -> "))
}

// Graph holds the in-memory issue dependency and parent DAG.
type Graph struct {
	issues     []model.Issue
	byID       map[string]model.Issue
	children   map[string][]string // parent -> children
	dependents map[string][]string // blocker -> issues blocked by it
	policy     model.Policy
}

// Build constructs a Graph from issues and policy, returning a *CycleError if any cycle exists.
func Build(issues []model.Issue, pol model.Policy) (*Graph, error) {
	sorted := make([]model.Issue, len(issues))
	copy(sorted, issues)
	sortOldestFirst(sorted)

	g := &Graph{
		issues:     sorted,
		byID:       make(map[string]model.Issue, len(sorted)),
		children:   make(map[string][]string),
		dependents: make(map[string][]string),
		policy:     pol,
	}

	for _, iss := range sorted {
		g.byID[iss.ID] = iss
	}
	for _, iss := range sorted {
		if iss.Parent != "" {
			g.children[iss.Parent] = append(g.children[iss.Parent], iss.ID)
		}
		for _, blocker := range iss.BlockedBy {
			g.dependents[blocker] = append(g.dependents[blocker], iss.ID)
		}
	}

	if err := g.detectCycles(); err != nil {
		return nil, err
	}
	return g, nil
}

// CheckCandidate validates that adding or updating candidate in existing issues introduces no cycle.
func CheckCandidate(existing []model.Issue, candidate model.Issue, pol model.Policy) error {
	merged := make([]model.Issue, 0, len(existing)+1)
	replaced := false
	for _, iss := range existing {
		if iss.ID == candidate.ID {
			merged = append(merged, candidate)
			replaced = true
		} else {
			merged = append(merged, iss)
		}
	}
	if !replaced {
		merged = append(merged, candidate)
	}
	_, err := Build(merged, pol)
	return err
}

func (g *Graph) detectCycles() error {
	if cycle := findCycle(g.issues, func(iss model.Issue) []string {
		return iss.BlockedBy
	}); len(cycle) > 0 {
		return &CycleError{EdgeKind: "blocked_by", Path: cycle}
	}
	if cycle := findCycle(g.issues, func(iss model.Issue) []string {
		if iss.Parent == "" {
			return nil
		}
		return []string{iss.Parent}
	}); len(cycle) > 0 {
		return &CycleError{EdgeKind: "parent", Path: cycle}
	}
	return nil
}

func findCycle(issues []model.Issue, neighbors func(model.Issue) []string) []string {
	byID := make(map[string]model.Issue, len(issues))
	for _, iss := range issues {
		byID[iss.ID] = iss
	}

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(issues))
	var stack []string

	var dfs func(id string) []string
	dfs = func(id string) []string {
		state[id] = visiting
		stack = append(stack, id)
		if iss, ok := byID[id]; ok {
			for _, next := range neighbors(iss) {
				if next == id {
					return []string{id, id}
				}
				if _, exists := byID[next]; !exists {
					continue
				}
				switch state[next] {
				case visiting:
					idx := slices.Index(stack, next)
					cycle := make([]string, 0, len(stack)-idx+1)
					cycle = append(cycle, stack[idx:]...)
					cycle = append(cycle, next)
					return cycle
				case unvisited:
					if c := dfs(next); len(c) > 0 {
						return c
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = visited
		return nil
	}

	for _, iss := range issues {
		if state[iss.ID] == unvisited {
			if c := dfs(iss.ID); len(c) > 0 {
				return c
			}
		}
	}
	return nil
}

// FrontierFilter controls filtering for Graph.Frontier.
type FrontierFilter struct {
	Parent    string
	System    string
	Label     string
	AllTriage bool
	Limit     int
}

// FrontierItem is an actionable issue on the Frontier with graph leverage metrics.
type FrontierItem struct {
	ID                 string    `json:"id"`
	Kind               string    `json:"kind"`
	Title              string    `json:"title"`
	Status             string    `json:"status"`
	Triage             string    `json:"triage,omitempty"`
	Systems            []string  `json:"systems,omitempty"`
	Parent             string    `json:"parent,omitempty"`
	Labels             []string  `json:"labels,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	DirectUnblocks     int       `json:"direct_unblocks"`
	TransitiveUnblocks int       `json:"transitive_unblocks"`
	CriticalPathDepth  int       `json:"critical_path_depth"`
}

// Frontier returns actionable open, unassigned, unblocked issues ordered oldest-first.
func (g *Graph) Frontier(f FrontierFilter) ([]FrontierItem, int) {
	var all []FrontierItem
	for _, iss := range g.issues {
		if !g.isActionable(iss, f.AllTriage) {
			continue
		}
		if f.Parent != "" && !g.isDescendantOf(iss.ID, f.Parent) {
			continue
		}
		if f.System != "" && !slices.Contains(iss.Systems, f.System) {
			continue
		}
		if f.Label != "" && !slices.Contains(iss.Labels, f.Label) {
			continue
		}
		all = append(all, g.toFrontierItem(iss))
	}
	total := len(all)
	if f.Limit > 0 && len(all) > f.Limit {
		all = all[:f.Limit]
	}
	return all, total
}

func (g *Graph) isActionable(iss model.Issue, allTriage bool) bool {
	if iss.Status != "open" || strings.TrimSpace(iss.Assignee) != "" {
		return false
	}
	if len(g.openBlockers(iss)) > 0 {
		return false
	}
	if allTriage {
		return true
	}
	if iss.Triage == "ready-for-agent" {
		return true
	}
	// Active discovery workflow items (non-triage-labeled, no triage state).
	return iss.Triage == "" && model.MatchingNonTriageLabel(iss.Labels, g.policy) != ""
}

func (g *Graph) openBlockers(iss model.Issue) []string {
	var open []string
	for _, b := range iss.BlockedBy {
		if blocker, ok := g.byID[b]; ok && blocker.Status != "closed" {
			open = append(open, b)
		}
	}
	return open
}

func (g *Graph) isDescendantOf(id, ancestor string) bool {
	curr := id
	for {
		iss, ok := g.byID[curr]
		if !ok || iss.Parent == "" {
			return false
		}
		if iss.Parent == ancestor {
			return true
		}
		curr = iss.Parent
	}
}

func (g *Graph) toFrontierItem(iss model.Issue) FrontierItem {
	direct, transitive := g.unblockCounts(iss.ID)
	depth := g.criticalPathDepth(iss.ID)
	return FrontierItem{
		ID:                 iss.ID,
		Kind:               iss.Kind,
		Title:              iss.Title,
		Status:             iss.Status,
		Triage:             iss.Triage,
		Systems:            iss.Systems,
		Parent:             iss.Parent,
		Labels:             iss.Labels,
		CreatedAt:          iss.CreatedAt,
		DirectUnblocks:     direct,
		TransitiveUnblocks: transitive,
		CriticalPathDepth:  depth,
	}
}

func (g *Graph) unblockCounts(id string) (direct int, transitive int) {
	seen := make(map[string]bool)
	var queue []string
	for _, depID := range g.dependents[id] {
		if dep, ok := g.byID[depID]; ok && dep.Status != "closed" {
			direct++
			if !seen[depID] {
				seen[depID] = true
				queue = append(queue, depID)
			}
		}
	}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, depID := range g.dependents[curr] {
			if dep, ok := g.byID[depID]; ok && dep.Status != "closed" && !seen[depID] {
				seen[depID] = true
				queue = append(queue, depID)
			}
		}
	}
	return direct, len(seen)
}

func (g *Graph) criticalPathDepth(id string) int {
	memo := make(map[string]int)
	var dfs func(curr string) int
	dfs = func(curr string) int {
		if v, ok := memo[curr]; ok {
			return v
		}
		maxChild := 0
		for _, depID := range g.dependents[curr] {
			if dep, ok := g.byID[depID]; ok && dep.Status != "closed" {
				if d := dfs(depID); d > maxChild {
					maxChild = d
				}
			}
		}
		memo[curr] = 1 + maxChild
		return memo[curr]
	}
	return dfs(id)
}

func sortOldestFirst(issues []model.Issue) {
	sort.Slice(issues, func(i, j int) bool {
		if !issues[i].CreatedAt.Equal(issues[j].CreatedAt) {
			return issues[i].CreatedAt.Before(issues[j].CreatedAt)
		}
		return issues[i].ID < issues[j].ID
	})
}
