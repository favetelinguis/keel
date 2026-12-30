package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// ADRStatus represents the lifecycle state of an ADR.
type ADRStatus string

const (
	ADRStatusDraft    ADRStatus = "draft"
	ADRStatusAccepted ADRStatus = "accepted"
)

// MaxADRDecisionChars is the maximum allowed rune length for ADR.Decision.
const MaxADRDecisionChars = 1200

// ADROption captures a considered alternative and its rationale.
type ADROption struct {
	Name      string `yaml:"name" json:"name"`
	Rationale string `yaml:"rationale" json:"rationale"`
}

// Source captures an inline external or repository reference.
type Source struct {
	URL  string `yaml:"url" json:"url"`
	Note string `yaml:"note,omitempty" json:"note,omitempty"`
}

// ADR is an Architectural Decision Record that becomes immutable upon acceptance.
type ADR struct {
	ID           string      `yaml:"id" json:"id"`
	Type         string      `yaml:"type" json:"type"`
	Title        string      `yaml:"title" json:"title"`
	Status       ADRStatus   `yaml:"status" json:"status"`
	System       string      `yaml:"system,omitempty" json:"system,omitempty"`
	Decision     string      `yaml:"decision" json:"decision"`
	Options      []ADROption `yaml:"options,omitempty" json:"options,omitempty"`
	Consequences []string    `yaml:"consequences,omitempty" json:"consequences,omitempty"`
	Supersedes   []string    `yaml:"supersedes,omitempty" json:"supersedes,omitempty"`
	Sources      []Source    `yaml:"sources,omitempty" json:"sources,omitempty"`
	AcceptedAt   *time.Time  `yaml:"accepted_at,omitempty" json:"accepted_at,omitempty"`
	Seal         string      `yaml:"seal,omitempty" json:"seal,omitempty"`
	CreatedAt    time.Time   `yaml:"created_at" json:"created_at"`
	UpdatedAt    time.Time   `yaml:"updated_at" json:"updated_at"`
}

// ComputeSeal calculates the canonical SHA-256 seal over the ADR YAML with seal omitted.
func (a ADR) ComputeSeal() (string, error) {
	cp := a
	cp.Seal = ""
	data, err := MarshalCanonicalYAML(cp)
	if err != nil {
		return "", fmt.Errorf("marshal adr for seal: %w", err)
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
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
	switch a.Status {
	case ADRStatusDraft, ADRStatusAccepted:
	default:
		return fmt.Errorf("invalid adr status %q: expected %q or %q", a.Status, ADRStatusDraft, ADRStatusAccepted)
	}
	if strings.TrimSpace(a.Decision) == "" {
		return errors.New("adr decision is required")
	}
	if n := utf8.RuneCountInString(a.Decision); n > MaxADRDecisionChars {
		return fmt.Errorf("adr decision exceeds %d character cap (%d chars)", MaxADRDecisionChars, n)
	}
	if err := ValidateSystem(a.System, systems); err != nil {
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
	for _, sup := range a.Supersedes {
		if err := ValidateID(sup, TypeADR); err != nil {
			return fmt.Errorf("invalid supersedes entry %q: %w", sup, err)
		}
		if sup == a.ID {
			return fmt.Errorf("adr %s cannot supersede itself", a.ID)
		}
	}
	for i, src := range a.Sources {
		if strings.TrimSpace(src.URL) == "" {
			return fmt.Errorf("adr sources[%d].url is required", i)
		}
	}
	if a.Status == ADRStatusAccepted {
		if a.AcceptedAt == nil || a.AcceptedAt.IsZero() {
			return errors.New("accepted adr requires accepted_at")
		}
		if !strings.HasPrefix(a.Seal, "sha256:") || len(a.Seal) != len("sha256:")+64 {
			return fmt.Errorf("accepted adr requires valid sha256 seal (got %q)", a.Seal)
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
