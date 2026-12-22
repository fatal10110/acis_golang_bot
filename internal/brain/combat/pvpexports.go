package combat

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// What pvp's cast order, guards and break-off read of combat (docs/new-brain.md
// section 5, the pvp bullet): the one cast path's step, the forced attack, the
// disengage, the cast speed's spiritshot, and the heal and potion the break-off
// waits for. Each only reads or runs a part combat already has.

// The ranks of a step (Step.Rank): the PvP order plays them in groups.
const (
	RankSelf    = rankSelf
	RankSustain = rankSustain
	RankAttack  = rankAttack
)

// CastTimeout is how long a cast asked for, or a select, waits for the server's
// answer before the bot acts again.
const CastTimeout = castTimeout

// TryStep is the cast of step, fighting id at now with gate state st, when it
// goes: the cast path every step goes through (the PvP order's steps too). ok is
// false when it does not. Pacing: the frame pacer, the skill's reuse and
// castTimeout bound it, as any cast. Off: none.
func (c *Combat) TryStep(id int32, step botclient.Step, st kit.StepState, underReserve bool, now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	return c.tryStep(id, step, st, underReserve, now)
}

// Forced reports whether attacking id at now takes a forced attack. Off: no.
func (c *Combat) Forced(id int32, now time.Time) bool { return c != nil && c.forced(id, now) }

// Disengage drops the attack in flight with a short step: a move replaces the
// attack intention on the server. Off: nothing.
func (c *Combat) Disengage(now time.Time) Action {
	if c == nil {
		return Action{}
	}
	return c.disengage(now)
}

// SpiritshotCharged reports whether a spiritshot is expected charged. Off: no.
func (c *Combat) SpiritshotCharged() bool { return c != nil && c.spiritshotCharged() }

// HealReady reports whether a heal of the build is ready for the bot's own HP at
// now. Off: no.
func (c *Combat) HealReady(now time.Time) bool {
	if c == nil {
		return false
	}
	_, ok := c.healSkill(c.w.Self.ObjectID, now)
	return ok
}

// PotionReady reports whether the persona's HP potion is carried and out of its
// reuse at now. Off: no.
func (c *Combat) PotionReady(now time.Time) bool {
	if c == nil {
		return false
	}
	_, ok := c.drinkPotion(now)
	return ok
}

// Sustains reports whether skill is a heal or drain the critical rule casts
// first. Off: no.
func (c *Combat) Sustains(skill int32) bool { return c != nil && slices.Contains(critSustain, skill) }

// Profile is the bot's modeled profile (what the finisher reads). Off: the zero
// profile.
func (c *Combat) Profile() charmodel.Profile {
	if c == nil {
		return charmodel.Profile{}
	}
	return c.reported.Of(c.w, c.travel)
}
