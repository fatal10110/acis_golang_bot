package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/olympiad"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/siege"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The siege's entry (docs/new-brain.md sections 1 and 5; docs/new-brain/siege.md): the
// rows "siege leave", "siege" and "siege fight" of the play table, the sent hook of the
// list requests ("siegeSent") and the handler of the bot's own warp ("siegeWarp").
//
// The row "siege leave" runs whatever the persona names, as the present brain's does
// (always: true): every bot walks out of a running battlefield it does not fight in.
// The always part is the memory of the battlefields and what reads it, so a set that
// does not name the siege still leaves one: it builds the value (siegeOf), supplies the
// row and writes the fields of the packages that read the memory (pvp's FieldHolds,
// FieldSeen, SameField, SiegeAlly, SiegeFoe, CombatZone and SiegeDied, combat's
// SameField and SiegeAlly, spots' SiegeBlocks and the walker's SiegeArea), and adds the
// value as a wake source of pvp's world model (which keeps the bot's siege state from
// its UserInfo, the lists, and the own teleport). Those are field writes, which an
// always part may do; the handler, the sent hook and the other two rows are wire's, and
// so only a set that names the siege asks for lists and walks in.
func init() {
	register(featureEntry{place: "siege", feature: botclient.FeatureSiege, tags: []string{"siege"}, always: alwaysSiege, wire: wireSiege})
}

// siegeOf is the value of the place, built by the always part for every set. The
// kernel's walker is looked up when a rule runs: the always part may not build it.
func siegeOf(b *Brain) *siege.Siege {
	return valueOf(b, "siege", func() *siege.Siege {
		return siege.New(siege.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Walker: func() *walk.Walker { return b.kernelValues().walker },
			Pvp:    peek[*pvp.Pvp](b, "pvp"), Combat: peek[*combat.Combat](b, "combat"), Spots: peek[*spots.Spots](b, "spots"),
			Party:      peek[*party.Party](b, "party"),
			InOlympiad: peek[*olympiad.Olympiad](b, "olympiad").InOlympiad,
			Build:      func() facts.Build { return b.built },
			Stand:      &b.kernelValues().stand, Log: b.log,
		})
	})
}

func alwaysSiege(b *Brain) {
	s := siegeOf(b)
	b.supplyRule(botclient.FeatureSiege, "siege leave", rule{run: s.LeaveRule})
	p := peek[*pvp.Pvp](b, "pvp")
	if h := p.Hooks(); h != nil {
		h.FieldHolds, h.FieldSeen, h.SameField, h.SiegeAlly, h.SiegeFoe = s.FieldHolds, s.FieldSeen, s.SameField, s.SiegeAlly, s.SiegeFoe
		h.CombatZone, h.SiegeDied = s.CombatZone, s.Died
	}
	p.AddWake(s.Wake)
	if h := peek[*combat.Combat](b, "combat").Hooks(); h != nil {
		h.SameField, h.SiegeAlly = s.SameField, s.SiegeAlly
	}
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.SiegeBlocks = s.Blocks
	}
	b.walkHooks().SiegeArea, b.walkHooks().InSiege = s.Area, s.InSiege
}

func wireSiege(b *Brain) {
	s := siegeOf(b)
	b.supplyRule(botclient.FeatureSiege, "siege fight", rule{run: s.FightRule})
	b.supplyRule(botclient.FeatureSiege, "siege", rule{run: s.Rule})
	// The restart's teleport (a death, a banishment) starts the walks afresh: the same
	// reset the always part's wake source makes for every bot, here in the order of the
	// derived event's list (after the arena's).
	handleKind(b, "siegeWarp", func(e facts.OwnWarp, _ time.Time) {
		if !e.Fast {
			s.Teleported()
		}
	})
	b.supplySent("siegeSent", []botclient.ActionKind{botclient.ActSiegeList}, s.Sent)
}
