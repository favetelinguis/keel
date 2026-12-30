package model

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// ReqStatus represents the lifecycle state of a Requirement.
type ReqStatus string

const (
	ReqStatusActive     ReqStatus = "active"
	ReqStatusDeprecated ReqStatus = "deprecated"
)

// ReqLevel distinguishes behavioral flows from cross-cutting invariants/standards.
type ReqLevel string

const (
	ReqLevelBehavior  ReqLevel = "behavior"
	ReqLevelInvariant ReqLevel = "invariant"
)

// ReqVerification distinguishes automated test/script verification from review-time standards.
type ReqVerification string

const (
	ReqVerificationAutomated ReqVerification = "automated"
	ReqVerificationReview    ReqVerification = "review"
)

// Brevity caps for Requirement fields.
const (
	MaxReqSummaryChars = 400
	MaxReqFlowSteps    = 12
	MaxReqFlowChars    = 160
	MaxReqRules        = 10
	MaxReqRuleChars    = 200
	MaxReqAnchorHow    = 160
)

// CodeAnchor links a Requirement to a repository file path, optional symbol, and explanation.
type CodeAnchor struct {
	Path   string `yaml:"path" json:"path"`
	Symbol string `yaml:"symbol,omitempty" json:"symbol,omitempty"`
	How    string `yaml:"how" json:"how"`
}

// Requirement is a living specification of a behavioral flow or cross-cutting invariant.
type Requirement struct {
	ID            string          `yaml:"id" json:"id"`
	Type          string          `yaml:"type" json:"type"`
	Title         string          `yaml:"title" json:"title"`
	System        string          `yaml:"system,omitempty" json:"system,omitempty"`
	Status        ReqStatus       `yaml:"status" json:"status"`
	Level         ReqLevel        `yaml:"level" json:"level"`
	Verification  ReqVerification `yaml:"verification" json:"verification"`
	DerivedFrom   []string        `yaml:"derived_from,omitempty" json:"derived_from,omitempty"`
	Summary       string          `yaml:"summary" json:"summary"`
	Flow          []string        `yaml:"flow,omitempty" json:"flow,omitempty"`
	Must          []string        `yaml:"must,omitempty" json:"must,omitempty"`
	Dont          []string        `yaml:"dont,omitempty" json:"dont,omitempty"`
	Scope         []string        `yaml:"scope,omitempty" json:"scope,omitempty"`
	ImplementedBy []CodeAnchor    `yaml:"implemented_by,omitempty" json:"implemented_by,omitempty"`
	VerifiedBy    []CodeAnchor    `yaml:"verified_by,omitempty" json:"verified_by,omitempty"`
	Sources       []Source        `yaml:"sources,omitempty" json:"sources,omitempty"`
	CreatedAt     time.Time       `yaml:"created_at" json:"created_at"`
	UpdatedAt     time.Time       `yaml:"updated_at" json:"updated_at"`
}

// Validate checks Requirement schema invariants, brevity caps, and declared System membership.
func (r Requirement) Validate(systems []string) error {
	if err := ValidateID(r.ID, TypeReq); err != nil {
		return err
	}
	if r.Type != string(TypeReq) {
		return fmt.Errorf("invalid type %q: expected %q", r.Type, TypeReq)
	}
	if strings.TrimSpace(r.Title) == "" {
		return errors.New("req title is required")
	}
	if err := ValidateSystem(r.System, systems); err != nil {
		return err
	}
	switch r.Status {
	case ReqStatusActive, ReqStatusDeprecated:
	default:
		return fmt.Errorf("invalid req status %q: expected %q or %q", r.Status, ReqStatusActive, ReqStatusDeprecated)
	}
	switch r.Level {
	case ReqLevelBehavior, ReqLevelInvariant:
	default:
		return fmt.Errorf("invalid req level %q: expected %q or %q", r.Level, ReqLevelBehavior, ReqLevelInvariant)
	}
	switch r.Verification {
	case ReqVerificationAutomated, ReqVerificationReview:
	default:
		return fmt.Errorf("invalid req verification %q: expected %q or %q", r.Verification, ReqVerificationAutomated, ReqVerificationReview)
	}
	for _, adrID := range r.DerivedFrom {
		if err := ValidateID(adrID, TypeADR); err != nil {
			return fmt.Errorf("invalid derived_from entry %q: %w", adrID, err)
		}
	}
	if strings.TrimSpace(r.Summary) == "" {
		return errors.New("req summary is required")
	}
	if n := utf8.RuneCountInString(r.Summary); n > MaxReqSummaryChars {
		return fmt.Errorf("req summary exceeds %d character cap (%d chars)", MaxReqSummaryChars, n)
	}
	if len(r.Flow) > MaxReqFlowSteps {
		return fmt.Errorf("req flow exceeds %d step cap (%d steps)", MaxReqFlowSteps, len(r.Flow))
	}
	for i, step := range r.Flow {
		if strings.TrimSpace(step) == "" {
			return fmt.Errorf("req flow[%d] must not be empty", i)
		}
		if n := utf8.RuneCountInString(step); n > MaxReqFlowChars {
			return fmt.Errorf("req flow[%d] exceeds %d character cap (%d chars)", i, MaxReqFlowChars, n)
		}
	}
	if len(r.Must) > MaxReqRules {
		return fmt.Errorf("req must exceeds %d item cap (%d items)", MaxReqRules, len(r.Must))
	}
	for i, rule := range r.Must {
		if strings.TrimSpace(rule) == "" {
			return fmt.Errorf("req must[%d] must not be empty", i)
		}
		if n := utf8.RuneCountInString(rule); n > MaxReqRuleChars {
			return fmt.Errorf("req must[%d] exceeds %d character cap (%d chars)", i, MaxReqRuleChars, n)
		}
	}
	if len(r.Dont) > MaxReqRules {
		return fmt.Errorf("req dont exceeds %d item cap (%d items)", MaxReqRules, len(r.Dont))
	}
	for i, rule := range r.Dont {
		if strings.TrimSpace(rule) == "" {
			return fmt.Errorf("req dont[%d] must not be empty", i)
		}
		if n := utf8.RuneCountInString(rule); n > MaxReqRuleChars {
			return fmt.Errorf("req dont[%d] exceeds %d character cap (%d chars)", i, MaxReqRuleChars, n)
		}
	}
	for i, g := range r.Scope {
		if strings.TrimSpace(g) == "" {
			return fmt.Errorf("req scope[%d] must not be empty", i)
		}
	}
	if err := validateAnchors("implemented_by", r.ImplementedBy); err != nil {
		return err
	}
	if err := validateAnchors("verified_by", r.VerifiedBy); err != nil {
		return err
	}
	for i, src := range r.Sources {
		if strings.TrimSpace(src.URL) == "" {
			return fmt.Errorf("req sources[%d].url is required", i)
		}
	}
	if r.CreatedAt.IsZero() {
		return errors.New("created_at is required")
	}
	if r.UpdatedAt.IsZero() {
		return errors.New("updated_at is required")
	}
	return nil
}

func validateAnchors(field string, anchors []CodeAnchor) error {
	for i, a := range anchors {
		if strings.TrimSpace(a.Path) == "" {
			return fmt.Errorf("req %s[%d].path is required", field, i)
		}
		if strings.TrimSpace(a.How) == "" {
			return fmt.Errorf("req %s[%d].how is required", field, i)
		}
		if n := utf8.RuneCountInString(a.How); n > MaxReqAnchorHow {
			return fmt.Errorf("req %s[%d].how exceeds %d character cap (%d chars)", field, i, MaxReqAnchorHow, n)
		}
	}
	return nil
}
