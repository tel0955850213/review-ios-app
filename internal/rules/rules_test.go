package rules

import (
	"testing"

	"github.com/review-ios-app/review-ios-app/internal/project"
	"github.com/review-ios-app/review-ios-app/internal/testutil"
)

func loadAt(t *testing.T, dir string) *project.Project {
	t.Helper()
	p, err := project.Load(dir, nil)
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}
	return p
}

func loadFixture(t *testing.T, name string) *project.Project {
	return loadAt(t, testutil.Fixture(name))
}

// run executes one rule and returns its findings.
func run(t *testing.T, id string, p *project.Project) []Finding {
	t.Helper()
	r, ok := ByID(id)
	if !ok {
		t.Fatalf("rule %s not registered", id)
	}
	return r.Check(p)
}

func expectNone(t *testing.T, id string, p *project.Project) {
	t.Helper()
	if f := run(t, id, p); len(f) != 0 {
		t.Fatalf("%s: expected no findings, got %+v", id, f)
	}
}

func expectOne(t *testing.T, id string, p *project.Project) Finding {
	t.Helper()
	f := run(t, id, p)
	if len(f) != 1 {
		t.Fatalf("%s: expected 1 finding, got %d: %+v", id, len(f), f)
	}
	if f[0].RuleID != id || f[0].Guideline == "" || f[0].Fix == "" {
		t.Fatalf("%s: incomplete finding %+v", id, f[0])
	}
	return f[0]
}
