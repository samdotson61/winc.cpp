package engine

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
)

// extractFlat unpacks an archive, writing every regular file into destDir by its
// base name. Engine archives ship llama-server + shared libs that all belong in
// one directory, so flattening is correct and keeps them side by side.
func extractFlat(archivePath, destDir, kind string) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	if kind == "zip" {
		return extractZipFlat(archivePath, destDir)
	}
	return extractTarGzFlat(archivePath, destDir)
}

func writeFlat(destDir, name string, r io.Reader, mode os.FileMode) error {
	base := filepath.Base(name)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return nil
	}
	out := filepath.Join(destDir, base)
	// Write to a temp file and rename over the target - never truncate in place.
	// On macOS, rewriting a Mach-O (binary or dylib) that a running process still
	// maps leaves the kernel's cached code signature attached to that vnode, and
	// every NEW process that loads the rewritten file is SIGKILLed (rc 137, no
	// output) even though codesign -v passes. That is how `winc update -y` with
	// `winc serve` still running left a llama-server that died on --version, so
	// the next launch called the backend incompatible and deleted it. A rename
	// gives the new file a fresh vnode; the running process keeps the old one.
	tmp, err := os.CreateTemp(destDir, "."+base+".winc-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err = io.Copy(tmp, r); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err = tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err = os.Chmod(tmpName, mode.Perm()|0o644); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err = os.Rename(tmpName, out); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func extractZipFlat(src, destDir string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFlat(destDir, f.Name, rc, f.Mode())
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func extractTarGzFlat(src, destDir string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeReg:
			if err := writeFlat(destDir, h.Name, tr, os.FileMode(h.Mode)); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			// Recreate (flattened) so versioned .so/.dylib symlinks like
			// libfoo.so.0 -> libfoo.so.0.1.2 resolve next to the binary.
			link := filepath.Join(destDir, filepath.Base(h.Name))
			_ = os.Remove(link)
			_ = os.Symlink(filepath.Base(h.Linkname), link)
		}
	}
	return nil
}
