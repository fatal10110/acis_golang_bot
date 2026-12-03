package main

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestDemandFlags (DH1, #1054): -demand-weight, -demand-hold and
// -demand-cooldown parse on `bots ui` and `bots swarm`, default to weight
// 1 and an hour each, and a weight outside [0, 100], a hold under a minute
// or a cooldown below 0 is refused with the flags named; -demand-keep (DH6)
// defaults to two hours, 0 to a week.
func TestDemandFlags(t *testing.T) {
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
		want    botclient.DemandSettings
		wantErr bool
	}{
		{name: "default", want: botclient.DemandSettings{Weight: 1, Hold: time.Hour, Cooldown: time.Hour, Keep: 2 * time.Hour}},
		{name: "off", args: []string{"-demand-weight", "0", "-demand-cooldown", "0"}, want: botclient.DemandSettings{Weight: 0, Hold: time.Hour, Keep: 2 * time.Hour}},
		{name: "set", args: []string{"-demand-weight", "2.5", "-demand-hold", "30m", "-demand-cooldown", "2h", "-demand-keep", "0"}, want: botclient.DemandSettings{Weight: 2.5, Hold: 30 * time.Minute, Cooldown: 2 * time.Hour}},
		{name: "keep set", args: []string{"-demand-keep", "45m"}, want: botclient.DemandSettings{Weight: 1, Hold: time.Hour, Cooldown: time.Hour, Keep: 45 * time.Minute}},
		{name: "keep -1m", args: []string{"-demand-keep", "-1m"}, wantErr: true},
		{name: "keep over a week", args: []string{"-demand-keep", "168h1m"}, wantErr: true},
		{name: "weight over 100", args: []string{"-demand-weight", "101"}, wantErr: true},
		{name: "weight NaN", args: []string{"-demand-weight", "NaN"}, wantErr: true},
		{name: "hold under a minute", args: []string{"-demand-hold", "30s"}, wantErr: true},
		{name: "cooldown -1m", args: []string{"-demand-cooldown", "-1m"}, wantErr: true},
		{name: "hold over a week", args: []string{"-demand-hold", "169h"}, wantErr: true},
		{name: "cooldown over a week", args: []string{"-demand-cooldown", "168h1m"}, wantErr: true},
		{name: "hold not whole minutes", args: []string{"-demand-hold", "90s"}, wantErr: true},
		{name: "a week", args: []string{"-demand-hold", "168h", "-demand-cooldown", "168h"}, want: botclient.DemandSettings{Weight: 1, Hold: 168 * time.Hour, Cooldown: 168 * time.Hour, Keep: 2 * time.Hour}},
	}
	for cmd, p := range parsers {
		for _, tt := range tests {
			t.Run(cmd+" "+tt.name, func(t *testing.T) {
				o, err := p.parse(append(append([]string{}, p.base...), tt.args...))
				if tt.wantErr {
					if err == nil || !strings.Contains(err.Error(), "-demand-") {
						t.Fatalf("err = %v, want the demand flags named", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := o.demand(); got != tt.want {
					t.Fatalf("demand %+v, want %+v", got, tt.want)
				}
			})
		}
	}
}

// TestUIDemandSetting (DH1): the flags seed their panel settings in whole
// minutes, a saved value wins over its flag for the start, and the live
// settings set the spot registry's demand settings, the ones the bots read
// at their next spot pick.
func TestUIDemandSetting(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-demand-hold", "90m"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s := o.flagSettings()
	if *s.DemandWeight != 1 || *s.DemandHold != 90 || *s.DemandCooldown != 60 {
		t.Fatalf("flag settings weight %v hold %d cooldown %d, want 1, 90 and 60", *s.DemandWeight, *s.DemandHold, *s.DemandCooldown)
	}
	s = s.Merge(botregistry.Settings{DemandWeight: new(0.5)})
	o.useSettings(s)
	if *s.DemandKeep != 120 {
		t.Fatalf("flag settings keep %d, want 120", *s.DemandKeep)
	}
	want := botclient.DemandSettings{Weight: 0.5, Hold: 90 * time.Minute, Cooldown: time.Hour, Keep: 2 * time.Hour}
	if got := o.party.demand(); got != want {
		t.Fatalf("start demand %+v, want %+v", got, want)
	}
	auth := botclient.NewAuthority(botclient.AuthorityConfig{Clock: botclient.SystemClock{}})
	spots := botclient.NewSpotRegistry(nil, 1)
	live := &liveSettings{auth: auth, spots: spots, ads: botclient.NewAdBoard(o.store.adRegionGap, o.store.adsPerHour)}
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
	if got := spots.Demand(); got != want {
		t.Fatalf("registry demand %+v, want the start's %+v", got, want)
	}
	s.DemandHold, s.DemandCooldown, s.DemandKeep = new(int64(5)), new(int64(0)), new(int64(30))
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
	if got := spots.Demand(); got != (botclient.DemandSettings{Weight: 0.5, Hold: 5 * time.Minute, Keep: 30 * time.Minute}) {
		t.Fatalf("registry demand %+v after a change, want hold 5m, cooldown 0, keep 30m", got)
	}
}
