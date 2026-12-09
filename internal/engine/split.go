package engine

import (
	"fmt"
	"os/exec"
	"strings"
)

// GGUFSplitPath finds llama-gguf-split, which every upstream llama.cpp
// release archive ships next to llama-server. "" when no engine is installed.
func GGUFSplitPath() string { return findIn("llama-gguf-split", searchDirs()...) }

// MergeSplitGGUF joins a split GGUF (first is the -00001-of-0000N part, the
// rest sit beside it) into one file at out, using the engine's own
// llama-gguf-split --merge -- the reference implementation of the format, so
// winc never re-serializes GGUF metadata itself.
func MergeSplitGGUF(first, out string) error {
	bin := GGUFSplitPath()
	if bin == "" {
		return fmt.Errorf("the llama.cpp engine isn't installed yet (its llama-gguf-split joins the parts) - run 'winc update', then download again")
	}
	cmd := exec.Command(bin, "--merge", first, out)
	cmd.Env = mtpProbeEnv(bin) // make co-located shared libs loadable
	b, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s --merge: %v: %s", "llama-gguf-split", err, lastLines(string(b), 3))
	}
	return nil
}

// lastLines keeps an error message to the tool's final few output lines.
func lastLines(s string, n int) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	return strings.Join(ls, " | ")
}

// EngineTooOld reports whether the llama-server at bin is older than the
// build a model needs (min > 0). An unreadable build (0) is not judged: a
// custom or source-built engine gets the benefit of the doubt.
func EngineTooOld(bin string, min int) (have int, old bool) {
	if min <= 0 {
		return 0, false
	}
	have = buildNumber(LlamaTagOf(bin))
	return have, have > 0 && have < min
}

// InstalledEngineTooOld is EngineTooOld for the installed llama-server
// (one probe per process). No engine installed = not judged.
func InstalledEngineTooOld(min int) (have int, old bool) {
	if min <= 0 {
		return 0, false
	}
	have = installedBuild()
	return have, have > 0 && have < min
}
