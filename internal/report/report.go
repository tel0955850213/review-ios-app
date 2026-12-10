// Package report renders scan results as text, JSON or SARIF.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/review-ios-app/review-ios-app/internal/rules"
)

// Result is everything a report needs.
type Result struct {
	Version     string
	Root        string // app root relative to the scanned path
	Kind        string
	Findings    []rules.Finding
	Diagnostics []string
}

func (r Result) counts() (errs, warns int) {
	for _, f := range r.Findings {
		if f.Severity == rules.Error {
			errs++
		} else {
			warns++
		}
	}
	return
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Text writes a human-readable report.
func Text(w io.Writer, r Result, color bool) {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	where := r.Root
	if where == "" {
		where = "."
	}
	fmt.Fprintf(w, "review-ios-app %s · %s app at %s\n\n", r.Version, r.Kind, where)
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, paint("32", "No App Store review risks found."))
		return
	}
	for _, f := range r.Findings {
		label := fmt.Sprintf("%-8s", f.Severity.String())
		if f.Severity == rules.Error {
			label = paint("31;1", label)
		} else {
			label = paint("33;1", label)
		}
		fmt.Fprintf(w, "%s %s  %s  [%s]\n", label, f.RuleID, f.Title, f.Guideline)
		if f.File != "" {
			loc := f.File
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", f.File, f.Line)
			}
			fmt.Fprintf(w, "         %s\n", paint("36", loc))
		}
		fmt.Fprintf(w, "         %s\n", f.Message)
		fmt.Fprintf(w, "         Fix: %s\n\n", f.Fix)
	}
	e, wn := r.counts()
	fmt.Fprintf(w, "%s, %s\n", plural(e, "error"), plural(wn, "warning"))
}

type jsonFinding struct {
	rules.Finding
	Severity string `json:"severity"`
}

// JSON writes a machine-readable report.
func JSON(w io.Writer, r Result) error {
	out := struct {
		Version     string         `json:"version"`
		Root        string         `json:"root"`
		Kind        string         `json:"kind"`
		Findings    []jsonFinding  `json:"findings"`
		Diagnostics []string       `json:"diagnostics"`
		Summary     map[string]int `json:"summary"`
	}{Version: r.Version, Root: r.Root, Kind: r.Kind, Findings: []jsonFinding{}, Diagnostics: r.Diagnostics}
	if out.Diagnostics == nil {
		out.Diagnostics = []string{}
	}
	for _, f := range r.Findings {
		out.Findings = append(out.Findings, jsonFinding{Finding: f, Severity: f.Severity.String()})
	}
	e, wn := r.counts()
	out.Summary = map[string]int{"errors": e, "warnings": wn}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// SARIF writes a SARIF 2.1.0 log for GitHub code scanning.
func SARIF(w io.Writer, r Result) error {
	type msg struct {
		Text string `json:"text"`
	}
	type sRule struct {
		ID                   string            `json:"id"`
		Name                 string            `json:"name"`
		ShortDescription     msg               `json:"shortDescription"`
		FullDescription      msg               `json:"fullDescription"`
		Help                 msg               `json:"help"`
		DefaultConfiguration map[string]string `json:"defaultConfiguration"`
		Properties           map[string]any    `json:"properties"`
	}
	var driverRules []sRule
	for _, rl := range rules.All() {
		m := rl.Meta
		driverRules = append(driverRules, sRule{
			ID: m.ID, Name: strings.ReplaceAll(m.Title, " ", ""), ShortDescription: msg{m.Title},
			FullDescription: msg{m.Title + " (App Review " + m.Guideline + ")"}, Help: msg{m.Explain},
			DefaultConfiguration: map[string]string{"level": m.Severity.String()},
			Properties:           map[string]any{"tags": []string{"app-store", "guideline-" + m.Guideline}, "precision": string(m.Confidence)},
		})
	}
	results := []map[string]any{}
	for _, f := range r.Findings {
		res := map[string]any{
			"ruleId":  f.RuleID,
			"level":   f.Severity.String(),
			"message": msg{fmt.Sprintf("%s. Fix: %s", f.Message, f.Fix)},
		}
		if f.File != "" {
			loc := map[string]any{"artifactLocation": map[string]string{"uri": f.File}}
			if f.Line > 0 {
				loc["region"] = map[string]int{"startLine": f.Line}
			}
			res["locations"] = []map[string]any{{"physicalLocation": loc}}
		}
		results = append(results, res)
	}
	log := map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []map[string]any{{
			"tool": map[string]any{"driver": map[string]any{
				"name": "review-ios-app", "version": r.Version,
				"informationUri": "https://github.com/review-ios-app/review-ios-app", "rules": driverRules,
			}},
			"results": results,
		}},
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(log)
}
