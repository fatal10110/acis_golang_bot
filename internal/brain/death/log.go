package death

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// PenaltyMark is the handler "deathMark", before the world applies an event:
// the bot's death penalty level as the world knows it now, which the kernel
// writes into the event's record for PenaltyLog to compare the level after
// the event with. Off: the zero mark, which PenaltyLog takes for a level never
// told.
func (d *Death) PenaltyMark() facts.PenaltyMark {
	if d == nil {
		return facts.PenaltyMark{}
	}
	s := &d.w.Self
	return facts.PenaltyMark{Level: s.DeathPenalty, Known: s.DeathPenaltyKnown()}
}

// Died is the handler "deathLog", before the world applies the event: the
// INFO record of the bot's own death with e at now (#774). The Die clears the
// attackers table (applyDie) and the spot the record reads, and the penalty it
// carries is the level before the death. Beyond those it gives the trail of
// the life it ends (#853): the last HP values, the last rule taken, the last
// attacker past the attacker window, poison and bleed effects, and the Z
// dropped in the last zDropWindow; the killer's level falls back on its
// template's off the spot (#852). For the walk it died on it gives the last
// rule that says what the bot was on (walk_rule, #1732) and the errand under
// way (errand, #1690): facts.Errand's Name, "" for none, which names a supply
// trip on its gatekeeper leg where walk_rule reads travel or a rule that took
// a turn of the walk. One record per death: a Die for a bot already dead writes
// none. A bot that entered the world dead (EnteredDead) gets its record flagged
// entered_dead, with the empty trail of a life not yet begun. The trail then
// forgets the life it ended. Off: nothing.
func (d *Death) Died(e botclient.Die, now time.Time) {
	if d == nil {
		return
	}
	s := &d.w.Self
	if e.ObjectID != s.ObjectID || s.Dead {
		return
	}
	d.slayer = d.killer(now)
	spot, earning := "", false
	if f := d.spots.Farm(); f.Held || f.Beside {
		if sp := d.spots.Spot(f.Spot); sp != nil {
			spot = sp.Maker
		}
		earning = f.Earning
	}
	d.fleetDied(now)
	npc := d.deathNPC(now)
	level, ofSpot := d.spotMobLevel(npc)
	if !ofSpot {
		level = d.cfg.Travel.LevelOf(npc)
	}
	p := s.Position(now)
	hit := d.w.LastHit()
	rule := ""
	if d.rule != nil {
		rule = d.rule()
	}
	attrs := []any{
		"entered_dead", d.enteredDie, "character", s.Name, "char_level", s.Level, "class", s.ClassID,
		"x", p.X, "y", p.Y, "z", p.Z,
		"spot", spot, "earning", earning, "rule", rule,
		"npc", npc, "npc_level", level, "npc_of_spot", ofSpot,
		"npc_aggro", d.cfg.Travel.AggroOf(npc) > 0, "player", d.slayer,
		"death_penalty", s.DeathPenalty,
		"hp_trail", d.trail.hpTrail(now), "in_combat", s.InCombat, "moving", s.Moving(now),
		"last_rule", d.trail.rule, "last_rule_ago", d.trail.lastRuleAgo(now),
		"debuffs", d.debuffs(now),
		"last_attacker", hit.ID(), "last_attacker_npc", hit.NPC(), "last_attacker_ago", hit.Ago(now),
		"z_drop", d.trail.zDrop(p.Z, now),
	}
	if d.hooks.MemberWalk != nil {
		attrs = append(attrs, d.hooks.MemberWalk(now)...)
	}
	errand := ""
	if d.errand != nil {
		errand = d.errand()
	}
	attrs = append(attrs, "walk_rule", d.trail.walkRule, "walk_rule_ago", d.trail.walkRuleAgo(now), "errand", errand)
	d.info("bot: died", attrs...)
	d.trail.reset()
}

// PenaltyLog is the handler "penaltyLog", after the world applied an event:
// the INFO record of a death penalty the server raised with it (#774), the
// world's level above before, once the session's first EtcStatusUpdate made it
// known. The world takes a raise from the self-only system message 1916 that
// follows the raise's EtcStatusUpdate (applyDeathPenalty), so another player's
// broadcast frame writes none. Off: nothing.
func (d *Death) PenaltyLog(before facts.PenaltyMark) {
	if d == nil {
		return
	}
	s := &d.w.Self
	if !before.Known || s.DeathPenalty <= before.Level {
		return
	}
	d.info("bot: death penalty raised",
		"character", s.Name, "char_level", s.Level, "from", before.Level, "death_penalty", s.DeathPenalty)
}

// fleetDied hands the death at now to the spots' fleet record (Spots.NoteDeath),
// before the world applies it: one to a monster, which no player (killer: the
// GM's included) hit the bot with, while it held a spot's claim or farmed beside
// it. A death the bot entered the world with is none.
func (d *Death) fleetDied(now time.Time) {
	if d.enteredDie || d.killer(now) != "" {
		return
	}
	if npc := d.attackerNPC(now); npc != 0 {
		d.spots.NoteDeath(npc, now)
	}
}

// deathNPC is the template id of the NPC the bot died to at now: its hardest
// hitting NPC attacker, else the NPC it was engaged with, else its NPC target;
// 0 when none is known.
func (d *Death) deathNPC(now time.Time) int32 {
	if npc := d.attackerNPC(now); npc != 0 {
		return npc
	}
	for _, id := range []int32{d.combat.EngagedOn(), d.w.Target} {
		if o := d.w.Object(id); id != 0 && o != nil && o.Kind != botclient.KindPlayer && !o.Summon && o.NPCID != 0 {
			return o.NPCID
		}
	}
	return 0
}

// attackerNPC is the template id of the hardest hitting NPC that attacked the
// bot at now; 0 when none did.
func (d *Death) attackerNPC(now time.Time) int32 {
	var (
		best   *botclient.Object
		damage int64
	)
	for id, a := range d.w.Attackers {
		o := d.w.Object(id)
		if o == nil || o.Kind == botclient.KindPlayer || o.Summon || o.NPCID == 0 || !d.w.Attacking(id, now) {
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

// killer is the name of the player who killed the bot at now: the hardest
// hitter of its attackers table that is a player, or a summon's owner by its
// title (pvp's OwnerName); "" when no player hit it.
func (d *Death) killer(now time.Time) string {
	var (
		name   string
		damage int64
	)
	for id, a := range d.w.Attackers {
		o := d.w.Object(id)
		if o == nil || !d.w.Attacking(id, now) {
			continue
		}
		n := o.Name
		switch {
		case o.Summon:
			n = d.pvp.OwnerName(id)
		case o.Kind != botclient.KindPlayer:
			n = ""
		}
		if n != "" && (name == "" || a.Damage > damage || a.Damage == damage && n < name) {
			name, damage = n, a.Damage
		}
	}
	return name
}

// spotMobLevel is the level of the monster template npc at the spot the bot
// farms, which may override its template's, a monster it spawns or an escort
// of one (Spot.Minions); ok is false when it farms none, npc is 0, or the
// spot has no such monster. A neighbor is not the spot's, a FeedableBeast of
// its own maker included.
func (d *Death) spotMobLevel(npc int32) (level int, ok bool) {
	f := d.spots.Farm()
	if npc == 0 || !f.Held && !f.Beside {
		return 0, false
	}
	sp := d.spots.Spot(f.Spot)
	if sp == nil {
		return 0, false
	}
	for _, mobs := range [][]datapack.Mob{sp.Monsters, sp.Mobs, sp.Minions} {
		for _, m := range mobs {
			if m.NPCID == npc {
				return m.Level, true
			}
		}
	}
	return 0, false
}

// debuffs are the bot's own poison and bleed effects at now (DotKind), as
// skill:KIND in skill order ("4082:POISON"); "" with none or no travel map.
func (d *Death) debuffs(now time.Time) string {
	var out []string
	for _, skill := range slices.Sorted(maps.Keys(d.w.Buffs)) {
		end := d.w.Buffs[skill]
		if !end.IsZero() && !now.Before(end) {
			continue
		}
		s, ok := view.SkillAt(d.cfg.Travel, skill, d.w.BuffLevels[skill])
		if !ok {
			continue
		}
		if kind := botclient.DotKind(s); kind != "" {
			out = append(out, strconv.Itoa(int(skill))+":"+kind)
		}
	}
	return strings.Join(out, ",")
}
