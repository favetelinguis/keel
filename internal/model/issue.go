package model

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

// MaxIssueDescriptionBytes is the maximum allowed byte length for Issue.Description (32 KB).
const MaxIssueDescriptionBytes = 32 * 1024

// ValidIssueKinds lists all allowed Issue.Kind values.
var ValidIssueKinds = []string{"epic", "feature", "bug", "task", "chore", "spike"}

// ValidIssueStatuses lists all allowed Issue.Status values.
var ValidIssueStatuses = []string{"open", "in_progress", "closed"}

// ValidTriageStates lists all allowed mutually exclusive Issue.Triage values.
var ValidTriageStates = []string{"needs-triage", "needs-info", "ready-for-agent", "ready-for-human", "wontfix"}

// AcceptanceCriterion is a structured {text, done} acceptance criterion on an Issue.
type AcceptanceCriterion struct {
	Text string `yaml:"text" json:"text"`
	Done bool   `yaml:"done" json:"done"`
}

// Comment is a timestamped comment appended to an Issue.
type Comment struct {
	Author    string    `yaml:"author,omitempty" json:"author,omitempty"`
	Body      string    `yaml:"body" json:"body"`
	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
}

// Issue is a priority-free work item tracked in .keel/issue/<id>.yaml.
type Issue struct {
	ID                 string                `yaml:"id" json:"id"`
	Type               string                `yaml:"type" json:"type"`
	Kind               string                `yaml:"kind" json:"kind"`
	Title              string                `yaml:"title" json:"title"`
	Status             string                `yaml:"status" json:"status"`
	Triage             string                `yaml:"triage,omitempty" json:"triage,omitempty"`
	Assignee           string                `yaml:"assignee,omitempty" json:"assignee,omitempty"`
	Systems            SystemMembership      `yaml:"systems,omitempty" json:"systems,omitempty"`
	Labels             []string              `yaml:"labels,omitempty" json:"labels,omitempty"`
	Parent             string                `yaml:"parent,omitempty" json:"parent,omitempty"`
	BlockedBy          []string              `yaml:"blocked_by,omitempty" json:"blocked_by,omitempty"`
	DiscoveredFrom     string                `yaml:"discovered_from,omitempty" json:"discovered_from,omitempty"`
	Duplicates         string                `yaml:"duplicates,omitempty" json:"duplicates,omitempty"`
	CausedBy           string                `yaml:"caused_by,omitempty" json:"caused_by,omitempty"`
	Description        string                `yaml:"description,omitempty" json:"description,omitempty"`
	AcceptanceCriteria []AcceptanceCriterion `yaml:"acceptance_criteria,omitempty" json:"acceptance_criteria,omitempty"`
	Comments           []Comment             `yaml:"comments,omitempty" json:"comments,omitempty"`
	CloseReason        string                `yaml:"close_reason,omitempty" json:"close_reason,omitempty"`
	ClosedAt           *time.Time            `yaml:"closed_at,omitempty" json:"closed_at,omitempty"`
	CreatedAt          time.Time             `yaml:"created_at" json:"created_at"`
	UpdatedAt          time.Time             `yaml:"updated_at" json:"updated_at"`
}

// MatchingNonTriageLabel returns the first label matching any pattern in pol.NonTriageLabels.
func MatchingNonTriageLabel(labels []string, pol Policy) string {
	for _, lbl := range labels {
		for _, pat := range pol.NonTriageLabels {
			if ok, err := path.Match(pat, lbl); err == nil && ok {
				return lbl
			}
		}
	}
	return ""
}

// Validate checks schema invariants, triage policy, caps, and declared System membership.
func (iss Issue) Validate(systems []string, pol Policy) error {
	if err := ValidateID(iss.ID, TypeIssue); err != nil {
		return err
	}
	if iss.Type != string(TypeIssue) {
		return fmt.Errorf("invalid type %q: expected %q", iss.Type, TypeIssue)
	}
	if !slices.Contains(ValidIssueKinds, iss.Kind) {
		return fmt.Errorf("invalid kind %q: must be one of %s", iss.Kind, strings.Join(ValidIssueKinds, ", "))
	}
	if strings.TrimSpace(iss.Title) == "" {
		return errors.New("issue title is required")
	}
	if !slices.Contains(ValidIssueStatuses, iss.Status) {
		return fmt.Errorf("invalid status %q: must be one of %s", iss.Status, strings.Join(ValidIssueStatuses, ", "))
	}

	if nonTriageLbl := MatchingNonTriageLabel(iss.Labels, pol); nonTriageLbl != "" {
		if iss.Triage != "" {
			return fmt.Errorf("cannot set triage %q on issue with non-triage label %q; omit triage or remove the non-triage label", iss.Triage, nonTriageLbl)
		}
	} else {
		if !slices.Contains(ValidTriageStates, iss.Triage) {
			return fmt.Errorf("invalid triage %q: must be one of %s", iss.Triage, strings.Join(ValidTriageStates, ", "))
		}
		if iss.Triage == "wontfix" && iss.Status != "closed" {
			return errors.New(`triage "wontfix" requires status "closed" (use: keel close <id> --wontfix --reason "...")`)
		}
	}

	if err := iss.Systems.Validate(systems, false); err != nil {
		return err
	}
	if len(iss.Description) > MaxIssueDescriptionBytes {
		return fmt.Errorf("issue description exceeds %d byte cap (%d bytes)", MaxIssueDescriptionBytes, len(iss.Description))
	}

	for field, ref := range map[string]string{
		"parent":          iss.Parent,
		"discovered_from": iss.DiscoveredFrom,
		"duplicates":      iss.Duplicates,
		"caused_by":       iss.CausedBy,
	} {
		if ref != "" {
			if err := ValidateID(ref, TypeIssue); err != nil {
				return fmt.Errorf("invalid %s: %w", field, err)
			}
		}
	}
	for _, b := range iss.BlockedBy {
		if err := ValidateID(b, TypeIssue); err != nil {
			return fmt.Errorf("invalid blocked_by: %w", err)
		}
	}
	for i, ac := range iss.AcceptanceCriteria {
		if strings.TrimSpace(ac.Text) == "" {
			return fmt.Errorf("acceptance_criteria[%d].text is required", i)
		}
	}
	if iss.CreatedAt.IsZero() {
		return errors.New("created_at is required")
	}
	if iss.UpdatedAt.IsZero() {
		return errors.New("updated_at is required")
	}
	return nil
}
