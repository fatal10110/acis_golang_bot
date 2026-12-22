// Package spoil holds the spoil feature of the new brain (docs/new-brain.md
// section 1, layer 1; #1157), the port of botclient's spoil.go: the marks the
// server's answers to a Spoil cast leave on a monster, the verdict on whether
// a Spoil step may cast on it (Combat's Spoilable hook), and rule "sweep",
// which casts the kit's Sweep on the corpse of a monster the bot spoiled while
// its window lasts.
//
// A spoil step opens on a fresh target; the server's answer to the cast marks
// the monster; after the kill of a monster the bot spoiled, rule "sweep" casts
// the kit's Sweep on its corpse while the corpse lasts, before the loot rule
// picks anything up. Swept items go straight to the bot's inventory (or its
// party's, by the loot rule).
//
// The brain's goroutine owns a Spoil and nothing here sends: the rule returns
// the frame, and the kernel's send paces it. Every exported method is safe on
// a nil receiver and answers as a spoil that is off.
package spoil

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// System messages of Spoil and Sweeper (serverpackets/systemmessage.go), each a
// second copy of the unexported original in botclient's spoil.go. Spoil's come
// once its cast lands (handler/skill/spoil.go: 612 on success, 357 on a monster
// anyone already spoiled, the bot included, 139 on a failed roll, the generic
// message of any resisted skill); Sweeper's 343 and 683 refuse the cast with no
// MagicSkillUse (handler/target/cast_rejection.go, network/magic_skill.go).
const (
	msgResisted        = 139
	msgSweepNotSpoiled = 343
	msgAlreadySpoiled  = 357
	msgSpoilSuccess    = 612
	msgSweepNotAllowed = 683
)

// The refusals of a cast for its cost or target and how long the refused skill
// is held, second copies of botclient's combat_rules.go (combat keeps its own).
const (
	msgNotEnoughHP   = 23
	msgNotEnoughMP   = 24
	msgInvalidTarget = 109
	msgCannotBeUsed  = 113
	msgCantSeeTarget = 181

	castRefusedHold = 10 * time.Second
)

// state is what the bot knows of a monster's spoil.
type state uint8

const (
	// resisted: the bot's last Spoil on it was resisted (139); a Spoil step
	// casts again at the skill's reuse while it lives.
	resisted state = iota + 1
	// mine: spoiled by the bot (612); never spoiled again, swept once dead.
	mine
	// other: spoiled by another player (357 with no 612 of the bot's); never
	// spoiled again nor swept.
	other
)

// mark is one monster's entry of the marks.
type mark struct {
	state state
	// sweepUntil is when the sweep window of a corpse the bot spoiled ends:
	// twice its template's corpseTime after its death (the server doubles a
	// spoiled corpse's decay, npc/hostile_rewards.go). Zero while the monster
	// lives.
	sweepUntil time.Time
}

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Travel is the travel map, nil for none: every corpse then lasts the
	// default corpse time.
	Travel *botclient.TravelMap
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Combat is the combat the sweep casts through: nil while it is off, and
	// the sweep rule then never matches.
	Combat *combat.Combat
	// Stand is the brain's one sit/stand toggle.
	Stand *kit.SitStand
}

// Spoil is the spoil marks and the sweep rule of one bot.
type Spoil struct {
	w      *botclient.World
	travel *botclient.TravelMap
	build  func() facts.Build
	combat *combat.Combat
	stand  *kit.SitStand

	marks map[int32]mark
	// awaiting is the monster of the Spoil cast the server answered with its
	// MagicSkillUse and whose verdict (a system message) has not come: what a
	// verdict is about. Zero for none.
	awaiting int32
	// held is when the server's refusal of the last Sweeper cast, for its cost
	// or target, stops holding the sweep rule.
	held time.Time
}

// New is the spoil of the bot in d.World.
func New(d Deps) *Spoil {
	return &Spoil{w: d.World, travel: d.Travel, build: d.Build, combat: d.Combat, stand: d.Stand, marks: make(map[int32]mark)}
}

// Spoilable reports whether a Spoil step may cast on id: no spoil of it is
// known and it is fresh (Step.Opener), or the bot's last Spoil on it was
// resisted. It is Combat's Spoilable hook. Off: no.
func (s *Spoil) Spoilable(id int32, fresh bool) bool {
	if s == nil {
		return false
	}
	m, ok := s.marks[id]
	if !ok {
		return fresh
	}
	return m.state == resisted
}

// Spoiled reports whether a spoil of monster id is known, the bot's or
// another player's (a resisted Spoil is none): the corpse feature leaves such
// a corpse to the sweep. Off: no.
func (s *Spoil) Spoiled(id int32) bool {
	if s == nil {
		return false
	}
	m, ok := s.marks[id]
	return ok && m.state != resisted
}

func (s *Spoil) mark(id int32, st state) { s.marks[id] = mark{state: st} }

// Message is the handler "spoil" of a SystemMessage: a Spoil verdict marks the
// monster of the Spoil cast answered last, Sweeper's own refusals (343, 683)
// end the corpse's sweep, and a cost or target refusal of the Sweeper cast in
// flight holds the sweep rule. It runs before castOutcome, which ends the cast
// in flight on a refusal. Off: nothing.
func (s *Spoil) Message(e botclient.SystemMessage, now time.Time) {
	if s == nil {
		return
	}
	skill, object, _ := s.combat.LastCast()
	switch skill {
	case botclient.SkillSpoil:
		id := s.awaiting
		if id == 0 {
			return
		}
		cur, known := s.marks[id]
		switch e.ID {
		case msgSpoilSuccess:
			s.mark(id, mine)
		case msgAlreadySpoiled:
			if cur.state != mine {
				s.mark(id, other)
			}
		case msgResisted:
			if !known {
				s.mark(id, resisted)
			}
		default:
			return
		}
		s.awaiting = 0
	case botclient.SkillSweeper:
		if object == 0 {
			return
		}
		switch e.ID {
		case msgSweepNotSpoiled, msgSweepNotAllowed:
			delete(s.marks, object)
			s.combat.CastAnswered()
		case msgNotEnoughHP, msgNotEnoughMP, msgInvalidTarget, msgCannotBeUsed, msgCantSeeTarget:
			// castRefused holds Sweeper for castRefusedHold; the corpse stays
			// while its window lasts.
			if s.combat.CastPending(now) {
				s.held = now.Add(castRefusedHold)
			}
		}
	}
}

// OwnCast is the handler "spoil" of the bot's own cast answered: a Spoil cast
// waits for its verdict, which is about its target, and the server sweeps a
// corpse once and resets its spoil (handler/skill/spoil.go). A cast of another skill leaves the wait alone: the server shows a potion, a herb and a shot charge as the bot's own cast too, and the verdict still comes. Off: nothing.
func (s *Spoil) OwnCast(e facts.OwnCastAnswered) {
	if s == nil {
		return
	}
	switch e.Use.SkillID {
	case botclient.SkillSpoil:
		s.awaiting = e.Use.TargetID
	case botclient.SkillSweeper:
		delete(s.marks, e.Use.TargetID)
	}
}

// Died is the handler "spoil" of a Die: it opens the sweep window of a corpse
// the bot spoiled with spoil items to sweep (Die.Sweepable) and forgets any
// other. It runs after the corpse feature's, which reads the marks first. Off:
// nothing.
func (s *Spoil) Died(e botclient.Die, now time.Time) {
	if s == nil {
		return
	}
	m, ok := s.marks[e.ObjectID]
	switch {
	case !ok:
	case m.state != mine || !e.Sweepable:
		delete(s.marks, e.ObjectID)
	default:
		var npc int32
		if o := s.w.Object(e.ObjectID); o != nil {
			npc = o.NPCID
		}
		m.sweepUntil = now.Add(2 * s.travel.CorpseTime(npc))
		s.marks[e.ObjectID] = m
	}
}

// Forget is the handler "forgetSpoil" of a DeleteObject: the monster is gone
// where the brain reads it. Off: nothing.
func (s *Spoil) Forget(id int32) {
	if s != nil {
		delete(s.marks, id)
	}
}

// target is the corpse whose sweep window closes first at now (ties to the
// lower object id), 0 for none; corpses whose window ended are forgotten.
func (s *Spoil) target(now time.Time) int32 {
	var id int32
	var until time.Time
	for oid, m := range s.marks {
		switch {
		case m.sweepUntil.IsZero():
		case !now.Before(m.sweepUntil):
			delete(s.marks, oid)
		case id == 0 || m.sweepUntil.Before(until) || m.sweepUntil.Equal(until) && oid < id:
			id, until = oid, m.sweepUntil
		}
	}
	return id
}

// Rule is rule "sweep", right after "outnumbered" (docs/strategy.md, Design
// section 8): the kit's Sweep (42 Sweeper) on the corpse of a monster the bot
// spoiled, while its sweep window lasts and before the loot rule picks
// anything up. It stands up, waits out a cast in flight and the skill's reuse,
// selects the corpse, walks into cast range where the straight line is closed
// (combat's EngageWalk), then casts. It yields while the skill is disabled or a
// refusal of its last cast holds it, so the bot rests or fights meanwhile
// instead of idling. Off, or with combat off: no match.
//
// It sends Action and RequestMagicSkillUse through the frame bucket, one cast
// at a time: each waits for its MagicSkillUse or castTimeout, then the skill's
// reuse.
func (s *Spoil) Rule(now time.Time) (botclient.Action, bool) {
	if s == nil || s.combat == nil || len(s.marks) == 0 {
		return botclient.Action{}, false
	}
	skill := s.build().Kit.Sweep
	if k, known := s.w.Skills[skill]; skill == 0 || !known || k.Disabled || now.Before(s.held) {
		return botclient.Action{}, false
	}
	id := s.target(now)
	if id == 0 {
		return botclient.Action{}, false
	}
	self := &s.w.Self
	switch {
	case self.Sitting:
		return s.stand.Action(now), true
	case self.Casting(now) || s.combat.CastPending(now) || !s.combat.CastReady(skill, now):
		return botclient.Action{}, true
	case s.w.Target != id:
		return selectAction(id, self.Position(now)), true
	}
	if r, approach := s.combat.CastReach(skill); approach {
		if a, walk := s.combat.EngageWalk(id, r, now); walk {
			return a, true
		}
	}
	return castAction(skill, id), true
}

// selectAction clicks id to select it.
func selectAction(id int32, from botclient.Point) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActSelect)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// castAction is the cast of skill on id.
func castAction(skill, id int32) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActCast)
	a.SetPayload(botwire.EncodeRequestMagicSkillUse(skill, false))
	a.SetObject(id)
	a.SetSkill(skill)
	return a
}
