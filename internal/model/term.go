package model

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// EntityType identifies one of the four canonical keel entity types.
type EntityType string

const (
	TypeTerm  EntityType = "term"
	TypeIssue EntityType = "issue"
	TypeADR   EntityType = "adr"
	TypeReq   EntityType = "req"
)

// MaxTermDefinitionChars is the maximum allowed rune length for Term.Definition.
const MaxTermDefinitionChars = 280

var idPattern = regexp.MustCompile(`^(TERM|ISS|ADR|REQ)-\d{8}-[0-9a-f]{4}$`)

// IDPrefix returns the uppercase ID prefix for an EntityType.
func IDPrefix(t EntityType) (string, error) {
	switch t {
	case TypeTerm:
		return "TERM", nil
	case TypeIssue:
		return "ISS", nil
	case TypeADR:
		return "ADR", nil
	case TypeReq:
		return "REQ", nil
	default:
		return "", fmt.Errorf("unknown entity type %q", t)
	}
}

// GenerateID creates a uniform creation-time ID (<PREFIX>-<YYYYMMDD>-<4-hex>).
func GenerateID(t EntityType, now time.Time, randSrc io.Reader) (string, error) {
	prefix, err := IDPrefix(t)
	if err != nil {
		return "", err
	}
	var b [2]byte
	if _, err := io.ReadFull(randSrc, b[:]); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return fmt.Sprintf("%s-%s-%s", prefix, now.UTC().Format("20060102"), hex.EncodeToString(b[:])), nil
}

// ValidateID checks that id matches the canonical format and expected entity type prefix.
func ValidateID(id string, expectedType EntityType) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid id %q: must match <PREFIX>-<YYYYMMDD>-<4-hex>", id)
	}
	prefix, err := IDPrefix(expectedType)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(id, prefix+"-") {
		return fmt.Errorf("id %q does not match entity type %q (expected prefix %s-)", id, expectedType, prefix)
	}
	return nil
}

// Term is a canonical domain concept with a tight definition and explicit avoid[] synonyms.
type Term struct {
	ID         string    `yaml:"id" json:"id"`
	Type       string    `yaml:"type" json:"type"`
	Name       string    `yaml:"name" json:"name"`
	Definition string    `yaml:"definition" json:"definition"`
	Avoid      []string  `yaml:"avoid,omitempty" json:"avoid,omitempty"`
	System     string    `yaml:"system,omitempty" json:"system,omitempty"`
	CreatedAt  time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt  time.Time `yaml:"updated_at" json:"updated_at"`
}

// Validate checks schema invariants, brevity caps, and declared System membership.
func (t Term) Validate(cfg Config) error {
	if err := ValidateID(t.ID, TypeTerm); err != nil {
		return err
	}
	if t.Type != string(TypeTerm) {
		return fmt.Errorf("invalid type %q: expected %q", t.Type, TypeTerm)
	}
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("term name is required")
	}
	if strings.TrimSpace(t.Definition) == "" {
		return errors.New("term definition is required")
	}
	if n := utf8.RuneCountInString(t.Definition); n > MaxTermDefinitionChars {
		return fmt.Errorf("term definition exceeds %d character cap (%d chars)", MaxTermDefinitionChars, n)
	}
	if err := ValidateSystem(t.System, cfg); err != nil {
		return err
	}
	if t.CreatedAt.IsZero() {
		return errors.New("created_at is required")
	}
	if t.UpdatedAt.IsZero() {
		return errors.New("updated_at is required")
	}
	return nil
}

// ValidateSystem checks that system is declared in cfg.Systems when systems are configured.
func ValidateSystem(system string, cfg Config) error {
	if system == "" || len(cfg.Systems) == 0 {
		return nil
	}
	if !slices.Contains(cfg.Systems, system) {
		return fmt.Errorf("unknown system %q (declared systems: %s)", system, strings.Join(cfg.Systems, ", "))
	}
	return nil
}

// MarshalCanonicalYAML encodes v as deterministic 2-space-indented YAML.
func MarshalCanonicalYAML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
