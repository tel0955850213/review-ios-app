package rules

import (
	"regexp"
	"sort"
	"strings"

	"github.com/review-ios-app/review-ios-app/internal/project"
)

var (
	nativeExts = []string{".swift", ".m", ".mm", ".h"}
	jsExts     = []string{".js", ".jsx", ".ts", ".tsx"}
)

// codeExtsFor returns the source extensions that are app code for this kind of project,
// so backend or tooling code that lives next to a native app is not scanned.
func codeExtsFor(p *project.Project) []string {
	out := append([]string{}, nativeExts...)
	switch p.Kind {
	case project.ReactNative, project.Expo:
		out = append(out, jsExts...)
	case project.Flutter:
		out = append(out, ".dart")
	}
	return out
}

// textExtsFor adds localization files (and i18n JSON for JS/Flutter apps) to code files.
func textExtsFor(p *project.Project) []string {
	out := append(codeExtsFor(p), ".strings", ".xcstrings")
	if p.Kind != project.Native && p.Kind != project.Xcodegen {
		out = append(out, ".json")
	}
	return out
}

func isGenerated(f string) bool {
	return strings.Contains(f, "GeneratedPluginRegistrant") || strings.HasSuffix(f, ".g.dart") || strings.HasSuffix(f, ".freezed.dart")
}

// Signal describes evidence that the app uses a capability.
type Signal struct {
	Code         *regexp.Regexp
	Deps         []string
	Entitlements []string
}

// Evidence is where a signal was found.
type Evidence struct {
	File, What string
	Line       int
	FromDep    bool
}

var testDirs = map[string]bool{"test": true, "tests": true, "__tests__": true, "spec": true, "specs": true,
	"__mocks__": true, "mocks": true, "preview content": true, "integration_test": true}

var testFileSuffixes = []string{"tests.swift", "test.swift", "tests.m", "test.m", ".test.ts", ".test.tsx",
	".test.js", ".test.jsx", ".spec.ts", ".spec.tsx", ".spec.js", "_test.dart"}

// isTestPath reports whether f is test or mock code (by directory or file-name convention).
func isTestPath(f string) bool {
	parts := strings.Split(strings.ToLower(f), "/")
	for _, d := range parts[:len(parts)-1] {
		if testDirs[d] || strings.HasSuffix(d, "tests") {
			return true
		}
	}
	name := parts[len(parts)-1]
	for _, suf := range testFileSuffixes {
		if strings.HasSuffix(name, suf) {
			return true
		}
	}
	return false
}

// isComment reports whether a source line is only a comment.
func isComment(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*")
}

// codeMatches returns non-test source lines matching re.
func codeMatches(p *project.Project, re *regexp.Regexp) []Evidence {
	var out []Evidence
	for _, m := range p.Source.Search(re, codeExtsFor(p)...) {
		if isTestPath(m.File) || isGenerated(m.File) || isComment(m.Text) {
			continue
		}
		out = append(out, Evidence{File: m.File, Line: m.Line, What: re.FindString(m.Text)})
	}
	return out
}

// usage returns the first evidence for s: code, then dependency, then entitlement.
func usage(p *project.Project, s Signal) (Evidence, bool) {
	if s.Code != nil {
		if ev := codeMatches(p, s.Code); len(ev) > 0 {
			return ev[0], true
		}
	}
	for _, d := range s.Deps {
		if p.HasDep(d) {
			return Evidence{File: depFile(p), What: d, FromDep: true}, true
		}
	}
	for _, e := range s.Entitlements {
		if _, ok := p.Entitlements[e]; ok {
			return Evidence{File: entitlementsFile(p), What: e}, true
		}
	}
	return Evidence{}, false
}

func re(expr string) *regexp.Regexp { return regexp.MustCompile(expr) }

func depFile(p *project.Project) string {
	switch p.Kind {
	case project.Flutter:
		return "pubspec.yaml"
	case project.ReactNative, project.Expo:
		return "package.json"
	}
	return ""
}

func infoFile(p *project.Project) string {
	for _, t := range p.Targets {
		if t.InfoPlistPath != "" {
			return t.InfoPlistPath
		}
	}
	switch p.Kind {
	case project.Expo:
		return "app.json"
	case project.Xcodegen:
		return "project.yml"
	}
	return ""
}

func entitlementsFile(p *project.Project) string {
	for _, t := range p.Targets {
		if t.EntitlementsPath != "" {
			return t.EntitlementsPath
		}
	}
	if p.Kind == project.Expo {
		return "app.json"
	}
	return ""
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		s := strings.ToLower(x)
		return s == "yes" || s == "true" || s == "1"
	}
	return false
}

// inLiteral reports whether pattern word occurs inside a string literal or JSX text on line,
// or the file is a localization table (where every value is user-visible).
func inLiteral(file, line, word string) bool {
	if strings.HasSuffix(file, ".strings") || strings.HasSuffix(file, ".xcstrings") || strings.HasSuffix(file, ".json") {
		return true
	}
	lit := regexp.MustCompile(`["'][^"']*` + word + `[^"']*["']|>[^<{]*` + word + `[^<]*<`)
	return lit.MatchString(line)
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// textMatches returns non-test lines in code and localization files matching re.
func textMatches(p *project.Project, re *regexp.Regexp) []Evidence {
	var out []Evidence
	for _, m := range p.Source.Search(re, textExtsFor(p)...) {
		if isTestPath(m.File) || isGenerated(m.File) || strings.HasSuffix(m.File, "package.json") || strings.HasSuffix(m.File, "app.json") {
			continue
		}
		out = append(out, Evidence{File: m.File, Line: m.Line, What: re.FindString(m.Text)})
	}
	return out
}
