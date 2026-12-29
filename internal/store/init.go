package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/model"
)

const (
	// DirName is the name of the Git-tracked Store directory.
	DirName = ".keel"

	// ConfigFileName is the repository config file inside the Store.
	ConfigFileName = "config.yaml"

	// PolicyFileName is the repository policy file inside the Store.
	PolicyFileName = "policy.yaml"

	// GitignoreFileName is the .gitignore file inside the Store.
	GitignoreFileName = ".gitignore"
)

// ErrAlreadyInitialized is returned when .keel/ already exists and force is false.
var ErrAlreadyInitialized = errors.New(".keel already exists")

const defaultGitignore = `# Local ephemeral SQLite FTS5 Index (rebuilt automatically from YAML)
index.db*
`

// Init scaffolds the .keel/ Store directory with default config, policy, and .gitignore.
func Init(repoRoot string, force bool) error {
	storeDir := filepath.Join(repoRoot, DirName)

	if _, err := os.Stat(storeDir); err == nil {
		if !force {
			return fmt.Errorf("%w at %s (pass --force to re-initialize)", ErrAlreadyInitialized, storeDir)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", storeDir, err)
	}

	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", storeDir, err)
	}

	if err := writeYAMLFile(filepath.Join(storeDir, ConfigFileName), model.DefaultConfig()); err != nil {
		return err
	}
	if err := writeYAMLFile(filepath.Join(storeDir, PolicyFileName), model.DefaultPolicy()); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(storeDir, GitignoreFileName), []byte(defaultGitignore)); err != nil {
		return err
	}

	return nil
}

func writeYAMLFile(path string, v any) error {
	data, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", filepath.Base(path), err)
	}
	return writeFileAtomic(path, data)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", path, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename %s: %w", path, err)
	}
	cleanup = false
	return nil
}
