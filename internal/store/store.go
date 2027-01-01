package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/model"
)

// ErrNotInitialized is returned when .keel/ does not exist in the repository.
var ErrNotInitialized = errors.New(".keel store not initialized (run `keel init`)")

// Store manages canonical YAML persistence under .keel/.
type Store struct {
	rootDir string
	dir     string
}

// Open opens an existing .keel/ store at repoRoot.
func Open(repoRoot string) (*Store, error) {
	dir := filepath.Join(repoRoot, DirName)
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotInitialized
		}
		return nil, fmt.Errorf("stat %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	return &Store{rootDir: repoRoot, dir: dir}, nil
}

// RootDir returns the repository root directory.
func (s *Store) RootDir() string {
	return s.rootDir
}

// Dir returns the .keel/ directory path.
func (s *Store) Dir() string {
	return s.dir
}

// IndexPath returns the path to the local ephemeral SQLite Index (.keel/index.db).
func (s *Store) IndexPath() string {
	return filepath.Join(s.dir, "index.db")
}

// LoadPolicy reads .keel/policy.yaml, applying defaults for omitted fields.
func (s *Store) LoadPolicy() (model.Policy, error) {
	pol := model.DefaultPolicy()
	data, err := os.ReadFile(filepath.Join(s.dir, PolicyFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return pol, nil
		}
		return pol, fmt.Errorf("read %s: %w", PolicyFileName, err)
	}
	if err := decodeKnownFields(data, &pol); err != nil && !errors.Is(err, io.EOF) {
		return pol, fmt.Errorf("parse %s: %w", PolicyFileName, err)
	}
	return pol, nil
}

// TermPath returns the canonical YAML file path for a Term ID.
func (s *Store) TermPath(id string) string {
	return filepath.Join(s.dir, string(model.TypeTerm), id+".yaml")
}

// IssuePath returns the canonical YAML file path for an Issue ID.
func (s *Store) IssuePath(id string) string {
	return filepath.Join(s.dir, string(model.TypeIssue), id+".yaml")
}

// RelPath returns a repo-relative path for a file inside the repository.
func (s *Store) RelPath(absPath string) string {
	rel, err := filepath.Rel(s.rootDir, absPath)
	if err != nil {
		return absPath
	}
	return filepath.ToSlash(rel)
}

// SaveTerm atomically writes a Term as canonical YAML under .keel/term/<id>.yaml.
func (s *Store) SaveTerm(t model.Term) (string, error) {
	termDir := filepath.Join(s.dir, string(model.TypeTerm))
	if err := os.MkdirAll(termDir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", termDir, err)
	}
	data, err := model.MarshalCanonicalYAML(t)
	if err != nil {
		return "", fmt.Errorf("marshal term %s: %w", t.ID, err)
	}
	path := s.TermPath(t.ID)
	if err := writeFileAtomic(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// LoadTerm reads and parses a Term YAML file by ID.
func (s *Store) LoadTerm(id string) (model.Term, error) {
	return LoadTermFile(s.TermPath(id))
}

// LoadTermFile reads and parses a Term from an explicit YAML file path.
func LoadTermFile(path string) (model.Term, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Term{}, err
	}
	t, err := DecodeTermYAML(data)
	if err != nil {
		return model.Term{}, fmt.Errorf("parse term %s: %w", path, err)
	}
	return t, nil
}

// DecodeTermYAML rejects unknown fields, including obsolete System membership.
func DecodeTermYAML(data []byte) (model.Term, error) {
	return decodeRecordYAML[model.Term](data)
}

// SaveIssue atomically writes an Issue as canonical YAML under .keel/issue/<id>.yaml.
func (s *Store) SaveIssue(iss model.Issue) (string, error) {
	issueDir := filepath.Join(s.dir, string(model.TypeIssue))
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", issueDir, err)
	}
	data, err := model.MarshalCanonicalYAML(iss)
	if err != nil {
		return "", fmt.Errorf("marshal issue %s: %w", iss.ID, err)
	}
	path := s.IssuePath(iss.ID)
	if err := writeFileAtomic(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// LoadIssue reads and parses an Issue YAML file by ID.
func (s *Store) LoadIssue(id string) (model.Issue, error) {
	return LoadIssueFile(s.IssuePath(id))
}

// LoadIssueFile reads and parses an Issue from an explicit YAML file path.
func LoadIssueFile(path string) (model.Issue, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Issue{}, err
	}
	iss, err := DecodeIssueYAML(data)
	if err != nil {
		return model.Issue{}, fmt.Errorf("parse issue %s: %w", path, err)
	}
	return iss, nil
}

// DecodeIssueYAML rejects unknown fields, including the retired singular system key.
func DecodeIssueYAML(data []byte) (model.Issue, error) {
	return decodeRecordYAML[model.Issue](data)
}

// LoadAllIssues loads all Issue YAML files from .keel/issue/.
func (s *Store) LoadAllIssues() ([]model.Issue, error) {
	dir := filepath.Join(s.dir, string(model.TypeIssue))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var issues []model.Issue
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		iss, err := LoadIssueFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		issues = append(issues, iss)
	}
	return issues, nil
}

// ADRPath returns the canonical YAML file path for an ADR ID.
func (s *Store) ADRPath(id string) string {
	return filepath.Join(s.dir, string(model.TypeADR), id+".yaml")
}

// SaveADR atomically writes an ADR as canonical YAML under .keel/adr/<id>.yaml.
func (s *Store) SaveADR(a model.ADR) (string, error) {
	path := s.ADRPath(a.ID)
	adrDir := filepath.Join(s.dir, string(model.TypeADR))
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", adrDir, err)
	}
	data, err := model.MarshalCanonicalYAML(a)
	if err != nil {
		return "", fmt.Errorf("marshal adr %s: %w", a.ID, err)
	}
	if err := writeFileAtomic(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// LoadADR reads and parses an ADR YAML file by ID.
func (s *Store) LoadADR(id string) (model.ADR, error) {
	return LoadADRFile(s.ADRPath(id))
}

// LoadADRFile reads and parses an ADR from an explicit YAML file path.
func LoadADRFile(path string) (model.ADR, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.ADR{}, err
	}
	a, err := DecodeADRYAML(data)
	if err != nil {
		return model.ADR{}, fmt.Errorf("parse adr %s: %w", path, err)
	}
	return a, nil
}

// DecodeADRYAML rejects unknown fields, including retired lifecycle metadata.
func DecodeADRYAML(data []byte) (model.ADR, error) {
	return decodeRecordYAML[model.ADR](data)
}

// ReqPath returns the canonical YAML file path for a Requirement ID.
func (s *Store) ReqPath(id string) string {
	return filepath.Join(s.dir, string(model.TypeReq), id+".yaml")
}

// SaveReq atomically writes a Requirement as canonical YAML under .keel/req/<id>.yaml.
func (s *Store) SaveReq(r model.Requirement) (string, error) {
	reqDir := filepath.Join(s.dir, string(model.TypeReq))
	if err := os.MkdirAll(reqDir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", reqDir, err)
	}
	data, err := model.MarshalCanonicalYAML(r)
	if err != nil {
		return "", fmt.Errorf("marshal req %s: %w", r.ID, err)
	}
	path := s.ReqPath(r.ID)
	if err := writeFileAtomic(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// LoadReq reads and parses a Requirement YAML file by ID.
func (s *Store) LoadReq(id string) (model.Requirement, error) {
	return LoadReqFile(s.ReqPath(id))
}

// LoadReqFile reads and parses a Requirement from an explicit YAML file path.
func LoadReqFile(path string) (model.Requirement, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Requirement{}, err
	}
	r, err := DecodeReqYAML(data)
	if err != nil {
		return model.Requirement{}, fmt.Errorf("parse req %s: %w", path, err)
	}
	return r, nil
}

// DecodeReqYAML rejects unknown fields, including retired authoring fields.
func DecodeReqYAML(data []byte) (model.Requirement, error) {
	return decodeRecordYAML[model.Requirement](data)
}

// SystemPath returns the canonical YAML file path for a System ID.
func (s *Store) SystemPath(id string) string {
	return filepath.Join(s.dir, string(model.TypeSystem), id+".yaml")
}

// SaveSystem atomically writes a System as canonical YAML under .keel/system/<id>.yaml,
// refusing a slug already held by another System.
func (s *Store) SaveSystem(sys model.System) (string, error) {
	existing, err := s.ListSystems()
	if err != nil {
		return "", err
	}
	for _, other := range existing {
		if other.Slug == sys.Slug && other.ID != sys.ID {
			return "", fmt.Errorf("system slug %q is already used by %s", sys.Slug, other.ID)
		}
	}
	dir := filepath.Join(s.dir, string(model.TypeSystem))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	data, err := model.MarshalCanonicalYAML(sys)
	if err != nil {
		return "", fmt.Errorf("marshal system %s: %w", sys.ID, err)
	}
	path := s.SystemPath(sys.ID)
	if err := writeFileAtomic(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// LoadSystem reads and parses a System YAML file by ID.
func (s *Store) LoadSystem(id string) (model.System, error) {
	return LoadSystemFile(s.SystemPath(id))
}

// LoadSystemFile reads and parses a System from an explicit YAML file path.
func LoadSystemFile(path string) (model.System, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.System{}, err
	}
	sys, err := DecodeSystemYAML(data)
	if err != nil {
		return model.System{}, fmt.Errorf("parse system %s: %w", path, err)
	}
	return sys, nil
}

// DecodeSystemYAML checks the shape of scope before YAML can coerce scalars
// to strings or silently skip null entries in a []string.
func DecodeSystemYAML(data []byte) (model.System, error) {
	var fields map[string]yaml.Node
	if err := yaml.Unmarshal(data, &fields); err != nil {
		return model.System{}, err
	}
	if scope, ok := fields["scope"]; ok {
		node := yamlAliasTarget(&scope)
		if node.Kind != yaml.SequenceNode || node.ShortTag() != "!!seq" {
			return model.System{}, errors.New("scope must be a sequence of path strings; correct the paths or omit scope")
		}
		for i, item := range node.Content {
			item = yamlAliasTarget(item)
			if item.Kind != yaml.ScalarNode || item.ShortTag() != "!!str" {
				return model.System{}, fmt.Errorf("scope[%d] must be a string path; correct the path or omit scope", i)
			}
		}
	}
	return decodeRecordYAML[model.System](data)
}

func yamlAliasTarget(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

func decodeRecordYAML[T any](data []byte) (T, error) {
	var record T
	if err := decodeKnownFields(data, &record); err != nil {
		var zero T
		return zero, err
	}
	return record, nil
}

func decodeKnownFields(data []byte, dst any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	return dec.Decode(dst)
}

// ListSystems loads all Systems sorted by slug, then ID.
func (s *Store) ListSystems() ([]model.System, error) {
	paths, err := filepath.Glob(filepath.Join(s.dir, string(model.TypeSystem), "*.yaml"))
	if err != nil {
		return nil, err
	}
	var systems []model.System
	for _, p := range paths {
		sys, err := LoadSystemFile(p)
		if err != nil {
			return nil, err
		}
		systems = append(systems, sys)
	}
	sort.Slice(systems, func(i, j int) bool {
		if systems[i].Slug != systems[j].Slug {
			return systems[i].Slug < systems[j].Slug
		}
		return systems[i].ID < systems[j].ID
	})
	return systems, nil
}

// SystemSlugs returns the declared System slugs.
func (s *Store) SystemSlugs() ([]string, error) {
	systems, err := s.ListSystems()
	if err != nil {
		return nil, err
	}
	var slugs []string
	for _, sys := range systems {
		slugs = append(slugs, sys.Slug)
	}
	return slugs, nil
}

// ResolveSystem finds a System by SYS- ID or unique slug.
func (s *Store) ResolveSystem(idOrSlug string) (model.System, error) {
	systems, err := s.ListSystems()
	if err != nil {
		return model.System{}, err
	}
	for _, sys := range systems {
		if sys.ID == idOrSlug || sys.Slug == idOrSlug {
			return sys, nil
		}
	}
	return model.System{}, fmt.Errorf("system %q not found", idOrSlug)
}

// EntityFile describes a YAML entity file discovered in the Store.
type EntityFile struct {
	Path    string
	RelPath string
	Type    model.EntityType
	ID      string
	MtimeNS int64
	Data    []byte
	SHA256  string
}

// ScanEntityFiles discovers all canonical entity YAML files in .keel/<type>/*.yaml.
func (s *Store) ScanEntityFiles() ([]EntityFile, error) {
	types := []model.EntityType{model.TypeTerm, model.TypeIssue, model.TypeADR, model.TypeReq, model.TypeSystem}
	var files []EntityFile

	for _, et := range types {
		dir := filepath.Join(s.dir, string(et))
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
				continue
			}
			fullPath := filepath.Join(dir, entry.Name())
			info, err := entry.Info()
			if err != nil {
				return nil, fmt.Errorf("stat %s: %w", fullPath, err)
			}
			id := strings.TrimSuffix(entry.Name(), ".yaml")
			files = append(files, EntityFile{
				Path:    fullPath,
				RelPath: s.RelPath(fullPath),
				Type:    et,
				ID:      id,
				MtimeNS: info.ModTime().UnixNano(),
			})
		}
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].RelPath < files[j].RelPath
	})
	return files, nil
}

// ReadAndHash populates Data and SHA256 for an EntityFile.
func (f *EntityFile) ReadAndHash() error {
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	f.Data = data
	f.SHA256 = hex.EncodeToString(sum[:])
	return nil
}
