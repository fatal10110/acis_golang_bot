package main

import (
	"io"
	"math"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSpotDryShareFlag checks -spot-dry-share on swarm and ui (#1306): the
// default is botclient.DefaultSpotDryShare, a share in (0, 1] is taken, and
// zero, a share over one and NaN are refused.
func TestSpotDryShareFlag(t *testing.T) {
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}
	ui := []string{"-secret-file", "s"}
	for _, tt := range []struct {
		name    string
		args    []string
		want    float64
		wantErr bool
	}{
		{"default", nil, botclient.DefaultSpotDryShare, false},
		{"half", []string{"-spot-dry-share", "0.5"}, 0.5, false},
		{"all dry", []string{"-spot-dry-share", "1"}, 1, false},
		{"zero", []string{"-spot-dry-share", "0"}, 0, true},
		{"negative", []string{"-spot-dry-share", "-0.1"}, 0, true},
		{"over one", []string{"-spot-dry-share", "1.5"}, 0, true},
		{"NaN", []string{"-spot-dry-share", "NaN"}, 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			so, err := parseSwarmFlags(append(swarm, tt.args...), io.Discard)
			if (err != nil) != tt.wantErr || (!tt.wantErr && so.spotDryShare != tt.want) {
				t.Errorf("swarm: share %g, err = %v; want %g, error %v", so.spotDryShare, err, tt.want, tt.wantErr)
			}
			uo, err := parseUIFlags(append(ui, tt.args...), io.Discard)
			if (err != nil) != tt.wantErr || (!tt.wantErr && uo.spotDryShare != tt.want) {
				t.Errorf("ui: share %g, err = %v; want %g, error %v", uo.spotDryShare, err, tt.want, tt.wantErr)
			}
		})
	}
	if math.IsNaN(botclient.DefaultSpotDryShare) || validateSpotDryShare(botclient.DefaultSpotDryShare) != nil {
		t.Errorf("the default %g is no valid share", botclient.DefaultSpotDryShare)
	}
}
