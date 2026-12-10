package project

import (
	"os"
	"path/filepath"
	"strings"

	"howett.net/plist"
)

func readPlist(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if _, err := plist.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func asList(v any) []any { l, _ := v.([]any); return l }

func asString(v any) string { s, _ := v.(string); return s }

// loadPbxproj adds the application targets of one Xcode project.
func (p *Project) loadPbxproj(path string) {
	m, err := readPlist(path)
	if err != nil {
		p.diag("cannot parse %s: %v", p.rel(path), err)
		return
	}
	objects := asMap(m["objects"])
	if objects == nil {
		p.diag("cannot parse %s: no objects section", p.rel(path))
		return
	}
	projDir := filepath.Dir(filepath.Dir(path)) // folder containing X.xcodeproj
	for _, raw := range objects {
		obj := asMap(raw)
		if asString(obj["isa"]) != "PBXNativeTarget" || !strings.Contains(asString(obj["productType"]), "application") {
			continue
		}
		t := Target{Name: asString(obj["name"]), ProjectPath: p.rel(filepath.Dir(path))}
		t.BuildSettings = releaseSettings(objects, asString(obj["buildConfigurationList"]))
		t.Resources = resources(objects, asList(obj["buildPhases"]))
		t.Synced = len(asList(obj["fileSystemSynchronizedGroups"])) > 0
		t.IsMacOS = t.BuildSettings["SDKROOT"] == "macosx"
		expand := func(v string) string {
			r := strings.NewReplacer("$(SRCROOT)", projDir, "${SRCROOT}", projDir, "$(PROJECT_DIR)", projDir,
				"${PROJECT_DIR}", projDir, "$(TARGET_NAME)", t.Name, "${TARGET_NAME}", t.Name)
			v = r.Replace(v)
			if v != "" && !filepath.IsAbs(v) {
				v = filepath.Join(projDir, v)
			}
			return v
		}
		if f := expand(t.BuildSettings["INFOPLIST_FILE"]); f != "" {
			t.InfoPlistPath = p.rel(f)
			if info, err := readPlist(f); err == nil {
				mergeInto(p.Info, info)
			} else if !os.IsNotExist(err) {
				p.diag("cannot parse %s: %v", t.InfoPlistPath, err)
			}
		}
		for k, v := range t.BuildSettings {
			if key, ok := strings.CutPrefix(k, "INFOPLIST_KEY_"); ok {
				if _, exists := p.Info[key]; !exists {
					p.Info[key] = v
				}
			}
		}
		if f := expand(t.BuildSettings["CODE_SIGN_ENTITLEMENTS"]); f != "" {
			t.EntitlementsPath = p.rel(f)
			if ent, err := readPlist(f); err == nil {
				mergeInto(p.Entitlements, ent)
			} else if !os.IsNotExist(err) {
				p.diag("cannot parse %s: %v", t.EntitlementsPath, err)
			}
		}
		p.Targets = append(p.Targets, t)
	}
}

// releaseSettings returns the Release build settings (or the first configuration's).
func releaseSettings(objects map[string]any, listID string) map[string]string {
	out := map[string]string{}
	var chosen map[string]any
	for _, id := range asList(asMap(objects[listID])["buildConfigurations"]) {
		cfg := asMap(objects[asString(id)])
		if chosen == nil || asString(cfg["name"]) == "Release" {
			chosen = cfg
		}
	}
	for k, v := range asMap(chosen["buildSettings"]) {
		switch val := v.(type) {
		case string:
			out[k] = val
		case []any:
			parts := make([]string, 0, len(val))
			for _, x := range val {
				parts = append(parts, asString(x))
			}
			out[k] = strings.Join(parts, " ")
		}
	}
	return out
}

func resources(objects map[string]any, phases []any) []string {
	var out []string
	for _, ph := range phases {
		phase := asMap(objects[asString(ph)])
		if asString(phase["isa"]) != "PBXResourcesBuildPhase" {
			continue
		}
		for _, bf := range asList(phase["files"]) {
			ref := asMap(objects[asString(asMap(objects[asString(bf)])["fileRef"])])
			if name := asString(ref["path"]); name != "" {
				out = append(out, filepath.Base(name))
			}
		}
	}
	return out
}
