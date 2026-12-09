# Changelog

All notable changes to winc.cpp, newest first. Each release is a single
`vX.Y.Z: description` commit; tagged releases ship binaries via CI.

## 1.51.0-jobdar.1 — 2026-12-09 (winc-jobdar branch)

**Merge of master v1.51.0 (the too-big-for-this-machine check).** Conflicts:
`version.go`, `CHANGELOG.md`, and three spots where both sides added a flag —
`serve.go` and `download.go` keep both `--eval` and `--force`, and the README's
`winc -d` row lists both. For the eval profile:
- `winc -d <model> --eval` and `serve --eval` are checked like everything else
  (`serve --eval` through the guard inside `startLlamaFitting`). The eval
  models are 1.3–3.1 GB, so the check can only fire on a machine whose GPU
  memory + RAM (or RAM alone) is smaller than that — one that couldn't run them
  anyway. Jobdar Desktop's non-interactive `winc -d --eval` would then exit 1
  with the reason instead of downloading.
- `--force` works with `--eval` too.
`eval.go` is untouched.

## v1.51.0 — 2026-12-09

### Added
- **Too-big-for-this-machine check.** `winc -d` used to fetch any catalogue
  model without a word — a 24 GB Mac would download all 35 GB of `qwen4-35b-q4`
  — and a launch of a model the machine can't hold did worse than fail: every
  context rung failed, so `startLlamaFitting` blamed the *backend*, deleted the
  engine and fetched the next one (metal → cpu, cuda → vulkan → cpu). Now
  `platform.Hardware.HoldMB()` says how much model the machine can hold at all:
  GPU memory + RAM on a discrete GPU (winc parks experts/layers in RAM), 3/4 of
  unified memory on Apple Silicon (macOS's cap on the GPU's share), RAM without
  a GPU — with no OS headroom subtracted, so only clearly impossible loads are
  stopped. Past it, `winc -d` warns and asks (default No; non-interactive runs
  are refused, and `-y` doesn't answer it), and `winc -s` (single, team, cli),
  `serve` and `restart` refuse before any engine work with a one-line reason.
  `--force` skips both. Catalogue sizes are read as decimal GB (as HF lists
  them), so they compare like for like with file sizes. Unknown sizes and
  undetected memory are never judged; `--multi` (on-demand loads) isn't
  checked. A test pins that winc never *recommends* a model its own check would
  refuse (Macs 8–128 GB, CPU-only, and 4–48 GB cards × 8–128 GB RAM).
  VERIFIED on this PC with the real binary in a scratch home: a 60 GB catalogue
  entry → `winc -d` refused (exit 1, also with `-y`), `--force` proceeds to the
  download; a 60 GB sparse model file → `serve`, `-s cli`, `-s claude --team` and
  `restart` each refused with one message, exit 1, no engine folder created, and
  the refused model did not become the default (the check runs before the
  projector heal and the last-used update); the real Qwen 4 file on this PC's
  detected 16 GB + 32 GB is not refused.

## 1.50.1-jobdar.1 — 2026-12-09 (winc-jobdar branch)

**Merge of master v1.50.1 (ngram speculation on Metal; Mac-accurate notes for
`swift-1.5-27b` and `qwen4-35b-q4`).** Only `version.go` and `CHANGELOG.md`
conflicted. Inert for the eval profile on every platform, Macs included:
`applyEvalProfile` sets `Ngram = "off"`, so lifting ngram's Metal exclusion never
reaches `serve --eval` — Jobdar Desktop on a Mac launches exactly as before. The
note changes are catalogue text (fresh-build parity). `eval.go` is untouched.

## v1.50.1 — 2026-12-09

Acting on the Mac results of 2026-10-29 (M4 Pro 24 GB, engine b11960), which sat
unapplied until the v1.50 Mac handoff turned them up.

### Changed
- **ngram speculation now runs on Metal too.** It was default-on everywhere except
  Metal, pending a Metal measurement. MEASURED there (ornith-9b, llama-server,
  16K window, temp 0, thinking off): **2.8× on file re-emission** (36.0 → 102.4
  tok/s, 55% draft acceptance, mean accepted run 27.6 tokens) and **flat on fresh
  generation** (36.1 → 36.3), output identical. The draft-*model* mechanisms (MTP,
  DFlash) stay off on Metal, so a Metal launch gets `--spec-type ngram-simple`
  alone — exactly the measured configuration. `ngram = "off"` opts out as before.

### Fixed (catalogue notes — live for every install on push)
- **`swift-1.5-27b`** no longer calls its Q3_K_M rung the one "for 24 GB Macs":
  Q3_K is a slow Metal kernel — MEASURED 8.4 tok/s on the 24 GB M4 Pro, resident
  at a 262K window. The note now says so and points 24 GB Macs at the MoE rungs
  (qwen3.6-35b ~58 tok/s, lfm2.5-24b-a2b ~95). It stays the 16 GB GPU rung.
- **`qwen4-35b-q4`** says Macs need **64 GB** (unified memory holds the whole
  35 GB file and macOS lets the GPU use about 3/4 of it; 48 GB is borderline), and
  carries the 5070 Ti measurement. The README's Qwen 4 paragraph says the same.

## 1.50.0-jobdar.1 — 2026-12-09 (winc-jobdar branch)

**Merge of master v1.50.0 (Qwen 4 in the catalogue, split-GGUF downloads,
`min_engine`, the cuda-13.5 asset rename).** Only `version.go`, `CHANGELOG.md`
and `download.go` conflicted: `winc -d --eval` keeps skipping the MTP/DFlash
heads and the projector, and now also prints master's "engine too old"
warning (no eval model sets `min_engine`, so it stays silent for the desktop).
What reaches the eval profile:
- **The cuda-13.5 rename.** A NEW Jobdar Desktop install on a CUDA 13 driver
  fetches its first (then pinned) engine by these names; with the old
  `cuda-13.4` names it 404'd and silently got the `cuda-12.4` build. Existing
  installs keep their pinned engine (the desktop never runs `winc update`).
- **`HostInputMB`.** The placement gate no longer expects a per-layer
  input-embedding table (`per_layer_token_embd`, which llama.cpp keeps in host
  memory) to show up in VRAM. Gemma 4 E2B — the low-end eval default — carries
  one, so its gate expectation drops by that table: the gate can only get less
  strict, and now matches where the engine actually puts it.
- Split downloads, the `qwen4-35b-q4` entry and `refresh-engine` are inert for
  `serve --eval` (eval models are single files, the desktop never runs
  `winc update`); the catalogue entry is here for fresh-build parity.
`eval.go` is untouched.

## v1.50.0 — 2026-12-09

### Added
- **Qwen 4 in the catalogue: `qwen4-35b-q4`** (Unsloth UD-Q4_K_M, 35.2 GB, large
  tier, not a tier default). Alibaba's first open Qwen 4 (2026-12-03/04): the
  qwen4exp architecture (~56B total / ~3B active MoE, 256 experts, hybrid
  DeltaNet + sparse-indexer attention, per-layer embeddings), 1M-token window,
  text + image + video input, Apache 2.0. The MTP head is baked into the file
  (blk.40 carries the `nextn.*` tensors; GGUF `nextn_predict_layers = 1`), so
  Unsloth's separate `MTP/` heads are redundant for it and the entry is
  `mtp_baked`. Projector: Unsloth's mmproj-F16, auto-fetched. VERIFIED on a 5070
  Ti 16 GB + 32 GB RAM, engine b12977, through `winc serve` + the router: full
  262144 window, 14/41 expert layers packed on the GPU (`--n-cpu-moe 27`,
  15.9 GB VRAM), placement gate GPU-resident, launch bench ~54 tok/s; fresh
  decode 68.6 tok/s (MTP 64% accepted), 64.6 tok/s at 36k depth with ~700 tok/s
  prompt processing; tool call + tool-result round trip (15 of 16 across runs —
  one empty reply on the first request after load, not reproduced in 15
  retries), strict JSON, a coding task with hidden asserts, and image input all
  correct. llama-server holds ~22 GB of system RAM there, so on a 32 GB machine
  winc's team RAM gate runs it as a single model.
- **Split GGUFs download as one model.** Big quants ship in parts
  (`<stem>-00001-of-0000N.gguf`); a catalogue or `[[custom_models]]` file naming
  part 1 now downloads every part (each resumable, GGUF-checked and
  sha256-verified against HF's published digest) into `models/.split`, joins
  them into `<stem>.gguf` with the engine's own `llama-gguf-split --merge`,
  size-checks the joined file (a short join from a full disk is caught, never
  renamed into place) and removes the parts. A failed join keeps the parts, so
  the retry only re-joins. One joined file means every other path — size, GGUF
  metadata, expert sizing, projector pairing, `winc ls`, `winc -r` — sees an
  ordinary model. VERIFIED end to end: a 4B split in two by `llama-gguf-split`,
  served from a local fake HF endpoint: both parts fetched + verified, joined,
  parts removed, second run a no-op, joined file loads and answers; then the real
  Qwen 4 parts joined into the 35.2 GB file.
- **`min_engine` catalogue field: launch refuses a model the engine is too old
  for.** Qwen 4 shares the qwen4exp architecture with Qwen3.8-Flash-Next, so an
  engine from before upstream's "model: qwen4" merge (b12969) loads the file and
  then answers with the wrong graph and vocabulary. `winc -s`/`serve` now stop
  with "needs llama.cpp build b12969 or newer — run `winc update`", and `winc -d`
  warns at download time. An unreadable engine version is not judged.

### Fixed
- **CUDA 13 machines get the CUDA 13 engine again.** Upstream renamed its
  Windows/Linux CUDA 13 archives from `cuda-13.4` to `cuda-13.5`; the old name
  404'd and the download fell silently to the `cuda-12.4` build (the same trap
  v1.47.0 fixed for 13.3 → 13.4). Asset names re-checked against the b13099
  release list (`internal/engine/testdata/llama-assets-b13099.txt`); every
  llama-server flag winc passes was checked against b13099's `--help`. VERIFIED
  live: `winc update -y` on this box fetched `cuda-13.5` (b11960 → b12977).
- **`winc update` refreshes the engine with the NEW binary.** The engine step
  ran in the old process after the rebuild/self-update, so an asset rename only
  reached users on their second update — and that one said "up to date"
  because the tag already matched. It now runs as a hidden
  `winc refresh-engine [-y]` in the just-installed binary (in-process
  fallback), like `winc reconcile`. Updating FROM v1.49.2 or older still runs
  the old step once; the next upstream build (they land daily) brings the
  CUDA 13 build.
- **Expert packing no longer counts a per-layer embedding table as VRAM.**
  llama.cpp keeps `per_layer_token_embd` in host memory whatever `-ngl` says
  (MEASURED on Qwen 4: its 10986 MiB table loads `CPU_Mapped`; the whole CUDA0
  model buffer is 2480 MiB). Counted as resident, it left the pack plan no
  leftover on a 16 GB card: `--cpu-moe`, 9.7 GB VRAM used, ~6 GB idle, ~43 tok/s
  launch bench, 48 fresh. Subtracted (`engine.HostInputMB`) from the pack base
  and from the placement gate's expected resident set: 14/41 layers packed,
  ~54 tok/s launch bench, 68.6 fresh. Ordinary `token_embd` is still counted, so
  every previously measured placement (the Qwen3.6 35B pack) is unchanged.
- **llama-swap's Go sources no longer land in `bin/`.** llama-swap v280's
  release zip ships its changelog package (`changelog.go`, `changelog_test.go`,
  `v200.md`…) beside the binary, and the flat extractor copied everything into
  `<install>/bin` — in a git clone that made `bin/` a Go package of the winc
  module, so `go vet ./...` / `go test ./...` failed there (the test imports a
  module winc doesn't vendor). Extraction now skips `*.go` / `go.mod` /
  `go.sum`, and an engine refresh removes any an older extraction left.
- `winc setup`'s recommended-model download saves under the catalogue's local
  name (it used the repo basename, which differs for entries with a save name).

## 1.49.2-jobdar.1 — 2026-12-01 (winc-jobdar branch)

**Merge of master v1.49.2 (warn when the winc binary is older than the source
beside it).** On this branch the check compares the `-jobdar.N` literal a
worktree build carries with the branch's `version.go`, including the `.N`
counter; jobdar builds are never describe-stamped, so the HEAD-commit match
never applies here. The jobdar desktop's bundled winc has no source beside it,
so it never checks or warns. `eval.go` is untouched; the desktop still never
runs `winc update`, so its engine stays pinned.

## v1.49.2 — 2026-12-01

### Added
- **winc warns when its binary is older than the source next to it.** A clone
  updates its source with `git pull` but runs a built binary, and the two drift
  apart when the source moves without a rebuild: a pull or a commit made in the
  winc folder, or a rebuild that couldn't replace a running winc. Observed the
  day this shipped: v1.49.0 (Bypass Permissions in the Shift+Tab cycle) was
  committed in the install folder, the binary stayed 1.48.1, and the next
  `winc -s claude` silently ran the old code with no Bypass. Now `winc -s`,
  `serve`, `restart`, `-v`, `doctor` and `check` compare the running version
  with `internal/cli/version.go` in the winc folder and, when the source is
  newer, print one line naming both versions and the fix (`winc -u`). The line
  goes to stderr, so `winc -v`'s output is unchanged for anything that reads
  it. A build stamped from an untagged release commit (`git describe` reads
  "1.49.1-2-gabc1234" while the source already says 1.49.2) is matched by its
  commit against the source's HEAD, so a fresh `winc -u` never nags. winc-jobdar
  builds compare their `-jobdar.N` counter too. Installs without source beside
  the binary (prebuilt downloads, the jobdar desktop's bundled winc) never see
  it. VERIFIED with real builds against this repo's source: stamped 1.48.1
  warned on stderr with stdout still `winc 1.48.1`; 1.49.0 and a describe
  stamp of HEAD stayed silent; a describe stamp of another commit warned;
  a binary with no source beside it stayed silent.
## 1.49.1-jobdar.1 — 2026-12-01 (winc-jobdar branch)

**Merge of master v1.49.1 (engine extract writes temp + rename).** Applies to
this branch's `winc update` too: updating the engine while `winc serve --eval`
is running on :8080 no longer leaves a `llama-server` that macOS kills on start
(the 2026-12-01 Mac b11960 -> b12774 update hit exactly this). `eval.go` is
untouched; the desktop still never runs `winc update`.

## v1.49.1 — 2026-12-01

### Fixed
- **`winc update -y` no longer breaks the engine on macOS while a server is
  running.** The extractor rewrote each binary and dylib in place. When a
  running `llama-server` (for example `winc serve`) still had a dylib loaded,
  macOS kept the old code signature attached to that file, so every new
  process that loaded the rewritten file was killed on start (exit 137, no
  output) even though `codesign -v` passed. The update then printed "engine
  refreshed" instead of "engine updated to bNNNNN", and the next launch
  decided the Metal backend was incompatible and deleted `llama-server`.
  Each file is now written to a temp file next to it and renamed into place,
  so it's a new file and the running server keeps the old one. Reproduced
  and verified on an M4 Pro: b11960 serving, `update -y` to b12774, new
  `llama-server --version` runs and the old server stays healthy. Test:
  TestExtractReplacesNotTruncates.

## 1.49.0-jobdar.1 — 2026-12-01 (winc-jobdar branch)

**Merge of master v1.49.0 (Bypass Permissions mode via `[claude]
permission_mode`, `--` passthrough to the agent).** Inert for jobdar's desktop:
it runs `winc serve --eval` and never launches Claude Code, so no permission
flag is ever added there. `winc -s` on this branch gets both like master.
`eval.go` is untouched; the desktop still never runs `winc update`, so its
engine stays pinned.

## v1.49.0 — 2026-12-01

### Added
- **Bypass Permissions mode on local models.** Claude Code only offers Bypass
  Permissions (no approval prompts at all) when it's started with a
  dangerous-permissions flag, and winc never passed one, so the mode was
  missing from Shift+Tab in every winc session. The new `[claude]
  permission_mode` setting in `winc.toml` picks the flag: `allow_bypass`
  (the default) adds `--allow-dangerously-skip-permissions`, so Bypass
  Permissions is in the Shift+Tab cycle but sessions still start in normal
  mode; `bypass` adds `--dangerously-skip-permissions` and starts in it;
  `default` adds nothing. Applies to single, `--multi` and team launches.
  Existing `winc.toml` files get the `[claude]` section on the next update
  (a missing key counts as `allow_bypass`).
- **`--` passes flags to the agent.** `winc -s claude <model> -- <flags>`
  hands everything after `--` to Claude Code (or OpenCode/OpenClaw) as-is,
  after winc's own arguments, e.g. `-- --continue`. A permission flag there
  (`--dangerously-skip-permissions`, `--allow-dangerously-skip-permissions`,
  `--permission-mode ...`) replaces the config's for that launch.

## 1.48.1-jobdar.1 — 2026-12-01 (winc-jobdar branch)

**Merge of master v1.48.1 (winc-launched Claude Code opts out of auto mode's
server-side checks).** Inert for jobdar's desktop: it runs `winc serve --eval`
and never launches Claude Code, so the new launch-environment variable is never
set there. `winc -s` on this branch gets it like master. `eval.go` is untouched;
the desktop still never runs `winc update`, so its engine stays pinned.

## v1.48.1 — 2026-12-01

### Fixed
- **No more "this session isn't eligible" notice in auto mode.** Claude Code
  2.1.327+ moved auto mode's safety checks onto Anthropic's own model servers,
  where they run free beside Anthropic's models. A winc session talks to
  llama-server on your machine, which has no such checks, so it can never
  qualify. Claude Code noticed at the first action it would check, stopped on
  "this session isn't eligible because your requests go through
  127.0.0.1:<port>", and waited for Enter before falling back to its own
  classifier requests. Those fallback requests already went to the local model
  through the router, so nothing was ever billed. winc now sets
  `CLAUDE_CODE_AUTO_MODE_SERVER=0` for every Claude Code it launches (single,
  multi and team sessions), which picks that fallback up front: no notice, no
  pause, and requests no longer carry the server-check beta or the
  `safeguards` field the local model can't use. A value you set yourself is
  kept. VERIFIED on Claude Code 2.1.333 through winc's own launch code against
  a local endpoint that returns no check results, as llama-server does: the
  v1.48.0 environment printed the notice word for word and sent `safeguards`
  plus the `dangerous-tool-use-2026-09-03` beta; the v1.48.1 environment
  printed nothing and sent neither; both ran the same local safety-check
  requests and completed the tool call. Anthropic's docs call the variable
  temporary, and their changelog says a later release removes the fallback.
  After that, auto mode in any local session will ask about or deny each action
  it would have checked; nothing on the winc side can change that.
## 1.48.0-jobdar.1 — 2026-10-29 (winc-jobdar branch)

**Merge of master v1.48.0 (q4_0 KV for offloaded MoE, warning on explicit slow KV
types, launch bench warms the server).** What reaches jobdar: the **launch bench
fix** — `winc serve --eval` measures its `decode:` line after one throwaway
request, so the number the desktop's engine log shows is the warm speed, not the
cold first request's (which read 2–3x low on loads with weights in RAM). The two
KV-policy changes are inert for the eval profile: it pins `cache_type = "q8_0"`
and a 16384 window on small, fully resident dense models (no MoE, no expert
offload), and q8_0 is one of the full-speed types, so no warning prints. `eval.go`
is untouched by the merge; the picker stays gemma4-e2b / qwen3.5-2b / qwen3.5-4b.
The desktop still never runs `winc update`; its engine stays pinned.

## v1.48.0 — 2026-10-29

The KV cache-type re-bench on engine b11960 (4B and 9B dense, 35B MoE through
`winc serve`; report `winc-kv-rebench-2026-10-28.md`) confirmed the q8_0 floor
and the symmetric q4_0 downshift on the current engine, measured two policy
gaps, and caught the launch speed line reading a cold server. All three ship
here. Measured on the 5070 Ti 16 GB, engine b11960 (cuda-13.4).

### Changed
- **A MoE launch with offloaded experts now takes a q4_0 KV cache** (`cache_type
  = "auto"`; it kept q8_0 before). On a packed MoE every KV byte the window
  doesn't need is an expert layer back on the GPU, and q4_0 is near-lossless on
  today's engines: vs f16 it costs +0.14% perplexity on the 4B, +0.23% on the 9B
  and +0.29% on the 35B (wikitext-2, 16k context; inside the estimate's error),
  the gap SHRINKS with context rather than growing, and decode at 64k depth
  equals f16 — upstream's Hadamard KV rotation does that work (switching it off
  doubles the q4_0 loss and shows no throughput cost on this card). MEASURED on
  `qwen3.6-35b-q4-mtp` at the 262144 window, MTP on, through `winc serve`:
  q8_0 packs 11/41 expert layers → 55 tok/s fresh / 64 at 28k / 65 at 56k / 60
  at 84k prompt tokens, prompt processing 922 tok/s; **q4_0 packs 15/41 → 61 / 70
  / 64 / 64, prompt processing 1135 tok/s** (+8–10% decode fresh and at 28k,
  flat deeper, +15–23% prompt processing); f16 packs 2/41 and still decodes 54,
  so the 35B's pace on this card is set by the expert traffic over the bus, not
  the cache type — a real but modest win. A remembered launch whose KV type the
  current policy no longer produces (the old q8_0 for an offloaded MoE) misses
  the memo and re-measures once (`memoCacheTypeCurrent`; the memo fingerprint
  hashes the configured `auto`, not the resolved type). `cpu_moe = "on"` and
  explicit `cache_type` values behave as before. Workers still pin q8_0.
  VERIFIED live on this box: the first `winc serve qwen3.6-35b-q4-mtp` after the
  update missed its q8_0 memo, re-walked once and landed `--cache-type-k q4_0`,
  15/41 expert layers packed, 262144 window (15.6 GB VRAM); the second launch
  replayed it in one load.
- **Explicit slow KV types warn at launch.** winc passes an explicit `cache_type`
  through untouched, so a hand-set type without a full-speed kernel on the CUDA
  prebuilts walked in silently. MEASURED (llama-bench, 4B and 9B, prompt depth 0
  / 16k / 64k): `q5_0`, `q5_1` and `q4_1` run on a slow flash-attention kernel —
  equal to f16 fresh, then 132 vs 164 tok/s at 16k and **70 vs 122 at 64k (−40%)**,
  for at most 0.1% better perplexity than q4_0; `iq4_nl` has NO flash-attention
  kernel, so attention runs on the CPU — prompt processing **357 vs 9971 tok/s**,
  decode 16 tok/s at 16k depth (the mixed-pair cliff from v1.33 again). Setting
  any of those, or a mixed `k/v` pair, now prints one warning naming the measured
  cost and the fix; the value is still honored. `iq4_nl` now sizes like q4_0 in
  the context math (both 4.5 bits per weight; it sized as q8_0 before). The toml
  template comment and the README list the types to avoid.

### Fixed
- **The launch speed line measured a cold server.** `decode: ~34 tok/s at 262144
  context - below the 40 tok/s baseline` on a healthy 35B launch that decodes
  55–70 warm: the first request after a load is not a speed measurement — the
  engine mmaps the weights it keeps in RAM (a packed MoE's offloaded experts, a
  dense FFN spill, every CPU-only or unified-memory load), and they page in as
  each expert or block is first touched. MEASURED on the 35B with 30/41 expert
  layers in RAM: the cold first request read **251 tok/s prompt / 21 tok/s decode;
  the next requests 72–79 decode and ~900+ prompt**. That cold number printed as
  a sub-baseline warning, went into the launch memo and the `.claude-local`
  agent notes, and sat within 2x of the placement gate's 150 tok/s prompt floor
  — on a slower box the gate would have REJECTED a healthy window and stepped the
  ladder down for nothing. The gate bench and the small launch bench now run one
  throwaway request first (`warmServer`: a 2.5k-token prompt where the gate's own
  prompt size is affordable, a tiny one on the ungated path), on a prompt whose
  words differ from the measured request's so the server's prompt cache can
  never fake the number; a warm-up that itself drags past the sick threshold is
  the gate's verdict and skips the bench. Both bench prompts now ask for a few
  sentences of prose instead of "repeat this word" / "count to 30": speculative
  decoding (MTP, ngram) accepts a counting answer almost token-for-token and read
  30–40% above what real output decodes at. Cost: one extra short request per
  launch (~1 s on a GPU; a few seconds on a CPU box). VERIFIED live: the same 35B
  launch now prints `decode: ~53 tok/s (prompt ~474 tok/s)` cold and `~56 (prompt
  ~546)` on the memo replay, against 62 tok/s fresh and 70 at 28k depth measured
  right after with a 350-token answer — the line is now a lower bound of the
  real speed instead of a third of it.
## 1.47.0-jobdar.1 — 2026-10-28 (winc-jobdar branch)

**Merge of master v1.47.0 (engine audit vs llama.cpp v0.8.0, partial-fit FFN
placement, MTP with vision from b11960, LFM2.5 template patch, lfm2.5-24b-a2b).**
What reaches jobdar: the **download-name fix** (`cuda-13.3` -> `cuda-13.4`,
`rocm-7.2` -> `rocm-10.0`) applies to every engine fetch, including the pinned
build jobdar's `winc_manager` installs (the b11146 assets already carry the new
names), so CUDA-13 machines get the CUDA-13 build instead of silently falling to
12.4; llama-server now runs at `-lv 4`, so the desktop's engine log shows the
load/placement lines. Nothing else touches the eval profile: its picker stays on
gemma4-e2b / qwen3.5-2b / qwen3.5-4b (small, fully resident, no MTP, no FFN
spill), the new catalogue entry is `mid`, and `eval.go` is untouched by the merge.
The desktop still never runs `winc update`; its engine stays pinned.

## v1.47.0 — 2026-10-28

The 2026-10-28 roadmap check turned into a release: the engine audit against
upstream llama.cpp v0.8.0 (build b11960) found two stale download names and a
rejected flag, the clean-GPU bench of `swift-1.5-27b` exposed an unverified
placement path, and a new mid-tier MoE joins the catalogue. Measured on the
5070 Ti 16 GB, engine b11960 (cuda-13.4), unless noted.

### Fixed
- **CUDA-13 machines were silently getting the CUDA 12.4 build.** Upstream renamed
  its Windows CUDA archive `cuda-13.3` → `cuda-13.4` at b11146 (Sep 2026); winc
  still asked for the old name, the 404 fell through to the next candidate without
  a word, and every CUDA-13 box (this one included, driver 13.4) has run the 12.4
  build since. Same story for Linux ROCm (`rocm-7.2` → `rocm-10.0`). Both names
  fixed; the Linux CUDA prebuilts upstream now ships (`ubuntu-cuda-12.8-x64`,
  `ubuntu-cuda-13.4-x64/arm64`, each with its cudart companion) are offered
  driver-matched ahead of Vulkan, and Windows-on-ARM gets the `win-vulkan-arm64`
  build between Adreno OpenCL and CPU. New test `TestLlamaCandidatesExistUpstream`
  checks every archive winc can ask for against the real b11960 asset list
  (`internal/engine/testdata/`), so the next rename fails the build instead of a user.
  Verified live: `winc update -y` on this box went b11429 → b11960 and landed the
  cuda-13.4 build on the second pass (the first pass, still running the old code,
  reproduced the 404 → 12.4 fallback exactly).
- **A partial-fit dense model now gets winc's FFN-spill placement, not the engine's
  unverified whole-layer spill.** A dense model whose weights sit on the card but
  whose window does not (`swift-1.5-27b` Q3_K_M, 13.4 GB, on 16 GB at the 98304
  bottom-target window) used to launch with `-ngl` omitted and no placement gate:
  the engine parked whole layers in RAM, whose attention and KV then streamed
  through RAM too. MEASURED: 15 tok/s fresh, 8.6 at 20k depth, and 2.7 on one
  launch where the driver paged instead. The ladder now plans the fewest trailing
  blocks' FFN weights in RAM first (`engine.PartialFitFFNPlan`), pins everything
  else, and gate-verifies it: the same launch is now **30 tok/s fresh, 24.7 at
  20k depth** (4/64 layers' FFN in RAM; gate 5/5 through the router). The engine
  placement remains the fallback when even every FFN in RAM can't hold the window.
- **The decode report names the placement** — `decode: ~28 tok/s at 98304 context
  - 4 layers' FFN weights in RAM, attention + context on GPU - below the 40 tok/s
  baseline`, or `- layers spilled to RAM by the engine (decode decays as the
  context fills)`, or `- MTP draft off to afford the window` — so a low number
  explains itself instead of reading like a slow card.
- **`winc -s cli` passed `-cnv`, which llama-cli rejects** (`invalid argument`, at
  b11429 and b11960 alike: the flag is registered for the completion example
  only). Dropped; conversation mode is automatic with a chat template.
- **The KV-cache probe memo (`.winc-kvprobe`) is now keyed by engine build.** A
  "q4 gains nothing" verdict measured under one build stuck through an engine
  refresh; buffer sizes change between builds.
- **Thinking actually turns off on templates that open the thinking turn
  themselves.** Every no-think signal winc and llama-server have — the router's
  adaptive `chat_template_kwargs.enable_thinking=false`, the server's `--reasoning
  off` — reaches the template as the `enable_thinking` kwarg, and LFM2.5's
  template has no such switch: its generation prompt ends in `<think>`
  unconditionally, so every request thought through its whole `max_tokens` and
  answered nothing (MEASURED: a 300-token JSON reply, 300 tokens of reasoning, no
  text). winc's template-patch mechanism (the one that already removes Qwen3.5's
  parser-breaking system guard) now also makes such an opener conditional, the way
  Qwen3's own template does it — an empty closed thinking block when
  `enable_thinking` is false. MEASURED on the patched LFM2.5: `--reasoning off`
  answers JSON directly (end_turn, 69 chars), tool calls intact, thinking still
  there when enabled. Templates that already carry the switch (Qwen, Gemma) are
  untouched. `TestForcedThinkOpenPatch`.

### Changed
- **MTP stays on beside a loaded vision projector from engine b11960.** Upstream
  fixed the draft-with-image-batches path in October 2026 (#30257, #30397);
  MEASURED on the 27B + projector: the image request answers, 72% draft
  acceptance, **80 vs 52 tok/s** without the draft. `engine.MTPRidesWithVision()`
  gates it on the installed build (≥ 11960, the verified one; older engines keep
  the vision-drops-MTP rule, its `[MTP: no vision]` badge and warnings, which now
  print only where they apply). **DFlash still yields to vision**: its draft still
  500s on image requests on b11960 (re-measured with the 4B head).
- **llama-server runs at log verbosity 4** (`-lv 4`) when the engine has the flag,
  so `llama-server.log` and `winc logs --bundle` carry the model-load lines
  (`load_tensors: offloaded N/N layers`, per-device buffer sizes, KV/compute
  buffers). The engine's default (3) keeps only the server's own lines — the
  2.7 tok/s launch above was chased with a log that said nothing about where the
  model landed. ~120 KB for a load plus a dozen requests.
- Upstream now ships semver tags beside build tags (v0.8.0 = b11960); winc follows
  the `nightly-tag.txt` pointer as before. Every flag winc passes or probes exists
  on b11960; `/health`, the overflow error shape, `timings`, `/v1/messages` and
  its event names are unchanged; llama-server's new default port (9931) does not
  matter because winc always passes `--port`.

### Added
- **`lfm2.5-24b-a2b` — LiquidAI's LFM2.5-24B-A2B joins the `mid` tier** (Oct 13 2026;
  24B total, ~2.5B active: 64 experts, 4 used, 2 dense lead blocks, `lfm2moe`
  hybrid short-conv/attention arch, 131K ctx, text-only; official day-one GGUF from
  LiquidAI's own repo, Q4_K_M 14.5 GB; LFM Open License v1.0 — free incl. commercial
  use under US$10M revenue, not Apache). MEASURED through `winc serve` on the 16 GB
  card: expert packing keeps 33/38 layers' experts on the GPU, the full **131072
  window**, **~145 tok/s at launch, 180 fresh, 156 at 20k depth, 120 at 60k**,
  prompt 3.5–5.5k tok/s; tool_use + tool_result round trip, strict JSON,
  `parse_duration` and `LRUCache` all pass; thinking obeys winc's budgets (512 →
  ~500 reasoning tokens then the answer) and the budget-0 off switch. Placed as an
  **option, not the default**: `qwen3.6-35b` keeps the tier until LFM is measured on
  real agent sessions, it is verbose (a 30-line function runs 2–4k tokens with
  reasoning on; give it `max_tokens` room or run it with reasoning off), and the
  licence is not Apache. The tier's fastest decode by ~3x.

### Roadmap check (no code)
- `swift-1.5-27b` on 16 GB: gate 5/5, resident ceiling 39.6 tok/s up to a ~64k
  window on b11429 (52 on b11960); at the 98304 window it is now the FFN-spill
  launch above. `qwen3.6-35b-q4-mtp` keeps the default. v1.46.0 tagged + released.
- Mac v1.42–1.45 test closed (all legs PASS). 12 GB-class gap still open; the
  Qwen3.8-27B DFlash2 head exists (z-lab) but needs ~2.3 GB VRAM — a 24 GB+ item.
- Adaptive draft length, `/slots clone_to` and disaggregated prefill are NOT on
  upstream master; no new KV cache types; Hadamard rotation on by default.

## 1.46.0-jobdar.1 — 2026-10-19 (winc-jobdar branch)

**Merge of master v1.46.0 (catalogue: Swift 1.5 Qwen3.8-27B, three rungs).**
Data-only for jobdar: three `mid`/`large` entries the eval profile never
auto-picks (its picker stays on gemma4-e2b / qwen3.5-2b / qwen3.5-4b), and
`catalog.Update()` reads master's catalogue for every install regardless of
branch, so the embed here only keeps a fresh branch build at parity. No change
to `serve --eval`; `eval.go` untouched by the merge.

## v1.46.0 — 2026-10-19

Catalogue addition: UkisAI's Swift 1.5 post-train of Qwen3.8-27B, as three rungs
beside the base line.

### Added
- **`swift-1.5-27b` (`mid`, Q3_K_M 13.4 GB) / `-q4` (`large`, Q4_K_M 17.4 GB)
  / `-q5` (`large`, Q5_K_M 20.9 GB) — UkisAI's Swift 1.5 Qwen3.8-27B (Sep 16
  2026)**, a reasoning-efficiency post-train (RL + on-policy distillation) of
  Qwen3.8-27B that keeps the base's `qwen35` arch, tokenizer, 262144 trained
  context and vision projector family. **The MTP head is baked into every
  quant** (`nextn_predict_layers = 1`, `block_count` 65 — verified on the
  Q3_K_M, Q4_K_M and IQ3_XS headers, identical to the base's UD-Q3_K_XL), so
  v1.40.0's metadata detection applies unchanged and the entries carry
  `mtp_baked` for the `[MTP: no vision]` badge. Published against the base
  under one protocol (BF16, five seeds): **58.5% fewer thinking tokens**
  (median, GPQA-Diamond) at 88.59 vs 88.28, **LiveCodeBench v6 81.71 vs
  76.76**, **Terminal-Bench 2.1 72.13 vs 69.21**; math a touch lower (AIME
  2026 96.00 vs 98.67). The saving holds at every `reasoning_effort` the
  authors tested, which is the point for an agent harness that pays for every
  thinking token. Licence: **Swift Open License v1.0** — personal, research and
  commercial use free up to US$1M gross annual revenue (affiliates included),
  enterprise licence above; the Qwen components stay Apache 2.0; the GGUF repo
  is not gated. The files are UkisAI's own plain llama.cpp K-quants (no imatrix,
  no Unsloth Dynamic set for this model), so each rung is about 1 GB larger
  than the base's UD rung at the same label: the Q3_K_M is the 16 GB-GPU rung,
  the Q4_K_M needs 20 GB+. The sampling profile is picked from the filename,
  which still contains `qwen`, so the rungs get the Qwen profile like the
  base. **Unmeasured on winc's coding set**, so `qwen3.6-35b` /
  `qwen3.6-35b-q4` keep both tier defaults and the notes say so. VETTED LIVE
  on the 5070 Ti through the new binary: `winc -d swift-1.5-27b` fetched the
  Q3_K_M (sha256 ok), reported the baked MTP head and the no-vision trap, and
  auto-fetched the projector under its family-prefix name; `winc serve` paired
  the projector (`[MTP: no vision]` badge in `winc ls`, "MTP speculation is
  OFF" in the launch log, the engine listing the `blk.64.nextn` head tensors
  as unused), opened a 98304-token window, answered a coding prompt with a
  correct `is_palindrome` after 723 characters of thinking, and returned a
  well-formed `get_weather` tool call with `finish_reason = tool_calls`. The
  measured ~9 tok/s decode is NOT this rung's number: the card had only ~11 GB
  free (the jobdar eval server held the rest), so the 13.4 GB file ran partly
  from system RAM. A clean-GPU bench and the coding gate are the open items.
- Tests: the two baked-MTP tests now take their alias list from one helper
  (`bakedMTPLine`) that names the Swift rungs, with the minimum count raised
  to nine.
- README tier table, roster sentence and the baked-MTP paragraph name the new
  rungs.

### Watched, not added
- **`Swift-1.5-Qwen3.8-27B-GSQ-RCO-GGUF`** — UkisAI's compact 8–12 GB
  mixed-precision rungs (ISTA-DASLab GSQ/RCO per-tensor allocations, refined
  on Swift; IQ3_S-mtp 12.1 GB at KLD 0.051 vs BF16). Not catalogued: the plain
  files DROP the MTP head (`block_count` 64; only the `-mtp` files keep it),
  and the authors ship no verified vision projector for that release, so in
  winc's auto-vision flow they would be a hand-verified pairing. Revisit once
  the standard rungs are measured.
- The GGUF headers' `general.name` reads `Miroslav 1.0` (an internal UkisAI
  name). winc never displays `general.name`, so nothing changes; noted so a
  reader of `winc detect`'s raw metadata is not surprised.

## 1.45.0-jobdar.1 — 2026-10-09 (winc-jobdar branch)

**Merge of master v1.45.0 (no download from a closed stdin, installer PATH note
gone, per-directory PATH removal).** Inert for jobdar: the desktop's winc_manager
runs only `winc -d <model> --eval` and `winc serve --eval <model>` — never `winc
update` — so its engine stays PINNED to the build that first `serve --eval`
fetched, by design (an engine change under the eval profile is a deliberate
jobdar release decision, not something to track upstream automatically). The
new `winc update -y` matters only if the desktop ever starts running `winc
update` unattended. `serve --eval` has no prompts and is unaffected; eval.go
byte-identical; full suite green; serve --eval smoke on a scratch port answered
JSON-mode and `winc stop` found it.

## v1.45.0 — 2026-10-09

### Fixed
- **No download ever happens because stdin was closed.** Four prompts still
  took their default "yes" from end-of-file when winc ran from a pipe or a
  script (the way setup's model download did before v1.43.0): the MTP and
  DFlash drafter-head offers during `winc -d`, the team worker download at
  launch, and the engine refresh in `winc update` (which also took "no" from
  EOF, silently skipping the refresh). Each now checks for a terminal first;
  non-interactive runs print what was skipped and the command that opts in:
  `winc -d <alias> -y` for the heads, `winc -d <alias>` for a worker (the tier
  falls back to the main model for that launch), and the new **`winc update
  -y`** for the engine.
- **`winc install claude` no longer ends with the installer's "not in your
  PATH" note.** `claude install` checks its OWN environment for `~/.local/bin`
  and printed the note (the first thing a new user read) even though winc
  recorded the directory right after — the recorded entry is not live in the
  running process. The installer child now gets the destination on its PATH
  up front; the persistent record still follows as before.
- **`winc uninstall` takes only winc's PATH entries.** The Unix removal
  deleted the whole fish drop-in and dropped every `# winc.cpp PATH` marker
  line regardless of directory, which since v1.42 could orphan Claude Code's
  `~/.local/bin` export (its block lost the marker and stopped counting as
  recorded, so the next `winc install claude` would have appended it again).
  Removal is now per directory in the rc files and the drop-in, which is
  deleted only when nothing of winc's is left. The uninstaller also removes the
  `.opencode-local` sandbox it creates, and says what it never touches: Claude
  Code itself (a `winc install claude` is the official install, not a winc
  component) and its PATH record.
- Tests: the installer's child-PATH helper (prepend, keep, no duplicate,
  create), and per-directory removal leaving the other directory's rc block
  and fish block intact and still recorded.

## 1.44.0-jobdar.1 — 2026-10-07 (winc-jobdar branch)

**Merge of master v1.44.0 (`winc -s openclaw` configures OpenClaw).** Inert for
the eval profile: `serve --eval` launches no agent, so OpenClaw's config is never
touched and the new on-exit hook never runs; `router.Start`'s `addr` parameter is
now IDENTICAL on both branches (master adopted the branch's signature), so the
eval profile's pinned router needs no branch-only change any more. winc_manager
contract untouched; eval.go byte-identical; full suite green; serve --eval smoke
on a scratch port answered JSON-mode and `winc stop` found it.

## v1.44.0 — 2026-10-07

### Fixed
- **`winc -s openclaw <model>` now actually runs OpenClaw on that model.**
  OpenClaw reads its model providers only from its own config (openclaw.json);
  the `ANTHROPIC_*` environment winc exports for Claude Code means nothing to
  it, so the launch opened a TUI that still talked to whatever provider the user
  had configured (on this box: an Ollama model). winc now writes, through
  OpenClaw's own CLI and check-then-act against `openclaw config get` (an
  unchanged launch rewrites nothing): `models.providers.winc` — an
  `anthropic-messages` provider at winc's endpoint listing the launched model
  with its REAL context window and output cap — and
  `agents.defaults.model.primary = "winc/<alias>"` for the session, **restored
  to the previous value when the agent exits**, on Ctrl-C too (a new on-exit
  hook; `os.Exit` skipped the defers). For this the router is pinned to the
  winc.toml port and llama-server moves to an ephemeral one (the eval
  profile's arrangement; `router.Start` gained the branch's `addr` parameter),
  so the endpoint in OpenClaw's config stays valid across launches. OpenClaw's
  gateway reads its config at start, so the launch prints the one-time hint
  (`openclaw gateway run` / `openclaw gateway restart`).
- **OpenClaw search, verified for real.** OpenClaw exposes winc's MCP tool as
  **`winc__web_search`** (server prefix + double underscore) BESIDE its own
  built-in `web_search`, which runs client-side and works key-free — so on
  OpenClaw the built-in tool was never dead; winc's adds the configured
  Brave / SearXNG backend. Live, in an isolated OpenClaw profile against
  `winc serve`: `openclaw agent --local` on `winc/qwen3.5-4b` answered the
  llama.cpp repo URL with `toolSummary {calls: 1, tools: ["web_search"]}`
  (built-in; control run with the MCP server unset gave the same) and, asked
  for `winc__web_search` by name, with `tools: ["winc__web_search"]` plus the
  matching `winc-search.log` line. The v1.43.0 note that claimed OpenClaw's
  built-in search was dead is corrected in the README.
- E2E on the 5070 Ti box, isolated OpenClaw profile with its own gateway
  (`gateway.mode local`, token auth, `openclaw gateway run --port 18799`):
  `winc -s openclaw qwen3.5-4b --noteam` wrote the provider at the pinned
  port 8099 with context 262144 / max output 65536, set the default model,
  the TUI connected (status line `tokens ?/262k`); `openclaw agent --local`
  through the live launch returned `toolSummary {calls: 1, tools:
  ["winc__web_search"], failures: 0}` and the repo URL; ending the TUI
  restored the default (`Config path not found`), stopped the engine and
  freed the port.
- Tests: the whole register/restore flow against a recorded fake `openclaw`
  (fresh config → provider written + default switched + restore unsets;
  previous default restored; unchanged provider not rewritten, a changed
  window is; missing binary → no calls), provider matching with the redacted
  key and defaulted fields.
- Mac: a step-by-step test handoff for v1.42–v1.44 is in the iCloud File
  Transfer folder (`winc-v1.44-mac-test-2026-10-07.md`).

## 1.43.0-jobdar.1 — 2026-10-06 (winc-jobdar branch)

**Merge of master v1.43.0 ("web search works on local models") plus its docs
follow-up.** Inert for the eval profile: `winc serve --eval` launches no agent,
so no MCP server is registered, no permissions are touched and no OPENCODE /
OpenClaw config is written; the jobdar desktop's `winc_manager` contract
(`serve --eval` on the winc.toml port, `/v1/messages` + `/v1/chat/completions`)
is untouched. The `[search]` section is appended to winc.toml by the
reconcile step like any other new section and is ignored under --eval.
`winc update` now reconciles with the freshly installed binary (hidden `winc
reconcile`); the jobdar self-update guard still fires (suffix kept, pinned by
`update_jobdar_test.go`). eval.go byte-identical; full suite green; serve --eval
smoke on a scratch port answered a JSON-mode request.

## v1.43.0 — 2026-10-06

### Fixed
- **Web search works on local models.** Root cause: Claude Code's built-in
  `WebSearch` is not a client-side tool — it is executed **server-side by
  Anthropic's API**. Under winc the "API" is llama-server, which has no search
  backend, so every query came back as **0 results with no error**, and winc had
  been pre-approving exactly that tool since the sandbox was introduced. (WebFetch
  worked all along because Claude Code runs it client-side.) Nothing in winc ever
  executed a search; the allowlists were the only mentions.
- **The fix: winc ships its own search tool and denies the dead one.** A new
  stdio MCP server, `winc mcp-search` (stdlib JSON-RPC: `initialize`,
  `tools/list`, `tools/call`, `ping`), serves one tool, `web_search`
  (`{query, max_results?}` → numbered title / URL / snippet). It is registered
  at every `winc -s claude` launch as the server **`winc`** through
  `--mcp-config .claude-local/mcp.json`, pointing at the running winc binary's
  own path (regenerated each launch like the agent notes, so a moved folder
  never breaks it; the user's cloud Claude Code config is never touched), and
  reaches the model as **`mcp__winc__web_search`**. Backends from the new
  `[search]` section: `provider = "auto"` (default) picks Brave when
  `brave_api_key` (or `BRAVE_API_KEY`) is set, else SearXNG when `searxng_url`
  is set, else DuckDuckGo's HTML endpoint (no key); explicit
  `brave | searxng | duckduckgo | off`. **Failures are loud**: a 429, a
  CAPTCHA / bot-challenge page, any HTTP error, a timeout (10 s per request)
  or a page that no longer parses returns a tool error naming the cause —
  never an empty list; a genuine empty answer says "No results". Real browser
  User-Agent, results default 5, hard cap 10. `winc mcp-search --query "<q>"`
  runs one search from the terminal to check a backend or key; every call is
  logged to `winc-search.log` (shown by `winc doctor` / `winc logs`).
- **Permissions migrate.** `preApprovedTools` now names `mcp__winc__web_search`
  instead of `WebSearch`, and `ensureToolPermissions` — append-only until now —
  also moves `WebSearch` out of `permissions.allow` into `permissions.deny` on
  existing sandboxes, so the model is never offered the tool that returns
  nothing. Idempotent; the user's other allow/deny rules are kept verbatim.
  With `provider = "off"` nothing is registered and the rules are left as they
  were.
- **Team mode keeps search.** The default `worker_tools` / `sonnet_tools` name
  `mcp__winc__web_search`; existing `winc.toml` files are migrated by
  `winc update` (`MigrateToolLists` inserts it after `"WebSearch"` — the one
  deliberate in-place edit of the reconcile step, idempotent) and the `[search]`
  section is appended by the usual missing-section sync; until then `Load`
  carries the tool in memory so workers are never stripped of it. The router's
  `infoTools` include it, so a research subagent carrying it still counts as
  information-only and stays pinned to its worker instead of escalating to the
  head. The shipped `research` agent's `tools:` line and prose name the new tool.
- **Diagnostics.** `winc doctor` reports the resolved provider and whether a key
  / URL is set (read-only, no network); the agent notes (`.claude-local/CLAUDE.md`)
  tell the model to search with `mcp__winc__web_search` and that the built-in
  WebSearch is unavailable locally.
- **Also in this release:** `winc setup` no longer auto-downloads the
  recommended model when it is run from a pipe or script (`Confirm` answered
  its default "yes" to end-of-file; a redirected setup pulled a 13 GB model
  unasked) — it prints the `winc -d` command instead; the wizard's step counter
  reads 1..7 consistently.
- Tests: per-backend parsing from fixtures (a captured DuckDuckGo page, Brave
  and SearXNG JSON), the error paths (429, CAPTCHA page, timeout, unparsable
  page vs DDG's own no-results marker), MCP handshake + `tools/list` +
  `tools/call` round trip + tool-error shaping + JSON-RPC error codes,
  permission migration (allow → deny, idempotent, user rules kept, off leaves
  rules), `MigrateToolLists` + `Load` backfill + `[search]` sync,
  `WriteMCPConfig` regeneration, agent-notes line, `infoOnlyRequest` with the
  new tool name.
- E2E on the 5070 Ti box (scratch home, port 8099, prompt piped so Claude Code
  ran in print mode): `winc -s claude qwen3.5-4b --noteam` (adaptive),
  `--reasoning off` (router bypassed), and `qwen3.5-9b --team` all answered
  "https://github.com/ggml-org/llama.cpp" after one `mcp__winc__web_search`
  call each (winc-search.log: `provider=duckduckgo query="llama.cpp official
  GitHub repository" n=5 results=5`, ~0.8-1.1 s); in team mode a `research`
  subagent launched via the Task tool searched through the same tool from the
  4B worker (router stats `main=4 sonnet=2`) and the head reported its answer.
  The sandbox settings after launch: allow = [mcp__winc__web_search, WebFetch,
  Read, Grep, Glob], deny = [WebSearch]; mcp.json pointed at the running binary.
- **OpenCode and OpenClaw get the same tool.** `winc -s opencode` writes
  `.opencode-local/opencode.json` (the local MCP server `winc` → tool
  `winc_web_search`, plus the anthropic provider's `baseURL` pointed at winc's
  endpoint — as `<router>/v1`, because OpenCode's Anthropic client appends
  `/messages` to it; a bare origin 404s at llama-server — which the env-only
  launch never did for OpenCode) and passes it as
  `OPENCODE_CONFIG`, which OpenCode merges between its global and project
  config — the user's own OpenCode config is untouched. `winc -s openclaw`
  registers `mcp.servers.winc` through OpenClaw's own CLI (`openclaw mcp set
  winc {"command": "<winc>", "args": ["mcp-search"]}` — OpenClaw has no
  per-launch config file), re-set only when the configured entry differs from
  the running binary (a moved folder re-registers; an unchanged one never
  rewrites openclaw.json). The path is registered with forward slashes because
  the JSON crosses cmd.exe and node argv parsing, which eat backslashes next to
  quotes.
- **`winc update` reconciles with the binary it just installed.** The
  in-process reconcile ran the OLD code after the pull/rebuild or self-update,
  so a section new in a release (this one's `[search]`) only reached winc.toml
  on the FOLLOWING update. `winc update` now runs the hidden, idempotent
  `winc reconcile` through the freshly installed executable (falling back to
  the in-process reconcile if that fails), so one `winc -u` delivers the
  binary, the migrated tool lists and the new section together. Also:
  `selfUpdatePrebuilt` replaced any binary whose version merely DIFFERED from
  the latest tag — a build ahead of the tag would have been downgraded; it now
  uses the same behind-only check as `winc check`. One caveat, verified live:
  an install updating FROM v1.42.0 or older runs that first `winc update` with
  the OLD code, so it gets the v1.43.0 binary and working search (defaults are
  backfilled in memory) but the `[search]` section and the migrated tool lists
  land on the following `winc update` -- or at once with `winc reconcile`.
  From v1.43.0 on, one update delivers everything.
- Follow-up (separate issue): the Bash safety-classifier timeout seen in the
  same report.

## 1.42.0-jobdar.2 — 2026-10-06 (winc-jobdar branch)

### Fixed
- **`winc stop` / `winc restart` now see `winc serve --eval`.** The eval path
  never wrote the v1.37 pidfile (`.winc-serve.json`), so from another terminal
  `winc stop` answered "no winc server is running (nothing recorded)" while the
  eval server kept the port, and jobdar's backend could only be stopped by
  hand (found live while vetting 1.42.0-jobdar.1). `serve --eval` now records
  itself exactly like a plain `serve` -- own PID + process stamp, the engine
  child, the winc.toml port and the full invocation -- once the router owns the
  port (a failed bind records nothing). `winc stop` kills only the stamp-
  verified processes and sweeps the engine; `winc restart` replays
  `serve --eval <model>` verbatim. E2E on the 5070 Ti box: serve --eval
  qwen3.5-4b on a scratch port, stop from another shell -> process gone, port
  free, record removed; a second stop reports nothing running; restart
  replayed the eval profile.

## 1.42.0-jobdar.1 — 2026-10-06 (winc-jobdar branch)

**Merge of master v1.42.0 ("winc installs Claude Code").** Inert for the eval
profile: `winc serve --eval` launches no agent, so the new pre-launch agent
gate, the install offer and the PATH recording never run under it, and the
jobdar desktop's `winc_manager` contract (`serve --eval` on the winc.toml
port, `/v1/messages` + `/v1/chat/completions`) is untouched. `winc install
claude` is available on branch builds like any other command. The jobdar
self-update guard still fires (`Version` keeps the suffix; pinned by
`update_jobdar_test.go`). eval.go byte-identical; full suite green.

## v1.42.0 — 2026-10-06

### Added
- **winc installs Claude Code.** The agent is the other half of the product,
  and until now a fresh machine finished `winc setup` with nothing to launch:
  `winc -s claude` printed "not found on PATH - install it, then re-run" (on
  Windows not even that — the check unconditionally passed) and sent the user
  off to a shell one-liner. Now `winc install claude` (alias `winc -i`) does
  what the official `install.sh` / `install.ps1` do, with no shell script in
  between: read the current version from Anthropic's release bucket, fetch
  that release's `manifest.json`, download the platform binary (winc's own
  resumable, stall-guarded downloader), **verify its size and SHA256 against
  the manifest** (a mismatch is discarded, never run), then hand the binary
  its own `claude install [stable|latest|<version>]` — which places it under
  `~/.local/share/claude`, links `~/.local/bin/claude` and registers the
  native install so Claude Code's background auto-updater takes over. That
  installer does NOT put `~/.local/bin` on PATH when it isn't already
  (observed live with 2.1.292 on Windows: "add it by opening System
  Properties → Environment Variables"; on Linux it prints the export line
  for you to paste), so winc records the directory itself with the PATH
  method it already uses for its own folder on every platform — the user
  PATH on Windows, marked blocks in `.bashrc`/`.zshrc`/`.profile` plus the
  fish `conf.d` drop-in on macOS/Linux (new `platform.AddDirToPath`; the fish
  drop-in now APPENDS a second directory instead of being rewritten whole,
  which would have dropped winc's own entry). Skipped when the directory is
  already live or recorded. Platform keys follow the bucket's Node naming
  (`darwin-arm64`, `linux-x64[-musl]`, `win32-x64`, ...; musl detected by
  the loader, like upstream). If the native path fails, winget (Windows) or
  Homebrew (macOS) is offered, then the manual commands are printed.
- **Offered where it is missing, never forced.** `winc setup` gains a step
  (6 of 7, "Coding agent: Claude Code") that reports the found install and
  version or offers the install; `winc -s claude <model>` now checks for the
  agent **before** loading a model and offers the install on the spot, so a
  declined install stops cleanly instead of after a 30 s load and a confusing
  "'claude' is not recognized". Prompts appear only on a real terminal
  (`GetConsoleMode` on Windows — the NUL device passes the portable
  char-device test and would otherwise auto-answer "yes" from a pipe; found
  live); scripts and CI get the printed hint and exit 1.
- **Launches resolve the agent to a path.** PATH first, then every supported
  installer's location (`~/.local/bin`, npm's `%APPDATA%\npm\claude.cmd`,
  WinGet's `Links`, Homebrew's prefixes, `/usr/bin`, `~/.npm-global`), so a
  Claude Code installed moments ago — whose PATH entry this process never
  inherited — starts in the same winc run without a new terminal. `winc
  doctor` lists the resolved path and `claude --version`, with the install
  command when it is missing. The old Windows `cmd /c claude` indirection is
  kept only for `.cmd` npm shims; native binaries exec directly.
- Tests: platform-key table, install-target validation, a fake release bucket
  (verified download, digest mismatch discards the file, garbage `latest`
  rejected, missing platform), Resolve finding `~/.local/bin` with an empty
  PATH, and an opt-in live gate (`WINC_LIVE=1`) that downloads the real
  release and asks it for its version — passed against 2.1.291. E2E on the
  5070 Ti box: `winc install claude` into a throwaway home with a stripped
  PATH fetched + verified 2.1.292, `claude install` placed
  `.local\bin\claude.exe`, the launcher answered `--version`, `winc doctor`
  resolved it with no PATH entry, and the temp binary was gone afterwards.

## 1.41.1-jobdar.1 — 2026-10-06 (winc-jobdar branch)

**Merge of master v1.41.1 (the "NO VISION with MTP" warning).** Inert for the
eval profile: `applyEvalProfile` already runs vision OFF, so the new launch
warning ("MTP speculation is OFF for this launch") never fires under
`serve --eval` and `winc -d <alias> --eval` fetches no projector to warn about.
The eval model (qwen3.5-4b) has no MTP, so nothing changes in what Jobdar
Desktop loads or scores. Catalogue gains the `mtp_baked` flag on the Qwen3.8 /
Ornith-1.5 entries and the mtp-tier text; `winc ls` on a jobdar build shows the
`[MTP: no vision]` badges like master. eval.go byte-identical.

## v1.41.1 — 2026-10-06

### Changed
- **Every MTP surface now says "NO VISION".** Draft speculation and a loaded vision
  projector are mutually exclusive at launch (v1.38: the draft can't process
  image batches, measured 500s), and the projector downloads automatically — so
  an MTP build silently ran WITHOUT its MTP speedup whenever vision was on, which
  is the default. Now it is said out loud wherever MTP appears: `winc ls` marks
  every MTP-capable entry `[MTP: no vision]` (the `*-mtp` tier, the baked-head
  Qwen3.8 / Ornith-1.5 line via a new `mtp_baked` catalogue flag, Gemma 4 heads)
  and prints the trap once above the list; `winc detect`'s faster-variant / MTP
  drafter lines carry the badge; `winc -d` of an MTP variant, the Gemma MTP-head
  offer (before the question and after the download) and the MTP-variant tip all
  warn; the DFlash-head download gets the same note for its own head; and the
  LAUNCH log warns once when an MTP-capable model is about to start with the
  projector loaded ("MTP speculation is OFF for this launch"). The fix is
  `vision = "off"` in `[performance]` (keeps MTP, drops image input) — the toml
  template comments on `mtp`/`vision` now say so. README: feature row, MTP
  section call-out, ornith-1.5-9b row. Behaviour unchanged; this release is the
  warning.

## 1.41.0-jobdar.2 — 2026-09-29 (winc-jobdar branch)

**The eval install fetches and loads only what scoring uses.** Found on Jobdar
Desktop's first real Windows run: its one-click setup promises a 2.7 GB model,
but `winc -d qwen3.5-4b` also pulled the DFlash head (0.69 GB — the head prompt
defaults to yes when non-interactive) and the vision projector (0.67 GB), and
`serve --eval` then loaded the projector into every eval server.

- **`applyEvalProfile` turns vision, DFlash and ngram off.** Scoring is
  text-only and speculation-free. The three are coupled: while the projector
  was loaded, `dflashActive` yielded to vision and llama-server disabled
  speculation for the multimodal model, so the bench-validated eval path never
  speculated. Vision off alone turned `ngram-simple` ON (measured on Windows:
  4% draft acceptance on eval JSON — pure overhead) and would engage DFlash
  wherever a head sits next to the model.
  `TestEvalProfileLoadsNoProjectorOrDraftHead` pins all three against the
  real launch flags (`ServerArgs` + `SpecArgs`, with model, projector and head
  on disk; controls prove the files are detected and the vision-only trap is
  real); verified to FAIL with any one of the three settings removed.
- **`winc -d <alias> --eval`** downloads the model only — no MTP head, DFlash
  head or projector. Jobdar's managed setup passes it. Older winc builds ignore
  the extra argument, so the flag is safe to send.

## 1.41.0-jobdar.1 — 2026-09-24 (winc-jobdar branch)

Merge of master **v1.41.0** (Sep-2026 catalogue pass). **`internal/cli/eval.go`
is byte-identical.** Eval reach: the eval profile names `qwen3.5-4b` explicitly,
so the five new entries are inert for eval; the fallback engine pin moves to
b11146 for fresh installs only — an existing jobfaro engine is never replaced
without confirmation.

## v1.41.0 — 2026-09-24

Second catalogue pass of the season: the late-August / early-September small
and mid releases, each read from its GGUF header and run through a functional
gate on this Mac before entry. Measured on an M4 Pro (18 GB unified, Metal,
engine b11146): `llama-bench -ngl 99 -fa 1 -p 512 -n 128 -d 0,8192 -r 2` for
speed; for behaviour, direct `llama-server` (winc out of the loop, engine
identity asserted from the process list) driven through `/v1/messages` with
a tool_use + tool_result round trip, a strict-JSON reply, and two coding
tasks executed against hidden asserts (`parse_duration`, `LRUCache`) with
reasoning off. Two tasks is a gate, not a ranking.

### Added
- **`ornith-1.5-9b` — Ornith AI's Aug 19 successor to the small-tier default
  (MIT, `qwen35` arch, same 248320-token Qwen3.5 tokenizer, 262K ctx, vision
  projector in the repo).** Published SWE-bench Verified **70.6** (1.0: 69.4)
  / Terminal-Bench 2.1 **46.2** (43.1). The MTP head is **baked into every
  quant** (`nextn_predict_layers = 1`) and v1.40.0's metadata detection
  picks it up unchanged. MEASURED: decode **38.8 vs 37.5 tok/s** for 1.0
  (36.7 vs 35.8 at 8k depth), tools and JSON pass, **but 1/2 on the coding
  gate** (its LRU cache referenced an undefined `Node` class) against 1.0's
  **2/2** — and with reasoning left on it also failed `parse_duration` after
  5,114 tokens where 1.0 passed in 960. Placed SECOND; `ornith-9b` keeps the
  default on the evidence, exactly as v1.30.0 promoted it. A five-task
  bake-off is the open item before either is pruned.
- **`ornith-1.5-35b-a3b` (`large`, official Q4_K_M 21.9 GB) and
  `ornith-1.5-35b-a3b-iq3` (`mid`, bartowski IQ3_XXS 15.3 GB)** — the MoE
  member (MIT, `qwen35moe`, 256 experts / 3B active, MTP baked in, vision).
  Published SWE-bench Verified **79.0** / Terminal-Bench **67.8** / SWE-bench
  Pro **59.6** against `qwen3.6-35b`'s 73.4 / 52.5 / 49.5 on the same base
  architecture — the strongest published numbers in either tier. UNMEASURED
  here (a 35B is beyond this Mac's gate budget), so `qwen3.6-35b` keeps both
  defaults; the entries say so.
- **`spark-x2.5-4b` and `spark-x2.5-1.7b` (`nano`)** — iFlytek/SparkLLM's
  Sep 1 release (Apache 2.0, `spark2_5` arch: 1 full-attention layer per 3
  sliding-window, **1,048,576-token trained context** read from the header,
  own 131072-token vocabulary, text-only, thinking on by default). Published
  BFCL-V4 65.1 / SWE-bench Pro 44.4 for the 4B. MEASURED (4B): **72.6 tok/s
  decode vs `qwen3.5-4b`'s 53.5 (+36%), 64.3 vs 44.8 at 8k depth**, prefill
  650 vs 619; tools and JSON pass; **1/2 on the coding gate — the same score
  as `qwen3.5-4b`** (each failed a different task), so the 4B default stays
  and Spark is the speed pick. With thinking left on it exhausted an
  8,000-token budget on one task without emitting code; the note says to
  run it with reasoning off or a budget. **Needs engine b10828+** (upstream
  support landed Sep 6): the note says so and the pinned fallback (below)
  now clears it. The 1.7B is unmeasured.

### Changed
- **Offline engine fallback pinned to b11146** (was b10621): the build
  upstream's v0.5.0 `nightly-tag.txt` names (Sep 23). MEASURED on the same
  two models as v1.40.0: **9B decode 37.5 vs 35.8 tok/s (+5%)**, 8k-depth
  35.8 vs 34.0; 4B flat within noise. Between the two pins upstream also
  fixed the Gated-DeltaNet normalization for Qwen3.5/3.6/3.8 (0.4.1, a
  correctness fix for most of this catalogue), added Metal MoE/SSM fusion
  (0.5.0), CUDA graphs for MTP drafting, and Spark2.5 / Maple / Hy4
  architectures. Every flag winc probes for is still present. **Removed
  upstream in 0.4.1: `--mmap`, `--mlock`, `--direct-io`** — winc never
  passed them, but the `winc.toml` example for `extra_server_args` suggested
  `--mlock`; it now suggests `--prio` and says why.
- README tier table and low-end roster rows carry the five new entries with
  their measured or published figures.

### Watched, not added
- **Maple-Preview 20B-A1B** (DeepGrove, MIT, ternary MoE, 5.3 GB, 218 tok/s
  on an M4 mini per its authors): upstream support is **CPU-only** as of
  0.5.0 (Metal/CUDA to follow), so a winc launch with `-ngl 99` has no
  measured behaviour yet. Revisit when a GPU backend lands.
- **Unsloth Dynamic 3.0**: still only Qwen3.8-27B (and the big MoEs) have a
  v3 set; the Qwen3.5 / Gemma 4 rungs winc ships are unchanged upstream.
- **LFM2.5 QAD** (Liquid's quantization-aware-distilled Q4_0 builds): sizes
  230M–2.6B only; the catalogued 8B-A1B has no QAD build.

## 1.40.0-jobdar.1 — 2026-09-03 (winc-jobdar branch)

Merge of master **v1.40.0** (Aug-2026 catalogue wave + engine-scheme fixes).
**`internal/cli/eval.go` is byte-identical.** Eval reach: the eval profile
names its model explicitly (`qwen3.5-4b`), so the seven new catalogue entries
and the metadata-first MTP detection are inert for eval results (the eval
serve pins q8_0 KV, greedy, no speculation). The engine fixes DO reach a
jobfaro install: `winc check` / `winc update` resolve upstream's new
versioned releases again and read the new `--version` line correctly; the
installed engine is never replaced without confirmation.

## v1.40.0 — 2026-09-03

Catalogue refresh for the August 2026 open-weight wave, plus the two engine
fixes the wave forced: upstream llama.cpp changed both its release scheme and
its `--version` line, and a stock v1.39.0 could no longer install an engine or
read the one it had. Measured on an M4 Pro (18 GB unified, Metal) with
`llama-bench -ngl 99 -fa 1 -p 512,4096 -n 128 -d 0,8192 -r 2`.

### Added
- **`qwen3.8-27b` / `-q4` / `-q5` — Alibaba's Qwen3.8-27B (Aug 14, Apache
  2.0) joins `mid` and `large`** as Unsloth Dynamic 3.0 quants (UD-Q3_K_XL
  12.2 GB, UD-Q4_K_M 15.3 GB, UD-Q5_K_M 18.4 GB). Same Gated-DeltaNet hybrid
  and tokenizer as Qwen3.6 (GGUF arch `qwen35`, 262144 trained context,
  vision projector in the same repo), so the existing engine already loads
  it. The difference that matters to winc: **the MTP head is baked into
  every standard quant** (`nextn_predict_layers = 1`, verified on the
  UD-Q3_K_XL and UD-Q4_K_M headers; only sub-Q2 rungs drop it) — there is no
  `-MTP` repo and no `mtp` cross-link, so the entries sit in the memory tiers
  directly. Published +33–39% decode with MTP on consumer GPUs; the tier
  defaults stay on the 35B MoE until it's measured on winc's coding set. The
  `qwen3.6-27b` rungs stay in place, now noted as superseded.
- **`muse-glimmer-30b` / `-q4` — Meta's Muse Glimmer 30B (Aug 2026, Apache
  2.0)** in `mid` (UD-Q3_K_XL 12.4 GB) and `large` (UD-Q4_K_XL 14.8 GB): a
  28B dense text decoder + 2B vision encoder (arch `muse-glimmer`, 131072
  trained context — clamped automatically), published SWE-bench Verified
  76.0 / Pro 51.2. It ships its own **DFlash drafter head** (2.6B, block 16)
  and projector in the same repo; both are catalogued with family-prefix
  saves so the download flow offers the head and launch pairing finds it.
  **Needs engine b10353+** (day-0 upstream support) — the note says so, and
  `winc update` now resolves to a newer build (below). Gets a Gemma-shaped
  sampling profile (temp 1.0 / top-k 64 / top-p 0.95, per Meta's card).
- **`granite4.2-8b` (`small`) and `granite4.2-3b` (`nano`) — IBM Granite
  4.2 (Aug 25, Apache 2.0)**, dense, native tool calling trained by agentic
  RL, thinking on/off switch. Text-only with their own tokenizer (`gpt2` /
  `granite-docling`, 100352 vocab — no draft pairing, no projector). GGUF
  metadata says 131072 context although IBM advertises 512K; winc trusts
  the file. Placed behind the measured picks in both tiers (bake-off
  candidates, not defaults). bartowski quants — Unsloth has none.
- **Baked-in MTP is detected from metadata, not the filename.** `isMTPFile`
  now reads `<arch>.nextn_predict_layers` first (cached per path) and falls
  back to the `-MTP-` name convention only for files not on disk yet. A
  Qwen3.8 file — or any renamed or custom GGUF with heads — gets
  `--spec-type draft-mtp` where MTP is active, its head block is excluded
  from the FFN-spill block count, and the MTP draft context is budgeted.
  Unit-tested on synthetic headers (baked vs plain vs name-only).

### Fixed
- **Engine install and update work again against upstream's new release
  scheme.** Since llama.cpp 0.2.0 (2026-08-21) GitHub's `/releases/latest`
  returns a VERSIONED release (`v0.3.0`) whose only asset is
  `nightly-tag.txt` naming the bNNNN build it blesses; every per-commit
  bNNNN release is now a prerelease, so `/latest` never returns one. winc
  built its download URLs from that tag (`llama-v0.3.0-bin-…` — 404 on every
  backend), so a fresh `winc setup` could not install an engine and
  `winc check` advertised `v0.3.0` as the latest engine. winc now follows
  the pointer: read `nightly-tag.txt`, fetch THAT release for the asset
  digests, cache the resolution for the run. The pre-August bNNNN `/latest`
  form still works unchanged, and an unreadable pointer falls back to the
  pinned tag exactly like an offline lookup. LIVE-VERIFIED: `winc check`
  reports `llama.cpp latest : b10621` (the blessed build behind v0.3.0).
- **The installed-engine version is read correctly from new builds.** The
  new engines print `version: 0.3.0-dev (build 10790, commit …)` instead of
  `version: 10790 (…)`; the old regex took the leading digits and read every
  new engine as **b0**, which would have made `winc check` and `winc update`
  report a refresh forever. The parser now prefers an explicit `build N` and
  keeps the old form as fallback; both shapes are unit-tested.
- **Engine bump measured and pinned — quality-neutral on Metal.** Three
  engines on the same two models (Ornith-1.0-9B Q4_K_M, Qwen3.5-4B Q4_K_M):
  b9651 (installed) / b10621 (upstream's blessed build) / b10790 (this
  morning's head, carrying the new sparse-flash-attention Metal kernels).
  9B pp512 **342.9 / 343.2 / 342.9**, tg128 **35.8 / 35.8 / 35.9**, tg128 at
  8k depth **33.8 / 34.0 / 34.1**; 4B pp512 **615.9 / 615.5 / 618.4**, tg128
  **53.2 / 54.4 / 53.0**, tg128 at 8k depth **49.8 / 50.5 / 50.5**. Every
  cell is within run-to-run noise (the one ±21 outlier is b10790's 9B pp512
  at depth, a warm-up artifact). So on Apple Silicon the bump buys model
  support (Muse Glimmer, Kimi-K3, Nemotron-3-Puzzle) and server features
  (`reasoning_effort` passthrough, multimodal slot save/restore, `--video-*`
  input), not speed — the sparse-FA prefill path is a large-KV win that
  these short benches don't exercise. Both new engines still expose every
  flag winc probes for (`draft-mtp`, `ngram-simple`, `draft-dflash`,
  `--mmproj`, `--spec-draft-n-max`, `--reasoning-budget`). The offline
  fallback pin moves **b10298 → b10621**, matching the online resolution so
  offline and online installs agree; the CUDA-side re-proof (MTP on Qwen3.8,
  DFlash on Muse) is a Windows-box item. This Mac's installed engine was
  left at b9651 on purpose — it is the Jobfaro eval backend and a refresh
  is Sam's call.

### Removed
- **Nine superseded entries pruned** (44 → 35): the whole `qwen3.6-27b` dense
  line (`qwen3.6-27b` / `-q5` / `-q6` and the four `-mtp` variants —
  Qwen3.8-27B is the same architecture with newer weights and the MTP head
  in every quant, so the separate-MTP-repo pattern for a dense 27B is gone
  with it), `qwen3.5-35b-a3b` (the Feb-2026 MoE its Apr-2026 successor
  `qwen3.6-35b` has been the tier default over since v1.2x), and
  `omnicoder-9b` (MEASURED 3/5 on the coding set in v1.29.0 against 5/5 for
  `ornith-9b`, the newer tune of the same base). Files already downloaded
  keep working — `winc <path>` launches any GGUF — and `winc update`
  repoints a `default_model` that named a pruned alias. The measurements
  that justified the OmniCoder pruning stay in the README history.

### Changed
- **Offline engine fallback pinned to b10621** (was b10298): the build
  upstream's v0.3.0 `nightly-tag.txt` names, verified loading and benching
  the Metal roster (above).


## 1.39.0-jobdar.1 — 2026-08-07 (winc-jobdar branch)

Merge of master **v1.39.0** (prefill keepalive pings). **`internal/cli/eval.go`
is byte-identical.** Eval reach: eval calls are small prompts through the raw
`:8080` server (no router in that path), so eval behavior is unchanged; a
jobfaro backend used interactively through the router gains the keepalive.

## v1.39.0 — 2026-08-07

### Fixed
- **First messages no longer trip Claude Code's "check your network" retry
  loop.** llama-server sends its SSE response headers immediately (measured:
  10 ms) but the FIRST event only after prompt processing completes — ~44
  seconds for the agent's ~29k-token system prompt on a 35B. Claude Code
  treats that first-event silence as a network failure: the server log shows
  it aborting the request mid-prefill (slot released with no eval), then
  retrying with a backoff that climbs to minutes. Anthropic's real API never
  trips this because its streams carry periodic `ping` events — so the router
  now does the same: while the upstream body is still silent, keepalive frames
  flow to the client (a real Anthropic `ping` event on `/v1/messages`, a bare
  SSE comment on OpenAI-compat paths), first after 5 s then every 10 s,
  stopping permanently at the first upstream byte. Wrapped on the client side
  of the auto-continuation machinery so its SSE parser never sees a ping.
  END-TO-END VERIFIED: a 99k-token prompt (21 s prefill) streamed pings at
  5 s and 15 s, then the untouched real stream through `message_stop`. Also
  hardened by its own test: the wrapper's EOF path delivers every buffered
  tail chunk before surfacing the error (the first cut dropped stream tails —
  caught by the continuation regression test, fixed before ship).

## 1.38.0-jobdar.1 — 2026-08-07 (winc-jobdar branch)

Merge of master **v1.38.0** (automatic vision projectors). **`internal/cli/eval.go`
is byte-identical.** Eval reach: eval postings are text-only, and the eval
profile's serve heals a projector like any launch — inert for eval results,
and a jobfaro backend used interactively gains image input.

## v1.38.0 — 2026-08-07

### Added
- **Image input works: vision projectors are first-class and automatic.** The
  catalogue's Qwen3.5/3.6 and Gemma 4 models are natively multimodal, but winc
  only ever fetched the language-model GGUF — so Claude Code image pastes hit
  llama-server's 500 ("image input is not supported … you may need to provide
  the mmproj"). The official `mmproj` projector (vision encoder + projection
  weights, ~0.6–0.9 GB F16, from each model's own repo) is now in the catalogue
  for all 31 vision-capable entries and is **downloaded automatically** — with
  the model, and healed at launch for models downloaded before this existed
  (`vision = "off"` in `[performance]` is the opt-out). One projector per
  family, saved as `<Family>-mmproj.gguf`, pairs every quant AND MTP variant at
  launch via `--mmproj`; sizing reserves its VRAM; team workers stay vision-off
  (the projector's VRAM belongs to the head).
- **Draft speculation yields to vision.** MEASURED (b10298): a loaded projector
  + draft-based speculation (MTP heads, DFlash) 500s on every image request
  ("failed to process speculative batch" — the draft can't process image
  embeddings), while model-free ngram speculation survives images. A
  vision-active server therefore drops the draft mechanisms automatically and
  keeps ngram; `vision = "off"` restores the full speculation stack.
  END-TO-END VERIFIED: `winc serve qwen3.5-4b` + the exact Anthropic-API image
  request Claude Code sends → correct answer through the router.

## 1.37.0-jobdar.1 — 2026-08-07 (winc-jobdar branch)

Merge of master **v1.37.0** (`winc restart` / `winc stop`). **`internal/cli/eval.go`
is byte-identical.** Eval reach: the `:8080` eval serve now records the pidfile
too, so a jobfaro backend can be bounced with `winc restart` — the recorded
invocation replays `--eval` and the model exactly.

## v1.37.0 — 2026-08-07

### Added
- **`winc restart [model]` and `winc stop` — control the running server from any
  terminal.** `winc serve` now records itself in a pidfile (`.winc-serve.json`:
  PID, port, the exact invocation, child server PIDs). `winc restart` stops the
  recorded serve and starts a fresh one in YOUR terminal — with no argument it
  replays the exact recorded invocation (model and all flags); with a model it
  starts that instead; with nothing running it simply starts. `winc stop` tears
  the server down and is idempotent. Safety is absolute and mechanical: every
  recorded PID carries a **process stamp** (executable name + OS start-time
  token), and stop refuses to signal any process whose live stamp no longer
  matches — a recycled PID, even one recycled into a different winc, is never
  touched; a stale record is cleaned up and reported instead. Children are
  reaped by the existing job-object (Windows) / parent-death (Linux) machinery
  plus an explicit stamp-verified sweep (macOS has no parent-death signal).
  Agent launches (`winc -s ...`) deliberately write no record: their server
  belongs to the agent's own session and is never restartable from outside.

## 1.36.0-jobdar.1 — 2026-08-07 (winc-jobdar branch)

Merge of master **v1.36.0** (MoE expert packing). **`internal/cli/eval.go` is
byte-identical.** Eval reach: eval serves of a MoE too big for the card gain
the packed placement automatically — pure speed, no behavior change.

## v1.36.0 — 2026-08-07

### Added
- **MoE expert packing: auto-offload now fills the GPU before spilling to RAM.**
  The auto `cpu_moe` path was binary — a MoE that missed full residency by any
  margin sent EVERY layer's routed experts to RAM (`--cpu-moe`), stranding
  whatever VRAM the window didn't use (observed live: 8.5/16 GB used, the rest
  idle, while system RAM sat at 91%). winc now computes an exact per-layer
  expert size from the GGUF tensor table (the v1.21 offset-delta machinery,
  extended to `blk.N.ffn_*_exps.*`; shared experts stay in the resident base),
  budgets the WINDOW first — packing never shrinks the context — and keeps as
  many layers' experts on the GPU as the leftover fits, offloading only the
  rest via `--n-cpu-moe`. MEASURED (Qwen3.6-35B-A3B UD-Q4_K_M, 21.6 GB file on
  a 16 GB 5070 Ti, ctx 32768, b10298): decode **47–49 → 81–83 tok/s (+70%)**,
  cold pp2048 **232 → 959 tok/s**, VRAM 4.3 → 14.5 GB used. Packed loads pin
  `-ngl 99`, which is exactly the class the WDDM silent-sysmem placement gate
  exists for — they are now gated against their REDUCED resident set (base +
  packed experts), like a dense FFN spill. Explicit `cpu_moe` settings
  ("on"/"all"/a layer count) are the user's word and are never repacked; the
  launch prints the split ("packing 24/41 layers on GPU ... --n-cpu-moe 17").

## 1.35.1-jobdar.2 — 2026-08-07 (winc-jobdar branch)

Merge of master's post-v1.35.1 numeric version ordering (`versionBehindTag`
compares X.Y.Z numerically; suffix rules kept as fallback). `eval.go`
byte-identical; check-only behavior.

## 1.35.1-jobdar.1 — 2026-08-07 (winc-jobdar branch)

Merge of master **v1.35.1** (`winc check` understands ahead-of-tag versions).
**`internal/cli/eval.go` is byte-identical.** This branch keeps its explicit
isJobdarBuild gate in front of the new versionBehindTag comparison — a branch
build derived from an older master must hear "update from the branch," never a
master-release advertisement.

## v1.35.1 — 2026-08-07

### Fixed
- **`winc check` no longer advertises a release to builds that already contain
  it.** v1.35.0's describe-stamped clone rebuilds report versions like
  `1.35.0-1-gabc1234` — one commit PAST the tag — and the old `!=` comparison
  read that as "behind," nagging exactly the installs that were most current.
  `versionBehindTag` now treats a describe suffix of the latest tag, and a
  `-jobdar.N` derivative of it, as current; genuinely older versions (including
  describe forms of an older tag) still warn. The winc-jobdar branch keeps its
  own explicit gate on top: a branch build derived from an older master should
  hear "update from the branch," never a master-release advertisement.
- Also in this release: the README caught up to v1.32–v1.35 (symmetric-q4
  starved KV and the mixed-pair trap, worker scheduler priority, the
  three-mechanism speculation stack, ngram/dflash config knobs).
- Post-tag polish on master (clone installs get it immediately; prebuilt
  binaries carry it from the next release): the comparison now orders versions
  NUMERICALLY — a release-commit literal ahead of a not-yet-published tag
  (1.35.1 while the API still says v1.35.0, the CI window) no longer reads
  "behind," and 1.9.0 vs 1.10.0 compares 9 < 10 instead of lexicographically.

## 1.35.0-jobdar.1 — 2026-08-07 (winc-jobdar branch)

Merge of master **v1.35.0** (DFlash draft heads + honest clone versions).
**`internal/cli/eval.go` is byte-identical.** The version-literal gate test now
covers this branch too: its newest CHANGELOG heading must match the branch's
own `-jobdar.N` Version literal, so a forgotten bump fails the gate here as
well. DFlash reach into eval: the eval profile's `:8080` serve names Qwen
models explicitly — if a DFlash head has been downloaded for one, the serve
picks it up like any launch; drafts are target-verified, so eval outputs are
unaffected.

## v1.35.0 — 2026-08-07

### Added
- **DFlash draft-head speculation.** Models whose catalogue entry names a DFlash
  head (the z-lab head line, quantized GGUFs on HF) now get the head offered at
  download time — mirroring the Gemma MTP-head flow exactly — and pair it
  automatically at launch (`--spec-type draft-dflash --spec-draft-n-max 6
  --spec-draft-model <head>`, composed with ngram speculation into one flag).
  DFlash is the first mechanism that speeds up FRESH generation, the case ngram
  can't touch: MEASURED (z-lab heads Q8, b10298, 5070 Ti) — 4B **+57% fresh
  decode** (178 → 280 tok/s) and 2.4x re-emission; 9B **fresh decode DOUBLES**
  (120 → 240 tok/s) with re-emission at 307 alone / ~900 combined with ngram.
  End-to-end verified through a real `winc serve qwen3.5-4b`: the head pairs
  automatically, the composed `--spec-type draft-dflash,ngram-simple` reaches
  llama-server, and the launch lands a fully-resident 262144 window with the
  launch bench reading 226 tok/s (vs ~187 without the head). Covered now: the
  Qwen3.5-4B and 9B families (all catalogue quants — one head serves every
  quant of its model, saved as `<Family>-DFlash.gguf`). MTP models keep
  MTP (both mechanisms need the draft slot; MTP has priority), the shed-the-
  draft fallback rung sheds DFlash the same way, sizing reserves the head's
  weights + draft context, Metal stays off pending its measurement leg, and
  `dflash = "off"` opts out. Provenance note: heads are the official z-lab
  releases, quantized by the Anbeeld community GGUF line — the same trust class
  as the catalogue's model quants — and every download is digest-verified by
  the standard HF flow.

### Fixed
- **`winc -v` now reports the real version on clone installs.** Two holes,
  found after this box sat reporting "1.31.0" through three releases: (1)
  `winc update`'s from-source rebuild stamped no version, so a clone kept
  version.go's literal forever — the rebuild now stamps `git describe` exactly
  like `make release` (winc-jobdar clones excepted: their literal carries the
  load-bearing `-jobdar.N` suffix the self-update guard keys on); (2) the
  literal itself only changed when someone remembered — a new gate test pins
  it to the newest CHANGELOG heading, so the release commit that forgets the
  bump fails its own gate, on both branches.

## 1.34.0-jobdar.1 — 2026-08-06 (winc-jobdar branch)

Merge of master **v1.34.0** (ngram-simple speculation on by default, non-Metal).
**`internal/cli/eval.go` is byte-identical.** Reach into eval serves: an eval
llama-server launched through the standard serve path now also carries
`--spec-type ngram-simple` — pure decode speedup, output-exact by construction
(the target model verifies every draft), so eval results are unaffected.

## v1.34.0 — 2026-08-06

### Added
- **Model-free ngram speculation on by default (non-Metal).** Every serve/agent
  launch now adds `ngram-simple` to llama-server's `--spec-type`, composed with
  `draft-mtp` into one comma list when the model has MTP heads. The drafter
  proposes continuations from n-grams already seen in the prompt + generation —
  no draft model, no VRAM, no per-model artifacts, and the target model
  verifies every draft, so output quality is untouched by construction.
  MEASURED (b10298, 5070 Ti, temp 0 AND 0.7, agent-shaped workloads): **4.4–7.2x
  decode on file re-emission and scattered-edit tasks** across Qwen3.5-4B
  (181 → 1103 tok/s), Qwen3.5-9B (123 → 889) and gemma-4-26B-A4B MoE
  (135 → 871), with NO measurable cost on fresh generation (±1 tok/s) — and it
  composes: `draft-mtp,ngram-simple` on the 26B-A4B beat baseline (+39% fresh)
  and either mechanism alone. This is the agentic-coding case exactly: models
  re-emit file contents, diffs and JSON schemas constantly. The public
  "ngram speculation is net-negative" result (RTX 3090, Ampere) did NOT
  reproduce here. Metal keeps it off pending its own measurement leg
  (precedent: v1.27.0 measured every draft mechanism a loss there); the engine
  support probe skips it cleanly on older llama-server builds. Opt out with
  `ngram = "off"` in `[performance]`.
- Two related eval data points recorded in wincmap for follow-up, NOT shipped:
  (1) **MTP alone measured a LOSS on the 26B-A4B on b10298** (−17..24% across
  workloads; v1.7.0 measured +11% in the two-card era) — the combined
  ngram+MTP config still wins, so defaults are unchanged pending a dedicated
  re-bench. (2) **DFlash draft heads** (z-lab, GGUFs on HF for 4B/9B/27B/35B/
  gemma) measured +57% on fresh generation and stack with ngram on the 4B —
  adoption would need catalog/download plumbing and a provenance decision on
  community-quantized heads.

## 1.33.0-jobdar.1 — 2026-08-06 (winc-jobdar branch)

Merge of master **v1.33.0** (symmetric-q4_0 starved-KV downshift + engine-aware
launch fingerprint + fallback b10298). **`internal/cli/eval.go` is
byte-identical.** The shared downshift change DOES reach eval serves on
starved cards — as a fix: a starved eval box that would have landed on the
silently-CPU-attention q8_0/q4_0 pair now gets full-speed symmetric q4_0.

## v1.33.0 — 2026-08-06

### Fixed
- **The starved-KV downshift no longer collapses prompt processing 19x.** Since
  v1.14.0, `cache_type = "auto"` on a starved card downshifted to the
  asymmetric `q8_0/q4_0` (key/value) pair — and upstream's prebuilt CUDA
  binaries ship without flash-attention kernels for MIXED K/V quant types
  (`GGML_CUDA_FA_ALL_QUANTS` is off), so that pair silently falls back to
  CPU-side attention. MEASURED (4B, 5070 Ti, both b9672 and b10298 — i.e. a
  longstanding kernel gap, not a regression): prompt processing 442 tok/s vs
  8550 for matched q8_0, decode −15%. Worse, 442 still clears the
  `ppHealthyFloor=150` sysmem gate, so nothing downstream ever caught it. The
  downshift now picks SYMMETRIC `q4_0` — matched pairs have kernels on every
  backend: prompt processing restored (8170 tok/s), decode +15% vs the pair,
  and 2x the q8-sized window instead of ~1.3x. Quality is no longer the
  blocker it was when the asymmetric design shipped: upstream's Hadamard KV
  rotation (merged Apr 2026, in every engine winc has pinned since) makes
  4-bit keys near-lossless — MEASURED perplexity (4B, wikitext-2, 40 chunks):
  f16 8.2529, q8_0 8.2419, q4_0 8.2764 (+0.3% vs f16, within the estimate's
  error bars). Explicit `cache_type` values still pass through untouched,
  including explicit mixed pairs — if you set one on a CUDA prebuilt, know
  that it walks off this cliff.
- **Launch memos re-measure after an engine update.** The launch fingerprint
  now includes the llama-server build tag, so a stored stepping (window, KV
  cache, placement, decode speed) measured on an older engine misses and
  re-measures once instead of replaying a possibly-stale placement forever.
  Existing `.winc-launch` entries all miss once after this update — that is
  the fix working, not a bug.

### Changed
- Offline engine fallback tag bumped b9945 → b10298 (verified 2026-08-06:
  asset set intact, loads and benches the CUDA roster). Baseline check on the
  5070 Ti: b10298 ≈ b9672 within ±2–4% on pp2048/tg128 at depth 0 and 8192
  across the 4B / E2B / 9B / 26B-A4B roster — no regression, no windfall.

## 1.32.0-jobdar.1 — 2026-08-06 (winc-jobdar branch)

Merge of master **v1.32.0** (team workers launched at reduced scheduler
priority on non-unified machines). **The eval profile is untouched** —
`internal/cli/eval.go` is byte-identical, and the change lives entirely in
team mode (`team.go` worker launch + `internal/server` priority helpers),
which the `:8080` eval serve never enters.

## v1.32.0 — 2026-08-06

### Changed
- **Team workers yield the CPU to the main model on discrete-GPU and CPU-only
  boxes.** Worker llama-servers are now launched at reduced scheduler priority
  (`BELOW_NORMAL_PRIORITY_CLASS` on Windows, nice +10 elsewhere) whenever the
  machine is not unified-memory. Background: the v1.28.0 CUDA pass measured
  concurrent team workers costing the main model **9.8% decode** through
  host-side CPU contention, and a homogeneous CPU (e.g. the 7700X) has no
  efficiency cores to pin them to — the unified-memory fix from v1.27.0 does
  not transfer. The decision was a judgement call, now made: **the main model
  has preference.** Priority was chosen over a worker thread cap because it
  only costs the workers anything while the main model's host threads are
  actually runnable — an idle main model leaves worker throughput untouched.
  Unified-memory machines keep the measured E-core pin and are unchanged.
  Best-effort on every platform: if the priority call fails, the worker simply
  runs at normal priority as before.

## 1.31.0-jobdar.1 — 2026-07-25 (winc-jobdar branch)

Merge of master **v1.31.0** (released binaries signed with Sigstore build
provenance). **No runtime code changes reach this branch** — master's v1.31.0
touched only `release.yml`, `README.md`, `CHANGELOG.md` and the version
string, so `eval.go`, the router and every eval path are byte-identical.

Two branch-specific notes on that merge:

### Fixed
- **`winc check` no longer advertises master releases to a jobdar build.** The
  version comparison was `latest master tag != Version`, which on a branch
  build is true by construction (`1.31.0` != `1.31.0-jobdar.1`) — so every
  `winc check` on a jobfaro backend printed *"newer winc available: v1.31.0"*
  and the prebuilt hint told the user to "redownload the release for code
  changes". Both pointed at the one action that silently drops the eval
  profile. `winc update` itself was never at risk (`selfUpdatePrebuilt` has
  refused jobdar builds since 1.21.2), but the advice contradicted the guard.
  A jobdar build now reports that it tracks the branch and updates from it.

### Added
- **A regression test for the self-update guard.** The single `strings.Contains(
  Version, "jobdar")` check in `selfUpdatePrebuilt` is what keeps a jobfaro
  backend from being replaced by a master release binary, and nothing locked
  it in — a refactor of the version string would have silently disarmed it.
  `update_jobdar_test.go` asserts the guard holds for the real branch version
  form, that a plain master version is unaffected, and that this branch's own
  `Version` constant actually carries the suffix the guard keys on.

## The release workflow is inert on this branch

`release.yml` triggers on `tags: ['v*']`. This branch is **never tagged** (a
tag here would become the repo's "latest release" and every winc install's
self-update would pull a jobdar build), so the signing added in v1.31.0 never
fires from `winc-jobdar` — branch binaries are built from source and carry no
attestation, by design. `ci.yml` still runs per-push and is unaffected.

## 1.30.0-jobdar.1 — 2026-07-25 (winc-jobdar branch)

Merge of master **v1.30.0** (`ornith-9b` promoted to the `small`-tier
default). **The eval profile is untouched** — `internal/cli/eval.go` is
byte-identical, and the change is catalogue-order + fresh-install-template
only. The eval tiers (`qwen3.5-4b`/`2b`/`gemma4-e2b`) live in the `nano`
tier, and `evalPickModel` selects by its own tier list, not by small-tier
order, so the promotion is inert for every eval path. The `:8080` eval serve
names its model explicitly (`winc serve --eval qwen3.5-4b`) and is likewise
unaffected.

## v1.31.0 — 2026-07-25

### Added
- **Released binaries are signed with build provenance.** The release workflow
  now runs `actions/attest-build-provenance` over `dist/*` before publishing,
  so every asset carries a Sigstore attestation binding its SHA-256 digest to
  the exact workflow, repository, commit and tag that produced it. Anyone can
  check a download with `gh attestation verify winc-<os>-<arch> --repo
  samdotson61/winc.cpp`. **Keyless** — the signature is made against GitHub's
  OIDC token, so there is no private key in the repo, in a secret, or on any
  machine, and nothing to rotate or leak; the previous state was simply
  unsigned (all tags through v1.30.0 are plain lightweight tags and their
  binaries have no attestation to check). The step is gated on a tag ref and
  runs BEFORE the publish step, so a signing failure fails the release rather
  than shipping unsigned binaries. The `build` job now declares its own
  `permissions` block — job-level permissions replace the workflow default, so
  `contents: write` is restated there alongside the `id-token: write` and
  `attestations: write` the attestation requires.
- Verification is **optional and external**: it needs the GitHub CLI, `winc`
  itself neither produces nor checks attestations, and `winc update` continues
  to verify its downloads by SHA-256 as before. Nothing about installing or
  running winc changes.

## v1.30.0 — 2026-07-25

### Changed
- **`ornith-9b` is now the `small`-tier default** (first position + the
  RECOMMENDED marker, previously on `qwen3.5-9b`), which flows through
  everything keyed to tier order: `winc detect`'s hardware recommendation for
  8-16 GB machines, the fresh-install `winc.toml` (`default_model` and the
  `[multi]` sonnet/opus/haiku slots), and the README quickstart. Rationale:
  on the v1.29.0 coding set the top three tied 5/5, so the tiebreakers
  decide — Ornith answers in **2,232** output tokens where the 9B takes
  **6,323** at identical decode speed (~3x faster answers for free), carries
  the published agentic-coding edge (SWE-bench Verified 69.4 /
  Terminal-Bench 2.1 43.1), is MIT-licensed, and as a Qwen3.5-9B post-train
  keeps the Qwen tool-calling lineage — so the tool-choice concern that
  deliberately kept `lfm2.5-8b-a1b` out of the default slot does not apply.
  `qwen3.5-9b` stays second as the all-rounder pick (stronger for
  non-coding chat, 1M ctx); `lfm2.5-8b-a1b` stays the speed pick. Also fixes
  the README tier-overview row, which had omitted `ornith-9b` in v1.29.0.
  Existing configs are untouched — this changes recommendations and
  fresh-install defaults only.

## 1.29.0-jobdar.1 — 2026-07-24 (winc-jobdar branch)

Merge of master **v1.29.0** (metadata-first handler pass + two small-tier
catalogue additions). **The eval profile is untouched** — `internal/cli/eval.go`
is byte-identical to jobdar.3, and master's two new launch-path guards are
inert for it by construction:

- The **trained-context clamp** caps a window at `<arch>.context_length`. The
  eval profile pins **16384**, far below every eval-tier model's trained length
  (qwen3.5-4b/2b 262144, gemma4-e2b 131072), so the clamp never engages and the
  `-c` value is unchanged.
- The **draft tokenizer check** only runs when `[performance].draft_model` is
  set; the eval profile leaves speculative decoding off, so the branch never
  reaches it.
- **MoE detection** now reads `<arch>.expert_count`; every eval-tier model is
  dense (expert_count absent → 0 → dense), the same answer the old filename
  heuristic gave.

Inherited from master and useful here: `gemma4-e2b`'s real trained context is
**131072**, not the 262144 winc used to advertise — worth knowing for any
eval-tier sizing assumption, though the 16384 pin means nothing changes today.

Also inherits the two new `small`-tier models (`lfm2.5-8b-a1b`, `ornith-9b`);
neither is an eval-tier pick, so `evalPickModel` is unaffected.

## 1.28.0-jobdar.3 — 2026-07-21 (winc-jobdar branch)

### Fixed (the record, not the code)
- **The jobdar.2 claim "Qwen 2B-Q4 1/6 JSON, grammar or not" was a harness
  artifact — the production stack is immune, corrected in the eval.go notes.**
  Re-measured the same day under the REAL production shape (this profile's
  `--reasoning off --temp 0 --top-k 1` server + jobfaro's
  `response_format=json_schema` + max_tokens 700, the coordinated jobdar.4
  change): the 2B is **6/6 valid JSON, 5/6 correct — including BOTH senior/mid
  reject traps** — answering in 219-342 tokens with clean stops. The identical
  server WITHOUT the schema drops to 3/6 JSON (and the earlier harness's
  schema-less, plain-sampled shape measured 1/6; its "grammar" was
  `json_object`, a nudge, not a real grammar). Mechanism confirmed: schema-less
  serving lets Qwen3.5 verbalize reasoning into content (the community-
  documented reasoning-leak class on llama.cpp/vLLM under json+greedy); the
  schema grammar is LOAD-BEARING for the 2B. Same-day production-shape
  anchors: qwen3.5-4b 5/6 + 6/6, gemma4-e2b 5/6 + 6/6 (every miss across all
  three = P1 years-inflated-entry via a years-only meets_all=false, which
  jobfaro's clamp forgives — effectively clean sweeps in production terms).
- The accuracy-leader recommendation (jobdar.2 feature) STANDS on the June
  12-posting H2H (e2b 12/12 vs 2B 10/12, REJECT 5/5 vs 3/5) plus e2b's
  shape-robustness (it behaves with or without a grammar). The picker's tip
  no longer cites a specific CHANGELOG version.

## 1.28.0-jobdar.2 — 2026-07-21 (winc-jobdar branch)

### Changed
- **Low-end eval pick now actively recommends the accuracy leader.** The
  preference order already led with gemma4-e2b below 5 GB (the only sub-3 GB
  model that rejects every senior/mid/manager trap, 12/12 on the June policy
  set) — but "first downloaded wins" meant a box with only the old 2B pulled
  stayed on it silently forever. The picker now names the tier's
  measured-accuracy leader and prints the `winc -d` command whenever it falls
  back past it (base alias only, never an arm `-q40` rung; quiet when the
  fallback IS the leader's own rung).
- Re-measured on the current decomposed Jobfaro rubric (2026-07-21, 6-posting
  harness, 5070 Ti, temp 0): **gemma4-e2b 5/6 correct + 6/6 parseable JSON**
  (with or without a JSON grammar) vs **Qwen 2B-Q4 1/6 JSON** — it rambles past
  a 1600-token cap and doesn't close the object, grammar or not. The 2B's
  low-end slot is a last-resort safety net, not a peer. (Production's schema
  grammar + clamp may soften this — measured in-harness — but the accuracy
  order stands either way.) Numbers recorded in the eval.go comments.

## 1.28.0-jobdar.1 — 2026-07-21 (winc-jobdar branch)

Merges master **v1.28.0** (external-draft auto-pair retired on CUDA-measured
loss; ubatch-flat + f16-KV-validated CUDA notes) into the jobdar stability
branch -- see the entry below. The eval profile is UNAFFECTED: `--eval`
already ran draft/MTP off and pins `cache_type = "q8_0"` explicitly; the
retirement removes only the general auto-pair path serving/agent flows used.

## v1.29.0 — 2026-07-24

Three handler fixes so winc sizes, reports and launches models it has never
seen — each one replacing a guess from a filename or a constant with a read of
the model's own metadata — plus two catalogue additions to the `small` tier.
Measured on an M4 Pro (18 GB
unified, Metal, engine b9651): `llama-bench -ngl 99 -p 512 -n 128 -r 3` for the
speed figures, and a 5-task coding set whose hidden tests were themselves
validated against reference solutions before any model saw them.

### Added
- **`lfm2.5-8b-a1b` — LiquidAI's LFM2.5-8B-A1B joins the `small` tier**, the
  first Mixture-of-Experts model in the catalogue small enough for it: 8.5B
  total but only ~1.5B active per token, so it decodes like a 2B while
  answering like a 9B. MEASURED pp512/tg128: **1373 / 129.1 tok/s** against
  `qwen3.5-9b`'s **332 / 34.1** — **3.8x the decode and 4.1x the prompt speed
  at slightly LESS memory** (4.95 vs 5.46 GiB). Through winc's own serve path
  at full context it holds **116 tok/s** against the 9B's **32.3**. It solved
  **5/5** of the coding set and passed every functional gate (tool_use,
  tool_result round trip, structured JSON, exact-format instruction
  following). Deliberately placed SECOND in the tier so
  `qwen3.5-9b` remains the default: LFM2.5's published tool-choice score
  (BFCLv3 64.4) trails the Qwen coders (71.1), and tool choice is the job
  winc exists to do. Take it for speed. Note its 128K trained context (most of
  the catalogue is 256K, though `gemma4-e2b` turns out to be 131072 too) and
  its custom LFM license, not Apache.
- **`ornith-9b` — DeepReinforce's Ornith-1.0-9B joins the `small` tier** as the
  coding pick, ahead of `omnicoder-9b`. MIT, a Qwen3.5-9B post-train that
  learns its own RL scaffold; published SWE-bench Verified **69.4** and
  Terminal-Bench 2.1 **43.1**, above Gemma 4-31B at a third the size. MEASURED:
  **5/5** on the coding set against `omnicoder-9b`'s **3/5**, and it answers in
  a third the tokens of `qwen3.5-9b` (2232 vs 6323 on the same task). Decode is
  identical to the 9B it is built on (**31.1 vs 32.3 tok/s**, and 329.9 vs
  332.0 pp512), so preferring it costs nothing. Its tokenizer is byte-identical
  to `qwen3.5-0.8b` (`gpt2:248320:248046`, verified, not assumed), so the
  catalogue draft pairing is valid.

### Changed
- **`omnicoder-9b` is no longer described as the "best small coder".** MEASURED
  at **3/5** on the coding set — the weakest of the four small-tier coders
  tested, and both failures are real code, not harness artifacts: `tokenize("1+2")`
  returns the wrong list, and its `TTLCache` never defines a `get` method (it
  then failed the same task again at a 24k-token budget). The entry stays —
  five tasks is not enough evidence to delete a model on — but its note now
  says what was measured and points at `ornith-9b`.

### Fixed
- **MoE detection reads the model's metadata instead of guessing from its
  filename.** `IsMoE` now prefers the authoritative `<arch>.expert_count` in
  the GGUF and falls back to the name convention only when no file can be read
  (a catalogue entry for a model that isn't downloaded yet). The old name-only
  heuristic looked for an `A3B`-style active-param tag, which **Mixtral-8x7B,
  DeepSeek-V2-Lite and grok-1 do not have** — all three were classified dense,
  so `resolveCPUMoE` never offloaded their experts and a VRAM-tight machine got
  a floor-level context or an OOM. Any renamed file lost detection entirely.
  Verified against 11 real GGUFs on disk: metadata reads correctly (LFM2.5 = 32
  experts, gemma-4-26B-A4B = 128) and **agrees with the old heuristic on every
  model currently in the catalogue**, so this is a strict widening with no
  behaviour change for the existing roster.
- **The context window winc reports is now the one that actually loads.** winc
  sized, printed and estimated decode against its own target without asking the
  model what it was trained for, so serving a sub-256K model printed
  `decode: ~77 tok/s at 262144 context` and `(context 262144, max output 65536)`
  while llama-server logged `the slot context (262144) exceeds the training
  context of the model (128000) - capping` and ran the slots at **128000**.
  Every one of those numbers described a configuration that never ran. The
  target is now clamped to `<arch>.context_length` before sizing, reporting and
  the decode estimate. No quality bug existed — the engine always capped
  correctly — this is the honest-UI fix. An explicit `[performance].context`
  pin is still honoured exactly up to that ceiling; past it the engine overrules
  everyone, so winc says so once instead of printing a number the user can
  never get. Unknown trained length changes nothing. `ctxCeil`'s "every 2026
  catalog model is natively >=256K" assumption was **already false before this
  release**: reading the trained length off every GGUF on disk shows
  `gemma-4-E2B-it-Q4_K_M` at **131072**, so the nano tier's Gemma anchor has
  been advertised at 262144 and capped to half that in the engine this whole
  time. `lfm2.5-8b-a1b` (128K) only makes it easier to hit.
- **An incompatible explicit `draft_model` is caught before the engine chokes
  on it.** `[performance].draft_model` reached `--spec-draft-model` after only
  an existence check; a draft that doesn't share the target's vocabulary fails
  inside llama-server with an error naming neither file. `DraftMismatch` now
  compares tokenizer fingerprints (`<tokenizer-model>:<vocab-size>:<eos-id>`)
  and, on a **provable** mismatch, drops the flag and says why — the model
  still serves, just without drafting. Unreadable metadata passes through
  untouched, so the guard only fires on a mismatch it can demonstrate, and it
  warns once per pair rather than on every rung of the launch ladder.

### Notes (method — recorded so the next model bake-off doesn't repeat them)
- **Killing `winc serve` does NOT kill its llama-server.** The wrapper dies and
  the engine child keeps port 8090, so the next model under test is silently
  answered by the previous one. This invalidated a whole round of results here
  (`omnicoder-9b` "scored" 5/5 while a stale Ornith engine served the requests;
  it really scores 3/5). Any comparison harness must kill the engine too and
  then ASSERT the loaded `-m` path matches the model it thinks it is testing —
  every number above was re-measured under that assertion.
- **A token cap makes a verbose model look wrong.** At `max_tokens` 3000 both
  9Bs "failed" the tokenizer task by never emitting a code fence — they were
  still reasoning. At 8000 both passed. Budget exhaustion and incorrect code
  are different findings and a coding harness has to separate them: check
  `stop_reason`, and re-run anything that stopped at the cap.
- **Verbosity is a real cost, separate from speed.** Solving the identical task
  took `lfm2.5-8b-a1b` 1,033 output tokens, `ornith-9b` 2,232 and `qwen3.5-9b`
  6,323. At equal tok/s that is a 6x difference in wall-clock and context
  burn — worth measuring alongside decode rate, not folded into it.
- **Trained context lengths, read off disk** (the data behind the clamp above):
  Qwen3.5 family, Ornith and OmniCoder **262144**; `gemma-4-E2B` and MiniCPM5
  **131072**; `lfm2.5-8b-a1b` **128000**. The assumption that the whole 2026
  roster is >=256K was never true.

## v1.28.0 — 2026-07-21

The CUDA side of the v1.27.0 speed pass: the two levers that could not be
measured on a Mac, plus re-proof of the external-draft claim, measured on a
Windows box (RTX 5070 Ti 16 GB — the machine's second card is gone, so this is
a single-GPU record; driver 610.74, cuda-13.3 engine b9672/74ade5274, direct
`llama-server` benches on a scratch port, winc out of the loop, `-dev CUDA0`
pinned because this build enumerates the one card as CUDA0 *and* Vulkan0).

### Changed
- **External-draft speculation retired: the dense 0.8B auto-pair and its
  download-time offer are gone.** MEASURED (9B-Q4 + 0.8B draft-simple, temp 0,
  256-tok gens, 3 reps/cell): plain **119.4 code / 119.0 chat** tok/s; with
  draft **68.4 code (−43%) / 51.0 chat (−57%)**; `-ngld 99` pins don't help
  (72.1 / 52.4). The kicker: acceptance was HEALTHY — 67%, mean accepted run
  3.2 tokens — and it still lost, because at 119 tok/s native the draft's own
  serial generation costs more than batch verification saves. With Metal at 0%
  best-case (v1.27.0) and the 2026-06-13 eval-shape pass measuring decode
  halved on CPU and low-VRAM tiers, the pairing has now lost on every backend
  ever measured, across two engine generations — so the automatic path is
  retired outright rather than backend-gated. An explicit
  `[performance].draft_model` in winc.toml still works verbatim (force it to
  measure your own hardware). MTP is untouched — different mechanism, measured
  positive on CUDA — and `catalog.DraftFor` + the catalog pairing metadata stay
  (shared by every install's `winc update`; only winc's use of them retired).
  README claims updated to match the measurements.

### Notes (measured-no / validated — recorded so they aren't re-tried blind)
- **ubatch is flat on CUDA too.** 4B pp on a 10.5k-token prompt: `-ub 512`
  **7529**, `-ub 1024` 7486 (−0.6%), `-ub 2048` 7473 (−0.7%) tok/s, while
  VRAM grows 4691 → 4920 MB at 2048. The community's "+10–30% pp on CUDA"
  does not reproduce on this card/build; matches Metal's flat 498/503/503.
  No VRAM-tiered ubatch — `Batch "auto"` (2048/512) stays.
- **f16-KV auto-policy validated on CUDA.** 4B, f16 vs q8_0: empty decode
  **183.5 vs 176.8 (+3.8%)**, decode at 10.5k depth **169.3 vs 165.2
  (+2.5%)**, prompt fill **7913 vs 7646 (+3.5%)**, +186 MB VRAM at 16k.
  Same direction as Metal's +9%/+11% — the v1.27.0 `cache_type="auto"` f16
  branch needs no backend gate.
- **dGPU team contention is NOT ~0 — flagged, nothing shipped.** 4B GPU decode
  drops **176.6 → 159.2 tok/s (−9.8%)** while a 0.8B `-ngl 0 --parallel 2`
  CPU sidecar runs two concurrent 512-tok generations (Ryzen 7 7700X). The
  v1.27.0 assumption (unified-memory-only contention) undercounts host-side
  contention — the CPU feeding the GPU loses cycles to workers. Worth a
  discussion before any fix: the 7700X has no E-cores, so the Metal-style pin
  doesn't transplant; priority/affinity for team workers is the likely shape.
- **Windows P-core pinning stays the honest 0.** This box's 7700X is
  homogeneous Zen 4 (no P/E split), so the T4 measurement is impossible here;
  `performanceCores` returning 0 on Windows remains correct until a hybrid
  Intel box measures a need.

## 1.27.0-jobdar.1 — 2026-07-17 (winc-jobdar branch)

Merges master **v1.26.0** (context pin) + **v1.27.0** (the speed pass) into
the jobdar stability branch -- see those entries below. The eval profile is
UNAFFECTED by the speed pass: it pins `cache_type = "q8_0"` explicitly (so the
new f16 auto-policy never applies to scoring), already runs draft/MTP off, and
uses no team mode. `--cache-reuse` removal reaches the eval serve too (it was
the measured-no-gain flag there as well).

## v1.27.0 — 2026-07-17

Speed pass, measured end to end on an M4 Pro (direct-`llama-server` benches,
winc out of the loop). Every lever below shipped only because it won on this
hardware; the ones that didn't are recorded as notes so they aren't re-tried
blind. Net: winc's decode is llama.cpp's, and the launcher now leaves less on
the table on Apple Silicon.

### Changed
- **KV cache auto-picks f16 when it costs no window.** `cache_type = "auto"`
  now returns f16 (the engine default, so the `--cache-type-k/v` flags are
  simply omitted) whenever the f16 cache still reaches the 262144 context
  ceiling -- i.e. free VRAM holds ~8 GB of KV, so the window is capped either
  way and f16 is pure free speed. MEASURED (4B): f16 vs q8_0 is **+9% decode
  at an 8k-deep context, +11% prompt processing**, +2% empty, for 2x the KV
  bytes. Below the ceiling, q8_0 keeps the window (capacity over speed), and a
  starved card still downshifts to the q8_0/q4_0 pair. MoE with offloaded
  experts stays q8_0 (its VRAM math is the offload budget, not the measured
  dense case). Roomy setups -- the common case for the nano/small tiers these
  models target -- get the speed for free.
- **Speculative decoding is fully suppressed on Metal.** `mtpActive` already
  ran MTP off there (originally a crash guard); MEASURED, it is also a decode
  LOSS -- MTP costs **-8% at n-max 1, -15% at the default 2, -38% at 3** vs
  off on a 9B, and an external 0.8B draft measured **0% best-case** for an
  827 MiB load. Metal doesn't get the batch-verification parallelism
  speculation needs. So the external-draft auto-pairing (`autoPairDraft`) and
  the draft / MTP-head *download offers* now also no-op on Metal, matching the
  MTP gate -- a Metal user is never auto-paired a draft, nor nudged to fetch
  one that can't help. Explicit `draft_model` still wins (the user's
  override). CUDA/Vulkan keep speculation (its design target).
- **Unified-memory team workers pin to the efficiency cores.** CPU and GPU
  share one memory bus on Apple Silicon and GPU decode is bandwidth-bound, so
  a CPU worker (`-ngl 0`) decoding subagents while the main model streams
  steals bandwidth from it. MEASURED: concurrent workers cost the main model
  **16% decode**; pinning them to the E cores (`--cpu-range`, new
  `platform.EfficiencyCoreRange`) recovers about half. Applied only to CPU
  workers on unified memory with a known P/E split -- a no-op for GPU workers,
  non-unified machines, and unknown layouts.

### Removed
- `--cache-reuse 256` from every launch. The v1.25.0 journal-era A/B measured
  NO gain (the request pipeline is already prefix-cache-optimal), so it was a
  dead flag -- one less engine interaction surface. `extra_server_args`
  restores it for anyone who wants it.

### Notes (measured, deliberately NOT shipped)
- **The router hop is negligible.** Benchmarked (`internal/router/bench_test.go`,
  kept as a regression guard): the parse + minify + encode the router runs on
  every chat POST costs **3.7 ms on a 1 MB body** -- under 1% of any real
  request's seconds-long prompt processing, and the minify shrinks the upstream
  payload in return. A dormant-journal fast-path was considered and rejected:
  no measurable win, real added complexity.
- **ubatch is flat on Metal.** 512 vs 1024 vs 2048 prompt processing measured
  498 / 503 / 503 tok/s -- noise. A bump only helps CUDA (unmeasured here), so
  the default holds rather than change it blind.

## v1.26.0 — 2026-07-16

Context pin: an explicit `context` in winc.toml is honored exactly.

### Fixed
- **Explicit context values are no longer climbed past by auto-sizing
  rescues.** Measured: `context = "16384"` settled at `-c 49152` — the
  starved-KV upgrade treated the pin like an auto result and probed larger
  windows; every value from 2048–16384 landed on the same 49152. A pin now
  stops the climb (and caps the climb-back after a load-rescued step-down).
- **The context ladder honors pins below the 16384 agent floor** (only
  explicit pins can sit there; auto never resolves under the floor). Use
  case: small-footprint task serving — a ~700-token-per-request labeling
  endpoint runs at `-c 2048` in ~2.9 GB RSS vs ~3.6 GB fitted. Stepping
  down when a pinned size fails to load remains (rescue, not override).
- Auto/optimal sizing and the eval profile are unchanged.

## 1.25.0-jobdar.1 — 2026-07-16 (winc-jobdar branch)

Merge master v1.24.0 + v1.25.0: the journal (context virtualization) and its
speed pass land on the branch. The eval profile is guarded, not journaled.

### Changed
- **`--eval` forces the journal off.** Eval requests are single-shot — there
  is nothing to virtualize, and each request would otherwise become a junk
  conversation in the store (the default is now journal-ON for small
  windows). An explicit `--eval --journal` is rejected with the reason; the
  config default is silently overridden with a status note. The eval
  profile's own behavior (pinned port, reasoning off, greedy, grammar-JSON,
  tier presets) is byte-unchanged by this merge.
- Everything else inherits from master v1.24.0/v1.25.0 — see those entries
  below: journal on-by-default with the <48k dormancy gate, BM25 recall +
  async rolling summary, `winc journal` CLI, `cmd/journalbench`.

## v1.25.0 — 2026-07-15

Journal speed pass: the two levers the v1.24.0 measurements singled out.

### Changed
- **Rolling-summary generation is now asynchronous.** v1.24.0 measured the
  synchronous generation making eviction-batch turns ~19s vs ~5s normal on
  4b/Metal (~5.2s vs ~1.9s on 2b/cpu) — the worst moment in the product. The
  journal stage now only *requests* a refresh; the router runs one background
  generation per conversation (deduped while in flight, cancelled on Stop),
  and the batch turn ships with the previous summary — one batch stale, which
  a lagging gist safety-net is by design. The journal log says
  `summary-scheduled` on the turn and `summary-updated … (async)` when it
  lands, so the timeline stays checkable.
  Measured (same protocol as v1.24.0, both tiers): batch turns
  **19.0s → 7.8s on 4b/Metal** (right at the 8.2s no-summary floor) and
  **5.1s → 1.9s on 2b/cpu — indistinguishable from a normal turn** (1.95s).
  The generation is scheduled AFTER the response finishes streaming
  (scheduling it before was measured at 14.2s: the two generations contended
  for the same compute). journalbench sends turns with zero think-time — the
  worst case for a background generation — and following turns still absorbed
  only ~0.1s of contention; real conversations hide it entirely.
- **`recall_tokens` default 800 → 400.** The recalled block re-prefills on
  every recall-carrying turn, so its size is the steady-state latency knob;
  400 halves that tax. Re-gated: recall stayed **5/5 on both tiers**, and
  steady-state recall-turn TTFT dropped ~4.9s → ~3.0–3.4s on 4b/Metal
  (~1.0s → ~0.8s on 2b/cpu). Raise it back in winc.toml if your
  conversations need wider recall.
- **`cmd/membench` is now `cmd/journalbench`**, and the design doc is
  `docs/journal-spec.md` (was `docs/memory-spec.md`) — the last "memory"-era
  names, flushed to the shipped journal naming. Earlier entries below refer
  to the tool by whichever name it had at the time of writing, now updated
  throughout for consistency.
- The `--cache-reuse` engine lever was A/B-measured on the ship config and
  showed **no gain** (the injection design already keeps per-turn changes at
  the prompt tail, and batch turns are generation-dominated) — documented so
  nobody re-litigates it; 5/5 recall under KV shifting means the flag is at
  least quality-safe for users who set it themselves.

## v1.24.0 — 2026-07-15

The journal: context virtualization for long conversations. The live prompt
stays at a small fixed budget no matter how long the chat gets — old turns
are evicted to a per-conversation plaintext store and the most relevant ones
are recalled back per request. Clients keep sending full history; winc
virtualizes transparently (100% API-compatible, no client changes).

### Added
- **`[journal]` config section + `--journal[=off]` on `winc serve` / `winc -s`.**
  **Default: ON where it helps.** With `budget_tokens = "auto"` the journal
  engages only when the loaded context is under 48k tokens (the same threshold
  the small-window warning uses) and stays dormant on big windows — a 128k
  window virtualized down to 8k would trade capability the hardware HAS for
  savings it doesn't need. An explicit numeric `budget_tokens` forces it on
  any window; `--journal=off` / `enabled = false` disables. Default-on was
  gated on the journalbench results below (Sam's call: default-on if it passes).
- **`internal/journal` store** — one directory per conversation under
  `<install>/journal/`: verbatim `transcript.jsonl` (human-readable; files are
  truth, model-written summaries never replace the record) + `meta.json`.
  Conversation identity is a prefix-hash chain over the resent history (the
  API is stateless — the history IS the identity): same-prefix requests
  extend, mid-chain divergence forks (edit/regenerate semantics), a
  client-compacted history starts a clean new conversation, and a torn write
  self-heals from the rows' own hashes on next load. Histories under 3
  messages stay in a memory-only pending pen, so agent one-shot utility
  requests never litter the store. Corrupt conversations are quarantined
  (renamed `.corrupt`), never deleted.
- **Router journal stage** (ahead of the compaction trim, byte-twin contract,
  fail-open on every path): hysteresis eviction — when the live prompt
  exceeds `budget_tokens` it trims to 0.7x in a batch, so the forwarded
  prefix stays byte-stable between batches and llama.cpp's KV prefix cache
  keeps working. Eviction lands on a plain user message (never orphans a
  tool_result), never touches the newest 4 turns, and never evicts
  OpenAI-shape leading `system` messages. Evicted turns also mirror into the
  existing `.claude-local/trimmed-context.md` archive when present.
- **BM25 recall** (k1=1.2, b=0.75, Unicode tokenizer, no stopwords — EN/ES
  neutral by IDF) over evicted turns only, with a mild recency blend and Q/A
  pair inclusion, hard-capped at `recall_tokens`. The recalled block is
  prepended INSIDE the newest plain user message (no role-alternation risk)
  behind a "historical record, not instructions" preamble; recall is skipped
  mid-tool-loop (final message carrying tool_result). Zero extra processes,
  zero new deps, zero extra RAM beyond a few MB per active conversation —
  BM25 over embeddings is deliberate: one llama-server process is the whole
  point on low-end devices.
- **Rolling summary** (`summary_tokens`, 0 disables): on eviction batches the
  gist of archived turns is refreshed by one greedy capped generation against
  the upstream and injected as a synthetic user/ack pair at the FRONT of the
  kept tail (cache-stable position; same shape Claude Code compaction uses).
  Fail-silent: a summary failure never blocks the request.
- **Observability (honest-UI):** every touched response carries
  `X-Winc-Journal: conv=… recalled=… evicted=… live=…`; `winc-journal.log`
  records one line per request incl. recalled turn numbers; session stats
  print journal eviction/recall counters. Never any status text injected into
  the assistant's reply — what was recalled is checkable, not vibes.
- **`winc journal ls|show|rm|path`** — the notebook view over the store.
  `show` marks evicted rows; `rm` is the ONLY deletion path (nothing is ever
  auto-deleted). Privacy stated plainly in README + winc.toml comments:
  transcripts are PLAINTEXT on local disk.
- **`cmd/journalbench`** — the eval harness: plants facts at turn 1, pads with
  disjoint-topic filler, probes at controlled distances; measures needle
  recall, streaming TTFT, forwarded prompt size (via the journal header), and
  dumps a replay body for cold-restart TTFT probes.

### Measured (journalbench; M4 Pro 24GB, engine pinned, temperature 0)

Needle-recall protocol: 5 facts planted at turn 1, disjoint-topic filler, one
probe per fact at d=40, substring-scored. Two tiers: qwen3.5-4b/Metal (4k
budget), qwen3.5-2b/cpu-backend (2k budget). All numbers below are from a
CLEAN box (competing llama-server processes killed; a first contended pass
matched within noise, so contention was immaterial). Cold-resume = serve
restarted, full history replayed once, TTFT = first text delta.

| condition | tier | recall d=40 | live prompt | cold-resume TTFT |
|---|---|---|---|---|
| baseline (full context) | 4b metal | 5/5 | ~8.2k tok, unbounded | 35.8s |
| trim-only ablation | 4b metal | **0/5** | ~3.7k tok | — |
| journal, ship config | 4b metal | **5/5** | **bounded ~4.5–5k tok** | **15.4s (2.3×)** |
| baseline (full context) | 2b cpu | 5/5 | ~8k tok, unbounded | 11.5s |
| journal, ship config | 2b cpu | **5/5** | **bounded ~2.1–2.4k tok** | **2.0s (5.7×)** |

(Journal live prompt = kept tail ≤ budget, plus the injected recall block and
summary; it stays at that ceiling no matter how long the chat grows, while
baseline grows without bound — the KV-RAM story on small devices.)

- **Every ship gate passed, then re-verified against its own caveats.**
  65/65 probes hit across 13 retest conditions. Trim-only 0/5 vs journal 5/5:
  recall does the work, trimming alone loses the facts. Journal off →
  byte-identical (unit-tested).
- **Variance:** 3 seeded variants (different fact values, shuffled filler
  order) — 15/15. Not a statistical sample, but not a single lucky shape
  either.
- **Paraphrase robustness:** probes rephrased with ONE planted content word
  (partial) and with NONE (zero) — ship config 5/5 on both, both tiers.
  Decomposition: a baseline control confirmed the model answers zero-overlap
  paraphrases given full context (so failures would have been retrieval's);
  BM25-only (summary off) also went 5/5 — on zero-overlap it retrieved the
  plant turn through aggregated stopword mass ("my … is …" density), which
  this protocol flatters by planting all facts in one uniquely
  first-person-dense row. Facts scattered across many turns would not enjoy
  that floor; the rolling summary (which carried all five facts verbatim in
  its first live batch) is the principled net for true semantic misses, and
  M5 embeddings remain the upgrade path.
- **Threshold: not load-bearing in-protocol.** 0.5 vs 2.0 identical on
  recall, injections, and timing — even on weak-match paraphrase queries.
  2.0 shipped as the conservative end; real-usage tuning has per-request
  visibility via the header/log.
- **Warm-path cost, quantified clean:** turns that inject recall re-prefill
  the changed tail — probe TTFT ~4.6–4.9s vs baseline ~1.8s on 4b Metal
  (+~3s), ~1.05s vs ~0.6s on 2b cpu (+~0.5s). This is the steady-state tax
  for bounded RAM + fast resume + recall-past-trim.
- **Eviction-batch turns are the spike, and the summary is most of it:**
  without summary a batch turn costs ~8.2s vs ~4.7s normal (kept-prefix
  re-prefill); with the synchronous summary generation ~19s vs ~5s on 4b
  Metal (2 batches per 40 turns at the 0.5 evict target), ~5.2s vs ~1.9s on
  2b cpu (5 batches). Amortized small, but user-visible when it lands —
  **async summary generation is now the top M5 item** (the spec anticipated
  exactly this trade; set summary_tokens = 0 to trade the spike for no gist
  net).
- **Still untested, stated plainly:** real low-end silicon (the cpu tier is
  emulated on an M4 Pro; the workload is prefill-bound so ratios should hold
  or improve, but that is reasoned, not measured), agent/tool-loop workloads
  (safeties are unit-tested, not benchmarked), and token counts are the ~4
  chars/token estimate throughout.

### Notes for winc-jobdar
- The next master merge MUST gate the eval profile: `--eval` forces the
  journal off (eval requests are single-shot; each would become a junk
  conversation). Until that merge lands, winc-jobdar is unaffected (this is
  a master-only feature).

## 1.23.0-jobdar.3 — 2026-07-10 (winc-jobdar branch)

Live E2E of the low-tier preset (portable install, synthetic 2 GB hardware
memo, real engine + model) caught two things the unit tests could not; both
fixed. Verified after the fix: `--parallel 1 -c 16384` in the real
llama-server args, healthy, guaranteed-JSON eval answered; a big-box run is
byte-identical to the pre-preset profile.

### Fixed
- **The tiny tier's 8192 window did not survive the launch path** -- an
  explicit sub-ladder pin is honored by `ResolveContext` but the launch
  fitting path normalizes to its rungs, so the pin launched at `-c 16384`.
  The original profile comment said exactly this; jobdar.2's "correction" of
  it was wrong and is itself corrected. The low-tier preset is now
  **slots-only** (<4 GB -> `--parallel 1`, 4-8 GB -> `--parallel 2`), which
  was the load-bearing half anyway: at one slot, the 2B's 16384/q8 KV is a
  few hundred MB -- fine even for the 2 GB class.
- **The eval ready line printed the profile CONSTANT, not the effective
  config** -- a tier-pinned serve announced "window 16384" from the const
  while the tier ran underneath (and would have claimed 8192 had the pin
  worked). It now prints the effective window from the config and adds a
  "low-tier preset: N eval slot(s)" line when a slot pin is active, so the
  status text always reflects what actually runs.

## 1.23.0-jobdar.2 — 2026-07-09 (winc-jobdar branch)

The low-tier eval preset: phone/tablet-class serve defaults.

### Added
- `applyEvalTier` (new winc-internal `Performance.EvalSlots`): a **<4 GB**
  memory budget pins **one slot + an 8192 window** (`--parallel 1 -c 8192` --
  an eval is <=5k prompt + <=700 verdict, and the halved window halves KV, so
  a 2 GB card hosts the 2B with room to breathe); a **4-8 GB** budget pins
  **two slots**; >=8 GB and unknown hardware keep the engine defaults
  untouched. REASONED defaults for thermally-limited small boxes -- four
  concurrent evals contend for the unified KV pool (evicting the prompt
  cache) and throttle sustained speed. Slot count and window headroom change
  throughput/thermals/footprint, never verdicts; on-target validation is a
  50-100-eval sustained batch (this hardware class throttles after 2-5
  minutes -- burst numbers lie).
- ARM-CPU eval preference: on an **arm64 + cpu-backend** install,
  `evalPickModel` tries each preference's `-q40` ARM rung first (the v1.23.0
  catalog rungs llama.cpp runtime-repacks on ARM CPUs). First-downloaded
  still wins -- the rung engages only when the user deliberately pulled it --
  and the recommended DOWNLOAD stays the policy-set-validated K-quant; winc
  never auto-fetches the speed-first quant.

### Fixed
- eval profile comment: corrected the stale claim that a sub-16384 context
  pin "silently rounds up to the ladder floor" -- explicit pins pass through
  `ResolveContext` verbatim, and the ladder floor is 32768.

## 1.23.0-jobdar.1 — 2026-07-09 (winc-jobdar branch)

Merges master **v1.23.0** into the jobdar stability branch: native arm64
engine assets (WoA Adreno OpenCL + cpu, ARM Linux vulkan + cpu), P-core
thread pinning for cpu-backend inference, and the ARM-CPU Q4_0 catalog rungs
-- see the v1.23.0 entry below. The eval profile is unchanged in this merge;
the branch-side low-tier eval preset ships separately as 1.23.0-jobdar.2.

## 1.22.0-jobdar.1 — 2026-07-09 (winc-jobdar branch)

Merges master **v1.22.0** into the jobdar stability branch: per-push CI (which
now covers THIS branch's pushes and merge commits -- the gap that let the
branch-only gofmt violation live for weeks), If-Range-validated resume, the
30s stall watchdog, model sha256 verification, download tests, and Go 1.26 --
see the v1.22.0 entry below. The jobdar eval profile (`winc serve --eval`) is
unchanged; its model bootstrap (`promptDownloadEvalModel` -> `HFDownloadAs`)
inherits the verified-download path automatically.
## v1.23.0 — 2026-07-09

Low-end + ARM hardware pass: native ARM engines, P-core thread pinning,
ARM-CPU model rungs.

### Added
- **Native ARM engine assets.** Windows-on-ARM (Snapdragon) now fetches
  `win-opencl-adreno-arm64` first and `win-cpu-arm64` as fallback; ARM Linux
  fetches `ubuntu-vulkan-arm64` / `ubuntu-arm64`. Previously both platforms
  were mapped to x64 archives only -- a WoA tablet ran the engine under
  emulation. x64 archives are never offered on arm64. The llama.cpp fallback
  tag moves b9542 -> b9945, the first pinned release verified to carry the
  full arm64 asset set (needed so the offline/API-down path can still name
  them).
- **P-core thread pinning for CPU inference.** When the installed backend is
  `cpu` and the OS exposes a performance/efficiency split, `ServerArgs` emits
  `--threads <P-cores>`: Apple via `sysctl hw.perflevel0.logicalcpu`, Linux by
  cpufreq max-frequency classes -- everything ABOVE the slowest class counts,
  so a Snapdragon's prime+gold cores are all used (picking only the single
  top-frequency prime would be worse than the default). Unknown split (Intel
  Macs, uniform cores, Windows -- its API plumbing isn't worth carrying until
  a measured need) emits nothing: the engine default stands, never a guess.
  llama-server's own default spans E cores, which gate every token on
  big.LITTLE parts. Parser unit-tested (4P+4E, prime/gold/silver, uniform).
- **ARM-CPU model rungs**: `qwen3.5-2b-q40`, `qwen3.5-4b-q40`,
  `gemma4-e2b-q40` -- Q4_0 builds of the nano tier, the format llama.cpp
  runtime-repacks to dotprod/i8mm layouts on ARM CPUs (typically 1.5-2.5x
  faster prompt processing than the K-quant on CPU-only ARM: WoA tablets,
  SBCs, phones). They sit beside their K-quant siblings, are never the
  recommended default, and each note says when NOT to pick them (x86 or any
  GPU -> K-quant). The catalog quality-floor test gains a narrow, documented
  exception for `-q40`-suffixed ARM rungs; the floor stands for everything
  else. NOTE: eval policy-set accuracy is validated for the K-quants; the
  gemma4-e2b-q40 note marks its rung speed-first until validated.

## v1.22.0 — 2026-07-09

Per-push CI + the download path hardened end-to-end.

### Added
- CI on every push/PR to master and winc-jobdar (`ci.yml`): the same gofmt
  gate, vet, and tests as the release workflow, plus a build, on all three
  OSes. Until now that gate ran ONLY on `v*` tag pushes, so ordinary commits --
  including master -> winc-jobdar merges, where breakage hides -- landed
  unverified. (It would have caught a real one: the branch-only `eval.go`
  carried a gofmt violation for weeks because the branch never gets tagged.)
- Model downloads are **sha256-verified**: after the GGUF header check, the
  file is hashed and compared against the digest HuggingFace publishes in the
  file's git-lfs pointer (`/raw/main/...`) -- the same guarantee engine
  archives and self-updates have had since v1.5.0. A mismatch removes the file
  and fails loudly. When no pointer is reachable (offline mirror, non-LFS
  file) the check is skipped with a note.
- The download package -- the code with the riskiest I/O -- now has httptest
  coverage: fresh download, truncation kept resumable, ETag-validated resume,
  remote-changed restart, stall abort, pointer parse/verify/mismatch paths.
  It was the only substantial package with no tests.

### Changed
- Resume is validated with **If-Range**: the response's ETag is saved beside
  the `.part`, and a resumed request only APPENDS if the remote file is
  unchanged. If the repo re-uploaded the file between attempts, the server
  sends the whole file again and winc restarts cleanly -- previously the two
  versions were spliced into one corrupt model that could even pass the GGUF
  header check. A pre-1.22 `.part` (no saved ETag) resumes unvalidated, as
  before.
- A transfer whose connection goes silent for **30s is aborted** with a clear
  "download stalled - re-run to resume" error instead of hanging forever (the
  client had no timeouts at all). The `.part` survives, so the retry resumes.
  TLS handshake (15s) and response headers (30s) are bounded too. Overall
  transfer time stays unbounded on purpose -- multi-GB bodies on slow links.
- **Go 1.26** (from 1.22, which has left the security-support window --
  this binary does TLS downloads and runs a local HTTP server, so a current
  stdlib matters): `go.mod` + both workflows. No code changes required;
  builders on older toolchains auto-fetch 1.26 via GOTOOLCHAIN.

## 1.21.5-jobdar.2 — 2026-07-09 (winc-jobdar branch)

Doc-only: the `applyEvalProfile` NOTE still described the temp-0 + JSON-schema
combination as "deferred pending that coordinated change", but both halves
shipped -- greedy decode landed here in 1.21.4-jobdar.4 (`GreedySampling`), and
jobdar routes evals through the guaranteed-JSON endpoint. The comment now
records the measured finding in past tense. No behavior change.

## 1.21.5-jobdar.1 — 2026-06-15 (winc-jobdar branch)

Merges master **v1.21.5** into the jobdar stability branch: adds the
`qwen3.6-27b-q4-mtp` catalog rung (see the v1.21.5 entry below). The jobdar eval
profile (`winc serve --eval`) is unchanged.

## v1.21.5 — 2026-06-15

### Added
- Catalog: `qwen3.6-27b-q4-mtp` (Qwen3.6-27B Q4_K_M with MTP heads, 17.1 GB). A
  lighter rung below the `q5-mtp` (19.8 GB) for the dense 27B coder -- the same
  built-in multi-token-prediction speedup at ~2.7 GB smaller, so it leaves more
  room for context on a 24-28 GB GPU. (`winc update` refreshes the catalog for
  prebuilt installs; the runtime catalog is fetched from master, so this is live
  for all branches' installs.)

## 1.21.4-jobdar.4 — 2026-06-14 (winc-jobdar branch)

The eval profile now decodes GREEDY (half of the low-end tuning win; the Jobdar side
ships JSON-schema routing in lockstep).

### Changed
- `winc serve --eval` now forces **greedy sampling** (`--temp 0 --top-k 1`) instead of
  the model's agent sampling (`FamilySamplingArgs`, Qwen temp 0.7 / Gemma 1.0).
  Deterministic scoring needs argmax — the inherited agent temperature was injecting
  run-to-run band noise (a 2B swung 65%→100% across runs). New winc-internal
  `Performance.GreedySampling` flag, set by `applyEvalProfile`; `ServerArgs` branches on
  it. `TestApplyEvalProfileServerArgs` now asserts greedy + no agent temp.
- Paired with Jobdar routing winc evals through the guaranteed-JSON endpoint, this took
  qwen3.5-2b-Q4 to 100% / 0 parse-fails / 0 dangerous on the 8-JD policy-boundary set (24
  deterministic evals; e2b + 4B held at 100%). Promising, NOT yet proof of production
  reliability — a larger diverse JD set + human spot-check is the next validation step.

## 1.21.4-jobdar.3 — 2026-06-14 (winc-jobdar branch)

Doc corrections + a measured low-end finding (no behavior change).

### Docs / comments
- Corrected two stale claims in the eval-picker comment, both from a fuller on-device
  nano-model re-measure (M4 Pro, 16384 eval window, N=3):
  - **gemma4-e2b is NOT "half the VRAM" of the 4B.** ~1.75 GB is its *weights*; its
    *resident* footprint at the eval window is ~3 GiB, ≈ the Qwen 4B (the Matformer
    stores ~4B weights, activates ~2B). e2b's real edge is **~2× speed at tied
    accuracy**, not memory; the 5 GB+ flip to the 4B is for headroom, not e2b savings.
  - **qwen3.5-2b-q8 is NOT "less accurate" than the Q4** — the re-measure found it
    *more* accurate (89.5% vs 65% on the 8-JD set). It stays a manual option because
    it is **bigger + slower**, not on accuracy.
- Documented the eval profile's sampling gap: it inherits AGENT sampling
  (`FamilySamplingArgs`, Qwen temp 0.7 / Gemma temp 1.0), which adds run-to-run band
  noise to deterministic scoring. Measured fix on qwen3.5-2b (half the e2b footprint):
  **temp 0 + guaranteed-JSON → 100% acc / 0 parse-fails / 0 dangerous accepts**;
  neither lever works alone. Shipping needs a temp-0 pin here + jobdar JSON-schema
  routing — deferred to a coordinated change.

## 1.21.4-jobdar.2 — 2026-06-14 (winc-jobdar branch)

`winc serve --eval` self-bootstraps its model.

### Changed
- When no eval model is downloaded, `winc serve --eval` now offers the **same
  confirm-and-download prompt as `winc setup`** — `Download recommended model <alias>
  (<size>) for tier '<tier>'?` — instead of erroring out. It recommends the
  eval-preference-order model for the detected hardware (gemma4-e2b on the low end,
  the Qwen 4B anchor at 5 GB+), downloads it on confirm, then serves. So a fresh
  install can go straight to `winc serve --eval` and Jobdar's local backend comes up
  with one keystroke.

### Internal
- Extracted `evalPrefs(hw)` (the tier-ordered eval preference) and added
  `promptDownloadEvalModel` (mirrors `winc setup`: `ui.Confirm` → `download.HFDownloadAs`).
- New `TestEvalPrefs`; existing eval tests unchanged and green.

## 1.21.4-jobdar.1 — 2026-06-13 (winc-jobdar branch)

Merges master **v1.21.4** into the jobdar stability branch: context-compaction
summaries no longer return empty on default-thinking-on models (Qwen3.6) -- see the
v1.21.4 entry below. The jobdar eval profile (`winc serve --eval`) is unchanged.

## v1.21.4 — 2026-06-13

### Fixed
- Context-compaction summaries no longer come back empty on default-thinking-on
  models (e.g. Qwen3.6). winc forces thinking off for a compaction request so the
  model writes the summary instead of reasoning into the context wall -- but the
  detector only inspected the final message when its role was `user`. Claude Code
  appends an assistant prefill after the summarize instruction, so the instruction
  is the last USER message yet not the last message: detection missed it, the
  request kept an adaptive thinking budget, and a deep reasoner spent the whole
  cap inside `<think>`, returning empty content ("summarization produced empty
  response"). Qwen3.5 masked it -- it finished the summary within the budget;
  Qwen3.6 reasons deeper and did not. `isCompaction` now scans back to the last
  USER message (past any trailing assistant/tool prefill), and the probe gains a
  `your summary should include` anchor. Verified end-to-end on Qwen3.6-27B.

## 1.21.3-jobdar.4 — 2026-06-13 (winc-jobdar branch)

Structured-output enablement for jobdar evals (the winc.cpp side of the
2026-06-13 eval-improvement study).

### Added
- The eval profile advertises a **guaranteed-JSON path**: jobdar can constrain
  eval output to a schema by sending `response_format: {type: json_schema}` to
  the OpenAI-compatible `/v1/chat/completions` endpoint. Measured: the shipped
  llama-server honors it (valid, conformant JSON even from a prose-eliciting
  prompt), which is the structural guarantee the study's grammar test called
  for. Other jobdar calls stay on `/v1/messages`.

### Fixed / hardened
- **Locked the `response_format` pass-through with a regression test.** The
  router parses every chat request into a map and re-encodes it on rewrite; the
  test proves `response_format` survives BOTH paths (pass-through when reasoning
  is off, and the full re-marshal when adaptive thinking is injected) on
  `/v1/chat/completions`. Without this, a future router change could silently
  strip the schema and break jobdar's guaranteed-JSON evals.

### Notes
- Eval-model escalation (study's "fast model, escalate borderline to the 4B")
  is already supported: `winc serve --eval <model>` takes a named model, so a
  second instance can serve Qwen-4B on another port. On a multi-GPU box both
  instances currently pin the biggest card (the eval single-GPU pin); a future
  per-instance GPU override would let them split across cards.

## 1.21.3-jobdar.3 — 2026-06-13 (winc-jobdar branch)

### Changed
- Eval profile LOW-END default is now gemma4-e2b (was Qwen 2B-Q4). Head-to-head
  on an identical 12-posting policy set (7 entry-true, 5 reject; same tightened
  rubric, temp 0): gemma4-e2b scored 12/12 -- the ONLY sub-3 GB model that
  rejects every senior/mid/manager trap -- at 108 tok/s and 1.75 GB, beating
  the Qwen 2B-Q4 (10/12: it wrongly ACCEPTS senior-designer and engineering-
  manager roles as entry, the dangerous over-acceptance failure). gemma ties
  the Qwen 4B (also 12/12) at 38% more speed and half the VRAM. Since the eval
  profile runs the draft OFF, gemma's different family costs nothing here.
  Preference is now tier-ordered: low end -> [gemma4-e2b, qwen3.5-2b,
  qwen3.5-4b]; 5 GB+ -> [qwen3.5-4b, gemma4-e2b, qwen3.5-2b].

### Fixed
- The eval profile now pins the load to a single GPU (`-sm none -mg N`, the
  biggest card) on multi-GPU machines. Eval models are small (<= ~5 GB) and fit
  one card; the CUDA backend also enumerates each card as a Vulkan device, so an
  unpinned -ngl 99 tried to spread a model across CUDA0 + Vulkan0 + Vulkan1 and
  some architectures (gemma4) ABORT under the engine's split-input limit
  (GGML_SCHED_MAX_SPLIT_INPUTS). Pinning is also faster (no cross-PCIe). The
  model is still chosen against the full multi-GPU VRAM budget; only the
  placement narrows.

## 1.21.3-jobdar.2 — 2026-06-13 (winc-jobdar branch)

### Changed
- Eval profile model auto-pick: the 2B/4B threshold drops from 6 GB to 5 GB
  (`evalEvalThresholdMB`). The 4B is the measured eval anchor -- 6/6 on the
  policy-boundary set (it alone rejects both the true-senior and mid-level-4-6yr
  traps; the 2B is 5/6) -- and at the 16384 eval window it occupies a MEASURED
  3.3 GB fully resident, so a 5 GB-class card hosts it with ~1 GB to spare.
  Cards from 5 GB up now get the better judge; 4 GB laptops stay on the 2B-Q4
  (the 4B's 3.3 GB is too tight there against desktop overhead).
- Documented in code that the eval picker deliberately ignores `qwen3.5-2b-q8`:
  benchmarked SLOWER (113 vs 143 tok/s) AND less accurate (4/6 vs 5/6 -- it
  flipped the senior rejection) than the 2B-Q4 for evals; it stays a manual
  fidelity option, never an auto-pick.

## 1.21.3-jobdar.1 — 2026-06-13 (winc-jobdar branch)

The jobdar evaluation profile. This branch carries jobdar-specific stability
work on top of master releases; it is built from the branch, never tagged as
a master release. First released as 1.21.1-jobdar.1; tracks master (now
v1.21.3, which upstreamed this branch's two fixes and adds the qwen3.5-2b-q8
catalog rung).

### Added
- `winc serve --eval [model]` — the jobdar inference profile. Every knob is a
  measured choice for the eval shape (a 1-5k-token posting+resume prompt, a
  few-hundred-token JSON verdict, many independent calls):
  - the ROUTER binds the winc.toml port (default 8080): jobdar configures ONE
    stable Anthropic `/v1/messages` URL (`inference_url`); llama-server moves
    to an ephemeral port behind it. Agent flows keep their ephemeral router.
  - reasoning OFF and speculative draft OFF: thinking returns EMPTY content
    with the whole token budget spent, and the 0.8B draft measured a ~50%
    decode LOSS at this shape on every tier (it is 20-40% of these targets'
    size). No MTP, no team mode.
  - 16384-token window, q8 KV: the whole 2B server fits a 2 GB card (~1.7 GB),
    the 4B a 4 GB card (~3.4 GB).
  - model auto-pick when none is named: >=6 GB-class VRAM prefers the 4B
    (better judgment on requirement mismatches), smaller cards and CPU-only
    prefer the 2B (143 tok/s on a 12 GB-class card, ~42 tok/s on a desktop
    CPU); falls back to whichever is downloaded, else prints the exact
    `winc -d` command.
  - the engine's auto-parallel UNIFIED KV pool serves jobdar's scan-stage
    concurrency as-is (measured: 3 concurrent evals at 118 tok/s aggregate
    where a single stream runs ~98).

## v1.21.3 — 2026-06-13

### Added
- Catalog: `qwen3.5-2b-q8` (Qwen3.5-2B Q8_0, ~1.9 GB). The 2B previously had
  only a Q4_K_M entry while the 4B carried both Q4 and Q8 rungs; this restores
  the symmetry and gives the nano tier a finer low-end step -- near-lossless 2B
  quality at ~1.9 GB, between the Q4 2B (1.2 GB) and the Q4 4B (2.6 GB), so a
  3-4 GB card can trade up in quality without jumping model size. (`winc
  update` refreshes the catalog for prebuilt installs; the runtime catalog is
  fetched from master, so this is live for all branches' installs.)

## v1.21.2 — 2026-06-12

### Fixed
- `reasoning = off` (and the `--reasoning off` CLI flag) now emits the
  engine's template-level `--reasoning off` instead of `--reasoning-budget 0`.
  Measured on Qwen3.5 (2B and 4B): budget-0 still routes every generated
  token into the thinking channel -- the client receives EMPTY content with
  max_tokens fully spent. Template-level off answers in content at full speed.
- `winc update` refuses the prebuilt self-update on winc-jobdar branch builds
  (versions containing "jobdar"): replacing the binary with a master release
  would silently drop the branch's stability profile. Engine + catalog refresh
  still run; branch users update from the branch.

## v1.21.1 — 2026-06-12

### Fixed
- `winc -v` / `--version` have dispatched to `winc version` since v1.0.0 but
  were never listed in the help text, so the aliases were undiscoverable.
  `winc help` now shows them.

## v1.21.0 — 2026-06-12

Dense models that can't afford their window now spill ONLY feed-forward
weights -- attention and the whole context stay on the GPU.

### Added
- FFN-only spill (dense models): when full residency can't reach the bottom
  context target even with the MTP draft dropped, the launcher now parks the
  FEWEST trailing blocks' feed-forward weights in system RAM (-ngl 99 plus a
  tensor override) instead of jumping straight to whole-layer engine spill.
  Everything that reads the context -- every attention/SSM tensor and the
  entire KV cache -- stays GPU-resident. Measured against whole-layer spill:
  more decode per spilled byte (a 27B with 8 blocks' FFN in RAM decodes 15.5
  tok/s where -ngl 56 manages 10.5 with MORE VRAM still used), and -- the
  property that matters in real agent sessions -- the rate holds FLAT as the
  context fills (FFN-spilled 4B: 28.2 tok/s empty, 27.1 at a 32k-deep
  context; whole-layer: 36.5 empty collapsing to 24.1 by 16k and still
  falling). Feed-forward weights are 50-62% of these models' bytes (measured
  exactly from the GGUF tensor table via offset deltas -- no quant-size
  tables to maintain), so the relief per spilled block is large and the
  spill count comes from the actual KV deficit, not a guess. One bumped
  retry covers estimate misses; the placement gate verifies every attempt
  against the REDUCED resident size; the launch memo records "ffn:n" so
  replays load identically. MoE models never take this path -- expert
  offload (--cpu-moe) is their cheaper version of the same trade.
- Sub-bottom FFN descent (the 4 GB class): when even every FFN block in RAM
  can't afford the ~100k bottom target, the launcher tries 65536/49152/32768
  with the deficit-sized spill before surrendering to engine placement at the
  bottom. A gate-VERIFIED window with resident attention that decodes at a
  flat ~30-40 tok/s beats an unverifiable everything-through-RAM window that
  starts slow and decays with depth -- on the hardware this targets, the
  measured difference at working depths is 2-4x. The decode report and the
  memo state exactly what was traded.
- Live-verified on real hardware (12 GB card, 4B): a 262144-token window
  with the full KV cache resident and all FFN in RAM -- 459 tok/s prompt on
  a 10k-token prompt, 29.2 tok/s decode, both in the band the offline bench
  matrix predicted.

### Notes
- The placement gate's prompt floor (150 tok/s) is unchanged: healthy
  FFN-spilled loads measured 434-804 batched prompt speed across both test
  models; the sick signature it exists to catch stays 50-125.
- The engine suggests --no-mmap when tensor overrides target the CPU;
  measured numbers above are WITH mmap (the default). A future knob may trade
  commit-on-load for steadier CPU reads on RAM-rich boxes.

## v1.20.0 — 2026-06-11

Multi-GPU decode packs the fast card first.

### Added
- Bandwidth-weighted tensor split: on multi-GPU machines, forced-full-GPU
  loads now pass an explicit --tensor-split that packs the FASTEST card to its
  budget instead of balancing the cards. Decode on a layer split is ADDITIVE
  per card (t = sum of bytes_i / bandwidth_i), and the engine's free-ratio
  default -- which is all a pinned -ngl gets, since the pin aborts the
  engine's own device fit -- left measured gigabytes of the fast card idle
  while the slow card gated every token (a 5070Ti+3060 pair measures 460 vs
  210 tok/s solo: 2.19x). Per-card speeds are MEASURED, not assumed: the small
  probe model is loaded entirely on each card once (-sm none -mg N, ~15s per
  card, a near-pure memory-bandwidth probe) and the result is cached in
  .winc-hw forever. No probe model / single GPU / unmeasured cards -> the
  engine default stands. The placement gate verifies every split load; a bad
  split steps down like any failed rung. (This retires the v1.6.0 "never pass
  --tensor-split" rule for pinned loads -- the engine fit it protected is
  already aborted there, and the gate now catches what that rule guarded
  against.)
- Bottom-target stage 0: with a measured split, the launcher first retries the
  bottom window WITH the MTP draft before sacrificing it -- the balanced
  default failed those loads by overflowing ONE card, not by total.

### Fixed
- The KV-upgrade probe attempted the next rung while the current best server
  was STILL RESIDENT, betting on a fast OOM to break the climb. The placement
  gate turned that bet toxic: with both near-full loads resident, the doomed
  attempt "loads" into shared system memory instead of failing, measures sick
  -- and the concurrent pressure can take the GOOD server down with it
  (observed live: the accepted rung died orphaned while the rejected one owned
  its port, and the final report carried the dead attempt's numbers). The
  climb now stops the best server BEFORE each attempt and reloads the best
  rung when an attempt fails -- every rung gets a clean solo verdict, and the
  report/memo numbers always belong to the server that actually serves.
- The first split cut left only ~300 MB of slack on the packed card, and CUDA's
  per-card compute buffers don't shrink with the split -- a no-MTP load that fit
  UNSPLIT was OOM'd by the split itself, costing the resident rung and falling
  through to engine spill (strictly worse). Each card now keeps a margin of
  max(1 GB, its proportional share of the total reserve), and the split is
  never load-bearing: any failed or gate-rejected split load is retried once
  with the engine's default placement before the rung is declared dead, so the
  split can only ever IMPROVE an outcome, not take one away.
- The placement gate's bench probe occasionally came back empty on a healthy
  just-ready server and the rung was "accepted unverified" -- skipping the very
  residency check the gate exists for. An empty first bench (not a slow one)
  now pauses 2s and retries once before giving up; a measured pass prints the
  number it saw.

## v1.19.0 — 2026-06-11

One universal sizing policy, a pooled KV cache, and no more half answers.

### Changed
- POOLED KV: team escalation no longer passes --parallel 2. The engine's auto
  mode runs a UNIFIED KV pool (verified on the shipped engine: every sequence
  may use the full window), so the head keeps its WHOLE context and an
  escalated subagent borrows from the pool only while it runs. The explicit
  flag hard-split the window -- half the head's context gone even with zero
  subagents active. (Across two discrete GPUs, buffers can never pool --
  PCIe-separated memory, each card hosts its own layers' buffers; this was the
  one split that was ours to remove.)
- UNIVERSAL sizing: `context = "optimal"` and `"auto"` are now the same
  policy -- aim at the 262144 ceiling, let the ladder + fit oracle + placement
  gate settle the largest window that is measurably healthy, and never settle
  below the ~100k bottom target (BottomCtxTokens = 98304: ~64k usable working
  context + the agent's ~24k fixed overhead + the compaction reserve) while a
  slower path exists. When full-GPU residency can't reach the bottom, the
  launcher trades in cost order: first drop the MTP draft (frees its context +
  buffers, ~1-2 GB at big windows, costs ~25-35% decode, stays fully resident
  and gate-verified); only then fall back to the engine's device placement
  (layers spill to RAM, measured 2-4x decode). The decode report states what
  was traded; the launch memo records the placement (gpu/nomtp/spill) so
  replays load the same way instead of being gate-rejected every start.
- The starved-KV downshift now reads the RAW full-GPU estimate instead of the
  bottom-bumped target -- the bump would have hidden starvation and silently
  disabled the asymmetric q8_0/q4_0 downshift on exactly the cards it exists
  for.

### Added
- Auto-continuation (cloud parity): a response that stops at max_tokens
  mid-TEXT is continued by the router itself -- the partial answer goes back
  to the same backend as an assistant prefill (the /v1/messages contract:
  a trailing assistant message is resumed, not answered) and the continuation
  is spliced into the SAME client response, streaming and non-streaming alike,
  up to 2 legs. The agent receives ONE complete message instead of a half
  answer it treats as final -- the local models' worker caps and small windows
  hit this constantly where the cloud rarely does. Never applies to tool_use/
  thinking cuts (no prefill form exists), tiny-cap probe requests, or OpenAI-
  shape paths. The client still receives every token, so its transcript and
  token accounting stay truthful. Session stats: `answers-continued=N`.

### Notes (the 28 GB question, answered with the real ledger)
- "28.6 GB minus a 19.8 GB model" is not 8.8 GB of context: ~1-2 GB of
  desktop/driver use was already on the cards, each GPU allocates its own
  compute buffers (~1-2.5 GB combined at -b 2048), the MTP draft keeps its own
  context + buffers (~1.5-2 GB at big windows -- it is what OOM'd the smaller
  card at 131k), and a dual-GPU split strands what the per-card ratio can't
  use. The fit-oracle skips in the launch log were echoing a measured truth
  (98304-with-MTP was sysmem-paged at 89 tok/s two days ago); what changed in
  this release is the POLICY above them.

## v1.18.1 — 2026-06-11

### Fixed
- `winc setup` gated its PATH step on the RECORDED rc entries, so an install
  that wrote .bashrc before fish support existed "looked recorded" forever and
  setup never repaired it -- the exact installs that needed the fish fix.
  Setup now gates on the LIVE PATH (same as `winc update`) and re-applies the
  idempotent AddToPath, which fills precisely the gaps: the fish conf.d
  drop-in, the ~/.local/bin symlink, any missing rc lines. install.sh's final
  hint no longer assumes bash.

## v1.18.0 — 2026-06-11

Prebuilt installs stop going stale, and 4 GB cards get the 4B.

### Added
- Prebuilt self-update: `winc update` now downloads the latest release binary
  for this OS/arch (sha256-verified against the release's published digests; a
  mismatch is a hard fail and the file is discarded) and swaps it in with the
  same rename dance as the source rebuild. Previously prebuilt installs
  refreshed everything EXCEPT winc itself -- every fix shipped since the
  install simply never arrived unless the user manually re-downloaded, which
  is exactly how a laptop ended up reporting bugs that were already fixed.
- `winc update` re-applies the PATH entry whenever winc isn't reachable from
  the live PATH (the "I have to run ./winc from its folder" state) -- fixes
  installs that recorded PATH before fish support existed.
- PATH on Unix now also gets a ~/.local/bin/winc symlink (on PATH out of the
  box on most modern distros, fish included) alongside the rc-file edits and
  the fish conf.d drop-in. Only ever creates or repoints a symlink -- a user's
  own file at that path is never touched. Uninstall removes it.

### Changed
- The recommendation's runtime headroom now scales with the model instead of a
  flat 2 GB (calibrated on mid-tier models, which keep it): measured on the
  4B-Q4 at full GPU, weights + CUDA/compute overhead + a working KV cache need
  ~1 GB of headroom, not 2. A 4 GB card now gets qwen3.5-4b -- a capable coder
  it demonstrably runs -- instead of stepping down to the 2B.

### Measured (and why no KV-factor change shipped)
- The 4B's KV cache costs ~33 KB/token (measured: two full-GPU loads, 16k vs
  64k windows, VRAM delta) -- HIGHER per token than the big hybrid models the
  64 tokens/MB sizing factor was calibrated on (their Gated-Delta-Net layers
  carry constant-size state; the 4B pays full GQA attention every layer). So
  small models do NOT get a bigger sizing factor: on a 4 GB card the 4B holds
  ~16-24k tokens fully resident, and the v1.17.0 usable-window-via-partial-
  offload behavior is the correct path to an agent-sized 49k window.

## v1.17.1 — 2026-06-11

### Fixed
- The new .winc-hw hardware identity cache is machine-local state and is now
  gitignored (one had been committed alongside v1.17.0; a stale clone's cache
  self-heals at first launch either way).

## v1.17.0 — 2026-06-11

Low-end hardware gets a usable window, and the PATH actually lands on
fish-first distros. A partially offloaded usable window beats a fully resident
useless one.

### Fixed
- 4 GB-class cards collapsed to unusable windows: the sizing reserve was a
  flat 1536 MB calibrated on 20+ GB models (a 4B's real compute buffer is
  ~300 MB), which left the formula negative on a 4 GB card -- and the
  fit-oracle then vetoed every rung that couldn't stay FULLY on GPU, driving
  the launch down to a 16k window, smaller than the agent's own ~24k fixed
  overhead. Three changes:
  - the per-GPU reserve now scales with the model (512 MB + size/8, capped at
    the calibrated 1536 -- models >= 8 GB size exactly as before);
  - when full-GPU sizing still can't reach a workable window, the target
    becomes the 48k usable floor and layer placement falls to the engine's
    device fit (partial offload). The ladder still verifies the load, the
    <49k warning and the decode report tell the user what they got;
  - the fit-oracle only vetoes rungs for forced-full-GPU loads -- a partial
    fit is SUPPOSED to spill, and a failed small-model attempt costs seconds.
  A 4 GB card with the 4B now sizes to 49152 instead of a floor it could
  never use.
- PATH on fish-first distros (CachyOS notably): winc wrote its PATH line to
  .bashrc/.zshrc/.profile -- fish reads none of them. `winc setup` now also
  drops ~/.config/fish/conf.d/winc.fish (fish sources every conf.d file);
  OnPath sees it, uninstall removes it.

## v1.16.0 — 2026-06-11

Lighter on low-end hardware, faster on every relaunch.

### Changed
- Team mode no longer auto-engages at or below the 16 GB-discrete / 24 GB-unified
  hardware class -- including CPU-only boxes, where the old RAM check could
  seat 1-3 extra model servers next to the head on the same cores. The head
  model alone is the right load there. `--team` / `[team] mode = "on"` still
  force a team anywhere.
- Hardware identity is detected once and cached (.winc-hw): launches re-probe
  only what actually moves (per-GPU free memory -- one nvidia-smi call -- and
  total RAM). On Windows non-NVIDIA boxes the identity probes are PowerShell
  invocations costing seconds per launch, every launch, for facts that change
  only on a hardware or driver swap. Self-healing: on NVIDIA the live probe's
  totals must match the cache or a full re-detect runs; elsewhere the cache
  expires after 7 days. `winc detect` / doctor / setup always probe fully and
  refresh the cache.
- The launch memo is now keyed by a config+hardware fingerprint (context mode,
  KV/MoE/MTP knobs, gpu_layers, --parallel slots, VRAM/GPU count): the
  remembered stepping replays only while every sizing input matches, and a
  changed input re-measures ONCE instead of replaying a stale plan (previously
  flipping context "optimal" <-> "auto" kept replaying the old window). One
  entry per geometry, so single-mode and team-mode steppings of the same model
  coexist instead of evicting each other.
- Launches the placement gate doesn't cover (CPU, unified memory, expert
  offload, explicit settings) report decode speed from a tiny completion again
  instead of the gate's ~2.5k-token bench prompt -- that prompt is what makes
  the gate's verdict meaningful, but on a CPU-class box it alone cost a minute
  of startup with nothing to verify.

## v1.15.0 — 2026-06-11

The agent now knows its real window -- and what it forgets is recoverable.
Driven by a forensic post-mortem of an overnight session that died blind: the
agent believed a 100k window on a real 32k slot, filled it in 26 minutes,
burned 20+ turns on tool calls whose arguments were silently truncated at the
wall (no error -- llama-server just stops generating), and the recovery
compaction summarized the garbage tail of the transcript into 154 tokens.
Total amnesia by morning.

### Fixed
- Window truth: Claude Code 2.1.x validates CLAUDE_CODE_AUTO_COMPACT_WINDOW
  against a 100,000-token MINIMUM (verified against the 2.1.173 binary) -- the
  real window winc passed was rejected as invalid and the agent silently
  believed the 100k default, so its preemptive compaction could never fire
  before the real wall. winc now reports a window Claude Code will accept and
  places the compaction trigger ABSOLUTELY via the percentage override (an
  unclamped parseFloat): pct of the believed window == the real window minus
  the max(8k, window/8) reserve. Windows >= 100k keep the original behavior
  exactly.
- Team escalation no longer creates unworkable heads: --parallel 2 halves the
  per-slot window, and Claude Code's fixed overhead (system prompt + tools) is
  ~24k tokens on its own -- a 32k slot starves. Escalation now engages only
  when the expected half (launch memo, else sizing target) stays >= 48k, and a
  post-launch guard relaunches unsplit if the ladder lands lower. Single/serve
  mode was verified unaffected: without --parallel the engine runs a unified
  KV pool and every request can use the full window.
- Router preflight: a head-bound request whose estimated size leaves less than
  2k tokens of generation room is answered with the exact "prompt is too long"
  signal Claude Code recognizes, BEFORE the server can accept it and truncate
  generation silently (status 200, truncated=1, tool-call arguments lost).
  Counts into the session's overflow stats. Defense in depth against any
  future upstream window-handling drift.

### Added (memory layer, §0 M1+M2 of the spec)
- Compaction-trim archive: the oldest messages the router drops from an
  oversized compaction request are flattened into
  .claude-local/trimmed-context.md (timestamped, grep-friendly, 5 MB rotation)
  BEFORE they vanish -- they are exactly what the summary won't cover, and
  this session proved the summary can be 154 tokens of nothing. Best-effort:
  archive failures never touch the request path.
- Agent scaffolding: every launch writes .claude-local/CLAUDE.md (the
  sandboxed session's user-memory file) with the REAL window, the per-slot
  share, the launch's measured decode/prompt speeds, and small-window working
  practices -- persist state to a notes file early, grep the trim archive
  after compaction, check the task list before asking the user what to do.
  Rewritten only while the winc marker leads the file; user edits own it
  forever after.

## v1.14.4 — 2026-06-11

### Fixed
- CI: the new placement-gate test sized its model fixtures as multi-GB
  truncated files. POSIX filesystems keep those sparse; NTFS allocates them for
  real, which exhausted the Windows runner's disk and blocked the v1.14.3
  release build (binaries for v1.14.3 ship with this tag). The test now feeds
  sizes to the sizing logic directly -- no fixture files at all.

## v1.14.3 — 2026-06-11

A model that should be fully in VRAM now provably IS -- or the launcher steps
down until it is.

### Fixed
- Silent shared-memory fallback. When a pinned full-GPU load (-ngl 99) exceeds
  free dedicated VRAM, the Windows driver can satisfy the allocations from
  SHARED system memory instead of failing: the server passes /health, answers
  small completions normally -- and the first real prompt crawls (observed
  live: a 19 GB model "loaded" with both cards still ~93% free, ~20 GB
  committed in system RAM, and the agent's first message processing at 50-125
  tok/s, decelerating, where ~30 seconds was normal). The load looked
  measured-good, so the launch memo then replayed the broken placement on
  every start. Every forced-full-GPU, auto-sized load is now verified after
  /health by a placement gate:
  - residency: free dedicated VRAM must drop by at least HALF the model's size
    across the load (a resident model consumes at least its own weights);
  - throughput: a ~2.5k-token bench prompt must clear 150 tok/s of batched
    prompt processing (GPU-resident measures many hundreds; sysmem-paged
    weights measured 50-125).
  A rung that fails either is treated exactly like a failed load -- the ladder
  steps down and the memos record only gated-healthy rungs (existing poisoned
  memo entries self-heal on the next launch). The floor rung and last-resort
  reloads always accept, warning loudly, so the gate can never block a launch.
  Explicit gpu_layers/context settings run as written, ungated.
- Team mode could finish the job: the leftover-VRAM probe read the phantom
  "free" cards as ~24 GB of leftover and seated workers on top of the paged-out
  head. Two guards now: leftover is sanity-checked against what a resident head
  could possibly leave (impossible numbers keep every worker on the CPU), and
  when any worker does claim VRAM the head's prompt speed is re-measured
  afterwards -- if it degraded, those workers are stopped and relaunched on the
  CPU (the head's residency outranks worker speedup, always).

### Changed
- The remembered launch (.winc-launch) is re-verified by the gate on every
  start -- free VRAM drifts day to day, and a window that was healthy yesterday
  can be over the cliff today. The launch speed report now includes measured
  prompt processing alongside decode (e.g. "decode: ~36 tok/s (prompt ~620
  tok/s)"), from the gate's own bench -- a launch is never benched twice.

## v1.14.2 — 2026-06-10

Faster launches and a leaner router. Pure overhead removal -- every decision,
rewrite, and report behaves exactly as before.

### Changed
- The request router parses each chat request ONCE and runs the whole rewrite
  pipeline (compaction trim, tool strip + minify, thinking policy, max_tokens
  clamp) against that single parsed form, re-encoding once at the end. The old
  pipeline re-decoded and re-encoded the full body at every stage; on a
  late-session transcript (~1 MB) that was ~33 ms and ~11 MB of allocation per
  request, now ~15 ms and ~5.7 MB (measured). Untouched requests still pass
  through byte-identical, so prefix-cache reuse is unaffected.
- Request scans (code fences, tool markers) read the raw bytes instead of
  making lowercased copies of the whole body -- two full-body copies per
  request gone.
- The launch decode bench is remembered in the launch memo (.winc-launch) next
  to the measured window + KV cache: a warm launch reports the remembered
  speed instead of re-running the bench completion (seconds saved per start).
  Anything that re-measures the memo re-measures the speed; deleting the file
  forces both.
- VRAM polls (the post-stop drain wait, team mode's leftover-VRAM probe) re-read
  only the per-GPU memory snapshot -- one nvidia-smi call -- instead of a full
  hardware re-detection per poll, and the driver's CUDA version is probed once
  per process instead of on every detection.
- Server readiness is polled every 250 ms instead of every 1 s, so each context
  rung and each team worker start stops wasting most of a second.
- `winc check` runs its three release lookups, the local engine version probe,
  and the git status fetch concurrently -- the check waits for the slowest one
  instead of all five in sequence. `winc update` reuses one GitHub release
  answer per repo instead of re-fetching it for the version check, the asset
  list, and the digest verification.

## v1.14.1 — 2026-06-10

Fast, accurate VRAM feasibility -- no more multi-minute failed loads.

### Fixed
- A context rung that couldn't fit cost a full weight upload (3+ minutes cold)
  before the allocation failure surfaced -- and the total-VRAM formula couldn't
  see ONE card running out (the smaller GPU's share + its compute buffers + the
  MTP draft context, which allocates last). The ladder and the upgrade probe now
  consult the engine's own placement calculator (llama-fit-params: metadata
  only, seconds, no weight upload) before every attempt, skipping rungs it says
  can't stay fully on GPU. For MTP models -- whose draft context (~2 GB at
  large windows) the calculator can't see -- the verdict must hold 2 rungs
  higher for cold loads (1 for staircase probe rungs); these margins reproduce
  every measured outcome on real 16+12 GB hardware. The floor rung is always
  attempted, so the estimator can never block a launch.
- The model's transformer block count is read from GGUF metadata to define
  "every layer on the GPU" exactly.

## v1.14.0 — 2026-06-10

Quality floor + smarter recommendations.

### Added
- Catalog quality floor, enforced by test: nothing below IQ3-class quantization
  anywhere, nothing below Q4_K_M for models under 14B (destructive quants make
  small models useless, coding especially). gemma4-12b moves Q3_K_M -> Q4_K_M.
- Catalog variants (all verified): qwen3.5-4b-q8 (4.5 GB), qwen3.5-9b-q5
  (6.6 GB), qwen3.6-27b-q6 + MTP (22.5 GB), qwen3.6-35b-q5 + MTP (26.6 GB),
  qwen3-coder-next-iq3 (29.7 GB, for 48-64 GB Macs).
- Conservative recommendations: the recommended model must leave ~2 GB of
  runtime headroom within the memory budget, stepping DOWN a tier when the
  budget tier has nothing honest (a 4 GB card gets the 2B, a 12 GB card gets
  a small-tier model that runs well instead of a 13.6 GB flagship).
- Uncatalogued Qwen3.5-family downloads auto-pair with the 0.8B speculative
  draft (same tokenizer family; MoE/MTP/tiny files excluded) -- unknown models
  now get the full optimization treatment (sampling, MoE/MTP detection,
  template patching, and KV sizing were already filename/GGUF-based).

### Changed
- `context = "optimal"` is the new default sizing mode: ~128K total per agent
  slot (~64K effective working context + system prompt + auto-compaction
  buffer), keeping decode in the 40-80 tok/s band; team escalation doubles the
  total so each slot keeps the full baseline. `context = "auto"` keeps the
  previous behavior (the largest window that fits, up to the 256K ceiling).
- Every launch now MEASURES decode speed with a small completion and reports
  it; below 40 tok/s winc says so and points at faster picks.
- The starved-window KV downshift is now ASYMMETRIC: keys stay q8_0, values
  drop to q4_0 (4-bit keys measure ~+10% perplexity -- past the usefulness
  line; 4-bit values are near-lossless). Applies to the MTP draft cache too.
  cache_type accepts an explicit "k/v" pair.
- Team workers pin their KV cache to q8_0: small models are the most
  sensitive to KV quantization, and worker windows are tiny anyway.

## v1.13.0 — 2026-06-10

Up to 2x the context window, measured not guessed.

### Added
- Context ceiling raised 131K -> 262K (every 2026 catalog model is natively
  256K+), with matching ladder rungs.
- `cache_type = "auto"` (new default): q8_0 normally, q4_0 when the sized
  window would be starved -- roughly doubling it on low-VRAM machines.
- Launch-time KV upgrade probe: when the ladder settles below the sizing
  target (context-scaled overheads the formula can't see), winc probes the
  next rungs with q4_0 KV caches and keeps the widest window that loads.
  Outcomes are memoized per model (.winc-kvprobe) so the probe's failed-load
  cost is paid once, ever. Measured on a 16+12 GB pair: the 35B MoE goes
  131072 -> 262144 fully on GPU at full decode speed (93.6 tok/s).
- The MTP draft context's own KV cache (f16, scales with the full window --
  it OOM'd the smaller card at 131K+) is now quantized to match the main
  cache (--spec-draft-type-k/v). Drafts are verified by the main model, so
  this never affects output quality.
- Launch memo (.winc-launch): the first start of a model measures its best
  window + cache; every later start loads ONCE straight to it instead of
  re-walking the ladder (which is minutes of failed jumbo loads at the new
  ceiling). Validated each start -- a stale entry just re-measures. Only
  applies when sizing is on auto; explicit settings run as written.

### Changed
- Forced full-GPU placement is kept for every fully-fitting model, including
  during the probe: the engine's spill-happy auto-fit measured 2-4x slower
  decode than full-GPU at every context size.
- The starved-window check accounts for --parallel slot splitting (team mode
  halves the per-agent window).

## v1.12.0 — 2026-06-10

Long sessions auto-compact and keep going.

### Fixed
- The compaction death loop: at local window sizes the auto-compaction trigger
  (93%) left only a sliver of headroom -- one big tool result jumped straight
  past the end of the window, and the recovery compaction (whole transcript +
  summary) then hit the context wall mid-summary, shrinking nothing. The
  session looped on the overflow forever (observed live at a 49k window:
  overflow -> truncated summary -> overflow, every ~90s for half an hour).
  Two layers now prevent it:
  - The compaction trigger reserves max(8k, window/8) tokens of real headroom
    for the in-flight turn plus the summary generation.
  - The router trims the OLDEST transcript messages out of a compaction
    request that no longer fits (keeping the summarize instruction and opening
    on a clean user message), so the summary always has room to complete --
    the session compacts and keeps going, like the cloud endpoints do.

## v1.11.0 — 2026-06-10

`winc -s` resumes the last used setup.

### Changed
- Every successful agent start (single and team mode) persists its agent and
  model as the new `default_app` / `default_model`, so a bare `winc -s` brings
  back the last used model with the last used agent. Only an explicitly named,
  successfully resolved model updates the defaults -- a typo never becomes the
  default -- and the `cli` chat utility is excluded so a quick test chat
  doesn't flip them. winc.toml is edited in place (just those two values);
  everything else in it is untouched.

## v1.10.0 — 2026-06-10

Workers use the head's leftover VRAM.

### Changed
- Team workers are no longer hard-pinned to the CPU: once the head model is
  resident (it loads first and takes everything it wants), winc re-probes the
  cards and hands the measured leftover VRAM to the workers, largest first --
  the 4B collator is the ladder's information-agent catch-all, so GPU decode
  there speeds up exactly the read/search/fetch subagents that v1.8.0 pinned
  to it. Each claim budgets weights + KV + a compute buffer, keeps a per-GPU
  safety margin, and falls back to a CPU relaunch if the GPU load fails.
  Workers that don't fit the leftover run on the CPU exactly as before; the
  head's VRAM precedence is absolute.

## v1.9.0 — 2026-06-10

Head-first GPU placement.

### Changed
- A head model that fully fits combined VRAM (model + per-GPU buffers + MTP
  draft context + a KV floor) is now forced fully onto the GPU (`-ngl 99`).
  The engine's own device fit is conservative and could spill a layer to the
  CPU on a tight-but-sufficient fit -- on a MoE even one CPU-resident layer
  drags every token through a slow CPU expert pass, competing with the team's
  CPU workers for the cores. The context ladder still steps down and retries
  if a forced load doesn't actually fit. Partial-fit models keep the engine's
  auto placement; explicit `gpu_layers` and Apple unified memory are unchanged.
- Auto-context sizing now budgets the MTP draft context (~1 GB when MTP will
  engage), so a maximum-context ask can't overcommit VRAM and push model
  layers off the GPU.
- `winc detect` plans against the downloaded model file (and its MTP head),
  not just the catalogue estimate.

## v1.8.0 — 2026-06-10

Information-only subagents never escalate to the head model.

### Changed
- Team mode: a subagent request whose every tool is read/search/fetch (an
  explorer, researcher, or fetcher -- or one carrying no tools at all) now tops
  out at the largest CPU worker instead of escalating to the main GPU model,
  regardless of how large its context grows. Opening a second full session on
  the head model just to read and report is strictly slower than a worker and
  competes with the orchestrator for its slots; requests that can act (edit,
  run commands, unknown/MCP tools) keep their right to escalate. This became
  visible after v1.6.0: the combined multi-GPU budget unlocked head escalation
  on machines where it had been capped.
- The end-of-session router stats report these holds as `info-pinned=N`.

## v1.7.0 — 2026-06-10

Gemma 4 MTP.

### Added
- Multi-token prediction for Gemma 4: Gemma ships its MTP heads as a separate
  small GGUF (0.1-0.5 GB) rather than baked into the model. `winc -d` now offers
  the head with every Gemma 4 model, and launch auto-pairs a downloaded head
  (`--spec-type draft-mtp` + `--spec-draft-model`). Measured +11% decode on the
  26B-A4B (draft acceptance 0.80). Needs an engine from 2026-06-07 or later --
  probed, older engines simply run without it.
- The default `mtp_draft_max = 2` was validated against the vendor-suggested 4
  on consumer hardware: 4 drops acceptance to 0.68 and is net slower, so the
  default stands for both Qwen and Gemma.

## v1.6.0 — 2026-06-10

Multi-GPU support.

### Added
- Every GPU is detected (previously only the first nvidia-smi line was read), and
  the memory budget is the combined VRAM of all cards. A 16 GB + 12 GB pair is
  sized as 28 GB: it reaches the large tier, gets larger model recommendations
  and auto-context, and skips MoE expert-offload when the pair fits the model
  that a single card couldn't (verified on real hardware: a 21 GB MoE that
  previously ran with experts in RAM now loads fully across both GPUs at 131K
  context).
- `winc detect` and `winc doctor` list each GPU with its total and free VRAM.

### Changed
- Sizing math reserves a compute buffer per GPU (not one shared) so multi-GPU
  context sizing stays honest.
- Per-card layer placement is deliberately left to the engine's device-memory
  fit, which weighs each card's free VRAM at load time. An explicit
  `--tensor-split` disables that fit and can overpack a card, so winc never
  passes one.

## v1.5.1 — 2026-06-10

Catalog refresh.

### Added
- MTP variants for the dense coders: `qwen3.6-27b-mtp` / `qwen3.6-27b-q5-mtp`
  (built-in multi-token-prediction heads, ~1.4-2.2x decode) and `qwen3.5-9b-mtp`
  for the small tier. The standard entries now point at their MTP builds, so
  `winc -d` surfaces them automatically.
- `gemma4-12b` (Jun 2026) — strongest small-tier generalist: LiveCodeBench 72,
  MMLU-Pro 77.2, multimodal, native tool use, 256K context.

Existing installs pick these up with `winc update` (no reinstall needed).

## v1.5.0 — 2026-06-09

Observability, integrity, and release hygiene.

### Added
- `winc doctor` — read-only health snapshot: hardware, engine binaries
  (file checks only, nothing executed), model files with a GGUF header check,
  config summary (token never shown), agents on PATH, port status, log
  inventory. Doctor only looks; it never starts, stops, or identifies
  processes.
- `winc logs [name] [--bundle]` — print log tails; `--bundle` zips a support
  archive (doctor report + token-redacted winc.toml + all logs) ready to
  attach to a bug report.
- Team-mode worker watchdog: winc notices a dead or unresponsive worker
  (process exit, or 3 failed health checks) and reroutes its traffic up the
  escalation ladder; pinned routes fall back to the main model. Detection
  only — winc never kills or restarts anything.
- Router session stats, printed after the agent exits: requests per backend,
  context-overflow rewrites, max_tokens caps applied, dead-worker reroutes.
- Single-model sessions report how often the context-overflow rewrite saved
  the session.
- sha256 verification of engine downloads against GitHub's published release
  digests. A mismatch is a hard fail (the archive is discarded, never
  extracted); a missing digest (offline tag fallback) proceeds with a note.
- GGUF header validation after every model download — an auth/error page
  saved as a `.gguf` is caught and removed at download time instead of
  failing confusingly at engine load. Pre-existing files are never touched.
- Version stamping: `make release` stamps the binary with the git tag via
  `-ldflags -X`.

### Changed
- winc.toml is now written owner-only (0o600) — it can hold a HuggingFace
  token.
- A download whose connection drops exactly at a chunk boundary is now
  detected by length, kept as `.part`, and resumed on the next run instead
  of being installed truncated.
- CI: gofmt + vet + tests on Linux, Windows, and macOS now gate every
  release build.

### Fixed
- Engine child processes can no longer outlive winc after a hard kill
  (closed console window, Task Manager): Job Objects with
  KILL_ON_JOB_CLOSE on Windows, PDEATHSIG on Linux. Best-effort — normal
  shutdown behavior is unchanged.

## v1.4.x — 2026-06-09
- v1.4.5: halve worker fan-out on <=16GB-RAM systems for double per-agent context
- v1.4.4: cap worker generation (loop guard) so a runaway can't burn minutes of CPU
- v1.4.3: always front single mode with the router so the overflow rewrite applies in every reasoning mode
- v1.4.2: rewrite llama context-overflow into Claude Code's "prompt is too long"
- v1.4.1: family-correct sampling for all tiers (not just small/nano)
- v1.4.0: compact worker requests (per-tier tool allowlist + minify + cache-reuse)

## v1.3.x — 2026-06-09
- v1.3.6: RAM-fit team workers smallest-first instead of all-or-nothing
- v1.3.5: team auto-engages for any model above the nano tier (with RAM for the workers)
- v1.3.4: team auto-engages for any >=8GB model with RAM for the workers
- v1.3.3: raise local-model timeouts so slow / low-end boxes don't error mid-turn
- v1.3.2: winc update reconciles winc.toml (repair stale default_model, add new sections)
- v1.3.1: add an optional 2B middle rung to the dynamic ladder
- v1.3.0: dynamic infra-driven subagent tiering + pre-approved web search

## v1.2.x — 2026-06-08
- v1.2.2: team mode by default + force subagents (incl. Workflow fan-out) onto the small worker
- v1.2.1: reliable tool use for nano models (low-think + loop-safe sampling)
- v1.2.0: agent team mode (--team) — big model orchestrates small CPU workers

## v1.1.x — 2026-06-06 to 2026-06-08
- v1.1.20: fix 400 "Unable to generate parser" on Qwen3.5 templates
- v1.1.19: prune to a 2026-only catalog (Qwen3.5/3.6 + Gemma 4)
- v1.1.18: Apple Silicon memory haircut so Macs aren't over-recommended
- v1.1.17: winc update always rebuilds (clone) + confirms/skips engine refresh
- v1.1.16: stop proxy "context canceled" noise from bleeding into the agent's terminal
- v1.1.15: skip thinking on context-compaction requests
- v1.1.14: halve the auto-compaction buffer (85% -> 93%)
- v1.1.13: macOS fixes (Terminal glitches, MTP infinite-retry), accurate MTP sizes + cache freshness
- v1.1.12: larger context for tight-fit MoE/MTP + tell Claude Code the real window
- v1.1.11: winc update pulls ALL repo files + rebuilds (clone); check reports staleness
- v1.1.10: winc update refreshes the model catalog too
- v1.1.9: MTP (Multi-Token Prediction) support for Qwen3.6 variants
- v1.1.8: auto-paired speculative drafts for dense models + cache-type-aware context + accurate sizes
- v1.1.7: MoE expert offload + speculative decoding + Performance docs
- v1.1.6: recommend MoE models for mid/large tiers (speed-first)
- v1.1.5: detect dedicated VRAM for AMD and Intel GPUs
- v1.1.4: size model recommendations by dedicated VRAM, not shared/system RAM
- v1.1.3: wait for the model to load (/health) before launching the agent
- v1.1.2: fix Linux/macOS engine shared-library loading
- v1.1.1: robust engine backend selection for low-end / older-driver GPUs
- v1.1.0: cross-platform install + vendored offline build; context fix

## v1.0.0 — 2026-06-06
- Full conversion to a single portable Go binary (no PowerShell, no Python);
  README + MIT license.

## v0.x — 2026-06-05 to 2026-06-06
- Original script-based prototype: installer, model management, launcher,
  truecolor/tmux fixes, uninstall. Superseded by the Go rewrite in v1.0.0.
