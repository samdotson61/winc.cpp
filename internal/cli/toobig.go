package cli

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"winc/internal/catalog"
	"winc/internal/engine"
	"winc/internal/platform"
	"winc/internal/ui"
)

// forceTooBig is --force on -d / -s / serve: skip the too-big-for-this-machine
// check (someone who raised macOS's GPU memory limit, or wants to try anyway).
var forceTooBig bool

// tooBigHere reports whether a model of modelMB (MiB) exceeds what this machine
// can hold at all (platform.Hardware.HoldMB). Unknown sizes or memory are never
// judged.
func tooBigHere(hw platform.Hardware, modelMB int) bool {
	hold := hw.HoldMB()
	return hold > 0 && modelMB > 0 && modelMB > hold
}

func gbStr(mb int) string { return fmt.Sprintf("%.1f GB", float64(mb)/1024) }

// catalogSizeMiB converts a catalogue size string to MiB. The catalogue lists
// sizes the way HuggingFace does -- decimal GB ("35.2 GB" = 35.2e9 bytes) -- so
// this is ~7% smaller than sizeStrToMB's x1024, and compares like for like with
// engine.FileMB and the RAM/VRAM totals (all MiB). 0 = unknown ("?" for custom
// models).
func catalogSizeMiB(s string) int {
	s = strings.TrimSpace(strings.ToUpper(s))
	mult := 1e9
	switch {
	case strings.HasSuffix(s, "GB"):
		s = strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "MB"):
		s, mult = strings.TrimSuffix(s, "MB"), 1e6
	default:
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int(v * mult / (1 << 20))
}

// tooBigLaunch refuses a launch whose model can't fit this machine. Refusing is
// not just politeness: a load that fails at every context size makes
// startLlamaFitting blame the BACKEND -- it deletes the engine and fetches the
// next one (metal -> cpu, cuda -> vulkan -> cpu), so one oversize model would
// leave a Mac on the CPU build. --force skips the check.
func tooBigLaunch(hw platform.Hardware, modelPath string) bool {
	return tooBigLaunchMB(hw, filepath.Base(modelPath), engine.FileMB(modelPath))
}

func tooBigLaunchMB(hw platform.Hardware, name string, mb int) bool {
	if forceTooBig || !tooBigHere(hw, mb) {
		return false
	}
	ui.Err("%s is %s - more than this machine can hold (about %s: %s)", name, gbStr(mb), gbStr(hw.HoldMB()), hw.HoldWhy())
	ui.Say("  it can't load here, and a load that fails at every size makes winc swap the engine out as incompatible")
	ui.Say("  pick a smaller model ('winc ls'), or launch anyway with --force")
	return true
}

// tooBigDownloadOK decides whether a catalogue download goes ahead on a machine
// that can't hold the model: a warning and a default-No question when someone
// is at the keyboard, a refusal from scripts (-y answers the head/projector
// offers, not this) -- --force skips the check. Unknown sizes always proceed.
func tooBigDownloadOK(hw platform.Hardware, m *catalog.Model) bool {
	if m == nil || forceTooBig {
		return true
	}
	mb := catalogSizeMiB(m.Size)
	if !tooBigHere(hw, mb) {
		return true
	}
	ui.Warn("%s is %s - more than this machine can hold (about %s: %s)", m.Alias, m.Size, gbStr(hw.HoldMB()), hw.HoldWhy())
	ui.Say("  it would download but not run here; 'winc ls' lists smaller models")
	if !ui.Interactive() {
		ui.Say("  not downloading from a non-interactive run - add --force to download it anyway")
		return false
	}
	return ui.Confirm("Download it anyway?", false)
}
