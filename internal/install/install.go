package install

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/favetelinguis/keel"
)

const (
	markerBegin = "<!-- keel:begin -->"
	markerEnd   = "<!-- keel:end -->"
)

// Options configures skill and AGENTS.md installation.
type Options struct {
	WorkDir    string
	Global     bool
	HomeDir    string
	Force      bool
	NoAgentsMD bool
}

// Result summarizes what Run installed, skipped, or updated.
type Result struct {
	SkillsDir      string
	Installed      int
	Skipped        []string
	AgentsMDAction string
}

// Run installs embedded skills, NOTICE, and (unless disabled or global) the AGENTS.md steering block.
func Run(opts Options) (Result, error) {
	skillsDir, err := resolveSkillsDir(opts)
	if err != nil {
		return Result{}, err
	}

	res := Result{
		SkillsDir:      skillsDir,
		AgentsMDAction: "skipped",
	}

	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		return res, fmt.Errorf("create skills directory %s: %w", skillsDir, err)
	}

	err = fs.WalkDir(keel.SkillsFS, "skills", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(path, "skills/")
		data, readErr := keel.SkillsFS.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		dst := filepath.Join(skillsDir, filepath.FromSlash(rel))
		written, skipped, writeErr := writeManagedFile(dst, data, opts.Force)
		if writeErr != nil {
			return writeErr
		}
		if skipped {
			res.Skipped = append(res.Skipped, rel)
		} else if written {
			res.Installed++
		}
		return nil
	})
	if err != nil {
		return res, err
	}

	noticeDst := filepath.Join(skillsDir, "NOTICE")
	written, skipped, err := writeManagedFile(noticeDst, []byte(keel.NoticeText), opts.Force)
	if err != nil {
		return res, err
	}
	if skipped {
		res.Skipped = append(res.Skipped, "NOTICE")
	} else if written {
		res.Installed++
	}

	if !opts.NoAgentsMD && !opts.Global {
		action, err := upsertAgentsMD(filepath.Join(opts.WorkDir, "AGENTS.md"), keel.AgentsSteeringTemplate)
		if err != nil {
			return res, err
		}
		res.AgentsMDAction = action
	}

	return res, nil
}

func resolveSkillsDir(opts Options) (string, error) {
	if opts.Global {
		home := opts.HomeDir
		if home == "" {
			var err error
			home, err = os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("resolve home directory: %w", err)
			}
		}
		return filepath.Join(home, ".agents", "skills"), nil
	}
	return filepath.Join(opts.WorkDir, ".agents", "skills"), nil
}

func writeManagedFile(dst string, want []byte, force bool) (written bool, skipped bool, err error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, false, fmt.Errorf("create parent directory for %s: %w", dst, err)
	}

	existing, readErr := os.ReadFile(dst)
	if readErr == nil {
		if bytes.Equal(existing, want) {
			return false, false, nil
		}
		if !force {
			return false, true, nil
		}
	} else if !os.IsNotExist(readErr) {
		return false, false, fmt.Errorf("read existing %s: %w", dst, readErr)
	}

	if err := os.WriteFile(dst, want, 0o644); err != nil {
		return false, false, fmt.Errorf("write %s: %w", dst, err)
	}
	return true, false, nil
}

func upsertAgentsMD(path string, template string) (string, error) {
	fenced := markerBegin + "\n" + strings.TrimSpace(template) + "\n" + markerEnd

	existingBytes, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if err := os.WriteFile(path, []byte(fenced+"\n"), 0o644); err != nil {
			return "", fmt.Errorf("write %s: %w", path, err)
		}
		return "created", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	existing := string(existingBytes)
	beginIdx := strings.Index(existing, markerBegin)
	endIdx := strings.Index(existing, markerEnd)

	var updated string
	if beginIdx >= 0 && endIdx > beginIdx {
		updated = existing[:beginIdx] + fenced + existing[endIdx+len(markerEnd):]
	} else {
		sep := "\n\n"
		if strings.HasSuffix(existing, "\n\n") || existing == "" {
			sep = ""
		} else if strings.HasSuffix(existing, "\n") {
			sep = "\n"
		}
		updated = existing + sep + fenced + "\n"
	}

	if updated == existing {
		return "unchanged", nil
	}
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return "updated", nil
}
