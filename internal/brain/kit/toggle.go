package kit

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// ToggleSettle is how long a toggle waits for the server's answer before
// another may go out: a second toggle would undo the first.
const ToggleSettle = 2 * time.Second

// SitStand is the settle window of the sit/stand toggle. It is
// unsynchronized: the brain goroutine owns it. The zero SitStand has nothing
// in flight.
type SitStand struct {
	at time.Time
}

// Action is the sit/stand toggle, or nothing while an earlier toggle waits
// for the server's ChangeWaitType.
func (s *SitStand) Action(now time.Time) botclient.Action {
	if !s.at.IsZero() && now.Sub(s.at) < ToggleSettle {
		return botclient.Action{}
	}
	var a botclient.Action
	a.SetKind(botclient.ActSitStand)
	a.SetPayload(botwire.EncodeRequestActionUse(botwire.ActionSitStand))
	return a
}

// Sent records that a toggle went out at now.
func (s *SitStand) Sent(now time.Time) { s.at = now }

// Settled clears the window: the server's ChangeWaitType answered.
func (s *SitStand) Settled() { s.at = time.Time{} }

// SkillToggles is when a cast of each combat toggle skill went out, so that a
// second cast within ToggleSettle does not undo the first.
type SkillToggles map[int32]time.Time

// Sent records a cast of skill at now.
func (t *SkillToggles) Sent(skill int32, now time.Time) {
	if *t == nil {
		*t = make(SkillToggles)
	}
	(*t)[skill] = now
}

// Settling reports whether a cast of toggle skill went out within
// ToggleSettle of now: its new state may not have reached the bot yet.
func (t SkillToggles) Settling(skill int32, now time.Time) bool {
	at, ok := t[skill]
	return ok && now.Sub(at) < ToggleSettle
}

// ToggleOn reports whether the bot's toggle skill is on: an effect of it with
// no end (AbnormalStatusUpdate's duration -1).
func ToggleOn(w *botclient.World, skill int32) bool {
	end, ok := w.Buffs[skill]
	return ok && end.IsZero()
}

// IsToggle reports whether skill is one of the kit's toggles: its combat
// toggles or Relax.
func IsToggle(k botclient.ClassKit, skill int32) bool {
	return skill == k.Relax && skill != 0 || slices.ContainsFunc(k.Toggles, func(t botclient.Toggle) bool { return t.Skill == skill })
}
