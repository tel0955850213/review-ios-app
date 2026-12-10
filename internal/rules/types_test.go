package rules

import "testing"

func TestSeverityParse(t *testing.T) {
	s, err := ParseSeverity("warning")
	if err != nil || s != Warning {
		t.Fatalf("ParseSeverity(warning) = %v, %v", s, err)
	}
	if s, err := ParseSeverity("error"); err != nil || s != Error {
		t.Fatalf("ParseSeverity(error) = %v, %v", s, err)
	}
	if _, err := ParseSeverity("x"); err == nil {
		t.Fatal("ParseSeverity(x) should error")
	}
	if Error.String() != "error" || Warning.String() != "warning" {
		t.Fatalf("String() = %q %q", Error.String(), Warning.String())
	}
}
