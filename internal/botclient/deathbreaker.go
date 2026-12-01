package botclient

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// deathMark is one of the bot's own deaths the repeated-death breaker
// counts (#773): when, and the template of the NPC it died to (deathNPC), 0
// when none is known.
type deathMark struct {
	at  time.Time
	npc int32
}

// recordDeath notes the bot's own death with ev at now for the breaker,
// before the World applies it: the Die clears the attackers table deathNPC
// reads its killer from. Deaths past SpotPolicy.DeathWindow are dropped, so
// the record holds a window's deaths at most. A Die for a bot already dead
// records none, nor does any death with no window or one the bot entered the world with
// (enteredDeadEvent).
func (b *Brain) recordDeath(ev Event, now time.Time) {
	s, w := &b.world.Self, b.persona.Spots.DeathWindow
	if e, ok := ev.(Die); !ok || e.ObjectID != s.ObjectID || s.Dead || w <= 0 || b.enteredDie {
		return
	}
	v := &b.spot
	v.deaths = slices.DeleteFunc(v.deaths, func(d deathMark) bool { return now.Sub(d.at) >= w })
	v.deaths = append(v.deaths, deathMark{at: now, npc: b.deathNPC(now)})
}

// deathsBroke reports whether the repeated-death breaker holds at now
// (#773): SpotPolicy.DeathRun deaths within SpotPolicy.DeathWindow, or one
// within it at a death penalty of SpotPolicy.DeathPenalty or more. A bot
// with no death in the window is never held, so it picks as before.
func (b *Brain) deathsBroke(now time.Time) bool {
	p := &b.persona.Spots
	if p.DeathWindow <= 0 {
		return false
	}
	n := 0
	for _, d := range b.spot.deaths {
		if now.Sub(d.at) < p.DeathWindow {
			n++
		}
	}
	return n > 0 && (p.DeathRun > 0 && n >= p.DeathRun || p.DeathPenalty > 0 && b.world.Self.DeathPenalty >= p.DeathPenalty)
}

// killedBy reports whether the NPC template npc killed the bot within
// SpotPolicy.DeathWindow of now.
func (b *Brain) killedBy(npc int32, now time.Time) bool {
	w := b.persona.Spots.DeathWindow
	return npc != 0 && slices.ContainsFunc(b.spot.deaths, func(d deathMark) bool { return d.npc == npc && now.Sub(d.at) < w })
}

// deathShuns reports whether the breaker keeps the bot off the monster
// template npc at now: one that killed it while the breaker holds. A farm
// target it never picks (mayFarm); one that hits it, it still fights back.
func (b *Brain) deathShuns(npc int32, now time.Time) bool {
	return b.deathsBroke(now) && b.killedBy(npc, now)
}

// deathBars reports whether the breaker bars spot s at now: while it holds
// (deathsBroke), a spot that spawns a monster that killed the bot, or one
// its stats as reported, the penalty in them, do not clear (deathClears).
// Every claim honours it: a spot of the bot's level (spotFitsBand), a
// fallback under it (lowerFits) and an earning spot (earnOrder), so with
// none left the bot claims nothing and stays where it revived.
func (b *Brain) deathBars(s *datapack.Spot, now time.Time) bool {
	if !b.deathsBroke(now) {
		return false
	}
	if slices.ContainsFunc(s.Monsters, func(m datapack.Mob) bool { return b.killedBy(m.NPCID, now) }) ||
		slices.ContainsFunc(s.Mobs, func(m datapack.Mob) bool { return b.killedBy(m.NPCID, now) }) {
		return true
	}
	return !b.deathClears(s, now)
}

// deathClears reports whether the bot's stats clear spot s by its row's
// margin (spotMargin; the earning mode's earnMargin when the row or
// SpotPolicy.Margin sets none) with every monster counted, aggressive or
// not, as the bot fights them all at its spot (mayFarm): packFits weighs the
// aggressive ones alone, and a spot of none passes it unpriced. Not when
// packFight cannot judge it (stats not in, an unpriced caster, no monster
// with stats): a bot its deaths hold claims only what the model clears.
func (b *Brain) deathClears(s *datapack.Spot, now time.Time) bool {
	bd := b.build()
	margin := b.spotMargin(&bd)
	if margin <= 0 {
		margin = earnMargin
	}
	all := *s
	if len(s.Monsters) > 0 {
		all.Mobs = s.Monsters
	}
	c := b.partyCrew(now)
	kill, die, ok := b.packFight(&all, &bd, margin, &c)
	return ok && kill > 0 && die >= margin*kill
}
