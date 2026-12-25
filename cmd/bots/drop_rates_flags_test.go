package main

import (
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDropRateFlags (#1549): -drop-rate-items, -drop-rate-spoil and
// -drop-rate-currency parse on `bots ui` and `bots swarm`, default to 1 each
// (the new brain prices as it did), take the live server's 100, 1 and 1000, and
// a rate below 0, past botclient.DropRateMax or not a number is refused with
// its flags named.
func TestDropRateFlags(t *testing.T) {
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
		want    botclient.DropRates
		wantErr string
	}{
		{"default", nil, botclient.DropRates{Item: 1, Spoil: 1, Currency: 1}, ""},
		{"the live server's", []string{"-drop-rate-items", "100", "-drop-rate-spoil", "1", "-drop-rate-currency", "1000"}, botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}, ""},
		{"a fraction", []string{"-drop-rate-items", "1.5"}, botclient.DropRates{Item: 1.5, Spoil: 1, Currency: 1}, ""},
		{"zero", []string{"-drop-rate-spoil", "0"}, botclient.DropRates{Item: 1, Spoil: 0, Currency: 1}, ""},
		{"negative", []string{"-drop-rate-items", "-1"}, botclient.DropRates{}, "-drop-rate-items"},
		{"NaN", []string{"-drop-rate-currency", "NaN"}, botclient.DropRates{}, "-drop-rate-currency"},
		{"too high", []string{"-drop-rate-spoil", "1e9"}, botclient.DropRates{}, "-drop-rate-spoil"},
		{"not a number", []string{"-drop-rate-items", "x100"}, botclient.DropRates{}, "-drop-rate-items"},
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
				if got := o.dropRates(); got != tt.want {
					t.Fatalf("rates %+v, want %+v", got, tt.want)
				}
			})
		}
	}
}

// TestDropRatesReachTheRegistry (#1549): both commands put -drop-rate-* on the
// spot registry the bots read, `bots swarm` at its start and `bots ui` through
// its live settings, which a panel change of another setting does not reset:
// without it a home run would price at the stock rates and nothing would say so.
func TestDropRatesReachTheRegistry(t *testing.T) {
	live := botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}
	p := partyOptions{dropItems: live.Item, dropSpoil: live.Spoil, dropCurrency: live.Currency, falloffFactor: 1, demandWeight: 1}

	reg := botclient.NewSpotRegistry(nil, 1)
	p.applyToSpots(reg)
	if got := reg.DropRates(); got != live {
		t.Errorf("swarm: registry rates %+v, want %+v", got, live)
	}

	reg = botclient.NewSpotRegistry(nil, 1)
	o, err := parseUIFlags([]string{"-secret-file", "s"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	l := newLiveSettings(botclient.NewAuthority(botclient.AuthorityConfig{Clock: botclient.SystemClock{}}), shared{spots: reg}, p)
	l.ads = botclient.NewAdBoard(o.store.adRegionGap, o.store.adsPerHour)
	if err := l.apply(o.flagSettings()); err != nil {
		t.Fatal(err)
	}
	if got := reg.DropRates(); got != live {
		t.Errorf("ui: registry rates %+v, want %+v", got, live)
	}
	if err := l.apply(o.flagSettings()); err != nil {
		t.Fatal(err)
	}
	if got := reg.DropRates(); got != live {
		t.Errorf("ui: after a second apply %+v, want %+v", got, live)
	}
}
