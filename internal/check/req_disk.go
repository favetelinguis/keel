package check

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

func checkRequirementsDisk(st *store.Store, ls *loadedStore, report *Report) error {
	if len(ls.reqs) == 0 {
		return nil
	}

	repoFiles, err := collectRepoFiles(st.RootDir())
	if err != nil {
		return err
	}

	for _, lr := range ls.reqs {
		req := lr.req
		checkAnchorsOnDisk(st.RootDir(), lr, "implemented_by", req.ImplementedBy, report)
		checkAnchorsOnDisk(st.RootDir(), lr, "verified_by", req.VerifiedBy, report)

		for _, g := range req.Scope {
			if strings.TrimSpace(g) == "" {
				continue
			}
			matched := false
			for _, rf := range repoFiles {
				if MatchGlob(g, rf) {
					matched = true
					break
				}
			}
			if !matched {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "req_scope_empty",
					ID:       req.ID,
					Path:     lr.path,
					Message:  fmt.Sprintf("scope glob %q matches 0 repository files", g),
					Hint:     fmt.Sprintf("update scope[] in %s to match existing files", lr.path),
				})
			}
		}

		if req.Status == model.ReqStatusActive {
			if len(req.ImplementedBy) == 0 && len(req.Scope) == 0 {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "req_unanchored",
					ID:       req.ID,
					Path:     lr.path,
					Message:  fmt.Sprintf("active requirement %s must declare at least one implemented_by anchor or scope glob", req.ID),
					Hint:     fmt.Sprintf("add implemented_by[] or scope[] to %s, or set status: deprecated", lr.path),
				})
			}
			if req.Verification == model.ReqVerificationAutomated && len(req.VerifiedBy) == 0 {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "req_missing_verified_by",
					ID:       req.ID,
					Path:     lr.path,
					Message:  fmt.Sprintf("active automated requirement %s must declare at least one verified_by anchor", req.ID),
					Hint:     fmt.Sprintf("add verified_by[] to %s or change verification to review", lr.path),
				})
			}
		}
	}

	return nil
}

func checkAnchorsOnDisk(repoRoot string, lr loadedReq, field string, anchors []model.CodeAnchor, report *Report) {
	for i, a := range anchors {
		norm := NormalizeRepoPath(a.Path)
		if norm == "" {
			continue
		}
		absPath := filepath.Join(repoRoot, filepath.FromSlash(norm))
		info, err := os.Stat(absPath)
		if err != nil || info.IsDir() {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "req_anchor_path",
				ID:       lr.req.ID,
				Path:     lr.path,
				Message:  fmt.Sprintf("%s[%d].path %q does not exist as a file on disk", field, i, a.Path),
				Hint:     fmt.Sprintf("update %s[%d].path in %s to an existing file", field, i, lr.path),
			})
			continue
		}
		if sym := strings.TrimSpace(a.Symbol); sym != "" {
			ok, err := VerifySymbolInFile(absPath, sym)
			if err != nil {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "req_anchor_symbol",
					ID:       lr.req.ID,
					Path:     lr.path,
					Message:  fmt.Sprintf("failed to read %s[%d].path %q for symbol %q: %v", field, i, a.Path, sym, err),
				})
				continue
			}
			if !ok {
				report.Add(Diagnostic{
					Severity: SeverityError,
					Rule:     "req_anchor_symbol",
					ID:       lr.req.ID,
					Path:     lr.path,
					Message:  fmt.Sprintf("%s[%d].symbol %q not found in %q", field, i, sym, a.Path),
					Hint:     fmt.Sprintf("verify the symbol name in %s or update %s", a.Path, lr.path),
				})
			}
		}
	}
}

func collectRepoFiles(repoRoot string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == store.DirName {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(repoRoot, p)
		if err != nil {
			return err
		}
		files = append(files, NormalizeRepoPath(rel))
		return nil
	})
	return files, err
}
