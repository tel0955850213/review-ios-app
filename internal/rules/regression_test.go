package rules

import (
	"testing"

	"github.com/review-ios-app/review-ios-app/internal/testutil"
)

// Regressions found by running against real apps (all rewritten with fictional code).

func TestRIA020IgnoresCommentsAndSequenceWords(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Cycle.swift", "/// 由六十甲子序號（0=甲子）建立\nlet n = 1\n")
	testutil.Write(t, dir, "Sample/Notes.swift", "// Users can restore with the same Apple ID, no promo code needed.\n")
	expectNone(t, "RIA020", loadAt(t, dir))
}

func TestRIA021RecognizesShortLinkLabels(t *testing.T) {
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "src/Paywall.tsx", "import Purchases from 'react-native-purchases';\nconst plan = 'monthly subscription';\nPurchases.purchasePackage(p);\nopen('https://example.com/terms.html'); <Text>Terms</Text>\nopen('https://example.com/privacy.html'); <Text>Privacy</Text>\n")
	expectNone(t, "RIA021", loadAt(t, dir))
}

func TestRIA021StreamSubscriptionIsNotASubscription(t *testing.T) {
	dir := testutil.CopyFixture(t, "flutter-risky")
	testutil.Write(t, dir, "pubspec.yaml", "name: sample_flutter\ndependencies:\n  flutter:\n    sdk: flutter\n  purchases_flutter: ^8.0.0\n")
	testutil.Write(t, dir, "lib/store.dart", "StreamSubscription<int>? sub;\nawait Purchases.configure(cfg);\n")
	expectNone(t, "RIA021", loadAt(t, dir))
}

func TestRIA022WithoutSubscriptionIsWarning(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Store.swift", "let products = try await Product.products(for: [\"reading.once\"])\n")
	f := expectOne(t, "RIA022", loadAt(t, dir))
	if f.Severity != Warning {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA030RequiresButtonLabel(t *testing.T) {
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, dir, "src/Create.tsx", "await Location.requestForegroundPermissionsAsync();\nAlert.alert('無法載入地點', '請重試，或稍後改用基本搜尋。');\n")
	expectNone(t, "RIA030", loadAt(t, dir))
}

func TestRIA041NativeProjectIgnoresJavaScript(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "backend/src/server.js", "app.listen(3000, () => console.log('http://localhost:3000'))\n")
	expectNone(t, "RIA041", loadAt(t, dir))
}

func TestGeneratedPluginRegistrantIgnored(t *testing.T) {
	dir := testutil.CopyFixture(t, "flutter-risky")
	testutil.Write(t, dir, "ios/Runner/GeneratedPluginRegistrant.m", "[FLTSharedPreferencesPlugin registerWithRegistrar:r]; // UserDefaults\n")
	for _, f := range run(t, "RIA004", loadAt(t, dir)) {
		if f.File == "ios/Runner/GeneratedPluginRegistrant.m" {
			t.Fatalf("generated file used as evidence: %+v", f)
		}
	}
}

func TestCodeSearchKeepsFilesNamedLatest(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/LatestFeed.swift", "import CoreLocation\nlet m = CLLocationManager()\n")
	f := expectOne(t, "RIA001", loadAt(t, dir))
	if f.File != "Sample/LatestFeed.swift" {
		t.Fatalf("finding = %+v", f)
	}
	testutil.Write(t, dir, "Sample/LatestFeed.swift", "let x = 1\n")
	testutil.Write(t, dir, "SampleTests/LocationTests.swift", "let m = CLLocationManager()\n")
	expectNone(t, "RIA001", loadAt(t, dir))
}

func TestCommentsAreNotEvidence(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Old.swift", "// Removed CLLocationManager in v2\n/* HKHealthStore is gone */\n   * CNContactStore note\n")
	expectNone(t, "RIA001", loadAt(t, dir))
}
