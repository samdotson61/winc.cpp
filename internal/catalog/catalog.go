// Package catalog is the shipped model catalogue (embedded JSON), merged with any
// user-defined [[custom_models]] from winc.toml. It is the single source of truth
// for model aliases, HuggingFace repos/files, and memory tiers.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"winc/internal/config"
	"winc/internal/paths"
)

//go:embed catalog.json
var catalogJSON []byte

// sourceURL is the canonical catalogue in the winc.cpp repo, fetched by `winc update`.
const sourceURL = "https://raw.githubusercontent.com/samdotson61/winc.cpp/master/internal/catalog/catalog.json"

type Model struct {
	Tier     string `json:"tier"`
	Alias    string `json:"alias"`
	Name     string `json:"name"`
	Size     string `json:"size"`
	Repo     string `json:"repo"`
	File     string `json:"file"`                // filename in the HF repo to download
	Save     string `json:"save,omitempty"`      // local filename to save as (default: File); used to disambiguate MTP variants
	Draft    string `json:"draft,omitempty"`     // alias of a same-tokenizer draft model (speculative decoding); "" = none
	Mtp      string `json:"mtp,omitempty"`       // alias of this model's Multi-Token-Prediction variant (heads baked in); "" = none
	MtpHead  string `json:"mtp_head,omitempty"`  // repo path of a separate MTP drafter head fetched alongside (Gemma 4); "" = none
	MtpBaked bool   `json:"mtp_baked,omitempty"` // MTP head baked into every standard quant (Qwen3.8, Ornith-1.5, Qwen 4): detected from GGUF metadata at launch, flagged here so listings can warn before download
	// MinEngine is the first llama.cpp build that runs this model correctly
	// (Qwen 4: b12969, the "model: qwen4" merge). An older engine may still LOAD
	// the file -- Qwen 4 shares the qwen4exp architecture with Qwen3.8-Flash-Next
	// -- and then answer with the wrong graph/vocab, so launch refuses below it.
	// 0 = no minimum.
	MinEngine int `json:"min_engine,omitempty"`
	// DFlash drafter head: a small per-model GGUF from its OWN HF repo (z-lab line),
	// saved locally as DflashSave ("<Family>-DFlash.gguf") so launch pairing can use
	// the same family-prefix rule as MTP heads. All three set together or not at all.
	DflashRepo string `json:"dflash_repo,omitempty"`
	DflashFile string `json:"dflash_file,omitempty"`
	DflashSave string `json:"dflash_save,omitempty"`
	// Multimodal projector (vision): the separate GGUF holding the vision encoder
	// + projection weights, from the model's own repo, saved as MmprojSave
	// ("<Family>-mmproj.gguf") so launch pairing uses the family-prefix rule.
	// Without it the language model alone 500s on image input.
	MmprojRepo string `json:"mmproj_repo,omitempty"`
	MmprojFile string `json:"mmproj_file,omitempty"`
	MmprojSave string `json:"mmproj_save,omitempty"`
	Note       string `json:"note"`
}

// LocalFile is the on-disk filename winc saves/looks for (Save if set, else File).
// A split GGUF (File = ".../<stem>-00001-of-0000N.gguf") lands as one joined
// file named <stem>.gguf (download.SplitParts), so that is its local name --
// a [[custom_models]] split entry has no save name to say so.
func (m *Model) LocalFile() string {
	if m == nil {
		return ""
	}
	if m.Save != "" {
		return m.Save
	}
	if sm := splitPart1.FindStringSubmatch(filepath.Base(filepath.ToSlash(m.File))); sm != nil {
		return sm[1] + ".gguf"
	}
	return m.File
}

// splitPart1 matches the first part of a split GGUF (llama.cpp's naming);
// mirrors download.SplitParts, which this package can't import.
var splitPart1 = regexp.MustCompile(`^(.*)-00001-of-\d{5}\.gguf$`)

// FindByFile returns the catalogue entry whose local file is name (a model's
// on-disk basename), or nil -- launch paths hold a path, not an alias.
func (c *Catalog) FindByFile(name string) *Model {
	for i := range c.Models {
		if strings.EqualFold(c.Models[i].LocalFile(), name) {
			return &c.Models[i]
		}
	}
	return nil
}

type Catalog struct {
	Tiers  map[string]string `json:"tiers"`
	Models []Model           `json:"models"`
}

// TierOrder is smallest -> largest, used for display and selection. "mtp" holds
// faster Multi-Token-Prediction model variants (shown last, never auto-recommended).
var TierOrder = []string{"nano", "small", "mid", "large", "xl", "mtp", "custom"}

// parseCatalog unmarshals + sanity-checks catalogue JSON. ok=false on malformed or
// implausibly small payloads (so a truncated download never replaces a good catalogue).
func parseCatalog(data []byte) (*Catalog, bool) {
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, false
	}
	if len(c.Models) < 5 {
		return nil, false
	}
	return &c, true
}

// loadBase returns the on-disk catalogue (written by `winc update`, or hand-placed to
// override) when present, valid, AND newer than this binary; otherwise the embedded
// catalogue. The freshness check matters on a git clone: a `winc update` rebuild bakes
// the latest catalogue into the binary, so a cache fetched earlier must not shadow it.
// On a prebuilt install the cache is always newer than the shipped binary, so it wins.
func loadBase() *Catalog {
	if data, err := os.ReadFile(paths.CatalogPath()); err == nil && cacheNewerThanBinary() {
		if c, ok := parseCatalog(data); ok {
			return c
		}
	}
	c, ok := parseCatalog(catalogJSON)
	if !ok {
		panic("winc: bad embedded catalog.json")
	}
	return c
}

// Source reports which catalogue is active: "updated cache" (a fresh on-disk override
// is in use) or "built-in" (the one embedded in this binary). Mirrors loadBase.
func Source() string {
	if data, err := os.ReadFile(paths.CatalogPath()); err == nil && cacheNewerThanBinary() {
		if _, ok := parseCatalog(data); ok {
			return "updated cache"
		}
	}
	return "built-in"
}

// cacheNewerThanBinary reports whether the on-disk catalog cache was written after this
// binary was built/installed. If the comparison can't be made, the cache is trusted.
func cacheNewerThanBinary() bool {
	ci, err := os.Stat(paths.CatalogPath())
	if err != nil {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	ei, err := os.Stat(exe)
	if err != nil {
		return true
	}
	return ci.ModTime().After(ei.ModTime())
}

// Update fetches the latest catalogue from the winc.cpp repo, validates it, and caches
// it to disk so prebuilt-binary users get new models without rebuilding. Returns the
// new total model count. The embedded catalogue remains the offline fallback.
func Update() (int, error) {
	cl := &http.Client{Timeout: 15 * time.Second}
	resp, err := cl.Get(sourceURL)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d fetching catalog", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20)) // 4 MB cap
	if err != nil {
		return 0, err
	}
	c, ok := parseCatalog(data)
	if !ok {
		return 0, fmt.Errorf("fetched catalog is malformed or truncated")
	}
	if err := os.WriteFile(paths.CatalogPath(), data, 0o644); err != nil {
		return 0, err
	}
	return len(c.Models), nil
}

// Load returns the active catalogue (on-disk override or embedded) plus user custom models.
func Load(custom []config.CustomModel) *Catalog {
	c := loadBase()
	if c.Tiers == nil {
		c.Tiers = map[string]string{}
	}
	for _, cm := range custom {
		if cm.Alias == "" || cm.Repo == "" || cm.File == "" {
			continue
		}
		tier := cm.Tier
		if tier == "" {
			tier = "custom"
		}
		if _, ok := c.Tiers["custom"]; !ok {
			c.Tiers["custom"] = "user-defined (winc.toml)"
		}
		c.Models = append(c.Models, Model{
			Tier: tier, Alias: cm.Alias, Name: cm.Alias, Size: "?",
			Repo: cm.Repo, File: cm.File, Note: "custom (winc.toml)",
		})
	}
	return c
}

// Find resolves a query against alias / file / name (case-insensitive).
func (c *Catalog) Find(q string) *Model {
	if q == "" {
		return nil
	}
	for i := range c.Models {
		m := &c.Models[i]
		if strings.EqualFold(m.Alias, q) || strings.EqualFold(m.File, q) || strings.EqualFold(m.Name, q) {
			return m
		}
	}
	return nil
}

// DraftFor returns the catalogued draft model paired with a (dense) target, or nil.
// MoE targets carry no draft mapping, so they are never paired -- speculative
// decoding is net-negative on MoE (only ~3B active, nothing for a draft to save).
func (c *Catalog) DraftFor(m *Model) *Model {
	if m == nil || m.Draft == "" {
		return nil
	}
	return c.Find(m.Draft)
}

// ByTier returns the models in a given tier (catalogue order = best first).
func (c *Catalog) ByTier(tier string) []Model {
	var out []Model
	for _, m := range c.Models {
		if m.Tier == tier {
			out = append(out, m)
		}
	}
	return out
}

// VramTier maps a memory budget in MB (discrete VRAM or Apple unified) to a tier.
func VramTier(mb int) string {
	switch {
	case mb >= 48000:
		return "xl"
	case mb >= 22000:
		return "large"
	case mb >= 12000:
		return "mid"
	case mb >= 6000:
		return "small"
	default:
		return "nano"
	}
}

// MTPVisionWarning is the one trap every MTP surface must state. Draft speculation
// and a loaded vision projector are mutually exclusive at launch (MEASURED b10298:
// the draft can't process image-embedding batches and llama-server 500s on every
// image request), so a vision-active server drops MTP/DFlash and keeps only ngram.
// Because the projector downloads automatically, an MTP model runs WITHOUT its MTP
// speedup by default; vision = "off" keeps MTP and gives up image input.
const MTPVisionWarning = `NO VISION with MTP on engines before b11960: a loaded image projector turns MTP off there (vision = "off" in winc.toml keeps MTP, drops image input); 'winc update' moves the engine past it`

// MTPVisionBadge is the short listing marker for the same trap.
const MTPVisionBadge = "[MTP: no vision]"

// DFlashVisionWarning is the DFlash-head form of the same trap (same mechanism).
const DFlashVisionWarning = `NO VISION with DFlash: a loaded image projector turns the draft head off (vision = "off" keeps it, drops image input)`

// HasMTP reports whether a catalogue entry can run MTP speculation in any form:
// a *-mtp variant (the mtp tier), a baked-in head (Qwen3.8 / Ornith-1.5), or a
// separately-downloaded Gemma 4 head. Every such entry carries the vision trap.
func (m *Model) HasMTP() bool {
	if m == nil {
		return false
	}
	return m.Tier == "mtp" || m.MtpBaked || m.MtpHead != "" ||
		strings.Contains(strings.ToLower(m.LocalFile()), "mtp")
}
