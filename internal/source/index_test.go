package source

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestIndexSkipsIgnoredDirsAndLargeFiles(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.swift", "let x = 1\n")
	write(t, root, "Pods/b.swift", "let y = 2\n")
	write(t, root, "node_modules/c.js", "var z\n")
	write(t, root, "big.swift", strings.Repeat("x", 1<<20+1))
	ix, err := Build(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := ix.Files(".swift"); !reflect.DeepEqual(got, []string{"a.swift"}) {
		t.Fatalf("Files(.swift) = %v", got)
	}
	if got := ix.Files(".js"); len(got) != 0 {
		t.Fatalf("Files(.js) = %v", got)
	}
}

func TestIndexSearchReturnsLine(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.swift", "import UIKit\n\nlet d = AVCaptureDevice.default(for: .video)\n")
	ix, err := Build(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := ix.Search(regexp.MustCompile("AVCaptureDevice"), ".swift")
	if len(got) != 1 || got[0].File != "a.swift" || got[0].Line != 3 {
		t.Fatalf("Search = %+v", got)
	}
}

func TestIndexIgnoreGlob(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Demo/x.swift", "let a = 1\n")
	write(t, root, "App/y.swift", "let b = 1\n")
	ix, err := Build(root, []string{"Demo/**"})
	if err != nil {
		t.Fatal(err)
	}
	if got := ix.Files(".swift"); !reflect.DeepEqual(got, []string{"App/y.swift"}) {
		t.Fatalf("Files = %v", got)
	}
}

func TestIndexSkipsBundles(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ios/main.jsbundle", "localhost\n")
	write(t, root, "vendor.min.js", "localhost\n")
	write(t, root, "src/app.ts", "ok\n")
	ix, err := Build(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := ix.Files(); !reflect.DeepEqual(got, []string{"src/app.ts"}) {
		t.Fatalf("Files() = %v", got)
	}
}

func TestIndexSkipsHiddenDirs(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".worktrees/copy/a.swift", "let a = 1\n")
	write(t, root, ".github/workflows/ci.yml", "on: push\n")
	write(t, root, "App/b.swift", "let b = 1\n")
	ix, err := Build(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := ix.Files(); !reflect.DeepEqual(got, []string{"App/b.swift"}) {
		t.Fatalf("Files() = %v", got)
	}
}
