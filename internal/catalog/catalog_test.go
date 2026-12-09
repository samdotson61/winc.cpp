package catalog

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"winc/internal/config"
	"winc/internal/paths"
)

// Quality floor: nothing below IQ3-class quantization anywhere, and nothing below
// Q4_K_M for models under 14B -- destructive quants make small models useless
// (coding especially, where syntax precision matters). Enforced here so future
// catalog additions can't erode the floor.
func TestCatalogQuantFloor(t *testing.T) {
	params := regexp.MustCompile(`(\d+(?:\.\d+)?)B`)
	quant := regexp.MustCompile(`(?i)(UD-)?(IQ\d|TQ\d|Q\d)[A-Z0-9_]*`)
	bannedAnywhere := regexp.MustCompile(`(?i)^(UD-)?(IQ[12]|Q[12]|TQ)`)
	okUnder14B := regexp.MustCompile(`(?i)^(UD-)?(Q4_K_M|Q4_K_XL|Q[568])`)
	c := Load(nil)
	for _, m := range c.Models {
		q := quant.FindString(m.File)
		if q == "" {
			t.Errorf("%s: no quant tag found in file %q", m.Alias, m.File)
			continue
		}
		if bannedAnywhere.MatchString(q) {
			t.Errorf("%s: quant %s is below the IQ3 floor (>10%% degradation)", m.Alias, q)
		}
		pm := params.FindStringSubmatch(m.Name)
		if pm == nil {
			t.Errorf("%s: no parameter count found in name %q", m.Alias, m.Name)
			continue
		}
		b, _ := strconv.ParseFloat(pm[1], 64)
		// Deliberate exception: "-q40" aliases are ARM-CPU speed rungs -- Q4_0 is
		// the format llama.cpp runtime-repacks to dotprod/i8mm layouts on ARM,
		// a large prompt-speed win on CPU-only ARM (WoA tablets, SBCs). They sit
		// BESIDE their K-quant sibling, are never the recommended default, and
		// their note must say so; the quality floor stands for everything else.
		armRung := strings.HasSuffix(m.Alias, "-q40") && strings.Contains(m.Note, "ARM")
		if b < 14 && !okUnder14B.MatchString(q) && !armRung {
			t.Errorf("%s (%sB): quant %s is below Q4_K_M -- too destructive under 14B", m.Alias, pm[1], q)
		}
	}
}

func TestParseCatalog(t *testing.T) {
	if _, ok := parseCatalog([]byte("not json")); ok {
		t.Error("garbage should not parse")
	}
	if _, ok := parseCatalog([]byte(`{"models":[]}`)); ok {
		t.Error("too-small catalog should be rejected")
	}
	if _, ok := parseCatalog(catalogJSON); !ok {
		t.Error("embedded catalog should parse")
	}
}

func TestOnDiskCatalogOverride(t *testing.T) {
	t.Setenv("WINC_HOME", t.TempDir())
	// No override yet -> embedded loads.
	if Load(nil).Find("qwen3.5-9b") == nil {
		t.Fatal("embedded catalog should load when no override present")
	}
	override := `{"tiers":{"nano":"x"},"models":[
	  {"tier":"nano","alias":"sentinel-model","name":"S","size":"1 GB","repo":"u/r","file":"s.gguf"},
	  {"tier":"nano","alias":"m2","name":"2","size":"1 GB","repo":"u/r","file":"2.gguf"},
	  {"tier":"nano","alias":"m3","name":"3","size":"1 GB","repo":"u/r","file":"3.gguf"},
	  {"tier":"nano","alias":"m4","name":"4","size":"1 GB","repo":"u/r","file":"4.gguf"},
	  {"tier":"nano","alias":"m5","name":"5","size":"1 GB","repo":"u/r","file":"5.gguf"}]}`
	if err := os.WriteFile(paths.CatalogPath(), []byte(override), 0o644); err != nil {
		t.Fatal(err)
	}
	c := Load(nil)
	if c.Find("sentinel-model") == nil {
		t.Error("on-disk override should be used")
	}
	if c.Find("qwen3.5-9b") != nil {
		t.Error("override should fully replace the embedded base")
	}
	// Corrupt override -> fall back to embedded (never break ls).
	if err := os.WriteFile(paths.CatalogPath(), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Load(nil).Find("qwen3.5-9b") == nil {
		t.Error("corrupt override should fall back to embedded")
	}
}

func TestCatalogLoads(t *testing.T) {
	c := Load(nil)
	if len(c.Models) < 15 {
		t.Fatalf("too few models: %d", len(c.Models))
	}
	if c.Find("qwen3.5-9b") == nil {
		t.Fatal("alias qwen3.5-9b not found")
	}
	for _, m := range c.Models {
		if m.Alias == "" || m.Repo == "" || m.File == "" || m.Tier == "" {
			t.Fatalf("incomplete catalog entry: %+v", m)
		}
	}
	// every tier referenced by a model must have a label
	for _, m := range c.Models {
		if _, ok := c.Tiers[m.Tier]; !ok {
			t.Errorf("model %s has tier %q with no label", m.Alias, m.Tier)
		}
	}
}

func TestVramTier(t *testing.T) {
	cases := map[int]string{2000: "nano", 7000: "small", 16000: "mid", 24000: "large", 70000: "xl"}
	for mb, want := range cases {
		if got := VramTier(mb); got != want {
			t.Errorf("VramTier(%d) = %s, want %s", mb, got, want)
		}
	}
}

func TestMoEDefaultsForMidAndLarge(t *testing.T) {
	c := Load(nil)
	// Speed-first: tiers that can fit a strong MoE coder must default to it.
	for tier, want := range map[string]string{"mid": "qwen3.6-35b", "large": "qwen3.6-35b-q4"} {
		ms := c.ByTier(tier)
		got := "(none)"
		if len(ms) > 0 {
			got = ms[0].Alias
		}
		if got != want {
			t.Errorf("tier %q default = %q, want MoE %q", tier, got, want)
		}
	}
}

func TestDraftFor(t *testing.T) {
	c := Load(nil)
	// Dense small coders -> the shared tiny Qwen3.5 draft (same tokenizer family).
	for _, target := range []string{"qwen3.5-9b", "ornith-9b"} {
		if d := c.DraftFor(c.Find(target)); d == nil || d.Alias != "qwen3.5-0.8b" {
			t.Errorf("%s draft = %v, want qwen3.5-0.8b", target, d)
		}
	}
	// MoE -> no draft (speculative decoding is net-negative on MoE; MTP handles it).
	if d := c.DraftFor(c.Find("qwen3.6-35b")); d != nil {
		t.Errorf("MoE qwen3.6-35b should have no draft, got %q", d.Alias)
	}
	// Referential integrity: every declared draft must resolve to a real entry.
	for _, m := range c.Models {
		if m.Draft != "" && c.Find(m.Draft) == nil {
			t.Errorf("model %s references missing draft %q", m.Alias, m.Draft)
		}
	}
	if c.DraftFor(nil) != nil {
		t.Error("DraftFor(nil) should be nil")
	}
}

func TestMTPVariants(t *testing.T) {
	c := Load(nil)
	// Standard Qwen3.5/3.6 models with a separate MTP repo point at their MTP
	// variant (the dense 27B line moved to Qwen3.8, whose heads are baked in).
	for std, want := range map[string]string{
		"qwen3.6-35b":    "qwen3.6-35b-mtp",
		"qwen3.6-35b-q4": "qwen3.6-35b-q4-mtp",
		"qwen3.6-35b-q5": "qwen3.6-35b-q5-mtp",
		"qwen3.5-9b":     "qwen3.5-9b-mtp",
	} {
		m := c.Find(std)
		if m == nil || m.Mtp != want {
			t.Errorf("%s.Mtp = %q, want %q", std, mtpOf(m), want)
		}
		v := c.Find(want)
		if v == nil {
			t.Fatalf("MTP variant %q missing from catalogue", want)
		}
		// The MTP variant saves under a distinct, MTP-tagged local name (no collision
		// with the standard model, and filename-detectable at launch).
		if v.Save == "" || v.LocalFile() != v.Save {
			t.Errorf("%s should have a distinct save name, got %q", want, v.Save)
		}
		if v.LocalFile() == m.LocalFile() {
			t.Errorf("%s local name collides with standard %s (%s)", want, std, v.LocalFile())
		}
	}
	// Models without a save name fall back to File.
	if m := c.Find("gemma4-12b"); m == nil || m.LocalFile() != m.File {
		t.Errorf("standard model LocalFile should equal File")
	}
}

func mtpOf(m *Model) string {
	if m == nil {
		return "(nil)"
	}
	return m.Mtp
}

// Gemma 4 ships MTP heads as a separate file in the same repo; every Gemma 4
// entry must reference one so the download flow can offer it.
func TestGemmaMTPHeads(t *testing.T) {
	c := Load(nil)
	n := 0
	for _, m := range c.Models {
		if !strings.Contains(m.Repo, "gemma-4") {
			continue
		}
		n++
		if m.MtpHead == "" {
			t.Errorf("%s: gemma-4 entry without mtp_head", m.Alias)
		} else if !strings.HasSuffix(m.MtpHead, "-MTP.gguf") {
			t.Errorf("%s: mtp_head %q should end in -MTP.gguf", m.Alias, m.MtpHead)
		}
	}
	if n < 6 {
		t.Errorf("expected at least 6 gemma-4 entries, found %d", n)
	}
}

func TestCustomModelMerge(t *testing.T) {
	c := Load([]config.CustomModel{{Alias: "my-test-model", Repo: "u/r", File: "f.gguf", Tier: "nano"}})
	if c.Find("my-test-model") == nil {
		t.Fatal("custom model not merged")
	}
}

// bakedMTPLine names the catalogue lines whose standard quants carry the MTP head
// in-file (GGUF nextn_predict_layers=1): Qwen3.8-27B, its Swift 1.5 post-train
// (same files, verified on the Q3_K_M / Q4_K_M headers) and Ornith-1.5. Both
// baked-MTP tests derive their expectations from this one list.
func bakedMTPLine(alias string) bool {
	return strings.HasPrefix(alias, "qwen3.8-27b") || strings.HasPrefix(alias, "swift-1.5-27b") || strings.HasPrefix(alias, "ornith-1.5-") ||
		strings.HasPrefix(alias, "qwen4-")
}

// Qwen3.8, Swift 1.5, Ornith-1.5 and Qwen 4 bake the MTP head into every standard quant (GGUF
// metadata nextn_predict_layers=1, verified on the UD-Q3_K_XL / UD-Q4_K_M files; Qwen 4's
// UD-Q4_K_M carries the nextn.* tensors in blk.40, so Unsloth's separate MTP/ heads are
// redundant for it) -- so
// unlike the Qwen3.5/3.6 lines there is NO separate "-MTP" variant, no `mtp`
// cross-link, and the local filename must NOT carry an MTP tag (detection is
// metadata-first at launch). Guards a future contributor from "fixing" it back
// into the variant pattern.
func TestBakedMTPEntries(t *testing.T) {
	c := Load(nil)
	n := 0
	for _, m := range c.Models {
		baked := bakedMTPLine(m.Alias)
		if !baked {
			continue
		}
		n++
		if m.Mtp != "" || m.Save != "" || strings.Contains(strings.ToLower(m.LocalFile()), "mtp") {
			t.Errorf("%s: baked-MTP model must be a standard entry (mtp=%q save=%q)", m.Alias, m.Mtp, m.Save)
		}
		if m.Tier == "mtp" {
			t.Errorf("%s: baked-MTP model belongs in a memory tier, not the mtp tier", m.Alias)
		}
		if m.MmprojSave == "" || !strings.HasSuffix(m.MmprojSave, "-mmproj.gguf") {
			t.Errorf("%s: projector must use the family-prefix save name, got %q", m.Alias, m.MmprojSave)
		}
	}
	if n < 10 {
		t.Errorf("expected at least 10 baked-MTP rungs (qwen3.8 + swift-1.5 + ornith-1.5 + qwen4), found %d", n)
	}
}

// Muse Glimmer ships a DFlash drafter head and a projector in its own repo;
// every entry must carry both triples (all-or-nothing, family-prefix saves)
// so the download flow offers the head and launch pairing finds it.
func TestMuseGlimmerHeads(t *testing.T) {
	c := Load(nil)
	n := 0
	for _, m := range c.Models {
		if !strings.Contains(m.Repo, "Muse-Glimmer") {
			continue
		}
		n++
		if m.DflashRepo == "" || m.DflashFile == "" || m.DflashSave != "Muse-Glimmer-30B-DFlash.gguf" {
			t.Errorf("%s: incomplete DFlash triple (%q %q %q)", m.Alias, m.DflashRepo, m.DflashFile, m.DflashSave)
		}
		if m.MmprojSave != "Muse-Glimmer-30B-mmproj.gguf" {
			t.Errorf("%s: projector save %q must use the family prefix", m.Alias, m.MmprojSave)
		}
		if !strings.HasPrefix(m.File, "Muse-Glimmer-30B") {
			t.Errorf("%s: file %q must start with the family prefix for head pairing", m.Alias, m.File)
		}
	}
	if n < 2 {
		t.Errorf("expected at least 2 Muse Glimmer rungs, found %d", n)
	}
}

// Granite 4.2 is text-only with its own tokenizer: no projector, no draft.
func TestGraniteEntries(t *testing.T) {
	c := Load(nil)
	want := map[string]string{"granite4.2-3b": "nano", "granite4.2-8b": "small"}
	for alias, tier := range want {
		m := c.Find(alias)
		if m == nil {
			t.Fatalf("%s missing", alias)
		}
		if m.Tier != tier {
			t.Errorf("%s tier = %q, want %q", alias, m.Tier, tier)
		}
		if m.Draft != "" || m.MmprojRepo != "" || m.DflashRepo != "" {
			t.Errorf("%s: text-only own-tokenizer model must not declare draft/projector/dflash", alias)
		}
	}
}

// Every entry that can run MTP in any form (the *-mtp tier, a baked head, a Gemma
// head file) carries the vision trap -- HasMTP is what the listings badge with
// MTPVisionBadge, so it must cover exactly those entries and no others.
func TestHasMTPCoversEveryMTPSurface(t *testing.T) {
	c := Load(nil)
	n := 0
	for i := range c.Models {
		m := &c.Models[i]
		baked := bakedMTPLine(m.Alias)
		if baked && !m.MtpBaked {
			t.Errorf("%s: baked-MTP model must set mtp_baked (listings can't read GGUF metadata before download)", m.Alias)
		}
		if m.MtpBaked && !baked {
			t.Errorf("%s: mtp_baked set on a model that isn't a known baked-MTP line", m.Alias)
		}
		want := m.Tier == "mtp" || m.MtpHead != "" || m.MtpBaked
		if got := m.HasMTP(); got != want {
			t.Errorf("%s: HasMTP() = %v, want %v (tier=%q mtp_head=%q mtp_baked=%v)", m.Alias, got, want, m.Tier, m.MtpHead, m.MtpBaked)
		}
		if want {
			n++
		}
	}
	if n < 10 {
		t.Fatalf("only %d MTP-capable entries found - the catalogue has the mtp tier, Qwen3.8/Swift-1.5/Ornith-1.5 and every Gemma 4 model", n)
	}
	if !strings.Contains(MTPVisionWarning, "NO VISION") || !strings.Contains(MTPVisionBadge, "no vision") {
		t.Fatalf("the warning text must lead with the trap: %q / %q", MTPVisionWarning, MTPVisionBadge)
	}
}

// A split entry downloads as ONE joined file named <stem>.gguf, so that must
// be its LocalFile() -- otherwise every launch/ls/remove lookup would look for
// the part-1 path and miss the joined file.
func TestSplitEntriesLocalFileIsJoinedName(t *testing.T) {
	n := 0
	for _, m := range Load(nil).Models {
		base := m.File[strings.LastIndex(m.File, "/")+1:]
		sm := splitPart1.FindStringSubmatch(base)
		if sm == nil {
			continue
		}
		n++
		if want := sm[1] + ".gguf"; m.LocalFile() != want {
			t.Errorf("%s: split entry's local file must be the joined %q, is %q", m.Alias, want, m.LocalFile())
		}
	}
	if n == 0 {
		t.Error("expected at least one split entry (qwen4-35b-q4)")
	}
}

// Qwen 4 needs the b12969+ engine (the "model: qwen4" merge), carries its MTP
// layer inside the model file (blk.40 nextn.* -- no separate head download),
// pairs its projector by family prefix, and resolves from its on-disk name
// (launch paths hold a path, not an alias).
func TestQwen4Entry(t *testing.T) {
	c := Load(nil)
	m := c.Find("qwen4-35b-q4")
	if m == nil {
		t.Fatal("qwen4-35b-q4 missing")
	}
	if m.MinEngine != 12969 {
		t.Errorf("min_engine = %d, want 12969", m.MinEngine)
	}
	if !m.MtpBaked || m.MtpHead != "" {
		t.Errorf("Qwen 4's MTP layer is baked into the model file: mtp_baked=%v mtp_head=%q", m.MtpBaked, m.MtpHead)
	}
	if !strings.HasPrefix(m.LocalFile(), strings.TrimSuffix(m.MmprojSave, "-mmproj.gguf")+"-") {
		t.Errorf("projector %q does not pair with %q", m.MmprojSave, m.LocalFile())
	}
	if got := c.FindByFile("qwen4-35b-a3b-ud-q4_k_m.gguf"); got == nil || got.Alias != m.Alias {
		t.Errorf("FindByFile (case-insensitive) = %v", got)
	}
	if c.FindByFile("not-a-model.gguf") != nil {
		t.Error("FindByFile must miss unknown files")
	}
}

// A [[custom_models]] split entry has no save name: its local name is still
// the joined <stem>.gguf the download produces, never the part-1 path.
func TestCustomSplitModelLocalFile(t *testing.T) {
	m := Model{Alias: "x", File: "q/Tiny-4B-Q4_K_M-00001-of-00002.gguf"}
	if got := m.LocalFile(); got != "Tiny-4B-Q4_K_M.gguf" {
		t.Errorf("LocalFile = %q, want Tiny-4B-Q4_K_M.gguf", got)
	}
	plain := Model{Alias: "y", File: "Qwen3.5-4B-Q4_K_M.gguf"}
	if got := plain.LocalFile(); got != "Qwen3.5-4B-Q4_K_M.gguf" {
		t.Errorf("plain LocalFile = %q", got)
	}
}
