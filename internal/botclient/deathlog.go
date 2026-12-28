package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// entryPhase is how far a session is in entering the world (#853). The zero
// value is a Brain just built: the game connection has already consumed the
// enter-world burst's UserInfo into the World (GameConn.enterGame), so the
// brain starts entering.
type entryPhase uint8

const (
	// entryEntering is a session that has made no decision yet: the rest of
	// the server's enter-world burst (the item list, the shortcuts, then Die
	// for a dead character) is still being read.
	entryEntering entryPhase = iota
	// entrySettled is one that has made a decision.
	entrySettled
)

// enteredDeadEvent reports whether ev is the bot's own Die as it entered
// the world dead (#853): the server sends it right after UserInfo for a
// character that was dead when its last session ended
// (network/character_flow.go, enter world), before the bot's first decision.
// Such a Die is no death of this session: its record says so
// (entered_dead), and the counters of a session's deaths skip it (the
// stay's, the siege's, the arena's, the PvP metric's and the repeated-death
// breaker's).
func (b *Brain) enteredDeadEvent(ev Event) bool {
	e, ok := ev.(Die)
	s := &b.world.Self
	return ok && b.entry == entryEntering && e.ObjectID == s.ObjectID && !s.Dead
}

// penaltyMark is the bot's death penalty level as the World knew it before
// an event: penaltyLog compares the level after it.
type penaltyMark struct {
	level int32
	known bool
}

// deathLog writes the INFO record of the bot's own death with ev at now
// (#774), before the World applies it: the Die clears the attackers table
// (applyDie) and the spot (diedAtSpot) the record reads, and the penalty it
// carries is the level before the death. Beyond those it gives the trail of
// the life it ends (#853): the last HP values, the last rule taken, the last
// attacker past attackerWindow, poison and bleed effects, and the Z dropped
// in the last zDropWindow; the killer's level falls back on its template's
// off the spot (#852). It returns the penalty level
// before ev for penaltyLog. One record per death: a Die for a bot already
// dead writes none. A bot that entered the world dead (enteredDie) gets its
// record flagged entered_dead, with the empty trail of a life not yet begun.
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
	b.fleetDeath(now)
	npc := b.deathNPC(now)
	level, ofSpot := b.spotMobLevel(npc)
	if !ofSpot {
		level = b.cfg.Travel.LevelOf(npc)
	}
	p := s.Position(now)
	hit := b.world.lastHit
	b.log.Info("bot: died",
		"entered_dead", b.enteredDie, "character", s.Name, "char_level", s.Level, "class", s.ClassID,
		"x", p.X, "y", p.Y, "z", p.Z,
		"spot", spot, "earning", earning, "rule", b.lastRule,
		"npc", npc, "npc_level", level, "npc_of_spot", ofSpot,
		"npc_aggro", b.cfg.Travel.AggroOf(npc) > 0, "player", b.killer(now),
		"death_penalty", s.DeathPenalty,
		"hp_trail", b.trail.hpTrail(now), "in_combat", s.InCombat, "moving", s.Moving(now),
		"last_rule", b.trail.rule, "last_rule_ago", b.trail.lastRuleAgo(now),
		"debuffs", b.debuffs(now),
		"last_attacker", hit.id, "last_attacker_npc", hit.npc, "last_attacker_ago", hit.ago(now),
		"z_drop", b.trail.zDrop(p.Z, now))
	b.trail.reset()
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

// fleetDeath records the bot's own death at now in the registry's fleet
// record (SpotRegistry.NoteDeath), before the World applies it: one that came
// while the bot held a spot's claim or farmed beside it, the way there
// included, to a monster. A death to a player (killer: the GM's included), to
// nothing that attacked it (a fall, the water) and one the bot entered the
// world with are no evidence against a spot. The present brain only writes the
// record; it never reads the bar (PQ11).
func (b *Brain) fleetDeath(now time.Time) {
	s := &b.world.Self
	if b.cfg.Spots == nil || !b.spot.farming() || b.enteredDie || b.killer(now) != "" {
		return
	}
	if npc := b.attackerNPC(now); npc != 0 {
		b.cfg.Spots.NoteDeath(b.spot.idx, s.Level, s.ObjectID, npc, b.world.Party.In(), now)
	}
}

// deathNPC is the template id of the NPC the bot died to at now: its
// hardest hitting NPC attacker, else the NPC it was engaged with, else its
// NPC target; 0 when none is known.
func (b *Brain) deathNPC(now time.Time) int32 {
	if npc := b.attackerNPC(now); npc != 0 {
		return npc
	}
	for _, id := range []int32{b.engaged, b.world.Target} {
		if o := b.world.Object(id); id != 0 && o != nil && o.Kind != KindPlayer && !o.Summon && o.NPCID != 0 {
			return o.NPCID
		}
	}
	return 0
}

// attackerNPC is the template id of the hardest hitting NPC that attacked
// the bot at now; 0 when none did.
func (b *Brain) attackerNPC(now time.Time) int32 {
	var (
		best   *Object
		damage int64
	)
	for id, a := range b.world.Attackers {
		o := b.world.Object(id)
		if o == nil || o.Kind == KindPlayer || o.Summon || o.NPCID == 0 || !b.world.Attacking(id, now) {
			continue
		}
		if best == nil || a.Damage > damage || a.Damage == damage && o.NPCID < best.NPCID {
			best, damage = o, a.Damage
		}
	}
	if best == nil {
		return 0
	}
	return best.NPCID
}

// spotMobLevel is the level of the monster template npc at the spot the bot
// farms, which may override its template's, a monster it spawns or an escort
// of one (Spot.Minions); ok is false when it farms none, npc is 0, or the
// spot has no such monster. A neighbor is not the spot's, a FeedableBeast of
// its own maker included.
func (b *Brain) spotMobLevel(npc int32) (level int, ok bool) {
	if npc == 0 || !b.spot.farming() {
		return 0, false
	}
	sp := &b.cfg.Spots.spots[b.spot.idx]
	for _, mobs := range [][]datapack.Mob{sp.Monsters, sp.Mobs, sp.Minions} {
		for _, m := range mobs {
			if m.NPCID == npc {
				return m.Level, true
			}
		}
	}
	return 0, false
}
