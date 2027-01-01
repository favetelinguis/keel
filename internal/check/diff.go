package check

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/favetelinguis/keel/internal/model"
	"gopkg.in/yaml.v3"
)

// KnowledgeChange describes a tracked record delta, not implementation ownership.
// Systems is the union of the applicable memberships on both sides.
type KnowledgeChange struct {
	ID            string           `json:"id"`
	Type          model.EntityType `json:"type"`
	Title         string           `json:"title"`
	Change        string           `json:"change"`
	Systems       []string         `json:"systems,omitempty"`
	BeforeSystems []string         `json:"before_systems,omitempty"`
	AfterSystems  []string         `json:"after_systems,omitempty"`
}

// AssociationSuffix formats membership without implying ownership of a global Term.
func (c KnowledgeChange) AssociationSuffix() string {
	if len(c.Systems) == 0 {
		return ""
	}
	before, after := strings.Join(c.BeforeSystems, ", "), strings.Join(c.AfterSystems, ", ")
	if c.Change == "modified" && before != after {
		return " [" + before + " → " + after + "]"
	}
	return " [" + strings.Join(c.Systems, ", ") + "]"
}

// GitImpact separates implementation paths from Store deltas. Without a base,
// it considers both HEAD-to-index and index-to-worktree; untracked files are ignored.
func GitImpact(root, baseRef string) (paths []string, knowledge []KnowledgeChange, err error) {
	var comparisons [][]string
	if base := strings.TrimSpace(baseRef); base != "" {
		ref, err := runGit(root, "rev-parse", "--verify", "--end-of-options", base+"^{tree}")
		if err != nil {
			return nil, nil, err
		}
		comparisons = [][]string{{strings.TrimSpace(string(ref))}}
	} else {
		comparisons = [][]string{{"--cached"}, nil}
	}

	seenPaths := map[string]bool{}
	deltas := map[string]blobDelta{}
	add := func(path, before, after string) {
		if _, _, ok := knowledgePath(path); !ok {
			return
		}
		if prior, ok := deltas[path]; ok {
			before = prior.before
			// An indexed addition can have been deleted from the worktree.
			// It is still a staged change, so use the indexed record in that case.
			if before == "" && after == "" {
				after = prior.after
			}
		}
		deltas[path] = blobDelta{before, after}
	}
	for _, comparison := range comparisons {
		args := append([]string{"diff", "--raw", "--no-abbrev", "-z"}, comparison...)
		out, err := runGit(root, append(args, "--")...)
		if err != nil {
			return nil, nil, err
		}
		// Each raw entry is a NUL-delimited header and one path (two for renames/copies).
		fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
		for len(fields) > 1 {
			header, path := strings.Fields(fields[0]), fields[1]
			fields = fields[2:]
			if len(header) != 5 {
				return nil, nil, fmt.Errorf("unexpected Git diff header %q", header)
			}
			before, after := header[2], header[3]
			switch header[4][0] {
			case 'A':
				before = ""
			case 'D':
				after = ""
			case 'R', 'C':
				if len(fields) == 0 {
					return nil, nil, fmt.Errorf("missing Git diff destination for %q", path)
				}
				if header[4][0] == 'R' {
					add(path, before, "")
				}
				path, fields = fields[0], fields[1:]
				before = ""
			case 'U':
				// Unmerged index entries have no single before/after record.
				before, after = "", ""
			}
			if norm := NormalizeRepoPath(path); norm != "" && norm != ".keel" && !strings.HasPrefix(norm, ".keel/") {
				seenPaths[norm] = true
			} else if before != "" || after != "" {
				add(path, before, after)
			}
		}
	}
	for p := range seenPaths {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	for path, delta := range deltas {
		change, err := readKnowledgeChange(root, path, delta)
		if err != nil {
			return nil, nil, err
		}
		knowledge = append(knowledge, change)
	}
	slices.SortFunc(knowledge, func(a, b KnowledgeChange) int { return strings.Compare(a.ID, b.ID) })
	return paths, knowledge, nil
}

type blobDelta struct{ before, after string }

func knowledgePath(path string) (model.EntityType, string, bool) {
	parts := strings.Split(path, "/")
	if len(parts) != 3 || parts[0] != ".keel" || !strings.HasSuffix(parts[2], ".yaml") {
		return "", "", false
	}
	kind, id := model.EntityType(parts[1]), strings.TrimSuffix(parts[2], ".yaml")
	switch kind {
	case model.TypeSystem, model.TypeReq, model.TypeADR, model.TypeTerm:
		return kind, id, model.ValidateID(id, kind) == nil
	default:
		return "", "", false
	}
}

func readKnowledgeChange(root, path string, delta blobDelta) (KnowledgeChange, error) {
	kind, id, _ := knowledgePath(path)
	before, err := readKnowledgeSide(root, path, kind, delta.before)
	if err != nil {
		return KnowledgeChange{}, err
	}
	after, err := readKnowledgeSide(root, path, kind, delta.after)
	if err != nil {
		return KnowledgeChange{}, err
	}
	c := KnowledgeChange{ID: id, Type: kind, Title: after.Title, Change: "modified", BeforeSystems: before.Systems, AfterSystems: after.Systems}
	switch {
	case delta.before == "":
		c.Change = "added"
	case delta.after == "":
		c.Change, c.Title = "deleted", before.Title
	}
	c.Systems = append(slices.Clone(c.BeforeSystems), c.AfterSystems...)
	slices.Sort(c.Systems)
	c.Systems = slices.Compact(c.Systems)
	return c, nil
}

// Only project fields needed to identify the change. Historical records are not
// loaded into the current Store or validated against its current schema.
type knowledgeSide struct {
	Title   string   `yaml:"title"`
	Name    string   `yaml:"name"`
	Slug    string   `yaml:"slug"`
	Systems []string `yaml:"systems"`
}

func readKnowledgeSide(root, path string, kind model.EntityType, oid string) (knowledgeSide, error) {
	var side knowledgeSide
	if oid == "" {
		return side, nil
	}
	var data []byte
	var err error
	if strings.Trim(oid, "0") == "" {
		data, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	} else {
		data, err = runGit(root, "cat-file", "blob", oid)
	}
	if err == nil {
		err = yaml.Unmarshal(data, &side)
	}
	if err != nil {
		return side, fmt.Errorf("read changed knowledge %s: %w", path, err)
	}
	switch kind {
	case model.TypeSystem:
		side.Systems = nil
		if side.Slug != "" {
			side.Systems = []string{side.Slug}
		}
	case model.TypeTerm:
		side.Title, side.Systems = side.Name, nil
	}
	slices.Sort(side.Systems)
	side.Systems = slices.Compact(side.Systems)
	return side, nil
}

func runGit(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(exit.Stderr)))
	}
	return out, err
}
