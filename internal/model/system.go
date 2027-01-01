package model

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// SystemStatus represents the lifecycle state of a System.
type SystemStatus string

const (
	SystemStatusActive     SystemStatus = "active"
	SystemStatusDeprecated SystemStatus = "deprecated"
)

// Brevity caps for System fields.
const (
	MaxSystemSummaryChars  = 200
	MaxSystemDependencies  = 12
	MaxSystemContractChars = 160
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Dependency is a directed contract edge from one System to another.
type Dependency struct {
	System   string `yaml:"system" json:"system"`
	Contract string `yaml:"contract" json:"contract"`
}

// System is a flat bounded context with optional repository paths for navigation.
type System struct {
	ID        string       `yaml:"id" json:"id"`
	Type      string       `yaml:"type" json:"type"`
	Slug      string       `yaml:"slug" json:"slug"`
	Title     string       `yaml:"title" json:"title"`
	Status    SystemStatus `yaml:"status" json:"status"`
	Summary   string       `yaml:"summary" json:"summary"`
	Scope     []string     `yaml:"scope,omitempty" json:"scope,omitempty"`
	DependsOn []Dependency `yaml:"depends_on,omitempty" json:"depends_on,omitempty"`
	CreatedAt time.Time    `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time    `yaml:"updated_at" json:"updated_at"`
}

// Validate checks System schema invariants and brevity caps.
func (s System) Validate() error {
	if err := ValidateID(s.ID, TypeSystem); err != nil {
		return err
	}
	if s.Type != string(TypeSystem) {
		return fmt.Errorf("invalid type %q: expected %q", s.Type, TypeSystem)
	}
	if !slugPattern.MatchString(s.Slug) {
		return fmt.Errorf("invalid system slug %q: must be kebab-case", s.Slug)
	}
	if strings.TrimSpace(s.Title) == "" {
		return errors.New("system title is required")
	}
	switch s.Status {
	case SystemStatusActive, SystemStatusDeprecated:
	default:
		return fmt.Errorf("invalid system status %q: expected %q or %q", s.Status, SystemStatusActive, SystemStatusDeprecated)
	}
	if strings.TrimSpace(s.Summary) == "" {
		return errors.New("system summary is required")
	}
	if n := utf8.RuneCountInString(s.Summary); n > MaxSystemSummaryChars {
		return fmt.Errorf("system summary exceeds %d character cap (%d chars)", MaxSystemSummaryChars, n)
	}
	if len(s.DependsOn) > MaxSystemDependencies {
		return fmt.Errorf("system depends_on exceeds %d edge cap (%d edges)", MaxSystemDependencies, len(s.DependsOn))
	}
	for i, d := range s.DependsOn {
		if !slugPattern.MatchString(d.System) {
			return fmt.Errorf("system depends_on[%d].system %q must be a kebab-case slug", i, d.System)
		}
		if d.System == s.Slug {
			return fmt.Errorf("system %q cannot depend on itself", s.Slug)
		}
		if strings.TrimSpace(d.Contract) == "" {
			return fmt.Errorf("system depends_on[%d].contract is required", i)
		}
		if n := utf8.RuneCountInString(d.Contract); n > MaxSystemContractChars {
			return fmt.Errorf("system depends_on[%d].contract exceeds %d character cap (%d chars)", i, MaxSystemContractChars, n)
		}
	}
	if s.CreatedAt.IsZero() {
		return errors.New("created_at is required")
	}
	if s.UpdatedAt.IsZero() {
		return errors.New("updated_at is required")
	}
	return nil
}

// UsedBy derives the reverse edges of slug: one entry per active System that
// depends on it, naming the dependent and its contract.
func UsedBy(systems []System, slug string) []Dependency {
	var out []Dependency
	for _, s := range systems {
		if s.Status != SystemStatusActive {
			continue
		}
		for _, d := range s.DependsOn {
			if d.System == slug {
				out = append(out, Dependency{System: s.Slug, Contract: d.Contract})
			}
		}
	}
	return out
}

// SystemMembership names the Systems a record applies to.
type SystemMembership []string

// UnmarshalYAML requires a sequence of strings; yaml.v3 otherwise drops null entries.
func (members *SystemMembership) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.SequenceNode {
		return errors.New("systems must be a sequence of System slugs")
	}
	out := make(SystemMembership, 0, len(node.Content))
	for i, item := range node.Content {
		if item.ShortTag() != "!!str" {
			return fmt.Errorf("systems[%d] must be a System slug (string)", i)
		}
		var slug string
		if err := item.Decode(&slug); err != nil {
			return err
		}
		out = append(out, slug)
	}
	*members = out
	return nil
}

// Validate checks that memberships are distinct, declared System slugs.
func (members SystemMembership) Validate(declared []string, required bool) error {
	if len(members) == 0 && required {
		if len(declared) == 0 {
			return errors.New("systems requires at least one declared System; create one with `keel new system`")
		}
		return errors.New("systems requires at least one declared System slug")
	}
	seen := make(map[string]bool, len(members))
	for i, slug := range members {
		if !slugPattern.MatchString(slug) {
			return fmt.Errorf("systems[%d]: invalid system slug %q: must be kebab-case", i, slug)
		}
		if seen[slug] {
			return fmt.Errorf("systems[%d]: duplicate system %q", i, slug)
		}
		seen[slug] = true
		if len(declared) == 0 {
			return fmt.Errorf("systems[%d]: unknown system %q; create one with `keel new system`", i, slug)
		}
		if err := ValidateSystem(slug, declared); err != nil {
			return fmt.Errorf("systems[%d]: %w", i, err)
		}
	}
	return nil
}

// ValidateSystem checks that system names a declared System slug once any System exists.
func ValidateSystem(system string, declared []string) error {
	if system == "" || len(declared) == 0 {
		return nil
	}
	if !slices.Contains(declared, system) {
		return fmt.Errorf("unknown system %q (declared systems: %s)", system, strings.Join(declared, ", "))
	}
	return nil
}
