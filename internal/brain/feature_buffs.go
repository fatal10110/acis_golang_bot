package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// The buffs feature's entry (docs/new-brain.md section 1): the rows "rebuff" and
// "buffpotion" of the play table and the send hook "buffSent", the record of the
// buffs the bot cast (the retry of the kit buffs, which pvp's sighted step and
// the party buffer read through Buffs.BuffedAt). It reads combat, rest, the
// servitor, spots and the use meter; with combat off neither row matches. It sets
// no hook on the features below it; the hooks of buffs (Sighted, PartyTrip,
// MateAt) are set by pvp (feature_pvp_buffs.go) and the party.

func init() {
	register(featureEntry{place: "buffs", feature: botclient.FeatureBuffs, tags: []string{"buffs"}, wire: wireBuffs})
}

func wireBuffs(b *Brain) {
	f := valueOf(b, "buffs", func() *buffs.Buffs {
		return buffs.New(buffs.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Build: func() facts.Build { return b.built },
			Combat: peek[*combat.Combat](b, "combat"), Rest: peek[*rest.Rest](b, "rest"),
			Servitor: peek[*servitor.Servitor](b, "servitor"), Spots: peek[*spots.Spots](b, "spots"),
			Meter: peek[*usemeter.Meter](b, "usemeter"), Log: b.log,
		})
	})
	b.supplyRule(botclient.FeatureBuffs, "rebuff", rule{run: f.Rule})
	b.supplyRule(botclient.FeatureBuffs, "buffpotion", rule{run: f.PotionRule})
	b.supplySent("buffSent", []botclient.ActionKind{botclient.ActCast}, f.Sent)
}
