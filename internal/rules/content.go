package rules

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/review-ios-app/review-ios-app/internal/project"
)

var (
	permissionRequest = re(`requestAccess|requestAuthorization|requestWhenInUseAuthorization|requestAlwaysAuthorization|requestRecordPermission|requestTrackingAuthorization|PermissionsAndroid|Permissions\.request|requestPermission|request(Foreground|Background|Camera|Media|Microphone)?PermissionsAsync|Permission\.\w+\.request`)
	dismissButton     = re(`(?i)["'](not now|maybe later|later|skip|no thanks)["']|稍後|以後再說|暫不|稍后|以后再说|暂不`)
	placeholderWord   = `(?i)(lorem ipsum|coming soon|test account|敬請期待|即將推出|敬请期待|即将推出|\bTODO\b)`
	placeholderInStr  = re(`["'][^"']*` + placeholderWord + `[^"']*["']|>[^<{]*` + placeholderWord + `[^<]*<`)
	placeholderAny    = re(placeholderWord)
	devEndpoint       = re(`https?://(localhost|127\.0\.0\.1|10\.0\.2\.2|0\.0\.0\.0)\b|[a-z0-9-]+\.ngrok(-free)?\.(io|app|dev)`)
	devOnlyLine       = re(`__DEV__|kDebugMode|#if DEBUG|isDebug|DEBUG`)
)

var ria030 = Meta{
	ID: "RIA030", Title: "Dismissible pre-permission prompt", Guideline: "5.1.1(iv)",
	Severity: Warning, Confidence: Heuristic,
	Explain: `Apps may explain a permission before the system prompt, but the explanation screen must
not let people skip or delay the system request ("Not now", "Maybe later").

Fix: make the explanation's only button continue straight to the system prompt.

Real case: a location explainer with a "Not now" option was rejected under 5.1.1(iv);
removing the custom alert and calling the system prompt directly fixed it.`,
}

var ria040 = Meta{
	ID: "RIA040", Title: "Placeholder or test content", Guideline: "2.1 / 2.2",
	Severity: Warning, Confidence: Heuristic,
	Explain: `Placeholder text ("Coming soon", "Lorem ipsum", "TODO", test accounts) makes the app
look unfinished, which reviewers reject under 2.1 (completeness) or 2.2 (beta/test).

Fix: remove or hide unfinished features before submitting.

Real case: monetization screens that were still visible but not finished caused a
2.2 rejection.`,
}

var ria041 = Meta{
	ID: "RIA041", Title: "Development endpoint in app", Guideline: "2.1",
	Severity: Warning, Confidence: Heuristic,
	Explain: `URLs such as http://localhost, 127.0.0.1 or ngrok tunnels do not work on the reviewer's
device, so features silently fail and the app is rejected as incomplete or crashing.

Fix: point release builds at production endpoints (guard dev URLs with __DEV__ /
#if DEBUG / kDebugMode).`,
}

var ria050 = Meta{
	ID: "RIA050", Title: "Entitlement without matching usage", Guideline: "2.4.5(i) / 2.5.1",
	Severity: Warning, Confidence: Heuristic,
	Explain: `Capabilities the app declares but never uses (HealthKit, HomeKit, push, sandbox file or
device access) are flagged by review, especially on macOS.

Fix: remove the unused entitlement, or make the feature that needs it visible.

Real case: a macOS utility was rejected under 2.4.5(i) for an unused
downloads.read-write entitlement.`,
}

var ria060 = Meta{
	ID: "RIA060", Title: "xcodegen overwrites version numbers", Guideline: "Build shows 1.0 (1)",
	Severity: Warning, Confidence: High,
	Explain: `xcodegen regenerates Info.plist from project.yml. Keys missing from info.properties fall
back to xcodegen defaults, so CFBundleShortVersionString becomes "1.0" and
CFBundleVersion "1" no matter what MARKETING_VERSION says.

Fix: in project.yml info.properties set
  CFBundleShortVersionString: "$(MARKETING_VERSION)"
  CFBundleVersion: "$(CURRENT_PROJECT_VERSION)"

Real case: several TestFlight uploads all showed up as 1.0 (1) because of this.`,
}

type entitlementUse struct {
	key string
	sig Signal
}

func capabilitySignal(name string) Signal {
	for _, c := range capabilities {
		if c.name == name {
			return c.sig
		}
	}
	return Signal{}
}

func entitlementUses() []entitlementUse {
	return []entitlementUse{
		{"com.apple.developer.healthkit", Signal{Code: re(`HKHealthStore`), Deps: []string{"react-native-health", "@kingstinct/react-native-healthkit", "health"}}},
		{"aps-environment", Signal{
			Code: re(`registerForRemoteNotifications|UNUserNotificationCenter|getExpoPushTokenAsync|getDevicePushTokenAsync|messaging\(\)|FirebaseMessaging|OneSignal`),
			Deps: []string{"expo-notifications", "@react-native-firebase/messaging", "firebase_messaging", "react-native-onesignal", "onesignal_flutter", "@notifee/react-native", "react-native-push-notification", "firebasemessaging"}}},
		{"com.apple.developer.homekit", Signal{Code: re(`HMHomeManager`)}},
		{"com.apple.developer.icloud-services", Signal{Code: re(`CKContainer|NSUbiquitousKeyValueStore|CloudKit|forUbiquityContainerIdentifier|ModelConfiguration\([^)]*cloudKit`)}},
		{"com.apple.security.files.downloads.read-write", Signal{Code: re(`downloadsDirectory|/Downloads`)}},
		{"com.apple.security.device.camera", capabilitySignal("camera")},
		{"com.apple.security.device.audio-input", capabilitySignal("microphone")},
	}
}

func init() {
	register(Rule{Meta: ria030, Check: func(p *project.Project) []Finding {
		requests := map[string]bool{}
		for _, ev := range codeMatches(p, permissionRequest) {
			requests[ev.File] = true
		}
		for _, ev := range codeMatches(p, dismissButton) {
			if requests[ev.File] {
				return []Finding{ria030.finding(fmt.Sprintf("permission request screen offers %s before the system prompt", ev.What),
					"Remove the skip/later option; the explainer's only action should open the system prompt.", ev.File, ev.Line)}
			}
		}
		return nil
	}})

	register(Rule{Meta: ria040, Check: func(p *project.Project) []Finding {
		var out []Finding
		for _, m := range p.Source.Search(placeholderAny, textExts...) {
			if isTestPath(m.File) || strings.HasSuffix(m.File, ".json") {
				continue
			}
			ext := path.Ext(m.File)
			if ext != ".strings" && ext != ".xcstrings" && !placeholderInStr.MatchString(m.Text) {
				continue
			}
			out = append(out, ria040.finding(fmt.Sprintf("user-visible text contains %q", placeholderAny.FindString(m.Text)),
				"Remove or hide unfinished features and placeholder text before submitting.", m.File, m.Line))
			if len(out) == 5 {
				break
			}
		}
		return out
	}})

	register(Rule{Meta: ria041, Check: func(p *project.Project) []Finding {
		var out []Finding
		for _, ev := range codeMatches(p, devEndpoint) {
			line := lineText(p, ev)
			base := path.Base(ev.File)
			if devOnlyLine.MatchString(line) || strings.Contains(base, ".config.") {
				continue
			}
			out = append(out, ria041.finding(fmt.Sprintf("development URL %q in app code", ev.What),
				"Use production endpoints in release builds; guard dev URLs with __DEV__ / #if DEBUG / kDebugMode.", ev.File, ev.Line))
			if len(out) == 5 {
				break
			}
		}
		return out
	}})

	register(Rule{Meta: ria050, Check: func(p *project.Project) []Finding {
		var out []Finding
		for _, u := range entitlementUses() {
			if _, ok := p.Entitlements[u.key]; !ok {
				continue
			}
			sig := u.sig
			sig.Entitlements = nil
			if _, used := usage(p, sig); used {
				continue
			}
			out = append(out, ria050.finding(fmt.Sprintf("entitlement %s is declared but no code uses it", u.key),
				"Remove the unused entitlement or ship the feature that needs it.", entitlementsFile(p), 0))
		}
		return out
	}})

	register(Rule{Meta: ria060, Check: func(p *project.Project) []Finding {
		if p.XcodegenYML == nil {
			return nil
		}
		targets, _ := p.XcodegenYML["targets"].(map[string]any)
		names := make([]string, 0, len(targets))
		for n := range targets {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			t, _ := targets[n].(map[string]any)
			if typ, _ := t["type"].(string); !strings.Contains(typ, "application") {
				continue
			}
			info, _ := t["info"].(map[string]any)
			if s, _ := info["path"].(string); s == "" {
				continue
			}
			props, _ := info["properties"].(map[string]any)
			short, _ := props["CFBundleShortVersionString"].(string)
			build, _ := props["CFBundleVersion"].(string)
			if strings.Contains(short, "MARKETING_VERSION") && strings.Contains(build, "CURRENT_PROJECT_VERSION") {
				continue
			}
			return []Finding{ria060.finding(fmt.Sprintf("target %s: info.properties does not map version keys to build settings, so builds ship as 1.0 (1)", n),
				`Add CFBundleShortVersionString: "$(MARKETING_VERSION)" and CFBundleVersion: "$(CURRENT_PROJECT_VERSION)" to info.properties.`, "project.yml", 0)}
		}
		return nil
	}})
}

func lineText(p *project.Project, ev Evidence) string {
	b, ok := p.Source.Content(ev.File)
	if !ok {
		return ""
	}
	lines := strings.Split(string(b), "\n")
	if ev.Line < 1 || ev.Line > len(lines) {
		return ""
	}
	return lines[ev.Line-1]
}
