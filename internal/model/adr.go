package model

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxADRDecisionChars is the maximum allowed rune length for ADR.Decision.
const MaxADRDecisionChars = 1200

// ADROption captures a considered alternative and its rationale.
type ADROption struct {
	Name      string `yaml:"name" json:"name"`
	Rationale string `yaml:"rationale" json:"rationale"`
}

// ADR records the rationale for a current architectural decision.
type ADR struct {
	ID           string           `yaml:"id" json:"id"`
	Type         string           `yaml:"type" json:"type"`
	Title        string           `yaml:"title" json:"title"`
	Systems      SystemMembership `yaml:"systems" json:"systems"`
	Decision     string           `yaml:"decision" json:"decision"`
	Options      []ADROption      `yaml:"options,omitempty" json:"options,omitempty"`
	Consequences []string         `yaml:"consequences,omitempty" json:"consequences,omitempty"`
	CreatedAt    time.Time        `yaml:"created_at" json:"created_at"`
	UpdatedAt    time.Time        `yaml:"updated_at" json:"updated_at"`
}

// Validate checks ADR schema invariants, brevity caps, and declared System membership.
func (a ADR) Validate(systems []string) error {
	if err := ValidateID(a.ID, TypeADR); err != nil {
		return err
	}
	if a.Type != string(TypeADR) {
		return fmt.Errorf("invalid type %q: expected %q", a.Type, TypeADR)
	}
	if strings.TrimSpace(a.Title) == "" {
		return errors.New("adr title is required")
	}
	if strings.TrimSpace(a.Decision) == "" {
		return errors.New("adr decision is required")
	}
	if n := utf8.RuneCountInString(a.Decision); n > MaxADRDecisionChars {
		return fmt.Errorf("adr decision exceeds %d character cap (%d chars)", MaxADRDecisionChars, n)
	}
	if err := a.Systems.Validate(systems, true); err != nil {
		return err
	}
	for i, opt := range a.Options {
		if strings.TrimSpace(opt.Name) == "" {
			return fmt.Errorf("adr options[%d].name is required", i)
		}
		if strings.TrimSpace(opt.Rationale) == "" {
			return fmt.Errorf("adr options[%d].rationale is required", i)
		}
	}
	if a.CreatedAt.IsZero() {
		return errors.New("created_at is required")
	}
	if a.UpdatedAt.IsZero() {
		return errors.New("updated_at is required")
	}
	return nil
}
