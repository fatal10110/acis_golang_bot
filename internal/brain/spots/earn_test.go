package spots

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// toadCands are the value fixture's three spots as candidates, the nearest
// first.
func toadCands() []Cand {
	return []Cand{{I: 0, D: 1000, Line: 1000}, {I: 1, D: 3000, Line: 3000}, {I: 2, D: 5000, Line: 5000}}
}

// TestEarnOrder checks the earning mode's two orders (#527): the rich are the
// spots that earn anything, the best paid first (the gem toads, then the ore
// toads; the spoiled ones pay nothing to a bot that does not spoil), the low
// all of the candidates, the lowest monsters first and then the nearest.
func TestEarnOrder(t *testing.T) {
	for _, tt := range []struct {
		name      string
		set       func(r *rig)
		rich, low []int
	}{
		{"every spot in reach", nil, []int{2, 0}, []int{0, 1, 2}},
		{"the breaker bars the best paid", func(r *rig) {
			r.hooks.DeathsBroke = func(time.Time) bool { return true }
			r.hooks.DeathBars = func(s *datapack.Spot, _ time.Time) bool { return s.Maker == "gem" }
		}, []int{0}, []int{0, 1}},
		{"a breaker not broken bars nothing", func(r *rig) {
			r.hooks.DeathBars = func(*datapack.Spot, time.Time) bool { return true }
		}, []int{2, 0}, []int{0, 1, 2}},
		{"above the level window: not rich, still low", func(r *rig) { r.p.Spots.Above = -2 }, nil, []int{0, 1, 2}},
		{"a pack a death taught it to pass over", func(r *rig) {
			r.spots().visit.pack = packBound{pack: 1, above: -10, until: at(time.Hour)}
		}, nil, []int{0, 1, 2}},
		{"beyond MaxTravel after the near ones", func(r *rig) { r.p.Spots.MaxTravel = 2000 }, []int{2, 0}, []int{0, 1, 2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := valueRig(t)
			r.p.Spots.Above = max(r.p.Spots.Above, 0)
			if tt.set != nil {
				tt.set(r)
			}
			rich, low := r.spots().EarnOrder(toadCands(), at(0))
			if !slices.Equal(rich, tt.rich) || !slices.Equal(low, tt.low) {
				t.Errorf("EarnOrder = %v, %v; want %v, %v", rich, low, tt.rich, tt.low)
			}
		})
	}
}

// TestEarnOrderSpotTable holds the spot table's death rates in the earning
// order (#527, SpotTable.Factors): a spot that killed bots of the bot's level
// and role earns less by 1 / (1 + rate x price), so the gem toads' lead is gone
// where they killed and the ore toads rank first; a table with nothing fed, or
// none, leaves the order.
func TestEarnOrderSpotTable(t *testing.T) {
	for _, tt := range []struct {
		name string
		feed func(t *botclient.SpotTable, r *rig)
		rich []int
	}{
		{"no table", nil, []int{2, 0}},
		{"nothing fed", func(*botclient.SpotTable, *rig) {}, []int{2, 0}},
		{"the gem toads killed", func(t *botclient.SpotTable, r *rig) {
			t.Feed(0, r.w.Self.Level, r.p.Role, 100, 0, at(0))
			t.Feed(2, r.w.Self.Level, r.p.Role, 1, 10, at(0))
		}, []int{0, 2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := valueRig(t)
			r.p.Spots.Above = max(r.p.Spots.Above, 0)
			if tt.feed != nil {
				r.cfg.SpotTable = botclient.NewSpotTable(1000)
				tt.feed(r.cfg.SpotTable, r)
			}
			rich, _ := r.spots().EarnOrder(toadCands(), at(0))
			if !slices.Equal(rich, tt.rich) {
				t.Errorf("EarnOrder rich = %v, want %v", rich, tt.rich)
			}
		})
	}
}

// TestEarnOrderLowestFirst holds the order of the low spots: the lowest
// monsters first, within MaxTravel before beyond it, then the nearest.
func TestEarnOrderLowestFirst(t *testing.T) {
	r := valueRig(t)
	reg := r.cfg.Spots.Spots()
	reg[0].MaxLevel, reg[1].MaxLevel, reg[2].MaxLevel = 9, 4, 4
	r.p.Spots.MaxTravel = 2000
	cands := []Cand{{I: 0, D: 100, Line: 100}, {I: 1, D: 3000, Line: 3000}, {I: 2, D: 500, Line: 500}}
	if got, want := r.spots().LowestFirst(cands), []int{2, 1, 0}; !slices.Equal(got, want) {
		t.Errorf("LowestFirst = %v, want %v: the lower monsters first, the near of them first", got, want)
	}
	reg[1].MaxLevel = 9
	if got, want := r.spots().LowestFirst(cands), []int{2, 0, 1}; !slices.Equal(got, want) {
		t.Errorf("LowestFirst = %v, want %v: ties by the near side of MaxTravel", got, want)
	}
}

// TestEarnRate holds the adena an hour: not ok without a travel map, for a
// spot with no monsters or when the bot cannot last a kill there.
func TestEarnRate(t *testing.T) {
	r := valueRig(t)
	s := unpriced(r.spots())
	if rate, ok := s.EarnRate(s.spotAt(2)); !ok || rate <= 0 {
		t.Fatalf("gem spot rate %v %v, want some", rate, ok)
	}
	if _, ok := s.EarnRate(&datapack.Spot{}); ok {
		t.Error("a spot with no monsters has a rate")
	}
	r.w.Self.PAtkSpd, r.w.Self.PAtk = 0, 0
	if rate, ok := s.EarnRate(s.spotAt(2)); ok {
		t.Errorf("a bot with no attack has rate %v", rate)
	}
	r.cfg.Travel = nil
	if _, ok := s.EarnRate(s.spotAt(2)); ok {
		t.Error("a rate without a travel map")
	}
}

// TestStarter holds the pre-nuke mystic's starter spot (#777): an orc mystic
// has no nuke before 7, so it is pre-nuke until then, and in starter mode
// until the server says it has a death penalty or it holds a spot; a spot fits
// it by the level alone.
func TestStarter(t *testing.T) {
	for _, tt := range []struct {
		name  string
		class int32
		level int32
		role  botclient.Role
		known bool
		held  bool
		pre   bool
		mode  bool
	}{
		{"orc mystic 1", 49, 1, botclient.RoleDamage, true, false, true, true},
		{"orc mystic 6", 49, 6, botclient.RoleDamage, true, false, true, true},
		{"orc mystic 7 has Chill Flame", 49, 7, botclient.RoleDamage, true, false, false, false},
		{"orc mystic, the penalty not known yet", 49, 1, botclient.RoleDamage, false, false, true, false},
		{"orc mystic holding a spot", 49, 1, botclient.RoleDamage, true, true, true, false},
		{"human mystic nukes from 1", 10, 1, botclient.RoleDamage, true, false, false, false},
		{"a fighter melees by its row", 0, 1, botclient.RoleDamage, true, false, false, false},
		{"a bot with no role", 49, 1, botclient.RoleNone, true, false, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := valueRig(t)
			r.w.Self.ClassID, r.w.Self.Level = tt.class, tt.level
			r.p.Role = tt.role
			if tt.known {
				r.w.Apply(botclient.EtcStatusUpdate{}, t0)
			}
			s := r.spots()
			s.visit.held = tt.held
			bd := r.built()
			if got := s.PreNuke(&bd); got != tt.pre {
				t.Errorf("PreNuke = %v, want %v", got, tt.pre)
			}
			if got := s.StarterMode(); got != tt.mode {
				t.Errorf("StarterMode = %v, want %v", got, tt.mode)
			}
		})
	}
}

// TestStarterFits holds the starter spot's gates: the level alone (a spot
// above the bot's band fits none), the Seven Signs and siege gates, a pack a
// death taught it to pass over and the breaker's bar.
func TestStarterFits(t *testing.T) {
	r := valueRig(t)
	r.w.Self.Level = 5
	s := r.spots()
	sp := s.spotAt(0)
	if !s.StarterFits(sp, at(0)) {
		t.Fatal("a spot of the bot's level does not fit by the level alone")
	}
	sp.Event = "signs"
	if s.StarterFits(sp, at(0)) {
		t.Error("a Seven Signs spot fits a bot with no membership")
	}
	r = valueRig(t)
	r.w.Self.Level = 5
	r.hooks.SignsFarms = func(ev string, _ time.Time) bool { return ev == "signs" }
	r.hooks.SiegeBlocks = func(p Point, _ time.Time) bool { return p.X == 3000 }
	s = r.spots()
	s.spotAt(0).Event, s.spotAt(1).Event = "signs", "signs"
	if !s.SpotOpen(s.spotAt(0), at(0)) || s.SpotOpen(s.spotAt(1), at(0)) {
		t.Error("the signs gate opens the member's spot and the siege covers spot 1")
	}
	r.hooks.DeathBars = func(*datapack.Spot, time.Time) bool { return true }
	s.hooks = r.hooks
	if s.StarterFits(s.spotAt(0), at(0)) {
		t.Error("a spot the breaker bars fits")
	}
	r.hooks.DeathBars = nil
	s.hooks = r.hooks
	s.visit.pack = packBound{pack: 1, above: -10, until: at(time.Hour)}
	s.spotAt(2).Aggressive = 5
	if s.StarterFits(s.spotAt(2), at(0)) {
		t.Error("a pack a death taught it to pass over fits")
	}
}
