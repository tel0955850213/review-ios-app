package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// loadXcodegen merges project.yml info/entitlement properties.
func (p *Project) loadXcodegen() {
	for _, cand := range []string{"project.yml", "ios/project.yml"} {
		b, err := os.ReadFile(filepath.Join(p.Root, cand))
		if err != nil {
			continue
		}
		var m map[string]any
		if err := yaml.Unmarshal(b, &m); err != nil {
			p.diag("cannot parse %s: %v", cand, err)
			return
		}
		p.XcodegenYML = m
		base := filepath.Dir(filepath.Join(p.Root, cand))
		for _, raw := range asMap(m["targets"]) {
			t := asMap(raw)
			if !strings.Contains(asString(t["type"]), "application") {
				continue
			}
			info := asMap(t["info"])
			mergeInto(p.Info, asMap(info["properties"]))
			if path := asString(info["path"]); path != "" {
				if pl, err := readPlist(filepath.Join(base, path)); err == nil {
					mergeInto(p.Info, pl)
				}
			}
			mergeInto(p.Entitlements, asMap(asMap(t["entitlements"])["properties"]))
		}
		return
	}
}

// loadExpo merges app.json ios.infoPlist / entitlements.
func (p *Project) loadExpo() {
	b, err := os.ReadFile(filepath.Join(p.Root, "app.json"))
	if err != nil {
		for _, f := range []string{"app.config.js", "app.config.ts"} {
			if _, err := os.Stat(filepath.Join(p.Root, f)); err == nil {
				p.diag("%s is JavaScript and is not evaluated; Info.plist keys set there are not checked", f)
			}
		}
		return
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		p.diag("cannot parse app.json: %v", err)
		return
	}
	expo := asMap(m["expo"])
	ios := asMap(expo["ios"])
	p.ExpoPlugins = map[string]map[string]any{}
	for _, pl := range asList(expo["plugins"]) {
		switch v := pl.(type) {
		case string:
			p.ExpoPlugins[v] = map[string]any{}
		case []any:
			if len(v) > 0 {
				opts := map[string]any{}
				if len(v) > 1 {
					opts = asMap(v[1])
				}
				p.ExpoPlugins[asString(v[0])] = opts
			}
		}
	}
	if v, ok := asMap(ios["config"])["usesNonExemptEncryption"].(bool); ok {
		if _, exists := p.Info["ITSAppUsesNonExemptEncryption"]; !exists {
			p.Info["ITSAppUsesNonExemptEncryption"] = v
		}
	}
	if pm := asMap(ios["privacyManifests"]); pm != nil {
		p.PrivacyManifests = append(p.PrivacyManifests, "app.json")
		if p.PrivacyManifest == nil {
			p.PrivacyManifest = pm
		}
		for _, e := range asList(pm["NSPrivacyAccessedAPITypes"]) {
			if c := asString(asMap(e)["NSPrivacyAccessedAPIType"]); c != "" {
				p.PrivacyAPICategories[c] = true
			}
		}
	}
	mergeInto(p.Info, asMap(ios["infoPlist"]))
	mergeInto(p.Entitlements, asMap(ios["entitlements"]))
	if v, _ := ios["usesAppleSignIn"].(bool); v {
		if _, ok := p.Entitlements["com.apple.developer.applesignin"]; !ok {
			p.Entitlements["com.apple.developer.applesignin"] = []any{"Default"}
		}
	}
}

var podLine = regexp.MustCompile(`^  - "?([A-Za-z0-9_\-+.]+)`)

// loadDeps reads package.json, pubspec.yaml, Podfile.lock and Package.resolved.
func (p *Project) loadDeps(files collected) {
	if b, err := os.ReadFile(filepath.Join(p.Root, "package.json")); err == nil {
		var pkg struct {
			Deps    map[string]any `json:"dependencies"`
			DevDeps map[string]any `json:"devDependencies"`
		}
		if json.Unmarshal(b, &pkg) == nil {
			for k := range pkg.Deps {
				p.Deps[strings.ToLower(k)] = true
			}
			for k := range pkg.DevDeps {
				p.Deps[strings.ToLower(k)] = true
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(p.Root, "pubspec.yaml")); err == nil {
		var ps struct {
			Deps    map[string]any `yaml:"dependencies"`
			DevDeps map[string]any `yaml:"dev_dependencies"`
		}
		if yaml.Unmarshal(b, &ps) == nil {
			for k := range ps.Deps {
				p.Deps[strings.ToLower(k)] = true
			}
			for k := range ps.DevDeps {
				p.Deps[strings.ToLower(k)] = true
			}
		}
	}
	for _, f := range files.podLocks {
		b, _ := os.ReadFile(f)
		inPods := false
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "PODS:") {
				inPods = true
				continue
			}
			if inPods && line != "" && !strings.HasPrefix(line, " ") {
				break
			}
			if m := podLine.FindStringSubmatch(line); inPods && m != nil {
				p.Deps[strings.ToLower(strings.Split(m[1], "/")[0])] = true
			}
		}
	}
	for _, f := range files.resolved {
		b, _ := os.ReadFile(f)
		var v2 struct {
			Pins []struct {
				Identity string `json:"identity"`
			} `json:"pins"`
			Object struct {
				Pins []struct {
					Package string `json:"package"`
				} `json:"pins"`
			} `json:"object"`
		}
		if json.Unmarshal(b, &v2) == nil {
			for _, pin := range v2.Pins {
				p.Deps[strings.ToLower(pin.Identity)] = true
			}
			for _, pin := range v2.Object.Pins {
				p.Deps[strings.ToLower(pin.Package)] = true
			}
		}
	}
}

// loadPrivacyManifests classifies PrivacyInfo.xcprivacy files as bundled or not.
func (p *Project) loadPrivacyManifests(paths []string) {
	inResources := false
	synced := false
	for _, t := range p.Targets {
		synced = synced || t.Synced
		for _, r := range t.Resources {
			if r == "PrivacyInfo.xcprivacy" {
				inResources = true
			}
		}
	}
	strict := (p.Kind == Native) && len(p.Targets) > 0 && !synced
	for _, abs := range paths {
		rel := p.rel(abs)
		if strict && !inResources {
			p.UnbundledPrivacyManifests = append(p.UnbundledPrivacyManifests, rel)
			continue
		}
		p.PrivacyManifests = append(p.PrivacyManifests, rel)
		m, err := readPlist(abs)
		if err != nil {
			p.diag("cannot parse %s: %v", rel, err)
			continue
		}
		if p.PrivacyManifest == nil {
			p.PrivacyManifest = m
		}
		for _, e := range asList(m["NSPrivacyAccessedAPITypes"]) {
			if c := asString(asMap(e)["NSPrivacyAccessedAPIType"]); c != "" {
				p.PrivacyAPICategories[c] = true
			}
		}
	}
}
