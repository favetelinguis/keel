package check

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/favetelinguis/keel/internal/store"
)

// RepoTree is a snapshot of the repository paths that scope[] entries can anchor to.
type RepoTree struct {
	Files      []string
	dirs       []string
	submodules []string // declared in .gitmodules
}

// ScanRepoTree walks repoRoot, skipping .git and the Store.
func ScanRepoTree(repoRoot string) (RepoTree, error) {
	var tree RepoTree
	err := filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != repoRoot && isScopeMetadata(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(repoRoot, p)
		if err != nil {
			return err
		}
		norm := NormalizeRepoPath(rel)
		switch {
		case norm == "":
		case d.IsDir():
			tree.dirs = append(tree.dirs, norm)
		default:
			tree.Files = append(tree.Files, norm)
		}
		return nil
	})
	if err != nil {
		return RepoTree{}, err
	}
	data, err := os.ReadFile(filepath.Join(repoRoot, ".gitmodules"))
	if err != nil && !os.IsNotExist(err) {
		return RepoTree{}, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, val, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "path" {
			if p := NormalizeRepoPath(val); p != "" && scopePathProblem(filepath.ToSlash(strings.TrimSpace(val))) == "" {
				tree.submodules = append(tree.submodules, p)
			}
		}
	}
	return tree, nil
}

func isScopeMetadata(segment string) bool {
	return segment == ".git" || segment == store.DirName
}

func scopePathProblem(pattern string) string {
	for segment := range strings.SplitSeq(pattern, "/") {
		if isScopeMetadata(segment) {
			return ".git and .keel are excluded"
		}
		if segment == ".." {
			return "must be repository-relative without '..' segments"
		}
	}
	if strings.HasPrefix(pattern, "/") || filepath.VolumeName(pattern) != "" {
		return "must be repository-relative"
	}
	if strings.ContainsRune(pattern, 0) {
		return "must not contain a NUL byte"
	}
	if pattern == "" {
		return "must not be blank"
	}
	return ""
}

// ValidateScope checks that a supplied System scope entry denotes a real repository path.
func (t RepoTree) ValidateScope(pattern string) error {
	p := filepath.ToSlash(strings.TrimSpace(pattern))
	problem := scopePathProblem(p)
	if problem == "" && !t.anchored(p) {
		problem = "matches nothing in the repository (.git and .keel are excluded)"
	}
	if problem != "" {
		return fmt.Errorf("scope entry %q %s; correct the path or omit scope until real paths exist", pattern, problem)
	}
	return nil
}

func (t RepoTree) anchored(pattern string) bool {
	if pattern == "." || pattern == "./" {
		return true
	}
	match := func(p string) bool { return MatchScope(pattern, p) }
	if strings.HasSuffix(strings.TrimSpace(pattern), "/") {
		return slices.ContainsFunc(t.dirs, match) || slices.ContainsFunc(t.submodules, match)
	}
	return slices.ContainsFunc(t.Files, match) || slices.ContainsFunc(t.dirs, match) ||
		slices.ContainsFunc(t.submodules, func(sub string) bool { return coversSubmodule(pattern, sub) })
}

// units returns the paths ownership is compared on: every file, plus empty
// directories and submodules that hold no scanned file.
func (t RepoTree) units() []string {
	occupied := make(map[string]bool)
	for _, p := range append(slices.Clone(t.Files), t.dirs...) {
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			occupied[d] = true
		}
	}
	set := make(map[string]bool)
	for _, f := range t.Files {
		set[f] = true
	}
	for _, d := range append(slices.Clone(t.dirs), t.submodules...) {
		if !occupied[d] {
			set[d] = true
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Covered returns the repository paths owned by scope[].
func (t RepoTree) Covered(scope []string) []string {
	var out []string
	for _, u := range t.units() {
		if t.Owns(scope, u) {
			out = append(out, u)
		}
	}
	return out
}

// Owns reports whether scope[] covers repoPath, including files inside a
// submodule matched by a glob.
func (t RepoTree) Owns(scope []string, repoPath string) bool {
	target := NormalizeRepoPath(repoPath)
	if scopePathProblem(target) != "" {
		return false
	}
	for _, pat := range scope {
		if MatchScope(pat, repoPath) {
			return true
		}
		for _, sub := range t.submodules {
			if (target == sub || strings.HasPrefix(target, sub+"/")) && coversSubmodule(pat, sub) {
				return true
			}
		}
	}
	return false
}

// coversSubmodule reports whether pattern owns the submodule as a whole, so
// that results do not depend on whether it is checked out.
func coversSubmodule(pattern, sub string) bool {
	return MatchScope(pattern, sub) || strings.TrimSuffix(strings.TrimSpace(pattern), "/**") == sub
}

// MatchScope is MatchGlob where a literal entry also covers everything beneath it.
func MatchScope(pattern, repoPath string) bool {
	if p := strings.TrimSpace(pattern); p == "." || p == "./" {
		return NormalizeRepoPath(repoPath) != ""
	}
	if MatchGlob(pattern, repoPath) {
		return true
	}
	if strings.ContainsAny(pattern, "*?") {
		return false
	}
	p := NormalizeRepoPath(pattern)
	target := NormalizeRepoPath(repoPath)
	return p != "" && (target == p || strings.HasPrefix(target, p+"/"))
}
