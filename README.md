# review-ios-app

<p align="center">
  <a href="https://github.com/tel0955850213/review-ios-app/releases/latest"><img src="https://img.shields.io/github/v/release/tel0955850213/review-ios-app?style=for-the-badge&color=blue" alt="Latest Release"></a>
  <a href="https://github.com/tel0955850213/review-ios-app/stargazers"><img src="https://img.shields.io/github/stars/tel0955850213/review-ios-app?style=for-the-badge" alt="GitHub Stars"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/tel0955850213/review-ios-app?style=for-the-badge&logo=go" alt="Go version">
  <img src="https://img.shields.io/badge/License-MIT-yellow?style=for-the-badge" alt="License">
</p>

**Catch App Store rejections before Apple does.**

`asc validate` checks your metadata. **review-ios-app checks your code.**
One offline command scans your iOS project — native SwiftUI/UIKit, React Native, Expo or Flutter —
and maps every risk to the App Review Guideline that would reject it, with the fix.

```
$ review-ios-app ./MyApp

error    RIA001  Missing usage description  [5.1.1 / ITMS-90683]
         package.json
         uses the camera (react-native-vision-camera) but Info.plist has no NSCameraUsageDescription
         Fix: Add NSCameraUsageDescription with a sentence that explains what the app does with the camera.

error    RIA010  Sign in with Apple required  [4.8]
         package.json
         offers third-party login (@react-native-google-signin/google-signin) but no Sign in with Apple
         Fix: Add Sign in with Apple alongside the other login options.

warning  RIA041  Development endpoint in app  [2.1]
         src/App.tsx:1
         development URL "http://localhost" in app code
         Fix: Use production endpoints in release builds; guard dev URLs with __DEV__ / #if DEBUG / kDebugMode.

2 errors, 1 warning
```

Every rule comes from a real rejection or a real failed upload, rewritten without app details.

## Table of Contents

- [Quick Start](#quick-start)
- [What it checks](#what-it-checks)
- [Use it in CI](#use-it-in-ci)
- [Configuration](#configuration)
- [How it works](#how-it-works)
- [Privacy](#privacy)
- [Roadmap](#roadmap)

## Quick Start

### 1. Install

```bash
# Go 1.24+
go install github.com/tel0955850213/review-ios-app/cmd/review-ios-app@latest

# Homebrew (coming with the first release)
# brew install review-ios-app/tap/review-ios-app
```

### 2. Scan

```bash
review-ios-app                 # scan the current directory
review-ios-app ./mobile        # scan a React Native / Expo app in a monorepo
review-ios-app explain RIA010  # why Apple rejects it and how to fix it
review-ios-app rules           # list every rule
```

No Xcode, no Apple ID, no network. It runs on macOS and Linux (the Xcode Cloud checks also use `git`).

### 3. Read the exit code

| Exit | Meaning |
|---|---|
| `0` | nothing at or above `--fail-on` (default: `error`) |
| `1` | findings at or above `--fail-on` |
| `2` | usage error, or no iOS project found |

## What it checks

| Rule | Guideline | What it catches |
|---|---|---|
| RIA001 | 5.1.1 / ITMS-90683 | Camera, photos, location, HealthKit… used without an `NS…UsageDescription` |
| RIA002 | 5.1.1(ii) | Usage descriptions that don't say why ("Need access", unexpanded Expo defaults) |
| RIA003 | Export compliance | `ITSAppUsesNonExemptEncryption` missing, so every build waits for a manual answer |
| RIA004 | ITMS-91053 | No privacy manifest, or one that is never copied into the app |
| RIA005 | ITMS-91053 | Privacy manifest missing a required-reason API the code uses |
| RIA010 | 4.8 | Google / Facebook login without Sign in with Apple |
| RIA011 | 5.1.1(v) | Accounts can be created but not deleted in the app |
| RIA020 | 3.1.1 | Promo / redeem / license codes that unlock features outside In-App Purchase |
| RIA021 | 3.1.2 | Subscription paywall without Terms of Use (EULA) or privacy policy links |
| RIA022 | 3.1.1 | In-app purchases with no Restore Purchases |
| RIA030 | 5.1.1(iv) | Permission explainer with "Not now" / "Maybe later" before the system prompt |
| RIA040 | 2.1 / 2.2 | "Coming soon", "Lorem ipsum", test accounts in user-visible text |
| RIA041 | 2.1 | `localhost`, `127.0.0.1`, ngrok URLs in app code |
| RIA042 | ATS | `NSAllowsArbitraryLoads = YES` |
| RIA050 | 2.4.5(i) | Entitlements (HealthKit, push, sandbox access…) the code never uses |
| RIA060 | — | xcodegen projects that silently ship as version 1.0 (1) |

### Xcode Cloud checks

These run only when the project uses Xcode Cloud (`xcshareddata/xcodecloud/` or `ci_scripts/`).
Each one stops a Cloud run that would fail — still burning a build number and compute hours —
or ship a broken build.

| Rule | What it catches |
|---|---|
| RIA070 | `.xcodeproj` / `.xcworkspace` git-ignored or never committed ("Workspace does not exist" after 20 seconds) |
| RIA071 | No shared scheme committed |
| RIA072 | `brew install` in `ci_scripts` (Homebrew now compiles from source on Cloud's Intel runners) |
| RIA073 | `ci_post_clone.sh` not committed or missing the executable bit, so Cloud silently skips it |
| RIA074 | `Podfile.lock` not committed |
| RIA075 | React Native / Expo code reads `EXPO_PUBLIC_*` or `@env`, but `.env` never reaches the Cloud build (blank screen in production) |

Rules marked *heuristic* in `review-ios-app rules` are warnings by default: they point at
something a reviewer is likely to question, not a certainty.

## Use it in CI

```yaml
# .github/workflows/review-ios-app.yml
name: App Review risks
on: [pull_request]
jobs:
  review:
    runs-on: ubuntu-latest   # no macOS runner needed
    permissions:
      security-events: write
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: stable }
      - run: go install github.com/tel0955850213/review-ios-app/cmd/review-ios-app@latest
      - run: review-ios-app --format sarif . > review-ios-app.sarif || true
      - uses: github/codeql-action/upload-sarif@v3
        with: { sarif_file: review-ios-app.sarif }
```

Other formats: `--format json` for scripts and agents, `--format text` (default) for humans.

## Configuration

Add `.review-ios-app.yml` to the scanned folder:

```yaml
skip: [RIA040]                 # rules to turn off
ignore_paths: ["Demo/**"]      # files and folders not to scan
```

One-off: `--skip RIA040,RIA041`, `--only RIA010`, `--fail-on warning`.

## How it works

1. **Finds the app**: Xcode project, xcodegen `project.yml`, React Native, Expo (`app.json`,
   with or without `ios/`) or Flutter. In a monorepo it picks the app and skips backends and
   other apps.
2. **Builds one view of it**: Info.plist + `INFOPLIST_KEY_*` build settings + Expo
   `infoPlist` + xcodegen properties, entitlements, privacy manifests, dependencies from
   `package.json`, `pubspec.yaml`, `Podfile.lock` and `Package.resolved`.
3. **Runs deterministic rules**: plist parsing and source search. No LLM, so the same project
   always gives the same answer.

## Privacy

No network access. No telemetry. Your code never leaves your machine.

## Roadmap

- `--asc`: store-side checks through the App Store Connect API (support URL, screenshot sizes,
  age-rating questions, IAP promo images, subscription Terms link)
- Agent skill for Claude Code / Codex (`review-ios-app install-skill`)
- GitHub Action
- Homebrew tap
- Wall of Apps: apps that passed review after a clean scan

## License

MIT
