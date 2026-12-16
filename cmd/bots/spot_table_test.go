package main

import (
	"io"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSpotTableFlags checks -spot-table and -spot-table-death-hours on swarm
// and ui (#1111): off by default with the default price, a price of zero or
// more is taken, a negative one, an infinite one and NaN are refused, and the
// table exists only when the flag is on.
func TestSpotTableFlags(t *testing.T) {
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}
	ui := []string{"-secret-file", "s"}
	for _, tt := range []struct {
		name    string
		args    []string
		want    spotTableFlags
		wantErr bool
	}{
		{"default", nil, spotTableFlags{deathHours: botclient.DefaultDeathHours}, false},
		{"on", []string{"-spot-table"}, spotTableFlags{on: true, deathHours: botclient.DefaultDeathHours}, false},
		{"priced", []string{"-spot-table", "-spot-table-death-hours", "0.5"}, spotTableFlags{on: true, deathHours: 0.5}, false},
		{"gather only", []string{"-spot-table", "-spot-table-death-hours", "0"}, spotTableFlags{on: true}, false},
		{"negative", []string{"-spot-table-death-hours", "-1"}, spotTableFlags{}, true},
		{"infinite", []string{"-spot-table-death-hours", "Inf"}, spotTableFlags{}, true},
		{"NaN", []string{"-spot-table-death-hours", "NaN"}, spotTableFlags{}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			so, err := parseSwarmFlags(append(swarm, tt.args...), io.Discard)
			if (err != nil) != tt.wantErr || (!tt.wantErr && so.spotTable != tt.want) {
				t.Errorf("swarm: %+v, err = %v; want %+v, error %v", so.spotTable, err, tt.want, tt.wantErr)
			}
			uo, err := parseUIFlags(append(ui, tt.args...), io.Discard)
			if (err != nil) != tt.wantErr || (!tt.wantErr && uo.spotTable != tt.want) {
				t.Errorf("ui: %+v, err = %v; want %+v, error %v", uo.spotTable, err, tt.want, tt.wantErr)
			}
			if !tt.wantErr && (tt.want.table() != nil) != tt.want.on {
				t.Errorf("table() = %v with the flag %v", tt.want.table(), tt.want.on)
			}
		})
	}
}
