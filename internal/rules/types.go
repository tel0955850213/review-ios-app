// Package rules defines the App Store review risk rules and their findings.
package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/review-ios-app/review-ios-app/internal/project"
)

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

// Rule is one check over a loaded project.
type Rule struct {
	Meta  Meta
	Check func(p *project.Project) []Finding
}

var registry = map[string]Rule{}

func register(r Rule) {
	if _, dup := registry[r.Meta.ID]; dup {
		panic("duplicate rule " + r.Meta.ID)
	}
	registry[r.Meta.ID] = r
}

// All returns every rule sorted by ID.
func All() []Rule {
	out := make([]Rule, 0, len(registry))
	for _, r := range registry {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Meta.ID < out[j].Meta.ID })
	return out
}

// ByID looks up a rule.
func ByID(id string) (Rule, bool) {
	r, ok := registry[strings.ToUpper(id)]
	return r, ok
}

// finding builds a Finding for rule m.
func (m Meta) finding(msg, fix, file string, line int) Finding {
	return Finding{RuleID: m.ID, Title: m.Title, Guideline: m.Guideline, Message: msg, Fix: fix, File: file, Line: line, Severity: m.Severity}
}
