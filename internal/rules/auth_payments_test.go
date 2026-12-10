package rules

import (
	"testing"

	"github.com/review-ios-app/review-ios-app/internal/testutil"
)

const purchaseCode = `import StoreKit
struct Paywall {
    func load() async throws { _ = try await Product.products(for: ["pro.monthly.subscription"]) }
}
`

func TestRIA010FlagsGoogleWithoutApple(t *testing.T) {
	f := expectOne(t, "RIA010", loadFixture(t, "flutter-risky"))
	if f.File != "lib/main.dart" || f.Line != 2 || f.Severity != Error {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA010PassesWithApple(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Login.swift", "import GoogleSignIn\nlet g = GIDSignIn.sharedInstance\n")
	expectNone(t, "RIA010", loadAt(t, dir))
}

func TestRIA011SignUpWithoutDelete(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-risky")
	testutil.Write(t, dir, "Risky/Auth.swift", "func signUp(email: String) async throws {}\n")
	f := expectOne(t, "RIA011", loadAt(t, dir))
	if f.File != "Risky/Auth.swift" || f.Severity != Warning {
		t.Fatalf("finding = %+v", f)
	}
}

func TestRIA011PassesWithDelete(t *testing.T) {
	expectNone(t, "RIA011", loadFixture(t, "native-clean"))
}

func TestRIA020PromoCode(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Redeem.swift", "Text(\"Enter promo code to unlock Pro\")\n")
	expectOne(t, "RIA020", loadAt(t, dir))
	testutil.Write(t, dir, "Sample/Offer.swift", "SKPaymentQueue.default().presentCodeRedemptionSheet()\n")
	expectNone(t, "RIA020", loadAt(t, dir))
}

func TestRIA021MissingTerms(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Paywall.swift", purchaseCode)
	f := expectOne(t, "RIA021", loadAt(t, dir))
	if f.File != "Sample/Paywall.swift" {
		t.Fatalf("finding = %+v", f)
	}
	testutil.Write(t, dir, "Sample/Legal.swift", "let terms = \"Terms of Use\"\nlet privacy = \"Privacy Policy\"\n")
	expectNone(t, "RIA021", loadAt(t, dir))
}

func TestRIA022NoRestore(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-clean")
	testutil.Write(t, dir, "Sample/Paywall.swift", purchaseCode)
	f := expectOne(t, "RIA022", loadAt(t, dir))
	if f.Severity != Error {
		t.Fatalf("finding = %+v", f)
	}
	testutil.Write(t, dir, "Sample/Restore.swift", "try await AppStore.sync()\n")
	expectNone(t, "RIA022", loadAt(t, dir))
}
