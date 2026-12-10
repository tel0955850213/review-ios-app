package project

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tel0955850213/review-ios-app/internal/testutil"
)

func TestXcodeCloudNotDetectedByDefault(t *testing.T) {
	if p := load(t, "native-clean"); p.XcodeCloud {
		t.Fatal("native-clean should not look like an Xcode Cloud project")
	}
}

func TestXcodeCloudDetectedByMarker(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample.xcodeproj/xcshareddata/xcodecloud/manifest.json", "{}")
	p, err := Load(dir, nil)
	if err != nil || !p.XcodeCloud {
		t.Fatalf("XcodeCloud=%v err=%v", p != nil && p.XcodeCloud, err)
	}
}

func TestXcodeCloudDetectedByCIScripts(t *testing.T) {
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "ios/ci_scripts/ci_post_clone.sh", "#!/bin/sh\nnpm ci\n")
	p, err := Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.XcodeCloud || !reflect.DeepEqual(p.CIScripts, []string{"ios/ci_scripts/ci_post_clone.sh"}) {
		t.Fatalf("XcodeCloud=%v CIScripts=%v", p.XcodeCloud, p.CIScripts)
	}
}

func TestWorkspacesAndPodfiles(t *testing.T) {
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "ios/RnRisky.xcworkspace/contents.xcworkspacedata", "<Workspace/>")
	testutil.Write(t, dir, "ios/RnRisky.xcodeproj/project.xcworkspace/contents.xcworkspacedata", "<Workspace/>")
	testutil.Write(t, dir, "ios/Podfile", "platform :ios, '15.1'\n")
	p, err := Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Workspaces, []string{"ios/RnRisky.xcworkspace"}) || !reflect.DeepEqual(p.Podfiles, []string{"ios/Podfile"}) {
		t.Fatalf("Workspaces=%v Podfiles=%v", p.Workspaces, p.Podfiles)
	}
}

func TestGitInfo(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "ci_scripts/ci_post_clone.sh", "#!/bin/sh\n")
	testutil.Chmod(t, dir, "ci_scripts/ci_post_clone.sh", 0o755)
	testutil.GitInit(t, dir, "Sample/Info.plist", "ci_scripts/ci_post_clone.sh")
	p, err := Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Git == nil {
		t.Fatal("Git info not loaded")
	}
	if !p.Git.Tracked("Sample/Info.plist") || p.Git.Tracked("Sample/CameraView.swift") {
		t.Fatal("Tracked() wrong")
	}
	if p.Git.Mode("ci_scripts/ci_post_clone.sh") != "100755" {
		t.Fatalf("Mode = %q", p.Git.Mode("ci_scripts/ci_post_clone.sh"))
	}
}

func TestGitInfoFromSubdirectory(t *testing.T) {
	root := t.TempDir()
	copyTree(t, fixture("rn-risky"), filepath.Join(root, "mobile"))
	testutil.GitInit(t, root)
	p, err := Load(filepath.Join(root, "mobile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Git == nil || !p.Git.Tracked("package.json") {
		t.Fatal("paths must be relative to the app root")
	}
}

func TestNoGitRepoWithXcodeCloudIsDiagnostic(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "ci_scripts/ci_post_clone.sh", "#!/bin/sh\n")
	p, err := Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Git != nil || len(p.Diagnostics) != 1 {
		t.Fatalf("Git=%v Diagnostics=%v", p.Git, p.Diagnostics)
	}
}
