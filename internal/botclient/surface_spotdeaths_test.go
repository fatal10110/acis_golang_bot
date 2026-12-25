package botclient

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var fleetT0 = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

func fleetRegistry(makers ...string) *SpotRegistry {
	spots := make([]datapack.Spot, len(makers))
	for i, m := range makers {
		spots[i] = datapack.Spot{Maker: m, MaximumNPCs: 3}
	}
	return NewSpotRegistry(spots, 1)
}

// feedFleet writes deaths deaths of distinct bots (bots of them, round robin) and
// stays stays with kills kills in all, every one a minute after the last, at level.
func feedFleet(r *SpotRegistry, spot int, level int32, deaths, bots, stays, kills int) time.Time {
	now := fleetT0
	for i := range deaths {
		r.NoteDeath(spot, level, int32(1+i%bots), 16019, false, now)
		now = now.Add(time.Minute)
	}
	for i := range stays {
		k := 0
		if i == 0 {
			k = kills
		}
		r.NoteStay(spot, level, int32(1+i), k, now)
		now = now.Add(time.Minute)
	}
	return now
}

// TestFleetBar holds the rule's thresholds: the deaths of several bots for next to
// no kills bar a spot, and each term of the rule keeps a spot open when it fails.
func TestFleetBar(t *testing.T) {
	for _, tt := range []struct {
		name                       string
		deaths, bots, stays, kills int
		barred                     bool
	}{
		{"the azit spots", 20, 10, 20, 1, true},
		{"just enough", FleetMinDeaths, FleetMinBots, FleetMinStays, 1, true},
		{"a kill over the ratio", FleetMinDeaths, FleetMinBots, FleetMinStays, 2, false},
		{"one death short", FleetMinDeaths - 1, FleetMinBots, FleetMinStays, 0, false},
		{"one bot short", FleetMinDeaths, FleetMinBots - 1, FleetMinStays, 0, false},
		{"no stay reported, so no kills known", FleetMinDeaths, FleetMinBots, 0, 0, false},
		{"a stay short", FleetMinDeaths, FleetMinBots, FleetMinStays - 1, 0, false},
		{"kills over the ratio: a hard spot that earns", FleetMinDeaths, FleetMinBots, FleetMinStays, 3, false},
		{"a heavy spot that earns (152 deaths, 1161 kills)", 152, 50, 188, 1161, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fleetRegistry("azit")
			now := feedFleet(r, 0, 70, tt.deaths, tt.bots, tt.stays, tt.kills)
			v := r.FleetBar(&r.spots[0], 70, false, now)
			if v.Barred != tt.barred || v.Probe {
				t.Errorf("FleetBar = %+v, want barred %v", v, tt.barred)
			}
			if v.Killer != 0 && v.Killer != 16019 {
				t.Errorf("killer = %d, want 16019", v.Killer)
			}
		})
	}
}

// TestFleetBarLevels holds the level rule: only the events of bots within FleetBand
// levels of the asking bot count, so the deaths of the level 67s bar the 67s and not
// the 76s, which a spot good for them may suit.
func TestFleetBarLevels(t *testing.T) {
	for _, tt := range []struct {
		asker  int32
		barred bool
	}{{67, true}, {70, true}, {72, true}, {73, false}, {76, false}, {40, false}, {62, true}, {61, false}} {
		r := fleetRegistry("azit")
		now := feedFleet(r, 0, 67, 12, 6, FleetMinStays, 0)
		if got := r.FleetBar(&r.spots[0], tt.asker, false, now).Barred; got != tt.barred {
			t.Errorf("a level %d bot is barred = %v, want %v after the deaths of level 67s", tt.asker, got, tt.barred)
		}
	}
}

// TestFleetBarExpires holds the window: the evidence ages out of it, a bar
// lapses into the probe (one claim at a time) and then opens.
func TestFleetBarExpires(t *testing.T) {
	r := fleetRegistry("azit")
	// 12 deaths over 11 minutes, the stays after.
	end := feedFleet(r, 0, 70, 12, 6, FleetMinStays, 0)
	sp := &r.spots[0]
	if !r.FleetBar(sp, 70, false, end).Barred {
		t.Fatal("not barred with the evidence in")
	}
	// The first deaths age out: nine are left, under a bar's ten, and the spot is
	// let in to a probe.
	later := fleetT0.Add(FleetWindow + 2*time.Minute) // deaths 0..2 aged
	if v := r.FleetBar(sp, 70, false, later); v.Barred {
		t.Errorf("barred at %v with %d deaths left: the bar should have lapsed", later.Sub(fleetT0), v.Deaths)
	}
	// Nothing left.
	if v := r.FleetBar(sp, 70, false, fleetT0.Add(FleetWindow+30*time.Minute)); v.Barred || v.Deaths != 0 || v.Stays != 0 {
		t.Errorf("FleetBar after the window = %+v, want an empty record", v)
	}
	// The record holds only what is in the window, whatever the ring holds.
	r2 := fleetRegistry("azit")
	feedFleet(r2, 0, 70, 12, 6, FleetMinStays, 0)
	if v := r2.FleetBar(&r2.spots[0], 70, false, fleetT0.Add(-time.Hour)); v.Deaths != 0 {
		t.Errorf("events of the future counted: %+v", v)
	}
}

// TestFleetProbe holds the retry: a spot whose evidence has half of a bar's is
// tried again by few, one claim at a time, and a bot's own claim is never taken
// from it.
func TestFleetProbe(t *testing.T) {
	r := fleetRegistry("azit")
	now := feedFleet(r, 0, 70, fleetProbeDeaths, 3, FleetMinStays, 0)
	sp := &r.spots[0]
	if v := r.FleetBar(sp, 70, false, now); v.Barred || v.Deaths != fleetProbeDeaths {
		t.Fatalf("with nobody holding it the probe is let in: %+v", v)
	}
	r.ClaimN([]int{0}, 1)
	if v := r.FleetBar(sp, 70, false, now); !v.Barred || !v.Probe {
		t.Errorf("a second bot while one holds it: %+v, want barred as the probe", v)
	}
	if v := r.FleetBar(sp, 70, true, now); v.Barred {
		t.Errorf("the holder itself: %+v, want its claim kept", v)
	}
	r.LeaveBesideN(0, 1)
	r.ReleaseN(0, 1)
	if v := r.FleetBar(sp, 70, false, now); v.Barred {
		t.Errorf("after the probe left: %+v, want open again", v)
	}
	// The probe's own deaths bring the tally to a bar's again: five more here (a probe at five deaths needs them; one at nine, one).
	r.NoteDeath(0, 70, 99, 16019, false, now)
	for i := range FleetMinDeaths - fleetProbeDeaths - 1 {
		r.NoteDeath(0, 70, int32(100+i), 16019, false, now.Add(time.Second))
	}
	if v := r.FleetBar(sp, 70, false, now.Add(2*time.Second)); !v.Barred || v.Probe {
		t.Errorf("a bar again after the probe's deaths: %+v", v)
	}
}

// TestFleetPartyWipe holds that a party's wipe is one event: the deaths of its
// members within FleetWipe of the first are the same.
func TestFleetPartyWipe(t *testing.T) {
	r := fleetRegistry("azit")
	for i := range 9 {
		r.NoteDeath(0, 70, int32(i+1), 16019, true, fleetT0.Add(time.Duration(i)*time.Second))
	}
	if v := r.FleetBar(&r.spots[0], 70, false, fleetT0.Add(time.Minute)); v.Deaths != 1 || v.Bots != 1 {
		t.Errorf("a wipe of nine = %+v, want one event of one bot", v)
	}
	// The next wipe, a minute later, is another; a solo death within a wipe is its own.
	r.NoteDeath(0, 70, 20, 16019, true, fleetT0.Add(time.Minute))
	r.NoteDeath(0, 70, 21, 16019, false, fleetT0.Add(time.Minute))
	if v := r.FleetBar(&r.spots[0], 70, false, fleetT0.Add(2*time.Minute)); v.Deaths != 3 || v.Bots != 3 {
		t.Errorf("a second wipe and a solo death = %+v, want 3 events of 3 bots", v)
	}
}

// TestFleetBounded holds the record to a ring a spot and a ledger a spot of the
// registry: a flood of events and indexes out of it grow nothing.
func TestFleetBounded(t *testing.T) {
	r := fleetRegistry("a", "b")
	for i := range 10000 {
		r.NoteDeath(i%2, 70, int32(i), 1, false, fleetT0.Add(time.Duration(i)*time.Second))
		r.NoteStay(i%2, 70, int32(i), 1, fleetT0.Add(time.Duration(i)*time.Second))
	}
	r.NoteDeath(-1, 70, 1, 1, false, fleetT0)
	r.NoteDeath(2, 70, 1, 1, false, fleetT0)
	r.NoteStay(2, 70, 1, 1, fleetT0)
	r.NoteStay(-1, 70, 1, 1, fleetT0)
	if n := len(r.fleet.ledgers); n != 2 {
		t.Errorf("%d ledgers for 2 spots", n)
	}
	now := fleetT0.Add(10000 * time.Second)
	for i := range r.spots {
		if v := r.FleetBar(&r.spots[i], 70, false, now); v.Deaths+v.Stays > fleetRing {
			t.Errorf("spot %d holds %d events, want at most %d", i, v.Deaths+v.Stays, fleetRing)
		}
	}
	var nilSpot *datapack.Spot
	if v := r.FleetBar(nilSpot, 70, false, now); v.Barred {
		t.Error("a nil spot is barred")
	}
	if v := r.FleetBar(&datapack.Spot{Maker: "other"}, 70, false, now); v.Barred {
		t.Error("a spot of no record is barred")
	}
}

// TestFleetNoted holds the once-a-spot lines.
func TestFleetNoted(t *testing.T) {
	r := fleetRegistry("a")
	for _, tt := range []struct {
		maker, kind string
		want        bool
	}{{"a", "pick", true}, {"a", "pick", false}, {"a", "demand", true}, {"b", "pick", true}, {"a", "demand", false}} {
		if got := r.FleetNoted(tt.maker, tt.kind); got != tt.want {
			t.Errorf("FleetNoted(%s, %s) = %v, want %v", tt.maker, tt.kind, got, tt.want)
		}
	}
}

// TestFleetConcurrent writes and reads the record from many bots at once: the
// registry's lock is the contract (the unit tier runs it under -race in CI).
func TestFleetConcurrent(t *testing.T) {
	r := fleetRegistry("a", "b", "c")
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 300 {
				now := fleetT0.Add(time.Duration(i) * time.Second)
				r.NoteDeath(i%3, 70, int32(g), 1, g%2 == 0, now)
				r.NoteStay(i%3, 70, int32(g), i%4, now)
				r.FleetBar(&r.spots[i%3], 70, i%5 == 0, now)
				r.FleetNoted(fmt.Sprint(i%3), "pick")
			}
		}()
	}
	wg.Wait()
	if n := len(r.fleet.ledgers); n != 3 {
		t.Errorf("%d ledgers for 3 spots", n)
	}
}
