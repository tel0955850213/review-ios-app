// Package source indexes project source files for fast regex searches.
package source

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// MaxFileSize is the largest file the index reads.
const MaxFileSize = 1 << 20

// SkipDirs are directory names that are never scanned.
var SkipDirs = map[string]bool{
	".git": true, "Pods": true, "node_modules": true, "build": true, "DerivedData": true,
	".build": true, "vendor": true, ".dart_tool": true, "Carthage": true, ".expo": true,
	".superpowers": true,
}

var indexedExt = map[string]bool{
	".swift": true, ".m": true, ".mm": true, ".h": true, ".js": true, ".jsx": true, ".ts": true,
	".tsx": true, ".dart": true, ".strings": true, ".xcstrings": true, ".plist": true, ".json": true,
	".yml": true, ".yaml": true, ".entitlements": true, ".xcprivacy": true,
}

// Match is one line that matched a search.
type Match struct {
	File string
	Line int
	Text string
}

// Index holds the contents of all indexed files, keyed by slash-separated relative path.
type Index struct {
	Root  string
	files map[string][]byte
	order []string
}

// Build walks root and loads indexable files, skipping ignored paths.
func Build(root string, ignore []string) (*Index, error) {
	ix := &Index{Root: root, files: map[string][]byte{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped, not fatal
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p != root && (SkipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") || matchAny(ignore, rel+"/")) {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !indexedExt[strings.ToLower(filepath.Ext(name))] || strings.HasSuffix(name, ".min.js") || name == "main.jsbundle" {
			return nil
		}
		if matchAny(ignore, rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > MaxFileSize {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		ix.files[rel] = b
		ix.order = append(ix.order, rel)
		return nil
	})
	sort.Strings(ix.order)
	return ix, err
}

// Files returns indexed relative paths, optionally filtered by extension.
func (ix *Index) Files(exts ...string) []string {
	var out []string
	for _, f := range ix.order {
		if hasExt(f, exts) {
			out = append(out, f)
		}
	}
	return out
}

// Content returns the bytes of an indexed file.
func (ix *Index) Content(rel string) ([]byte, bool) {
	b, ok := ix.files[rel]
	return b, ok
}

// Search returns every line matching re in files with the given extensions (all files if none).
func (ix *Index) Search(re *regexp.Regexp, exts ...string) []Match {
	var out []Match
	for _, f := range ix.order {
		if !hasExt(f, exts) {
			continue
		}
		b := ix.files[f]
		if !re.Match(b) {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 64*1024), MaxFileSize+1)
		n := 0
		for sc.Scan() {
			n++
			if re.Match(sc.Bytes()) {
				out = append(out, Match{File: f, Line: n, Text: strings.TrimSpace(sc.Text())})
			}
		}
	}
	return out
}

func hasExt(f string, exts []string) bool {
	if len(exts) == 0 {
		return true
	}
	e := strings.ToLower(path.Ext(f))
	for _, x := range exts {
		if e == x {
			return true
		}
	}
	return false
}

// matchAny reports whether rel matches any glob. "**" matches any number of segments.
func matchAny(globs []string, rel string) bool {
	for _, g := range globs {
		if globMatch(strings.Split(g, "/"), strings.Split(strings.TrimSuffix(rel, "/"), "/"), strings.HasSuffix(rel, "/")) {
			return true
		}
	}
	return false
}

func globMatch(pat, segs []string, isDir bool) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		if len(pat) == 1 {
			return true
		}
		for i := 0; i <= len(segs); i++ {
			if globMatch(pat[1:], segs[i:], isDir) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		// a directory "Demo/" matches pattern "Demo/**"
		return isDir && len(pat) == 1 && pat[0] == "**"
	}
	ok, _ := path.Match(pat[0], segs[0])
	return ok && globMatch(pat[1:], segs[1:], isDir)
}
