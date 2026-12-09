package platform

import "testing"

func TestHoldMB(t *testing.T) {
	cases := []struct {
		name string
		hw   Hardware
		want int
	}{
		{"24 GB Mac", Hardware{RAMMB: 24576, GPUVendor: "apple", Unified: true}, 18432},
		{"64 GB Mac", Hardware{RAMMB: 65536, GPUVendor: "apple", Unified: true}, 49152},
		{"16 GB card + 32 GB RAM", Hardware{RAMMB: 32768, GPUVendor: "nvidia", VRAMMB: 16384}, 49152},
		{"CPU only", Hardware{RAMMB: 16384, GPUVendor: "none"}, 16384},
		{"integrated, no dedicated VRAM", Hardware{RAMMB: 16384, GPUVendor: "intel"}, 16384},
		{"RAM unknown", Hardware{GPUVendor: "nvidia", VRAMMB: 16384}, 0},
	}
	for _, c := range cases {
		if got := c.hw.HoldMB(); got != c.want {
			t.Errorf("%s: HoldMB = %d, want %d", c.name, got, c.want)
		}
		if (c.hw.HoldWhy() == "") != (c.want == 0) {
			t.Errorf("%s: HoldWhy must be empty exactly when HoldMB is unknown, got %q", c.name, c.hw.HoldWhy())
		}
	}
}
