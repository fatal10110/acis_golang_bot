package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSpotSideNilPackages checks the spot side of a party built over none of the features
// below it (no orders, spots, death, trip, walker, party buffer or build) answers as the
// features off do: every method of it, with a bot in a party it leads, in a party it
// joined and in none, returns without a panic and does nothing.
func TestSpotSideNilPackages(t *testing.T) {
	for _, slot := range []Command{{}, leadSlot("Abel"), joinSlot("Leader")} {
		w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
		w.Self.Level = 20
		cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona()}
		cfg.AttachLink()
		cfg.PartyClaims = botclient.NewPartyClaims()
		cfg.Link().SetParty(slot)
		p := New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
		w.Apply(window(selfID, abelID), t0)
		w.Apply(window(leadID, abelID), t0)
		now := at(time.Second)
		sp := &datapack.Spot{}
		if c := p.Crew(now); len(c.Attackers)+len(c.Healers) != 0 {
			t.Errorf("crew %+v with no travel map", c)
		}
		p.ClaimHunt(nil, now)
		p.PartyExpRates(nil, now)
		if _, ok := p.MemberDie(sp, 20); ok {
			t.Error("a die time with no travel map")
		}
		p.LogNoCarryTrip(now)
		if p.Gathering(now) || p.GatherHold(new(time.Time), now) {
			t.Error("a hold with no members behind")
		}
		p.BotsBehind(slot, Point{}, now)
		p.Left()
		p.StrandTick(now)
		p.PartyEnd(true, true, now)
		p.PartyEnd(false, false, now)
		p.CarryTick(now)
		p.HeadBackTick(now)
		p.PartyTripEvent(botclient.TeleportToLocation{ObjectID: leadID}, now)
		p.EndJoinTrip(now)
		p.CannotFollow("why", 1)
		p.TripToBotLeader(now)
		if p.Regrouping(now) || p.Stranded() || p.Carried() || p.StrandLeft("Leader", now) {
			t.Error("a party with no features below it holds, strands or carries")
		}
		if _, armed := p.StrandDue(); armed {
			t.Error("a wake armed for a party that ended with no party")
		}
	}
}
