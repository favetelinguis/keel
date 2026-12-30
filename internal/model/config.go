package model

// Config holds repository-level keel configuration stored in .keel/config.yaml.
type Config struct {
	DefaultBranch string `yaml:"default_branch"`
}

// CheckPolicy configures severity levels ("error", "warn", "off") for anti-drift lints.
type CheckPolicy struct {
	SupersededADRRef   string `yaml:"superseded_adr_ref"`
	GlossaryAvoid      string `yaml:"glossary_avoid"`
	UndefinedBoldTerm  string `yaml:"undefined_bold_term"`
	SystemCycle        string `yaml:"system_cycle"`
	SystemScopeOverlap string `yaml:"system_scope_overlap"`
}

// ClosePolicy configures closure gates for issues.
type ClosePolicy struct {
	RequireAllAC          bool `yaml:"require_all_ac"`
	MinCloseReasonLength  int  `yaml:"min_close_reason_length"`
	ForbidOpenChildIssues bool `yaml:"forbid_open_child_issues"`
	AllowBypass           bool `yaml:"allow_bypass"`
}

// Policy holds repository-level keel policy stored in .keel/policy.yaml.
type Policy struct {
	Check           CheckPolicy `yaml:"check"`
	ClosePolicy     ClosePolicy `yaml:"close_policy"`
	NonTriageLabels []string    `yaml:"non_triage_labels"`
}

// DefaultConfig returns the default repository configuration.
func DefaultConfig() Config {
	return Config{
		DefaultBranch: "main",
	}
}

// DefaultPolicy returns the default repository policy.
func DefaultPolicy() Policy {
	return Policy{
		Check: CheckPolicy{
			SupersededADRRef:   "error",
			GlossaryAvoid:      "error",
			UndefinedBoldTerm:  "warn",
			SystemCycle:        "warn",
			SystemScopeOverlap: "warn",
		},
		ClosePolicy: ClosePolicy{
			RequireAllAC:          true,
			MinCloseReasonLength:  20,
			ForbidOpenChildIssues: true,
			AllowBypass:           true,
		},
		NonTriageLabels: []string{"wayfinder:*"},
	}
}
