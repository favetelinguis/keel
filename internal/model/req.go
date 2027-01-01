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

// Brevity caps for Requirement fields.
const (
	MaxReqSummaryChars = 400
	MaxReqFlowSteps    = 12
	MaxReqFlowChars    = 160
	MaxReqRules        = 10
	MaxReqRuleChars    = 200
)

// Requirement states a binding rule for one or more Systems.
type Requirement struct {
	ID        string           `yaml:"id" json:"id"`
	Type      string           `yaml:"type" json:"type"`
	Title     string           `yaml:"title" json:"title"`
	Systems   SystemMembership `yaml:"systems" json:"systems"`
	Status    ReqStatus        `yaml:"status" json:"status"`
	Summary   string           `yaml:"summary" json:"summary"`
	Flow      []string         `yaml:"flow,omitempty" json:"flow,omitempty"`
	Must      []string         `yaml:"must,omitempty" json:"must,omitempty"`
	Dont      []string         `yaml:"dont,omitempty" json:"dont,omitempty"`
	CreatedAt time.Time        `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time        `yaml:"updated_at" json:"updated_at"`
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
	if err := r.Systems.Validate(systems, true); err != nil {
		return err
	}
	switch r.Status {
	case ReqStatusActive, ReqStatusDeprecated:
	default:
		return fmt.Errorf("invalid req status %q: expected %q or %q", r.Status, ReqStatusActive, ReqStatusDeprecated)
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
	if r.CreatedAt.IsZero() {
		return errors.New("created_at is required")
	}
	if r.UpdatedAt.IsZero() {
		return errors.New("updated_at is required")
	}
	return nil
}
