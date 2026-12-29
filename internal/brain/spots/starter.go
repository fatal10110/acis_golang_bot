package spots

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// mysticClasses are the mystic class ids, every profession of the four mystic
// base classes (aCis_datapack/data/xml/classes/*Mystic.xml).
var mysticClasses = []int32{
	10, 11, 12, 13, 14, 15, 16, 17, 94, 95, 96, 97, 98, // human
	25, 26, 27, 28, 29, 30, 103, 104, 105, // elven
	38, 39, 40, 41, 42, 43, 110, 111, 112, // dark elven
	49, 50, 51, 52, 115, 116, // orc
}

// PreNuke reports whether bd gives the bot, a base mystic class playing a role,
// no attack it casts on its target at its level: a step that is no sustain step
// (sustainStep), the one rule spotAttack prices by. The orc mystic's row starts
// its nukes at 7 (Chill Flame, orcMystic.xml minLvl 7), so from 1 to 6 it
// melees with Training Gloves and fits no spot by the model (#777). The human,
// elven and dark mystics' rows nuke from 1 (Wind Strike) and a fighter melees
// by its row, so neither is pre-nuke. A profession is never pre-nuke: the
// healer professions' rows (Cleric, Bishop, Elven Oracle, Shillien Oracle and
// the rest) compile no attack at any level, in any role, and they pick spots by
// the model as before; nor is a bot with RoleNone, whose Build is the zero
// Build (CompileBuild).
func (s *Spots) PreNuke(bd *Build) bool {
	if !s.active() {
		return false
	}
	return s.preNuke(bd)
}

func (s *Spots) preNuke(bd *Build) bool {
	class := s.w.Self.ClassID
	if parent, _ := datapack.ParentClass(class); parent >= 0 || bd.Role == botclient.RoleNone || !slices.Contains(mysticClasses, class) {
		return false
	}
	return !slices.ContainsFunc(bd.Kit.Rotation, func(st botclient.Step) bool { return st.Target == botclient.TargetEnemy && !sustainStep(st) })
}

// SpotOpen reports whether the bot may farm sp at now: never an unfarmable
// spot (datapack.Spot.Unfarmable: behind siege gates, or on a helper caller's
// ground), nor a day or night maker whose half is switched off (halfOff); else
// a spot no event switches on, or a Seven Signs dungeon spot its membership opens
// (Hooks.SignsFarms). Only a member ever farms one: the dungeon gatekeepers
// admit no one else (server sevensigns/dungeon.go). A spot inside a running
// battlefield the bot does not fight in waits for the siege's end
// (Hooks.SiegeBlocks, docs/pvp/siege.md "Not taking part"). With neither hook
// only a farmable spot no event switches on is open.
func (s *Spots) SpotOpen(sp *datapack.Spot, now time.Time) bool {
	if !s.active() {
		return false
	}
	return s.spotOpen(sp, now)
}

func (s *Spots) spotOpen(sp *datapack.Spot, now time.Time) bool {
	if sp.Unfarmable() || s.halfOff(sp, now) {
		return false
	}
	signs := sp.Event == "" || s.hooks.SignsFarms != nil && s.hooks.SignsFarms(sp.Event, now)
	return signs && !(s.hooks.SiegeBlocks != nil && s.hooks.SiegeBlocks(Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}, now))
}

// StarterFits reports whether sp may be a pre-nuke mystic's starter spot at now
// (the starter claim): spotFits by the level alone, PackFits left out, with no
// pack a death taught it to pass over and nothing its repeated deaths bar
// (Hooks.DeathBars). The breaker's own bound still prices the spot, so after
// its deaths the model bars what it waived before.
func (s *Spots) StarterFits(sp *datapack.Spot, now time.Time) bool {
	if !s.active() {
		return false
	}
	self := &s.w.Self
	level := int(self.Level)
	return s.spotOpen(sp, now) && s.p.Spots.Fits(sp, level) && !s.visit.pack.covers(sp, level, self.RunSpeed, now) && !s.deathBars(sp, now)
}

// StarterMode reports whether the starter claim looks for a starter spot: a
// pre-nuke mystic (PreNuke) that holds no spot, with no death penalty by the
// server's word. Until the first EtcStatusUpdate the penalty is not known
// (SelfState.DeathPenaltyKnown): a UserInfo at entry comes before it, and a
// bot that claimed then would hold an ordinary spot under a penalty, which the
// earning mode never takes over (claimSpot claims an earning spot only for a
// bot holding none).
func (s *Spots) StarterMode() bool {
	if !s.active() {
		return false
	}
	if self := &s.w.Self; s.visit.held || !self.DeathPenaltyKnown() || self.DeathPenalty > 0 {
		return false
	}
	bd := s.built()
	return s.preNuke(&bd)
}
