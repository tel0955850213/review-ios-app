package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/review-ios-app/review-ios-app/internal/rules"
)

func sample() Result {
	return Result{Version: "0.1.0", Root: "mobile", Kind: "react-native", Diagnostics: []string{"app.config.js is JavaScript and is not evaluated"},
		Findings: []rules.Finding{
			{RuleID: "RIA001", Title: "Missing usage description", Guideline: "5.1.1 / ITMS-90683", Message: "uses the camera", Fix: "Add NSCameraUsageDescription.", File: "mobile/src/Camera.tsx", Line: 12, Severity: rules.Error},
			{RuleID: "RIA010", Title: "Sign in with Apple required", Guideline: "4.8", Message: "Google only", Fix: "Add Sign in with Apple.", File: "mobile/package.json", Severity: rules.Error},
			{RuleID: "RIA003", Title: "Export compliance not declared", Guideline: "Export compliance", Message: "not set", Fix: "Add the key.", Severity: rules.Warning},
		}}
}

func TestTextReport(t *testing.T) {
	var b bytes.Buffer
	Text(&b, sample(), false)
	out := b.String()
	for _, want := range []string{"error    RIA001", "mobile/src/Camera.tsx:12", "5.1.1 / ITMS-90683", "Fix: Add NSCameraUsageDescription.", "warning  RIA003"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "2 errors, 1 warning") {
		t.Fatalf("bad summary:\n%s", out)
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatal("color codes with color=false")
	}
}

func TestTextReportClean(t *testing.T) {
	var b bytes.Buffer
	Text(&b, Result{Version: "0.1.0", Kind: "native"}, false)
	if !strings.Contains(b.String(), "No App Store review risks found") {
		t.Fatalf("got %q", b.String())
	}
}

func TestJSONReport(t *testing.T) {
	var b bytes.Buffer
	if err := JSON(&b, sample()); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Findings []struct {
			RuleID    string `json:"rule_id"`
			Severity  string `json:"severity"`
			Guideline string `json:"guideline"`
			Line      int    `json:"line"`
		} `json:"findings"`
		Diagnostics []string       `json:"diagnostics"`
		Summary     map[string]int `json:"summary"`
	}
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Findings[0].RuleID != "RIA001" || got.Findings[0].Severity != "error" || got.Findings[0].Line != 12 || got.Findings[2].Severity != "warning" {
		t.Fatalf("findings = %+v", got.Findings)
	}
	if len(got.Diagnostics) != 1 || got.Summary["errors"] != 2 || got.Summary["warnings"] != 1 {
		t.Fatalf("diag=%v summary=%v", got.Diagnostics, got.Summary)
	}
}

func TestSARIFReport(t *testing.T) {
	var b bytes.Buffer
	if err := SARIF(&b, sample()); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				Level     string `json:"level"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	run := got.Runs[0]
	if got.Version != "2.1.0" || run.Tool.Driver.Name != "review-ios-app" || len(run.Tool.Driver.Rules) != len(rules.All()) {
		t.Fatalf("header = %+v rules=%d", got.Version, len(run.Tool.Driver.Rules))
	}
	r0 := run.Results[0]
	if r0.Level != "error" || r0.Locations[0].PhysicalLocation.ArtifactLocation.URI != "mobile/src/Camera.tsx" || r0.Locations[0].PhysicalLocation.Region.StartLine != 12 {
		t.Fatalf("result = %+v", r0)
	}
	if run.Results[2].Level != "warning" {
		t.Fatalf("level = %s", run.Results[2].Level)
	}
}
