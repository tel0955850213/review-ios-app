// Package project discovers an iOS app inside a directory and builds a read-only model of it.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tel0955850213/review-ios-app/internal/source"
)

// Kind is the type of project that wraps the iOS app.
type Kind string

const (
	Native      Kind = "native"
	Xcodegen    Kind = "xcodegen"
	ReactNative Kind = "react-native"
	Expo        Kind = "expo"
	Flutter     Kind = "flutter"
)

var (
	// ErrNoProject means no Xcode project, Expo config or Flutter app was found.
	ErrNoProject = errors.New("no iOS project found")
	// ErrMultipleProjects means several unrelated apps were found at the same depth.
	ErrMultipleProjects = errors.New("multiple iOS apps found")
)

// Target is one application target from an Xcode project.
type Target struct {
	Name             string
	ProjectPath      string // relative to Project.Root
	InfoPlistPath    string // relative to Project.Root, may be empty
	EntitlementsPath string // relative to Project.Root, may be empty
	BuildSettings    map[string]string
	Resources        []string // file names in the Copy Bundle Resources phase
	Synced           bool     // uses Xcode 16 synchronized folders
	IsMacOS          bool
}

// Project is the merged view of an app that rules inspect.
type Project struct {
	Root                      string // absolute app root
	Prefix                    string // app root relative to the scanned path, slash-separated ("" if same)
	Kind                      Kind
	Targets                   []Target
	Info                      map[string]any
	Entitlements              map[string]any
	PrivacyManifests          []string // bundled manifests, relative to Root
	UnbundledPrivacyManifests []string // manifests on disk that no target copies
	PrivacyManifest           map[string]any
	PrivacyAPICategories      map[string]bool
	Deps                      map[string]bool // lower-cased dependency names
	XcodegenYML               map[string]any
	ExpoPlugins               map[string]map[string]any // plugin name → options (Expo only)
	XcodeCloud                bool                      // xcshareddata/xcodecloud or ci_scripts/ci_*.sh present
	CIScripts                 []string                  // ci_scripts/ci_*.sh, relative to Root
	Workspaces                []string                  // *.xcworkspace folders (not the one inside .xcodeproj)
	Podfiles                  []string                  // Podfile paths
	Git                       *GitInfo                  // nil outside a git repo
	Source                    *source.Index
	Diagnostics               []string
}

// HasInfoKey reports whether the merged Info.plist has key k.
func (p *Project) HasInfoKey(k string) bool { _, ok := p.Info[k]; return ok }

// InfoString returns a string Info.plist value, or "".
func (p *Project) InfoString(k string) string { s, _ := p.Info[k].(string); return s }

// HasDep reports whether any of the dependency names is used (case-insensitive).
func (p *Project) HasDep(names ...string) bool {
	for _, n := range names {
		if p.Deps[strings.ToLower(n)] {
			return true
		}
	}
	return false
}

// IsMacOS reports whether any app target builds for macOS.
func (p *Project) IsMacOS() bool {
	for _, t := range p.Targets {
		if t.IsMacOS {
			return true
		}
	}
	return false
}

// Load finds the app under path and builds its model.
func Load(path string, ignore []string) (*Project, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("%w under %s", ErrNoProject, path)
	}
	root, err := findAppRoot(abs)
	if err != nil {
		return nil, err
	}
	p := &Project{
		Root: root, Info: map[string]any{}, Entitlements: map[string]any{},
		Deps: map[string]bool{}, PrivacyAPICategories: map[string]bool{},
	}
	if rel, _ := filepath.Rel(abs, root); rel != "." {
		p.Prefix = filepath.ToSlash(rel)
	}
	p.Kind = detectKind(root)
	nested := nestedApps(root)
	idxIgnore := append([]string{}, ignore...)
	for rel := range nested {
		idxIgnore = append(idxIgnore, filepath.ToSlash(rel)+"/**")
	}
	if p.Source, err = source.Build(root, idxIgnore); err != nil {
		return nil, err
	}
	for _, rel := range sortedSet(nested) {
		p.diag("skipped %s: it is a separate app; scan it on its own", filepath.ToSlash(rel))
	}
	files := collect(root, nested)
	for _, pbx := range files.pbxproj {
		p.loadPbxproj(pbx)
	}
	p.loadXcodegen()
	p.loadExpo()
	p.loadDeps(files)
	p.loadPrivacyManifests(files.manifests)
	for _, f := range files.ciScripts {
		p.CIScripts = append(p.CIScripts, p.rel(f))
	}
	for _, f := range files.workspaces {
		p.Workspaces = append(p.Workspaces, p.rel(f))
	}
	for _, f := range files.podfiles {
		p.Podfiles = append(p.Podfiles, p.rel(f))
	}
	sort.Strings(p.CIScripts)
	sort.Strings(p.Workspaces)
	sort.Strings(p.Podfiles)
	p.XcodeCloud = files.xcodeCloud || len(p.CIScripts) > 0
	p.Git = loadGit(root)
	if p.XcodeCloud && p.Git == nil {
		p.diag("not a git repository: Xcode Cloud checks that need git were skipped")
	}
	return p, nil
}

type collected struct {
	pbxproj, podLocks, resolved, manifests []string
	ciScripts, workspaces, podfiles        []string
	xcodeCloud                             bool
}

func skipDir(name string) bool {
	return source.SkipDirs[name] || (strings.HasPrefix(name, ".") && name != ".")
}

// isIndependentAppDir reports whether dir holds its own React Native, Expo or Flutter app.
func isIndependentAppDir(dir string) bool {
	if b, err := os.ReadFile(filepath.Join(dir, "pubspec.yaml")); err == nil && strings.Contains(string(b), "flutter") {
		return true
	}
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		s := string(b)
		if strings.Contains(s, `"react-native"`) || strings.Contains(s, `"expo"`) {
			return true
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "app.json"))
	return err == nil && strings.Contains(string(b), `"expo"`)
}

// nestedApps returns directories (relative to root) that contain a separate app, e.g. mobile/
// with a React Native app next to a native Xcode project. Their files belong to that app.
func nestedApps(root string) map[string]bool {
	out := map[string]bool{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == root {
			return nil
		}
		if skipDir(d.Name()) {
			return filepath.SkipDir
		}
		if isIndependentAppDir(p) {
			rel, _ := filepath.Rel(root, p)
			out[rel] = true
			return filepath.SkipDir
		}
		return nil
	})
	return out
}

// collect finds the project files the model needs (absolute paths), skipping nested apps.
func collect(root string, nested map[string]bool) collected {
	var c collected
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			if p != root && (skipDir(d.Name()) || nested[rel]) {
				return filepath.SkipDir
			}
			if d.Name() == "xcodecloud" && filepath.Base(filepath.Dir(p)) == "xcshareddata" {
				c.xcodeCloud = true
			}
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, "ci_") && strings.HasSuffix(name, ".sh") && filepath.Base(filepath.Dir(p)) == "ci_scripts" {
			c.ciScripts = append(c.ciScripts, p)
		}
		switch name {
		case "contents.xcworkspacedata":
			ws := filepath.Dir(p)
			if strings.HasSuffix(ws, ".xcworkspace") && !strings.HasSuffix(filepath.Dir(ws), ".xcodeproj") {
				c.workspaces = append(c.workspaces, ws)
			}
		case "Podfile":
			c.podfiles = append(c.podfiles, p)
		case "project.pbxproj":
			c.pbxproj = append(c.pbxproj, p)
		case "Podfile.lock":
			c.podLocks = append(c.podLocks, p)
		case "Package.resolved":
			c.resolved = append(c.resolved, p)
		case "PrivacyInfo.xcprivacy":
			c.manifests = append(c.manifests, p)
		}
		return nil
	})
	return c
}

type candidate struct {
	dir   string
	depth int
}

// findAppRoot returns the shallowest directory that looks like an app root.
func findAppRoot(abs string) (string, error) {
	var cands []candidate
	_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if p != abs && skipDir(d.Name()) {
			return filepath.SkipDir
		}
		if strings.HasSuffix(d.Name(), ".xcodeproj") {
			addCandidate(&cands, abs, filepath.Dir(p))
			return filepath.SkipDir
		}
		if isAppMarkerDir(p) {
			addCandidate(&cands, abs, p)
		}
		return nil
	})
	// drop candidates nested inside another candidate (e.g. mobile/ios inside mobile)
	var top []candidate
	for _, c := range cands {
		nested := false
		for _, o := range cands {
			if o.dir != c.dir && strings.HasPrefix(c.dir, o.dir+string(filepath.Separator)) {
				nested = true
				break
			}
		}
		if !nested {
			top = append(top, c)
		}
	}
	if len(top) == 0 {
		return "", fmt.Errorf("%w under %s", ErrNoProject, abs)
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].depth != top[j].depth {
			return top[i].depth < top[j].depth
		}
		return top[i].dir < top[j].dir
	})
	var tied []string
	for _, c := range top {
		if c.depth == top[0].depth {
			rel, _ := filepath.Rel(abs, c.dir)
			tied = append(tied, filepath.ToSlash(rel))
		}
	}
	if len(tied) > 1 {
		return "", fmt.Errorf("%w: %s (pass one of them as the path)", ErrMultipleProjects, strings.Join(tied, ", "))
	}
	return top[0].dir, nil
}

func addCandidate(cands *[]candidate, base, dir string) {
	for _, c := range *cands {
		if c.dir == dir {
			return
		}
	}
	rel, _ := filepath.Rel(base, dir)
	depth := 0
	if rel != "." {
		depth = len(strings.Split(rel, string(filepath.Separator)))
	}
	*cands = append(*cands, candidate{dir: dir, depth: depth})
}

func isAppMarkerDir(dir string) bool {
	if b, err := os.ReadFile(filepath.Join(dir, "pubspec.yaml")); err == nil && strings.Contains(string(b), "flutter") {
		return true
	}
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		s := string(b)
		if strings.Contains(s, `"react-native"`) || strings.Contains(s, `"expo"`) {
			return true
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "app.json")); err == nil && strings.Contains(string(b), `"expo"`) {
		return true
	}
	if b, err := os.ReadFile(filepath.Join(dir, "project.yml")); err == nil && strings.Contains(string(b), "targets:") {
		return true
	}
	return false
}

func detectKind(root string) Kind {
	if b, err := os.ReadFile(filepath.Join(root, "pubspec.yaml")); err == nil && strings.Contains(string(b), "flutter") {
		return Flutter
	}
	pkg, _ := os.ReadFile(filepath.Join(root, "package.json"))
	app, _ := os.ReadFile(filepath.Join(root, "app.json"))
	if strings.Contains(string(pkg), `"expo"`) || strings.Contains(string(app), `"expo"`) {
		return Expo
	}
	if strings.Contains(string(pkg), `"react-native"`) {
		return ReactNative
	}
	if _, err := os.Stat(filepath.Join(root, "project.yml")); err == nil {
		return Xcodegen
	}
	return Native
}

func (p *Project) rel(abs string) string {
	r, err := filepath.Rel(p.Root, abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(r)
}

func (p *Project) diag(format string, args ...any) {
	p.Diagnostics = append(p.Diagnostics, fmt.Sprintf(format, args...))
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func mergeInto(dst map[string]any, src map[string]any) {
	for k, v := range src {
		if _, ok := dst[k]; !ok {
			dst[k] = v
		}
	}
}
