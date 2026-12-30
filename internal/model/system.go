package model

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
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

// ErrSystemUnanchored reports an active System with no scope[].
var ErrSystemUnanchored = errors.New("active system must declare at least one scope entry")

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Dependency is a directed contract edge from one System to another.
type Dependency struct {
	System   string `yaml:"system" json:"system"`
	Contract string `yaml:"contract" json:"contract"`
}

// System is a flat bounded context anchored to repository paths.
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

// Validate checks System schema invariants and brevity caps. ErrSystemUnanchored
// is only returned when every other invariant holds.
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
	for i, g := range s.Scope {
		if strings.TrimSpace(g) == "" {
			return fmt.Errorf("system scope[%d] must not be empty", i)
		}
	}
	if s.CreatedAt.IsZero() {
		return errors.New("created_at is required")
	}
	if s.UpdatedAt.IsZero() {
		return errors.New("updated_at is required")
	}
	if s.Status == SystemStatusActive && len(s.Scope) == 0 {
		return ErrSystemUnanchored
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
