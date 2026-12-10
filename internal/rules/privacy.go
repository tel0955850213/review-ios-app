package rules

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/review-ios-app/review-ios-app/internal/project"
)

type capability struct {
	name string
	keys []string // any of these satisfies the requirement; keys[0] is suggested
	sig  Signal
}

var capabilities = []capability{
	{"camera", []string{"NSCameraUsageDescription"}, Signal{
		Code: re(`AVCaptureDevice|AVCaptureSession|sourceType\s*=\s*\.camera|DataScannerViewController|launchCameraAsync|ImagePicker\.launchCamera|ImageSource\.camera`),
		Deps: []string{"expo-camera", "react-native-vision-camera", "react-native-camera", "camera", "mobile_scanner", "expo-barcode-scanner"}}},
	{"photo library", []string{"NSPhotoLibraryUsageDescription"}, Signal{
		Code: re(`PHPhotoLibrary|PHAsset\.fetchAssets|launchImageLibraryAsync|ImageSource\.gallery|MediaLibrary\.getAssetsAsync`),
		Deps: []string{"expo-media-library", "expo-image-picker", "@react-native-camera-roll/camera-roll", "photo_manager", "image_picker"}}},
	{"saving to photos", []string{"NSPhotoLibraryAddUsageDescription", "NSPhotoLibraryUsageDescription"}, Signal{
		Code: re(`UIImageWriteToSavedPhotosAlbum|PHAssetCreationRequest|PHAssetChangeRequest|saveToLibraryAsync|ImageGallerySaver`)}},
	{"microphone", []string{"NSMicrophoneUsageDescription"}, Signal{
		Code: re(`AVAudioRecorder|\.playAndRecord|SFSpeechAudioBufferRecognitionRequest|\.inputNode\b|Audio\.Recording|useAudioRecorder`),
		Deps: []string{"react-native-audio-recorder-player", "@react-native-voice/voice", "record", "flutter_sound"}}},
	{"location", []string{"NSLocationWhenInUseUsageDescription", "NSLocationAlwaysAndWhenInUseUsageDescription"}, Signal{
		Code: re(`CLLocationManager|requestForegroundPermissionsAsync|Geolocation\.getCurrentPosition|Geolocator\.`),
		Deps: []string{"expo-location", "react-native-geolocation-service", "@react-native-community/geolocation", "geolocator", "location"}}},
	{"contacts", []string{"NSContactsUsageDescription"}, Signal{
		Code: re(`CNContactStore`),
		Deps: []string{"expo-contacts", "react-native-contacts", "contacts_service", "flutter_contacts"}}},
	{"calendars", []string{"NSCalendarsUsageDescription", "NSCalendarsFullAccessUsageDescription", "NSCalendarsWriteOnlyAccessUsageDescription", "NSRemindersUsageDescription", "NSRemindersFullAccessUsageDescription"}, Signal{
		Code: re(`EKEventStore`),
		Deps: []string{"expo-calendar", "react-native-calendar-events", "device_calendar"}}},
	{"motion", []string{"NSMotionUsageDescription"}, Signal{
		Code: re(`CMMotionActivityManager|CMPedometer|CMAltimeter|Pedometer\.`)}},
	{"speech recognition", []string{"NSSpeechRecognitionUsageDescription"}, Signal{
		Code: re(`SFSpeechRecognizer`),
		Deps: []string{"@react-native-voice/voice", "speech_to_text", "expo-speech-recognition"}}},
	{"Bluetooth", []string{"NSBluetoothAlwaysUsageDescription"}, Signal{
		Code: re(`CBCentralManager|CBPeripheralManager`),
		Deps: []string{"react-native-ble-plx", "react-native-ble-manager", "flutter_blue_plus", "flutter_reactive_ble"}}},
	{"Face ID", []string{"NSFaceIDUsageDescription"}, Signal{
		Code: re(`LAContext|LocalAuthentication\.authenticateAsync`),
		Deps: []string{"expo-local-authentication", "react-native-biometrics", "local_auth"}}},
	{"tracking (ATT)", []string{"NSUserTrackingUsageDescription"}, Signal{
		Code: re(`ATTrackingManager|requestTrackingPermissionsAsync|requestTrackingAuthorization`),
		Deps: []string{"expo-tracking-transparency", "react-native-tracking-transparency", "app_tracking_transparency"}}},
	{"HealthKit", []string{"NSHealthShareUsageDescription", "NSHealthUpdateUsageDescription"}, Signal{
		Code:         re(`HKHealthStore`),
		Deps:         []string{"react-native-health", "@kingstinct/react-native-healthkit", "health"},
		Entitlements: []string{"com.apple.developer.healthkit"}}},
	{"NFC", []string{"NFCReaderUsageDescription"}, Signal{
		Code: re(`NFCNDEFReaderSession|NFCTagReaderSession`),
		Deps: []string{"react-native-nfc-manager", "nfc_manager"}}},
}

// expoPluginConfigured reports whether an Expo config plugin sets a permission string for dep.
func expoPluginConfigured(p *project.Project, dep string) bool {
	for k, v := range p.ExpoPlugins[dep] {
		if s, ok := v.(string); ok && strings.Contains(k, "Permission") && s != "" {
			return true
		}
	}
	return false
}

var ria001 = Meta{
	ID: "RIA001", Title: "Missing usage description", Guideline: "5.1.1 / ITMS-90683",
	Severity: Error, Confidence: High,
	Explain: `The app uses a protected capability (camera, photos, location, HealthKit…) but its
Info.plist has no matching NS…UsageDescription. App Store Connect rejects the upload
with ITMS-90683, or the app crashes the moment it asks for permission.

Fix: add the key with a sentence that says what the app does with the data, e.g.
NSCameraUsageDescription = "Scan receipts to attach them to your expenses."
Expo: set it in app.json (ios.infoPlist) or the package's config plugin options;
otherwise prebuild injects a generic default that reviewers often reject.

Real case: an app with HealthKit enabled but no NSHealthShareUsageDescription was
rejected at processing time with ITMS-90683.`,
}

var ria002 = Meta{
	ID: "RIA002", Title: "Vague usage description", Guideline: "5.1.1(ii)",
	Severity: Warning, Confidence: Heuristic,
	Explain: `Reviewers reject permission texts that do not say why the app needs the data
("Need access", "This app requires your camera", unexpanded $(PRODUCT_NAME) defaults).

Fix: name the feature and the benefit: "Pick screenshots to extract the places you
saved from social posts."

Real case: a photo-library text that only said the app needed access was rejected
under 5.1.1(ii); a concrete example of the feature fixed it.`,
}

var ria003 = Meta{
	ID: "RIA003", Title: "Export compliance not declared", Guideline: "Export compliance (submission blocker)",
	Severity: Warning, Confidence: High,
	Explain: `Without ITSAppUsesNonExemptEncryption, every build waits in App Store Connect for a
manual "Missing Compliance" answer before TestFlight or review can use it.

Fix: if the app only uses HTTPS / Apple crypto, add ITSAppUsesNonExemptEncryption = NO
(Expo: ios.config.usesNonExemptEncryption = false).`,
}

var ria004 = Meta{
	ID: "RIA004", Title: "Privacy manifest missing", Guideline: "ITMS-91053",
	Severity: Error, Confidence: High,
	Explain: `Apps that call "required reason" APIs (UserDefaults, file timestamps, system boot
time, disk space, active keyboards) must ship a PrivacyInfo.xcprivacy at the root of
the app bundle. Missing or unbundled manifests get ITMS-91053 or an invalid binary.

Fix: add PrivacyInfo.xcprivacy to the app target (Copy Bundle Resources) and declare
NSPrivacyAccessedAPITypes with approved reasons (UserDefaults: CA92.1).

Real case: a build was marked INVALID_BINARY; the .app had no PrivacyInfo.xcprivacy
at its root because the file was never added to the target.`,
}

var ria005 = Meta{
	ID: "RIA005", Title: "Privacy manifest missing API reasons", Guideline: "ITMS-91053",
	Severity: Warning, Confidence: High,
	Explain: `The privacy manifest exists but does not declare a required-reason API category the
code uses. Apple emails ITMS-91053 and can reject the binary.

Fix: add an NSPrivacyAccessedAPITypes entry for the category with a valid reason code.`,
}

var ria042 = Meta{
	ID: "RIA042", Title: "ATS disabled globally", Guideline: "App Transport Security justification",
	Severity: Warning, Confidence: High,
	Explain: `NSAllowsArbitraryLoads = YES turns off HTTPS enforcement for every domain. Review asks
for a justification and may reject it.

Fix: remove it and use NSExceptionDomains for the specific hosts that need HTTP.`,
}

type apiCategory struct {
	cat string
	sig Signal
}

var requiredReasonAPIs = []apiCategory{
	{"NSPrivacyAccessedAPICategoryUserDefaults", Signal{
		Code: re(`UserDefaults|NSUserDefaults|@AppStorage|AsyncStorage|SharedPreferences|MMKV`),
		Deps: []string{"@react-native-async-storage/async-storage", "react-native-mmkv", "shared_preferences"}}},
	{"NSPrivacyAccessedAPICategoryFileTimestamp", Signal{
		Code: re(`\.creationDate\b|\.modificationDate\b|contentModificationDateKey|creationDateKey|NSFileCreationDate|NSFileModificationDate`)}},
	{"NSPrivacyAccessedAPICategorySystemBootTime", Signal{Code: re(`systemUptime|mach_absolute_time`)}},
	{"NSPrivacyAccessedAPICategoryDiskSpace", Signal{Code: re(`volumeAvailableCapacity|NSFileSystemFreeSize|NSFileSystemSize|statfs\(`)}},
	{"NSPrivacyAccessedAPICategoryActiveKeyboards", Signal{Code: re(`activeInputModes`)}},
}

var vagueRe = regexp.MustCompile(`(?i)^\s*((this app|the app|app|we)\s+)?(needs?|requires?|wants?|would like)\s+(to\s+)?(your\s+)?(access|permission|use)(\s+(to\s+)?(your|the)?\s*[\w ]{0,20})?\.?\s*$|for app functionality|^\s*(allow|enable)\s+(access|permission)`)

func init() {
	register(Rule{Meta: ria001, Check: func(p *project.Project) []Finding {
		var out []Finding
		for _, c := range capabilities {
			if hasAnyKey(p, c.keys) {
				continue
			}
			ev, ok := usage(p, c.sig)
			if !ok {
				continue
			}
			if p.Kind == project.Expo && ev.FromDep {
				if expoPluginConfigured(p, ev.What) {
					continue
				}
				f := ria001.finding(
					fmt.Sprintf("%s uses the %s but no %s is set; Expo prebuild injects a generic default that reviewers often reject", ev.What, c.name, c.keys[0]),
					fmt.Sprintf("Set ios.infoPlist.%s in app.json (or the %s config plugin's permission option) to a sentence explaining the feature.", c.keys[0], ev.What),
					ev.File, ev.Line)
				f.Severity = Warning
				out = append(out, f)
				continue
			}
			out = append(out, ria001.finding(
				fmt.Sprintf("uses the %s (%s) but Info.plist has no %s", c.name, ev.What, c.keys[0]),
				fmt.Sprintf("Add %s with a sentence that explains what the app does with the %s.", c.keys[0], c.name),
				ev.File, ev.Line))
		}
		return out
	}})

	register(Rule{Meta: ria002, Check: func(p *project.Project) []Finding {
		var out []Finding
		for _, k := range sortedKeys(p.Info) {
			if !strings.HasSuffix(k, "UsageDescription") {
				continue
			}
			v, ok := p.Info[k].(string)
			if !ok || !isVague(v) {
				continue
			}
			out = append(out, ria002.finding(
				fmt.Sprintf("%s is too generic: %q", k, v),
				"Describe the feature and benefit, e.g. \"Scan receipts to attach them to your expenses.\"",
				infoFile(p), 0))
		}
		return out
	}})

	register(Rule{Meta: ria003, Check: func(p *project.Project) []Finding {
		if p.HasInfoKey("ITSAppUsesNonExemptEncryption") {
			return nil
		}
		return []Finding{ria003.finding("ITSAppUsesNonExemptEncryption is not set, so every build waits for a manual compliance answer",
			"Add ITSAppUsesNonExemptEncryption = NO if the app only uses HTTPS/Apple crypto.", infoFile(p), 0)}
	}})

	register(Rule{Meta: ria004, Check: func(p *project.Project) []Finding {
		if len(p.PrivacyManifests) > 0 {
			return nil
		}
		if len(p.UnbundledPrivacyManifests) > 0 {
			return []Finding{ria004.finding("PrivacyInfo.xcprivacy exists but is not copied into the app (not in any target's Copy Bundle Resources)",
				"Add the file to the app target's membership so it lands at the root of the .app.", p.UnbundledPrivacyManifests[0], 0)}
		}
		for _, a := range requiredReasonAPIs {
			if ev, ok := usage(p, a.sig); ok {
				return []Finding{ria004.finding(
					fmt.Sprintf("uses %s (required-reason API, %s) but the app has no PrivacyInfo.xcprivacy", ev.What, strings.TrimPrefix(a.cat, "NSPrivacyAccessedAPICategory")),
					"Add PrivacyInfo.xcprivacy to the app target and declare NSPrivacyAccessedAPITypes with approved reasons.", ev.File, ev.Line)}
			}
		}
		f := ria004.finding("no PrivacyInfo.xcprivacy found; most apps and their SDKs need one",
			"Add PrivacyInfo.xcprivacy to the app target (Expo: ios.privacyManifests in app.json).", infoFile(p), 0)
		f.Severity = Warning
		return []Finding{f}
	}})

	register(Rule{Meta: ria005, Check: func(p *project.Project) []Finding {
		if len(p.PrivacyManifests) == 0 {
			return nil
		}
		var out []Finding
		for _, a := range requiredReasonAPIs {
			if p.PrivacyAPICategories[a.cat] {
				continue
			}
			if ev, ok := usage(p, a.sig); ok {
				out = append(out, ria005.finding(
					fmt.Sprintf("code uses %s (%s:%d) but the manifest does not declare %s", ev.What, ev.File, ev.Line, a.cat),
					"Add an NSPrivacyAccessedAPITypes entry for "+a.cat+" with a valid reason code.", p.PrivacyManifests[0], 0))
			}
		}
		return out
	}})

	register(Rule{Meta: ria042, Check: func(p *project.Project) []Finding {
		ats, _ := p.Info["NSAppTransportSecurity"].(map[string]any)
		if !truthy(ats["NSAllowsArbitraryLoads"]) {
			return nil
		}
		return []Finding{ria042.finding("NSAllowsArbitraryLoads is YES, disabling HTTPS enforcement for all domains",
			"Remove it; add NSExceptionDomains only for hosts that truly need HTTP.", infoFile(p), 0)}
	}})
}

func hasAnyKey(p *project.Project, keys []string) bool {
	for _, k := range keys {
		if p.HasInfoKey(k) {
			return true
		}
	}
	return false
}

func isVague(v string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(v)) < 12 || strings.Contains(v, "$(") || vagueRe.MatchString(v)
}
