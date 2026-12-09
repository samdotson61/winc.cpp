package cli

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"winc/internal/catalog"
	"winc/internal/config"
	"winc/internal/engine"
	"winc/internal/paths"
	"winc/internal/platform"
	"winc/internal/router"
	"winc/internal/ui"
)

// cmdServe runs the local server (+ adaptive router) with no agent attached -
// handy for pointing your own client at it, or for testing. Ctrl-C to stop.
func cmdServe(args []string) int {
	cfg := loadConfig()
	cat := catalog.Load(cfg.CustomModels)

	var reasoning, journalFlag string
	var multi, eval bool
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--multi":
			multi = true
		case a == "--eval":
			eval = true
		case a == "--force": // launch even a model too big for this machine
			forceTooBig = true
		case a == "--journal" || a == "--journal=on":
			journalFlag = "on"
		case a == "--journal=off" || a == "--no-journal":
			journalFlag = "off"
		case a == "--reasoning":
			if i+1 < len(args) {
				reasoning = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--reasoning="):
			reasoning = strings.TrimPrefix(a, "--reasoning=")
		default:
			pos = append(pos, a)
		}
	}
	if eval {
		if multi {
			ui.Err("--eval is a single-model profile; it can't combine with --multi")
			return 1
		}
		if journalFlag == "on" {
			ui.Err("--eval can't combine with --journal: eval requests are single-shot, so each one would become a junk conversation in the store")
			return 1
		}
		// Same reason, silently for the config default: there is nothing to
		// virtualize in a single-shot request. Forced off regardless of winc.toml.
		if cfg.Journal.Enabled {
			ui.Dim("journal: off for --eval (single-shot requests)")
			cfg.Journal.Enabled = false
		}
		return cmdServeEval(cfg, cat, pos, args)
	}
	model := cfg.General.DefaultModel
	if len(pos) >= 1 {
		model = pos[0]
	}
	if reasoning != "" {
		cfg.Reasoning.Mode = reasoning
	}
	applyJournalFlag(cfg, journalFlag)

	if multi {
		if cfg.Journal.Enabled {
			ui.Dim("journal: single-model mode only for now; --multi runs without it")
		}
		writeServeState(cfg.General.Port, args) // children reaped by job/pdeathsig on stop
		defer clearServeState()
		return startMulti(cfg, cat, platform.DetectHardwareCached(), "")
	}

	modelPath, alias := downloadedPath(cfg, cat, model)
	if modelPath == "" {
		reportMissingModel(alias, model)
		return 1
	}
	hw := platform.DetectHardwareCached()
	if tooBigLaunch(hw, modelPath) {
		return 1 // before healing a projector for a model that can't load here
	}
	ensureVisionFor(cfg, cat, alias) // heal a missing projector before launch
	ensureGPUSpeeds(cfg, cat, &hw)   // multi-GPU bandwidth weights, measured once per machine

	port := cfg.General.Port
	serverURL := fmt.Sprintf("http://%s:%d", cfg.General.Host, port)
	logPath := filepath.Join(paths.InstallDir(), "llama-server.log")
	ui.Good("serve: %s (%s)", alias, filepath.Base(modelPath))
	ui.Info("reasoning: %s", cfg.Reasoning.Mode)
	proc, loadedCtx := startLlamaFitting(cfg, hw, modelPath, port, serverURL, logPath)
	if proc == nil {
		ui.Err("could not start the engine; see %s", logPath)
		return 1
	}
	defer proc.Stop()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)

	// Provision the agent-side notes (real window, measured speeds) -- whatever
	// client gets pointed at this server can read them. Single/serve mode runs
	// llama's auto-parallel with a UNIFIED KV pool, so every request can use the
	// full window (verified on the shipped engine).
	if err := config.WriteAgentNotes(loadedCtx, loadedCtx, lastBench.gen, lastBench.pp, searchToolForNotes(cfg)); err != nil {
		ui.Warn("could not write agent notes: %v", err)
	}

	// The router carries the journal stage, so it must front the server
	// whenever the journal is on -- not only in adaptive reasoning mode.
	baseURL := serverURL
	if cfg.Reasoning.Mode == "adaptive" || cfg.Journal.Enabled {
		if r, rerr := router.Start(cfg, serverURL, loadedCtx, ""); rerr == nil {
			defer r.Stop()
			baseURL = r.BaseURL()
			reportJournal(cfg, r)
		} else {
			ui.Warn("router failed (%v); serving direct", rerr)
		}
	}

	writeServeState(port, args, proc.Pid()) // findable by `winc stop` / `winc restart` from any terminal
	defer clearServeState()

	ui.Good("ready -> set ANTHROPIC_BASE_URL=%s", baseURL)
	ui.Info("llama-server: %s  (context %d, max output %d)   (Ctrl-C to stop)", serverURL, loadedCtx, engine.ResolveMaxOutput(cfg, loadedCtx))
	<-sig
	ui.Say("stopping...")
	return 0
}
