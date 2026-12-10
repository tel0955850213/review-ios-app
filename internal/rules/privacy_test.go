package rules

import (
	"strings"
	"testing"

	"github.com/review-ios-app/review-ios-app/internal/testutil"
)

func TestRIA001FlagsCameraWithoutKey(t *testing.T) {
	f := expectOne(t, "RIA001", loadFixture(t, "native-risky"))
	if f.File != "Risky/Scanner.swift" || f.Line != 4 || !strings.Contains(f.Message, "NSCameraUsageDescription") || f.Severity != Error {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA001PassesWhenKeyPresent(t *testing.T) {
	expectNone(t, "RIA001", loadFixture(t, "native-clean"))
}

func TestRIA001DependencySignalRN(t *testing.T) {
	f := expectOne(t, "RIA001", loadFixture(t, "rn-risky"))
	if f.File != "package.json" || !strings.Contains(f.Message, "react-native-vision-camera") {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA001HealthEntitlement(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Sample.entitlements", testutil.Plist(`<key>com.apple.developer.healthkit</key><true/>`))
	f := expectOne(t, "RIA001", loadAt(t, dir))
	if !strings.Contains(f.Message, "NSHealthShareUsageDescription") || f.File != "Sample/Sample.entitlements" {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA001ExpoPluginOrInfoPlistSatisfies(t *testing.T) {
	expectNone(t, "RIA001", loadFixture(t, "expo-managed"))
}

func TestRIA001ExpoDefaultStringIsWarning(t *testing.T) {
	dir := testutil.CopyFixture(t, "expo-managed")
	testutil.Write(t, dir, "app.json", `{"expo":{"name":"Sample Trips","ios":{"infoPlist":{"NSLocationWhenInUseUsageDescription":"Show nearby trip stops on the map"}}}}`)
	f := expectOne(t, "RIA001", loadAt(t, dir))
	if f.Severity != Warning || !strings.Contains(f.Message, "expo-camera") {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA002Vague(t *testing.T) {
	f := expectOne(t, "RIA002", loadFixture(t, "native-risky"))
	if !strings.Contains(f.Message, "NSPhotoLibraryUsageDescription") || f.Severity != Warning {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA002", loadFixture(t, "native-clean"))
}

func TestRIA002PlaceholderIsVague(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Info.plist", testutil.Plist(`<key>NSCameraUsageDescription</key><string>Allow $(PRODUCT_NAME) to access your camera so you can take pictures</string><key>ITSAppUsesNonExemptEncryption</key><false/>`))
	expectOne(t, "RIA002", loadAt(t, dir))
}

func TestRIA003(t *testing.T) {
	expectOne(t, "RIA003", loadFixture(t, "native-risky"))
	expectNone(t, "RIA003", loadFixture(t, "native-clean"))
	expectNone(t, "RIA003", loadFixture(t, "expo-managed"))
}

func TestRIA004(t *testing.T) {
	f := expectOne(t, "RIA004", loadFixture(t, "native-risky"))
	if f.Severity != Warning || !strings.Contains(f.Message, "UserDefaults") {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA004", loadFixture(t, "native-clean"))
	expectNone(t, "RIA004", loadFixture(t, "expo-managed"))
}

func TestRIA004UnbundledManifest(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-risky")
	testutil.Write(t, dir, "Risky/PrivacyInfo.xcprivacy", testutil.Plist(""))
	f := expectOne(t, "RIA004", loadAt(t, dir))
	if f.File != "Risky/PrivacyInfo.xcprivacy" || !strings.Contains(f.Message, "not copied") {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA005(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/PrivacyInfo.xcprivacy", testutil.Plist(`<key>NSPrivacyAccessedAPITypes</key><array/>`))
	f := expectOne(t, "RIA005", loadAt(t, dir))
	if !strings.Contains(f.Message, "NSPrivacyAccessedAPICategoryUserDefaults") {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA005", loadFixture(t, "native-clean"))
}

func TestRIA042(t *testing.T) {
	f := expectOne(t, "RIA042", loadFixture(t, "native-risky"))
	if f.File != "Risky/Info.plist" {
		t.Fatalf("finding = %+v", f)
	}
	expectNone(t, "RIA042", loadFixture(t, "native-clean"))
}
