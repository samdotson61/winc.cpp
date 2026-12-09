package engine

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// llama-swap v280's archive ships its changelog Go package beside the binary;
// flattened into bin/ of a winc clone it breaks `go vet ./...`. Extraction keeps
// every runtime file and drops only Go source / module files, and the engine
// refresh clears any an older extraction left behind.
func TestExtractSkipsGoSource(t *testing.T) {
	dir := t.TempDir()
	arc := filepath.Join(dir, "llama-swap_280_windows_amd64.zip")
	f, err := os.Create(arc)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, n := range []string{"llama-swap.exe", "LICENSE.md", "changelog/changelog.go", "changelog/changelog_test.go", "changelog/v280.md", "go.mod"} {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte("x"))
	}
	zw.Close()
	f.Close()

	bin := filepath.Join(dir, "bin")
	if err := extractFlat(arc, bin, "zip"); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{"llama-swap.exe", "LICENSE.md", "v280.md"} {
		if _, err := os.Stat(filepath.Join(bin, keep)); err != nil {
			t.Errorf("%s must be extracted: %v", keep, err)
		}
	}
	for _, drop := range []string{"changelog.go", "changelog_test.go", "go.mod"} {
		if _, err := os.Stat(filepath.Join(bin, drop)); !os.IsNotExist(err) {
			t.Errorf("%s must not land in bin/", drop)
		}
	}

	// Cleanup of an older extraction: only Go files go.
	for _, n := range []string{"changelog.go", "changelog_test.go"} {
		os.WriteFile(filepath.Join(bin, n), []byte("package changelog"), 0o644)
	}
	removeStrayGoSource(bin)
	if _, err := os.Stat(filepath.Join(bin, "changelog_test.go")); !os.IsNotExist(err) {
		t.Error("stray Go source must be removed")
	}
	if _, err := os.Stat(filepath.Join(bin, "llama-swap.exe")); err != nil {
		t.Error("removeStrayGoSource must touch nothing but Go files")
	}
}
