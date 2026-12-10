package rules

import (
	"strings"
	"testing"

	"github.com/tel0955850213/review-ios-app/internal/testutil"
)

const postClone = "ios/ci_scripts/ci_post_clone.sh"

// cloudRN returns an rn-risky copy that uses Xcode Cloud (a workspace, a Podfile and an executable post-clone script).
func cloudRN(t *testing.T, script string) string {
	t.Helper()
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "ios/RnRisky.xcworkspace/contents.xcworkspacedata", "<Workspace/>")
	testutil.Write(t, dir, "ios/RnRisky.xcodeproj/xcshareddata/xcschemes/RnRisky.xcscheme", "<Scheme/>")
	testutil.Write(t, dir, "ios/Podfile", "platform :ios, '15.1'\n")
	testutil.Write(t, dir, "ios/Podfile.lock", "PODS:\n  - RNVisionCamera (4.0.0)\n")
	testutil.Write(t, dir, postClone, script)
	testutil.Chmod(t, dir, postClone, 0o755)
	return dir
}

func TestXcodeCloudRulesQuietWithoutCloud(t *testing.T) {
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "ios/Podfile", "platform :ios, '15.1'\n")
	testutil.GitInit(t, dir, "package.json")
	p := loadAt(t, dir)
	for _, id := range []string{"RIA070", "RIA071", "RIA072", "RIA073", "RIA074", "RIA075"} {
		expectNone(t, id, p)
	}
}

func TestRIA070WorkspaceNotCommitted(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.GitInit(t, dir, "package.json", "src", "ios/RnRisky", "ios/RnRisky.xcodeproj", "ios/Podfile", "ios/Podfile.lock", "ios/ci_scripts")
	f := expectOne(t, "RIA070", loadAt(t, dir))
	if f.File != "ios/RnRisky.xcworkspace" || f.Severity != Error || !strings.Contains(f.Message, "not committed") {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA070PassesWhenCommitted(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.GitInit(t, dir)
	expectNone(t, "RIA070", loadAt(t, dir))
}

func TestRIA071NoSharedScheme(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample.xcodeproj/xcshareddata/xcodecloud/manifest.json", "{}")
	testutil.GitInit(t, dir)
	f := expectOne(t, "RIA071", loadAt(t, dir))
	if f.File != "Sample.xcodeproj" || f.Severity != Error {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA071", loadAt(t, cloudCommitted(t)))
}

func cloudCommitted(t *testing.T) string {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.GitInit(t, dir)
	return dir
}

func TestRIA072Homebrew(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\n# brew install is slow\nbrew install node@20 cocoapods\n")
	testutil.GitInit(t, dir)
	f := expectOne(t, "RIA072", loadAt(t, dir))
	if f.File != postClone || f.Line != 3 || f.Severity != Warning {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA072", loadAt(t, cloudCommitted(t)))
}

func TestRIA073NotExecutable(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.Chmod(t, dir, postClone, 0o644)
	testutil.GitInit(t, dir)
	f := expectOne(t, "RIA073", loadAt(t, dir))
	if f.File != postClone || f.Severity != Error || !strings.Contains(f.Message, "executable") {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA073", loadAt(t, cloudCommitted(t)))
}

func TestRIA073NotCommitted(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.GitInit(t, dir, "package.json")
	f := expectOne(t, "RIA073", loadAt(t, dir))
	if !strings.Contains(f.Message, "not committed") {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA073NoGitChecksFileMode(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.Chmod(t, dir, postClone, 0o644)
	expectOne(t, "RIA073", loadAt(t, dir))
}

func TestRIA074PodfileLock(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.GitInit(t, dir, "package.json", "ios/Podfile", "ios/ci_scripts")
	f := expectOne(t, "RIA074", loadAt(t, dir))
	if f.File != "ios/Podfile" || f.Severity != Warning {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA074", loadAt(t, cloudCommitted(t)))
}

func TestRIA075EnvMissingInCloud(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nnpm ci\n")
	testutil.Write(t, dir, "src/config.ts", "export const API = process.env.EXPO_PUBLIC_API_URL;\n")
	testutil.Write(t, dir, ".env", "EXPO_PUBLIC_API_URL=https://api.example.com\n")
	testutil.Write(t, dir, ".gitignore", ".env\n")
	testutil.GitInit(t, dir)
	f := expectOne(t, "RIA075", loadAt(t, dir))
	if f.File != "src/config.ts" || f.Line != 1 {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA075PassesWhenScriptWritesEnv(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\necho \"EXPO_PUBLIC_API_URL=$API_URL\" > ../.env\n")
	testutil.Write(t, dir, "src/config.ts", "export const API = process.env.EXPO_PUBLIC_API_URL;\n")
	testutil.Write(t, dir, ".gitignore", ".env\n")
	testutil.GitInit(t, dir)
	expectNone(t, "RIA075", loadAt(t, dir))
}

func TestRIA072BrewThroughVariable(t *testing.T) {
	dir := cloudRN(t, "#!/bin/sh\nBREW=\"$(command -v brew)\"\n\"$BREW\" install node cocoapods\n")
	testutil.GitInit(t, dir)
	f := expectOne(t, "RIA072", loadAt(t, dir))
	if f.Line != 3 {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA072BrewPrefixIsFine(t *testing.T) {
	dir := cloudRN(t, "#!/bin/zsh\nBREW_PREFIX=\"$(brew --prefix 2>/dev/null || echo /usr/local)\"\ngem install cocoapods --user-install\n")
	testutil.GitInit(t, dir)
	expectNone(t, "RIA072", loadAt(t, dir))
}
