# winc.cpp

Run **Claude Code**, **OpenCode**, or **OpenClaw** against a fully local LLM — no API costs, nothing leaves your machine. One small **Go binary**, cross-platform (Windows, Linux, macOS), no Python and no PowerShell.

*My own rebuild — written from scratch in Go, **not a fork or port** of anything. It's inspired by the methods of earlier local-model launchers; see [Origin & credits](#origin--credits).*

`winc` wires together:

| Component | Role |
|-----------|------|
| [llama.cpp](https://github.com/ggml-org/llama.cpp) (`llama-server`) | Runs the local GGUF model and **serves the Anthropic Messages API natively** (`/v1/messages`, `--jinja` tools) |
| [llama-swap](https://github.com/mostlygeek/llama-swap) | Optional: hot-swaps between multiple local models behind one endpoint |
| `winc` | Detects hardware, fetches the engine + models, launches the agent pointed at the local server |

Claude Code thinks it's talking to Anthropic. It's actually talking to your GPU — **with no translation proxy** (llama-server speaks Anthropic directly).

---

## Quick start

**From a clone — no prerequisites. The installer builds `winc` for you, installing Go automatically if it's missing:**

```
git clone <this-repo-url> winc.cpp
cd winc.cpp
```
- **Windows:** double-click `install.cmd`
- **macOS:** double-click `install.command`
- **Linux:** run `./install.sh`

**Or grab a prebuilt binary:** download `winc` for your OS from the repo's **Releases**, put it
in a folder, and run `winc setup` — no build, no Go.

Every released binary is **signed with build provenance** (keyless, through Sigstore and GitHub's
OIDC token — there is no key to trust or rotate). To check that a download really came from this
repo's release workflow and was not modified afterwards:

```
gh attestation verify winc-linux-amd64 --repo samdotson61/winc.cpp
```

Verification is optional and needs the [GitHub CLI](https://cli.github.com); `winc` itself does
not require it. Signing starts with v1.31.0 — earlier releases have no attestation to check.

Either way, `winc setup` detects your hardware, downloads the right prebuilt llama.cpp backend
(CUDA / Metal / Vulkan / ROCm / CPU — with **native ARM builds** on Windows-on-ARM and ARM
Linux, Adreno OpenCL included, never x64-under-emulation) + llama-swap, picks a model for your
memory tier, **installs Claude Code if you don't have it** (the official release, SHA256-verified
against Anthropic's manifest — see [Installing Claude Code](#installing-claude-code)), and adds
`winc` to your PATH. It's idempotent and fully portable — move the folder anywhere and it still
works (no baked paths).

Then start coding on a local model:

```
winc ls                            # list downloaded + available models
winc -d ornith-9b            # download one
winc -s claude ornith-9b     # launch Claude Code on it (sandboxed)
```

---

## Commands

| Command | What it does |
|---------|--------------|
| `winc setup` | First-run wizard: detect -> engine -> model -> Claude Code -> PATH |
| `winc install [claude] [stable\|latest\|<version>]` | Install Claude Code (alias `winc -i`): the official release binary, SHA256-verified, then its own `claude install`; `winc -s claude` offers this automatically when the agent is missing |
| `winc ls` | Downloaded models, then the catalogue (tiered, `[installed]` marked) |
| `winc -d <alias> [-y] [--eval] [--force]` | Download a catalogue model (vision projector downloads automatically for multimodal models; offers the MTP head for Gemma 4 and the DFlash head for Qwen3.5 4B/9B; `-y` auto-accepts; `--eval` fetches the model only — what `serve --eval` loads). A model **too big for this machine** (see [below](#too-big-for-this-machine)) is stopped first — a default-No question at the keyboard, a refusal from scripts (`-y` doesn't answer it); `--force` downloads anyway |
| `winc -d <repo> <file>` | Download any GGUF from HuggingFace |
| `winc -r <model> [-y]` | Delete a downloaded model |
| `winc -s` | Start the **last used** agent on the **last used** model (every successful agent start updates the defaults) |
| `winc -s claude <model> [-- <flags>]` | Start Claude Code on a local model (sandboxed instance); flags after `--` go to Claude Code as-is. Bypass Permissions is in the Shift+Tab cycle by default (`[claude] permission_mode`, see [Running alongside cloud Claude Code](#running-alongside-cloud-claude-code)) |
| `winc -s opencode <model>` | Start OpenCode |
| `winc -s openclaw <model>` | Start OpenClaw on the model: winc writes the `winc` provider + sets OpenClaw's default model to `winc/<model>` for the session (restored on exit); its gateway must be running (`openclaw gateway run`) |
| `winc -s cli <model>` | Raw llama.cpp chat (doesn't change the defaults) |
| `winc -s ... --multi` | Route through llama-swap (multiple models, hot-swapped) |
| `winc -s claude <model>` | **Team is the default on a big model**: it orchestrates while a small CPU worker runs all subagents (research fan-out + Explore) |
| `winc -s ... --noteam` | Disable team mode — run a single model |
| `winc -s ... --reasoning <mode>` | Override reasoning mode for this launch |
| `winc serve/-s ... --force` | Launch a model even though it's [too big for this machine](#too-big-for-this-machine) (normally refused before anything loads) |
| `winc serve [--multi]` | Run the server(s)/router only (point your own client at it) |
| `winc restart [model]` | Stop the running server (started in **any** terminal) and start it again here — same flags, or a new model |
| `winc stop` | Stop the running server; only ever touches stamp-verified processes winc itself started |
| `winc serve/-s ... --journal[=off]` | Override the journal (context virtualization) for this run |
| `winc journal [ls\|show\|rm\|path]` | Inspect the conversation journal — plaintext, local, nothing auto-deleted |
| `winc doctor` | Read-only health snapshot: hardware, engine, models (GGUF check), config, search provider, agents, ports, logs |
| `winc mcp-search --query <q>` | Run one web search from the terminal with the configured `[search]` backend (checks a key / URL without an agent); the bare `winc mcp-search` is the stdio MCP server the agents launch |
| `winc logs [name] [--bundle]` | Show log tails; `--bundle` zips a support archive for bug reports |
| `winc -c` / `winc check` | Update status: winc version, source freshness, engine, catalog |
| `winc -u` / `winc update [-y]` | Update **everything**: pull + rebuild (clone) or self-update (prebuilt), refresh engine + catalog, and reconcile `winc.toml` **with the newly installed binary** (repair a stale `default_model`, migrate the team tool lists, add new config sections such as `[search]`). A newer engine is a large download: interactive runs are asked, scripts skip it unless `-y` |
| `winc -n` / `winc uninstall [-y]` | Remove installed components (engine, models, agent sandboxes) + winc's own PATH entry. Claude Code itself and its PATH record stay — it is the official install, not a winc component |
| `winc version` | Print version |

`<model>` is a catalogue alias (see `winc ls`) or any part of a downloaded filename.

---

## One config file: `winc.toml`

Everything lives in `winc.toml` next to the binary — hand-editable, written on first run.

```toml
[general]
default_app   = "claude"
default_model = "ornith-9b"
port = 8080

[reasoning]
mode = "adaptive"          # adaptive | on | off | fixed
fixed_budget_tokens = 2048

[reasoning.adaptive]        # snappy for small requests, full thinking for big tasks
tiers = [
  { max_input_tokens = 64,    budget_tokens = 0    },
  { max_input_tokens = 512,   budget_tokens = 512  },
  { max_input_tokens = 4000,  budget_tokens = 2048 },
  { max_input_tokens = 16000, budget_tokens = 4096 },
]
ceiling_budget_tokens = 8192
complexity_boost = true     # +1 tier for code / tool-use / build-intent prompts

[journal]                   # context virtualization: long chats stay fast (see below)
enabled = true              # engages only on small windows (< 48k) with an "auto" budget
budget_tokens = "auto"      # live prompt target; auto = clamp(context/2, 2048, 8192)
recall_tokens = 400         # cap on recalled text injected per request (the steady-state latency knob)
recall_top_k = 4            # evicted turns recalled per request (0 = trim-only)

[performance]
backend = "auto"            # auto | cuda | metal | vulkan | rocm | cpu
gpu_layers = "auto"
flash_attn = true
cache_type = "q8_0"

[multi]                     # llama-swap model-slot mapping (winc -s ... --multi)
sonnet = "ornith-9b"
opus   = "ornith-9b"
haiku  = "ornith-9b"

[team]                      # agent hierarchy — DEFAULT for a big model (--noteam to disable)
mode      = "auto"          # auto (team for big models) | on | off
subagents = "dynamic"       # dynamic (start small, escalate by load) | haiku | sonnet | tiered
sonnet    = "qwen3.5-4b"    # the "sonnet" worker model (escalation target)
mid       = "qwen3.5-2b"    # dynamic-mode middle rung between 0.8B and 4B ("off" to disable)
haiku     = "qwen3.5-0.8b"  # the "haiku" worker model (default subagent / research)
parallel  = 4               # concurrent slots on the haiku/mid workers (halved on <=16GB RAM)
worker_tools = ["mcp__winc__web_search","WebFetch","Read","Grep","Glob"]          # tools the 0.8B/2B may use
sonnet_tools = ["mcp__winc__web_search","WebFetch","Read","Grep","Glob","Write"]  # 4B also gets Write; ["all"]=no strip

[claude]
permission_mode = "allow_bypass"  # allow_bypass (Bypass Permissions in Shift+Tab) | bypass (start in it) | default

[search]                    # web search for the local agent (winc serves it as the MCP tool mcp__winc__web_search)
provider      = "auto"      # auto | brave | searxng | duckduckgo | off  (auto: Brave if keyed, else SearXNG if set, else DuckDuckGo)
brave_api_key = ""          # https://brave.com/search/api/ — or the BRAVE_API_KEY env var
searxng_url   = ""          # e.g. "http://localhost:8888" (the instance must allow format=json)
max_results   = 5           # per query, 1..10
```

### Web search on a local model

Claude Code's built-in `WebSearch` is executed on Anthropic's servers, so on a local model it
returns **0 results, silently** (WebFetch works — Claude Code runs that one itself). winc fixes
this by shipping its own search tool: every `winc -s claude` launch registers the running winc
binary as a stdio MCP server named `winc` (`--mcp-config .claude-local/mcp.json`, regenerated
each launch), and the model gets **`mcp__winc__web_search`**, pre-approved, while the dead
built-in tool is **denied** in the sandbox. Backends are chosen by the `[search]` section above
— DuckDuckGo needs no key; a free [Brave Search API](https://brave.com/search/api/) key or a
self-hosted [SearXNG](https://docs.searxng.org/) gives steadier results. Failures are never
silent: a rate limit, CAPTCHA page, HTTP error or timeout comes back to the model as an error
that names the cause. Team workers keep the tool (it is in both tier allowlists), and
`winc update` migrates older `winc.toml` lists. Check a backend from the terminal with
`winc mcp-search --query "llama.cpp server"`; every query is logged to `winc-search.log`.
`provider = "off"` turns all of this off and leaves the permissions untouched. **OpenCode** gets the
same server through `OPENCODE_CONFIG` (`.opencode-local/opencode.json`, tool `winc_web_search`,
anthropic provider pointed at winc). **OpenClaw** gets it through `openclaw mcp set winc …` in its own
config (re-set only when the registered path differs) as **`winc__web_search`**, beside OpenClaw's own
built-in `web_search` — which runs client-side and works without keys, so on OpenClaw winc's tool is
the keyed-backend option, not a fix. Existing installs pick all of this up with
`winc -u`: the new binary, the migrated `worker_tools` / `sonnet_tools`, and the `[search]` section
arrive in one update (an install updating from v1.42.0 or older gets the `[search]` section on its
second `winc -u`, or at once with `winc reconcile`; search itself works right after the first); the
sandbox permissions migrate on the next launch.

### Adaptive reasoning

Reasoning models (Qwen3.5, Qwen3.6, ...) can over-think trivial prompts. In **adaptive**
mode (the default) `winc` runs a tiny in-process router that sets a per-request *thinking
ceiling* scaled to request size: "hi" answers instantly, while a real coding task gets a
full budget. Set `mode = "on"` (always think), `"off"` (never), or `"fixed"` for a constant
budget — those run with **zero proxy hop** (direct to llama-server). When the router is in
the path it also streams **keepalive pings during long prompt processing** (a big first
message can take 30–60 s of prefill on a large model before the first token; without pings
Claude Code mistakes the silence for a network failure and retries).

### Journal — long chats on a small live prompt (context virtualization)

Small local models degrade — and slow down — as a conversation grows: the KV cache eats RAM,
prefill eats time, and a 4B attending over 30k tokens of history answers worse than one
reading a focused 4k prompt. The journal is **on by default where it helps**: with an
`"auto"` budget it engages only when the loaded context is genuinely small (under ~48k
tokens) and stays dormant on big windows — virtualizing a 128k window down to 8k would
trade capability your hardware has for savings it doesn't need. (Set a numeric
`budget_tokens` to force it on any window; `--journal=off` or `enabled = false` kills it.)
When engaged, `winc` keeps the **live prompt at a fixed budget** no matter how long the
chat gets:

- **Evict:** old turns leave the forwarded prompt and land in a per-conversation store —
  verbatim, human-readable JSONL under `<install>/journal/` (files are truth; summaries
  never replace the record).
- **Recall:** each request, the most relevant evicted turns (BM25 + recency, capped at
  `recall_tokens`) are injected back as a clearly-labeled historical block. Ask about the
  locker code from 60 turns ago and the original turn comes back with the question.
- **Summarize:** on eviction batches a small rolling summary is refreshed as a gist
  safety-net for what recall might miss (`summary_tokens = 0` disables).

Clients keep sending full history to the same endpoint — **no client changes**; `winc`
virtualizes transparently, and conversations are re-identified across restarts by their
own content (no session IDs). Every touched response carries an `X-Winc-Journal` header
(`conv=… recalled=… evicted=… live=…`) and `winc-journal.log` gets one line per request,
so what was recalled is checkable — never vibes. `winc journal show <id>` is the notebook
view; `winc journal rm <id>` is the **only** deletion path.

**Privacy, plainly:** transcripts are stored as **plaintext on your machine**. That's the
product — offline, local, private — but know it's there and where it lives
(`winc journal path`).

### Agent team (default on a big model)

Normally every subagent Claude Code spawns — and every agent a multi-agent **Workflow**
fans out — is a clone of the model you launched, so a deep-research fan-out runs N copies of
your big model: slow and wasteful. **winc runs team mode by default on hardware above the
16 GB-discrete / 24 GB-unified class, for any main model above the nano tier when there's
enough system RAM for the workers**: the launched model stays the **main orchestrator**
while small workers run alongside it and handle the subagents. At or below that hardware
class (including CPU-only boxes) the head model alone is the right load — auto mode stays
single, and `--team` (or `[team] mode = "on"`) still forces a team when you want one. **The
head takes VRAM precedence absolutely** — it loads first and takes everything it wants; the
workers then claim only the **measured leftover VRAM** (largest worker first, with a CPU
fallback if the load doesn't fit after all) and otherwise run on the **CPU**, so they can
never shrink the head's context. The worker set is **fit to available
RAM** — smallest-first, dropping the largest first, down to just the 0.8B on a tight box —
and only falls back to a single model when not even the smallest worker fits. On a
small-RAM box (≤16GB) winc also **halves each worker's parallel slots while keeping its
context window**, so every agent gets double the context — fewer overflows, fewer
escalations, and less CPU contention on the hardware that feels them most. On
discrete-GPU and CPU-only machines the workers also run at **reduced scheduler
priority** (below-normal / nice +10), so under contention the main model's host threads
always win — measured 9.8% of main-model decode was going to worker contention, and an
idle main model still leaves worker throughput untouched (unified-memory Macs pin
workers to the efficiency cores instead — the measured fix there). `--noteam`
forces a single model; a nano main model stays single automatically.

By default (`subagents = "dynamic"`) every subagent — Task tool **and** Workflow fan-out — is
tagged onto the workers and **starts on the 0.8B, escalating by request load** through the
**2B** (light research), the **4B** (medium), and — only when the GPU has VRAM headroom to
spare — the main model itself. The swarm starts cheap and grows only as the work demands —
infra-driven and deterministic, not left to the small model's judgment. Set `mid = "off"` to
drop the 2B rung (0.8B→4B→main), or point it at a different model.

| `subagents` | Behavior |
|-------------|----------|
| `dynamic` *(default)* | start on 0.8B, escalate 0.8B→2B→4B→(main, VRAM permitting) by load; read/search/fetch-only agents cap at the 4B |
| `haiku` | force everything to the 0.8B (cheapest, no escalation) |
| `sonnet` | force everything to the 4B |
| `tiered` | per-agent pins (research→0.8B, collator/review→4B); generic/Workflow agents inherit main |

Escalation to the **main** model only happens when there's genuine VRAM headroom (else it
caps at the 4B), so the orchestrator stays responsive — and it is reserved for subagents
that can actually **act**. An **information-only request** (every tool it carries is
read/search/fetch — an explorer, a researcher, a fetcher — or it carries no tools at all)
**never reaches the main model**, no matter how large its context grows: it tops out at the
largest worker instead. A second full session on the big GPU model is strictly slower than
a worker for read-and-report work, and such a request has no tool that could use the head's
extra capability. The end-of-session stats count these as `info-pinned`. Research-tier calls run with a brief,
**capped** thinking budget (small models call tools far more reliably with a little thinking
than none, but unbounded thinking is slow and can trap the call in the reasoning block).
Nano/small models also get loop-safe, family-appropriate sampling automatically. **winc's local
web search (`mcp__winc__web_search`), web fetch and the read-only tools are pre-approved** in
winc's sandbox, so you're never prompted to grant them every launch; Claude Code's built-in
`WebSearch` is denied there because it returns nothing on a local model (see
[Web search on a local model](#web-search-on-a-local-model)). `winc` offers to download a missing worker and ships
ready-made `research`, `collator`, and `code-reviewer` agents — your project `.claude/agents`
always win.

**Prompt compaction.** Worker requests are trimmed to a **per-tier tool allowlist** (the
tools array, not the system prose, is what bloats a request): the 0.8B/2B get a research-only
set, the 4B also gets `Write`, and the HEAD model keeps every tool. This is the bulk of the
savings — fewer tools means a smaller prefill (faster first token, fewer stream-idle
timeouts) and better tool-selection on tiny models. Stripping is deterministic per tier, so
llama.cpp's prompt-prefix cache still reuses the worker's head across the fan-out; `winc` also
losslessly drops optional `input_examples`. Set
`worker_tools` / `sonnet_tools` in `[team]` (`["all"]` disables stripping for a tier).

---

## Model tiers

`winc ls` groups the catalogue by memory budget (discrete VRAM or Apple unified memory):

| Tier | Target | Examples (2026 roster) |
|------|--------|----------|
| `nano` | < 6 GB (phones, weak laptops, iGPUs) | **qwen3.5-4b**, spark-x2.5-4b (fastest), gemma4-e2b, qwen3.5-2b, spark-x2.5-1.7b, qwen3.5-0.8b, granite4.2-3b |
| `small` | 6-8 GB / 8-16 GB unified | **ornith-9b**, ornith-1.5-9b, qwen3.5-9b, lfm2.5-8b-a1b (fastest), granite4.2-8b, gemma4-12b, gemma4-e4b |
| `mid` | 16 GB / ~24 GB unified | **qwen3.6-35b (MoE)**, gemma4-26b-a4b, qwen3.8-27b, swift-1.5-27b, lfm2.5-24b-a2b (fastest, MoE), muse-glimmer-30b, gemma4-31b, ornith-1.5-35b-a3b-iq3 |
| `large` | 24 GB+ / 32-64 GB unified | **qwen3.6-35b-q4 (MoE)**, qwen4-35b-q4 (MoE), gemma4-26b-a4b-q4, qwen3.8-27b-q4 / -q5, swift-1.5-27b-q4 / -q5, muse-glimmer-30b-q4, ornith-1.5-35b-a3b |
| `xl` | 96 GB+ unified | qwen3-coder-next-80b, mistral-small4-119b |

The catalogue advertises **only models released in 2026** — the Qwen3.5 / 3.6 / 3.8 / 4 and
Gemma 4 lines, Meta's Muse Glimmer, IBM's Granite 4.2 and UkisAI's Swift 1.5 (a Qwen3.8-27B
post-train), with full tool-calling down to 0.8B. It's refreshed over time via `winc update` (see below), so older rosters are pruned
as better models land. Entries the maintainer has not yet run through winc's coding set
say so in their `winc ls` note (the Aug 2026 additions — Qwen3.8-27B, Muse Glimmer,
Granite 4.2, plus Sep 2026's Ornith-1.5 and Spark-X2.5 and Oct 2026's Swift 1.5 — are
published-benchmark picks until measured; the tier defaults are unchanged). Muse Glimmer needs an engine from
b10353 or later and Spark-X2.5 from b10828 or later (`winc update`).

**Qwen 4 (Dec 2026):** `qwen4-35b-q4` is Alibaba's first open Qwen 4 — a ~56B-total /
~3B-active MoE with a 1M-token window, image + video input and the MTP head baked into the
file. It needs engine **b12969 or later** (the upstream Qwen 4 support): an older engine
would load the file and answer with the wrong graph, so winc refuses to launch it there and
says to run `winc update` (`winc -d` warns at download time). On a machine that can't hold
it at all, `winc -d` asks before fetching 35 GB ([below](#too-big-for-this-machine)). At 35 GB it wants VRAM + RAM
of ~48 GB+: on a 16 GB card winc keeps most experts in RAM. **On a Mac it needs 64 GB**:
unified memory holds the whole file and macOS gives the GPU only about three-quarters of
it, so a 48 GB Mac is borderline and smaller Macs can't run it. Measured on a 5070 Ti 16 GB +
32 GB RAM (b12977): full 262k window, 14/41 expert layers packed on the GPU, **~69 tok/s
fresh decode, ~65 at 36k depth, ~700 tok/s prompt processing**, tool calls, strict JSON,
code and images all correct — but llama-server holds ~22 GB of system RAM, so winc runs it
without team workers on a 32 GB machine (the team RAM gate). Unsloth ships it in two parts;
winc downloads both and joins them (see [Diagnostics & integrity](#diagnostics--integrity)).

> **Apple Silicon note:** unified memory is shared with the OS and the GPU can only use
> ~75% of it, so winc budgets ~72% of your RAM when picking a tier — e.g. a 24 GB Mac
> maps to `mid` (a ~14 GB model that fits), not `large` (a 22 GB model that won't).

### Too big for this machine

The tiers decide what winc *recommends*; you can still download anything in the catalogue.
What winc won't do silently is fetch or launch a model the machine **can't hold at all**:

| Machine | What can hold the model |
|---|---|
| GPU with its own memory | GPU memory **+** system RAM (winc keeps MoE experts or whole layers in RAM when the card is full) |
| Apple Silicon | **3/4** of unified memory — macOS caps the GPU's share (about 2/3 up to 32 GB, 3/4 above) |
| No GPU | system RAM |

Past that line, `winc -d` asks before downloading (default No; scripts are refused unless
`--force`), and `winc -s` / `serve` / `restart` refuse to launch with a one-line reason.
The launch refusal also protects the engine: a load that fails at every context size makes
winc conclude the *backend* is broken and swap it (on a Mac, Metal → the slow CPU build).
Nothing is subtracted for the OS, so the check only stops models that clearly can't run,
never ones that would merely be slow. Examples: Qwen 4 (35 GB) is refused on a 24 GB Mac
(~18 GB for the GPU) and runs on a 16 GB card + 32 GB RAM (~47.5 GB). Unknown sizes (custom
models list `?`) and undetected memory are never judged. `--force` overrides both checks,
e.g. after raising macOS's GPU memory limit yourself. `--multi` (llama-swap) loads models
on demand and isn't checked.

Add your own with a `[[custom_models]]` block in `winc.toml`. Tiers that can fit a
strong MoE coder default to it — a 35B with ~3B active is ~3-5x faster than a dense
27B at near-equal quality.

`winc update` refreshes the catalogue itself (not just the engine), so **prebuilt-binary
users get newly added models without re-downloading the binary** — the latest catalogue is
fetched and cached to `catalog.json` next to `winc`, which transparently overrides the
built-in one (delete it to revert). The embedded catalogue is the offline fallback.

On a **git clone**, `winc update` goes further: it `git pull`s the whole repo and
**rebuilds the binary**, so *all* source changes land (code, embedded catalogue, fixes) —
not just the engine and catalogue. `winc check` shows whether your source is behind origin.
If the source in the winc folder is newer than the binary you're running (a pull or a commit
made there without a rebuild), `winc -s`, `serve`, `restart`, `-v`, `doctor` and `check` say so
and tell you to run `winc -u`.
**Prebuilt installs self-update too**: `winc update` downloads the latest release binary
for your OS/arch (sha256-verified against the release's published digests) and swaps it
in — the next invocation runs the new build. It also re-applies the PATH entry (bash/zsh/
profile, fish conf.d, `~/.local/bin`) whenever `winc` isn't reachable from the live PATH.

`winc update` also **reconciles `winc.toml`** so an update never strands you on a stale
config that silently disables newer defaults: if your `default_model` points at a model
that's no longer in the catalogue (or was never downloaded), it's repointed to the model
recommended for your hardware, and any config sections added since your file was written
(e.g. `[team]`) are appended. It only repairs that one reference and *appends* missing
sections — your existing edits and comments are left untouched. `winc check` flags a stale
`default_model` so you know a repair is pending.

### Low-end picks (`nano` + `small`), 2026 roster

★ = tier default. Figures are Q4_K_M, fully GPU-offloaded, short context, and
**approximate** — benchmarks vary by harness (use them for relative ranking) and tok/s
swings with GPU / quant / context. All of these are **2026 releases with native
tool-calling**, so even the tiny ones can drive an agent (call tools, web search). Run
`winc detect` to see what your machine resolves to.

**`nano` — <6 GB (2-4 GB GPUs, iGPUs, phones)**

| Model | Params | Size | Released | LiveCodeBench~ | tok/s (4-6 GB GPU / CPU) | Best for |
|---|---|---|---|---|---|---|
| ★ qwen3.5-4b | 4B | 2.6 GB | Feb 2026 | ~56 | ~45-65 / ~10-18 | best tiny **coder + tools** |
| spark-x2.5-4b | 4B | 2.6 GB | Sep 2026 | SWE-Pro 44.4 | ~60-90 / ~14-24 | **fastest 4B** (+36% measured), 1M ctx; engine b10828+ |
| gemma4-e2b | 2.3B eff | 2.9 GB | Mar 2026 | ~44 | ~50-70 / ~12-20 | general, multimodal |
| qwen3.5-2b | 2B | 1.2 GB | Feb 2026 | — | ~80-110 / ~22-36 | fastest small coder |
| spark-x2.5-1.7b | 1.7B | 1.1 GB | Sep 2026 | — | ~90-130 / ~26-42 | 1M ctx on a phone-class model (unmeasured) |
| qwen3.5-0.8b | 0.8B | 0.5 GB | Mar 2026 | — | ~120-160 / ~40-60 | phones / edge |
| granite4.2-3b | 3B | 2.2 GB | Aug 2026 | — | ~55-75 / ~14-22 | IBM edge tool-caller, thinking switch (unmeasured here) |

**`small` — 6-8 GB (RTX 3050 / RX 6600-class) or 8-16 GB unified**

| Model | Params | Size | Released | LiveCodeBench~ | tok/s (6-8 GB GPU / CPU) | Best for |
|---|---|---|---|---|---|---|
| ★ ornith-9b | 9B | 5.7 GB | Jun 2026 | SWE-bench 69.4 | ~22-32 / ~6-10 | best small **coder** here (MIT) |
| ornith-1.5-9b | 9B | 5.8 GB | Aug 2026 | SWE-bench 70.6 | ~22-32 / ~6-10 | 1.0's successor, MTP baked in (no vision with MTP on engines before b11960); measured 1/2 vs 1.0's 2/2 on the mini gate |
| qwen3.5-9b | 9B | 5.7 GB | Mar 2026 | ~66 | ~22-32 / ~6-10 | best small **all-rounder** |
| lfm2.5-8b-a1b | 8.5B (**1.5B active**) | 5.3 GB | May 2026 | — | ~75-105 / ~25-40 | **fastest in tier** (MoE) — see anchor below |
| granite4.2-8b | 8B | 5.2 GB | Aug 2026 | — | ~24-34 / ~7-11 | IBM agentic-RL tool-caller (unmeasured here) |
| gemma4-12b | 12B | 7.1 GB (Q4) | Jun 2026 | ~72 | ~20-30 / ~5-9 | newest; multimodal generalist (8+ GB) |
| gemma4-e4b | 4.5B eff | 5.0 GB | Apr 2026 | ~52 | ~30-45 / ~9-15 | fast, multimodal |

Anchors: an RTX 3050 8 GB runs a 9B Q4 at ~25 tok/s; a 4B is ~2x that, a sub-1B ~5x+;
GPU is ~5-10x faster than CPU. **For coding, prefer the Qwen3.5 line or `ornith-9b`.**

MEASURED (same M4 Pro, 5 coding tasks whose hidden tests were validated against
reference solutions first, each model served through winc with its engine identity
asserted): `lfm2.5-8b-a1b` **5/5**, `ornith-9b` **5/5**, `qwen3.5-9b` **5/5**,
OmniCoder-9B **3/5** (pruned from the catalogue in v1.40.0 on that result). Correctness
ties three ways, so the tiebreakers are speed and
verbosity — solving the same task took LFM2.5 **1,033** output tokens, Ornith 2,232,
and the 9B 6,323. Five tasks is a small sample: read it as "no reason to prefer
OmniCoder", not as a ranking of the top three.

MEASURED (M4 Pro, Metal, `llama-bench` pp512/tg128): `lfm2.5-8b-a1b` **1373 / 129.1
tok/s** vs `qwen3.5-9b` **332 / 34.1** — **3.8x the decode at slightly less memory**,
because only ~1.5B of its 8.5B parameters are active per token. Through winc's own
serve path at a full context it holds **116 tok/s**. The tier's tok/s column above is
scaled to 6-8 GB GPUs, which is a different (tighter) class than this anchor.

---

## Performance

`winc` tunes the engine for you. Everything below is **automatic** — it runs from
`winc detect` (hardware) and the model file, with no config needed. The knobs at the
end of this section only exist if you want to override a decision.

### What `winc` does automatically

| Optimization | What it does | Why it's faster |
|---|---|---|
| **Driver-aware backend** | Picks the right prebuilt llama.cpp build — CUDA 13.x vs 12.x by your **driver** version (Windows **and Linux** prebuilts, cudart bundled; names checked against the upstream release list — a renamed asset used to 404 silently into the next backend), else Metal / Vulkan / ROCm / CPU; **ARM machines get native arm64 builds** (Snapdragon: Adreno OpenCL first), never x64 emulation — and **falls back at runtime** (cuda → vulkan → cpu) if a backend won't actually run | A CUDA build that matches your driver runs on the GPU instead of silently dropping to CPU; native ARM prompt speed is a multiple of emulated x64 |
| **P-core thread pinning (CPU inference)** | On a CPU-only install with a known P/E core split (Apple via `sysctl`, ARM/hybrid Linux via cpufreq classes), `--threads` pins to the **performance cores**; unknown split → engine default, never a guess | llama-server's default spans efficiency cores, and on big.LITTLE parts the E cores gate **every** token — each layer waits for the slowest worker |
| **ARM-CPU model rungs** | `-q40` catalogue rungs (`qwen3.5-2b-q40` / `-4b-q40` / `gemma4-e2b-q40`) ship **Q4_0**, which llama.cpp runtime-repacks to dotprod/i8mm layouts on ARM CPUs; they sit beside their K-quant siblings and are never the default | Typically **1.5–2.5× faster prompt processing** on CPU-only ARM (WoA tablets, SBCs) than the K-quant, at a small quality cost the note discloses |
| **GPU layer auto-fit, head-first** | A model that **fully fits** VRAM (after buffers + the MTP draft context) is **forced** fully onto the GPU (`-ngl 99`) — the engine's own fit is conservative and could spill a layer to the CPU on a tight fit. A **dense model whose weights fit but whose window doesn't** (a 27B Q3 on 16 GB) parks the fewest trailing layers' **FFN weights in RAM** and pins everything else — attention and the whole KV cache stay resident, gate-verified, and the rate holds as the context fills (measured at 98k: engine placement 15 → 8.6 tok/s by 20k depth; FFN spill 30 → 25). Only when even that can't hold the window does the engine's own placement take over, and the launch line says which placement you got | Every layer on the GPU is ~5-10x faster — and one CPU-spilled MoE layer drags **every** token through a CPU expert pass, stealing CPU from the team's workers |
| **Multi-GPU** | Detects **every** GPU (not just the first); the memory budget is the **combined** VRAM, and the engine spreads layers across all cards by each one's free VRAM at load | A 16 GB + 12 GB pair is sized as 28 GB — a 22 GB MoE that needed expert-offload on one card runs **fully on GPU** across two, at a much larger context |
| **MoE expert offload + packing** | For a Mixture-of-Experts model that won't fit VRAM — **or fits so tightly it leaves no room for context** — keeps attention + MTP heads on the GPU, budgets the **window first**, then **packs as many layers' experts as the leftover VRAM fits** (exact per-layer sizes from the GGUF tensor table; a per-layer input-embedding table, which the engine keeps in RAM, isn't counted against the card) and parks only the rest in RAM (`--n-cpu-moe`; `--cpu-moe` when nothing fits) | Measured on the 35B-A3B / 16 GB: all-offload stranded 12 GB of VRAM at 47–49 tok/s; packing fills the card — **+70% decode at the same window** (81–83 tok/s), and even at the full 262k window it holds ~63 tok/s |
| **Tell Claude Code the real context** | Passes the loaded window to Claude Code (`CLAUDE_CODE_AUTO_COMPACT_WINDOW`) and sets the compaction trigger to leave **max(8k, window/8) tokens of headroom** — room for the in-flight turn *plus* the compaction summary itself. If a session still overflows, the router **trims the oldest transcript messages out of the compaction request** so the summary completes instead of truncating mid-write | Long sessions auto-compact and keep going; no more overflow → broken-summary → overflow death loop |
| **Flash attention + speed-aware KV cache** | Enables `--flash-attn` and auto-picks the KV type: **f16 when it still reaches the context ceiling** (measured ~9% faster decode / ~11% faster prompt processing than q8, free when the window is capped either way), else **q8_0** to keep the window, else a symmetric **q4_0** when a card is starved — and always q4_0 when a MoE model's experts are offloaded, where every KV byte saved is an expert layer back on the GPU (measured on the 35B at 262k: 15/41 layers packed instead of 11/41, +8% decode, +15–23% prompt processing, +0.3% perplexity). q4_0 is near-lossless on today's engines (+0.14–0.29% perplexity vs f16 across the 4B/9B/35B, the gap shrinking with context, full speed at depth). Never auto-picked: mixed k/v pairs and `iq4_nl` (no flash-attention kernel on CUDA prebuilts → CPU attention, 20–30× slower prompt processing) or `q5_0`/`q5_1`/`q4_1` (slow kernel, −40% decode at 64k depth); an explicit setting of one of those gets a warning at launch | The speed of f16 on roomy setups without ever trading away context on tight ones |
| **VRAM-aware context + silent retry** | Sizes the context window to the VRAM left after the model — scaled to the KV `cache_type` (`q4_0` fits ~2× the tokens of `q8_0`) — then **steps down a ladder** (256k → 196k → 131k → … → 16k) if the first choice doesn't load. When the window settles short, winc **probes the next rungs with a symmetric q4_0 KV cache** (~2× the q8 window at a measured ~+0.3% perplexity — the engine's Hadamard KV rotation made 4-bit keys near-lossless) — applied to the main *and* draft caches, keeping the widest window that loads, memoized per model so the probe cost is paid once | You get the largest context that actually loads — measured on a 16+12 GB pair: the 35B MoE goes **131k → 262k fully on GPU at full speed** |
| **Prefix KV caching** | Built into llama-server: the static system-prompt + tools KV is **reused across turns** | Claude Code's ~25k-token system prompt is processed once, not on every message |
| **Adaptive reasoning** | A per-request *thinking ceiling* scaled to request size (see [Adaptive reasoning](#adaptive-reasoning)) | "hi" answers instantly instead of burning a 4k-token think budget |
| **MoE-first model picks** | The `mid`/`large` tier defaults are MoE coders (e.g. qwen3.6-35b-A3B) | ~3-5x the tok/s of a same-size dense model at near-equal quality |
| **External drafts: explicit-only** | The dense 0.8B auto-pair is retired — measured a decode **loss** on every backend tested (CUDA 5070 Ti: −43% code / −57% chat at 67% acceptance; Metal: 0% best case; CPU: halved): the draft's own serial generation costs more than batch verification saves. Set `draft_model` in `winc.toml` to force one anyway | No silent slowdown from a "speedup" — measured-no, documented in the CHANGELOG |
| **MTP (Qwen variants + Gemma heads)** | Qwen `*-mtp` variants carry built-in multi-token-prediction heads; Gemma 4 models pair with their separately-downloaded MTP head file. `winc` auto-adds the right flags when either is present (engine support probed — never breaks an old engine). **MTP and vision coexist from engine b11960** (measured: image requests answer, 72% draft acceptance, +54% decode on the 27B); on older engines a loaded projector still turns MTP off (`vision = "off"` keeps MTP there, drops image input) and every MTP surface (`winc ls`, download, launch) says so | ~1.4–2.2× on the dense Qwen 9B/27B, ~1.15–1.25× on the 35B MoE, ~1.1× on Gemma 26B-A4B |
| **ngram speculation (model-free, default on)** | Every launch adds `ngram-simple` to the speculative types (Metal too, since v1.50.1): drafts come from n-grams already seen in the prompt + generation, verified by the model itself — no draft model, no VRAM, output-exact | Agentic coding constantly re-emits files, diffs and JSON: **4.4–7.2× decode** on re-emission/edit turns (4B 181→1103 tok/s), with **zero measured cost** on fresh generation; on an M4 Pro (Metal) **2.8×** on re-emission, flat on fresh; `ngram = "off"` opts out |
| **Vision (image input), automatic** | The catalogue's Qwen3.5/3.6 + Gemma 4 models are natively multimodal; winc downloads each model's official `mmproj` projector automatically (with the model, or healed at launch) and pairs it via `--mmproj` — one projector serves every quant and MTP variant of its family | Paste images into Claude Code on a local model and it just works; without the projector every image 500s. DFlash yields on vision servers (its draft still 500s on image batches, re-measured b11960); MTP yields only on engines before b11960; ngram always stays. `vision = "off"` opts out |
| **DFlash draft heads (Qwen3.5 4B/9B)** | A small per-model drafter head (the z-lab line) offered at download and paired automatically at launch, composed with ngram into one spec-type; MTP models keep their own heads | The one case ngram can't speed up: **fresh generation** — measured **+57% on the 4B** (178→280 tok/s) and **2× on the 9B** (120→240); `dflash = "off"` opts out |
| **Batch / ubatch tuning** | Sets `-b 2048 -ub 512` when offloading to GPU | Faster prompt processing (the "reading your repo" phase) |

### MoE expert offload, in one line

A **Mixture-of-Experts** model has many "expert" sub-networks but only activates a few
per token. `winc` exploits that: attention layers (which every token uses) stay on the
GPU, while the big, rarely-touched expert weights live in RAM. The result — a model
whose weights are **larger than your VRAM** still runs at close to full-GPU speed,
because each token only moves a small activation vector across the bus, not gigabytes of
experts. This is why the `mid` tier recommends a 35B MoE even on a 16 GB card.

`winc` turns it on automatically when a MoE model **won't fit** *or* fits so tightly that
there's no VRAM left for a usable context (e.g. a 14 GB MTP build on a 16 GB card, which
would otherwise be stuck at the 32k floor). The window gets first claim on the freed
VRAM — and since v1.36.0 the offload is no longer all-or-nothing: whatever VRAM the
window doesn't need is **packed with as many layers' experts as fit** (exact sizes from
the GGUF tensor table), so only the overflow lives in RAM. Measured on the 35B: +70%
decode over full offload at the same window. Comfortably-fitting models stay 100% on
the GPU (fastest).
**Want more context on a tight-fit MoE?** Set `cpu_moe = "on"` — it offloads the experts
(a little slower, MTP softens it) and `winc` then sizes the context to the freed VRAM.

### Tuning knobs — `[performance]` in `winc.toml`

All default to `auto`/off; set them only to override `winc`'s choice.

```toml
[performance]
backend    = "auto"   # auto | cuda | metal | vulkan | rocm | cpu  (force a backend)
gpu_layers = "auto"   # "auto" (fit to VRAM) or an integer -ngl
context    = "optimal"   # "optimal" (~128K/agent, 40-80 tok/s baseline) | "auto" (largest that fits, up to 256K) | a fixed token count
batch      = "auto"   # "auto" (2048) or an integer
flash_attn = true     # flash attention when on GPU
cache_type = "auto"   # KV cache: "auto" (f16 when it still hits the ceiling — faster; else q8_0; q4_0 when the window is starved or MoE experts are offloaded) | f16 | q8_0 | q4_0 (smallest → ~2× the q8_0 context). Needs flash_attn. q5_0/q5_1/q4_1/iq4_nl and mixed pairs are measured speed traps on CUDA prebuilts (winc warns)
threads    = "auto"   # CPU threads (auto = all cores; CPU-only installs pin the performance cores on a P/E split)
max_output_tokens = "auto"   # cap on response length ("auto" = ~half the context)

# MoE expert offload (see above)
cpu_moe = "auto"      # "auto" (offload only what doesn't fit — window first, leftover packed on GPU) | "on" (all experts to RAM) | "off" | <layer count>

# External-draft speculative decoding: OFF unless you force it. The old dense auto-pair
# measured as a decode loss on every backend tested (see the v1.28.0 CHANGELOG entry).
# Set a draft GGUF filename (must live in models/) only to force it anyway.
draft_model = ""      # "" = off; or a draft GGUF filename to force external drafting

# Multi-Token Prediction: auto-on for *-mtp model variants (built-in draft heads).
mtp = "auto"          # "auto" (on for MTP models, engine permitting) | "off"
ngram = "auto"        # "auto" (model-free ngram speculation, every backend) | "off"
dflash = "auto"       # "auto" (DFlash head speculation when the head is downloaded, non-Metal) | "off"
vision = "auto"       # "auto" (download + load the mmproj projector; image input works) | "off"
mtp_draft_max = 2     # tokens drafted per step (--spec-draft-n-max)

# Escape hatch: any extra llama-server flags, appended verbatim.
extra_server_args = []   # e.g. ["--mlock"] (lock model in RAM) or ["--n-cpu-moe", "16"]
```

**External drafts are explicit-only (auto-pair retired in v1.28.0).** The 0.8B
draft pairing measured as a decode **loss** everywhere it was tested: on a CUDA
5070 Ti the 9B dropped −43% on code / −57% on chat at temp 0 — *despite* a healthy
67% acceptance rate — because the draft's own serial generation costs more than
batch verification saves; Metal measured 0% best case, and CPU tiers halved.
`draft_model` in `winc.toml` still forces a specific draft verbatim if you want to
measure your own hardware.

**MTP (`*-mtp` variants).** Multi-Token Prediction is prediction heads baked into the
model itself — no second model to download or keep in VRAM. For Qwen3.6 it's also the
*only* option: Qwen3.6 changed tokenizers, so a separate draft model is the wrong tool
(classic drafts actually regress it). Grab an MTP build and `winc` adds
`--spec-type draft-mtp` automatically when it loads, **after probing that your engine
supports the flag** (older engines just run without it):

- `winc -d qwen3.6-35b-mtp` / `winc -d qwen3.6-35b-q4-mtp` — the 35B MoE
  (~1.15–1.25× — the only speculative speedup that helps a MoE)
- `winc -d qwen3.5-9b-mtp` — the small-tier 9B, faster than its external 0.8B draft

> **MTP with vision depends on the engine.** On llama.cpp builds before b11960 the MTP
> draft could not process image-embedding batches (measured, b10298: llama-server 500s
> on every image request), so a vision-active server dropped MTP and DFlash and kept
> only ngram — and since the projector downloads automatically, an MTP model ran
> without its speedup by default. Upstream fixed the MTP path in October 2026: **from
> b11960 winc keeps MTP on beside the projector** (measured on the 27B: images answer,
> 72% draft acceptance, 80 vs 52 tok/s). `winc update` moves the engine there. On an
> older engine the old rule and its warnings still apply: `winc ls` marks MTP-capable
> models `[MTP: no vision]`, the launch log says when MTP yielded, and `vision = "off"`
> in `[performance]` keeps MTP at the cost of image input. DFlash still yields on every
> engine (its draft still 500s on images on b11960).

**Qwen3.8 bakes its MTP head into every standard quant** — there is no separate `-mtp`
variant. winc reads `nextn_predict_layers` from the GGUF metadata (not the filename) and
turns `draft-mtp` on for `qwen3.8-27b` / `-q4` / `-q5`, the `swift-1.5-27b` rungs (UkisAI's post-train
of the same files) and the `ornith-1.5-*` line wherever MTP is active (CUDA,
Vulkan, CPU; off on Metal like every other speculation), so a downloaded Qwen3.8 file is
already the fast variant.

**Gemma 4 ships its MTP heads as a separate small file** (0.1–0.5 GB) instead of
baking them in. `winc -d <gemma model>` offers the head alongside the model; once
it sits in `models/`, winc pairs it at launch automatically (`--spec-draft-model`
+ `--spec-type draft-mtp`). Measured ~+11% decode on the 26B-A4B with the default
`mtp_draft_max = 2` — higher values lowered acceptance and throughput on consumer
GPUs, so the default stands. Needs an engine from 2026-06-07 or later (probed;
older engines just run without it).

`mtp = "off"` disables it.

**Speed and context, both automatic:** `cache_type = "auto"` picks the fastest KV type
that doesn't cost window. When f16 still reaches the context ceiling — roomy VRAM, the
common case for the small models these tiers target — it uses **f16** (measured ~9%
faster decode / ~11% faster prompt processing than q8, and free because the window is
capped either way). When f16 would shrink the window it uses **q8_0**, and it drops to **symmetric q4_0**
(~2× the window at a measured +0.14–0.29% perplexity vs f16 on the 4B / 9B / 35B, the gap
shrinking with context and decode equal to f16 at 64k depth — the engine's Hadamard KV
rotation made 4-bit keys near-lossless; switching the rotation off doubles the loss)
whenever even the q8_0 window would come up short — the launch probe verifies the wider
window actually loads — and **always when a MoE model's experts are offloaded**: on a packed
MoE every KV byte the window doesn't need is an expert layer back on the GPU (measured on
the 35B at 262k: 15/41 layers packed vs 11/41, +8% decode, +15–23% prompt processing,
+0.3% perplexity). Auto never picks a MIXED k/v pair or `iq4_nl`: upstream CUDA prebuilts
ship no flash-attention kernel for them and silently fall back to CPU attention (20–30×
slower prompt processing); nor `q5_0` / `q5_1` / `q4_1`, which run on a slow kernel (−40%
decode at 64k depth for ≤0.1% better perplexity than q4_0). Workers always pin q8_0 — small
models suffer most from KV quantization. Set `cache_type` to `f16` / `q8_0` / `q4_0` to
force a layout; any other explicit value still passes through, with a warning at launch
that says what it was measured to cost.

**Three speculation mechanisms, composed automatically.** Every
launch stacks what the model supports into one spec-type: **MTP heads** (Qwen `*-mtp`
variants, Gemma 4 external heads), **DFlash heads** (Qwen3.5 4B/9B — measured +57% to
+100% on fresh generation), and **model-free ngram speculation** (default on for every
model — measured 4.4–7.2× on the file re-emission and edit turns agentic coding is made
of, at zero cost on fresh output). Drafts are always verified by the main model, so
output is unaffected by construction. One interaction to know: a loaded vision
projector suppresses DFlash on every engine and MTP on engines before b11960 (image
batches broke the drafts; upstream fixed MTP in Oct 2026) — ngram always stays. On Metal only
ngram engages: the draft-*model* mechanisms are a measured loss there (MTP -8% to -38% by
draft depth; an external draft ~0% for a wasted model load), because the backend doesn't
get the batch-verification parallelism a draft model needs — but ngram's drafts are long
runs copied from the context (mean accepted length ~28 tokens), so it pays off even there:
measured on an M4 Pro, **2.8×** on file re-emission (36 → 102 tok/s) and flat on fresh output.

Run `winc detect` to see exactly what `winc` resolved for your machine (backend, VRAM,
context, MoE offload, recommended tier).

---

## Diagnostics & integrity

**When something's off, start with `winc doctor`** — a read-only snapshot of everything
that matters: hardware, engine binaries (checked on disk, never executed), model files
(with a GGUF header check), config, agents on PATH, port status, and which logs exist.
It never starts, stops, or identifies any process. **`winc logs`** prints the tail of any
winc log, and **`winc logs --bundle`** zips a support archive — the doctor report, a
**token-redacted** `winc.toml`, and all logs — ready to attach to a bug report.

**Team sessions watch their workers.** If a worker process dies or stops answering health
checks, the router **reroutes its traffic up the escalation ladder** (pinned routes fall
back to the main model) and notes it in `winc-router.log` — detection only; winc never
kills or restarts anything. After the agent exits, winc prints **session stats**: requests
per backend, context-overflow rewrites, output caps applied, and dead-worker reroutes.

**Downloads are verified.** Engine archives are **sha256-checked** against GitHub's
published release digests before extraction (a mismatch is discarded, never installed;
offline installs proceed with a note). Model downloads get a **GGUF header check**, so an
auth/error page saved as a `.gguf` is caught immediately instead of failing at engine
load — then the file is **sha256-checked** against the digest HuggingFace publishes for
it (skipped with a note if no digest is reachable). A connection that drops mid-download
is detected by length and **resumed** on the next run; the resume is **ETag-validated**
(`If-Range`), so if the repo re-uploaded the file in between, winc restarts cleanly
instead of splicing two versions into one corrupt model. A transfer that goes **silent
for 30s is aborted** with a resumable error rather than hanging forever.
**Split models are joined.** Big quants ship on HuggingFace in parts
(`…-00001-of-00002.gguf`); winc downloads every part (each one resumable and
sha256-checked like any model) into a hidden `models/.split` folder, joins them into one
file with the engine's own `llama-gguf-split --merge`, checks the result, and removes the
parts — so `winc ls`, launch and `winc -r` see one ordinary model. A failed join keeps the
verified parts, so the retry only re-joins. A join needs room for the parts **and** the
joined file at once (~2× the model size, briefly). `[[custom_models]]` entries may point
`file` at a part-1 name too.
`winc.toml` is written **owner-only** (it can hold your HuggingFace token),
and engine processes are tied to winc's lifetime (Job Objects on Windows, PDEATHSIG on
Linux) so a hard kill can't leave a stray server holding your GPU.

---

## Installing Claude Code

You don't need Claude Code before winc. `winc setup` checks for it (PATH plus every supported
installer's location: `~/.local/bin`, npm, WinGet, Homebrew, apt/dnf) and offers to install it;
`winc -s claude <model>` makes the same offer **before** loading a model, and `winc install claude`
does it on demand. The install is the official one with no shell script in between: winc reads
the current version from Anthropic's release bucket, downloads that release's binary for your
platform with its own resumable downloader, **verifies size and SHA256 against the release
`manifest.json`** (a mismatch is discarded, never run), then runs the binary's own
`claude install` — which places it under `~/.local/share/claude`, links `~/.local/bin/claude`
and registers the native install so Claude Code's background auto-updater keeps it current.
Where that installer leaves the PATH entry to you, winc records `~/.local/bin` itself with the
same method it uses for its own folder (user PATH on Windows; bash/zsh/profile and fish on
macOS/Linux). `winc install claude stable` (or an exact version) picks the
release channel. If the native path fails, winget (Windows) or Homebrew (macOS) is offered,
then the manual commands are printed. Prompts only appear on a real terminal; scripts get the
printed command and a non-zero exit. The same rule covers every download winc offers (drafter heads,
team workers, engine refresh): nothing is fetched from a pipe or script without `-y`.

The freshly installed `claude` launches from the same winc run — winc resolves the agent to a
path rather than relying on the PATH your shell started with. `winc doctor` shows which install
it found and its version.

---

## OpenClaw

OpenClaw reads its model providers and MCP servers from its own config file (`openclaw.json`), not
from the environment, so `winc -s openclaw <model>` configures it through OpenClaw's own CLI:
`models.providers.winc` (an `anthropic-messages` provider at winc's endpoint, listing the launched
model with its real context window and output cap) and `agents.defaults.model.primary =
"winc/<model>"` for the session — **restored to your previous default when the agent exits**, Ctrl-C
included. Nothing is rewritten when it already matches. For this the router sits on the `winc.toml`
port (llama-server moves to an ephemeral one), so the endpoint stays valid across launches. OpenClaw's
TUI talks to its gateway, which reads the config at start: if it shows `gateway disconnected`, run
`openclaw gateway run` in another terminal; if it was already running, `openclaw gateway restart`.
One-shot turns work without the gateway: `openclaw agent --local --session-id test -m "…"`.

---

## Running alongside cloud Claude Code

`winc -s` sets `CLAUDE_CONFIG_DIR` to a sandboxed `.claude-local/` folder, so your local
instance never touches your logged-in cloud Claude Code. Use Opus in one terminal and a
local model in another. The Claude Code **binary** is shared (there is one install per
machine, and `winc install claude` is that same official install); only the configuration,
login and permissions are separate.

**Bypass Permissions.** Claude Code only offers Bypass Permissions mode (every action runs
with no approval prompt) when it's started with a dangerous-permissions flag. `winc` adds
one from `[claude] permission_mode` in `winc.toml`:

| `permission_mode` | Flag winc adds | Result |
|---|---|---|
| `allow_bypass` (default) | `--allow-dangerously-skip-permissions` | Bypass Permissions appears in the Shift+Tab cycle; sessions start in normal mode |
| `bypass` | `--dangerously-skip-permissions` | Sessions start in Bypass Permissions |
| `default` | none | Normal modes only |

Any other Claude Code flag goes after `--`, e.g. `winc -s claude qwen3.6-35b-q4-mtp -- --continue`.
A permission flag you pass after `--` (`--dangerously-skip-permissions`,
`--allow-dangerously-skip-permissions`, `--permission-mode ...`) replaces the config's for that
launch. Bypass skips every prompt, and a small local model misreads tasks more often than a cloud
one: use it in folders where a wrong command can't do much harm.

Auto mode's free safety checks run on Anthropic's servers, beside Anthropic's models, so a
local session can't use them. `winc` sets `CLAUDE_CODE_AUTO_MODE_SERVER=0` for the Claude Code
it launches: auto mode runs its checks on your local model, with no "this session isn't
eligible" notice. Set the variable yourself to override it. Anthropic plans to remove that
fallback in a later Claude Code release; after that, auto mode in a local session asks about
or denies each action it would have checked.

---

## Build from source

```
go build -o winc ./cmd/winc      # or: make build
make release                      # cross-compile all OS/arch into dist/
go test ./cmd/... ./internal/...
```

Requires Go 1.22+. Dependencies are **vendored** (`vendor/`), so the build needs no network for
modules — only the Go toolchain. The one runtime dependency is the engine (`llama-server`,
optionally `llama-swap`), which `winc setup` downloads as prebuilt binaries into `bin/`.

---

## Origin & credits

winc.cpp is an independent project by **Sam Dotson** — a ground-up rebuild in Go that shares
**no code** with any other tool. It is **not a fork and not a port**. It re-implements an idea
from scratch, taking inspiration from the *methods* of the local-LLM and coding-agent community:

- **[claude.cpp](https://github.com/d4rks1d33/claude.cpp)** (d4rks1d33) — the influence behind
  the core idea of pointing a coding agent at a local model. winc rebuilds that idea with a
  different architecture (single Go binary, native Anthropic serving in llama.cpp, llama-swap
  routing, adaptive reasoning) and a fresh codebase.

It stands on these upstream projects, each under its own license — winc bundles none of them;
`winc setup` downloads them from their official releases:

- **[llama.cpp](https://github.com/ggml-org/llama.cpp)** — local inference engine + native Anthropic Messages API
- **[llama-swap](https://github.com/mostlygeek/llama-swap)** — multi-model routing proxy
- **Claude Code / OpenCode / OpenClaw** — the coding agents winc points at your GPU (each gets winc's local web search tool; see [Web search on a local model](#web-search-on-a-local-model))

---

## License

winc.cpp is released under the **[MIT License](LICENSE)** — Copyright (c) 2026 Sam Dotson.

The engines fetched at runtime (llama.cpp, llama-swap) and the coding agents remain under
their own respective licenses.
