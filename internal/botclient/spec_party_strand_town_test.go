package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// psTownSpot is a spot of levels 3 to 6 around p, a level 5 bot's.
func psTownSpot(name string, p botclient.Point) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: p.X, Y: p.Y}, MinLevel: 3, MaxLevel: 6, MaximumNPCs: 3}
}

// Features: party, spots.
//
// #1225: a bot below its leader's level leaves the party when its leader leads it
// where the bot would be stranded, and the bot is stranded where either way
// home leaves it no spot of its level its adena pays back to: the walk home ends
// at the town nearest the place, a death there restarts it in the restart
// point's town, and the two are not always one (#1077). The place is the Turek
// spot: nearest Gludin, restart town Gludio. The gatekeeper of either town takes
// the bot to the other for 1000, and the one spot of the bot's level lies by one
// of them. With the fare in hand the bot stays, whichever town has the spot.
func TestSpecPartyStrandTown(t *testing.T) {
	const fare = 1000
	for _, tt := range []struct {
		name   string
		spot   botclient.Point
		adena  int32
		leaves bool
	}{
		{name: "the spot by the restart town, the fare short", spot: gludioGK, adena: fare - 1, leaves: true},
		{name: "the spot by the restart town, the fare in hand", spot: gludioGK, adena: fare},
		{name: "the spot by the nearest town, the fare short", spot: gludinGK, adena: fare - 1, leaves: true},
		{name: "the spot by the nearest town, the fare in hand", spot: gludinGK, adena: fare},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := psConfig(t, spotAt("home", 300, 3, 6), psTownSpot("town", tt.spot))
			cfg.Travel = turekMap(gludinGK)
			cfg.Persona.Spots.MaxTravel, cfg.Persona.Spots.Wander = 2000, 5000
			s := psMemberOf(t, cfg, tt.adena, false, psHigh, nil)
			s.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: turek}}})
			if !tt.leaves {
				if fs := s.plPlay(10 * time.Second); len(fs.psWithdrawals()) != 0 {
					t.Fatalf("%d withdrawals, want none", len(fs.psWithdrawals()))
				}
				return
			}
			if rule := s.psWithdraws(10 * time.Second); rule != "command" {
				t.Fatalf("the withdrawal is rule %q, want command", rule)
			}
		})
	}
}
