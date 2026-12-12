package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestHuntSpotRefused: a demand party's leader that does not claim its hunt's
// spot logs why, once for each hunt and reason.
func TestHuntSpotRefused(t *testing.T) {
	const (
		npc  = 20001
		east = 12000      // past the wall of the split navigation
		far  = 10_000_000 // past any spot reach
	)
	tests := []struct {
		name string
		spot string
		x    int32
		// edit changes the hunt's spot, setup the brain.
		edit  func(*datapack.Spot)
		setup func(*testing.T, *Brain)
		// offNav looks with the leader off walkable ground.
		offNav bool
		why    string
	}{
		{name: "off walkable ground", spot: "low", x: 3000, offNav: true, why: huntOffNav},
		{name: "no such maker", spot: "gone", x: 3000, why: huntNoSpot},
		{
			name: "avoided", spot: "low", x: 3000, why: huntNoSpot,
			setup: func(_ *testing.T, b *Brain) { b.spot.avoid.set(1, at(time.Hour)) },
		},
		{
			name: "closed", spot: "low", x: 3000, why: huntClosed,
			edit: func(s *datapack.Spot) { s.Event = "ssq_event" },
		},
		{
			name: "pack", spot: "low", x: 3000, why: huntPack,
			edit: func(s *datapack.Spot) { s.Mobs = tiWolves.Mobs },
			setup: func(_ *testing.T, b *Brain) {
				setSquire(b, weak6, 0)
				b.persona.Spots.Margin = 1000
			},
		},
		{
			name: "deaths", spot: "low", x: 3000, why: huntDeaths,
			edit: func(s *datapack.Spot) { s.Monsters = []datapack.Mob{{NPCID: npc, Count: 1}} },
			setup: func(_ *testing.T, b *Brain) {
				for range 3 {
					b.spot.deaths = append(b.spot.deaths, deathMark{at: at(0), npc: npc})
				}
			},
		},
		{name: "out of reach", spot: "low", x: far, why: huntFar},
		{name: "no walk", spot: "low", x: east, why: huntNoWalk},
		{
			name: "full", spot: "low", x: 3000, why: huntFull,
			setup: func(_ *testing.T, b *Brain) { b.cfg.Spots.held[1] = b.cfg.Spots.limits[1] },
		},
		{
			name: "moved off it", spot: "low", x: 3000, why: huntMovedOff,
			setup: func(_ *testing.T, b *Brain) { spotAt(b, 1, false, b.cfg.Spots.limits[1]+1) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			band, low := testSpot("band", 1000, 0, 32, 35, 9), testSpot("low", tt.x, 0, 22, 24, 9)
			if tt.edit != nil {
				tt.edit(&low)
			}
			b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34)}, band, low)
			var logged bytes.Buffer
			b.cfg.log = slog.New(slog.NewTextHandler(&logged, nil))
			b.setPartySlot(Command{Kind: CommandLead, Arg: "Abel Beth Cole", Hunt: &PartyHunt{NPC: npc, Level: 24, Spot: tt.spot}})
			if tt.setup != nil {
				tt.setup(t, b)
			}
			var here *navPoint
			if !tt.offNav {
				p, ok := b.locate(b.standing(at(time.Second)))
				if !ok {
					t.Fatal("the leader is off walkable ground")
				}
				here = &p
			}
			for _, now := range []time.Time{at(time.Second), at(2 * spotRetry)} {
				if b.claimHuntSpot(here, now) {
					t.Fatalf("claimed spot %d, want it refused", b.spot.idx)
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

// TestHuntSpotPastCap: a demand party claims its hunt's spot past a cap
// smaller than itself, up to the spot's limit, and keeps it at its re-picks.
func TestHuntSpotPastCap(t *testing.T) {
	const npc = 20001
	tests := []struct {
		name string
		// held are other bots' claims on the spot before the look, after
		// those made once the party holds it.
		held, after int
		claims      bool
		repicks     bool
	}{
		{name: "empty", claims: true},
		{name: "room to its limit", held: 3, claims: true},
		{name: "no room to its limit", held: 4},
		{name: "others up to its limit", after: 3, claims: true},
		{name: "others past its limit", after: 4, claims: true, repicks: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 6 monsters: cap 2, limit 6, under a party of 3.
			band, low := testSpot("band", 1000, 0, 32, 35, 9), testSpot("low", 3000, 0, 22, 24, 6)
			b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34), mate(bethID, 34)}, band, low)
			b.setPartySlot(Command{Kind: CommandLead, Arg: "Abel Beth", Hunt: &PartyHunt{NPC: npc, Level: 24, Spot: "low"}})
			r := b.cfg.Spots
			r.held[1] = tt.held
			here, ok := b.locate(b.standing(at(time.Second)))
			if !ok {
				t.Fatal("the leader is off walkable ground")
			}
			if got := b.claimHuntSpot(&here, at(time.Second)); got != tt.claims {
				t.Fatalf("claimed %v, want %v (spot %+v)", got, tt.claims, b.spot)
			}
			if !tt.claims {
				wantCounts(t, b, "refused", 1, tt.held, 0)
				return
			}
			wantCounts(t, b, "claimed", 1, tt.held+3, 0)
			r.held[1] += tt.after
			if got := b.repicks(at(2 * spotRetry)); got != tt.repicks {
				t.Errorf("repicks = %v, want %v (spot %+v)", got, tt.repicks, b.spot)
			}
		})
	}
}
