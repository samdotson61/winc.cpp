// Package config loads and saves winc.toml -- the single, hand-editable config
// file that holds ALL winc.cpp settings. Everything else (llama-swap.yaml, the
// agent env, server flags) is derived from this. On first run the commented
// default template is written; user edits are preserved (we only ever read it).
package config

import (
	"os"
	"regexp"
	"strings"
	"winc/internal/search"

	"github.com/pelletier/go-toml/v2"
	"winc/internal/paths"
)

type Config struct {
	General      General       `toml:"general"`
	Reasoning    Reasoning     `toml:"reasoning"`
	Journal      Journal       `toml:"journal"`
	Performance  Performance   `toml:"performance"`
	Multi        Multi         `toml:"multi"`
	Team         Team          `toml:"team"`
	Claude       Claude        `toml:"claude"`
	Search       search.Config `toml:"search"`
	HuggingFace  HuggingFace   `toml:"huggingface"`
	Paths        Paths         `toml:"paths"`
	CustomModels []CustomModel `toml:"custom_models"`
}

// Claude holds options for the Claude Code launch.
type Claude struct {
	// PermissionMode: default | allow_bypass | bypass (see PermissionArgs).
	PermissionMode string `toml:"permission_mode"`
}

// PermissionArgs maps [claude] permission_mode to Claude Code launch flags:
// allow_bypass adds Bypass Permissions to the Shift+Tab cycle without starting
// in it; bypass starts in it; default (or anything unknown) adds nothing.
func (c Claude) PermissionArgs() []string {
	switch strings.ToLower(strings.TrimSpace(c.PermissionMode)) {
	case "allow_bypass":
		return []string{"--allow-dangerously-skip-permissions"}
	case "bypass":
		return []string{"--dangerously-skip-permissions"}
	}
	return nil
}

type General struct {
	DefaultApp   string `toml:"default_app"`
	DefaultModel string `toml:"default_model"`
	Host         string `toml:"host"`
	Port         int    `toml:"port"`
}

type Reasoning struct {
	Mode              string   `toml:"mode"` // adaptive | on | off | fixed
	FixedBudgetTokens int      `toml:"fixed_budget_tokens"`
	Adaptive          Adaptive `toml:"adaptive"`
}

type Adaptive struct {
	Estimate            string       `toml:"estimate"` // chars | count_tokens
	Tiers               []TierBudget `toml:"tiers"`
	CeilingBudgetTokens int          `toml:"ceiling_budget_tokens"`
	ComplexityBoost     bool         `toml:"complexity_boost"`
}

type TierBudget struct {
	MaxInputTokens int `toml:"max_input_tokens"`
	BudgetTokens   int `toml:"budget_tokens"`
}

// Journal is context virtualization for long conversations: the live prompt is
// held at a small fixed budget by evicting old turns to a per-conversation
// on-disk store (verbatim, files are truth) and recalling the most relevant
// evicted turns each request (BM25). Clients stay 100% API-compatible -- they
// keep sending full history; winc virtualizes transparently. Transcripts are
// PLAINTEXT on local disk (that is the product: offline, local, private --
// `winc journal ls/show/rm` to inspect or delete).
type Journal struct {
	Enabled         bool    `toml:"enabled"`
	BudgetTokens    string  `toml:"budget_tokens"`    // live prompt target: "auto" = clamp(ctx/2, 2048, 8192), or an integer
	RecallTokens    int     `toml:"recall_tokens"`    // hard cap on injected recall (est. tokens)
	RecallTopK      int     `toml:"recall_top_k"`     // evicted turns recalled per request; 0 disables recall (trim-only)
	RecallThreshold float64 `toml:"recall_threshold"` // minimum blended BM25 score to inject anything
	SummaryTokens   int     `toml:"summary_tokens"`   // rolling-summary generation cap; 0 disables the summary
	Dir             string  `toml:"dir"`              // override store location (blank = <install>/journal)
}

type Performance struct {
	Backend         string   `toml:"backend"`    // auto | cuda | metal | vulkan | rocm | cpu
	GpuLayers       string   `toml:"gpu_layers"` // "auto" or integer
	Context         string   `toml:"context"`    // "auto" or integer
	Batch           string   `toml:"batch"`      // "auto" or integer
	FlashAttn       bool     `toml:"flash_attn"`
	CacheType       string   `toml:"cache_type"`        // e.g. q8_0, f16
	Threads         string   `toml:"threads"`           // "auto" or integer
	MaxOutputTokens string   `toml:"max_output_tokens"` // "auto" (~half context) or integer
	CpuMoe          string   `toml:"cpu_moe"`           // auto | on | off | <layer count>
	DraftModel      string   `toml:"draft_model"`       // filename of a small draft model (speculative decoding)
	Mtp             string   `toml:"mtp"`               // auto | off  (Multi-Token Prediction for *-MTP models)
	Ngram           string   `toml:"ngram"`             // auto | off  (model-free ngram-simple speculative decoding; every backend)
	Dflash          string   `toml:"dflash"`            // auto | off  (DFlash draft-head speculation for models with a downloaded head; non-Metal)
	Vision          string   `toml:"vision"`            // auto | off  (load the mmproj vision projector when downloaded -> image input works)
	MtpDraftMax     int      `toml:"mtp_draft_max"`     // --spec-draft-n-max for MTP (default 2)
	ExtraServerArgs []string `toml:"extra_server_args"` // advanced: extra llama-server flags
	// NoTensorSplit is winc-internal (never read from winc.toml): set on a retry
	// config when a bandwidth-split load failed, so the attempt reruns under the
	// engine's default placement -- the split is an optimization and must never
	// cost a rung.
	NoTensorSplit bool `toml:"-"`
	// GreedySampling is winc-internal (never read from winc.toml): the eval profile sets
	// it so ServerArgs decodes GREEDY (--temp 0 --top-k 1) instead of the model's agent
	// sampling. Deterministic scoring needs argmax; FamilySamplingArgs' temp 0.7/1.0 adds
	// run-to-run band noise to evals.
	GreedySampling bool `toml:"-"`
	// EvalSlots is winc-internal (never read from winc.toml): the eval profile's
	// low-tier preset pins the unified-KV slot count BELOW the engine's default 4
	// on small memory budgets -- concurrent evals on a thermally-limited box
	// contend for the pool (evicting the prompt cache) and throttle sustained
	// speed. 0 = engine default.
	EvalSlots int `toml:"-"`
	// FFNSpill is winc-internal (never read from winc.toml): the dense FFN-spill
	// placement -- park the LAST n blocks' feed-forward weights in system RAM
	// (-ngl 99 plus a tensor override) so every attention/SSM tensor and the
	// whole KV cache stay GPU-resident. Set by the bottom-target rescue when
	// full residency can't afford the window; recorded in the launch memo as
	// "ffn:n" so replays load the same way.
	FFNSpill int `toml:"-"`
}

type Multi struct {
	Enabled    bool   `toml:"enabled"`
	TTLSeconds int    `toml:"ttl_seconds"`
	Sonnet     string `toml:"sonnet"`
	Opus       string `toml:"opus"`
	Haiku      string `toml:"haiku"`
}

// Team is the heterogeneous agent hierarchy (the default for a big main model): the
// launched model orchestrates as the main agent while a small CPU worker handles ALL
// subagents -- so a deep-research fan-out spins up many quick small agents instead of
// clones of the big model. Mode gates auto-engagement; Subagents picks which worker all
// subagents (Task tool AND the Workflow orchestrator's fan-out) are forced onto.
type Team struct {
	Mode            string   `toml:"mode"`              // auto (team for big main models) | on (always) | off (never)
	Sonnet          string   `toml:"sonnet"`            // the "sonnet" worker model (collator / code-review)
	Mid             string   `toml:"mid"`               // optional middle rung for dynamic mode (e.g. the 2B); "off" disables
	Haiku           string   `toml:"haiku"`             // the "haiku" worker model (research fan-out + Explore)
	Parallel        int      `toml:"parallel"`          // concurrent slots on the worker (research fan-out width); halved on <=16GB-RAM systems
	Subagents       string   `toml:"subagents"`         // which worker ALL subagents use: dynamic | haiku | sonnet | tiered
	WorkerTools     []string `toml:"worker_tools"`      // tools the tiny workers (0.8B/2B) may use; ["all"] = no stripping
	SonnetTools     []string `toml:"sonnet_tools"`      // tools the 4B worker may use (research + Write); ["all"] = no stripping
	WorkerMaxTokens int      `toml:"worker_max_tokens"` // generation cap for the 0.8B/2B research tier (loop guard); 0 = uncapped
	SonnetMaxTokens int      `toml:"sonnet_max_tokens"` // generation cap for the 4B collation tier; 0 = uncapped
}

type HuggingFace struct {
	Token string `toml:"token"`
}

type Paths struct {
	ModelsDir string `toml:"models_dir"`
}

type CustomModel struct {
	Alias string `toml:"alias"`
	Repo  string `toml:"repo"`
	File  string `toml:"file"`
	Tier  string `toml:"tier"`
}

// defaultTOML is written verbatim on first run. Keep it in sync with the structs.
const defaultTOML = `# winc.toml - the one and only winc.cpp config. Edit freely; read on every run.

[general]
default_app   = "claude"        # claude | opencode | openclaw | cli
default_model = "ornith-9b"  # alias from ` + "`winc ls`" + `
host = "127.0.0.1"
port = 8080

[reasoning]
# mode: adaptive | on | off | fixed   (default adaptive)
mode = "adaptive"
#   adaptive -> per-request thinking CEILING scaled to request size (snappy small, full for big)
#   on       -> model thinks freely, unrestricted (best quality, slowest first text)
#   off      -> never think (fastest)            [enable_thinking=false]
#   fixed    -> always fixed_budget_tokens
fixed_budget_tokens = 2048

[reasoning.adaptive]
# Budget is a CEILING (model may think less). First tier whose max_input_tokens >= request wins.
estimate = "chars"               # "chars" (fast ~4 ch/tok) | "count_tokens" (exact, +1 call)
tiers = [
  { max_input_tokens = 64,    budget_tokens = 0    },  # "Hey, how are you?"  -> instant
  { max_input_tokens = 512,   budget_tokens = 512  },
  { max_input_tokens = 4000,  budget_tokens = 2048 },
  { max_input_tokens = 16000, budget_tokens = 4096 },
]
ceiling_budget_tokens = 8192     # above the last tier
complexity_boost = true          # +1 tier if code / tool_result / build-intent verbs present

[journal]
# Context virtualization: keep the live prompt small no matter how long the chat
# gets. Old turns are evicted to a per-conversation on-disk journal (verbatim,
# human-readable JSONL under <install>/journal) and the most relevant evicted
# turns are recalled into each request. Clients keep sending full history --
# winc virtualizes transparently. With budget_tokens = "auto" the journal only
# ENGAGES when the loaded context is genuinely small (< 48k tokens): where the
# window is big, virtualization would just cost capability, so it stays
# dormant. NOTE: transcripts are stored as PLAINTEXT on this machine;
# 'winc journal ls/show/rm' to inspect or delete them.
enabled = true                   # per-run override: winc serve/start --journal[=off]
budget_tokens = "auto"           # live prompt target; auto = clamp(context/2, 2048, 8192), dormant on big windows
recall_tokens = 400              # cap on injected recall; the block re-prefills every recall turn, so this is the steady-state latency knob (re-gated 5/5 at 400)
recall_top_k = 4                 # evicted turns recalled per request; 0 = trim-only
recall_threshold = 2.0           # minimum score to inject anything (calibrated via journalbench)
summary_tokens = 300             # rolling-summary cap; 0 disables the summary
dir = ""                         # blank = <install>/journal

[performance]
backend    = "auto"     # auto | cuda | metal | vulkan | rocm | cpu
gpu_layers = "auto"     # "auto" or integer (-ngl)

# Context sizing. "optimal" (recommended) targets ~128K total per agent slot --
# ~64K of effective working context plus the system prompt and the auto-compaction
# buffer -- keeping decode in the 40-80 tok/s band. "auto" sizes to the LARGEST
# window that fits VRAM (up to 256K; wider but can be slower to load and run).
# Or set a fixed token count (-c).
context    = "optimal"
batch      = "auto"
flash_attn = true
cache_type = "auto"     # KV cache: "auto" (f16 when it still reaches the context ceiling; else q8_0; q4_0 when the window is starved or MoE experts are offloaded) | f16 | q8_0 | q4_0. Needs flash_attn.
                        # Avoid on CUDA prebuilts (measured, winc warns): q5_0/q5_1/q4_1 (slow attention kernel, -40% decode at 64k depth), iq4_nl and mixed "k/v" pairs (no FA kernel -> CPU attention, 20-30x slower prompts).
threads    = "auto"
max_output_tokens = "auto"   # "auto" (~half the context) or an integer; caps the agent's response length

# MoE expert offload: keep a MoE model's expert weights in RAM (attention + MTP heads
# stay on GPU) so big MoE models run on smaller VRAM AND free VRAM for a much larger
# context. "on" is the lever for big context on a tight-fit MoE (e.g. a 35B on 16 GB).
cpu_moe = "auto"             # auto = offload only what doesn't fit (window sized first, leftover VRAM packed with experts); "on" forces ALL experts to RAM (max context); "off" disables; or a layer count

# Speculative decoding: a small same-family draft model predicts tokens the main
# model verifies in a batch (faster on dense models). Filename of a GGUF in models/.
draft_model = ""             # e.g. "Qwen3.5-0.8B-Q4_K_M.gguf"; blank = off

# Multi-Token Prediction (MTP): built-in speculative decoding baked into *-MTP model
# variants (e.g. qwen3.6-35b-mtp). Auto-enabled when an MTP GGUF is loaded AND the
# engine supports it; harmlessly skipped otherwise. ~1.4-2.2x on dense, ~1.2x on MoE.
mtp = "auto"                 # "auto" (on for MTP models) | "off".  On engines before b11960 a loaded image projector turns MTP off - see vision below
ngram = "auto"               # "auto" | "off" - model-free ngram speculation: big decode win when output repeats prompt content (file edits); no VRAM cost; every backend incl. Metal
dflash = "auto"              # "auto" | "off" - DFlash draft-head speculation when a head GGUF sits next to the model (winc offers the download); non-Metal
vision = "auto"              # "auto" | "off" - load the mmproj vision projector when downloaded (winc offers it); image input in Claude Code works only with it.
                             # A loaded projector turns DFlash off, and MTP off on engines before b11960 (those drafts can't process image batches): set "off" to keep MTP there (no image input then)
mtp_draft_max = 2            # tokens drafted per step (--spec-draft-n-max); 2 is a good default

# Advanced escape hatch: extra llama-server flags appended verbatim.
extra_server_args = []       # e.g. ["--prio", "2"] or ["--n-cpu-moe", "16"]  (llama.cpp 0.4.1 dropped --mmap/--mlock/--direct-io)

[multi]                  # llama-swap, only with ` + "`winc -s ... --multi`" + `
enabled = false
ttl_seconds = 600
sonnet = "ornith-9b"   # Claude Code's claude-sonnet slot -> this local model alias
opus   = "ornith-9b"
haiku  = "ornith-9b"

[team]                     # agent hierarchy -- DEFAULT for a big main model
# The model you launch orchestrates as the MAIN agent while a small worker runs on the
# CPU (never touching the main model's VRAM) and handles ALL subagents -- so a
# deep-research fan-out spins up many quick small agents instead of clones of the big
# model. winc offers to download a missing worker and ships ready-made research/collator/
# code-reviewer agents. On by default for any model above the nano tier; the workers are fit
# to available RAM (largest dropped first; single only if not even the smallest fits). Pass
# --noteam for a single model.
mode      = "auto"          # auto (team for >nano-tier models w/ RAM to spare) | on (always) | off (never)
subagents = "dynamic"       # which worker subagents use (HEAD always stays on the big model):
                            #   dynamic -> start on the 0.8B and ESCALATE by request load through
                            #              mid (2B) -> 4B -> main model (only if VRAM allows)  [default]
                            #   haiku   -> always the 0.8B worker (cheapest, no escalation)
                            #   sonnet  -> always the 4B worker (more capable)
                            #   tiered  -> haiku + sonnet workers, per-agent pins, no auto-escalation
sonnet    = "qwen3.5-4b"    # the "sonnet" worker model (escalation target / sonnet tier)
mid       = "qwen3.5-2b"    # dynamic-mode middle rung between the 0.8B and 4B; "off" to disable
haiku     = "qwen3.5-0.8b"  # the "haiku" worker model (default subagent / research)
parallel  = 4               # concurrent slots on the haiku/mid workers (fan-out width).
                            # On small-RAM systems (<=16GB) winc halves the slots but keeps
                            # each worker's total window, doubling per-agent context.
# Per-tier tool allowlists: winc strips a worker request's tool set to its tier's list (the
# HEAD model always keeps every tool). Tiny workers stay research-only; the 4B also gets
# Write for collation/review. Use ["all"] to disable stripping for a tier.
worker_tools = ["mcp__winc__web_search", "WebFetch", "Read", "Grep", "Glob"]           # 0.8B / 2B
sonnet_tools = ["mcp__winc__web_search", "WebFetch", "Read", "Grep", "Glob", "Write"]  # 4B (collator/review)
# Worker generation caps (loop guard): a small model can otherwise run away and generate
# until it slams into its context window (minutes of CPU time for truncated garbage). winc
# lowers an over-large max_tokens to these ceilings for worker requests only (never the main
# model). Research outputs are short; collation gets more room. 0 = uncapped.
worker_max_tokens = 1536    # 0.8B / 2B research tier
sonnet_max_tokens = 4096    # 4B collation / review tier

[claude]                 # options for the Claude Code launch (claude only)
# Bypass Permissions mode (no approval prompts at all) is only offered when Claude Code is
# started with a dangerous-permissions flag; winc adds it from this setting.
permission_mode = "allow_bypass"  # default      -> normal modes only
                                  # allow_bypass -> Bypass Permissions in the Shift+Tab cycle, start normal
                                  # bypass       -> start IN Bypass Permissions (every action unprompted)
# Any other Claude Code flag: put it after --, e.g. winc -s claude -- --continue

[search]                 # web search for the local agent (served by winc as the MCP tool mcp__winc__web_search)
# Claude Code's built-in WebSearch runs on Anthropic's servers -- on a local model it returns
# 0 results, silently. winc registers its own search tool instead and denies the built-in one.
provider      = "auto"   # auto | brave | searxng | duckduckgo | off
                         #   auto -> Brave if brave_api_key is set, else SearXNG if searxng_url is set, else DuckDuckGo
brave_api_key = ""       # https://brave.com/search/api/ (free tier available); or the BRAVE_API_KEY env var
searxng_url   = ""       # e.g. "http://localhost:8888" -- the instance must allow format=json
max_results   = 5        # results per query (1..10); the model can ask for more up to 10

[huggingface]
token = ""               # gated repos; or use the HF_TOKEN env var

[paths]
models_dir = ""          # blank = <install>/models

# Extend the built-in catalog with your own GGUFs:
# [[custom_models]]
# alias = "my-model"
# repo  = "user/Repo-GGUF"
# file  = "model-Q4_K_M.gguf"      # a split model's part 1 (...-00001-of-00002.gguf) works too: winc joins the parts
# tier  = "nano"
`

// Defaults returns the parsed default configuration (kept in sync with defaultTOML).
func Defaults() Config {
	var c Config
	if err := toml.Unmarshal([]byte(defaultTOML), &c); err != nil {
		panic("winc: bad embedded default config: " + err.Error())
	}
	return c
}

// Load reads winc.toml, writing the default template first if it doesn't exist.
// Missing/empty critical fields are backfilled from defaults so a partial file
// never breaks winc.
func Load() (*Config, error) {
	p := paths.ConfigPath()
	if _, err := os.Stat(p); os.IsNotExist(err) {
		if werr := os.WriteFile(p, []byte(defaultTOML), 0o600); werr != nil {
			return nil, werr
		}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	cfg := Defaults()
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	cfg.backfill()
	return &cfg, nil
}

var (
	defaultModelLine = regexp.MustCompile(`(?m)^(\s*default_model\s*=\s*)"[^"]*"`)
	defaultAppLine   = regexp.MustCompile(`(?m)^(\s*default_app\s*=\s*)"[^"]*"`)
)

// UpdateDefaultModel rewrites the default_model value in winc.toml in place,
// preserving the rest of the file (and the user's other edits). No-op if the
// line isn't present.
func UpdateDefaultModel(alias string) error {
	return updateLine(defaultModelLine, alias)
}

// UpdateDefaultApp rewrites the default_app value in winc.toml in place,
// preserving the rest of the file. No-op if the line isn't present.
func UpdateDefaultApp(app string) error {
	return updateLine(defaultAppLine, app)
}

func updateLine(re *regexp.Regexp, val string) error {
	p := paths.ConfigPath()
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if !re.Match(data) {
		return nil
	}
	out := re.ReplaceAll(data, []byte(`${1}"`+val+`"`))
	return os.WriteFile(p, out, 0o600)
}

// EnsureExists writes the default template if winc.toml is missing. Returns true
// if it created the file. Idempotent.
func EnsureExists() (bool, error) {
	p := paths.ConfigPath()
	if _, err := os.Stat(p); err == nil {
		return false, nil
	}
	return true, os.WriteFile(p, []byte(defaultTOML), 0o600)
}

func (c *Config) backfill() {
	d := Defaults()
	if c.General.DefaultApp == "" {
		c.General.DefaultApp = d.General.DefaultApp
	}
	if c.General.Host == "" {
		c.General.Host = d.General.Host
	}
	if c.General.Port == 0 {
		c.General.Port = d.General.Port
	}
	if c.Reasoning.Mode == "" {
		c.Reasoning.Mode = d.Reasoning.Mode
	}
	if c.Reasoning.FixedBudgetTokens == 0 {
		c.Reasoning.FixedBudgetTokens = d.Reasoning.FixedBudgetTokens
	}
	if c.Reasoning.Adaptive.Estimate == "" {
		c.Reasoning.Adaptive.Estimate = d.Reasoning.Adaptive.Estimate
	}
	if len(c.Reasoning.Adaptive.Tiers) == 0 {
		c.Reasoning.Adaptive.Tiers = d.Reasoning.Adaptive.Tiers
	}
	if c.Reasoning.Adaptive.CeilingBudgetTokens == 0 {
		c.Reasoning.Adaptive.CeilingBudgetTokens = d.Reasoning.Adaptive.CeilingBudgetTokens
	}
	if c.Journal.BudgetTokens == "" {
		c.Journal.BudgetTokens = d.Journal.BudgetTokens
	}
	if c.Performance.Backend == "" {
		c.Performance.Backend = d.Performance.Backend
	}
	if c.Performance.GpuLayers == "" {
		c.Performance.GpuLayers = d.Performance.GpuLayers
	}
	if c.Performance.Context == "" {
		c.Performance.Context = d.Performance.Context
	}
	if c.Performance.Batch == "" {
		c.Performance.Batch = d.Performance.Batch
	}
	if c.Performance.CacheType == "" {
		c.Performance.CacheType = d.Performance.CacheType
	}
	if c.Performance.Threads == "" {
		c.Performance.Threads = d.Performance.Threads
	}
	if c.Performance.MaxOutputTokens == "" {
		c.Performance.MaxOutputTokens = d.Performance.MaxOutputTokens
	}
	if c.Performance.CpuMoe == "" {
		c.Performance.CpuMoe = d.Performance.CpuMoe
	}
	if c.Performance.Mtp == "" {
		c.Performance.Mtp = d.Performance.Mtp
	}
	if c.Performance.Ngram == "" {
		c.Performance.Ngram = d.Performance.Ngram
	}
	if c.Performance.Dflash == "" {
		c.Performance.Dflash = d.Performance.Dflash
	}
	if c.Performance.Vision == "" {
		c.Performance.Vision = d.Performance.Vision
	}
	if c.Performance.MtpDraftMax == 0 {
		c.Performance.MtpDraftMax = d.Performance.MtpDraftMax
	}
	if c.Multi.TTLSeconds == 0 {
		c.Multi.TTLSeconds = d.Multi.TTLSeconds
	}
	if strings.TrimSpace(c.Claude.PermissionMode) == "" {
		c.Claude.PermissionMode = d.Claude.PermissionMode
	}
	if c.Team.Mode == "" {
		c.Team.Mode = d.Team.Mode
	}
	if c.Team.Subagents == "" {
		c.Team.Subagents = d.Team.Subagents
	}
	if c.Team.Sonnet == "" {
		c.Team.Sonnet = d.Team.Sonnet
	}
	if c.Team.Mid == "" {
		c.Team.Mid = d.Team.Mid
	}
	if c.Team.Haiku == "" {
		c.Team.Haiku = d.Team.Haiku
	}
	if c.Team.Parallel == 0 {
		c.Team.Parallel = d.Team.Parallel
	}
	if len(c.Team.WorkerTools) == 0 {
		c.Team.WorkerTools = d.Team.WorkerTools
	}
	if len(c.Team.SonnetTools) == 0 {
		c.Team.SonnetTools = d.Team.SonnetTools
	}
	// Pre-1.43 tool lists name the built-in WebSearch, which never worked on a
	// local model; the local tool rides along in memory so workers keep search
	// until `winc update` migrates the file (MigrateToolLists).
	c.Team.WorkerTools = withLocalSearch(c.Team.WorkerTools)
	c.Team.SonnetTools = withLocalSearch(c.Team.SonnetTools)
	if strings.TrimSpace(c.Search.Provider) == "" {
		c.Search.Provider = d.Search.Provider
	}
	if c.Search.MaxResults <= 0 {
		c.Search.MaxResults = d.Search.MaxResults
	}
	if c.Search.BraveAPIKey == "" {
		c.Search.BraveAPIKey = os.Getenv("BRAVE_API_KEY")
	}
}

// withLocalSearch appends the local search tool to a tool list that names the
// dead built-in WebSearch but not yet the local one. Idempotent; ["all"] and
// lists without WebSearch are returned unchanged.
func withLocalSearch(tools []string) []string {
	hasOld, hasNew := false, false
	for _, t := range tools {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "websearch":
			hasOld = true
		case strings.ToLower(search.ToolName):
			hasNew = true
		}
	}
	if !hasOld || hasNew {
		return tools
	}
	out := make([]string, 0, len(tools)+1)
	for _, t := range tools {
		out = append(out, t)
		if strings.EqualFold(strings.TrimSpace(t), "WebSearch") {
			out = append(out, search.ToolName)
		}
	}
	return out
}
