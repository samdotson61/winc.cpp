package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"winc/internal/catalog"
	"winc/internal/config"
	"winc/internal/engine"
	"winc/internal/paths"
	"winc/internal/platform"
	"winc/internal/server"
	"winc/internal/ui"
)

// waitVRAMFree gives the driver a moment to finish releasing a just-stopped
// server's VRAM before the next big allocation: process exit is NOT memory
// release, and a relaunch that jumps straight to a large context lands on a
// half-drained card and OOMs (observed live: the same config failed immediately
// after a stop and loaded fine seconds later). Polls until enough is free for
// the model + runtime or the timeout passes; non-NVIDIA probes (no per-GPU
// data) return immediately, as does a machine that simply doesn't have the
// VRAM (partial offload is a legitimate state, not a wait condition).
func waitVRAMFree(neededMB int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	lastFree := -1
	for time.Now().Before(deadline) {
		gpus := platform.ProbeGPUFree() // memory snapshot only -- not a full re-detection per poll
		if len(gpus) == 0 {
			return
		}
		free, total := 0, 0
		for _, g := range gpus {
			free += g.FreeMB
			total += g.TotalMB
		}
		need := neededMB
		if need > total-512 {
			need = total - 512 // bigger than the cards -> partial offload; don't wait for the impossible
		}
		// Clearly clean cards: go immediately. Otherwise wait for the drain to
		// STABILIZE, not just cross the total -- the forced multi-GPU split follows
		// the free-VRAM ratio at launch, and a mid-drain snapshot skews it so one
		// card gets overpacked even when the total looks sufficient.
		if free >= need+4096 {
			return
		}
		if free >= need && lastFree >= 0 && free-lastFree < 256 {
			return
		}
		lastFree = free
		time.Sleep(2 * time.Second)
	}
}

// tryContextOnce launches llama-server at exactly one context size. Returns nil
// when it doesn't come up -- or when it comes up but the placement gate finds it
// isn't actually GPU-resident (the caller steps down exactly as for a failed
// load). lastResort marks a load that must never be rejected outright (the
// ladder's floor rung, or a reload of a rung that already passed): gate failures
// there warn loudly and accept, so the gate can never block a launch. gated says
// the USER's sizing was auto -- it must be computed against the original config
// by the top of the launch, because the ladder/probe/memo paths derive configs
// with the context or cache type PINNED for the attempt (those pins are still
// winc-chosen sizing, not user settings, and skipping the gate for them is what
// let a sysmem-paged 98304 probe rung get recorded as measured-good).
//
// A failure under the bandwidth-weighted tensor split is retried ONCE under the
// engine's default placement before it counts: the split is an optimization and
// must never cost a rung (observed live: a window that fit under the balanced
// default OOM'd under the packed split, and the launch fell through to a spill
// it didn't need).
func tryContextOnce(cfg *config.Config, hw platform.Hardware, modelPath, serverBin string, port int, serverURL, logPath string, ctx int, noMTP, lastResort, gated bool) *server.Proc {
	proc := tryContextAttempt(cfg, hw, modelPath, serverBin, port, serverURL, logPath, ctx, noMTP, lastResort, gated)
	if proc != nil || cfg.Performance.NoTensorSplit {
		return proc
	}
	mb := engine.FileMB(modelPath)
	ct := engine.EffectiveCacheType(cfg, hw, modelPath, mb, engine.WillOffloadExperts(cfg, hw, modelPath))
	if !engine.ForcedFullGPU(cfg, hw, modelPath) || engine.TensorSplitArgs(cfg, hw, modelPath, mb, ctx, ct) == nil {
		return nil // no split was in play -- the failure is real
	}
	ui.Dim("the %d-token window failed under the bandwidth split - retrying with the engine's default placement...", ctx)
	ns := *cfg
	ns.Performance.NoTensorSplit = true
	return tryContextAttempt(&ns, hw, modelPath, serverBin, port, serverURL, logPath, ctx, noMTP, lastResort, gated)
}

func tryContextAttempt(cfg *config.Config, hw platform.Hardware, modelPath, serverBin string, port int, serverURL, logPath string, ctx int, noMTP, lastResort, gated bool) *server.Proc {
	// The expected RESIDENT weight set: the whole model, minus any FFN blocks
	// the spill placement deliberately parks in RAM, and minus a per-layer
	// input-embedding table, which the engine always keeps in host memory.
	residentMB := engine.FileMB(modelPath) - engine.FFNSpillMB(modelPath, cfg.Performance.FFNSpill) -
		engine.MoEPackSpillMB(cfg, hw, modelPath, engine.FileMB(modelPath), ctx) - // packed MoE: CPU-side experts aren't expected resident
		engine.HostInputMB(modelPath)
	waitVRAMFree(residentMB+2048, 20*time.Second)
	// The gate covers exactly the loads where winc pins -ngl 99 because the model
	// SHOULD fit: those are the ones the driver can silently satisfy from shared
	// system memory when the pin turns out to be over budget. Explicit user
	// settings run as written.
	gate := gated && engine.ForcedFullGPUCtx(cfg, hw, modelPath, ctx)
	if n, spill, ok := engine.MoEPackPlan(cfg, hw, modelPath, engine.FileMB(modelPath), ctx); ok {
		_, layers := engine.MoEExpertStats(modelPath)
		ui.Info("MoE experts: packing %d/%d layers on GPU, %d layers (~%d MB) in RAM (--n-cpu-moe %d)", layers-n, layers, n, spill, n)
	}
	preFree := 0
	if gate {
		for _, g := range platform.ProbeGPUFree() {
			preFree += g.FreeMB
		}
	}
	args := engine.ServerArgs(cfg, hw, modelPath, port, "", ctx)
	args = append(args, engine.LogVerbosityArgs(serverBin)...) // load/placement lines into llama-server.log
	warnMTPYieldsToVision(cfg, modelPath, noMTP)
	// Speculative decoding: draft-mtp (when the model has heads and !noMTP)
	// composed with the model-free ngram-simple drafter into ONE --spec-type.
	args = append(args, engine.SpecArgs(cfg, hw, modelPath, serverBin, !noMTP)...)
	lastBench = benchResult{}
	proc, err := server.Start(serverBin, args, logPath)
	if err != nil {
		return nil
	}
	if !server.WaitReady(serverURL, "/health", 240*time.Second, proc.Dead) {
		proc.Stop() // didn't fit / failed
		return nil
	}
	if gate {
		ok := verifyOnGPU(serverURL, modelPath, ctx, preFree, residentMB, lastResort)
		lastBench.tried = true
		if !ok {
			proc.Stop()
			return nil
		}
	}
	return proc
}

// rungWorthTrying consults the engine's fit calculator (seconds, metadata only)
// before paying a weight upload for a rung. Rungs the calculator says need CPU
// spill are skipped outright. For MTP models -- whose draft context the
// calculator cannot see (~2 GB at large windows: its own cache plus compute
// buffers) -- the full-fit verdict must hold `margin` rungs higher: 2 for cold
// standalone ladder loads, 1 for probe rungs (which load right after a smaller
// server stopped, a measurably friendlier VRAM state). These margins reproduce
// every measured outcome on real hardware. The floor rung, partial-fit models,
// unified memory, and a missing tool always return true: the attempt itself
// remains the ground truth.
func rungWorthTrying(cfg *config.Config, hw platform.Hardware, modelPath string, ctx, margin int, isFloor bool) bool {
	if isFloor || hw.Unified || len(hw.GPUs) == 0 {
		return true
	}
	mb := engine.FileMB(modelPath)
	if mb <= 0 || engine.WillOffloadExperts(cfg, hw, modelPath) {
		return true
	}
	// The oracle's verdict is "can this stay FULLY on GPU" -- only meaningful for
	// loads winc will pin there. A partial fit (tiny card, model near the card's
	// size) is SUPPOSED to spill layers; vetoing its rungs for not being fully
	// resident drove 4 GB cards down to unusable windows. The attempt itself is
	// the ground truth, and a failed small-model load costs seconds, not minutes.
	if !engine.ForcedFullGPU(cfg, hw, modelPath) {
		return true
	}
	ct := engine.EffectiveCacheType(cfg, hw, modelPath, mb, false)
	probeCtx := ctx
	if engine.MTPActive(cfg, modelPath) {
		for i := 0; i < margin; i++ {
			probeCtx = engine.NextLadderRung(probeCtx)
		}
	}
	full, ok := engine.FitVerdictFull(cfg, modelPath, probeCtx, ct)
	if !ok {
		return true
	}
	if !full {
		ui.Dim("skipping the %d-token window (the engine fit says it can't stay fully on GPU)", ctx)
	}
	return full
}

// tryContextLadder launches llama-server at the most liberal context that fits,
// silently stepping down if a size fails to load. Returns (proc, ctx) or (nil, 0).
func tryContextLadder(cfg *config.Config, hw platform.Hardware, modelPath, serverBin string, port int, serverURL, logPath string, noMTP, gated bool) (*server.Proc, int) {
	target := engine.ResolveContext(cfg, hw, modelPath, engine.FileMB(modelPath), engine.WillOffloadExperts(cfg, hw, modelPath))
	rungs := engine.ContextLadder(target)
	for i, ctx := range rungs {
		last := i == len(rungs)-1
		if !rungWorthTrying(cfg, hw, modelPath, ctx, 2, last) {
			continue
		}
		// Partial fit (dense weights on the card, the window not): park the
		// fewest trailing blocks' FFN weights in RAM and pin everything else --
		// attention + the whole KV cache resident, gate-verified, depth-stable
		// -- BEFORE the engine's unverified whole-layer placement, which was
		// the only thing this launch used to get. MEASURED (Swift 27B Q3_K_M,
		// 16 GB, 98304): 15 -> 8.6 tok/s at 20k depth became 22.9 -> 19.3.
		if k, blocks, ok := engine.PartialFitFFNPlan(cfg, hw, modelPath, ctx); ok && gated {
			nf := *cfg
			nf.Performance.Mtp = "off"
			nf.Performance.FFNSpill = k
			ui.Info("partial fit: trying %d tokens with %d/%d layers' FFN weights in RAM (attention + context stay on GPU)...", ctx, k, blocks)
			if proc := tryContextOnce(&nf, hw, modelPath, serverBin, port, serverURL, logPath, ctx, noMTP, false, gated); proc != nil {
				cfg.Performance.Mtp = "off"
				cfg.Performance.FFNSpill = k
				return proc, ctx
			}
			ui.Dim("the FFN spill at %d tokens didn't hold - trying the engine's own placement...", ctx)
		}
		if proc := tryContextOnce(cfg, hw, modelPath, serverBin, port, serverURL, logPath, ctx, noMTP, last, gated); proc != nil {
			return proc, ctx
		}
	}
	return nil, 0
}

// memoCacheTypeCurrent reports whether a remembered launch's KV cache type is
// one the CURRENT auto policy can produce for this model: the type
// EffectiveCacheType picks today, or the starved-window probe's q4_0. The memo
// fingerprint hashes the configured value ("auto"), not the resolved one, so a
// policy change (v1.48.0: offloaded-MoE experts now take q4_0, not q8_0) would
// otherwise replay the old type forever -- the memo pins the remembered cache
// type on replay. A stale entry misses, re-measures once under the new policy,
// and is rewritten.
func memoCacheTypeCurrent(cfg *config.Config, hw platform.Hardware, modelPath, mct string) bool {
	want := engine.EffectiveCacheType(cfg, hw, modelPath, engine.FileMB(modelPath), engine.WillOffloadExperts(cfg, hw, modelPath))
	return mct == want || mct == starvedKV
}

// placementOf names the placement a config launches with: the FFN spill it
// carries (set by the partial-fit ladder or the bottom-target stage), else
// fully resident. The engine-placement and no-MTP placements are reported by
// the stages that choose them.
func placementOf(cfg *config.Config) string {
	if k := cfg.Performance.FFNSpill; k > 0 {
		return plFFN(k)
	}
	return plGPU
}

// placementNote is the decode report's suffix naming where the weights went,
// so a low number explains itself instead of reading like a slow card: the
// price of each trade is stated next to the speed it bought.
func placementNote(placement, modelPath string) string {
	switch {
	case placement == plSpill:
		return " - layers spilled to RAM by the engine (decode decays as the context fills)"
	case placement == plNoMTP:
		return " - MTP draft off to afford the window"
	case ffnSpillOf(placement) > 0:
		return fmt.Sprintf(" - %d layers' FFN weights in RAM, attention + context on GPU", ffnSpillOf(placement))
	}
	return ""
}

// engineTooOldFor refuses a launch when the catalogue says the model needs a
// newer llama.cpp than bin (min_engine). Refusing beats loading: Qwen 4 shares
// the qwen4exp architecture with Qwen3.8-Flash-Next, so a pre-b12969 engine
// loads the file and then answers with the wrong graph and vocabulary -- the
// silent-engine failure that reads as "the model is bad".
func engineTooOldFor(cfg *config.Config, bin, modelPath string) bool {
	m := catalog.Load(cfg.CustomModels).FindByFile(filepath.Base(modelPath))
	if m == nil {
		return false
	}
	have, old := engine.EngineTooOld(bin, m.MinEngine)
	if !old {
		return false
	}
	ui.Err("%s needs llama.cpp build b%d or newer - the installed engine is b%d", m.Alias, m.MinEngine, have)
	ui.Say("  run 'winc update' to fetch the latest engine, then launch again")
	return true
}

// startLlamaFitting ensures a *working* engine backend and launches it. If the
// installed backend won't run here (e.g. a CUDA build whose PTX the driver is too
// old for), it silently falls back to the next backend (cuda -> vulkan -> cpu),
// re-downloading as needed, then launches at the largest context that fits.
// Returns (proc, loadedCtx) or (nil, 0).
func startLlamaFitting(cfg *config.Config, hw platform.Hardware, modelPath string, port int, serverURL, logPath string) (*server.Proc, int) {
	if w := engine.SlowKVTypeWarning(cfg.Performance.CacheType); w != "" {
		ui.Warn("%s", w) // explicit values run as written; the trap is otherwise silent
	}
	if tooBigLaunch(hw, modelPath) {
		return nil, 0 // guard for any caller; serve / -s / team check first, for a clean exit
	}
	exclude := map[string]bool{}
	unknownCleared := false
	for {
		bin, backend, err := engine.AcquireLlamaExcluding(hw, exclude)
		if err != nil {
			ui.Err("could not get a working llama.cpp backend: %v", err)
			return nil, 0
		}
		if engineTooOldFor(cfg, bin, modelPath) {
			return nil, 0
		}
		ui.Info("loading model + waiting for server (%s)...", backendLabel(backend))
		wasAuto := autoSized(cfg)
		fp := launchFingerprint(cfg, hw, engine.LlamaTagOf(bin)) // against the ORIGINAL config, before launch mutations
		// Fast path: a previous session already measured this model's best window and
		// KV cache under these exact sizing inputs -- load straight there (one load
		// instead of re-walking the ladder).
		if wasAuto {
			if mctx, mct, _, mpl := loadLaunchMemo(modelPath, fp); mctx > 0 && memoCacheTypeCurrent(cfg, hw, modelPath, mct) {
				lc := *cfg
				lc.Performance.CacheType = mct
				// Replay the remembered PLACEMENT, not just the window: a spill result
				// must use engine placement (forcing residency would gate-reject it),
				// a no-MTP result only fits because the draft allowance is gone, and
				// an FFN-spill result needs its tensor override (and the draft off).
				switch {
				case mpl == plSpill:
					lc.Performance.GpuLayers = engine.GpuLayersEngine
				case mpl == plNoMTP:
					lc.Performance.Mtp = "off"
				case ffnSpillOf(mpl) > 0:
					lc.Performance.Mtp = "off"
					lc.Performance.FFNSpill = ffnSpillOf(mpl)
				}
				if proc := tryContextOnce(&lc, hw, modelPath, bin, port, serverURL, logPath, mctx, false, false, true); proc != nil {
					cfg.Performance.CacheType = mct
					if mpl == plNoMTP || ffnSpillOf(mpl) > 0 {
						cfg.Performance.Mtp = "off"
					}
					// The placement gate already measured this server (a remembered rung
					// gets re-verified every launch -- free VRAM drifts day to day); the
					// report and the memo reuse its numbers.
					pp, tps := launchBench(serverURL)
					reportDecode(pp, tps, mctx, mpl, modelPath)
					saveLaunchMemo(modelPath, mctx, mct, tps, fp, mpl)
					return proc, mctx
				}
				// Some boundary windows only load via the probe's staircase (the forced
				// split follows the free-VRAM ratio, which a just-stopped smaller server
				// leaves in a friendlier shape -- measured). Re-enter the ladder ONE rung
				// below the remembered size and let the probe climb back, skipping the
				// jumbo rungs the original measurement already failed.
				ui.Dim("remembered launch (%d tokens, %s KV) didn't load standalone - re-measuring from one rung down...", mctx, mct)
				lc2 := *cfg
				lc2.Performance.Context = strconv.Itoa(ladderBelow(mctx))
				if proc, ctx := tryContextLadder(&lc2, hw, modelPath, bin, port, serverURL, logPath, false, true); proc != nil {
					lc2.Performance.Context = cfg.Performance.Context // restore auto for the probe's sizing math
					proc, ctx = upgradeLadderQ4(&lc2, hw, modelPath, bin, port, serverURL, logPath, proc, ctx, true)
					placement := placementOf(&lc2)
					if proc != nil {
						cfg.Performance.CacheType = lc2.Performance.CacheType
						cfg.Performance.FFNSpill = lc2.Performance.FFNSpill
						if lc2.Performance.FFNSpill > 0 {
							cfg.Performance.Mtp = "off"
						}
						proc, ctx, placement = ensureBottomTarget(cfg, hw, modelPath, bin, port, serverURL, logPath, proc, ctx)
					}
					if proc != nil {
						pp, tps := launchBench(serverURL)
						reportDecode(pp, tps, ctx, placement, modelPath)
						ct := engine.EffectiveCacheType(cfg, hw, modelPath, engine.FileMB(modelPath), engine.WillOffloadExperts(cfg, hw, modelPath))
						saveLaunchMemo(modelPath, ctx, ct, tps, fp, placement)
					}
					return proc, ctx
				}
				// Even the remembered range failed (hardware changed?) -> full flow below.
			}
		}
		if proc, ctx := tryContextLadder(cfg, hw, modelPath, bin, port, serverURL, logPath, false, wasAuto); proc != nil {
			proc, ctx = upgradeLadderQ4(cfg, hw, modelPath, bin, port, serverURL, logPath, proc, ctx, wasAuto)
			placement := placementOf(cfg)
			if proc != nil && wasAuto {
				proc, ctx, placement = ensureBottomTarget(cfg, hw, modelPath, bin, port, serverURL, logPath, proc, ctx)
			}
			if proc != nil {
				pp, tps := launchBench(serverURL)
				reportDecode(pp, tps, ctx, placement, modelPath)
				if wasAuto {
					ct := engine.EffectiveCacheType(cfg, hw, modelPath, engine.FileMB(modelPath), engine.WillOffloadExperts(cfg, hw, modelPath))
					saveLaunchMemo(modelPath, ctx, ct, tps, fp, placement)
				}
			}
			return proc, ctx
		}
		// A buggy MTP/draft path can stop the server from starting (or make it crash on
		// use). If MTP was actually active (baked-in heads or an external Gemma head),
		// retry this same backend once without it before blaming the backend -- the
		// model still runs, just without the speedup.
		if len(engine.MTPArgs(cfg, hw, modelPath, bin)) > 0 {
			ui.Warn("server didn't start with MTP - retrying without speculative decoding...")
			if proc, ctx := tryContextLadder(cfg, hw, modelPath, bin, port, serverURL, logPath, true, wasAuto); proc != nil {
				return proc, ctx
			}
		}
		// The backend didn't start at any context size -> it's incompatible here.
		if backend == "" {
			if unknownCleared {
				ui.Err("engine failed to start; see %s", logPath)
				return nil, 0
			}
			unknownCleared = true
			ui.Warn("installed engine didn't run here - switching to a compatible backend...")
			engine.ClearBinEngine()
			continue
		}
		exclude[backend] = true
		ui.Warn("%s backend isn't compatible here - trying another...", backend)
		engine.ClearBinEngine()
	}
}

// ensureGPUSpeeds measures each card's SOLO decode speed once per machine --
// the bandwidth weights for the multi-GPU tensor split -- by loading the small
// probe model entirely on one card at a time (a near-pure memory-bandwidth
// measurement) and benching decode. Cached in .winc-hw forever after. Needs
// the team's 0.8B default model and the engine; quietly skipped when either is
// missing or on single-GPU machines -- the split then stays on the engine
// default.
func ensureGPUSpeeds(cfg *config.Config, cat *catalog.Catalog, hw *platform.Hardware) {
	if len(hw.GPUs) < 2 || engine.SplitMeasured(*hw) {
		return
	}
	bin := engine.LlamaServerPath()
	if bin == "" {
		return
	}
	probeModel, _ := downloadedPath(cfg, cat, "qwen3.5-0.8b")
	if probeModel == "" {
		return
	}
	ui.Info("measuring per-GPU decode speed (once per machine, ~15s per card)...")
	speeds := make([]float64, len(hw.GPUs))
	for i := range hw.GPUs {
		speeds[i] = soloDecodeTPS(bin, probeModel, i)
		if speeds[i] <= 0 {
			ui.Dim("GPU %d probe failed - keeping the engine's default split", i)
			return
		}
		ui.Dim("GPU %d (%s): ~%.0f tok/s solo", i, hw.GPUs[i].Name, speeds[i])
	}
	platform.SaveGPUSpeeds(hw, speeds)
	ui.Good("per-GPU speeds measured - multi-GPU loads now pack the fastest card first")
}

// soloDecodeTPS loads the probe model entirely on one GPU and measures decode.
func soloDecodeTPS(bin, modelPath string, gpu int) float64 {
	port := freePort()
	if port == 0 {
		return 0
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	args := []string{"-m", modelPath, "--host", "127.0.0.1", "--port", strconv.Itoa(port),
		"-c", "4096", "-ngl", "99", "-sm", "none", "-mg", strconv.Itoa(gpu), "--flash-attn", "on", "--jinja"}
	proc, err := server.Start(bin, args, filepath.Join(paths.InstallDir(), "winc-gpuprobe.log"))
	if err != nil {
		return 0
	}
	defer proc.Stop()
	if !server.WaitReady(url, "/health", 60*time.Second, proc.Dead) {
		return 0
	}
	return benchDecodeSmall(url)
}

// Launch placements, recorded in the memo so replays load the same way:
// plGPU = fully resident (forced -ngl 99, gate-verified); plNoMTP = fully
// resident with the MTP draft dropped to afford the window; "ffn:k" = the k
// trailing blocks' FFN weights in RAM, attention + KV resident (gate-verified,
// MTP off); plSpill = engine device placement, layers spilled to RAM for the
// window.
const (
	plGPU       = "gpu"
	plNoMTP     = "nomtp"
	plSpill     = "spill"
	plFFNPrefix = "ffn:"
)

// plFFN encodes a k-block FFN spill placement ("ffn:12").
func plFFN(k int) string { return plFFNPrefix + strconv.Itoa(k) }

// ffnSpillOf decodes an "ffn:k" placement, 0 for every other placement.
func ffnSpillOf(pl string) int {
	if !strings.HasPrefix(pl, plFFNPrefix) {
		return 0
	}
	k, err := strconv.Atoi(pl[len(plFFNPrefix):])
	if err != nil || k < 1 {
		return 0
	}
	return k
}

// ensureBottomTarget upgrades a launch that settled below the universal bottom
// target (~64k usable + the agent's fixed overhead, BottomCtxTokens total): the
// fully-resident ladder maxed out under it, so trade for the window in cost
// order. Stage 0, measured multi-GPU MTP models: the bottom WITH the draft
// under the bandwidth split. Stage 1, MTP models: drop the speculative draft --
// its context + buffers cost 1-2 GB at big windows and the loss is ~25-35%
// decode, and the result stays FULLY resident (gate-verified). Stage 1.5,
// dense models: FFN-only spill -- the fewest trailing blocks' feed-forward
// weights move to RAM while attention and the whole KV cache stay resident
// (gate-verified, decode cost linear in the spilled bytes and depth-STABLE);
// when even every FFN in RAM can't afford the bottom, the largest FFN-resident
// window below it wins over an everything-through-RAM spill. Stage 2: the
// engine's device placement -- layers spill to RAM, measured 2-4x decode and
// decaying with depth, but every agent gets a workable window; the decode
// report states the price. The resident server is restored when no attempt
// loads (RAM-tight boxes). Only for winc-sized GPU launches; CPU-only and
// unified memory size their own way, and explicit settings never reach here.
func ensureBottomTarget(cfg *config.Config, hw platform.Hardware, modelPath, bin string, port int, serverURL, logPath string, proc *server.Proc, ctx int) (*server.Proc, int, string) {
	if proc == nil || ctx >= engine.BottomCtxTokens || hw.Unified || hw.VRAMMB <= 0 || len(hw.GPUs) == 0 {
		return proc, ctx, placementOf(cfg) // the partial-fit ladder may already carry an FFN spill
	}
	stopped := false
	// Stage 0, measured multi-GPU only: the bottom may fit WITH the MTP draft
	// under the bandwidth-weighted split -- the balanced default failed it by
	// overflowing ONE card, not by total. One gated attempt settles it.
	if engine.SplitMeasured(hw) && len(engine.MTPArgs(cfg, hw, modelPath, bin)) > 0 {
		ui.Info("settled at %d - below the %d-token bottom target; trying the bottom WITH the MTP draft under the measured split...", ctx, engine.BottomCtxTokens)
		proc.Stop()
		stopped = true
		if p2 := tryContextOnce(cfg, hw, modelPath, bin, port, serverURL, logPath, engine.BottomCtxTokens, false, false, true); p2 != nil {
			ui.Good("bottom target reached fully on GPU, MTP kept: %d tokens", engine.BottomCtxTokens)
			return p2, engine.BottomCtxTokens, plGPU
		}
	}
	if len(engine.MTPArgs(cfg, hw, modelPath, bin)) > 0 {
		if !stopped {
			ui.Info("settled at %d - below the %d-token bottom target; trying the bottom without the MTP draft (frees its context + buffers, costs the speculative speedup)...", ctx, engine.BottomCtxTokens)
			proc.Stop()
			stopped = true
		} else {
			ui.Info("retrying the bottom target without the MTP draft (frees its context + buffers, costs the speculative speedup)...")
		}
		nm := *cfg
		nm.Performance.Mtp = "off" // also zeroes the sizing allowance + the fit-oracle's draft margin
		if p2 := tryContextOnce(&nm, hw, modelPath, bin, port, serverURL, logPath, engine.BottomCtxTokens, false, false, true); p2 != nil {
			ui.Good("bottom target reached fully on GPU by dropping the MTP draft: %d tokens", engine.BottomCtxTokens)
			cfg.Performance.Mtp = "off"
			return p2, engine.BottomCtxTokens, plNoMTP
		}
	}
	// Stage 1.5, dense models: FFN-only spill. Park the FEWEST trailing blocks'
	// feed-forward weights in RAM (computed from the KV deficit) and pin
	// everything else -- every attention/SSM tensor and the WHOLE KV cache stay
	// GPU-resident, gate-verified. Measured against whole-layer spill at matched
	// relief: more decode per spilled byte, healthy batched prompt speed, and --
	// the property that matters at agent depths -- the rate holds FLAT as the
	// context fills, where whole-layer decay compounds (its spilled layers read
	// their KV through RAM too). MoE models never take this stage; expert
	// offload is their cheaper version of the same trade.
	nf := *cfg
	nf.Performance.Mtp = "off"
	if k, blocks := engine.FFNSpillPlan(&nf, hw, modelPath, engine.BottomCtxTokens); k > 0 && blocks > 0 {
		ffnAttempt := func(c, k int, line string) *server.Proc {
			if !stopped {
				ui.Info("settled at %d - below the %d-token bottom target", ctx, engine.BottomCtxTokens)
				proc.Stop()
				stopped = true
			}
			ui.Info("%s", line)
			nf.Performance.FFNSpill = k
			return tryContextOnce(&nf, hw, modelPath, bin, port, serverURL, logPath, c, false, false, true)
		}
		if k <= blocks {
			if p2 := ffnAttempt(engine.BottomCtxTokens, k, fmt.Sprintf("trying the bottom target with %d/%d layers' FFN weights in RAM (attention + context stay fully on GPU)...", k, blocks)); p2 != nil {
				ui.Good("bottom target reached: %d tokens, attention + context fully on GPU (%d/%d FFN layers in RAM)", engine.BottomCtxTokens, k, blocks)
				cfg.Performance.Mtp = "off"
				return p2, engine.BottomCtxTokens, plFFN(k)
			}
			// One bumped retry: the deficit estimate can sit a hair under reality
			// (fragmentation, per-card imbalance). More blocks = more relief.
			if k2 := min(blocks, k+max(2, k/4)); k2 > k {
				if p2 := ffnAttempt(engine.BottomCtxTokens, k2, fmt.Sprintf("FFN spill at %d layers didn't hold - retrying with %d...", k, k2)); p2 != nil {
					ui.Good("bottom target reached: %d tokens, attention + context fully on GPU (%d/%d FFN layers in RAM)", engine.BottomCtxTokens, k2, blocks)
					cfg.Performance.Mtp = "off"
					return p2, engine.BottomCtxTokens, plFFN(k2)
				}
			}
		}
		// The bottom is out of the FFN budget's reach (k > blocks: the 4 GB
		// class), or its attempts didn't hold. A gate-VERIFIED resident-attention
		// window below the bottom still beats an everything-through-RAM spill AT
		// the bottom: measured, the spill's decode decays with depth into single
		// digits exactly where an agent lives, while the FFN placement holds its
		// rate flat. Descend to the largest window the FFN budget holds -- but
		// only through windows LARGER than what full residency already settled.
		for _, c := range []int{65536, 49152, 32768} {
			if c <= ctx {
				break
			}
			k2, blocks2 := engine.FFNSpillPlan(&nf, hw, modelPath, c)
			if k2 > blocks2 {
				continue // this window doesn't fit the FFN budget either
			}
			if k2 <= 0 {
				break // budget says resident should hold this window; the ladder already disagreed -- spill decides
			}
			if p2 := ffnAttempt(c, k2, fmt.Sprintf("trying %d tokens with %d/%d layers' FFN in RAM (attention + context on GPU)...", c, k2, blocks2)); p2 != nil {
				ui.Good("%d tokens with attention + context fully on GPU (%d/%d FFN layers in RAM) - below the bottom target, but measured depth-stable", c, k2, blocks2)
				cfg.Performance.Mtp = "off"
				return p2, c, plFFN(k2)
			}
		}
	}
	if !stopped {
		ui.Info("settled at %d fully on GPU - below the %d-token bottom target; retrying with engine placement (layers may spill to RAM: slower, roomier)...", ctx, engine.BottomCtxTokens)
		proc.Stop()
	} else {
		ui.Info("retrying the bottom target with engine placement (layers may spill to RAM: slower, roomier)...")
	}
	sp := *cfg
	sp.Performance.GpuLayers = engine.GpuLayersEngine
	if p2 := tryContextOnce(&sp, hw, modelPath, bin, port, serverURL, logPath, engine.BottomCtxTokens, false, false, false); p2 != nil {
		ui.Good("engine placement reached the bottom target: %d tokens", engine.BottomCtxTokens)
		return p2, engine.BottomCtxTokens, plSpill
	}
	ui.Warn("the bottom-target attempts didn't load - keeping the %d-token fully-resident window", ctx)
	if p2 := tryContextOnce(cfg, hw, modelPath, bin, port, serverURL, logPath, ctx, false, true, true); p2 != nil {
		return p2, ctx, plGPU
	}
	ui.Err("engine did not come back after the bottom-target attempt; see %s", logPath)
	return nil, 0, plGPU
}

// ladderBelow is the standard rung below ctx (the ladder's second entry when ctx
// heads it), bottoming out at ctx itself.
func ladderBelow(ctx int) int {
	if l := engine.ContextLadder(ctx); len(l) > 1 {
		return l[1]
	}
	return ctx
}

// autoSized reports whether the context and KV cache are both winc-chosen. The
// launch memo only applies to winc-sized launches; explicit settings run as written.
func autoSized(cfg *config.Config) bool {
	ctxAuto := false
	switch strings.ToLower(strings.TrimSpace(cfg.Performance.Context)) {
	case "", "auto", "optimal":
		ctxAuto = true
	}
	ct := strings.ToLower(strings.TrimSpace(cfg.Performance.CacheType))
	return ctxAuto && (ct == "" || ct == "auto")
}

// starvedKV is the KV cache the upgrade probe downshifts to: symmetric q4_0 --
// 2x the window at ~+0.3% measured perplexity (Hadamard-rotation engines). The
// old asymmetric q8_0/q4_0 is banned here: mixed K/V types have no FA kernel in
// upstream CUDA prebuilts and silently collapse prompt processing ~19x onto CPU
// attention (see engine.EffectiveCacheType for the measurements).
const starvedKV = "q4_0"

// benchResult is the placement gate's measurement for the accepted server,
// reused by the final speed report so a launch is never benched twice.
type benchResult struct {
	pp, gen  float64
	measured bool // the numbers are real (vs a failed measurement)
	tried    bool // the gate measured this server; the report must not re-bench
}

var lastBench benchResult

// ppHealthyFloor is the batched prompt-processing speed (tok/s) below which a
// forced-full-GPU load is treated as not actually GPU-resident. Fully resident
// models measure many hundreds on any hardware this policy covers; weights the
// driver paged to shared system memory measured 50-125 -- and decelerating --
// on real 16+12 GB hardware. 150 sits well clear of both.
const ppHealthyFloor = 150

// benchSickSecs: a bench request that drags past this before failing is itself
// the verdict -- ~2.5k prompt tokens + 48 generated takes single-digit seconds
// on any healthy GPU-resident server.
const benchSickSecs = 45

// warmServer runs one throwaway request before a launch is measured. The FIRST
// request after a load is not a speed measurement: weights the engine mmaps
// into RAM (a packed MoE's offloaded experts, a dense FFN spill, every CPU-only
// or unified-memory load) page in as each expert or block is first touched, and
// the GPU side captures its graphs. MEASURED (35B-A3B, 30/41 expert layers in
// RAM, b11960, 5070 Ti): the cold first request read 251 tok/s prompt / 21 tok/s
// decode; the next requests 72-79 tok/s decode and ~900+ prompt. That cold
// number printed as "decode: ~21 tok/s ... below the 40 tok/s baseline" on a
// healthy launch, landed in the memo and the agent notes, and sat within 2x of
// the placement gate's 150 PP floor -- a slower box would have REJECTED a
// healthy window for it. big=true sends a ~2.5k-token prompt (prefill touches
// nearly every expert; the gate's own prompt size), false a tiny one (the
// ungated small bench, where a CPU-class box can't afford a big prefill). The
// filler words differ from benchServer's so the measured request can never
// hit the server's prompt cache (an identical prefix reads near-zero PP).
// slow=true when the warm-up itself dragged past benchSickSecs: on a sysmem-paged
// load that is already the gate's verdict, so the caller skips the bench
// instead of paying the sick prefill twice.
func warmServer(serverURL string, big bool) (slow bool) {
	prompt := "Reply with the single word OK."
	tokens := 16
	if big {
		prompt += " Ignore the rest: " + strings.Repeat("kilo lima mike november oscar papa quebec romeo sierra tango ", 200)
	} else {
		tokens = 48
	}
	body, _ := json.Marshal(map[string]any{
		"messages":    []map[string]string{{"role": "user", "content": prompt}},
		"max_tokens":  tokens,
		"temperature": 0,
	})
	start := time.Now()
	cl := &http.Client{Timeout: 2 * benchSickSecs * time.Second}
	resp, err := cl.Post(serverURL+"/v1/chat/completions", "application/json", bytes.NewReader(body))
	if err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	return time.Since(start) > benchSickSecs*time.Second
}

// benchServer measures real prompt-processing and decode speed with one fixed
// completion against the freshly-loaded server (warmServer first -- see there).
// The prompt is ~2.5k tokens so prompt processing runs in the batched regime
// (tiny prompts are overhead-bound and read 5-10x low); the question asks for
// ordinary prose so speculative decoding (MTP, ngram) runs at a realistic
// acceptance rate -- a "repeat this word" or "count to 30" answer is accepted
// almost token-for-token and reads 30-40% above what real output decodes at.
// measured=false when speeds couldn't be determined (fast transport failure, or
// a response without timings) -- callers never gate on a broken measurement.
// slow=true when the request itself dragged past benchSickSecs before failing.
func benchServer(serverURL string) (pp, gen float64, measured, slow bool) {
	words := strings.Repeat("alpha bravo charlie delta echo foxtrot golf hotel india juliet ", 200)
	body, _ := json.Marshal(map[string]any{
		"messages":    []map[string]string{{"role": "user", "content": "In two or three sentences, what causes ocean tides? Ignore the rest: " + words}},
		"max_tokens":  48,
		"temperature": 0,
	})
	start := time.Now()
	cl := &http.Client{Timeout: 120 * time.Second}
	resp, err := cl.Post(serverURL+"/v1/chat/completions", "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, 0, false, time.Since(start) > benchSickSecs*time.Second
	}
	defer resp.Body.Close()
	var out struct {
		Timings struct {
			PromptPerSecond    float64 `json:"prompt_per_second"`
			PredictedPerSecond float64 `json:"predicted_per_second"`
		} `json:"timings"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil || out.Timings.PromptPerSecond <= 0 {
		return 0, 0, false, time.Since(start) > benchSickSecs*time.Second
	}
	return out.Timings.PromptPerSecond, out.Timings.PredictedPerSecond, true, false
}

// verifyOnGPU is the placement gate for forced-full-GPU loads. /health says
// nothing about WHERE the model landed: when a pinned -ngl 99 load exceeds free
// dedicated memory, the Windows driver can satisfy the allocations from SHARED
// system memory instead of failing (observed live: a 19 GB model "loaded" with
// both cards still ~93% free, ~20 GB committed in system RAM, health green, a
// tiny bench answering normally -- and the first real prompt crawling at 50-125
// tok/s, decelerating as the KV filled). Two measured checks catch it:
//   - residency: free dedicated VRAM must drop by at least HALF the model size
//     across the load. A resident model consumes at least its own weights, so
//     the loose bound cannot misfire on a healthy load.
//   - throughput: batched prompt processing must clear ppHealthyFloor.
//
// Rejecting returns false; the caller then steps the ladder down exactly as if
// the load had failed. lastResort loads always accept, warning loudly instead.
// residentMB is the weight set the load is EXPECTED to place in dedicated VRAM
// -- the full model normally, the model minus the spilled FFN bytes under the
// FFN-spill placement (judging those loads against the full size would reject
// every healthy one).
func verifyOnGPU(serverURL, modelPath string, ctx, preFreeMB, residentMB int, lastResort bool) bool {
	sick := ""
	if residencyBroken(preFreeMB, postFreeMB(), residentMB) {
		sick = fmt.Sprintf("dedicated VRAM use rose by less than half the expected %d MB resident set", residentMB)
	} else {
		var pp, gen float64
		var measured, slow bool
		if slow = warmServer(serverURL, true); !slow {
			pp, gen, measured, slow = benchServer(serverURL)
		}
		if !measured && !slow {
			// A fresh server occasionally drops the first request right after
			// /health goes green (observed live as silent unverified accepts).
			// One settled retry keeps the verification rate near 100%.
			time.Sleep(2 * time.Second)
			pp, gen, measured, slow = benchServer(serverURL)
		}
		lastBench = benchResult{pp: pp, gen: gen, measured: measured}
		if slow || (measured && pp < ppHealthyFloor) {
			sick = fmt.Sprintf("prompt processing measured ~%.0f tok/s (GPU-resident is %d+)", pp, ppHealthyFloor)
		} else if measured {
			ui.Dim("placement check: prompt ~%.0f tok/s at %d tokens - GPU-resident", pp, ctx)
		} else {
			ui.Dim("placement check at %d tokens: bench unavailable - accepted unverified", ctx)
		}
	}
	if sick == "" {
		return true
	}
	if lastResort {
		ui.Warn("the %d-token window loaded but is NOT GPU-resident: %s", ctx, sick)
		ui.Warn("  nothing smaller left to try - continuing; expect slow prompts (free some VRAM and relaunch to fix)")
		return true
	}
	ui.Warn("the %d-token window loaded but is not GPU-resident (%s) - stepping down", ctx, sick)
	return false
}

// postFreeMB is the combined free dedicated VRAM right now (0 = no probe data).
func postFreeMB() int {
	free := 0
	for _, g := range platform.ProbeGPUFree() {
		free += g.FreeMB
	}
	return free
}

// residencyBroken reports whether the free-VRAM drop across a load is too small
// for the model to actually be resident in dedicated memory. Missing probe data
// (either side) or an unknown model size never rejects -- only positive
// evidence does.
func residencyBroken(preFreeMB, postFreeMB, modelMB int) bool {
	if preFreeMB <= 0 || postFreeMB <= 0 || modelMB <= 0 {
		return false
	}
	return preFreeMB-postFreeMB < modelMB/2
}

// launchBench returns the launch's measured speeds: the placement gate's numbers
// when it ran (gated rungs are benched as part of acceptance -- never bench
// twice), one LIGHT decode-only measurement otherwise (explicit settings,
// unified memory, expert-offload, CPU: configs the gate doesn't cover). The
// gate's ~2.5k-token prompt is what makes its PP verdict meaningful -- but on a
// CPU-class box that prompt alone is a minute of launch time, and with no gate
// there's nothing to verify, only a decode speed to report.
func launchBench(serverURL string) (pp, gen float64) {
	if lastBench.tried {
		return lastBench.pp, lastBench.gen
	}
	warmServer(serverURL, false) // the first request after a load under-reads (see warmServer)
	return 0, benchDecodeSmall(serverURL)
}

// benchDecodeSmall measures decode speed with a tiny fixed completion (~25
// prompt tokens + 48 generated) -- ordinary prose, so speculative decoding runs
// at a realistic acceptance rate (see benchServer). Returns 0 when the request
// fails -- this is measurement for the launch report, never a gate.
func benchDecodeSmall(serverURL string) float64 {
	body := `{"messages":[{"role":"user","content":"In two or three sentences, what causes ocean tides?"}],"max_tokens":48,"temperature":0}`
	cl := &http.Client{Timeout: 120 * time.Second}
	resp, err := cl.Post(serverURL+"/v1/chat/completions", "application/json", strings.NewReader(body))
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	var out struct {
		Timings struct {
			PredictedPerSecond float64 `json:"predicted_per_second"`
		} `json:"timings"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil {
		return 0
	}
	return out.Timings.PredictedPerSecond
}

// reportDecode prints the measured speeds against the 40-80 tok/s decode
// baseline band.
func reportDecode(pp, tps float64, ctx int, placement, modelPath string) {
	if tps <= 0 {
		return
	}
	note := ""
	if pp > 0 {
		note = fmt.Sprintf(" (prompt ~%.0f tok/s)", pp)
	}
	where := placementNote(placement, modelPath)
	switch {
	case tps < 40:
		ui.Warn("decode: ~%.0f tok/s%s at %d context%s - below the 40 tok/s baseline (a smaller model or quant would be faster; see 'winc detect')", tps, note, ctx, where)
	default:
		ui.Info("decode: ~%.0f tok/s%s at %d context%s", tps, note, ctx, where)
	}
}

// launchMemoPath is the per-model memo of the last measured-good launch (context +
// KV cache type), so subsequent launches load ONCE instead of re-walking the ladder
// (4+ failed loads of a 20 GB model is minutes of startup). Validated every start:
// a stale entry (hardware/engine changed) just falls back to the full ladder and is
// rewritten. Delete the file to force a re-measure.
func launchMemoPath() string { return filepath.Join(paths.InstallDir(), ".winc-launch") }

// launchMemoKey identifies a model for the launch memo: base name + size, so a
// re-downloaded or re-quantized file re-measures.
func launchMemoKey(modelPath string) string {
	return fmt.Sprintf("%s|%d", filepath.Base(modelPath), engine.FileMB(modelPath))
}

// launchFingerprint condenses every sizing-relevant launch input. The memo's
// remembered stepping is replayed only while ALL of them match -- a stepping
// measured under different inputs is a different launch, not a cache hit:
// context "optimal" vs "auto" change the target, a card appearing/vanishing
// changes the budget, team escalation's --parallel changes the slot split,
// and the KV/MoE/MTP knobs change what fits. The engine build tag is a sizing
// input too: a new llama.cpp build changes kernels, fit behavior and measured
// speeds, so memos measured on the old engine must miss and re-measure rather
// than replay a stale placement (engineTag "" -- unreadable version -- still
// fingerprints consistently and self-heals on the next readable build).
// Computed against the ORIGINAL config before the launch mutates it.
func launchFingerprint(cfg *config.Config, hw platform.Hardware, engineTag string) string {
	h := fnv.New32a()
	fmt.Fprintf(h, "%s|%s|%v|%s|%s|%s|%s|%s|%s|%d|%d|%v|%d|%s",
		strings.ToLower(strings.TrimSpace(cfg.Performance.Context)),
		strings.ToLower(strings.TrimSpace(cfg.Performance.CacheType)),
		cfg.Performance.FlashAttn,
		strings.ToLower(strings.TrimSpace(cfg.Performance.CpuMoe)),
		strings.ToLower(strings.TrimSpace(cfg.Performance.GpuLayers)),
		strings.ToLower(strings.TrimSpace(cfg.Performance.Mtp)),
		strings.ToLower(strings.TrimSpace(cfg.Performance.Dflash)),
		strings.ToLower(strings.TrimSpace(cfg.Performance.Vision)),
		strings.TrimSpace(cfg.Performance.DraftModel),
		engine.ParallelSlots(cfg),
		hw.VRAMMB, hw.Unified, len(hw.GPUs),
		strings.ToLower(strings.TrimSpace(engineTag)),
	)
	return fmt.Sprintf("%08x", h.Sum32())
}

// loadLaunchMemo returns the memoized (ctx, cacheType, decode tok/s, placement)
// for a model under the given launch fingerprint, or (0, "", 0, plGPU). The
// placement tells the replay HOW the window loaded: plSpill must not force
// full-GPU residency (the gate would reject it every start), plNoMTP must keep
// the draft off (its allowance is what made the window fit). Entries written
// under a different fingerprint -- or by versions with older formats -- miss,
// re-measure once, and are rewritten in the current form.
func loadLaunchMemo(modelPath, fp string) (int, string, float64, string) {
	data, err := os.ReadFile(launchMemoPath())
	if err != nil {
		return 0, "", 0, plGPU
	}
	key := launchMemoKey(modelPath)
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) == 6 && f[0] == key && f[4] == fp {
			if ctx, err := strconv.Atoi(f[1]); err == nil && ctx > 0 {
				tps, _ := strconv.ParseFloat(f[3], 64)
				pl := f[5]
				if pl != plSpill && pl != plNoMTP && ffnSpillOf(pl) == 0 {
					pl = plGPU
				}
				return ctx, f[2], tps, pl
			}
		}
	}
	return 0, "", 0, plGPU
}

// saveLaunchMemo records a measured-good launch (its measured decode speed and
// placement) under its fingerprint. One line per (model, fingerprint): a model
// launched in several geometries (single vs team --parallel) keeps one
// remembered stepping per geometry instead of the modes evicting each other.
// Same-key lines from older formats can never match again and are purged.
func saveLaunchMemo(modelPath string, ctx int, cacheType string, tps float64, fp, placement string) {
	key := launchMemoKey(modelPath)
	var out []string
	if data, err := os.ReadFile(launchMemoPath()); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			t := strings.TrimSpace(line)
			if t == "" {
				continue
			}
			if f := strings.Fields(t); f[0] == key && (len(f) != 6 || f[4] == fp) {
				continue // replaced below (same fingerprint) or unreadable legacy format
			}
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		out = append(out, "# winc: last measured-good launch per model (ctx + KV cache + decode tok/s + config fingerprint + placement). Delete to re-measure.")
	}
	out = append(out, fmt.Sprintf("%s %d %s %.1f %s %s", key, ctx, cacheType, tps, fp, placement))
	_ = os.WriteFile(launchMemoPath(), []byte(strings.Join(out, "\n")+"\n"), 0o644)
}

// kvProbePath is the per-model memo of KV-cache upgrade probes, so a probe's
// failed-load cost is paid once per model, not on every launch.
func kvProbePath() string { return filepath.Join(paths.InstallDir(), ".winc-kvprobe") }

func loadKVProbe() map[string]int {
	m := map[string]int{}
	data, err := os.ReadFile(kvProbePath())
	if err != nil {
		return m
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) != 2 {
			continue
		}
		if v, err := strconv.Atoi(f[1]); err == nil {
			m[f[0]] = v
		}
	}
	return m
}

func saveKVProbe(m map[string]int) {
	var b strings.Builder
	b.WriteString("# winc: measured q4 KV-cache upgrade results per model|q8ctx (0 = no gain). Delete to re-probe.\n")
	for k, v := range m {
		fmt.Fprintf(&b, "%s %d\n", k, v)
	}
	_ = os.WriteFile(kvProbePath(), []byte(b.String()), 0o644)
}

// upgradeLadderQ4 widens a window that settled below the sizing target. The formula
// can't see context-scaled overheads (the MTP draft's own cache, compute buffers),
// so the ladder sometimes lands short -- or leaves the per-slot window starved.
// Probe the NEXT standard rungs with q4_0 KV caches (main + MTP draft, half the
// bytes per token) and keep climbing while they load, keeping forced full-GPU
// placement throughout (the engine's spill-happy fit costs 2-4x decode; measured).
// Verified on a 16+12 GB pair: the 35B MoE goes 131072 -> 262144 fully on GPU at
// full speed. Outcomes are memoized per model so the probe cost is paid once.
func upgradeLadderQ4(cfg *config.Config, hw platform.Hardware, modelPath, bin string, port int, serverURL, logPath string, proc *server.Proc, ctx int, gated bool) (*server.Proc, int) {
	raw := strings.ToLower(strings.TrimSpace(cfg.Performance.CacheType))
	if (raw != "" && raw != "auto") || !cfg.Performance.FlashAttn {
		return proc, ctx
	}
	mb := engine.FileMB(modelPath)
	off := engine.WillOffloadExperts(cfg, hw, modelPath)
	if engine.EffectiveCacheType(cfg, hw, modelPath, mb, off) != "q8_0" {
		return proc, ctx // the formula already picked q4; this IS the q4 result
	}
	target := engine.ResolveContext(cfg, hw, modelPath, mb, off)
	starved := ctx/engine.ParallelSlots(cfg) < engine.StarvedCtxTokens
	if ctx >= target && (!starved || engine.ContextPinned(cfg)) {
		// Landed where the formula aimed. The starved-window climb is an
		// auto-sizing rescue: an explicitly pinned context is the user's
		// choice, never climbed past (measured: a 16384 pin used to settle
		// at 49152 through this path).
		return proc, ctx
	}

	// Keyed by engine build too: a refreshed engine changes buffer sizes, so a
	// "q4 gains nothing" verdict measured under the old build must not stick.
	key := fmt.Sprintf("%s|%d|%s", filepath.Base(modelPath), ctx, engine.LlamaTagOf(bin))
	memo := loadKVProbe()
	if best, ok := memo[key]; ok {
		if best <= ctx {
			return proc, ctx // probed before: q4 gains nothing on this model here
		}
		ui.Info("KV cache upgrade (memoized): %d -> %d tokens...", ctx, best)
		proc.Stop()
		q4 := *cfg
		q4.Performance.CacheType = starvedKV
		if p2 := tryContextOnce(&q4, hw, modelPath, bin, port, serverURL, logPath, best, false, false, gated); p2 != nil {
			cfg.Performance.CacheType = starvedKV
			return p2, best
		}
		// Didn't come back (VRAM situation changed?) -- fall through to a fresh probe.
	}

	ui.Info("context settled at %d (target %d) - probing larger windows with the %s KV cache...", ctx, target, starvedKV)
	proc.Stop()
	q4 := *cfg
	q4.Performance.CacheType = starvedKV
	var bestProc *server.Proc
	best := ctx
	for {
		next := engine.NextLadderRung(best)
		if next <= best {
			break
		}
		if next > target && engine.ContextPinned(cfg) {
			break // a rung past an explicit pin is never taken
		}
		if !rungWorthTrying(&q4, hw, modelPath, next, 1, false) {
			break
		}
		// Stop the current best BEFORE attempting the next rung: two near-full
		// loads resident at once overcommit both (the doomed attempt "loads"
		// into shared system memory instead of failing fast, measures sick, and
		// the concurrent pressure can take the GOOD server down with it --
		// observed live: the kept server died orphaned while the rejected rung
		// owned its port). A failed attempt reloads the best rung below.
		if bestProc != nil {
			bestProc.Stop()
			bestProc = nil
		}
		p2 := tryContextOnce(&q4, hw, modelPath, bin, port, serverURL, logPath, next, false, false, gated)
		if p2 == nil {
			break
		}
		bestProc, best = p2, next
		if best >= target {
			break
		}
	}
	if best > ctx {
		memo[key] = best
		saveKVProbe(memo)
		cfg.Performance.CacheType = starvedKV
		if bestProc == nil {
			// The climb gained rungs but its last attempt failed after the best
			// server was stopped -- reload the best rung (last resort: it passed
			// the gate moments ago).
			if bestProc = tryContextOnce(&q4, hw, modelPath, bin, port, serverURL, logPath, best, false, true, gated); bestProc == nil {
				ui.Err("engine did not come back after the KV-cache probe; see %s", logPath)
				return nil, 0
			}
		}
		ui.Good("%s KV cache widened the context: %d -> %d tokens", starvedKV, ctx, best)
		return bestProc, best
	}
	memo[key] = 0
	saveKVProbe(memo)
	// No gain -- reload the exact q8 setup that just worked. Last resort: this
	// rung already passed the placement gate moments ago, so a gate hiccup here
	// must warn, not fail the whole launch.
	if p2 := tryContextOnce(cfg, hw, modelPath, bin, port, serverURL, logPath, ctx, false, true, gated); p2 != nil {
		return p2, ctx
	}
	ui.Err("engine did not come back after the KV-cache probe; see %s", logPath)
	return nil, 0
}

func backendLabel(b string) string {
	if b == "" {
		return "installed engine"
	}
	return b + " backend"
}

// mtpVisionWarned keeps the vision-vs-MTP launch warning to one line per run
// (the context ladder relaunches the server several times).
var mtpVisionWarned bool

// warnMTPYieldsToVision says out loud when an MTP-capable model is about to
// launch WITHOUT its MTP speedup because a vision projector is loaded (the
// draft can't process image batches -- see engine.mtpActive). Silent before:
// the user downloaded an MTP build for speed and never learned it wasn't on.
func warnMTPYieldsToVision(cfg *config.Config, modelPath string, noMTP bool) {
	if mtpVisionWarned || !mtpYieldsToVision(cfg, modelPath, noMTP) {
		return
	}
	mtpVisionWarned = true
	ui.Warn("vision projector loaded - MTP speculation is OFF for this launch (%s)", catalog.MTPVisionWarning)
}

// mtpYieldsToVision is the pure gate behind the warning: MTP would engage for this
// model (heads present, mtp != "off", not Metal, not a no-MTP retry) but a vision
// projector is loaded, so engine.mtpActive will decline it.
func mtpYieldsToVision(cfg *config.Config, modelPath string, noMTP bool) bool {
	if noMTP || strings.EqualFold(strings.TrimSpace(cfg.Performance.Mtp), "off") || engine.CurrentBackend() == "metal" {
		return false
	}
	if engine.MTPRidesWithVision() {
		return false // b11960+: the draft processes image batches; nothing yields
	}
	return engine.MTPCapable(modelPath) && engine.VisionActive(cfg, modelPath)
}

// mtpVisionTrap reports whether the "a loaded projector turns MTP off" warning
// still applies on this machine: only on engines before the verified fix.
func mtpVisionTrap() bool { return !engine.MTPRidesWithVision() }

// warnMTPVisionTrap prints the trap only where it applies (engines before the
// verified fix); on newer engines MTP and vision simply coexist.
func warnMTPVisionTrap() {
	if mtpVisionTrap() {
		ui.Warn("%s", catalog.MTPVisionWarning)
	}
}

// mtpVisionBadge is the listing badge, empty on engines past the fix.
func mtpVisionBadge() string {
	if mtpVisionTrap() {
		return catalog.MTPVisionBadge
	}
	return ""
}
