package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/arena"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The arena trip's entry (docs/new-brain.md sections 1 and 5; docs/new-brain/arena.md):
// the rows "arena" (the trip), "arena leave" and "arena fight" of the play table, the
// errand "arena" and the handler "arenaWarp" of the bot's own warp (which runs before
// the siege's and after the gatekeeper flag: the order of the derived event's list in
// events.go is a contract). It has no sent hook: its one Esc and its stop move are
// recorded by pvp's guard, which reads every frame that goes out.
//
// It sets what the packages below read of it: pvp's ArenaActive, ArenaEnd and ArenaDied
// (pvp keeps the five deaths in an hour; the trip is the arena's) and the party's
// ArenaTrip, which holds a member in its leader's town for it.
func init() {
	register(featureEntry{place: "arena", feature: botclient.FeatureArena, tags: []string{"arena"}, wire: wireArena})
}

func wireArena(b *Brain) {
	p := peek[*pvp.Pvp](b, "pvp")
	a := valueOf(b, "arena", func() *arena.Arena {
		return arena.New(arena.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Rand: b.rng, Walker: b.walker(),
			Trip: peek[*trip.Trip](b, "trip"), SupplyTrip: peek[*supplytrip.SupplyTrip](b, "supplytrip"),
			Spots: peek[*spots.Spots](b, "spots"), Status: peek[*status.Status](b, "status"),
			Combat: peek[*combat.Combat](b, "combat"), Pvp: p, Party: peek[*party.Party](b, "party"),
			Build: func() facts.Build { return b.built }, Stand: b.sitStand(), Log: b.log,
		})
	})
	b.addErrand(a.Errand())
	b.supplyRule(botclient.FeatureArena, "arena leave", rule{run: a.LeaveRule})
	b.supplyRule(botclient.FeatureArena, "arena fight", rule{run: a.FightRule})
	b.supplyRule(botclient.FeatureArena, "arena", rule{run: a.Rule})
	handleKind(b, "arenaWarp", func(e facts.OwnWarp, now time.Time) { a.Warped(e.Fast, now, b.rec.Gatekeeper) })
	if h := p.Hooks(); h != nil {
		h.ArenaActive, h.ArenaEnd, h.ArenaDied = a.Active, a.End, a.Died
	}
	if h := peek[*party.Party](b, "party").Hooks(); h != nil {
		h.ArenaTrip = a.Active
	}
}
