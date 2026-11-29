package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// penaltyMark is the bot's death penalty level as the World knew it before
// an event: penaltyLog compares the level after it.
type penaltyMark struct {
	level int32
	known bool
}

// deathLog writes the INFO record of the bot's own death with ev at now
// (#774), before the World applies it: the Die clears the attackers table
// (applyDie) and the spot (diedAtSpot) the record reads, and the penalty it
// carries is the level before the death. It returns the penalty level
// before ev for penaltyLog. One record per death: a Die for a bot already
// dead writes none.
func (b *Brain) deathLog(ev Event, now time.Time) penaltyMark {
	s := &b.world.Self
	mark := penaltyMark{level: s.DeathPenalty, known: s.deathPenaltyKnown}
	if e, ok := ev.(Die); !ok || e.ObjectID != s.ObjectID || s.Dead {
		return mark
	}
	spot, earning := "", false
	if b.spot.farming() {
		spot, earning = b.cfg.Spots.spots[b.spot.idx].Maker, b.spot.earning
	}
	npc := b.deathNPC(now)
	var level int
	if npc != 0 {
		level = b.spotMobLevel(npc)
	}
	p := s.Position(now)
	b.log.Info("bot: died",
		"character", s.Name, "char_level", s.Level, "class", s.ClassID,
		"x", p.X, "y", p.Y, "z", p.Z,
		"spot", spot, "earning", earning, "rule", b.lastRule,
		"npc", npc, "npc_level", level, "player", b.killer(now),
		"death_penalty", s.DeathPenalty)
	return mark
}

// penaltyLog writes the INFO record of a death penalty the server raised
// with the event just applied (#774): the World's level above before, once
// the session's first EtcStatusUpdate made it known. The World takes a raise
// from the self-only system message 1916 that follows the raise's
// EtcStatusUpdate (applyDeathPenalty), so another player's broadcast frame
// writes none.
func (b *Brain) penaltyLog(before penaltyMark) {
	s := &b.world.Self
	if !before.known || s.DeathPenalty <= before.level {
		return
	}
	b.log.Info("bot: death penalty raised",
		"character", s.Name, "char_level", s.Level, "from", before.level, "death_penalty", s.DeathPenalty)
}

// deathNPC is the template id of the NPC the bot died to at now: its
// hardest hitting NPC attacker, else the NPC it was engaged with, else its
// NPC target; 0 when none is known.
func (b *Brain) deathNPC(now time.Time) int32 {
	var (
		best   *Object
		damage int64
	)
	for id, a := range b.world.Attackers {
		o := b.world.object(id)
		if o == nil || o.Kind == KindPlayer || o.Summon || o.NPCID == 0 || !b.world.attacking(id, now) {
			continue
		}
		if best == nil || a.Damage > damage || a.Damage == damage && o.NPCID < best.NPCID {
			best, damage = o, a.Damage
		}
	}
	if best != nil {
		return best.NPCID
	}
	for _, id := range []int32{b.engaged, b.world.Target} {
		if o := b.world.object(id); id != 0 && o != nil && o.Kind != KindPlayer && !o.Summon && o.NPCID != 0 {
			return o.NPCID
		}
	}
	return 0
}

// spotMobLevel is the level of the monster template npc at the spot the bot
// farms, 0 when it farms none or the spot spawns no such monster: the brain
// holds no NPC template table beyond its spots.
func (b *Brain) spotMobLevel(npc int32) int {
	if !b.spot.farming() {
		return 0
	}
	sp := &b.cfg.Spots.spots[b.spot.idx]
	for _, mobs := range [][]datapack.Mob{sp.Monsters, sp.Mobs} {
		for _, m := range mobs {
			if m.NPCID == npc {
				return m.Level
			}
		}
	}
	return 0
}
