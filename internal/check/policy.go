package check

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/favetelinguis/keel/internal/model"
)

var boldTermPattern = regexp.MustCompile(`\*\*([^*]+?)\*\*`)

func parsePolicySeverity(val string, defaultSev Severity) (Severity, bool) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "error":
		return SeverityError, true
	case "warn":
		return SeverityWarn, true
	case "off":
		return "", false
	default:
		return defaultSev, true
	}
}

func checkPolicyLints(ls *loadedStore, pol model.Policy, report *Report) {
	if sev, on := parsePolicySeverity(pol.Check.SupersededADRRef, SeverityError); on {
		checkSupersededADRRefs(ls, sev, report)
	}
	if sev, on := parsePolicySeverity(pol.Check.GlossaryAvoid, SeverityError); on {
		checkGlossaryAvoid(ls, sev, report)
	}
	if sev, on := parsePolicySeverity(pol.Check.UndefinedBoldTerm, SeverityWarn); on {
		checkUndefinedBoldTerms(ls, sev, report)
	}
}

func checkSupersededADRRefs(ls *loadedStore, sev Severity, report *Report) {
	supersededBy := make(map[string][]string)
	for _, la := range ls.adrs {
		for _, sup := range la.adr.Supersedes {
			supersededBy[sup] = append(supersededBy[sup], la.adr.ID)
		}
	}

	for _, lr := range ls.reqs {
		if lr.req.Status != model.ReqStatusActive {
			continue
		}
		for _, adrID := range lr.req.DerivedFrom {
			if by := supersededBy[adrID]; len(by) > 0 {
				report.Add(Diagnostic{
					Severity: sev,
					Rule:     "superseded_adr_ref",
					ID:       lr.req.ID,
					Path:     lr.path,
					Message:  fmt.Sprintf("active requirement %s derives from superseded ADR %s (superseded by %s)", lr.req.ID, adrID, strings.Join(by, ", ")),
					Hint:     fmt.Sprintf("review %s and update derived_from[] to reference %s", lr.path, strings.Join(by, ", ")),
				})
			}
		}
	}
}

type avoidRule struct {
	synonym  string
	termName string
	termID   string
	re       *regexp.Regexp
}

func checkGlossaryAvoid(ls *loadedStore, sev Severity, report *Report) {
	var rules []avoidRule
	for _, lt := range ls.terms {
		for _, syn := range lt.term.Avoid {
			s := strings.TrimSpace(syn)
			if s == "" {
				continue
			}
			re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(s) + `\b`)
			if err != nil {
				continue
			}
			rules = append(rules, avoidRule{
				synonym:  s,
				termName: lt.term.Name,
				termID:   lt.term.ID,
				re:       re,
			})
		}
	}
	if len(rules) == 0 {
		return
	}

	scanTexts := func(id, relPath string, texts []string) {
		combined := strings.Join(texts, "\n")
		for _, r := range rules {
			if r.re.MatchString(combined) {
				report.Add(Diagnostic{
					Severity: sev,
					Rule:     "glossary_avoid",
					ID:       id,
					Path:     relPath,
					Message:  fmt.Sprintf("record %s uses avoided synonym %q (prefer canonical term %q from %s)", id, r.synonym, r.termName, r.termID),
					Hint:     fmt.Sprintf("replace %q with %q in %s", r.synonym, r.termName, relPath),
				})
			}
		}
	}

	// Mutable terms (explicitly skipping term.Avoid[]).
	for _, lt := range ls.terms {
		scanTexts(lt.term.ID, lt.path, []string{lt.term.Name, lt.term.Definition})
	}

	// Mutable issues.
	for _, li := range ls.issues {
		iss := li.issue
		texts := []string{iss.Title, iss.Description, iss.CloseReason}
		for _, ac := range iss.AcceptanceCriteria {
			texts = append(texts, ac.Text)
		}
		for _, c := range iss.Comments {
			texts = append(texts, c.Body)
		}
		scanTexts(iss.ID, li.path, texts)
	}

	// Draft ADRs only (skip accepted ADRs).
	for _, la := range ls.adrs {
		if la.adr.Status == model.ADRStatusAccepted {
			continue
		}
		scanTexts(la.adr.ID, la.path, adrProseTexts(la.adr))
	}

	// Mutable systems.
	for _, l := range ls.systems {
		scanTexts(l.system.ID, l.path, systemProseTexts(l.system))
	}

	// Mutable requirements.
	for _, lr := range ls.reqs {
		scanTexts(lr.req.ID, lr.path, reqProseTexts(lr.req))
	}
}

func checkUndefinedBoldTerms(ls *loadedStore, sev Severity, report *Report) {
	known := make(map[string]bool, len(ls.terms))
	for _, lt := range ls.terms {
		known[strings.ToLower(strings.TrimSpace(lt.term.Name))] = true
	}

	scanBold := func(id, relPath string, texts []string) {
		seenUnknown := make(map[string]bool)
		for _, txt := range texts {
			matches := boldTermPattern.FindAllStringSubmatch(txt, -1)
			for _, m := range matches {
				if len(m) < 2 {
					continue
				}
				rawTerm := strings.TrimSpace(m[1])
				if rawTerm == "" {
					continue
				}
				key := strings.ToLower(rawTerm)
				if known[key] || seenUnknown[key] {
					continue
				}
				seenUnknown[key] = true
				report.Add(Diagnostic{
					Severity: sev,
					Rule:     "undefined_bold_term",
					ID:       id,
					Path:     relPath,
					Message:  fmt.Sprintf("unknown bolded term **%s** in %s", rawTerm, id),
					Hint:     fmt.Sprintf("define %q with `keel new term %q --definition \"...\"` or remove bold formatting", rawTerm, rawTerm),
				})
			}
		}
	}

	// Scan term, system, req, and draft adr records.
	for _, l := range ls.systems {
		scanBold(l.system.ID, l.path, systemProseTexts(l.system))
	}
	for _, lt := range ls.terms {
		scanBold(lt.term.ID, lt.path, []string{lt.term.Definition})
	}
	for _, lr := range ls.reqs {
		scanBold(lr.req.ID, lr.path, reqProseTexts(lr.req))
	}
	for _, la := range ls.adrs {
		if la.adr.Status == model.ADRStatusAccepted {
			continue
		}
		scanBold(la.adr.ID, la.path, adrProseTexts(la.adr))
	}
}

func systemProseTexts(s model.System) []string {
	texts := []string{s.Title, s.Summary}
	for _, d := range s.DependsOn {
		texts = append(texts, d.Contract)
	}
	return texts
}

func adrProseTexts(a model.ADR) []string {
	texts := []string{a.Title, a.Decision}
	for _, opt := range a.Options {
		texts = append(texts, opt.Name, opt.Rationale)
	}
	texts = append(texts, a.Consequences...)
	for _, src := range a.Sources {
		texts = append(texts, src.Note)
	}
	return texts
}

func reqProseTexts(r model.Requirement) []string {
	texts := []string{r.Title, r.Summary}
	texts = append(texts, r.Flow...)
	texts = append(texts, r.Must...)
	texts = append(texts, r.Dont...)
	for _, a := range r.ImplementedBy {
		texts = append(texts, a.How)
	}
	for _, a := range r.VerifiedBy {
		texts = append(texts, a.How)
	}
	for _, src := range r.Sources {
		texts = append(texts, src.Note)
	}
	return texts
}
