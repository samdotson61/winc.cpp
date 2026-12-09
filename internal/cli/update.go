package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"winc/internal/catalog"
	"winc/internal/config"
	"winc/internal/download"
	"winc/internal/engine"
	"winc/internal/paths"
	"winc/internal/platform"
	"winc/internal/search"
	"winc/internal/ui"
)

func cmdCheck() int {
	dir := paths.InstallDir()
	ui.Say("")
	ui.Say("Checking for updates...")
	// The three release lookups, the local engine version probe, and the git
	// upstream fetch are independent -- run them concurrently so the check waits
	// for the slowest one instead of paying for all of them in sequence.
	var wincTag, latest, swapTag, inst string
	behind := make(chan int, 1)
	clone := isGitClone(dir)
	if clone {
		go func() { behind <- gitBehindCount(dir) }()
	}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); wincTag = engine.LatestWincTag() }()
	go func() { defer wg.Done(); latest = engine.LatestLlamaTag() }()
	go func() { defer wg.Done(); swapTag = engine.LatestSwapTag() }()
	go func() { defer wg.Done(); inst = engine.InstalledLlamaTag() }()
	wg.Wait()
	ui.Info("winc version    : %s", Version)
	// A branch build is never "behind" a master release -- it deliberately tracks
	// a different line. The explicit gate stays even though versionBehindTag also
	// treats a -jobdar.N derivative of the CURRENT tag as not-behind: a branch
	// version merged from an OLDER master (1.34.0-jobdar.1 vs v1.35.0) would
	// still read "behind" there, and the right message for this branch is
	// "update from the branch", never a master release advertisement.
	if isJobdarBuild() {
		ui.Info("winc-jobdar branch build - tracks the winc-jobdar branch, not master releases")
	} else if wincTag != "" && versionBehindTag(Version, wincTag) {
		ui.Warn("newer winc available: %s (you have %s)", wincTag, Version)
	}
	ui.Good("llama.cpp latest : %s", latest)
	ui.Good("llama-swap latest: %s", swapTag)
	switch {
	case inst == "" && engine.LlamaServerPath() == "":
		ui.Warn("engine not installed - run 'winc setup'")
	case inst != "" && inst != latest:
		ui.Warn("engine installed : %s  (latest %s - 'winc update' offers a refresh)", inst, latest)
	case inst != "":
		ui.Info("engine installed : %s  (up to date)", inst)
	default:
		ui.Info("engine installed : (version unknown)")
	}
	ui.Info("model catalog   : %d models (%s)", len(catalog.Load(nil).Models), catalog.Source())
	if cfg := loadConfig(); !modelResolvable(cfg, catalog.Load(cfg.CustomModels), cfg.General.DefaultModel) {
		ui.Warn("config: default_model %q is unavailable - 'winc update' will repair it", cfg.General.DefaultModel)
	}
	if clone {
		switch n := <-behind; {
		case n > 0:
			ui.Warn("source is %d commit(s) behind origin - 'winc update' pulls all files + rebuilds", n)
		case n == 0:
			ui.Info("source   : up to date with origin")
		}
		ui.Info("clone    : 'winc update' pulls all repo files + rebuilds winc; offers an engine refresh if it's behind")
	} else if isJobdarBuild() {
		// "redownload the release" is the wrong advice here -- the only releases
		// are master's, and taking one drops the eval profile.
		ui.Info("prebuilt : 'winc update' refreshes the catalog + offers an engine refresh; rebuild from the winc-jobdar branch for code changes")
	} else {
		ui.Info("prebuilt : 'winc update' refreshes the catalog + offers an engine refresh; redownload the release for code changes")
	}
	ui.Say("")
	return 0
}

// Usage: winc update [-y]  (-y accepts the engine refresh without a prompt, for scripts).
func cmdUpdate(args []string) int {
	yes := false
	for _, a := range args {
		if a == "-y" || a == "--yes" {
			yes = true
		}
	}
	hw := platform.DetectHardware()
	dir := paths.InstallDir()

	if isGitClone(dir) {
		// Clone: pull every repo file, then ALWAYS rebuild so the binary matches the
		// (now-current) source -- not only when the pull moved HEAD. This guarantees a
		// stale binary (e.g. an earlier build that couldn't overwrite a running winc)
		// is brought current. The rebuilt embedded catalogue is then authoritative.
		ui.Info("updating winc source from repo (git pull - all files)...")
		_ = execInherit("git", "-C", dir, "pull", "--ff-only").Run()
		rebuildFromSource()
	} else {
		// Prebuilt: the catalogue cache is how new models arrive without a rebuild.
		ui.Info("refreshing model catalog...")
		have := len(catalog.Load(nil).Models)
		if total, err := catalog.Update(); err != nil {
			ui.Warn("catalog refresh skipped: %v (keeping current %d models)", err, have)
		} else if total != have {
			ui.Good("catalog updated: %d models (was %d)", total, have)
		} else {
			ui.Good("catalog up to date (%d models)", total)
		}
		selfUpdatePrebuilt()
	}

	// Reconcile winc.toml with the binary that was JUST installed, not the one
	// still running: a section new in this release (e.g. [search] in v1.43)
	// is only known to the new code, and the in-process reconcile used to run
	// the OLD code -- new sections only arrived on the following `winc update`.
	// `winc reconcile` is idempotent, so a same-version update is a no-op here;
	// if the swap failed it simply runs the current build.
	if exe, err := os.Executable(); err == nil {
		if rerr := execInherit(exe, "reconcile").Run(); rerr != nil {
			ui.Warn("config reconcile (new binary) failed: %v - running the in-process one", rerr)
			reconcileConfig(hw)
		}
	} else {
		reconcileConfig(hw)
	}
	// The engine refresh runs in the just-installed binary too: the download
	// names live in the code, and upstream renames them (cuda-13.4 -> 13.5 by
	// b13099). Run in-process, the OLD code asked for the old name, 404'd, and
	// fell SILENTLY to the cuda-12.4 build -- then reported "up to date" on the
	// next update, since the tag matched. Fallback: the in-process refresh.
	if exe, err := os.Executable(); err == nil {
		eargs := []string{"refresh-engine"}
		if yes {
			eargs = append(eargs, "-y")
		}
		if rerr := execInherit(exe, eargs...).Run(); rerr != nil {
			ui.Warn("engine refresh (new binary) failed: %v - running the in-process one", rerr)
			refreshEngine(hw, yes)
		}
	} else {
		refreshEngine(hw, yes)
	}
	// PATH reconcile: older installs recorded PATH only for bash/zsh -- fish-first
	// distros (CachyOS) never saw it, and a moved folder breaks the recorded entry
	// anyway. If the LIVE environment can't reach winc, re-apply for every
	// supported shell (idempotent).
	if dir := paths.InstallDir(); !liveOnPath(dir) {
		_ = platform.AddToPath(dir)
		ui.Good("added winc to PATH (bash/zsh/profile, fish, ~/.local/bin) - open a NEW terminal to pick it up")
	}
	ui.Good("update complete.")
	return 0
}

// liveOnPath reports whether dir is reachable in THIS process's PATH -- the
// check that matters for "I have to run ./winc from its folder".
func liveOnPath(dir string) bool {
	for _, p := range strings.Split(os.Getenv("PATH"), string(os.PathListSeparator)) {
		if p == dir {
			return true
		}
	}
	return false
}

// isJobdarBuild reports whether this binary was built from the winc-jobdar
// branch, which is identified solely by the "-jobdar.N" suffix its version.go
// carries. This is the single predicate protecting jobdar's backend: the
// branch exists to hold the `winc serve --eval` profile stable, and any path
// that would swap this binary for a master release must consult it first.
// The branch is never tagged, so there is no jobdar release to update TO --
// branch installs update by rebuilding from the branch.
func isJobdarBuild() bool { return strings.Contains(Version, "jobdar") }

// wincAssetName is this platform's release asset, exactly as `make release`
// names them (dist/winc-<os>-<arch>[.exe]).
func wincAssetName() string {
	name := "winc-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// selfUpdatePrebuilt replaces a prebuilt winc binary with the latest release
// build for this OS/arch. Previously `winc update` refreshed everything EXCEPT
// winc itself on prebuilt installs -- they stayed stranded on old code (and old
// fixes) forever unless the user manually re-downloaded. The download is
// sha256-verified against the release's published digests (a mismatch is a
// hard fail and the file is discarded); the swap uses the same rename dance as
// rebuildFromSource, so the running process finishes normally and the NEXT
// invocation is the new build.
func selfUpdatePrebuilt() {
	// winc-jobdar branch builds are NOT release builds: replacing one with the
	// latest master release would silently drop the jobdar stability profile.
	// Branch users update from the branch (git pull + rebuild, or a fresh
	// branch binary); the engine + catalog refresh still applies.
	if isJobdarBuild() {
		ui.Info("winc-jobdar branch build (%s) - self-update from master releases is disabled; update from the winc-jobdar branch", Version)
		return
	}
	tag := engine.LatestWincTag()
	if tag == "" {
		ui.Warn("could not reach the winc releases API - keeping the current binary")
		return
	}
	// Behind-only: a build AHEAD of the latest tag (a release literal cut before
	// its tag is published, or a describe-stamped build past it) must never be
	// replaced by the older release. Same predicate `winc check` uses.
	if !versionBehindTag(Version, tag) {
		ui.Good("winc is up to date (%s)", Version)
		return
	}
	asset := wincAssetName()
	url, digest, ok := engine.WincAsset(asset)
	if !ok {
		ui.Warn("no release asset for this platform (%s) - keeping the current binary", asset)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		ui.Warn("can't locate the running binary: %v", err)
		return
	}
	tmp := exe + ".new"
	ui.Info("updating winc %s -> %s ...", Version, tag)
	if err := download.Fetch(url, tmp, nil, asset); err != nil {
		ui.Warn("download failed: %v - keeping the current binary", err)
		return
	}
	if digest != "" {
		if err := verifySHA256(tmp, digest); err != nil {
			_ = os.Remove(tmp)
			ui.Err("release digest mismatch: %v (download discarded)", err)
			return
		}
	} else {
		ui.Dim("release published no digest for %s - proceeding unverified", asset)
	}
	_ = os.Chmod(tmp, 0o755)
	// Windows can't delete a running .exe, but it CAN rename it aside; Unix replaces in place.
	if runtime.GOOS == "windows" {
		_ = os.Remove(exe + ".old")
		_ = os.Rename(exe, exe+".old")
	}
	if err := os.Rename(tmp, exe); err != nil {
		ui.Warn("downloaded the new binary but couldn't replace the running one: %v", err)
		ui.Say("    move %s -> %s manually", tmp, exe)
		return
	}
	ui.Good("winc updated to %s - re-run your command to use it", tag)
}

// verifySHA256 checks a file against a "sha256:<hex>" digest.
func verifySHA256(path, digest string) error {
	want := strings.TrimPrefix(strings.TrimSpace(digest), "sha256:")
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
		return fmt.Errorf("sha256 %s != published %s", got, want)
	}
	return nil
}

// reconcileConfig brings winc.toml forward after an update: it repoints an unresolvable
// default_model to the hardware-recommended model (so e.g. team mode still auto-engages on
// a big model) and appends any config sections new in this version. Non-destructive -- it
// only repairs a broken model reference and APPENDS missing sections; existing user edits
// are left intact.
func reconcileConfig(hw platform.Hardware) {
	cfg := loadConfig()
	cat := catalog.Load(cfg.CustomModels)

	if !modelResolvable(cfg, cat, cfg.General.DefaultModel) {
		if rec := recommendModel(cat, hw.MemoryBudgetMB()); rec != nil {
			if err := config.UpdateDefaultModel(rec.Alias); err != nil {
				ui.Warn("config: couldn't repair default_model: %v", err)
			} else {
				ui.Good("config: default_model %q is unavailable -> %q (recommended for this machine)", cfg.General.DefaultModel, rec.Alias)
			}
		}
	}

	if changed, err := config.MigrateToolLists(); err != nil {
		ui.Warn("config: couldn't migrate team tool lists: %v", err)
	} else if len(changed) > 0 {
		ui.Good("config: %s now also name %s (built-in WebSearch returns nothing on a local model)", strings.Join(changed, " + "), search.ToolName)
	}
	if added, err := config.SyncMissingSections(); err != nil {
		ui.Warn("config: couldn't add new sections: %v", err)
	} else if len(added) > 0 {
		ui.Good("config: added new winc.toml section(s): [%s]", strings.Join(added, "], ["))
	}
}

// modelResolvable reports whether a model query maps to something winc can actually run --
// a catalogue alias (downloadable) or an already-downloaded file. A stale alias from an old
// catalogue (e.g. qwen2.5-coder-7b, since removed) is neither.
func modelResolvable(cfg *config.Config, cat *catalog.Catalog, q string) bool {
	if strings.TrimSpace(q) == "" {
		return false
	}
	if cat.Find(q) != nil {
		return true
	}
	p, _ := downloadedPath(cfg, cat, q)
	return p != ""
}

// refreshEngine updates the llama.cpp engine -- but only when it's actually behind,
// and only after confirming (the prebuilt is a large download). Reports when it's
// already current, and installs without prompting when nothing is installed yet.
func refreshEngine(hw platform.Hardware, yes bool) {
	latest := engine.LatestLlamaTag()
	switch installed := engine.InstalledLlamaTag(); {
	case installed == "":
		ui.Info("installing llama.cpp engine (%s)...", latest)
	case installed == latest:
		ui.Good("engine up to date (%s)", installed)
		return
	case yes:
		ui.Info("refreshing llama.cpp engine %s -> %s (-y)", installed, latest)
	case !ui.Interactive():
		// A scripted `winc update` used to take the prompt's default from EOF.
		// A large download is never silent: say what was skipped and how to opt in.
		ui.Say("  engine %s -> %s available - not downloaded from a non-interactive run; use:  winc update -y", installed, latest)
		return
	default:
		if !ui.Confirm(fmt.Sprintf("Refresh llama.cpp engine %s -> %s? (large download)", installed, latest), false) {
			ui.Say("  keeping engine %s", installed)
			return
		}
	}
	ui.Info("refreshing engine binaries...")
	engine.ClearBinEngine()
	if _, err := engine.AcquireLlama(hw); err != nil {
		ui.Err("engine update failed: %v", err)
		return
	}
	_, _ = engine.AcquireSwap(hw)
	if v := engine.InstalledLlamaTag(); v != "" {
		ui.Good("engine updated to %s", v)
	} else {
		ui.Good("engine refreshed")
	}
}

// versionBehindTag reports whether a running version is BEHIND the latest
// release tag — by NUMERIC X.Y.Z comparison, not string equality. Anything at
// or past the tag's base version is current: the exact release, a git-describe
// suffix of it ("1.35.0-1-gabc" is one commit PAST v1.35.0 — stamped clone
// rebuilds produce that form), a "-jobdar.N" derivative, and a release-commit
// literal the releases API hasn't published yet ("1.35.1" while the API still
// says v1.35.0 during the CI window). A plain != advertised the release to
// every one of those. Unparsable versions fall back to the suffix rules.
func versionBehindTag(v, tag string) bool {
	t := strings.TrimPrefix(tag, "v")
	vb, vok := versionBase(v)
	tb, tok := versionBase(t)
	if vok && tok {
		for i := 0; i < 3; i++ {
			if vb[i] != tb[i] {
				return vb[i] < tb[i]
			}
		}
		return false // same base: any suffix (describe / -jobdar.N) is current
	}
	return v != t && !strings.HasPrefix(v, t+"-")
}

// versionBase parses the leading X.Y.Z of a version string ("1.35.0-1-gabc"
// -> [1 35 0]); ok=false when the front of the string isn't three numbers.
func versionBase(s string) (base [3]int, ok bool) {
	head, _, _ := strings.Cut(s, "-")
	parts := strings.Split(head, ".")
	if len(parts) != 3 {
		return base, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return base, false
		}
		base[i] = n
	}
	return base, true
}

// describeVersion returns `git describe --tags` for dir with the "v" prefix
// stripped (e.g. "1.35.0" at a tag, "1.35.0-2-gabc1234" past one), or "" when
// git/tags are unavailable. Mirrors the Makefile's VERSION derivation.
func describeVersion(dir string) string {
	out, err := exec.Command("git", "-C", dir, "describe", "--tags").Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "v")
}

func isGitClone(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func gitHead(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// gitBehindCount returns how many commits behind its upstream the clone is, or -1 if
// that can't be determined (no upstream / offline). Does a quiet fetch first.
func gitBehindCount(dir string) int {
	_ = exec.Command("git", "-C", dir, "fetch", "--quiet").Run()
	out, err := exec.Command("git", "-C", dir, "rev-list", "--count", "HEAD..@{u}").Output()
	if err != nil {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return -1
	}
	return n
}

// rebuildFromSource recompiles winc from the (just-pulled) source and swaps the new
// binary into place. The running process keeps executing until it exits; the next
// invocation is the new build. Defensive: any failure leaves the old binary intact.
func rebuildFromSource() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if _, err := exec.LookPath("go"); err != nil {
		ui.Warn("Go not found - rebuild manually to apply source changes:")
		ui.Say("    cd %s && go build -o %s ./cmd/winc", paths.InstallDir(), filepath.Base(exe))
		return
	}
	ui.Info("rebuilding winc from updated source...")
	tmp := exe + ".new"
	// Stamp the real version like `make release` does (git describe, "v" stripped)
	// -- an unstamped rebuild keeps version.go's literal, which is only bumped at
	// releases, so `winc -v` after an update would report the wrong version (a
	// clone sat at "1.31.0" through three releases this way). winc-jobdar clones
	// are NEVER stamped: describe reads master's tags (their literal carries the
	// load-bearing "-jobdar.N" suffix the self-update guard keys on).
	ldflags := "-s -w"
	if v := describeVersion(paths.InstallDir()); v != "" && !strings.Contains(Version, "jobdar") {
		ldflags += " -X winc/internal/cli.Version=" + v
	}
	cmd := exec.Command("go", "build", "-ldflags", ldflags, "-o", tmp, "./cmd/winc")
	cmd.Dir = paths.InstallDir()
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		ui.Warn("rebuild failed: %v (run: go build -o %s ./cmd/winc)", err, filepath.Base(exe))
		_ = os.Remove(tmp)
		return
	}
	// Windows can't delete a running .exe, but it CAN rename it aside; Unix replaces in place.
	if runtime.GOOS == "windows" {
		_ = os.Remove(exe + ".old") // clear a prior update's leftover (now unlocked)
		_ = os.Rename(exe, exe+".old")
	}
	if err := os.Rename(tmp, exe); err != nil {
		ui.Warn("built the new binary but couldn't replace the running one: %v", err)
		ui.Say("    move %s -> %s manually", tmp, exe)
		return
	}
	ui.Good("rebuilt winc from source - re-run your command to use the latest version")
}

// cmdReconcile is the hidden `winc reconcile`: bring winc.toml forward for THIS
// binary's version (repair default_model, migrate tool lists, append new
// sections). `winc update` runs it through the freshly installed binary.
func cmdReconcile() int {
	reconcileConfig(platform.DetectHardwareCached())
	return 0
}

// cmdRefreshEngine is the hidden `winc refresh-engine [-y]` that `winc update`
// execs in the just-installed binary, so engine download names (which upstream
// renames) always come from the new code. Same behaviour as the in-process step.
func cmdRefreshEngine(args []string) int {
	yes := false
	for _, a := range args {
		if a == "-y" || a == "--yes" {
			yes = true
		}
	}
	refreshEngine(platform.DetectHardware(), yes) // fresh probe, as the in-process step had
	return 0
}
