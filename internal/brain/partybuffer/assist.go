package partybuffer

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// plan is the creature the party leader last attacked: the bot attacks it from
// the alarm's At, while the leader's last hit on it (seen) is within
// botclient.AttackerWindow. The alarm is the plan's own wake-up.
type plan struct {
	alarm  kit.Alarm
	target int32
	seen   time.Time
}

// assisted is whom the bot assists: the commander it was told to assist (the
// panel's order), else the leader of its party when that is another; 0 for
// nobody. A brain with no orders reads the party's leader alone.
func (f *PartyBuffer) assisted() int32 {
	if id := f.orders.Assisting(); id != 0 {
		return id
	}
	if p := &f.w.Party; p.In() && p.LeaderID != f.w.Self.ObjectID {
		return p.LeaderID
	}
	return 0
}

// Event is the handler "leaderHit" of Attack and MagicSkillUse, after the world
// applied them: the attack (its first hit is the swing's target, a pole's others
// are splash) or hostile cast of the one the bot assists is the assist plan
// (LeaderHit). Off: nothing.
func (f *PartyBuffer) Event(ev botclient.Event, now time.Time) {
	switch e := ev.(type) {
	case botclient.Attack:
		if len(e.Hits) > 0 {
			f.LeaderHit(e.AttackerID, e.Hits[0].TargetID, now)
		}
	case botclient.MagicSkillUse:
		f.LeaderHit(e.CasterID, e.TargetID, now)
	}
}

// LeaderHit records the attack or hostile cast on target at now of the one the
// bot assists (assisted: its party leader, or a commander), which the bot assists
// after the persona's assist delay. A target the bot may not fight (a party
// member healed, a player the PvP policy leaves alone) is no assist. Off:
// nothing.
func (f *PartyBuffer) LeaderHit(attacker, target int32, now time.Time) {
	if !f.active() || f.combat == nil {
		return
	}
	lead := f.assisted()
	if f.p.AssistMax <= 0 || lead == 0 || attacker != lead || !f.combat.MayFight(target, now) {
		return
	}
	if f.plan.target == target {
		f.plan.seen = now
		return
	}
	delay := f.p.AssistMin
	if f.rng != nil {
		delay = view.Between(f.rng, f.p.AssistMin, f.p.AssistMax)
	}
	f.plan = plan{alarm: kit.Alarm{At: now.Add(delay), Armed: true}, target: target, seen: now}
}

// AssistTarget is the creature to assist the leader against at now, or 0: the
// plan's, once the assist delay is over, dropped when the leader's last hit on it
// is older than the attacker window, the assist is off or the bot may not fight
// it. combat's Hooks.AssistTarget and party's row "assist" read it. Off: 0.
func (f *PartyBuffer) AssistTarget(now time.Time) int32 {
	if !f.active() || f.combat == nil {
		return 0
	}
	a := f.plan
	if a.target == 0 || now.Before(a.alarm.At) {
		return 0
	}
	if now.Sub(a.seen) > botclient.AttackerWindow || f.assisted() == 0 || !f.combat.MayFight(a.target, now) {
		f.plan = plan{}
		return 0
	}
	return a.target
}

// Target is the plan's creature as it stands, 0 for none, with no delay and no
// expiry: the creature a step on the leader's target goes on (orders'
// Hooks.AssistTarget). Off: 0.
func (f *PartyBuffer) Target() int32 {
	if f == nil {
		return 0
	}
	return f.plan.target
}

// Seen is when the leader last hit the plan's creature; the zero time for none.
// Off: the zero time.
func (f *PartyBuffer) Seen() time.Time {
	if f == nil {
		return time.Time{}
	}
	return f.plan.seen
}

// Drop drops the assist plan, as an order to stay does. Off: nothing.
func (f *PartyBuffer) Drop() {
	if f != nil {
		f.plan = plan{}
	}
}

// LeaderEngaged reports whether the leader of the bot's bot party attacked or cast
// at a creature the bot may fight within the attacker window of now: the assist
// plan LeaderHit keeps (#976). A commander's hit, a player's party and assist off
// (AssistMax 0) are no engage. Off: false.
func (f *PartyBuffer) LeaderEngaged(now time.Time) bool {
	if !f.active() || f.combat == nil {
		return false
	}
	a := f.plan
	return a.target != 0 && now.Sub(a.seen) <= botclient.AttackerWindow && view.InBotParty(f.w, view.Slot(f.cfg)) &&
		f.assisted() == f.w.Party.LeaderID && f.combat.MayFight(a.target, now)
}

// Due is the time the plan's alarm wakes the brain at and whether it still does:
// the wake source of the assist.
func (f *PartyBuffer) Due() (time.Time, bool) {
	if f == nil {
		return time.Time{}, false
	}
	return f.plan.alarm.Due()
}

// Spend disarms the plan's alarm once its time is not after now.
func (f *PartyBuffer) Spend(now time.Time) {
	if f != nil {
		f.plan.alarm.Spend(now)
	}
}
