package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// bandPackFits is packFits for the levels lo to hi of a leader's bot
// members (fitBand). A wide band (SpotPolicy.wideBand) fits every spot safe
// for its lowest member by level, so the leader also has its lowest bot
// members last against the spot's likely pack at least its own margin times
// the party's kill time (lowestDie, #1013): an aggressive monster that sees
// a member attacks it, whoever leads. With no margin, nothing to judge by,
// or no lowest member whose class template it has, only the leader's own
// fit bounds the spot, as packFits does. A band within Below plus Above, or
// a solo bot's level, is packFits alone.
func (b *Brain) bandPackFits(s *datapack.Spot, lo, hi int, now time.Time) bool {
	margin, kill, die, ok := b.packOdds(s, now)
	if !ok {
		return true
	}
	if die < margin*kill {
		return false
	}
	if !b.persona.Spots.wideBand(lo, hi) {
		return true
	}
	mdie, ok := b.lowestDie(s, lo)
	return !ok || mdie >= margin*kill
}

// lowestDie is how long, in seconds, the shortest lived of the bot members
// of level lo the bot leads, the names its lead slot lists, lasts against
// s's likely pack by its model (memberModel, no gear, potions or heals),
// present or not, as fitBand counts it; not ok with none whose class
// template the travel map has, or nothing in s to judge by (memberDie). The
// bot itself at lo is its own packFits.
func (b *Brain) lowestDie(s *datapack.Spot, lo int) (die float64, ok bool) {
	if b.cfg.Travel == nil || !b.leadsBotParty() {
		return 0, false
	}
	slot := b.cfg.link.party
	for _, pm := range b.world.Party.Members {
		if !slotNames(slot, pm.Name) || int(pm.Level) != lo {
			continue
		}
		mm, known := b.memberModel(memberKey{pm.ClassID, pm.Level})
		if !known {
			continue
		}
		if d, judged := memberDie(&mm.p, s); judged && (!ok || d < die) {
			die, ok = d, true
		}
	}
	return die, ok
}

// memberDie is how long, in seconds, a member of profile p lasts against
// s's likely pack, as packFight has the leader last with nothing to heal
// it: its HP over the monsters' mean damage rate on it, averaged by their
// spawn totals (charmodel.TimeToDie). Not ok without HP or a monster in s
// with HP and P.Def.
func memberDie(p *charmodel.Profile, s *datapack.Spot) (float64, bool) {
	if p.MaxHP <= 0 {
		return 0, false
	}
	var n, dps float64
	for i := range s.Mobs {
		m := &s.Mobs[i]
		if m.Count <= 0 || m.Combat.HP <= 0 || m.Combat.PDef <= 0 {
			continue
		}
		mob := charmodel.Monster(datapack.NPC{Level: m.Level, Combat: m.Combat})
		cnt := float64(m.Count)
		n += cnt
		dps += cnt * p.MaxHP / max(charmodel.TimeToDie(*p, mob).Seconds(), 1e-3)
	}
	if n == 0 {
		return 0, false
	}
	return p.MaxHP / (dps / n), true
}
