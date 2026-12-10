// Package rules defines the App Store review risk rules and their findings.
package rules

import "fmt"

// Severity ranks how likely a finding is to block review.
type Severity int

const (
	Warning Severity = iota
	Error
)

func (s Severity) String() string {
	if s == Error {
		return "error"
	}
	return "warning"
}

// ParseSeverity converts "error" or "warning" into a Severity.
func ParseSeverity(v string) (Severity, error) {
	switch v {
	case "error":
		return Error, nil
	case "warning":
		return Warning, nil
	}
	return Warning, fmt.Errorf("unknown severity %q (want error or warning)", v)
}

// Confidence says whether a rule is exact or a heuristic.
type Confidence string

const (
	High      Confidence = "high"
	Heuristic Confidence = "heuristic"
)

// Meta describes a rule.
type Meta struct {
	ID         string
	Title      string
	Guideline  string
	Severity   Severity
	Confidence Confidence
	Explain    string
}

// Finding is one detected risk.
type Finding struct {
	RuleID    string   `json:"rule_id"`
	Title     string   `json:"title"`
	Guideline string   `json:"guideline"`
	Message   string   `json:"message"`
	Fix       string   `json:"fix"`
	File      string   `json:"file,omitempty"`
	Line      int      `json:"line,omitempty"`
	Severity  Severity `json:"-"`
}
