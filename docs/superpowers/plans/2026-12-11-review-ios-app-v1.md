# review-ios-app v1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship a deterministic Go CLI that scans an iOS project (native, xcodegen, React Native, Expo, Flutter) and reports App Store rejection risks mapped to Review Guidelines.

**Architecture:** `internal/project` builds a read-only `Project` model (targets, merged Info keys, entitlements, privacy manifests, dependencies, source index). Rules in `internal/rules` are pure functions over that model returning `Finding`s. `internal/report` renders text/json/sarif; `cmd/review-ios-app` wires flags, config and exit codes.

**Tech Stack:** Go 1.27, `howett.net/plist`, `gopkg.in/yaml.v3`, `github.com/peterbourgon/ff/v4` (ffcli), stdlib `testing`.

**Spec:** `docs/superpowers/specs/2026-12-11-review-ios-app-design.md`

## Global Constraints

- Module path: `github.com/review-ios-app/review-ios-app` (placeholder until owner picks the GitHub account).
- Only these third-party deps: `howett.net/plist`, `gopkg.in/yaml.v3`, `github.com/peterbourgon/ff/v4`.
- No network access, no telemetry, no LLM calls anywhere in v1.
- Exit codes: `0` nothing at/above `--fail-on`; `1` findings at/above threshold; `2` usage error or no iOS project found.
- Heuristic-confidence rules default to `warning`.
- Skip dirs: `.git`, `Pods`, `node_modules`, `build`, `DerivedData`, `.build`, `vendor`, `.dart_tool`, `Carthage`, `.expo`; skip files > 1 MB.
- Fixtures and docs use fictional apps only (e.g. "Sample Notes"); never the owner's real app names, IDs, emails or people.
- Wording says "risk", never "will pass review".
- Commits use conventional format: `feat(scope): …`, `test(scope): …`, `docs: …`.

## Review Focus

1. **Repo with several `.xcodeproj` files (Pods, example apps, frameworks)** — only application targets are analyzed; `Pods/` is never scanned. Test: Task 2 `TestDiscoverIgnoresPodsProject`.
2. **Generated Info.plist (`GENERATE_INFOPLIST_FILE=YES`) with keys only as `INFOPLIST_KEY_*` build settings, and `INFOPLIST_FILE` using `$(SRCROOT)/…`** — keys are merged and paths expanded. Test: Task 2 `TestInfoKeysMergeBuildSettings`.
3. **Path with no iOS project** — exit 2 with `no iOS project found under <path>`, no panic. Test: Task 6 `TestRunNoProject`.
4. **Expo managed app with no `ios/` folder** — `app.json` `expo.ios.infoPlist` is used; rules run without a pbxproj. Test: Task 2 `TestExpoManagedNoIOSFolder`.
5. **Malformed or unreadable pbxproj / plist** — recorded as a diagnostic (printed on stderr in text mode, `diagnostics` array in JSON), scan continues. Test: Task 2 `TestMalformedPbxprojIsDiagnostic`.

---

## File Structure

```
go.mod
cmd/review-ios-app/main.go              flag parsing, subcommands, exit codes
cmd/review-ios-app/main_test.go         end-to-end via run(args, stdout, stderr) int
internal/rules/types.go                 Severity, Confidence, Meta, Finding, Rule, Registry
internal/rules/privacy.go               RIA001–RIA005, RIA042
internal/rules/auth_payments.go         RIA010, RIA011, RIA020–RIA022
internal/rules/content.go               RIA030, RIA040, RIA041, RIA050, RIA060
internal/rules/*_test.go
internal/source/index.go                walker + Search(regexp) []Match
internal/project/project.go             Project model + Load(root) (*Project, error)
internal/project/pbxproj.go             OpenStep parse → targets/build settings/resources
internal/project/sources.go             Expo app.json, xcodegen project.yml, deps
internal/report/report.go               Text, JSON, SARIF writers
internal/config/config.go               .review-ios-app.yml
testdata/fixtures/{native-clean,native-risky,xcodegen,rn-risky,expo-managed,flutter-risky,malformed,empty}/
README.md  AGENTS.md  LICENSE (MIT)
```

---

### Task 1: Core types, rule registry, source index

**Files:**
- Create: `go.mod`, `internal/rules/types.go`, `internal/source/index.go`
- Test: `internal/rules/types_test.go`, `internal/source/index_test.go`

**Interfaces:**
- Produces:
  - `type Severity int` with `Error`, `Warning`; `func (s Severity) String() string` → `"error"`/`"warning"`; `func ParseSeverity(string) (Severity, error)`
  - `type Confidence string` = `"high"` | `"heuristic"`
  - `type Meta struct{ ID, Title, Guideline string; Severity Severity; Confidence Confidence; Explain string }`
  - `type Finding struct{ RuleID, Title, Guideline, Message, Fix, File string; Line int; Severity Severity }`
  - `source.Index` with `func Build(root string, ignore []string) (*Index, error)`, `func (ix *Index) Files(exts ...string) []string` (relative paths), `func (ix *Index) Search(re *regexp.Regexp, exts ...string) []Match`, `type Match struct{ File string; Line int; Text string }`

- [ ] **Step 1: Failing tests**
  - `TestSeverityParse`: `ParseSeverity("warning") == Warning`, `ParseSeverity("x")` errors.
  - `TestIndexSkipsIgnoredDirsAndLargeFiles`: temp dir with `a.swift` ("let x = 1"), `Pods/b.swift`, `node_modules/c.js`, `big.swift` (>1 MB) → `Files(".swift")` == `["a.swift"]`.
  - `TestIndexSearchReturnsLine`: `a.swift` line 3 contains `AVCaptureDevice` → `Search(regexp.MustCompile("AVCaptureDevice"), ".swift")` == `[{a.swift 3 ...}]`.
  - `TestIndexIgnoreGlob`: ignore `Demo/**` excludes `Demo/x.swift`.
- [ ] **Step 2:** `go test ./...` → FAIL (undefined).
- [ ] **Step 3:** Implement. `go mod init github.com/review-ios-app/review-ios-app`. Index reads indexed extensions only: `.swift .m .mm .h .js .jsx .ts .tsx .dart .strings .xcstrings .plist .json .yml .yaml .entitlements .xcprivacy`; skip `*.min.js`, `main.jsbundle`. Globs via `path.Match` per segment with `**` support (small helper).
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5:** `git commit -m "feat(core): rule types and source index"`

### Task 2: Project model and loaders

**Files:**
- Create: `internal/project/project.go`, `internal/project/pbxproj.go`, `internal/project/sources.go`
- Create fixtures: `testdata/fixtures/native-clean`, `native-risky`, `xcodegen`, `rn-risky`, `expo-managed`, `flutter-risky`, `malformed`, `empty`
- Test: `internal/project/project_test.go`

**Interfaces:**
- Consumes: `source.Build`
- Produces:
  - `type Kind string` = `"native"|"xcodegen"|"react-native"|"expo"|"flutter"`
  - `type Target struct{ Name, ProjectPath, InfoPlistPath, EntitlementsPath string; BuildSettings map[string]string; Resources []string; IsMacOS bool }`
  - `type Project struct{ Root string; Kind Kind; Targets []Target; Info map[string]any; Entitlements map[string]any; PrivacyManifests []string; PrivacyManifest map[string]any; Deps map[string]bool; XcodegenYML map[string]any; Source *source.Index; Diagnostics []string }`
    — `Info`/`Entitlements` are merged across app targets (union; first value wins).
  - `func Load(root string, ignore []string) (*Project, error)` → `ErrNoProject` (exported var) when no pbxproj, no Expo config, no pubspec.
  - `func (p *Project) HasInfoKey(k string) bool`, `func (p *Project) InfoString(k string) string`, `func (p *Project) HasDep(names ...string) bool`

- [ ] **Step 1: Failing tests** (fixtures are minimal hand-written files)
  - `TestLoadNativeMergesInfoPlist`: native-clean has `Sample/Info.plist` with `NSCameraUsageDescription` → `HasInfoKey("NSCameraUsageDescription")`, `Kind == "native"`, one target named `Sample`.
  - `TestInfoKeysMergeBuildSettings`: native-risky target uses `GENERATE_INFOPLIST_FILE = YES; INFOPLIST_KEY_NSMicrophoneUsageDescription = "Record voice notes";` and `INFOPLIST_FILE = "$(SRCROOT)/Risky/Info.plist"` → both the build-setting key and file keys present.
  - `TestDiscoverIgnoresPodsProject`: rn-risky contains `ios/Pods/Pods.xcodeproj` → no target named `Pods-*`; `Kind == "react-native"`.
  - `TestExpoManagedNoIOSFolder`: expo-managed `app.json` with `expo.ios.infoPlist.NSLocationWhenInUseUsageDescription` → key present, `Targets` empty, no error.
  - `TestFlutterDepsFromPubspec`: flutter-risky `pubspec.yaml` lists `google_sign_in` → `HasDep("google_sign_in")`, `Kind == "flutter"`.
  - `TestXcodegenKind`: xcodegen fixture → `Kind == "xcodegen"`, `XcodegenYML` non-nil.
  - `TestMalformedPbxprojIsDiagnostic`: malformed fixture → `Load` returns no error, `len(Diagnostics) == 1`.
  - `TestEmptyIsNoProject`: `errors.Is(err, ErrNoProject)`.
  - `TestPrivacyManifestFound`: native-clean has `Sample/PrivacyInfo.xcprivacy` listed in resources → `PrivacyManifests` non-empty and `PrivacyManifest["NSPrivacyAccessedAPITypes"]` parsed.
- [ ] **Step 2:** `go test ./internal/project/` → FAIL.
- [ ] **Step 3:** Implement. pbxproj: `plist.Unmarshal` into `map[string]any`; walk `objects` for `PBXNativeTarget` with `productType` containing `application`; resolve `buildConfigurationList` → `XCBuildConfiguration` named `Release` (fallback first); resources via `PBXResourcesBuildPhase` → `PBXBuildFile.fileRef` → `PBXFileReference.path`. Expand `$(SRCROOT)`, `$(PROJECT_DIR)` to the dir containing the `.xcodeproj`, `$(TARGET_NAME)` to target name. `IsMacOS` when `SDKROOT == macosx`. Deps from `Podfile.lock` (`PODS:` names), `Package.resolved` (`identity`), `package.json`, `pubspec.yaml` (`dependencies`, `dev_dependencies`).
- [ ] **Step 4:** `go test ./internal/project/` → PASS.
- [ ] **Step 5:** `git commit -m "feat(project): load native, xcodegen, rn, expo, flutter projects"`

### Task 3: Privacy & plist rules (RIA001–RIA005, RIA042)

**Files:**
- Create: `internal/rules/privacy.go`, `internal/rules/privacy_test.go`
- Modify fixtures as needed to trigger/clear each rule.

**Interfaces:**
- Consumes: `project.Project`, `Index.Search`
- Produces: `type Rule struct{ Meta Meta; Check func(p *project.Project) []Finding }` and `func register(r Rule)`, `func All() []Rule` (sorted by ID), `func ByID(id string) (Rule, bool)` in `internal/rules/types.go`; helper `func usage(p *project.Project, sig Signal) (file string, line int, ok bool)` where `type Signal struct{ Code *regexp.Regexp; Deps []string; Entitlements []string }`.

Capability map for RIA001 (key ← signals), the builder completes the regexes:
camera `NSCameraUsageDescription` ← `AVCaptureDevice|UIImagePickerController.*camera`, deps `expo-camera react-native-vision-camera react-native-camera camera image_picker`;
photos `NSPhotoLibraryUsageDescription` ← `PHPhotoLibrary|PHPickerViewController` (PHPicker alone does NOT require it — only flag `PHPhotoLibrary`), deps `expo-media-library react-native-image-picker image_picker photo_manager`;
add-photos `NSPhotoLibraryAddUsageDescription` ← `UIImageWriteToSavedPhotosAlbum|PHAssetCreationRequest`;
microphone `NSMicrophoneUsageDescription` ← `AVAudioRecorder|AVAudioSession.*record|SFSpeechAudioBufferRecognitionRequest`, deps `expo-av expo-audio react-native-audio-recorder-player record`;
location `NSLocationWhenInUseUsageDescription` ← `CLLocationManager`, deps `expo-location react-native-geolocation-service @react-native-community/geolocation geolocator location`;
contacts `NSContactsUsageDescription` ← `CNContactStore`, deps `expo-contacts react-native-contacts contacts_service flutter_contacts`;
calendars `NSCalendarsUsageDescription` ← `EKEventStore`, deps `expo-calendar device_calendar`;
motion `NSMotionUsageDescription` ← `CMMotionActivityManager|CMPedometer`, deps `expo-sensors`;
speech `NSSpeechRecognitionUsageDescription` ← `SFSpeechRecognizer`, deps `speech_to_text @react-native-voice/voice`;
bluetooth `NSBluetoothAlwaysUsageDescription` ← `CBCentralManager|CBPeripheralManager`, deps `react-native-ble-plx flutter_blue_plus`;
face id `NSFaceIDUsageDescription` ← `LAContext`, deps `expo-local-authentication react-native-biometrics local_auth`;
tracking `NSUserTrackingUsageDescription` ← `ATTrackingManager`, deps `expo-tracking-transparency react-native-tracking-transparency app_tracking_transparency`;
health `NSHealthShareUsageDescription` ← `HKHealthStore`, entitlement `com.apple.developer.healthkit`, deps `react-native-health health`.

- [ ] **Step 1: Failing tests**
  - `TestRIA001FlagsCameraWithoutKey`: native-risky uses `AVCaptureDevice` and lacks the key → 1 finding, `RuleID=="RIA001"`, `File` is the Swift file, `Line>0`, `Message` contains `NSCameraUsageDescription`.
  - `TestRIA001PassesWhenKeyPresent`: native-clean → no RIA001.
  - `TestRIA001DependencySignalRN`: rn-risky `package.json` has `react-native-vision-camera`, no key → finding with `File=="package.json"`.
  - `TestRIA001HealthEntitlement`: entitlement `com.apple.developer.healthkit` without `NSHealthShareUsageDescription` → finding.
  - `TestRIA002Vague`: key value `"Need access"` → RIA002 warning; `"Take photos of receipts to attach them to expenses"` → none.
  - `TestRIA003`: missing `ITSAppUsesNonExemptEncryption` → warning; present `false` → none.
  - `TestRIA004`: `UserDefaults` used, no manifest → error; manifest present → none.
  - `TestRIA005`: manifest without `NSPrivacyAccessedAPICategoryUserDefaults` while `UserDefaults`/`AsyncStorage`/`shared_preferences` used → warning.
  - `TestRIA042`: `NSAllowsArbitraryLoads=true` → warning.
- [ ] **Step 2:** `go test ./internal/rules/` → FAIL.
- [ ] **Step 3:** Implement each rule as a `Rule` var appended in `init()`; `Explain` text per spec (why, fix, anonymized case). RIA002 thresholds: `len([]rune(v)) < 25`, or matches `(?i)^(need|needs|required|access|for app functionality|this app (needs|requires) access)\b`, or contains `$(`.
- [ ] **Step 4:** `go test ./internal/rules/` → PASS.
- [ ] **Step 5:** `git commit -m "feat(rules): privacy and Info.plist rules"`

### Task 4: Auth & payments rules (RIA010, RIA011, RIA020–RIA022)

**Files:** Create `internal/rules/auth_payments.go`, `internal/rules/auth_payments_test.go`

Signals (builder completes):
- third-party login: code `GIDSignIn|LoginManager\(\)|FBSDKLoginKit|GoogleSignin|signInWithGoogle|GoogleAuthProvider|FacebookAuthProvider`, deps `GoogleSignIn FBSDKLoginKit @react-native-google-signin/google-signin react-native-fbsdk-next google_sign_in flutter_facebook_auth`.
- SIWA: code `ASAuthorizationAppleIDProvider|SignInWithAppleButton|AppleAuthentication|appleAuth|SignInWithApple`, deps `expo-apple-authentication @invertase/react-native-apple-authentication sign_in_with_apple`, entitlement `com.apple.developer.applesignin`.
- sign-up: `createUser|signUp\(|createUserWithEmail|auth\.signUp|registerUser`; deletion: `deleteUser|deleteAccount|delete_account|auth\.admin\.deleteUser|(?i)delete (my )?account|刪除帳號|删除账号`.
- unlock codes: `(?i)(promo|redeem|redemption|activation|coupon) code|license key|優惠碼|兌換碼|序號`; StoreKit redemption: `presentOfferCodeRedeemSheet|presentCodeRedemptionSheet|offerCodeRedemption|presentCodeRedemptionSheet`.
- subscriptions/IAP: `Product\.products|SKProductsRequest|Purchases\.(shared|configure)|react-native-purchases|react-native-iap|purchases_flutter|in_app_purchase|expo-in-app-purchases`; legal links: `(?i)terms of (use|service)|eula|apple\.com/legal/internet-services/itunes/dev/stdeula|使用條款|服務條款`; privacy link `(?i)privacy policy|隱私權政策|隐私政策`; restore: `AppStore\.sync|restoreCompletedTransactions|restorePurchases|restoreTransactions|getAvailablePurchases`.

- [ ] **Step 1: Failing tests**: `TestRIA010FlagsGoogleWithoutApple` (flutter-risky) / `TestRIA010PassesWithApple`; `TestRIA011SignUpWithoutDelete` / passes with `deleteAccount`; `TestRIA020PromoCode` / passes with `presentOfferCodeRedeemSheet`; `TestRIA021MissingTerms`; `TestRIA022NoRestore` (error) / passes with `AppStore.sync`.
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** PASS.
- [ ] **Step 5:** `git commit -m "feat(rules): sign-in, account deletion and purchase rules"`

### Task 5: Content, entitlement, xcodegen rules (RIA030, RIA040, RIA041, RIA050, RIA060)

**Files:** Create `internal/rules/content.go`, `internal/rules/content_test.go`

- RIA030: file matches a permission-request call (`requestAccess|requestAuthorization|requestWhenInUseAuthorization|request\(.*permission|Permissions\.request|requestPermission`) AND button text `(?i)"(not now|maybe later|later|skip)"|稍後|以後再說|暫不` → warning at the button line.
- RIA040: in `.strings`/`.xcstrings` and UI literals (`Text\("…"\)`, JSX text, Dart `Text\('…'\)`): `(?i)lorem ipsum|coming soon|敬請期待|即將推出|test account|\bTODO\b` → warning.
- RIA041: `https?://(localhost|127\.0\.0\.1|10\.0\.2\.2)|ngrok` in non-test source files (exclude paths containing `test`, `Tests`, `__tests__`, `spec`) → warning.
- RIA050: entitlement → usage pairs: `com.apple.developer.healthkit`→`HKHealthStore|react-native-health|health`; `aps-environment`→`registerForRemoteNotifications|UNUserNotificationCenter|expo-notifications|messaging\(\)|firebase_messaging|@react-native-firebase/messaging`; `com.apple.developer.homekit`→`HMHomeManager`; `com.apple.security.files.downloads.read-write`→`downloadsDirectory|\.downloadsDirectory|Downloads`; `com.apple.security.device.camera`→camera signals; `com.apple.security.device.audio-input`→microphone signals.
- RIA060: kind xcodegen and some target in `XcodegenYML` has `info.path` but `info.properties` lacks `CFBundleShortVersionString` containing `MARKETING_VERSION` or `CFBundleVersion` containing `CURRENT_PROJECT_VERSION`.

- [ ] **Step 1: Failing tests**: one flag + one pass test per rule (`TestRIA030…`, `TestRIA040…`, `TestRIA041IgnoresTests`, `TestRIA050UnusedHealthKit`, `TestRIA060MissingVersionVars`).
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** PASS.
- [ ] **Step 5:** `git commit -m "feat(rules): content, entitlement and xcodegen rules"`

### Task 6: Reports, config, CLI and exit codes

**Files:**
- Create: `internal/report/report.go`, `internal/report/report_test.go`, `internal/config/config.go`, `internal/config/config_test.go`, `cmd/review-ios-app/main.go`, `cmd/review-ios-app/main_test.go`

**Interfaces:**
- Consumes: `rules.All`, `project.Load`, `project.ErrNoProject`
- Produces:
  - `report.Text(w io.Writer, res Result, color bool)`, `report.JSON(w, res) error`, `report.SARIF(w, res) error`; `type Result struct{ Root, Kind string; Findings []rules.Finding; Diagnostics []string; Version string }`
  - `config.Load(path string) (Config, error)`; `type Config struct{ Skip []string \`yaml:"skip"\`; IgnorePaths []string \`yaml:"ignore_paths"\` }` — missing file → zero Config, no error.
  - `func run(args []string, stdout, stderr io.Writer) int` in `main.go`.

- [ ] **Step 1: Failing tests**
  - `TestTextReport`: contains `error  RIA001` style line with `file:line`, Guideline, and `Fix:`; ends with summary `2 errors, 1 warning`.
  - `TestJSONReport`: decodes to struct with `findings[0].rule_id`, `severity`, `guideline`, `diagnostics`.
  - `TestSARIFReport`: `version == "2.1.0"`, `runs[0].tool.driver.name == "review-ios-app"`, each rule in `driver.rules`, result `level` `error`/`warning`, `locations[0].physicalLocation.artifactLocation.uri`.
  - `TestConfigSkip`: `.review-ios-app.yml` with `skip: [RIA003]` → RIA003 absent from run output.
  - `TestRunExitCodes`: native-risky → 1; native-clean → 0; native-risky with `--fail-on never` → 0; unknown flag → 2.
  - `TestRunNoProject`: empty fixture → 2 and stderr contains `no iOS project found under`.
  - `TestRulesAndExplain`: `run(["rules"])` lists 16 IDs; `run(["explain","RIA010"])` prints `4.8`; unknown rule → 2.
- [ ] **Step 2:** FAIL. **Step 3:** implement with ffcli root command + `rules`, `explain`, `version` subcommands; `--only`/`--skip` comma lists; color only when stdout is a TTY and `--no-color` absent and `NO_COLOR` unset; findings sorted by severity, then file, then line.
- [ ] **Step 4:** `go test ./...` → PASS; `go vet ./...` clean.
- [ ] **Step 5:** `git commit -m "feat(cli): text/json/sarif output, config and exit codes"`

### Task 7: README, AGENTS.md, license, real-world smoke run

**Files:** Create `README.md`, `AGENTS.md`, `LICENSE`, `.gitignore`; Create (local only, git-ignored) `bench/LOCAL_RESULTS.md`

- [ ] **Step 1:** README in asc order (spec "Distribution & growth"): badges (for-the-badge: release, stars, Go version, MIT), one-line hook "Catch App Store rejections before Apple does.", second line "asc validate checks your metadata. review-ios-app checks your code.", TOC, Quick Start (`go install …@latest`; Homebrew "coming soon"), example output block, Rules table generated from `review-ios-app rules`, CI section (SARIF upload snippet), Config, Privacy ("No network. No telemetry."), Roadmap (`--asc`, skill, GitHub Action, Wall of Apps).
- [ ] **Step 2:** AGENTS.md: build/test commands, rule-authoring checklist (Meta + Explain + flag test + pass test + fixture), privacy rule (fictional data only).
- [ ] **Step 3:** Build and run against the owner's local apps (read-only): `go build -o /tmp/ria ./cmd/review-ios-app` then run on each app folder; record counts and obvious false positives in `bench/LOCAL_RESULTS.md` (git-ignored). Fix false positives that are clearly rule bugs, with a regression test each.
- [ ] **Step 4:** `go test ./... && go vet ./...` → PASS.
- [ ] **Step 5:** `git commit -m "docs: README, AGENTS.md and license"`
