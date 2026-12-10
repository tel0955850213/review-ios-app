package rules

import (
	"regexp"
	"sort"
	"strings"

	"github.com/review-ios-app/review-ios-app/internal/project"
)

// codeExts are the source files rules search.
var codeExts = []string{".swift", ".m", ".mm", ".h", ".js", ".jsx", ".ts", ".tsx", ".dart"}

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

func isTestPath(f string) bool {
	l := strings.ToLower(f)
	return strings.Contains(l, "test") || strings.Contains(l, "/spec/") || strings.HasSuffix(l, ".spec.ts") ||
		strings.Contains(l, "/mock") || strings.Contains(l, "preview content")
}

// codeMatches returns non-test source lines matching re.
func codeMatches(p *project.Project, re *regexp.Regexp) []Evidence {
	var out []Evidence
	for _, m := range p.Source.Search(re, codeExts...) {
		if isTestPath(m.File) {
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

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// textExts adds localization and config files to code files for UI-text searches.
var textExts = append(append([]string{}, codeExts...), ".strings", ".xcstrings", ".json")

// textMatches returns non-test lines in code and localization files matching re.
func textMatches(p *project.Project, re *regexp.Regexp) []Evidence {
	var out []Evidence
	for _, m := range p.Source.Search(re, textExts...) {
		if isTestPath(m.File) || strings.HasSuffix(m.File, "package.json") || strings.HasSuffix(m.File, "app.json") {
			continue
		}
		out = append(out, Evidence{File: m.File, Line: m.Line, What: re.FindString(m.Text)})
	}
	return out
}
