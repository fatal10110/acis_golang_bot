package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLogShoreVerdicts logs one line per verdict, once: the spot, whether it
// is kept, its in-band dry share, the height of its dry ground against its
// spawn band and the reason it is dropped (#1306). No verdict logs nothing.
func TestLogShoreVerdicts(t *testing.T) {
	for _, tt := range []struct {
		name string
		vs   []botclient.ShoreVerdict
		want []string // a substring of each line
	}{
		{"none", nil, nil},
		{"kept and dropped", []botclient.ShoreVerdict{
			{Maker: "kept01", Kept: true, Share: 1, Dry: 181, DryLow: -9336, DryHigh: -8816, HasDry: true, MinZ: -9378, MaxZ: -9128},
			{Maker: "high01", Share: 0, Wet: 204, DryLow: 232, DryHigh: 480, HasDry: true, MinZ: -4300, MaxZ: -3700, Reason: "no dry ground on its height band within reach of its centre"},
			{Maker: "nodry01", Share: 0, Wet: 90, MinZ: -50, MaxZ: 50, Reason: "no dry ground on its height band within reach of its centre"},
		}, []string{
			`spot=kept01 kept=true dry_share=1.000 dry=181 wet=0 dry_z_low=-9336 dry_z_high=-8816 band_min_z=-9378 band_max_z=-9128 reason=""`,
			`spot=high01 kept=false dry_share=0.000 dry=0 wet=204 dry_z_low=232 dry_z_high=480 band_min_z=-4300 band_max_z=-3700 reason="no dry ground on its height band within reach of its centre"`,
			`spot=nodry01 kept=false dry_share=0.000 dry=0 wet=90 band_min_z=-50 band_max_z=50 reason="no dry ground on its height band within reach of its centre"`,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logShoreVerdicts(slog.New(slog.NewTextHandler(&buf, nil)), tt.vs)
			lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
			if len(tt.want) == 0 {
				if buf.Len() != 0 {
					t.Fatalf("logged %q, want nothing", buf.String())
				}
				return
			}
			if len(lines) != len(tt.want) {
				t.Fatalf("%d lines, want %d: %q", len(lines), len(tt.want), buf.String())
			}
			for i, w := range tt.want {
				if !strings.Contains(lines[i], "msg=\"shore spot\"") || !strings.Contains(lines[i], w) {
					t.Errorf("line %d = %q, want it to hold %q", i, lines[i], w)
				}
			}
		})
	}
}
