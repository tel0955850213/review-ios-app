package project

import (
	"bytes"
	"os/exec"
	"strings"
)

// GitInfo is what git tracks under the app root (paths relative to the app root).
type GitInfo struct {
	modes map[string]string
}

// loadGit asks git which files are tracked; nil when root is not in a git repo or git is missing.
func loadGit(root string) *GitInfo {
	out, err := exec.Command("git", "-C", root, "ls-files", "-s", "-z").Output()
	if err != nil {
		return nil
	}
	g := &GitInfo{modes: map[string]string{}}
	for _, e := range bytes.Split(out, []byte{0}) {
		tab := bytes.IndexByte(e, '\t')
		if tab < 0 {
			continue
		}
		meta := strings.Fields(string(e[:tab]))
		if len(meta) > 0 {
			g.modes[string(e[tab+1:])] = meta[0]
		}
	}
	return g
}

// Tracked reports whether rel is committed (staged or in HEAD).
func (g *GitInfo) Tracked(rel string) bool { _, ok := g.modes[rel]; return ok }

// Mode returns the git file mode of rel ("100644", "100755"), or "" if untracked.
func (g *GitInfo) Mode(rel string) string { return g.modes[rel] }

// Any reports whether a tracked path satisfies match.
func (g *GitInfo) Any(match func(rel string) bool) bool {
	for p := range g.modes {
		if match(p) {
			return true
		}
	}
	return false
}
