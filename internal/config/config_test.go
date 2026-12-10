package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".review-ios-app.yml")
	if err := os.WriteFile(p, []byte("skip: [RIA003, RIA040]\nignore_paths: [\"Demo/**\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Skip, []string{"RIA003", "RIA040"}) || !reflect.DeepEqual(c.IgnorePaths, []string{"Demo/**"}) {
		t.Fatalf("config = %+v", c)
	}
}

func TestLoadMissingConfigIsEmpty(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.yml"))
	if err != nil || len(c.Skip) != 0 {
		t.Fatalf("c=%+v err=%v", c, err)
	}
}

func TestLoadBadConfigErrors(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.yml")
	_ = os.WriteFile(p, []byte("skip: [unclosed\n"), 0o644)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error")
	}
}
