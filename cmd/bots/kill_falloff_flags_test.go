package main

import (
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestKillFalloffFlags (#1039): -kill-falloff-gap and -kill-falloff-factor
// parse on `bots ui` and `bots swarm`, default to the server's stock 5 and
// 5/6 to the last bit, and a gap below 0 or a factor outside (0, 1] is
// refused with its flag named, as the server's loader refuses it.
func TestKillFalloffFlags(t *testing.T) {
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
		name    string
		args    []string
		want    botclient.KillFalloff
		wantErr string
	}{
		{"default", nil, botclient.KillFalloff{Gap: 5, Factor: 0.8333333333333334}, ""},
		{"no falloff", []string{"-kill-falloff-factor", "1"}, botclient.KillFalloff{Gap: 5, Factor: 1}, ""},
		{"gap 0", []string{"-kill-falloff-gap", "0", "-kill-falloff-factor", "0.5"}, botclient.KillFalloff{Gap: 0, Factor: 0.5}, ""},
		{"gap -1", []string{"-kill-falloff-gap", "-1"}, botclient.KillFalloff{}, "-kill-falloff-gap"},
		{"factor 0", []string{"-kill-falloff-factor", "0"}, botclient.KillFalloff{}, "-kill-falloff-factor"},
		{"factor over 1", []string{"-kill-falloff-factor", "1.5"}, botclient.KillFalloff{}, "-kill-falloff-factor"},
		{"factor NaN", []string{"-kill-falloff-factor", "NaN"}, botclient.KillFalloff{}, "-kill-falloff-factor"},
		{"factor not a number", []string{"-kill-falloff-factor", "5/6"}, botclient.KillFalloff{}, "-kill-falloff-factor"},
	}
	for cmd, p := range parsers {
		for _, tt := range tests {
			t.Run(cmd+" "+tt.name, func(t *testing.T) {
				o, err := p.parse(append(append([]string{}, p.base...), tt.args...))
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("err = %v, want %q", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := o.killFalloff(); got != tt.want {
					t.Fatalf("falloff %+v, want %+v", got, tt.want)
				}
			})
		}
	}
}

// TestUIKillFalloffSetting (#1039): the flags seed their panel settings, a
// saved value wins over its flag for the start, and the live settings set
// the spot registry's falloff, the one a wide party's leader prices its
// next spot pick by.
func TestUIKillFalloffSetting(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-kill-falloff-gap", "7"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !o.explicit["kill-falloff-gap"] {
		t.Fatalf("explicit %v, want -kill-falloff-gap", o.explicit)
	}
	s := o.flagSettings()
	if *s.KillFalloffGap != 7 || *s.KillFalloffFactor != 5.0/6.0 {
		t.Fatalf("flag settings gap %d factor %v, want 7 and 5/6", *s.KillFalloffGap, *s.KillFalloffFactor)
	}
	s = s.Merge(botregistry.Settings{KillFalloffFactor: new(1.0)})
	o.useSettings(s)
	if got := o.party.killFalloff(); got != (botclient.KillFalloff{Gap: 7, Factor: 1}) {
		t.Fatalf("start falloff %+v, want gap 7 and the saved factor 1", got)
	}

	auth := botclient.NewAuthority(botclient.AuthorityConfig{Clock: botclient.SystemClock{}})
	spots := botclient.NewSpotRegistry(nil, 1)
	live := &liveSettings{auth: auth, spots: spots, ads: botclient.NewAdBoard(o.store.adRegionGap, o.store.adsPerHour)}
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
	if got := spots.KillFalloff(); got != (botclient.KillFalloff{Gap: 7, Factor: 1}) {
		t.Fatalf("registry falloff %+v, want the start's", got)
	}
	s.KillFalloffGap, s.KillFalloffFactor = new(int64(2)), new(0.5)
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
	if got := spots.KillFalloff(); got != (botclient.KillFalloff{Gap: 2, Factor: 0.5}) {
		t.Fatalf("registry falloff %+v after a change, want gap 2, factor 0.5", got)
	}
	// Without -datapack there is no spot registry: nothing to set.
	live.spots = nil
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
}
