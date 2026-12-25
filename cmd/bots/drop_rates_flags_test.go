package main

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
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

// TestDropRatesReachTheRegistry (#1549): `bots swarm` puts -drop-rate-* on the
// spot registry the bots read at its start.
func TestDropRatesReachTheRegistry(t *testing.T) {
	live := botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}
	p := partyOptions{dropItems: live.Item, dropSpoil: live.Spoil, dropCurrency: live.Currency, falloffFactor: 1, demandWeight: 1}
	reg := botclient.NewSpotRegistry(nil, 1)
	p.applyToSpots(reg)
	if got := reg.DropRates(); got != live {
		t.Errorf("swarm: registry rates %+v, want %+v", got, live)
	}
}

// uiDropRates starts `bots ui` as a start does (flags, the registry's saved
// settings, useSettings) with args and returns the effective settings, the
// options and the live settings on a spot registry.
func uiDropRates(t *testing.T, reg *botregistry.Registry, args ...string) (botregistry.Settings, uiOptions, *liveSettings, *botclient.SpotRegistry) {
	t.Helper()
	o, err := parseUIFlags(append([]string{"-secret-file", "s"}, args...), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	effective := reg.StartSettings(o.flagSettings(), func(f string) bool { return o.explicit[f] }, slog.New(slog.DiscardHandler))
	o.useSettings(effective)
	spots := botclient.NewSpotRegistry(nil, 1)
	l := newLiveSettings(botclient.NewAuthority(botclient.AuthorityConfig{Clock: botclient.SystemClock{}}), shared{spots: spots})
	l.ads = botclient.NewAdBoard(o.store.adRegionGap, o.store.adsPerHour)
	return effective, o, l, spots
}

// TestUIDropRateSettings (#1556): a run's -drop-rate-* flags are the settings
// in effect while the panel saved none (a panel setting never overwrites a flag
// with a stored default of 1), at the start, on every apply of the live
// settings and after a panel change of another setting; a saved rate wins for
// the start and a panel change of one rate moves that rate alone, on the spot.
func TestUIDropRateSettings(t *testing.T) {
	flags := []string{"-drop-rate-items", "100", "-drop-rate-spoil", "1", "-drop-rate-currency", "1000"}
	want := botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}
	reg, err := botregistry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	// Another setting saved: the panel's registry file exists, the rates are not in it.
	online := int64(4)
	if err := reg.SetSettings(botregistry.Settings{MaxOnline: &online}); err != nil {
		t.Fatal(err)
	}
	effective, o, l, spots := uiDropRates(t, reg, flags...)
	if got := (botclient.DropRates{Item: *effective.DropRateItems, Spoil: *effective.DropRateSpoil, Currency: *effective.DropRateCurrency}); got != want {
		t.Fatalf("effective rates %+v, want the flags' %+v", got, want)
	}
	if got := o.party.dropRates(); got != want {
		t.Fatalf("the start's rates %+v, want %+v", got, want)
	}
	for i, patch := range []botregistry.Settings{{}, {}, {MaxOnline: new(int64(9))}, {KillFalloffFactor: new(0.5)}} {
		if err := l.apply(effective.Merge(patch)); err != nil {
			t.Fatal(err)
		}
		if got := spots.DropRates(); got != want {
			t.Errorf("apply %d: registry rates %+v, want %+v", i, got, want)
		}
	}
	// A panel change of the item rate alone.
	patch := botregistry.Settings{DropRateItems: new(2.5)}
	if err := patch.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := l.apply(effective.Merge(patch)); err != nil {
		t.Fatal(err)
	}
	if got, w := spots.DropRates(), (botclient.DropRates{Item: 2.5, Spoil: 1, Currency: 1000}); got != w {
		t.Errorf("after a panel change of the item rate: %+v, want %+v", got, w)
	}
	// Saved by the panel, a rate wins over its flag at the next start, the others keep their flags.
	if err := reg.SetSettings(patch); err != nil {
		t.Fatal(err)
	}
	_, o, l, spots = uiDropRates(t, reg, flags...)
	if err := l.apply(o.flagSettings()); err != nil {
		t.Fatal(err)
	}
	if got, w := spots.DropRates(), (botclient.DropRates{Item: 2.5, Spoil: 1, Currency: 1000}); got != w {
		t.Errorf("restart with a saved item rate: %+v, want %+v", got, w)
	}
	// No flags, nothing saved: the stock rates.
	fresh, err := botregistry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	effective, _, l, spots = uiDropRates(t, fresh)
	if err := l.apply(effective); err != nil {
		t.Fatal(err)
	}
	if got := spots.DropRates(); got != botclient.DefaultDropRates() {
		t.Errorf("no flag, nothing saved: %+v, want the stock rates", got)
	}
}
