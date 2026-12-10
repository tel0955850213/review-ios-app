package project

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(name string) string { return filepath.Join("..", "..", "testdata", "fixtures", name) }

func load(t *testing.T, name string) *Project {
	t.Helper()
	p, err := Load(fixture(name), nil)
	if err != nil {
		t.Fatalf("Load(%s): %v", name, err)
	}
	return p
}

func TestLoadNativeMergesInfoPlist(t *testing.T) {
	p := load(t, "native-clean")
	if p.Kind != Native {
		t.Fatalf("Kind = %q", p.Kind)
	}
	if len(p.Targets) != 1 || p.Targets[0].Name != "Sample" {
		t.Fatalf("Targets = %+v", p.Targets)
	}
	if !p.HasInfoKey("NSCameraUsageDescription") {
		t.Fatal("missing NSCameraUsageDescription")
	}
	if _, ok := p.Entitlements["com.apple.developer.applesignin"]; !ok {
		t.Fatal("entitlements not loaded")
	}
}

func TestInfoKeysMergeBuildSettings(t *testing.T) {
	p := load(t, "native-risky")
	if got := p.InfoString("NSMicrophoneUsageDescription"); got != "Record voice notes" {
		t.Fatalf("build-setting key = %q", got)
	}
	if got := p.InfoString("NSPhotoLibraryUsageDescription"); got != "Need access" {
		t.Fatalf("plist key via $(SRCROOT) = %q", got)
	}
}

func TestDiscoverIgnoresPodsProject(t *testing.T) {
	p := load(t, "rn-risky")
	if p.Kind != ReactNative {
		t.Fatalf("Kind = %q", p.Kind)
	}
	for _, tg := range p.Targets {
		if strings.HasPrefix(tg.Name, "Pods") {
			t.Fatalf("Pods target analyzed: %+v", tg)
		}
	}
	if len(p.Targets) != 1 {
		t.Fatalf("Targets = %+v", p.Targets)
	}
	if !p.HasDep("react-native-vision-camera") {
		t.Fatal("package.json deps not loaded")
	}
}

func TestExpoManagedNoIOSFolder(t *testing.T) {
	p := load(t, "expo-managed")
	if p.Kind != Expo {
		t.Fatalf("Kind = %q", p.Kind)
	}
	if len(p.Targets) != 0 {
		t.Fatalf("Targets = %+v", p.Targets)
	}
	if !p.HasInfoKey("NSLocationWhenInUseUsageDescription") {
		t.Fatal("expo infoPlist not merged")
	}
	if _, ok := p.Entitlements["com.apple.developer.applesignin"]; !ok {
		t.Fatal("usesAppleSignIn not mapped to entitlement")
	}
}

func TestFlutterDepsFromPubspec(t *testing.T) {
	p := load(t, "flutter-risky")
	if p.Kind != Flutter {
		t.Fatalf("Kind = %q", p.Kind)
	}
	if !p.HasDep("google_sign_in") || !p.HasDep("flutter_test") {
		t.Fatal("pubspec deps not loaded")
	}
}

func TestXcodegenKind(t *testing.T) {
	p := load(t, "xcodegen")
	if p.Kind != Xcodegen || p.XcodegenYML == nil {
		t.Fatalf("Kind = %q yml=%v", p.Kind, p.XcodegenYML != nil)
	}
	if got := p.InfoString("CFBundleDisplayName"); got != "Gen Sample" {
		t.Fatalf("info.properties not merged: %q", got)
	}
}

func TestMalformedPbxprojIsDiagnostic(t *testing.T) {
	p := load(t, "malformed")
	if len(p.Diagnostics) != 1 {
		t.Fatalf("Diagnostics = %v", p.Diagnostics)
	}
}

func TestEmptyIsNoProject(t *testing.T) {
	_, err := Load(fixture("empty"), nil)
	if !errors.Is(err, ErrNoProject) {
		t.Fatalf("err = %v", err)
	}
}

func TestPrivacyManifestFound(t *testing.T) {
	p := load(t, "native-clean")
	if len(p.PrivacyManifests) == 0 {
		t.Fatal("manifest not found")
	}
	if _, ok := p.PrivacyManifest["NSPrivacyAccessedAPITypes"]; !ok {
		t.Fatalf("manifest not parsed: %v", p.PrivacyManifest)
	}
}

func TestPrivacyManifestNotInTargetIsUnbundled(t *testing.T) {
	root := t.TempDir()
	copyTree(t, fixture("native-risky"), root)
	writeFile(t, filepath.Join(root, "Risky", "PrivacyInfo.xcprivacy"), "<plist><dict/></plist>")
	p, err := Load(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.PrivacyManifests) != 0 || len(p.UnbundledPrivacyManifests) != 1 {
		t.Fatalf("bundled=%v unbundled=%v", p.PrivacyManifests, p.UnbundledPrivacyManifests)
	}
}

func TestMonorepoPicksAppRoot(t *testing.T) {
	root := t.TempDir()
	copyTree(t, fixture("rn-risky"), filepath.Join(root, "mobile"))
	writeFile(t, filepath.Join(root, "backend", "server.js"), "const url = 'http://localhost:8080'\n")
	writeFile(t, filepath.Join(root, "backend", "package.json"), `{"dependencies":{"express":"4"}}`)
	p, err := Load(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Prefix != "mobile" {
		t.Fatalf("Prefix = %q", p.Prefix)
	}
	if len(p.Source.Files(".js")) != 0 {
		t.Fatalf("backend scanned: %v", p.Source.Files(".js"))
	}
}

func TestMultipleAppsIsError(t *testing.T) {
	root := t.TempDir()
	copyTree(t, fixture("native-clean"), filepath.Join(root, "a"))
	copyTree(t, fixture("native-risky"), filepath.Join(root, "b"))
	_, err := Load(root, nil)
	if !errors.Is(err, ErrMultipleProjects) || !strings.Contains(err.Error(), "a") || !strings.Contains(err.Error(), "b") {
		t.Fatalf("err = %v", err)
	}
}

func TestExpoPluginsAndConfig(t *testing.T) {
	p := load(t, "expo-managed")
	if got := p.ExpoPlugins["expo-camera"]["cameraPermission"]; got != "Scan receipts to attach them to your trip expenses" {
		t.Fatalf("plugin options = %v", p.ExpoPlugins)
	}
	if v, ok := p.Info["ITSAppUsesNonExemptEncryption"].(bool); !ok || v {
		t.Fatalf("usesNonExemptEncryption not mapped: %v", p.Info["ITSAppUsesNonExemptEncryption"])
	}
	if !p.PrivacyAPICategories["NSPrivacyAccessedAPICategoryUserDefaults"] || len(p.PrivacyManifests) != 1 {
		t.Fatalf("expo privacyManifests not loaded: %v %v", p.PrivacyAPICategories, p.PrivacyManifests)
	}
}

func TestNestedIndependentAppIsExcluded(t *testing.T) {
	root := t.TempDir()
	copyTree(t, fixture("native-clean"), root)
	copyTree(t, fixture("rn-risky"), filepath.Join(root, "mobile"))
	writeFile(t, filepath.Join(root, "mobile", "ios", "Podfile.lock"), "PODS:\n  - RevenueCat (5.0.0)\n\nDEPENDENCIES:\n")
	p, err := Load(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != Native || p.Prefix != "" {
		t.Fatalf("Kind=%q Prefix=%q", p.Kind, p.Prefix)
	}
	if len(p.Diagnostics) != 1 || !strings.Contains(p.Diagnostics[0], "mobile") {
		t.Fatalf("Diagnostics = %v", p.Diagnostics)
	}
	if p.HasDep("revenuecat") || p.HasDep("react-native-vision-camera") {
		t.Fatalf("nested app deps leaked: %v", p.Deps)
	}
	for _, f := range p.Source.Files() {
		if strings.HasPrefix(f, "mobile/") {
			t.Fatalf("nested app file indexed: %s", f)
		}
	}
	for _, tg := range p.Targets {
		if tg.Name == "RnRisky" {
			t.Fatal("nested app target loaded")
		}
	}
}

func TestReactNativeKeepsItsIOSFolder(t *testing.T) {
	p := load(t, "rn-risky")
	if len(p.Targets) != 1 || p.Targets[0].Name != "RnRisky" {
		t.Fatalf("Targets = %+v", p.Targets)
	}
}
