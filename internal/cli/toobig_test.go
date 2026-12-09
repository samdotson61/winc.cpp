package cli

import (
	"testing"

	"winc/internal/catalog"
	"winc/internal/platform"
	"winc/internal/ui"
)

func TestCatalogSizeMiB(t *testing.T) {
	for in, want := range map[string]int{
		"35.2 GB": 33569, // decimal GB, as HF lists sizes (35,184,586,912 bytes on disk)
		"13.7 GB": 13065,
		"900 MB":  858,
		"?":       0,
		"":        0,
		"x GB":    0,
	} {
		if got := catalogSizeMiB(in); got != want {
			t.Errorf("catalogSizeMiB(%q) = %d, want %d", in, got, want)
		}
	}
}

var (
	mac16 = platform.Hardware{RAMMB: 16384, GPUVendor: "apple", Unified: true}
	mac24 = platform.Hardware{RAMMB: 24576, GPUVendor: "apple", Unified: true}
	mac48 = platform.Hardware{RAMMB: 49152, GPUVendor: "apple", Unified: true}
	// This PC: 5070 Ti 16 GB + 32 GB RAM -- where qwen4-35b-q4 runs at ~69 tok/s.
	pc5070 = platform.Hardware{RAMMB: 32604, GPUVendor: "nvidia", VRAMMB: 16303}
	pc8x16 = platform.Hardware{RAMMB: 16384, GPUVendor: "nvidia", VRAMMB: 8192}
)

// The check against the real catalogue sizes and measured machines: it must
// stop what can't run (Qwen 4 on a 24 GB Mac -- the case that started it) and
// never what demonstrably does (Qwen 4 on this PC; LFM / the 35B IQ3 / Swift
// Q3 resident on the 24 GB M4 Pro, Oct 29).
func TestTooBigHereCatalogue(t *testing.T) {
	cat := catalog.Load(nil)
	size := func(alias string) int {
		m := cat.Find(alias)
		if m == nil {
			t.Fatalf("catalogue lost %s", alias)
		}
		return catalogSizeMiB(m.Size)
	}
	cases := []struct {
		hw            platform.Hardware
		hwName, alias string
		big           bool
	}{
		{mac24, "24 GB Mac", "qwen4-35b-q4", true},
		{mac48, "48 GB Mac", "qwen4-35b-q4", false}, // borderline per the note, not refused
		{pc5070, "16 GB card + 32 GB RAM", "qwen4-35b-q4", false},
		{pc8x16, "8 GB card + 16 GB RAM", "qwen4-35b-q4", true},
		{mac24, "24 GB Mac", "lfm2.5-24b-a2b", false},
		{mac24, "24 GB Mac", "qwen3.6-35b", false},
		{mac24, "24 GB Mac", "swift-1.5-27b", false},
		{mac24, "24 GB Mac", "swift-1.5-27b-q5", true}, // 20.9 GB > the GPU's ~18 GB share
		{mac16, "16 GB Mac", "qwen3.6-35b", true},
	}
	for _, c := range cases {
		if got := tooBigHere(c.hw, size(c.alias)); got != c.big {
			t.Errorf("%s on a %s: tooBig = %v, want %v", c.alias, c.hwName, got, c.big)
		}
	}
	if tooBigHere(platform.Hardware{}, 999999) {
		t.Error("unknown memory must never be judged")
	}
	if tooBigHere(mac24, 0) {
		t.Error("unknown model size must never be judged")
	}
}

// winc must never RECOMMEND a model its own check would then refuse.
func TestRecommendedModelIsNeverTooBig(t *testing.T) {
	cat := catalog.Load(nil)
	var machines []platform.Hardware
	for _, ram := range []int{8, 16, 24, 32, 36, 48, 64, 96, 128} {
		machines = append(machines, platform.Hardware{RAMMB: ram * 1024, GPUVendor: "apple", Unified: true})
		machines = append(machines, platform.Hardware{RAMMB: ram * 1024, GPUVendor: "none"})
		for _, vram := range []int{4, 6, 8, 12, 16, 24, 32, 48} {
			machines = append(machines, platform.Hardware{RAMMB: ram * 1024, GPUVendor: "nvidia", VRAMMB: vram * 1024})
		}
	}
	for _, hw := range machines {
		m := recommendModel(cat, hw.MemoryBudgetMB())
		if m == nil {
			continue
		}
		if tooBigHere(hw, catalogSizeMiB(m.Size)) {
			t.Errorf("RAM %d MB / VRAM %d MB / unified %v: recommends %s (%s) but HoldMB is %d",
				hw.RAMMB, hw.VRAMMB, hw.Unified, m.Alias, m.Size, hw.HoldMB())
		}
	}
}

func TestTooBigDownloadAndLaunch(t *testing.T) {
	if ui.Interactive() {
		t.Skip("stdin is a terminal; the non-interactive refusal path can't be exercised")
	}
	cat := catalog.Load(nil)
	q4 := cat.Find("qwen4-35b-q4")
	t.Cleanup(func() { forceTooBig = false })

	forceTooBig = false
	if tooBigDownloadOK(mac24, q4) {
		t.Error("non-interactive download of Qwen 4 on a 24 GB Mac must be refused")
	}
	if !tooBigDownloadOK(pc5070, q4) {
		t.Error("Qwen 4 on the 16 GB + 32 GB PC must download")
	}
	if !tooBigDownloadOK(mac24, &catalog.Model{Alias: "custom", Size: "?"}) {
		t.Error("an unknown size must never block a download")
	}
	if !tooBigLaunchMB(mac24, "Qwen4-35B-A3B-UD-Q4_K_M.gguf", 33554) {
		t.Error("launching Qwen 4 on a 24 GB Mac must be refused")
	}
	if tooBigLaunchMB(pc5070, "Qwen4-35B-A3B-UD-Q4_K_M.gguf", 33554) {
		t.Error("launching Qwen 4 on the 16 GB + 32 GB PC must proceed")
	}

	forceTooBig = true
	if !tooBigDownloadOK(mac24, q4) || tooBigLaunchMB(mac24, "Qwen4-35B-A3B-UD-Q4_K_M.gguf", 33554) {
		t.Error("--force must skip both checks")
	}
}
