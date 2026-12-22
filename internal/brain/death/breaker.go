package death

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// mark is one of the bot's own deaths the repeated-death breaker counts
// (#773): when, and the template of the NPC it died to (deathNPC), 0 when none
// is known.
type mark struct {
	at  time.Time
	npc int32
}

// Record is the handler "recordDeath", before the world applies the event:
// the bot's own death with e at now, noted for the breaker before the Die
// clears the attackers table deathNPC reads its killer from. Deaths past
// SpotPolicy.DeathWindow are dropped, so the record holds a window's deaths at
// most. A Die for a bot already dead records none, nor does any death with no
// window or one the bot entered the world with (EnteredDead). Off: nothing.
func (d *Death) Record(e botclient.Die, now time.Time) {
	if d == nil {
		return
	}
	s, w := &d.w.Self, d.persona.Spots.DeathWindow
	if e.ObjectID != s.ObjectID || s.Dead || w <= 0 || d.enteredDie {
		return
	}
	d.deaths = slices.DeleteFunc(d.deaths, func(m mark) bool { return now.Sub(m.at) >= w })
	d.deaths = append(d.deaths, mark{at: now, npc: d.deathNPC(now)})
}

// Broke reports whether the repeated-death breaker holds at now (#773):
// SpotPolicy.DeathRun deaths within SpotPolicy.DeathWindow, or one within it
// at a death penalty of SpotPolicy.DeathPenalty or more. A bot with no death
// in the window is never held, so it picks as before. It is spots'
// Hooks.DeathsBroke. Off: false.
func (d *Death) Broke(now time.Time) bool {
	if d == nil {
		return false
	}
	p := &d.persona.Spots
	if p.DeathWindow <= 0 {
		return false
	}
	n := 0
	for _, m := range d.deaths {
		if now.Sub(m.at) < p.DeathWindow {
			n++
		}
	}
	return n > 0 && (p.DeathRun > 0 && n >= p.DeathRun || p.DeathPenalty > 0 && d.w.Self.DeathPenalty >= p.DeathPenalty)
}

// killedBy reports whether the NPC template npc killed the bot within
// SpotPolicy.DeathWindow of now.
func (d *Death) killedBy(npc int32, now time.Time) bool {
	w := d.persona.Spots.DeathWindow
	return npc != 0 && slices.ContainsFunc(d.deaths, func(m mark) bool { return m.npc == npc && now.Sub(m.at) < w })
}

// Shuns reports whether the breaker keeps the bot off the monster template npc
// at now: one that killed it while the breaker holds. A farm target it never
// picks (farming's mayFarm); one that hits it, it still fights back. Off:
// false.
func (d *Death) Shuns(npc int32, now time.Time) bool {
	return d != nil && d.Broke(now) && d.killedBy(npc, now)
}

// Bars reports whether the breaker bars spot s at now: while it holds
// (Broke), a spot that spawns a monster that killed the bot, or one its stats
// as reported, the penalty in them, do not clear (clears). Every claim honours
// it: a spot of the bot's level, a fallback under it and an earning spot, so
// with none left the bot claims nothing and stays where it revived. It is
// spots' Hooks.DeathBars. Off: false.
func (d *Death) Bars(s *datapack.Spot, now time.Time) bool {
	if d == nil || s == nil || !d.Broke(now) {
		return false
	}
	if slices.ContainsFunc(s.Monsters, func(m datapack.Mob) bool { return d.killedBy(m.NPCID, now) }) ||
		slices.ContainsFunc(s.Mobs, func(m datapack.Mob) bool { return d.killedBy(m.NPCID, now) }) {
		return true
	}
	return !d.clears(s, now)
}

// clears reports whether the bot's stats clear spot s by its row's margin (the
// spot margin; the earning mode's earnMargin when the row or SpotPolicy.Margin
// sets none) with every monster counted, aggressive or not, as the bot fights
// them all at its spot: the pack's own weighing counts the aggressive ones
// alone, and a spot of none passes it unpriced. Not when the fight cannot be
// judged (stats not in, an unpriced caster, no monster with stats): a bot its
// deaths hold claims only what the model clears.
func (d *Death) clears(s *datapack.Spot, now time.Time) bool {
	bd := d.build()
	margin := d.spots.SpotMargin(&bd)
	if margin <= 0 {
		margin = earnMargin
	}
	all := *s
	if len(s.Monsters) > 0 {
		all.Mobs = s.Monsters
	}
	var c spots.Crew
	if d.hooks.Crew != nil {
		c = d.hooks.Crew(now)
	}
	kill, die, ok := d.spots.PackFight(&all, &bd, margin, c)
	return ok && kill > 0 && die >= margin*kill
}
