package party

import (
	"cmp"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// defendPlan is the monster the bot last saw hit a party mate (#939): the bot
// attacks it from the alarm's At, while the monster's last hit on a mate (seen) is
// within botclient.AttackerWindow. The alarm is the plan's own wake-up.
type defendPlan struct {
	alarm  kit.Alarm
	target int32
	seen   time.Time
}

// pullHold is the clocks of the pull's gather hold (pullGathering): since when a
// bot member of the slot has been behind its leader, and since when each buff due
// on the party has been.
type pullHold struct {
	gatherSince time.Time
	buffSince   map[partybuffer.Key]time.Time
}

// fights reports whether the side has a combat to fight with.
func (p *Party) fights() bool { return p.active() && p.follow.d.Combat != nil }

// MateHit records a hit or hostile cast at now by attacker on target when target
// is a party mate in sight and attacker a monster the bot may fight (the handler
// "mateHit" of Attack and MagicSkillUse): the bot defends the mate after the
// persona's assist delay (AssistMin to AssistMax; AssistMax 0 never defends). A
// plan still live keeps its monster: a second one waits until the first is gone.
// Players hitting a mate stay under the PvP policy (partyStrike), not here. Off:
// nothing.
func (p *Party) MateHit(attacker, target int32, now time.Time) {
	if !p.fights() || p.p.AssistMax <= 0 || !view.PartyMate(p.w, target) || !p.w.Monster(attacker) {
		return
	}
	if o := p.w.Object(target); o == nil || o.Dead {
		return
	}
	d := &p.follow.defend
	if d.target == attacker {
		d.seen = now
		return
	}
	if p.defendLive(now) || !p.follow.d.Combat.MayFight(attacker, now) {
		return
	}
	delay := p.between(p.p.AssistMin, p.p.AssistMax)
	*d = defendPlan{alarm: kit.Alarm{At: now.Add(delay), Armed: true}, target: attacker, seen: now}
}

// defendLive reports whether the defend plan holds a monster at now: one that hit
// a mate within AttackerWindow and that the bot may still fight.
func (p *Party) defendLive(now time.Time) bool {
	d := &p.follow.defend
	return d.target != 0 && now.Sub(d.seen) <= botclient.AttackerWindow && p.follow.d.Combat.MayFight(d.target, now)
}

// DefendTarget is the monster to defend a mate against at now, or 0: none before
// the delay is over, and the plan is dropped once stale or out of a party. It is
// combat's Hooks.DefendTarget. Off: none.
func (p *Party) DefendTarget(now time.Time) int32 {
	if !p.fights() {
		return 0
	}
	d := p.follow.defend
	if d.target == 0 || now.Before(d.alarm.At) {
		return 0
	}
	if !p.w.Party.In() || !p.defendLive(now) {
		p.follow.defend = defendPlan{}
		return 0
	}
	return d.target
}

// DropPlans drops the defend plan, as an order to stay does (orders' Hooks.DropPlans,
// chained after partybuffer's Drop). Off: nothing.
func (p *Party) DropPlans() {
	if p != nil {
		p.follow.defend = defendPlan{}
	}
}

// DefendDue is the time the defend plan's alarm wakes the brain at and whether it
// still does: a wake source of the kernel's. FollowDue (follow.go) is the
// re-path's.
func (p *Party) DefendDue() (time.Time, bool) {
	if p == nil {
		return time.Time{}, false
	}
	return p.follow.defend.alarm.Due()
}

// DefendSpend disarms the defend plan's alarm once its time is not after now.
func (p *Party) DefendSpend(now time.Time) {
	if p != nil {
		p.follow.defend.alarm.Spend(now)
	}
}

// fightPending reports whether an assist or a defence is planned at now, its delay
// running or over: either goes ahead of a fresh pull.
func (p *Party) fightPending(now time.Time) bool {
	f := p.follow.d.PartyBuffer
	return f.Target() != 0 && now.Sub(f.Seen()) <= botclient.AttackerWindow || p.defendLive(now)
}

// duelIdle reports whether the bot is in no duel and has asked for none.
func (p *Party) duelIdle(now time.Time) bool {
	d := p.pvp.DuelRef(now)
	return d == nil || d.Phase == pvp.DuelIdle
}

// Assist is the rule "assist": out of combat, attack the monster seen hitting a
// party mate (DefendTarget, #939), else the creature the leader hit (partybuffer's
// AssistTarget), once the assist delay is over, after a cast in flight (a heal or a
// buff) ends, unless the bot is restrained from it (Combat.Restrained). In combat
// rule "attacked" fights it. Pacing: one frame per decision through the frame
// pacer (a stand-up toggle or Combat.Fight's select, cast or swing). Off: no match.
func (p *Party) Assist(now time.Time) (Action, bool) {
	if !p.fights() {
		return Action{}, false
	}
	c := p.follow.d.Combat
	id := p.DefendTarget(now)
	if id == 0 {
		id = p.follow.d.PartyBuffer.AssistTarget(now)
	}
	if id == 0 || !p.duelIdle(now) || c.Restrained(id) {
		// From a challenge until idle no monster fight starts: a hit on an NPC
		// cancels the duel (docs/pvp/finding.md "Clear of monsters"). Restraint
		// leaves a low monster to the hitters.
		return Action{}, false
	}
	s := &p.w.Self
	switch {
	case s.Sitting:
		return p.stand(now), true
	case s.Casting(now) || c.CastPending(now):
		return Action{}, true
	}
	return c.Fight(id, now), true
}

// Pull is the Damage member's pull (#938): out of combat at its follow slot, with
// no assist or defence pending, it attacks the monster nearest its leader within
// PullRange (pullTarget). The leader's assist and a mate's defence (rule "assist")
// and the rest, buff and heal rules go first, so it pulls rested and buffed. It
// pulls nothing while the party's rest gap holds off an MP rest (Rest.Withheld).
//
// Pacing: each step is one RequestActionUse (stand), a selection or an attack
// through Combat.Fight, at most one per decision through the frame pacer (gateNone):
// the same pacing as rule "farm". Off: no match.
func (p *Party) Pull(now time.Time) (Action, bool) {
	if !p.fights() {
		return Action{}, false
	}
	id := p.pullTarget(now)
	if id == 0 || p.follow.d.Rest.Withheld(now) {
		return Action{}, false
	}
	c, s := p.follow.d.Combat, &p.w.Self
	switch {
	case s.Sitting:
		return p.stand(now), true
	case s.Casting(now) || c.CastPending(now):
		return Action{}, true
	}
	return c.Fight(id, now), true
}

// pullTarget is the monster the member pulls at now, 0 for none: its target while
// the pull is on, else the nearest monster within PullRange of the leader once the
// gate (pullLeader) is open, unless the leader's gather would hold (pullGathering).
func (p *Party) pullTarget(now time.Time) int32 {
	lead, ok := p.pullLeader(now)
	if !ok {
		return 0
	}
	if t := p.w.Target; t != 0 && p.mayPull(t, lead, now) {
		return t
	}
	if !p.atSlot(lead, now) || p.pullGathering(lead, now) {
		return 0
	}
	var (
		id int32
		d  int64
	)
	from := p.w.Self.Position(now)
	for k, o := range p.w.Objects {
		if !p.mayPull(k, lead, now) {
			continue
		}
		if dk := dist2(from, o.Position(now)); id == 0 || cmp.Or(cmp.Compare(dk, d), cmp.Compare(k, id)) < 0 {
			id, d = k, dk
		}
	}
	return id
}

// pullLeader is where the leader of the party the bot pulls for stands, ok once the
// gate is open: a Damage member with Pull on, following its party leader under no
// order, out of combat with no assist or defence pending, in no duel and on no
// party trip, its leader in sight, alive and not lost, and not moved past
// Follow.Repath from where the bot took its slot nor onto another floor than
// there (the follow re-path is due).
func (p *Party) pullLeader(now time.Time) (Point, bool) {
	pol, pt := &p.p.Party, &p.w.Party
	if !pol.Pull || pol.PullRange <= 0 || p.p.Role != botclient.RoleDamage {
		return Point{}, false
	}
	if !pt.In() || view.Leading(p.w) || p.orders.Followed() != pt.LeaderID || p.orders.Assisting() != 0 || p.orders.Staying() {
		return Point{}, false
	}
	if p.w.Self.InCombat || p.fightPending(now) || !p.duelIdle(now) || p.PartyTrip() {
		return Point{}, false
	}
	l := p.w.Objects[pt.LeaderID]
	if l == nil || l.Dead || !p.death.Watch().Lost.IsZero() {
		return Point{}, false
	}
	f, at := &p.follow.slot, l.Position(now)
	repath := int64(p.p.Follow.Repath)
	if f.leader != pt.LeaderID || !f.anchored || dist2(at, f.anchor) > repath*repath || p.otherFloor(l, at, f.anchor, now) {
		return Point{}, false
	}
	return at, true
}

// atSlot reports whether the bot stands at its follow slot at now: not walking to
// it, no re-path pending, no farther from the leader at lead than the follow's
// drift distance (MaxDist plus Repath) and on its floor.
func (p *Party) atSlot(lead Point, now time.Time) bool {
	f, pol := &p.follow.slot, &p.p.Follow
	far := max(int64(pol.MaxDist)+int64(pol.Repath), 0)
	at := p.w.Self.Position(now)
	return !f.traveling && !f.stuck && f.alarm.At.IsZero() && dist2(at, lead) <= far*far &&
		!p.otherFloor(nil, lead, at, now)
}

// mayPull reports whether id is a monster the member may pull at now: one it may
// fight within PullRange of the leader at lead, but one the repeated-death breaker
// shuns or that calls more monsters when hit (rule "farm"'s tests, with the leader
// for the spot): rule "attacked" or "assist" answers one already in the fight.
func (p *Party) mayPull(id int32, lead Point, now time.Time) bool {
	c := p.follow.d.Combat
	if !p.w.Monster(id) || !c.MayFight(id, now) || c.Restrained(id) || p.death.Shuns(p.w.Objects[id].NPCID, now) ||
		datapack.CallsHelpers(p.w.Objects[id].NPCID) {
		return false
	}
	r := int64(p.p.Party.PullRange)
	return dist2(p.w.Objects[id].Position(now), lead) <= r*r
}

// pullGathering reports whether a member of a bot party holds its fresh pulls the
// way its leader holds its farm target (gathering): a bot member of the slot
// farther than GatherRange from the leader at lead (Hooks.BotsBehind: party-spots'
// gather; none: never), at most GatherWait from when it fell behind; and a buff of
// a buffer member of the slot due on the party (PartyBuffer.SlotBuffsDue, #949),
// each at most GatherWait on a clock of its own (PartyBuffer.BuffHold). The member
// cannot read the leader's hold, so it measures from the leader's position itself.
func (p *Party) pullGathering(lead Point, now time.Time) bool {
	slot := p.slot()
	join := slot.Kind == botclient.CommandJoin
	h := &p.follow.pull
	behind := join && p.hooks.BotsBehind != nil && p.hooks.BotsBehind(slot, lead, now)
	behind = p.holdSince(behind, &h.gatherSince, now)
	var due []partybuffer.Key
	if join {
		due = p.follow.d.PartyBuffer.SlotBuffsDue(slot, now)
	}
	return p.follow.d.PartyBuffer.BuffHold(due, &h.buffSince, now) || behind
}

// holdSince reports whether a hold on a condition that is behind now has run less
// than GatherWait: it starts at since, which is cleared once the condition ends.
func (p *Party) holdSince(behind bool, since *time.Time, now time.Time) bool {
	if !behind {
		*since = time.Time{}
		return false
	}
	if since.IsZero() {
		*since = now
	}
	return now.Sub(*since) < p.p.Lead.WithDefaults().GatherWait
}
