package rules

import (
	"fmt"

	"github.com/review-ios-app/review-ios-app/internal/project"
)

var (
	thirdPartyLogin = Signal{
		Code: re(`GIDSignIn|FBSDKLoginKit|LoginManager\(\)|GoogleSignin\b|GoogleSignIn\(|signInWithGoogle|GoogleAuthProvider|FacebookAuthProvider|LineSDK|KakaoSDK|provider:\s*['"](google|facebook)['"]|OAuthProvider\.(google|facebook)`),
		Deps: []string{"GoogleSignIn", "FBSDKLoginKit", "@react-native-google-signin/google-signin", "react-native-fbsdk-next", "google_sign_in", "flutter_facebook_auth"},
	}
	appleLogin = Signal{
		Code:         re(`ASAuthorizationAppleIDProvider|SignInWithAppleButton|AppleAuthentication|appleAuth\b|SignInWithApple|AppleAuthProvider|OAuthProvider\(\s*["']apple\.com|provider:\s*['"]apple['"]|OAuthProvider\.apple`),
		Deps:         []string{"expo-apple-authentication", "@invertase/react-native-apple-authentication", "sign_in_with_apple", "the_apple_sign_in"},
		Entitlements: []string{"com.apple.developer.applesignin"},
	}
	signUpCode     = re(`createUser|createUserWithEmail|\bsignUp\(|auth\.signUp|registerUser|createAccount\(`)
	deleteAccount  = re(`(?i)deleteUser|deleteAccount|delete_account|deleteMyAccount|auth\.admin\.deleteUser|user\.delete\(|currentUser\??\.delete\(|delete\s+(my\s+)?account|刪除帳號|删除账号|刪除帳戶|删除账户|アカウント削除`)
	unlockWord     = `(?i)((promo|redeem|redemption|activation|coupon)\s*code|license\s*key|優惠碼|兌換碼|啟用碼|优惠码|兑换码|激活码)`
	unlockCodes    = re(unlockWord)
	offerCodeSheet = re(`presentOfferCodeRedeemSheet|presentCodeRedemptionSheet|offerCodeRedemption`)
	purchases      = Signal{
		Code: re(`Product\.products|SKProductsRequest|Purchases\.(shared|configure|purchase)|requestPurchase|requestSubscription|InAppPurchase\.instance|SubscriptionStoreView`),
		Deps: []string{"react-native-purchases", "react-native-iap", "purchases_flutter", "in_app_purchase", "expo-in-app-purchases", "revenuecat", "purchases-ios", "purchases-ios-spm"},
	}
	subscriptionHint = re(`(?i)(^|[^a-z])subscri|autoRenew|auto-renew|renewable|subscriptionPeriod`)
	termsLink        = re(`(?i)terms\s+of\s+(use|service)|\beula\b|stdeula|terms\.html|/terms\b|>\s*terms\s*<|["']terms["']|使用條款|服務條款|使用条款|服务条款`)
	privacyLink      = re(`(?i)privacy\s+policy|privacy\.html|/privacy\b|>\s*privacy\s*<|["']privacy["']|隱私權政策|隱私政策|隐私政策`)
	restoreCall      = re(`restorePurchases|AppStore\.sync|restoreCompletedTransactions|restoreTransactions|getAvailablePurchases|SubscriptionStoreView`)
)

var ria010 = Meta{
	ID: "RIA010", Title: "Sign in with Apple required", Guideline: "4.8",
	Severity: Error, Confidence: High,
	Explain: `Apps that offer third-party or social login (Google, Facebook, LINE…) must also offer an
equivalent privacy-focused option, in practice Sign in with Apple.

Fix: add Sign in with Apple next to the other login buttons and enable the
com.apple.developer.applesignin capability.

Real case: a macOS/iOS timer app with Google login only was rejected under 4.8 and
passed after adding Sign in with Apple.`,
}

var ria011 = Meta{
	ID: "RIA011", Title: "Account deletion missing", Guideline: "5.1.1(v)",
	Severity: Warning, Confidence: Heuristic,
	Explain: `If users can create an account (including via Sign in with Apple/Google), they must be
able to start deleting it inside the app, not only by email or website.

Fix: add a "Delete Account" action (with confirmation) in settings that deletes the
account and its data, and revoke Sign in with Apple tokens.

Real case: an app was rejected under 5.1.1(v) until a two-step permanent deletion flow
was added to Settings.`,
}

var ria020 = Meta{
	ID: "RIA020", Title: "Unlock codes outside In-App Purchase", Guideline: "3.1.1",
	Severity: Warning, Confidence: Heuristic,
	Explain: `Custom promo, redeem or license codes that unlock paid features bypass In-App Purchase
and are rejected under 3.1.1.

Fix: remove the custom code path and use App Store Offer Codes
(presentOfferCodeRedeemSheet / offerCodeRedemption).

Real case: a backend promo-code endpoint that granted a Pro plan caused a 3.1.1
rejection; switching to Apple Offer Codes resolved it.`,
}

var ria021 = Meta{
	ID: "RIA021", Title: "Paywall missing Terms/EULA or Privacy link", Guideline: "3.1.2",
	Severity: Warning, Confidence: Heuristic,
	Explain: `Auto-renewable subscriptions must show, in the app, a functional link to the Terms of
Use (EULA) and the privacy policy, plus price and period.

Fix: add both links to the paywall (Apple's standard EULA is fine) and put the Terms
link in the App Store description too.`,
}

var ria022 = Meta{
	ID: "RIA022", Title: "No restore purchases", Guideline: "3.1.1",
	Severity: Error, Confidence: Heuristic,
	Explain: `Apps selling subscriptions or non-consumables must offer a way to restore purchases.

Fix: add a "Restore Purchases" button that calls AppStore.sync() (StoreKit 2),
restoreCompletedTransactions() (StoreKit 1) or your SDK's restorePurchases().`,
}

func init() {
	register(Rule{Meta: ria010, Check: func(p *project.Project) []Finding {
		ev, ok := usage(p, thirdPartyLogin)
		if !ok {
			return nil
		}
		if _, apple := usage(p, appleLogin); apple {
			return nil
		}
		return []Finding{ria010.finding(fmt.Sprintf("offers third-party login (%s) but no Sign in with Apple", ev.What),
			"Add Sign in with Apple alongside the other login options.", ev.File, ev.Line)}
	}})

	register(Rule{Meta: ria011, Check: func(p *project.Project) []Finding {
		var ev Evidence
		if m := codeMatches(p, signUpCode); len(m) > 0 {
			ev = m[0]
		} else if e, ok := usage(p, thirdPartyLogin); ok && !e.FromDep {
			ev = e
		} else if e, ok := usage(p, appleLogin); ok && e.Line > 0 {
			ev = e
		} else {
			return nil
		}
		if len(textMatches(p, deleteAccount)) > 0 {
			return nil
		}
		return []Finding{ria011.finding(fmt.Sprintf("users can create an account (%s) but no in-app account deletion was found", ev.What),
			"Add a Delete Account action in settings that removes the account and its data.", ev.File, ev.Line)}
	}})

	register(Rule{Meta: ria020, Check: func(p *project.Project) []Finding {
		var m []Evidence
		for _, ev := range textMatches(p, unlockCodes) {
			if inLiteral(ev.File, lineText(p, ev), unlockWord) {
				m = append(m, ev)
			}
		}
		if len(m) == 0 || len(codeMatches(p, offerCodeSheet)) > 0 {
			return nil
		}
		return []Finding{ria020.finding(fmt.Sprintf("UI mentions %q; custom codes that unlock paid features are not allowed", m[0].What),
			"Use App Store Offer Codes (presentOfferCodeRedeemSheet / offerCodeRedemption) instead of custom codes.", m[0].File, m[0].Line)}
	}})

	register(Rule{Meta: ria021, Check: func(p *project.Project) []Finding {
		ev, ok := usage(p, purchases)
		if !ok || len(textMatches(p, subscriptionHint)) == 0 {
			return nil
		}
		var missing []string
		if len(textMatches(p, termsLink)) == 0 {
			missing = append(missing, "Terms of Use (EULA)")
		}
		if len(textMatches(p, privacyLink)) == 0 {
			missing = append(missing, "privacy policy")
		}
		if len(missing) == 0 {
			return nil
		}
		return []Finding{ria021.finding(fmt.Sprintf("sells subscriptions but no %s link was found", joinAnd(missing)),
			"Show working Terms of Use (EULA) and privacy policy links on the paywall.", ev.File, ev.Line)}
	}})

	register(Rule{Meta: ria022, Check: func(p *project.Project) []Finding {
		ev, ok := usage(p, purchases)
		if !ok || len(codeMatches(p, restoreCall)) > 0 {
			return nil
		}
		f := ria022.finding(fmt.Sprintf("sells in-app purchases (%s) but no restore-purchases call was found", ev.What),
			"Add a Restore Purchases button (AppStore.sync() / restorePurchases()).", ev.File, ev.Line)
		if len(textMatches(p, subscriptionHint)) == 0 {
			f.Severity = Warning
			f.Message += " (required for subscriptions and non-consumables, not for consumables)"
		}
		return []Finding{f}
	}})
}

func joinAnd(items []string) string {
	if len(items) == 2 {
		return items[0] + " or " + items[1]
	}
	return items[0]
}
