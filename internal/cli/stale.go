package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"winc/internal/paths"
	"winc/internal/ui"
)

// A clone updates its SOURCE with `git pull` but runs a BUILT binary, and the two
// drift apart whenever the source moves without a rebuild: a release made in the
// install folder itself, a manual pull, a rebuild that couldn't replace a running
// winc. Observed 2026-12-01: v1.49.0 (Bypass Permissions in Shift+Tab) was
// committed in the install folder, the binary stayed 1.48.1, and the next launch
// silently ran the old code. warnIfStaleBinary says so at launch instead.

var sourceVersionRe = regexp.MustCompile(`(?m)^var Version = "([^"]+)"`)

// sourceVersion reads the version literal from <dir>/internal/cli/version.go, or
// "" when dir holds no winc source (a prebuilt install, the jobdar desktop's
// bundled binary, a test binary).
func sourceVersion(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "internal", "cli", "version.go"))
	if err != nil {
		return ""
	}
	m := sourceVersionRe.FindSubmatch(b)
	if m == nil {
		return ""
	}
	return string(m[1])
}

var describeHashRe = regexp.MustCompile(`-\d+-g([0-9a-f]{7,40})$`)

// staleBinaryWarning returns a warning when the running binary is older than the
// winc source in dir, or "" when it isn't (or dir has no source). headOf returns
// the source's HEAD commit; it is only consulted for a describe-stamped build.
func staleBinaryWarning(running, dir string, headOf func(string) string) string {
	src := sourceVersion(dir)
	if src == "" || running == "" {
		return ""
	}
	if !binaryBehindSource(running, src) {
		return ""
	}
	// `winc update` stamps rebuilds with `git describe`, which names the last TAG:
	// a build of an untagged release commit reads "1.49.0-2-gabc1234" while the
	// source literal already says 1.49.1. That build IS the source -- its commit
	// is HEAD -- so it must not be told to update forever.
	if m := describeHashRe.FindStringSubmatch(running); m != nil {
		if head := headOf(dir); head != "" && strings.HasPrefix(head, m[1]) {
			return ""
		}
	}
	return fmt.Sprintf("this winc binary is %s, but the source in %s is %s, so the newer code isn't running. Run: winc -u (rebuilds winc), then re-run your command.",
		running, dir, src)
}

// binaryBehindSource compares release versions numerically (versionBehindTag)
// and, on the same base, a winc-jobdar build's ".N" counter: "1.49.0-jobdar.1"
// is behind "1.49.0-jobdar.2".
func binaryBehindSource(running, src string) bool {
	if versionBehindTag(running, src) {
		return true
	}
	rb, rok := versionBase(running)
	sb, sok := versionBase(src)
	if !rok || !sok || rb != sb {
		return false
	}
	rn, rj := jobdarCounter(running)
	sn, sj := jobdarCounter(src)
	return rj && sj && rn < sn
}

// jobdarCounter parses N from a "-jobdar.N" suffix.
func jobdarCounter(v string) (int, bool) {
	_, after, ok := strings.Cut(v, "-jobdar.")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(after)
	return n, err == nil
}

// warnIfStaleBinary prints the stale-binary warning on stderr, so `winc -v` and
// anything else that reads winc's stdout keep their exact output.
func warnIfStaleBinary() {
	if w := staleBinaryWarning(Version, paths.InstallDir(), gitHead); w != "" {
		ui.WarnErr("%s", w)
	}
}
