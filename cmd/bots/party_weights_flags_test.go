package main

import (
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPartyWeightsFlag: -party-weights parses on `bots ui` and `bots swarm`,
// defaults to botparty.DefaultWeights and reaches the policy each runs; an
// unknown preset or a weight out of bounds is refused (#1008).
func TestPartyWeightsFlag(t *testing.T) {
	parsers := map[string]struct {
		base  []string
		parse func([]string) (partyOptions, error)
	}{
		"ui": {[]string{"-secret-file", "s"}, func(a []string) (partyOptions, error) {
			o, err := parseUIFlags(a, io.Discard)
			return o.party, err
		}},
		"swarm": {[]string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}, func(a []string) (partyOptions, error) {
			o, err := parseSwarmFlags(a, io.Discard)
			return o.party, err
		}},
	}
	tests := []struct {
		name, args, want, wantErr string
	}{
		{name: "default", want: "farmer=1 merchant=1 pvp=1 support=1 workshop=1"},
		{name: "set", args: "farmer=2,support=1 role:healer=3", want: "farmer=2 support=1 role:healer=3"},
		{name: "unknown preset", args: "wizard=1", wantErr: "-party-weights"},
		{name: "past the limit", args: "farmer=101", wantErr: "0 to 100"},
	}
	for cmd, p := range parsers {
		for _, tt := range tests {
			t.Run(cmd+" "+tt.name, func(t *testing.T) {
				args := append([]string{}, p.base...)
				if tt.args != "" {
					args = append(args, "-party-weights", tt.args)
				}
				o, err := p.parse(args)
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("err = %v, want %q", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := o.policy().Weights.String(); got != tt.want {
					t.Fatalf("weights %q, want %q", got, tt.want)
				}
			})
		}
	}
}

// TestUIPartyWeightsSetting: -party-weights seeds its panel setting, and a
// saved value wins over it for the policy the start runs.
func TestUIPartyWeightsSetting(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-party-weights", "farmer=1 support=1"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s := o.flagSettings()
	if *s.PartyWeights != "farmer=1 support=1" {
		t.Fatalf("flag setting %q, want farmer=1 support=1", *s.PartyWeights)
	}
	o.useSettings(s.Merge(botregistry.Settings{PartyWeights: new("workshop=2")}))
	if got := o.party.policy().Weights; got.String() != "workshop=2" || got.Preset[botparty.PresetFarmer] != 0 {
		t.Fatalf("policy weights %v, want the saved workshop=2", got)
	}
}
