package rules

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tel0955850213/review-ios-app/internal/project"
)

var (
	// matches `brew install`, `"$BREW" install`, `${BREW} install`, `$(command -v brew) install`
	brewInstall = regexp.MustCompile(`(?i)^\s*[^#]*\bbrew\b[^\s]*\s+install\b`)
	envUsage    = re(`process\.env\.(EXPO_PUBLIC_|REACT_NATIVE_)\w+|from\s+['"]@env['"]|react-native-config|react-native-dotenv`)
	envMention  = regexp.MustCompile(`\.env\b|EXPO_PUBLIC_`)
)

var ria070 = Meta{
	ID: "RIA070", Title: "Xcode project or workspace not committed", Guideline: "Xcode Cloud",
	Severity: Error, Confidence: High,
	Explain: `Xcode Cloud only sees what is pushed. If the .xcodeproj or .xcworkspace the workflow
builds is git-ignored or never committed, the run fails within seconds
("Workspace … does not exist") and still uses up a build number.

Fix: commit project.pbxproj and the workspace's contents.xcworkspacedata (React Native
templates often ignore *.xcworkspace; un-ignore it).

Real case: a React Native app's workspace was excluded by three nested .gitignore files,
so the first Cloud run failed after 20 seconds.`,
}

var ria071 = Meta{
	ID: "RIA071", Title: "No shared scheme committed", Guideline: "Xcode Cloud",
	Severity: Error, Confidence: High,
	Explain: `Xcode Cloud can only build schemes marked "Shared", which live in
xcshareddata/xcschemes/ and must be committed.

Fix: Product › Scheme › Manage Schemes…, tick Shared for the app scheme, commit the
.xcscheme file.`,
}

var ria072 = Meta{
	ID: "RIA072", Title: "ci_scripts install tools with Homebrew", Guideline: "Xcode Cloud",
	Severity: Warning, Confidence: High,
	Explain: `Homebrew no longer ships prebuilt bottles for Xcode Cloud's Intel runners, so
brew install compiles node, cocoapods and friends from source: slow, and it fails.

Fix: download Node's official tarball (and write ios/.xcode.env.local with
NODE_BINARY), and install CocoaPods with the image's Ruby:
gem install cocoapods --user-install.

Real case: a post-clone script that ran brew install node@20 cocoapods failed and
burned a build number.`,
}

var ria073 = Meta{
	ID: "RIA073", Title: "CI script not executable or not committed", Guideline: "Xcode Cloud",
	Severity: Error, Confidence: High,
	Explain: `Xcode Cloud runs ci_scripts/ci_post_clone.sh (and the other ci_*.sh hooks) only if the
file is committed with the executable bit. Otherwise it is silently skipped and the build
fails later (missing node_modules, Pods or generated project).

Fix: chmod +x ci_scripts/*.sh && git add --chmod=+x ci_scripts/*.sh, then commit.`,
}

var ria074 = Meta{
	ID: "RIA074", Title: "Podfile.lock not committed", Guideline: "Xcode Cloud",
	Severity: Warning, Confidence: High,
	Explain: `Without a committed Podfile.lock, pod install in the cloud resolves newer pod versions
than the ones you tested, so Cloud builds differ from local builds or fail.

Fix: commit Podfile.lock.`,
}

var ria075 = Meta{
	ID: "RIA075", Title: ".env missing in Xcode Cloud", Guideline: "Xcode Cloud",
	Severity: Warning, Confidence: Heuristic,
	Explain: `The JavaScript bundle reads build-time variables (EXPO_PUBLIC_*, @env,
react-native-config), but .env is not committed and no ci_scripts file creates it.
Cloud builds then ship without those values: the app can open to a blank screen in
production.

Fix: commit a .env that holds only public values, or define the variables in the Xcode
Cloud workflow and write them to .env in ci_post_clone.sh; make the script fail fast
when a required key is missing.

Real case: every Cloud build of a React Native app, including the one already on the
App Store, opened to a white screen because .env was git-ignored.`,
}

func init() {
	register(Rule{Meta: ria070, Check: func(p *project.Project) []Finding {
		if !p.XcodeCloud || p.Git == nil {
			return nil
		}
		var out []Finding
		seen := map[string]bool{}
		for _, t := range p.Targets {
			if seen[t.ProjectPath] {
				continue
			}
			seen[t.ProjectPath] = true
			if !p.Git.Tracked(t.ProjectPath + "/project.pbxproj") {
				out = append(out, ria070.finding(fmt.Sprintf("%s is not committed, so Xcode Cloud cannot open it", t.ProjectPath),
					"Commit project.pbxproj (remove it from .gitignore).", t.ProjectPath, 0))
			}
		}
		for _, ws := range p.Workspaces {
			if !p.Git.Tracked(ws + "/contents.xcworkspacedata") {
				out = append(out, ria070.finding(fmt.Sprintf("%s is not committed, so Xcode Cloud fails with \"Workspace does not exist\"", ws),
					"Commit contents.xcworkspacedata (remove *.xcworkspace from .gitignore).", ws, 0))
			}
		}
		return out
	}})

	register(Rule{Meta: ria071, Check: func(p *project.Project) []Finding {
		if !p.XcodeCloud || p.Git == nil {
			return nil
		}
		containers := append([]string{}, p.Workspaces...)
		for _, t := range p.Targets {
			containers = append(containers, t.ProjectPath)
		}
		if len(containers) == 0 {
			return nil
		}
		shared := p.Git.Any(func(rel string) bool {
			if !strings.HasSuffix(rel, ".xcscheme") || !strings.Contains(rel, "/xcshareddata/xcschemes/") {
				return false
			}
			for _, c := range containers {
				if strings.HasPrefix(rel, c+"/") {
					return true
				}
			}
			return false
		})
		if shared {
			return nil
		}
		return []Finding{ria071.finding("no shared scheme is committed, so Xcode Cloud has nothing to build",
			"Mark the app scheme as Shared (Manage Schemes…) and commit the .xcscheme file.", containers[len(containers)-1], 0)}
	}})

	register(Rule{Meta: ria072, Check: func(p *project.Project) []Finding {
		var out []Finding
		for _, s := range p.CIScripts {
			for i, line := range scriptLines(p, s) {
				if brewInstall.MatchString(line) {
					out = append(out, ria072.finding("ci script installs tools with Homebrew, which now builds from source on Xcode Cloud",
						"Use Node's official tarball and gem install cocoapods --user-install instead of brew.", s, i+1))
					break
				}
			}
		}
		return out
	}})

	register(Rule{Meta: ria073, Check: func(p *project.Project) []Finding {
		var out []Finding
		for _, s := range p.CIScripts {
			switch {
			case p.Git != nil && !p.Git.Tracked(s):
				out = append(out, ria073.finding("ci script is not committed, so Xcode Cloud never runs it",
					"git add the script with the executable bit (git add --chmod=+x).", s, 0))
			case p.Git != nil && p.Git.Mode(s) != "100755":
				out = append(out, ria073.finding("ci script is committed without the executable bit, so Xcode Cloud skips it",
					"Run git add --chmod=+x on the script and commit.", s, 0))
			case p.Git == nil:
				if st, err := os.Stat(filepath.Join(p.Root, s)); err == nil && st.Mode()&0o111 == 0 {
					out = append(out, ria073.finding("ci script is not executable, so Xcode Cloud skips it",
						"chmod +x the script and commit it with the executable bit.", s, 0))
				}
			}
		}
		return out
	}})

	register(Rule{Meta: ria074, Check: func(p *project.Project) []Finding {
		if !p.XcodeCloud {
			return nil
		}
		var out []Finding
		for _, pf := range p.Podfiles {
			lock := path.Join(path.Dir(pf), "Podfile.lock")
			committed := p.Git != nil && p.Git.Tracked(lock)
			if p.Git == nil {
				_, err := os.Stat(filepath.Join(p.Root, lock))
				committed = err == nil
			}
			if !committed {
				out = append(out, ria074.finding("Podfile.lock is not committed, so Xcode Cloud may install different pod versions",
					"Commit Podfile.lock.", pf, 0))
			}
		}
		return out
	}})

	register(Rule{Meta: ria075, Check: func(p *project.Project) []Finding {
		if !p.XcodeCloud || (p.Kind != project.ReactNative && p.Kind != project.Expo) {
			return nil
		}
		uses := codeMatches(p, envUsage)
		if len(uses) == 0 || (p.Git != nil && p.Git.Tracked(".env")) {
			return nil
		}
		for _, s := range p.CIScripts {
			for _, line := range scriptLines(p, s) {
				if envMention.MatchString(line) && !strings.HasPrefix(strings.TrimSpace(line), "#") {
					return nil
				}
			}
		}
		ev := uses[0]
		return []Finding{ria075.finding(fmt.Sprintf("app reads %s at build time, but .env is not committed and no ci script creates it", ev.What),
			"Commit a public-only .env, or write it in ci_post_clone.sh from Xcode Cloud workflow variables (and fail fast if a key is missing).", ev.File, ev.Line)}
	}})
}

func scriptLines(p *project.Project, rel string) []string {
	b, err := os.ReadFile(filepath.Join(p.Root, rel))
	if err != nil {
		return nil
	}
	return strings.Split(string(b), "\n")
}
