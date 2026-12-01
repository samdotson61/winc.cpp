package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSource lays out <dir>/internal/cli/version.go with the given literal.
func writeSource(t *testing.T, v string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "internal", "cli")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	src := "package cli\n\nvar Version = \"" + v + "\"\n"
	if err := os.WriteFile(filepath.Join(p, "version.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The running binary is checked against the source it sits in. Observed
// 2026-12-01: source v1.49.0, binary 1.48.1 -> the launch silently ran old code.
func TestStaleBinaryWarning(t *testing.T) {
	const head = "abc1234def5678900000000000000000000000ff"
	headOf := func(string) string { return head }
	for _, c := range []struct {
		running, src string
		stale        bool
	}{
		{"1.48.1", "1.49.0", true},                   // the 2026-12-01 case
		{"1.49.0", "1.49.0", false},                  // current
		{"1.49.0-1-g15d6500", "1.49.0", false},       // stamped one commit past the tag
		{"1.50.0", "1.49.0", false},                  // binary newer than an older checkout
		{"1.48.0-3-g9999999", "1.49.0", true},        // describe of an older tag, other commit
		{"1.49.0-2-gabc1234", "1.49.1", false},       // untagged release commit, built from HEAD
		{"1.49.0-2-g1111111", "1.49.1", true},        // untagged release, built from another commit
		{"1.48.1-jobdar.1", "1.49.0-jobdar.1", true}, // branch: older merge
		{"1.49.0-jobdar.1", "1.49.0-jobdar.2", true}, // branch: same base, older counter
		{"1.49.0-jobdar.2", "1.49.0-jobdar.1", false},
		{"1.49.0-jobdar.1", "1.49.0-jobdar.1", false},
		{"1.9.0", "1.10.0", true}, // numeric, not lexicographic
	} {
		dir := writeSource(t, c.src)
		w := staleBinaryWarning(c.running, dir, headOf)
		if (w != "") != c.stale {
			t.Errorf("staleBinaryWarning(%q, src %q) = %q, want stale=%v", c.running, c.src, w, c.stale)
		}
		if c.stale && (!strings.Contains(w, "winc -u") || !strings.Contains(w, c.src) || !strings.Contains(w, c.running)) {
			t.Errorf("warning must name both versions and the fix, got %q", w)
		}
	}
}

// No source next to the binary (prebuilt install, the jobdar desktop's bundled
// winc, a test binary) -> never a warning, and HEAD is never consulted.
func TestStaleBinaryWarningNoSource(t *testing.T) {
	called := false
	headOf := func(string) string { called = true; return "" }
	if w := staleBinaryWarning("1.0.0", t.TempDir(), headOf); w != "" {
		t.Errorf("no source must mean no warning, got %q", w)
	}
	if called {
		t.Error("HEAD must not be read when there is no source")
	}
}

// sourceVersion must read the real version.go of this repo.
func TestSourceVersionReadsRepo(t *testing.T) {
	if got := sourceVersion(filepath.Join("..", "..")); got != Version {
		t.Errorf("sourceVersion(repo) = %q, want the package literal %q", got, Version)
	}
}
