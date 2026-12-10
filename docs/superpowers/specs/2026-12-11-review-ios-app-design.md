# review-ios-app — Design

Date: 2026-12-11 · Status: approved scope (owner said "可以開始做了" after the v1 scope proposal)

## Intent

Catch App Store rejections **before** Apple does. `review-ios-app` is a deterministic,
offline CLI that scans an iOS project (native, React Native/Expo, Flutter) and reports
rejection risks, each mapped to an App Store Review Guideline (or ITMS error) with a
concrete fix.

Why it exists:
- The owner has shipped ~10 apps and collected 17 real rejections + 39 shipping pitfalls
  (`../../docs/github_3k_research/ios-ship-pitfalls-inventory.md` in the parent workspace).
  That real-case knowledge is the moat.
- Existing tools: `asc validate` checks **store metadata** only; rejection "skills" are
  LLM prompts (top one ~1.4k★), non-deterministic and unusable in plain CI.
  Positioning line: **"asc validate checks your metadata. review-ios-app checks your code."**
- Goal: 3k GitHub stars. Companion tool `ship-ios-app` (asc wrapper + Xcode Cloud
  guardrails) comes later and will call `review-ios-app` as its preflight step.

## Users

1. Indie / small-team iOS developers about to submit (native SwiftUI/UIKit).
2. React Native / Expo and Flutter developers (they get rejected for the same reasons
   but have fewer Apple-specific tools).
3. Coding-agent users (Claude Code, Codex) — an agent skill wraps the CLI.

## Goals (v1)

- `review-ios-app [path]` scans a project directory and prints findings.
- ~16 rules covering the most common real rejections (see Rule set).
- Every finding: rule ID, severity, Guideline reference, file:line when known, why, fix.
- Output formats: `text` (default, colored on TTY), `json`, `sarif` (GitHub code scanning).
- CI-friendly exit codes; runs on macOS **and Linux** (no Xcode required).
- Project types: native Xcode project, xcodegen (`project.yml`), React Native, Expo
  (with or without a generated `ios/` folder), Flutter.
- Per-repo config file to skip rules / ignore paths.
- `--list-rules`, `--explain <RULE>`.

## Non-goals (v1)

- Store-side checks via App Store Connect API (`--asc`, planned v1.1: support URL,
  screenshot sizes, age-rating null fields, IAP promo image == icon, subscription Terms link).
- Scanning built `.ipa` / `.app` binaries (later).
- Xcode Cloud pipeline checks (belong to `ship-ios-app`).
- Auto-fix. Android.

## Anti-goals (failure even if it "works")

- **Requiring an LLM or network** for core checks. Must stay deterministic and offline.
- **Telemetry by default.** None in v1.
- **Noisy false positives.** A linter people mute is dead. Heuristic rules default to
  `warning`, carry `confidence: heuristic`, and are easy to disable.
- **Promising approval.** Wording is always "risk", never "guaranteed to pass".
- **Leaking the owner's private data.** No real app names/IDs/emails/people in code,
  fixtures, docs, or commits. Real cases are rewritten generically.

## Constraints

- Go (owner decision; asc is Go, agent-assisted). Single static binary, cross-compiles.
- No Swift toolchain / SwiftSyntax. Detection = parsing plists/pbxproj + regex over source.
- Dependencies kept small and permissively licensed:
  `howett.net/plist` (XML, binary, **OpenStep** plists → pbxproj), `gopkg.in/yaml.v3`
  (config, `pubspec.yaml`, `project.yml`), `github.com/peterbourgon/ff/v4` (CLI, same as asc).

## Approaches considered

| Decision | Options | Picked | Why |
|---|---|---|---|
| Language | Go / Swift / TypeScript | **Go** | owner preference; matches asc (code reuse, upstream goodwill); no Xcode dependency (owner's Mac runs beta toolchains); Linux CI |
| Detection | deterministic parsing + regex / LLM judgment / full Swift AST | **deterministic** | CI-usable, reproducible, offline; AST needs Swift toolchain |
| Scope | local only / local + ASC API | **local first**, `--asc` in v1.1 | zero setup = more adoption; store checks need API keys |
| Packaging | standalone repo / inside ship-ios-app | **standalone** | owner decision; clear single purpose; cross-promotes |

## CLI

```
review-ios-app [flags] [path]          # path defaults to "."
  --format text|json|sarif             # default text
  --fail-on error|warning|never        # exit 1 threshold, default error
  --only RULE[,RULE]                   # run only these rules
  --skip RULE[,RULE]                   # skip rules (also via config)
  --config FILE                        # default: <path>/.review-ios-app.yml if present
  --no-color
review-ios-app rules                   # list rules (ID, severity, guideline, title)
review-ios-app explain RULE            # long explanation + fix + example
review-ios-app version
```

Exit codes: `0` no findings at/above `--fail-on`; `1` findings at/above threshold;
`2` usage error or project not found.

Config `.review-ios-app.yml`:
```yaml
skip: [RIA040]
ignore_paths: ["Demo/**", "**/*Tests/**"]
```

## Project model (what the scanner builds)

1. **Discovery**: walk `path` (skip `.git`, `Pods`, `node_modules`, `build`, `DerivedData`,
   `.build`, `vendor`, `.dart_tool`, `Carthage`). Find `*.xcodeproj/project.pbxproj`,
   preferring `ios/` for RN/Flutter. Detect type: Flutter (`pubspec.yaml`), Expo
   (`app.json`/`app.config.*` with `expo`), React Native (`package.json` has
   `react-native`), xcodegen (`project.yml`), else native.
2. **Targets**: parse pbxproj (OpenStep) → application targets (productType
   `com.apple.product-type.application`), Release build settings.
3. **Info keys** (merged view per app target): the `INFOPLIST_FILE` plist **plus**
   `INFOPLIST_KEY_*` build settings (Xcode's generated Info.plist), plus Expo
   `expo.ios.infoPlist` from `app.json`, plus xcodegen `info.properties`.
4. **Entitlements**: `CODE_SIGN_ENTITLEMENTS` plist (+ Expo `ios.entitlements`).
5. **Resources**: whether a `PrivacyInfo.xcprivacy` exists and is in a target's
   resources build phase (or, for RN/Flutter/Expo, exists anywhere under `ios/`).
6. **Dependencies**: names from `Podfile.lock`, `Package.resolved`, `package.json`
   (deps + devDeps), `pubspec.yaml`.
7. **Source index**: Swift/ObjC/JS/TS/JSX/TSX/Dart + `.strings`/`.xcstrings` files,
   size-capped (skip > 1 MB), searchable by regex with file:line results.

If something cannot be parsed, the scanner records a diagnostic and keeps going.

## Rule set v1

Severity: E = error, W = warning. Confidence: H = high, h = heuristic.

| ID | Title | Guideline | Sev | Conf | Detection (summary) |
|---|---|---|---|---|---|
| RIA001 | Missing usage description | 5.1.1 / ITMS-90683 | E | H | capability used (source API, dependency, or entitlement) but required `NS…UsageDescription` absent. Map: camera, photos (read/add), microphone, location (when-in-use/always), contacts, calendars, reminders, motion, speech, bluetooth, NFC, health (share/update), face ID, tracking (ATT), local network |
| RIA002 | Vague usage description | 5.1.1(ii) | W | h | description shorter than 25 chars, generic phrases ("need access", "app functionality", "required"), or unexpanded placeholder |
| RIA003 | Export compliance not declared | (submission blocker) | W | H | `ITSAppUsesNonExemptEncryption` absent |
| RIA004 | Privacy manifest missing | ITMS-91053 | E | H | no `PrivacyInfo.xcprivacy` while required-reason APIs are used (UserDefaults, file timestamps, system boot time, disk space, active keyboards) — or for any app target (W) |
| RIA005 | Privacy manifest missing API reasons | ITMS-91053 | W | H | manifest present but `NSPrivacyAccessedAPITypes` lacks a category the code uses |
| RIA010 | Sign in with Apple required | 4.8 | E | H | third-party login (Google, Facebook, etc.; native, RN, Expo, Flutter packages) without Sign in with Apple (API, package, or `com.apple.developer.applesignin` entitlement) |
| RIA011 | Account deletion missing | 5.1.1(v) | W | h | account creation detected (sign-up APIs) but no deletion path (delete-user APIs / "delete account" strings in en, zh) |
| RIA020 | Unlock codes outside IAP | 3.1.1 | W | h | promo/redeem/activation code or license-key UI strings without StoreKit offer-code redemption API |
| RIA021 | Paywall missing Terms/EULA or Privacy link | 3.1.2 | W | h | subscriptions detected (StoreKit, RevenueCat, react-native-iap, purchases_flutter…) but no Terms/EULA or privacy-policy link in source |
| RIA022 | No restore purchases | 3.1.1 | E | h | IAP detected but no restore call (`AppStore.sync`, `restoreCompletedTransactions`, `restorePurchases`…) |
| RIA030 | Dismissible pre-permission prompt | 5.1.1(iv) | W | h | permission request call in a file that also contains "Not now"/"Maybe later"/"Later"/"稍後"/"以後再說" button text |
| RIA040 | Placeholder or test content | 2.1 / 2.2 | W | h | "Lorem ipsum", "TODO", "Coming soon", "敬請期待", "test account" in localization files or UI string literals |
| RIA041 | Development endpoint in app | 2.1 | W | h | `localhost`, `127.0.0.1`, `10.0.2.2`, `*.ngrok*` URLs in app source (not tests) |
| RIA042 | ATS disabled globally | ATS justification required | W | H | `NSAppTransportSecurity.NSAllowsArbitraryLoads = true` |
| RIA050 | Entitlement without matching usage | 2.4.5(i) / 2.5.1 | W | h | e.g. HealthKit, HomeKit, push (`aps-environment`), sandbox file-access/camera/mic entitlements with no corresponding API usage |
| RIA060 | xcodegen overwrites version | ships 1.0 (1) | W | H | `project.yml` present and `info.properties` lacks `CFBundleShortVersionString: $(MARKETING_VERSION)` / `CFBundleVersion: $(CURRENT_PROJECT_VERSION)` while an Info.plist path is generated |

Each rule ships with `explain` text: why Apple rejects, how to fix, and an anonymized
real case ("An app with Google login and no Sign in with Apple was rejected under 4.8…").

## Architecture

```
cmd/review-ios-app/main.go       CLI wiring (ff/v4)
internal/project/                discovery, project type, pbxproj + plist parsing,
                                 info-key merge, entitlements, dependencies
internal/source/                 file walker + ignore rules + regex search index
internal/rules/                  Rule interface, registry, one file per rule group
internal/report/                 text, json, sarif writers
internal/config/                 .review-ios-app.yml
testdata/fixtures/<name>/        tiny fictional projects (native, xcodegen, rn, expo, flutter)
```

```go
type Rule interface {
    Meta() Meta                    // ID, Title, Guideline, Severity, Confidence, Explain
    Check(p *project.Project) []Finding
}
type Finding struct {
    RuleID, Message, Fix string
    Severity Severity
    File string; Line int          // optional
}
```

Testing: each rule has fixture-based tests (a failing fixture and a passing fixture);
report writers have golden-file tests; an end-to-end test runs the binary on fixtures.

## Distribution & growth (copying asc's playbook — see `asc-playbook.md`)

- Releases via goreleaser → GitHub Releases + Homebrew tap; `go install`; `install.sh`.
- README in asc's order: badges, banner, two-line value prop, TOC, agent skill,
  Quick Start, Common workflows, Rules table, Troubleshooting, Privacy, Wall of Apps.
- Agent skill (`skills/review-ios-app/SKILL.md`) + `review-ios-app install-skill` (v1.1).
- GitHub Action wrapper that uploads SARIF (v1.1).
- **Killer demo / benchmark**: run against the owner's apps at the commits that were
  rejected; publish only the aggregate ("caught N of 17 real rejections"), after owner OK.
- `wall submit` (asc-style Wall of Apps) in a later release.
- Conventional commits (`feat(rules): …`), frequent releases, AGENTS.md in repo.

## Left to the builder

Exact regexes and thresholds, the full capability→usage-key map, SARIF field mapping,
fixture contents, colors. The GitHub owner/module path is a placeholder
(`github.com/review-ios-app/review-ios-app`) until the owner picks the account.
