package check

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

// checkADRSeals runs Layer 1 immutability verification: every accepted ADR's
// canonical YAML must match its embedded sha256 seal.
func checkADRSeals(ls *loadedStore, report *Report) {
	for _, la := range ls.adrs {
		if la.adr.Status != model.ADRStatusAccepted {
			continue
		}
		computed, err := la.adr.ComputeSeal()
		if err != nil {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "adr_seal",
				ID:       la.adr.ID,
				Path:     la.path,
				Message:  fmt.Sprintf("failed to compute ADR seal: %v", err),
			})
			continue
		}
		if computed != la.adr.Seal {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "adr_seal",
				ID:       la.adr.ID,
				Path:     la.path,
				Message:  fmt.Sprintf("accepted ADR %s seal mismatch (embedded %s, computed %s); accepted ADRs are immutable", la.adr.ID, la.adr.Seal, computed),
				Hint:     fmt.Sprintf("revert manual edits to %s and create a new ADR with `supersedes: [%s]` instead", la.path, la.adr.ID),
			})
		}
	}
}

// checkADRGitImmutability runs Layer 2 immutability verification against Git history.
func checkADRGitImmutability(st *store.Store, cfg model.Config, ls *loadedStore, explicitBase string, report *Report) error {
	baseRef, skip, err := resolveBaseRef(st.RootDir(), cfg.DefaultBranch, explicitBase)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}
	report.BaseRef = baseRef

	basePaths, err := gitListADRFiles(st.RootDir(), baseRef)
	if err != nil {
		return err
	}

	for _, relPath := range basePaths {
		if !strings.HasSuffix(relPath, ".yaml") {
			continue
		}
		raw, err := gitShowFile(st.RootDir(), baseRef, relPath)
		if err != nil {
			return err
		}
		var baseADR model.ADR
		if err := yaml.Unmarshal(raw, &baseADR); err != nil {
			continue
		}
		if baseADR.Status != model.ADRStatusAccepted {
			continue
		}

		cur, exists := ls.adrByID[baseADR.ID]
		if !exists {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "adr_git_immutable",
				ID:       baseADR.ID,
				Path:     relPath,
				Message:  fmt.Sprintf("previously accepted ADR %s (at %s) was deleted; accepted ADRs are immutable", baseADR.ID, baseRef),
				Hint:     fmt.Sprintf("restore %s from %s and create a new ADR with `supersedes: [%s]` instead", relPath, baseRef, baseADR.ID),
			})
			continue
		}

		baseCanon, err := model.MarshalCanonicalYAML(baseADR)
		if err != nil {
			return err
		}
		curCanon, err := model.MarshalCanonicalYAML(cur.adr)
		if err != nil {
			return err
		}
		if !bytes.Equal(baseCanon, curCanon) {
			report.Add(Diagnostic{
				Severity: SeverityError,
				Rule:     "adr_git_immutable",
				ID:       baseADR.ID,
				Path:     cur.path,
				Message:  fmt.Sprintf("previously accepted ADR %s (at %s) was modified or re-sealed; accepted ADRs are immutable", baseADR.ID, baseRef),
				Hint:     fmt.Sprintf("restore %s from %s and create a new ADR with `supersedes: [%s]` instead", cur.path, baseRef, baseADR.ID),
			})
		}
	}

	return nil
}

// resolveBaseRef determines the Git base ref for Layer 2 ADR immutability.
// Returns skip=true when the repo has zero commits and no explicit --base was provided.
func resolveBaseRef(repoRoot, defaultBranch, explicitBase string) (baseRef string, skip bool, err error) {
	if strings.TrimSpace(explicitBase) != "" {
		ref := strings.TrimSpace(explicitBase)
		if _, err := runGitCmd(repoRoot, "rev-parse", "--verify", ref+"^{commit}"); err != nil {
			return "", false, fmt.Errorf("invalid --base ref %q: %w", ref, err)
		}
		return ref, false, nil
	}

	// Check if repo has any commits at all.
	if _, err := runGitCmd(repoRoot, "rev-parse", "--verify", "HEAD"); err != nil {
		return "", true, nil
	}

	if defaultBranch == "" {
		defaultBranch = "main"
	}

	currentBranch, err := runGitCmd(repoRoot, "rev-parse", "--abbrev-ref", "HEAD")
	if err == nil && currentBranch == defaultBranch {
		return "HEAD", false, nil
	}

	// On a non-default branch (or detached HEAD), try merge-base(HEAD, <default_branch>).
	if mb, err := runGitCmd(repoRoot, "merge-base", "HEAD", defaultBranch); err == nil && mb != "" {
		return mb, false, nil
	}

	// Fallback to HEAD if default_branch doesn't exist locally.
	return "HEAD", false, nil
}

func gitListADRFiles(repoRoot, baseRef string) ([]string, error) {
	out, err := runGitCmd(repoRoot, "ls-tree", "-r", "--name-only", baseRef, "--", ".keel/adr")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func gitShowFile(repoRoot, baseRef, relPath string) ([]byte, error) {
	cmd := exec.Command("git", "show", baseRef+":"+relPath)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git show %s:%s: %w (%s)", baseRef, relPath, err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func runGitCmd(repoRoot string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
