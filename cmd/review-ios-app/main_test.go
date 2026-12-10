package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/review-ios-app/review-ios-app/internal/testutil"
)

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRunExitCodes(t *testing.T) {
	if code, out, _ := runCLI(testutil.Fixture("native-risky")); code != 1 || !strings.Contains(out, "RIA001") {
		t.Fatalf("risky: code=%d out=%s", code, out)
	}
	if code, out, _ := runCLI(testutil.Fixture("native-clean")); code != 0 {
		t.Fatalf("clean: code=%d out=%s", code, out)
	}
	if code, _, _ := runCLI(testutil.Fixture("native-risky"), "--fail-on", "never"); code != 0 {
		t.Fatalf("fail-on never: code=%d", code)
	}
	if code, _, _ := runCLI("--bogus"); code != 2 {
		t.Fatalf("unknown flag: code=%d", code)
	}
}

func TestRunFailOnWarning(t *testing.T) {
	// xcodegen fixture only produces warnings
	if code, _, _ := runCLI(testutil.Fixture("xcodegen")); code != 0 {
		t.Fatalf("warnings with default fail-on: code=%d", code)
	}
	if code, _, _ := runCLI("--fail-on", "warning", testutil.Fixture("xcodegen")); code != 1 {
		t.Fatalf("fail-on warning: code=%d", code)
	}
}

func TestRunNoProject(t *testing.T) {
	code, _, errOut := runCLI(testutil.Fixture("empty"))
	if code != 2 || !strings.Contains(errOut, "no iOS project found under") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestConfigSkip(t *testing.T) {
	dir := testutil.CopyFixture(t, "native-risky")
	testutil.Write(t, dir, ".review-ios-app.yml", "skip: [RIA003]\n")
	_, out, _ := runCLI("--format", "json", dir)
	if strings.Contains(out, `"RIA003"`) || !strings.Contains(out, `"RIA001"`) {
		t.Fatalf("out=%s", out)
	}
}

func TestOnlyAndSkipFlags(t *testing.T) {
	_, out, _ := runCLI("--format", "json", "--only", "RIA001,RIA004", testutil.Fixture("native-risky"))
	var res struct {
		Findings []struct {
			RuleID string `json:"rule_id"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings {
		if f.RuleID != "RIA001" && f.RuleID != "RIA004" {
			t.Fatalf("unexpected %s", f.RuleID)
		}
	}
	if len(res.Findings) != 2 {
		t.Fatalf("findings = %+v", res.Findings)
	}
}

func TestMonorepoPathsArePrefixed(t *testing.T) {
	root := t.TempDir()
	dir := testutil.CopyFixture(t, "rn-risky")
	testutil.Write(t, root, "backend/server.js", "const u = 'http://localhost:8080'\n")
	if err := copyDir(dir, root+"/mobile"); err != nil {
		t.Fatal(err)
	}
	_, out, _ := runCLI("--format", "json", root)
	if !strings.Contains(out, `"file": "mobile/src/App.tsx"`) {
		t.Fatalf("out=%s", out)
	}
}

func TestRulesAndExplain(t *testing.T) {
	code, out, _ := runCLI("rules")
	if code != 0 || strings.Count(out, "RIA0") != 16 {
		t.Fatalf("rules: code=%d out=%s", code, out)
	}
	if code, out, _ := runCLI("explain", "RIA010"); code != 0 || !strings.Contains(out, "4.8") {
		t.Fatalf("explain: code=%d out=%s", code, out)
	}
	if code, _, _ := runCLI("explain", "RIA999"); code != 2 {
		t.Fatalf("explain unknown: code=%d", code)
	}
	if code, out, _ := runCLI("version"); code != 0 || !strings.Contains(out, "review-ios-app") {
		t.Fatalf("version: code=%d out=%s", code, out)
	}
}
