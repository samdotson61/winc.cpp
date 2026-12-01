//go:build !windows

package engine

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func writeTarGz(t *testing.T, path, name, body string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "pkg/" + name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	f.Close()
}

// TestExtractReplacesNotTruncates: re-extracting over an existing file must put a
// NEW file (new inode) in place, never rewrite the old one. On macOS an in-place
// rewrite of a Mach-O still mapped by a running llama-server gets every new
// process that loads it SIGKILLed (the v1.49.1 update bug).
func TestExtractReplacesNotTruncates(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "bin")
	arc1, arc2 := filepath.Join(dir, "a.tar.gz"), filepath.Join(dir, "b.tar.gz")
	writeTarGz(t, arc1, "llama-server", "old")
	writeTarGz(t, arc2, "llama-server", "new-build")
	if err := extractFlat(arc1, dest, "tar.gz"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dest, "llama-server")
	held, err := os.Open(p) // stands in for the running process's mapping
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	before, _ := held.Stat()
	if err := extractFlat(arc2, dest, "tar.gz"); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if before.Sys().(*syscall.Stat_t).Ino == after.Sys().(*syscall.Stat_t).Ino {
		t.Fatal("re-extract rewrote the existing inode in place; must write a temp file and rename")
	}
	if b, _ := os.ReadFile(p); string(b) != "new-build" {
		t.Fatalf("content = %q", b)
	}
	if after.Mode().Perm()&0o100 == 0 {
		t.Fatalf("executable bit lost: %v", after.Mode())
	}
	old := make([]byte, 3)
	if _, err := held.ReadAt(old, 0); err != nil || string(old) != "old" {
		t.Fatalf("held handle should still see the old file, got %q %v", old, err)
	}
	ents, _ := os.ReadDir(dest)
	for _, e := range ents {
		if strings.Contains(e.Name(), ".winc-tmp-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}
