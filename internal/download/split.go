package download

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// splitRe matches llama.cpp's split-GGUF naming, <stem>-00001-of-00002.gguf --
// how big quants ship on HuggingFace once a file passes the hub's comfortable
// single-file size (Unsloth splits every Qwen4-35B-A3B quant, 2026-12).
var splitRe = regexp.MustCompile(`^(.*)-(\d{5})-of-(\d{5})\.gguf$`)

// SplitParts returns the repo path of every part when file names the FIRST
// part of a split GGUF (".../<stem>-00001-of-0000N.gguf"), else nil. A later
// part (00002-of-...) is not a download target on its own and returns nil.
func SplitParts(file string) []string {
	dir, base := filepath.Dir(filepath.ToSlash(file)), filepath.Base(filepath.ToSlash(file))
	m := splitRe.FindStringSubmatch(base)
	if m == nil || m[2] != "00001" {
		return nil
	}
	n, err := strconv.Atoi(m[3])
	if err != nil || n < 2 {
		return nil
	}
	parts := make([]string, n)
	for i := range parts {
		p := fmt.Sprintf("%s-%05d-of-%05d.gguf", m[1], i+1, n)
		if dir != "." {
			p = dir + "/" + p
		}
		parts[i] = p
	}
	return parts
}

// mergedName is the single-file name for a split GGUF: the stem without the
// -00001-of-0000N suffix ("Qwen4-35B-A3B-UD-Q4_K_M.gguf").
func mergedName(base string) string {
	if m := splitRe.FindStringSubmatch(base); m != nil {
		return m[1] + ".gguf"
	}
	return base
}

// MergeSplit joins a split GGUF into one file: (first part's path, output
// path). The cli wires it to the engine's own llama-gguf-split (this package
// can't import the engine, which imports it). nil = no merger available.
var MergeSplit func(first, out string) error

// splitDirName holds the parts while a split GGUF downloads: a hidden subdir
// of the models dir, so no model scan ever lists a half-downloaded part.
const splitDirName = ".split"

// hfDownloadSplit fetches every part of a split GGUF (each one resumable and
// sha256-verified exactly like a single-file model) into <destDir>/.split, then
// joins them into <destDir>/<saveAs> with MergeSplit and removes the parts.
// One merged file means every other code path -- size, GGUF metadata, tensor
// walks for expert packing, MTP/projector pairing, `winc -r` -- sees an
// ordinary model. A failed merge keeps the parts, so the retry only re-merges.
func hfDownloadSplit(repo string, parts []string, destDir, saveAs, token string) (string, error) {
	dest := filepath.Join(destDir, filepath.Base(saveAs))
	if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
		return dest, nil
	}
	partsDir := filepath.Join(destDir, splitDirName)
	local := make([]string, len(parts))
	var total int64
	for i, p := range parts {
		fmt.Printf("  part %d of %d\n", i+1, len(parts))
		got, err := hfDownloadOne(repo, p, partsDir, filepath.Base(p), token)
		if err != nil {
			return "", fmt.Errorf("part %d of %d: %w", i+1, len(parts), err)
		}
		local[i] = got
		if fi, err := os.Stat(got); err == nil {
			total += fi.Size()
		}
	}
	if MergeSplit == nil {
		return "", fmt.Errorf("%s ships in %d parts and no GGUF merger is available - the parts are kept in %s", filepath.Base(dest), len(parts), partsDir)
	}
	tmp := dest + ".merging" // not *.gguf: no scan picks up a half-written merge
	_ = os.Remove(tmp)
	fmt.Printf("  joining %d parts into %s ... ", len(parts), filepath.Base(dest))
	if err := MergeSplit(local[0], tmp); err != nil {
		fmt.Println("FAILED")
		_ = os.Remove(tmp)
		return "", fmt.Errorf("joining the parts failed: %w (the parts are kept in %s - re-run to retry the join)", err, partsDir)
	}
	// The merged file carries every tensor byte of every part; only the
	// later parts' small headers drop out. Anything much shorter is a
	// truncated merge (disk full mid-write), never a model.
	fi, err := os.Stat(tmp)
	if err != nil || fi.Size() < total-64<<20 || !ValidGGUF(tmp) {
		fmt.Println("FAILED")
		_ = os.Remove(tmp)
		return "", fmt.Errorf("the joined file is incomplete (%d of ~%d bytes) - check free disk space (a join needs room for the parts AND the joined file); the parts are kept in %s", sizeOf(fi), total, partsDir)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	fmt.Println("ok")
	for _, p := range local {
		_ = os.Remove(p)
	}
	_ = os.Remove(partsDir) // only succeeds when empty -- never touches anything else in it
	return dest, nil
}

func sizeOf(fi os.FileInfo) int64 {
	if fi == nil {
		return 0
	}
	return fi.Size()
}
