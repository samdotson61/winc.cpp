package download

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSplitParts(t *testing.T) {
	got := SplitParts("UD-Q4_K_M/Qwen4-35B-A3B-UD-Q4_K_M-00001-of-00002.gguf")
	want := []string{
		"UD-Q4_K_M/Qwen4-35B-A3B-UD-Q4_K_M-00001-of-00002.gguf",
		"UD-Q4_K_M/Qwen4-35B-A3B-UD-Q4_K_M-00002-of-00002.gguf",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitParts = %v, want %v", got, want)
	}
	if p := SplitParts("Qwen4-35B-A3B-Q8_0-00001-of-00003.gguf"); len(p) != 3 || p[2] != "Qwen4-35B-A3B-Q8_0-00003-of-00003.gguf" {
		t.Fatalf("root-level 3-part split: %v", p)
	}
	for _, f := range []string{
		"Qwen3.5-4B-Q4_K_M.gguf",                                // ordinary model
		"UD-Q4_K_M/Qwen4-35B-A3B-UD-Q4_K_M-00002-of-00002.gguf", // a later part is not a target
		"x-00001-of-00001.gguf",                                 // a 1-part "split" is just a file
		"mmproj-F16.gguf",
	} {
		if p := SplitParts(f); p != nil {
			t.Errorf("SplitParts(%q) = %v, want nil", f, p)
		}
	}
	if n := mergedName("Qwen4-35B-A3B-UD-Q4_K_M-00001-of-00002.gguf"); n != "Qwen4-35B-A3B-UD-Q4_K_M.gguf" {
		t.Errorf("mergedName = %q", n)
	}
	if n := mergedName("Qwen3.5-4B-Q4_K_M.gguf"); n != "Qwen3.5-4B-Q4_K_M.gguf" {
		t.Errorf("mergedName on a plain file = %q", n)
	}
}

// splitServer serves a fake HF repo holding a 2-part split GGUF (bytes at
// /resolve/main/, git-lfs pointers at /raw/main/) and counts part fetches.
func splitServer(t *testing.T, parts map[string]string, hits map[string]int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for name, body := range parts {
		name, body := name, body
		mux.HandleFunc("/org/repo/resolve/main/q/"+name, func(w http.ResponseWriter, r *http.Request) {
			hits[name]++
			fmt.Fprint(w, body)
		})
		mux.HandleFunc("/org/repo/raw/main/q/"+name, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, lfsPointerFor(body))
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// catMerge stands in for llama-gguf-split --merge: it concatenates the parts
// (the real merger drops the later parts' headers; byte-exactness is the
// engine tool's job, the plumbing around it is what this test pins).
func catMerge(t *testing.T, calls *int) func(first, out string) error {
	return func(first, out string) error {
		*calls++
		dir := filepath.Dir(first)
		var all []byte
		for _, n := range []string{"m-00001-of-00002.gguf", "m-00002-of-00002.gguf"} {
			b, err := os.ReadFile(filepath.Join(dir, n))
			if err != nil {
				return err
			}
			all = append(all, b...)
		}
		return os.WriteFile(out, all, 0o644)
	}
}

// A catalogue split model downloads every part (each sha256-verified), lands
// as ONE file under the save name, removes the parts, and a second run is a
// no-op (idempotent: no fetch, no merge).
func TestHFDownloadSplitJoinsParts(t *testing.T) {
	p1, p2 := "GGUF"+strings.Repeat("a", 100), "GGUF"+strings.Repeat("b", 50)
	hits := map[string]int{}
	srv := splitServer(t, map[string]string{"m-00001-of-00002.gguf": p1, "m-00002-of-00002.gguf": p2}, hits)
	t.Setenv("HF_ENDPOINT", srv.URL)
	calls := 0
	old := MergeSplit
	MergeSplit = catMerge(t, &calls)
	t.Cleanup(func() { MergeSplit = old })

	dir := t.TempDir()
	dest, err := HFDownloadAs("org/repo", "q/m-00001-of-00002.gguf", dir, "M-joined.gguf", "")
	if err != nil {
		t.Fatalf("HFDownloadAs: %v", err)
	}
	if filepath.Base(dest) != "M-joined.gguf" {
		t.Fatalf("dest = %s, want the catalogue save name", dest)
	}
	if b, _ := os.ReadFile(dest); string(b) != p1+p2 {
		t.Fatalf("joined content wrong (%d bytes)", len(b))
	}
	if _, err := os.Stat(filepath.Join(dir, splitDirName)); !os.IsNotExist(err) {
		t.Fatalf("parts dir should be gone after a good join (err=%v)", err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Fatalf("models dir should hold only the joined file, has %d entries", len(ents))
	}
	if _, err := HFDownloadAs("org/repo", "q/m-00001-of-00002.gguf", dir, "M-joined.gguf", ""); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if calls != 1 || hits["m-00001-of-00002.gguf"] != 1 || hits["m-00002-of-00002.gguf"] != 1 {
		t.Fatalf("second run must be a no-op: merges=%d hits=%v", calls, hits)
	}
}

// A failed join keeps the verified parts (the retry only re-joins, never
// re-downloads 35 GB) and leaves no half-written file behind.
func TestHFDownloadSplitFailedMergeKeepsParts(t *testing.T) {
	p1, p2 := "GGUF"+strings.Repeat("a", 100), "GGUF"+strings.Repeat("b", 50)
	hits := map[string]int{}
	srv := splitServer(t, map[string]string{"m-00001-of-00002.gguf": p1, "m-00002-of-00002.gguf": p2}, hits)
	t.Setenv("HF_ENDPOINT", srv.URL)
	old := MergeSplit
	t.Cleanup(func() { MergeSplit = old })
	MergeSplit = func(first, out string) error {
		_ = os.WriteFile(out, []byte("GGUF-partial"), 0o644)
		return fmt.Errorf("disk full")
	}

	dir := t.TempDir()
	if _, err := HFDownloadAs("org/repo", "q/m-00001-of-00002.gguf", dir, "M.gguf", ""); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("want the merger's error, got %v", err)
	}
	for _, n := range []string{"M.gguf", "M.gguf.merging"} {
		if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Errorf("%s must not exist after a failed join", n)
		}
	}
	for _, n := range []string{"m-00001-of-00002.gguf", "m-00002-of-00002.gguf"} {
		if _, err := os.Stat(filepath.Join(dir, splitDirName, n)); err != nil {
			t.Errorf("part %s must be kept for the retry: %v", n, err)
		}
	}

	// The retry joins from the kept parts without fetching them again.
	calls := 0
	MergeSplit = catMerge(t, &calls)
	if _, err := HFDownloadAs("org/repo", "q/m-00001-of-00002.gguf", dir, "M.gguf", ""); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if calls != 1 || hits["m-00001-of-00002.gguf"] != 1 || hits["m-00002-of-00002.gguf"] != 1 {
		t.Fatalf("retry must re-join only: merges=%d hits=%v", calls, hits)
	}
}

// A join that comes out short (the disk filled mid-write but the tool exited
// 0) is caught by the size check, never renamed into place as a model.
func TestHFDownloadSplitShortMergeRejected(t *testing.T) {
	big := "GGUF" + strings.Repeat("a", 70<<20) // > the 64 MB header allowance
	hits := map[string]int{}
	srv := splitServer(t, map[string]string{"m-00001-of-00002.gguf": big, "m-00002-of-00002.gguf": "GGUFb"}, hits)
	t.Setenv("HF_ENDPOINT", srv.URL)
	old := MergeSplit
	t.Cleanup(func() { MergeSplit = old })
	MergeSplit = func(first, out string) error { return os.WriteFile(out, []byte("GGUF-short"), 0o644) }

	dir := t.TempDir()
	if _, err := HFDownloadAs("org/repo", "q/m-00001-of-00002.gguf", dir, "M.gguf", ""); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("want an incomplete-join error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "M.gguf")); !os.IsNotExist(err) {
		t.Fatal("a short join must never land as the model")
	}
}

// A raw `winc -d <repo> <part-1>` (no catalogue save name) lands under the
// stem's name, not the part-1 name.
func TestHFDownloadSplitRawNamesByStem(t *testing.T) {
	p1, p2 := "GGUF"+strings.Repeat("a", 10), "GGUF"+strings.Repeat("b", 10)
	srv := splitServer(t, map[string]string{"m-00001-of-00002.gguf": p1, "m-00002-of-00002.gguf": p2}, map[string]int{})
	t.Setenv("HF_ENDPOINT", srv.URL)
	calls := 0
	old := MergeSplit
	MergeSplit = catMerge(t, &calls)
	t.Cleanup(func() { MergeSplit = old })

	dest, err := HFDownload("org/repo", "q/m-00001-of-00002.gguf", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dest) != "m.gguf" {
		t.Fatalf("raw split download saved as %s, want m.gguf", filepath.Base(dest))
	}
}
