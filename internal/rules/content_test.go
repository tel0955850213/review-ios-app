package rules

import (
	"testing"

	"github.com/review-ios-app/review-ios-app/internal/testutil"
)

func TestRIA030DismissiblePrompt(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Onboarding.swift", "import CoreLocation\nlet m = CLLocationManager()\nfunc ask() { m.requestWhenInUseAuthorization() }\nlet later = Button(\"Not now\") {}\n")
	f := expectOne(t, "RIA030", loadAt(t, dir))
	if f.File != "Sample/Onboarding.swift" || f.Line != 4 {
		t.Fatalf("finding = %+v", f)
	}
	testutil.Write(t, dir, "Sample/Onboarding.swift", "import CoreLocation\nlet m = CLLocationManager()\nfunc ask() { m.requestWhenInUseAuthorization() }\n")
	expectNone(t, "RIA030", loadAt(t, dir))
}

func TestRIA040Placeholder(t *testing.T) {
	f := expectOne(t, "RIA040", loadFixture(t, "flutter-risky"))
	if f.File != "lib/main.dart" || f.Line != 3 {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA040", loadFixture(t, "native-clean"))
}

func TestRIA040IgnoresTodoComments(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Later.swift", "// TODO: refactor\nlet x = 1 // Coming soon in v2\n")
	expectNone(t, "RIA040", loadAt(t, dir))
}

func TestRIA041IgnoresTests(t *testing.T) {
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "src/__tests__/api.test.ts", "const u = 'http://localhost:3000'\n")
	f := expectOne(t, "RIA041", loadAt(t, dir))
	if f.File != "src/App.tsx" || f.Line != 1 {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA041IgnoresDevOnlyLines(t *testing.T) {
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "src/App.tsx", "const API = __DEV__ ? 'http://localhost:3000' : 'https://api.example.com';\n")
	expectNone(t, "RIA041", loadAt(t, dir))
}

func TestRIA050UnusedHealthKit(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Sample.entitlements", testutil.Plist(`<key>com.apple.developer.healthkit</key><true/>`))
	f := expectOne(t, "RIA050", loadAt(t, dir))
	if f.File != "Sample/Sample.entitlements" {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA050", loadFixture(t, "native-clean"))
}

func TestRIA060MissingVersionVars(t *testing.T) {
	f := expectOne(t, "RIA060", loadFixture(t, "xcodegen"))
	if f.File != "project.yml" {
		t.Fatalf("finding = %+v", f)
	}
	dir := testutil.CopyFixture(t, "xcodegen")
	testutil.Write(t, dir, "project.yml", `name: Gen
targets:
  Gen:
    type: application
    platform: iOS
    info:
      path: Gen/Info.plist
      properties:
        CFBundleShortVersionString: "$(MARKETING_VERSION)"
        CFBundleVersion: "$(CURRENT_PROJECT_VERSION)"
`)
	expectNone(t, "RIA060", loadAt(t, dir))
}
