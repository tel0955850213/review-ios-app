# AGENTS.md

Agent-assisted, reviewer-owned. Humans review every change.

## Build and test

```bash
go test ./...
go vet ./...
go build -o review-ios-app ./cmd/review-ios-app
./review-ios-app testdata/fixtures/native-risky
```

## Layout

- `internal/project` — finds the app and builds the `Project` model (Info keys, entitlements,
  privacy manifests, dependencies, source index).
- `internal/rules` — one `Rule` per risk; pure functions over `*project.Project`.
- `internal/report` — text, JSON, SARIF.
- `cmd/review-ios-app` — flags, config, exit codes.
- `testdata/fixtures` — tiny fictional projects.

## Adding a rule

1. Write a failing test with a fixture that triggers it and one that passes.
2. Add `Meta` (ID, title, guideline, severity, confidence) and `Explain`: why Apple
   rejects it, the fix, and an anonymized real case.
3. Heuristic rules are warnings. Prefer missing a case over a noisy false positive.
4. Update the rules table in README.md.

## Rules for content

- Fixtures, docs and examples use fictional apps only. Never real app names, bundle IDs,
  App Store IDs, emails or people.
- Say "risk", never "will pass review".
- Commits: `feat(rules): …`, `fix(project): …`, `docs: …`.
