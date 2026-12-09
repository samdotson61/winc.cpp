package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledEngineTooOld(t *testing.T) {
	old := installedBuild
	t.Cleanup(func() { installedBuild = old })

	installedBuild = func() int { return 11960 }
	if have, tooOld := InstalledEngineTooOld(12969); !tooOld || have != 11960 {
		t.Errorf("b11960 vs min 12969: have=%d old=%v, want 11960 true", have, tooOld)
	}
	if _, tooOld := InstalledEngineTooOld(0); tooOld {
		t.Error("min 0 means no minimum")
	}
	installedBuild = func() int { return 13099 }
	if _, tooOld := InstalledEngineTooOld(12969); tooOld {
		t.Error("b13099 satisfies min 12969")
	}
	installedBuild = func() int { return 12969 }
	if _, tooOld := InstalledEngineTooOld(12969); tooOld {
		t.Error("the minimum build itself satisfies the minimum")
	}
	// No engine / unreadable version: not judged (a source build gets the benefit of the doubt).
	installedBuild = func() int { return 0 }
	if _, tooOld := InstalledEngineTooOld(12969); tooOld {
		t.Error("an unreadable build must not be refused")
	}
}

// Qwen 4's projector "Qwen4-35B-A3B-mmproj.gguf" pairs with
// "Qwen4-35B-A3B-UD-Q4_K_M.gguf" by family prefix -- and not with a Qwen3.6
// model in the same folder, nor Qwen3.6's projector with it.
func TestQwen4ProjectorPairing(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{
		"Qwen4-35B-A3B-UD-Q4_K_M.gguf", "Qwen4-35B-A3B-mmproj.gguf",
		"Qwen3.6-35B-A3B-MTP-UD-Q4_K_M.gguf", "Qwen3.6-35B-mmproj.gguf",
	} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("GGUF"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := filepath.Base(mmprojFor(filepath.Join(dir, "Qwen4-35B-A3B-UD-Q4_K_M.gguf"))); got != "Qwen4-35B-A3B-mmproj.gguf" {
		t.Errorf("mmprojFor(qwen4) = %q", got)
	}
	if got := filepath.Base(mmprojFor(filepath.Join(dir, "Qwen3.6-35B-A3B-MTP-UD-Q4_K_M.gguf"))); got != "Qwen3.6-35B-mmproj.gguf" {
		t.Errorf("mmprojFor(qwen3.6) = %q", got)
	}
}
