package spots

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPartyLower holds a party's fallback under its levels (#1373): a leader of
// 40 with a member of 41 and nothing of theirs in reach takes a spot whose
// highest monster is 18 or more levels under it, and never a nearer one. The
// band's spot lies past the wall.
func TestPartyLower(t *testing.T) {
	band := farmSpot("band", 9000, 38, 41)
	deep := farmSpot("deep", 3000, 18, 20)
	edge := farmSpot("edge", 2500, 20, 22)     // 18 under the leader
	near17 := farmSpot("near17", 2000, 21, 23) // 17 under
	near4 := farmSpot("near4", 1500, 34, 36)
	own := farmSpot("own", 3500, 37, 38)
	trip := false
	for _, tt := range []struct {
		name  string
		spots []datapack.Spot
		solo  bool
		setup func(s *Spots)
		want  int // spot held, -1 for none
		lower bool
	}{
		{name: "taken", spots: []datapack.Spot{band, deep}, want: 1, lower: true},
		{name: "18 under is taken", spots: []datapack.Spot{band, edge, near17, near4}, want: 1, lower: true},
		{name: "4 to 17 under is not", spots: []datapack.Spot{band, near17, near4}, want: -1},
		{name: "a spot of its own level comes first", spots: []datapack.Spot{band, deep, own}, want: 2},
		{name: "a solo bot takes the highest under its window", spots: []datapack.Spot{band, deep, near4}, solo: true, want: 2, lower: true},
		{name: "a solo bot with its level's spot full takes none", spots: []datapack.Spot{own, deep}, solo: true, want: -1, setup: func(s *Spots) {
			s.registry().ClaimOverN([]int{0}, 3)
			s.p.Spots.Beside = false
		}},
		{name: "a trip of the pick takes nothing", spots: []datapack.Spot{band, deep}, want: -1, setup: func(s *Spots) {
			s.Hooks().TripActive = func() bool { return trip }
			s.Hooks().PlanTrip = func(walk.NavPoint, time.Time, bool) { trip = true }
		}},
		{name: "a death bar holds", spots: []datapack.Spot{band, deep}, want: -1, setup: func(s *Spots) {
			s.Hooks().DeathBars = func(sp *datapack.Spot, _ time.Time) bool { return sp.Maker == "deep" }
		}},
		{name: "the better exp an hour, not the nearer", spots: []datapack.Spot{band, edge, deep}, want: 2, lower: true, setup: func(s *Spots) {
			s.Hooks().PartyExpRates = func([]Cand, time.Time) map[int]float64 { return map[int]float64{1: 100, 2: 200} }
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			trip = false
			reg := botclient.NewSpotRegistry(tt.spots, 1)
			s := claimer(t, splitNav(t), reg, 40)
			if !tt.solo {
				asLeader(s, 41)
			}
			log := logTo(s)
			if tt.setup != nil {
				tt.setup(s)
			}
			s.pickSpot(at(0))
			f := s.Farm()
			if tt.want < 0 {
				if f.Held || f.Beside {
					t.Fatalf("farms %+v, want nothing\n%s", f, log)
				}
				return
			}
			weight := 2
			if tt.solo {
				weight = 1
			}
			if !f.Held || f.Spot != tt.want || f.Lower != tt.lower || reg.Held(tt.want) != weight {
				t.Fatalf("farms %+v, registry %d, want spot %d lower %v by %d\n%s", f, reg.Held(tt.want), tt.want, tt.lower, weight, log)
			}
			said := strings.Contains(log.String(), "a lower spot taken")
			if said != (tt.lower && !tt.solo) {
				t.Fatalf("a lower spot line %v:\n%s", said, log)
			}
		})
	}
}

// TestPartyLowerLine holds what the claim's line says for a run to be counted by.
func TestPartyLowerLine(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("band", 9000, 38, 41), farmSpot("deep", 3000, 18, 20)}, 1)
	s := leader(t, splitNav(t), reg, 40, 41)
	log := logTo(s)
	s.pickSpot(at(0))
	want := "spot=deep level=40 lo=40 hi=41 spot_level=20 gap=20 places=2"
	if !strings.Contains(log.String(), "level=INFO msg=\"party leader: nothing of its levels to take, a lower spot taken\" "+want) {
		t.Fatalf("no line %q:\n%s", want, log)
	}
}

// TestPartyLowerHeld holds the lower spot a party holds: kept over the next
// picks, left for a spot of its levels, given back when it stops fitting.
func TestPartyLowerHeld(t *testing.T) {
	spots := func() []datapack.Spot {
		out := []datapack.Spot{farmSpot("band", 2000, 38, 41), farmSpot("deep", 3000, 18, 20), farmSpot("deep2", 5000, 18, 20)}
		for i := range out {
			out[i].MaximumNPCs = 9 // room for a party of 3
		}
		return out
	}
	take := func(t *testing.T) (*Spots, *botclient.SpotRegistry) {
		t.Helper()
		reg := botclient.NewSpotRegistry(spots(), 1)
		s := leader(t, splitNav(t), reg, 40, 41)
		// The band's spot is avoided for ten minutes.
		s.visit.avoid.Set(0, at(10*time.Minute))
		s.pickSpot(at(0))
		if f := s.Farm(); f.Spot != 1 || !f.Lower {
			t.Fatalf("farms %+v, want the nearer lower spot", f)
		}
		return s, reg
	}
	t.Run("kept, then left for the band's", func(t *testing.T) {
		s, reg := take(t)
		log := logTo(s)
		if !s.repicks(at(time.Minute)) {
			t.Fatal("no re-pick of a lower spot")
		}
		for i := 1; i <= 3; i++ {
			s.pickSpot(at(time.Duration(i) * time.Minute))
			if f := s.Farm(); !f.Held || f.Spot != 1 || !f.Lower || reg.Held(1) != 2 {
				t.Fatalf("pick %d farms %+v, want the lower spot kept\n%s", i, f, log)
			}
		}
		if strings.Contains(log.String(), "a lower spot taken") {
			t.Fatalf("a kept spot said to be taken:\n%s", log)
		}
		s.pickSpot(at(11 * time.Minute))
		if f := s.Farm(); !f.Held || f.Spot != 0 || f.Lower || reg.Held(1) != 0 {
			t.Fatalf("farms %+v, want the band's spot", f)
		}
	})
	t.Run("barred: another lower one", func(t *testing.T) {
		s, reg := take(t)
		s.Hooks().DeathBars = func(sp *datapack.Spot, _ time.Time) bool { return sp.Maker == "deep" }
		s.pickSpot(at(time.Minute))
		if f := s.Farm(); !f.Held || f.Spot != 2 || !f.Lower || reg.Held(1) != 0 {
			t.Fatalf("farms %+v, want the other lower spot", f)
		}
	})
	t.Run("past its cap: one with room", func(t *testing.T) {
		s, reg := take(t)
		if _, ok := reg.ClaimOverN([]int{1}, 2); !ok {
			t.Fatal("no claim past the cap")
		}
		s.pickSpot(at(time.Minute))
		if f := s.Farm(); !f.Held || f.Spot != 2 || reg.Held(1) != 2 {
			t.Fatalf("farms %+v, registry %d, want the other lower spot", f, reg.Held(1))
		}
	})
	t.Run("4 to 17 under is not kept", func(t *testing.T) {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("band", 9000, 38, 41), farmSpot("near4", 1500, 34, 36)}, 1)
		s := leader(t, splitNav(t), reg, 40, 41)
		if _, ok := reg.ClaimOverN([]int{1}, 2); !ok {
			t.Fatal("no claim")
		}
		s.visit.idx, s.visit.held, s.visit.weight, s.visit.lower = 1, true, 2, true
		s.pickSpot(at(0))
		if f := s.Farm(); f.Held || reg.Held(1) != 0 {
			t.Fatalf("farms %+v, want it given back", f)
		}
	})
}

// TestPartyLowerLowest holds the reading for the party's lowest member: the pack
// model at a band of any width, and the spot's levels against its level, which
// a band with no spot on the map hides (fitBand).
func TestPartyLowerLowest(t *testing.T) {
	t.Run("its pack model, a narrow band", func(t *testing.T) {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("band", 9000, 38, 41), farmSpot("deep", 3000, 18, 20)}, 1)
		s := leader(t, splitNav(t), reg, 40, 39)
		s.Hooks().MemberDie = func(*datapack.Spot, int) (float64, bool) { return 1, true }
		odds := map[*datapack.Spot]spotOdds{}
		for i := range s.registry().Spots() {
			odds[s.spotAt(i)] = spotOdds{margin: 3, kill: 10, die: 100, ok: true}
		}
		s.visit.fights = &fightMemo{now: at(0), odds: odds}
		s.pickSpot(at(0))
		if f := s.Farm(); f.Held {
			t.Fatalf("farms %+v, want nothing: its member dies there", f)
		}
	})
	t.Run("its level, a wide band", func(t *testing.T) {
		// A member of 20: the spot's monsters attack at 21 up.
		deep := farmSpot("deep", 3000, 19, 21)
		deep.Aggressive, deep.AggroLevel = 1, 21
		s := leader(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{deep}, 1), 40, 20)
		s.pickSpot(at(0))
		if f := s.Farm(); f.Held {
			t.Fatalf("farms %+v, want nothing: aggressive above its member", f)
		}
	})
}

// TestPartyLowerAfterTheYields holds that a spot of the party's levels that only a
// yield of the route question or of the fleet bar gives is taken before a lower
// one.
func TestPartyLowerAfterTheYields(t *testing.T) {
	deep := farmSpot("deep", 1000, 1, 2)
	deep.Center.Y = 6500
	t.Run("route", func(t *testing.T) {
		probe := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
		here, ok := probe.walker.Locate(Point{X: 1000, Y: 2000})
		if !ok {
			t.Fatal("off the navigation")
		}
		spots := []datapack.Spot{farmSpot("band", 4500, 18, 22), packSpot("pack", 2750, 2000, 10, 40, here.At.Z), deep}
		s := leader(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20, 21)
		log := logTo(s)
		s.pickSpot(at(0))
		if f := s.Farm(); !f.Held || f.Spot != 0 || !strings.Contains(log.String(), "answer=yielded") {
			t.Fatalf("farms %+v, want the band's spot on its risky walk\n%s", f, log)
		}
	})
	t.Run("fleet bar", func(t *testing.T) {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("band", 2500, 18, 22), deep}, 1)
		deadly(reg, 0)
		s := leader(t, splitNav(t), reg, 20, 21)
		log := logTo(s)
		s.pickSpot(at(0))
		if f := s.Farm(); !f.Held || f.Spot != 0 || !strings.Contains(log.String(), "fleet bar yields") {
			t.Fatalf("farms %+v, want the barred band spot\n%s", f, log)
		}
	})
}

// TestPartyLowerRefused holds the rest of what a lower spot passes: its levels
// against the lowest member, its closing, a pack a death taught the bot and the
// leader's own pack model.
func TestPartyLowerRefused(t *testing.T) {
	covered := packSpot("covered", 3000, 2000, 4, 20, 0)
	covered.MinLevel, covered.MaxLevel = 19, 20
	for _, tt := range []struct {
		name  string
		mate  int32
		spot  datapack.Spot
		setup func(s *Spots)
	}{
		{name: "over its lowest member", mate: 20, spot: farmSpot("deep", 3000, 21, 23)},
		{name: "closed", mate: 41, spot: farmSpot("deep", 3000, 18, 20), setup: func(s *Spots) {
			s.Hooks().SiegeBlocks = func(Point, time.Time) bool { return true }
		}},
		{name: "a learned pack", mate: 41, spot: covered, setup: func(s *Spots) {
			s.visit.pack = packBound{pack: 1, above: -100, until: at(time.Hour)}
		}},
		{name: "the leader's pack model", mate: 41, spot: farmSpot("deep", 3000, 18, 20), setup: func(s *Spots) {
			s.visit.fights = &fightMemo{now: at(0), odds: map[*datapack.Spot]spotOdds{s.spotAt(0): {margin: 3, kill: 10, die: 20, ok: true}}}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := leader(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{tt.spot}, 1), 41, tt.mate)
			if tt.setup != nil {
				tt.setup(s)
			}
			s.pickSpot(at(0))
			if f := s.Farm(); f.Held || f.Beside {
				t.Fatalf("farms %+v, want nothing", f)
			}
		})
	}
}

// TestPartyLowerClaim holds how the lower spot is claimed: one beyond MaxTravel
// with none within it, past its cap with every one full, and on a safe walk.
func TestPartyLowerClaim(t *testing.T) {
	t.Run("beyond MaxTravel", func(t *testing.T) {
		deep := farmSpot("deep", 5000, 18, 20)
		deep.MaximumNPCs = 9 // room for the party without overflow
		s := leader(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{deep}, 1), 40, 41)
		// No overflow, which would take it whatever its distance.
		s.p.Spots.MaxTravel, s.p.Spots.Overflow = 1000, false
		s.pickSpot(at(0))
		if f := s.Farm(); !f.Held || f.Spot != 0 {
			t.Fatalf("farms %+v, want the far lower spot", f)
		}
	})
	t.Run("past its cap", func(t *testing.T) {
		deep := farmSpot("deep", 3000, 18, 20)
		deep.MaximumNPCs = 9
		reg := botclient.NewSpotRegistry([]datapack.Spot{deep}, 1)
		reg.ClaimN([]int{0}, 2)
		s := leader(t, splitNav(t), reg, 40, 41)
		s.pickSpot(at(0))
		if f := s.Farm(); !f.Held || reg.Held(0) != 4 {
			t.Fatalf("farms %+v, registry %d, want the full spot shared", f, reg.Held(0))
		}
	})
	t.Run("a safe walk", func(t *testing.T) {
		probe := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 40)
		here, ok := probe.walker.Locate(Point{X: 1000, Y: 2000})
		if !ok {
			t.Fatal("off the navigation")
		}
		safe := farmSpot("safe", 1000, 18, 20)
		safe.Center.Y = 6500
		spots := []datapack.Spot{farmSpot("past", 4500, 18, 20), packSpot("pack", 2750, 2000, 10, 60, here.At.Z), safe}
		s := leader(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 40, 41)
		log := logTo(s)
		s.pickSpot(at(0))
		if f := s.Farm(); !f.Held || f.Spot != 2 || !strings.Contains(log.String(), "answer=refused") {
			t.Fatalf("farms %+v, want the spot on the safe walk\n%s", f, log)
		}
	})
}

// TestPartyLowerHuntPick holds that a pick for a demand party's hunt spot alone
// claims no lower spot: its leader, with no band pick due, does not pass over a
// band spot free in reach.
func TestPartyLowerHuntPick(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("band", 2000, 38, 41), farmSpot("deep", 3000, 18, 20)}, 1)
	s := leader(t, splitNav(t), reg, 40, 41)
	s.Hooks().HuntMoves = func(time.Time) bool { return true }
	s.slotOf = func() botclient.Command {
		return botclient.Command{Kind: botclient.CommandLead, Arg: "Mate", Hunt: &botclient.PartyHunt{Spot: "gone"}}
	}
	// Three walks in a row failed: no band pick before the minute is over.
	s.visit.retryAt = at(time.Minute)
	if s.bandRepicks(at(0)) || !s.repicks(at(0)) || s.partyHunt() == nil {
		t.Fatalf("want a pick for the hunt spot alone, hunt %v", s.partyHunt())
	}
	s.pickSpot(at(0))
	if f := s.Farm(); f.Held {
		t.Fatalf("farms %+v, want no spot from a pick for the hunt alone", f)
	}
}
