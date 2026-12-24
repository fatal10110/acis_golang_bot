package market

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The demand party's cast: its hunt's maker "low" and the band's spot, on the split navigation.
const (
	partyMate = int32(0x10000e41)
	partyNPC  = int32(20001)
	farX      = 10_000_000 // past any spot reach
	eastX     = 12000      // past the wall of the split navigation
)

func spotOf(name string, x int32, lo, hi, limit int) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: x}, MinLevel: lo, MaxLevel: hi, MaximumNPCs: limit}
}

// leaderRig is a level 34 bot that leads a party of one bot member (Abel) with the hunt of
// the maker "low", over the real spots on the split navigation at the world's origin, spots
// registered as given.
func leaderRig(t *testing.T, hunt string, sp ...datapack.Spot) (*rig, *spots.Spots, walk.NavPoint) {
	t.Helper()
	r := newRig(t, nil, adena(1000))
	r.w.Self.Level = 34
	r.cfg.Spots = botclient.NewSpotRegistry(sp, 1)
	r.cfg.AttachLink()
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel", Hunt: &botclient.PartyHunt{NPC: partyNPC, Level: 24, Spot: hunt, Items: []int32{skinTpl}, Receiver: "Abel"}})
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{{ObjectID: partyMate, Name: "Abel", Level: 34}}}, t0)
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, r.metrics, splitNav(t), walk.Hooks{})
	s := spots.New(spots.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk,
		Build: func() facts.Build { return facts.Build{} },
	})
	r.m.d.Spots, r.m.d.Walker = s, wk
	here, ok := r.m.locate(t0)
	if !ok {
		t.Fatal("the leader is off walkable ground")
	}
	return r, s, here
}

// TestHuntSpotRefused: a demand party's leader that does not claim its hunt's spot logs why,
// once for each hunt and reason.
func TestHuntSpotRefused(t *testing.T) {
	tests := []struct {
		name string
		hunt string
		low  datapack.Spot
		// setup edits the rig, offNav looks with the leader off walkable ground.
		setup  func(r *rig, s *spots.Spots)
		offNav bool
		why    string
	}{
		{name: "off walkable ground", hunt: "low", low: spotOf("low", 3000, 22, 24, 9), offNav: true, why: huntOffNav},
		{name: "no such maker", hunt: "gone", low: spotOf("low", 3000, 22, 24, 9), why: huntNoSpot},
		{name: "closed", hunt: "low", low: func() datapack.Spot { s := spotOf("low", 3000, 22, 24, 9); s.Event = "ssq_event"; return s }(), why: huntClosed},
		{name: "out of reach", hunt: "low", low: spotOf("low", farX, 22, 24, 9), why: huntFar},
		{name: "no walk", hunt: "low", low: spotOf("low", eastX, 22, 24, 9), why: huntNoWalk},
		{name: "full", hunt: "low", low: spotOf("low", 3000, 22, 24, 9), why: huntFull, setup: func(r *rig, _ *spots.Spots) {
			// Nine places taken by others: the party of two has no room even over the cap.
			if _, ok := r.cfg.Spots.ClaimOverN([]int{1}, 9); !ok {
				r.t.Fatal("the spot did not take the others")
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _, here := leaderRig(t, tt.hunt, spotOf("band", 1000, 32, 35, 9), tt.low)
			if tt.setup != nil {
				tt.setup(r, r.m.d.Spots)
			}
			var logged strings.Builder
			r.m.d.Log = newLogger(&logged)
			var from *walk.NavPoint
			if !tt.offNav {
				from = &here
			}
			for _, now := range []time.Time{at(time.Second), at(2 * spotRetry)} {
				if r.m.ClaimHuntSpot(from, now) {
					t.Fatal("claimed the spot, want it refused")
				}
			}
			if got := strings.Count(logged.String(), "hunt spot refused"); got != 1 {
				t.Errorf("logged %d refusals, want 1:\n%s", got, logged.String())
			}
			if want := `why="` + tt.why + `"`; !strings.Contains(logged.String(), want) {
				t.Errorf("log = %s, want %s", logged.String(), want)
			}
		})
	}
}

// TestHuntSpotDeathsBar: the leader's repeated deaths bar the hunt's spot.
func TestHuntSpotDeathsBar(t *testing.T) {
	r, _, here := leaderRig(t, "low", spotOf("band", 1000, 32, 35, 9), spotOf("low", 3000, 22, 24, 9))
	r.m.d.Spots = spots.New(spots.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: r.m.d.Walker,
		Build: func() facts.Build { return facts.Build{} },
		Hooks: spots.Hooks{DeathBars: func(s *datapack.Spot, _ time.Time) bool { return s.Maker == "low" }},
	})
	var logged strings.Builder
	r.m.d.Log = newLogger(&logged)
	if r.m.ClaimHuntSpot(&here, at(time.Second)) {
		t.Fatal("claimed a spot the deaths bar")
	}
	if !strings.Contains(logged.String(), `why="`+huntDeaths+`"`) {
		t.Errorf("log = %s, want the deaths' bar", logged.String())
	}
}

// TestHuntSpotPastCap: a demand party claims its hunt's spot past a cap smaller than itself, up to
// the spot's limit (ClaimOverN), and takes it as the spot it holds, its want claims with it.
func TestHuntSpotPastCap(t *testing.T) {
	tests := []struct {
		name   string
		held   int
		claims bool
	}{
		{name: "empty", claims: true},
		{name: "room to its limit", held: 4, claims: true},
		{name: "no room to its limit", held: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 6 monsters: cap 2, limit 6, under a party of 2.
			r, s, here := leaderRig(t, "low", spotOf("band", 1000, 32, 35, 9), spotOf("low", 3000, 22, 24, 6))
			r.p.Spots.Overflow = true
			reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
			r.cfg.Market = reg
			if tt.held > 0 {
				if _, ok := r.cfg.Spots.ClaimOverN([]int{1}, tt.held); !ok {
					t.Fatal("the others did not claim")
				}
			}
			if got := r.m.ClaimHuntSpot(&here, at(time.Second)); got != tt.claims {
				t.Fatalf("claimed %v, want %v", got, tt.claims)
			}
			if !tt.claims {
				if got := r.cfg.Spots.Held(1); got != tt.held {
					t.Errorf("the refused leader holds places: %d, want the others' %d", got, tt.held)
				}
				return
			}
			if f := s.Farm(); !f.Held || f.Spot != 1 {
				t.Errorf("farm %+v, want the hunt's spot held", f)
			}
			if got := r.cfg.Spots.Held(1); got != tt.held+2 {
				t.Errorf("places held %d, want the others' %d and the party's 2", got, tt.held)
			}
			if !r.m.huntHolds() {
				t.Error("the leader holds the hunt spot and huntHolds is false")
			}
			// Holding it, the leader looks for no other.
			if r.m.ClaimHuntSpot(&here, at(2*spotRetry)) {
				t.Error("a leader that holds its hunt spot claimed it again")
			}
		})
	}
}

// newLogger is a logger that writes to w.
func newLogger(w io.Writer) *slog.Logger { return slog.New(slog.NewTextHandler(w, nil)) }

// TestPartyClaims: the leader that holds its hunt spot claims the hunt's item on the board for
// its receiver, renewed every demandGap; with the hunt gone from its lead it gives the claim back.
func TestPartyClaims(t *testing.T) {
	const workshop = int32(0x10000e21)
	r, _, here := leaderRig(t, "low", spotOf("band", 1000, 32, 35, 9), spotOf("low", 3000, 22, 24, 9))
	reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
	r.cfg.Market = reg
	r.m.d.Log = newLogger(&strings.Builder{})
	var want botclient.WantPiece
	want.SetItem(skinTpl)
	want.SetUnits(2)
	want.SetPrice(50)
	reg.SetWants(workshop, []botclient.WantPiece{want})
	r.publishAt(workshopListing(workshop, 0), 0)
	if !r.m.ClaimHuntSpot(&here, at(time.Second)) {
		t.Fatal("the hunt's spot was not claimed")
	}
	r.m.DemandTick(at(10 * time.Second))
	if got := r.m.hunt.party[skinTpl]; got != partyMate {
		t.Fatalf("party claims %v, want the receiver %d's claim on the skin", r.m.hunt.party, partyMate)
	}
	// The hunt is gone from the lead: the claim goes back.
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel"})
	r.m.DemandTick(at(20 * time.Second))
	if len(r.m.hunt.party) != 0 {
		t.Errorf("party claims %v after the hunt is gone, want none", r.m.hunt.party)
	}
}
