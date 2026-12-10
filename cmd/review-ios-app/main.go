// Command review-ios-app scans an iOS project for App Store rejection risks.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/review-ios-app/review-ios-app/internal/config"
	"github.com/review-ios-app/review-ios-app/internal/project"
	"github.com/review-ios-app/review-ios-app/internal/report"
	"github.com/review-ios-app/review-ios-app/internal/rules"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.1.0-dev"

const usage = `review-ios-app — catch App Store rejections before Apple does.

Usage:
  review-ios-app [flags] [path]   scan a project (default ".")
  review-ios-app rules            list all rules
  review-ios-app explain RULE     explain a rule and how to fix it
  review-ios-app version

Flags:
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "rules":
			return listRules(stdout)
		case "explain":
			if len(args) != 2 {
				fmt.Fprintln(stderr, "usage: review-ios-app explain RULE")
				return 2
			}
			return explain(args[1], stdout, stderr)
		case "version":
			fmt.Fprintf(stdout, "review-ios-app %s\n", version)
			return 0
		case "check":
			args = args[1:]
		}
	}

	fs := flag.NewFlagSet("review-ios-app", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text, json or sarif")
	failOn := fs.String("fail-on", "error", "exit 1 when findings at this level exist: error, warning or never")
	only := fs.String("only", "", "comma-separated rule IDs to run")
	skip := fs.String("skip", "", "comma-separated rule IDs to skip")
	cfgPath := fs.String("config", "", "config file (default <path>/"+config.FileName+")")
	noColor := fs.Bool("no-color", false, "disable colored output")
	fs.Usage = func() { fmt.Fprint(stderr, usage); fs.PrintDefaults() }

	// allow flags before and after the path
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
	if len(pos) > 1 {
		fmt.Fprintln(stderr, "error: only one path can be scanned at a time")
		return 2
	}
	target := "."
	if len(pos) == 1 {
		target = pos[0]
	}
	if *format != "text" && *format != "json" && *format != "sarif" {
		fmt.Fprintf(stderr, "error: unknown --format %q\n", *format)
		return 2
	}
	threshold, ok := map[string]int{"error": 1, "warning": 0, "never": 2}[*failOn]
	if !ok {
		fmt.Fprintf(stderr, "error: unknown --fail-on %q\n", *failOn)
		return 2
	}

	if *cfgPath == "" {
		*cfgPath = filepath.Join(target, config.FileName)
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	p, err := project.Load(target, cfg.IgnorePaths)
	if err != nil {
		switch {
		case errors.Is(err, project.ErrNoProject):
			fmt.Fprintf(stderr, "error: no iOS project found under %s\n", target)
		default:
			fmt.Fprintf(stderr, "error: %v\n", err)
		}
		return 2
	}

	selected, err := selectRules(splitIDs(*only), append(splitIDs(*skip), upper(cfg.Skip)...))
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	var findings []rules.Finding
	for _, r := range selected {
		for _, f := range r.Check(p) {
			if f.File != "" && p.Prefix != "" {
				f.File = path.Join(p.Prefix, f.File)
			}
			findings = append(findings, f)
		}
	}
	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Severity != b.Severity {
			return a.Severity > b.Severity
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.RuleID < b.RuleID
	})

	res := report.Result{Version: version, Root: p.Prefix, Kind: string(p.Kind), Findings: findings, Diagnostics: p.Diagnostics}
	switch *format {
	case "json":
		err = report.JSON(stdout, res)
	case "sarif":
		err = report.SARIF(stdout, res)
	default:
		for _, d := range p.Diagnostics {
			fmt.Fprintf(stderr, "note: %s\n", d)
		}
		report.Text(stdout, res, useColor(stdout, *noColor))
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	for _, f := range findings {
		if int(f.Severity) >= threshold {
			return 1
		}
	}
	return 0
}

func splitIDs(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, strings.ToUpper(part))
		}
	}
	return out
}

func upper(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strings.ToUpper(id)
	}
	return out
}

func selectRules(only, skip []string) ([]rules.Rule, error) {
	for _, id := range append(append([]string{}, only...), skip...) {
		if _, ok := rules.ByID(id); !ok {
			return nil, fmt.Errorf("unknown rule %s (see `review-ios-app rules`)", id)
		}
	}
	skipSet := map[string]bool{}
	for _, id := range skip {
		skipSet[id] = true
	}
	onlySet := map[string]bool{}
	for _, id := range only {
		onlySet[id] = true
	}
	var out []rules.Rule
	for _, r := range rules.All() {
		if skipSet[r.Meta.ID] || (len(onlySet) > 0 && !onlySet[r.Meta.ID]) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func listRules(w io.Writer) int {
	fmt.Fprintf(w, "%-7s %-8s %-10s %-26s %s\n", "ID", "SEVERITY", "CONFIDENCE", "GUIDELINE", "TITLE")
	for _, r := range rules.All() {
		m := r.Meta
		fmt.Fprintf(w, "%-7s %-8s %-10s %-26s %s\n", m.ID, m.Severity, m.Confidence, m.Guideline, m.Title)
	}
	return 0
}

func explain(id string, stdout, stderr io.Writer) int {
	r, ok := rules.ByID(id)
	if !ok {
		fmt.Fprintf(stderr, "error: unknown rule %s (see `review-ios-app rules`)\n", id)
		return 2
	}
	m := r.Meta
	fmt.Fprintf(stdout, "%s — %s\nGuideline: %s\nSeverity: %s (%s confidence)\n\n%s\n", m.ID, m.Title, m.Guideline, m.Severity, m.Confidence, m.Explain)
	return 0
}

func useColor(w io.Writer, noColor bool) bool {
	if noColor || os.Getenv("NO_COLOR") != "" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
