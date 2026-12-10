# Xcode Cloud rules — short design

Date: 2026-12-11 · Status: approved by the owner ("好那就這樣") after ship-ios-app was dropped.

## Intent
Fold the local-file Xcode Cloud checks from the dropped ship-ios-app idea into review-ios-app.
Each one stops a Cloud run that would fail (and burn a build number plus compute hours) or
ship a broken build. Low cost; makes the "uploads that go wrong" category complete
(alongside RIA060). Not expected to move star counts much: Xcode Cloud users are a minority.

## Gating
Rules RIA070–RIA075 run only when the app shows Xcode Cloud use:
`*.xcodeproj/xcshareddata/xcodecloud/` exists, or a `ci_scripts/` folder holds `ci_*.sh`.
Non-Cloud projects get no findings from them. Checks that need git use one
`git ls-files -s -z` call; outside a git repo they are skipped with a diagnostic.

## Rules
| ID | Title | Sev | What |
|---|---|---|---|
| RIA070 | Xcode project or workspace not committed | E | app `project.pbxproj` / workspace `contents.xcworkspacedata` not tracked → Cloud fails in seconds ("Workspace does not exist") |
| RIA071 | No shared scheme committed | E | no tracked `xcshareddata/xcschemes/*.xcscheme` in the app project or workspace |
| RIA072 | ci_scripts use Homebrew | W | `brew install` in `ci_scripts/*.sh` (Homebrew stopped shipping bottles for Cloud's Intel runners; installs compile from source and fail) |
| RIA073 | CI script not executable or not committed | E | `ci_*.sh` tracked without mode 100755, or not tracked |
| RIA074 | Podfile.lock not committed | W | `Podfile` present, `Podfile.lock` missing or untracked |
| RIA075 | .env missing in Xcode Cloud | W | RN/Expo code reads `EXPO_PUBLIC_*` / `@env` / `react-native-config`, `.env` is not tracked, and no ci script writes it → production builds ship without the values |

## Approaches considered
- Parse .gitignore ourselves vs ask git: **ask git** (exact semantics, nested ignores, one fast call).
- Always run vs gate on Cloud markers: **gate** (avoid noise for fastlane / local-archive users).
