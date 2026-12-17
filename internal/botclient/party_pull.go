package botclient

import (
	"cmp"
	"time"
)

// PartyPolicy is how the bot plays in a party it does not lead (#938), and
// its restraint in its bot party (D59). Every value is a configurable
// default (D6), not a safety boundary.
type PartyPolicy struct {
	// Pull lets a Damage member start a fight with a monster near its
	// leader (rule "pull"); off, it only assists, defends and follows.
	Pull bool
	// PullRange is how far from the leader a monster the member pulls may
	// stand: a member at its slot (Follow.MaxDist) fighting there stays
	// well inside the server's party range (1500, the exp share) and the
	// leader's GatherRange (1200). 0 pulls nothing.
	PullRange int32
	// Restrain (party_restraint) holds a bot under restraint in its bot
	// party, a healer or buffer member or one its party order marks a
	// non-hitter, off any offensive cast or hit on a monster whose level + 5
	// is below its own (underRestraint, restrained), so the party's drop
	// share follows its hitters (D59).
	Restrain bool
}

// defaultPartyPolicy pulls monsters up to 600 from the leader: the follow
// slot's 350 plus a 250 leash, and restrains.
func defaultPartyPolicy() PartyPolicy {
	return PartyPolicy{Pull: true, PullRange: 600, Restrain: true}
}

// defendPlan is the monster the bot last saw hit a party mate (#939): the
// bot attacks it from the alarm's at, while the monster's last hit on a mate
// (seen) is within attackerWindow. The alarm is the plan's own wake-up.
type defendPlan struct {
	alarm
	target int32
	seen   time.Time
}

// mateHit records a hit or hostile cast at now by attacker on target when
// target is a party mate in sight and attacker a monster the bot may fight;
// the bot defends the mate after the persona's assist delay (AssistMin to
// AssistMax; AssistMax 0 never defends). A plan still live keeps its
// monster: a second one waits until the first is gone. Players hitting a
// mate stay under the PvP policy (partyStrike), not here.
func (b *Brain) mateHit(attacker, target int32, now time.Time) {
	if b.persona.AssistMax <= 0 || !b.partyMate(target) || !b.world.monster(attacker) {
		return
	}
	if o := b.world.object(target); o == nil || o.Dead {
		return
	}
	d := &b.defend
	if d.target == attacker {
		d.seen = now
		return
	}
	if b.defendLive(now) || !b.mayFight(attacker, now) {
		return
	}
	delay := b.between(b.persona.AssistMin, b.persona.AssistMax)
	*d = defendPlan{alarm: alarm{at: now.Add(delay), armed: true}, target: attacker, seen: now}
}

// defendLive reports whether the defend plan holds a monster at now: one
// that hit a mate within attackerWindow and that the bot may still fight.
func (b *Brain) defendLive(now time.Time) bool {
	d := &b.defend
	return d.target != 0 && now.Sub(d.seen) <= AttackerWindow && b.mayFight(d.target, now)
}

// defendTarget is the monster to defend a mate against at now, or 0: none
// before the delay is over, and the plan is dropped once stale or out of a
// party.
func (b *Brain) defendTarget(now time.Time) int32 {
	d := b.defend
	if d.target == 0 || now.Before(d.at) {
		return 0
	}
	if !b.world.Party.In() || !b.defendLive(now) {
		b.defend = defendPlan{}
		return 0
	}
	return d.target
}

// fightPending reports whether an assist or a defence is planned at now,
// its delay running or over: either goes ahead of a fresh pull.
func (b *Brain) fightPending(now time.Time) bool {
	a := &b.assist
	return a.target != 0 && now.Sub(a.seen) <= AttackerWindow || b.defendLive(now)
}

// rulePull is the Damage member's pull (#938): out of combat at its follow
// slot, with no assist or defence pending, it attacks the monster nearest
// its leader within PullRange (pullTarget). The leader's assist and a mate's
// defence (rule "assist") and the rest, buff and heal rules go first, so it
// pulls rested and buffed. It pulls nothing while the party's rest gap holds off
// an MP rest (restWithheld).
//
// Each step is one RequestActionUse (stand), a selection or an attack
// through b.fight, at most one per decision through the frame pacer
// (gateNone): the same pacing as rule "farm".
func (b *Brain) rulePull(now time.Time) (Action, bool) {
	id := b.pullTarget(now)
	if id == 0 || b.restWithheld(now) {
		return Action{}, false
	}
	s := &b.world.Self
	switch {
	case s.Sitting:
		return b.toggle(now), true
	case s.Casting(now) || b.castPending(now):
		return Action{}, true
	}
	return b.fight(id, now), true
}

// pullTarget is the monster the member pulls at now, 0 for none: its
// target while the pull is on, else the nearest monster within PullRange
// of the leader once the gate (pullGate) is open, unless the leader's
// gather would hold (pullGathering).
func (b *Brain) pullTarget(now time.Time) int32 {
	lead, ok := b.pullLeader(now)
	if !ok {
		return 0
	}
	if t := b.world.Target; t != 0 && b.mayPull(t, lead, now) {
		return t
	}
	if !b.atSlot(lead, now) || b.pullGathering(lead, now) {
		return 0
	}
	var (
		id int32
		d  int64
	)
	from := b.world.Self.Position(now)
	for k, o := range b.world.Objects {
		if !b.mayPull(k, lead, now) {
			continue
		}
		if dk := dist2(from, o.Position(now)); id == 0 || cmp.Or(cmp.Compare(dk, d), cmp.Compare(k, id)) < 0 {
			id, d = k, dk
		}
	}
	return id
}

// pullLeader is where the leader of the party the bot pulls for stands, ok
// once the gate is open: a Damage member with Pull on, following its party
// leader under no order, out of combat with no assist or defence pending,
// in no duel and on no party trip, its leader in sight, alive and not
// lost, and not moved past Follow.Repath from where the bot took its slot
// (the follow re-path is due).
func (b *Brain) pullLeader(now time.Time) (Point, bool) {
	pol, p, o := &b.persona.Party, &b.world.Party, &b.orders
	if !pol.Pull || pol.PullRange <= 0 || b.persona.Role != RoleDamage {
		return Point{}, false
	}
	if !p.In() || b.leading() || b.followed() != p.LeaderID || o.assist != 0 || o.stay {
		return Point{}, false
	}
	if b.world.Self.InCombat || b.fightPending(now) || b.duel(now).Phase != DuelIdle || b.partyTrip() {
		return Point{}, false
	}
	l := b.world.Objects[p.LeaderID]
	if l == nil || l.Dead || !b.lead.lost.IsZero() {
		return Point{}, false
	}
	v, at := &b.follow, l.Position(now)
	repath := int64(b.persona.Follow.Repath)
	if v.leader != p.LeaderID || !v.anchored || dist2(at, v.anchor) > repath*repath {
		return Point{}, false
	}
	return at, true
}

// atSlot reports whether the bot stands at its follow slot at now: not
// walking to it, no re-path pending, and no farther from the leader at
// lead than the follow's drift distance (MaxDist plus Repath).
func (b *Brain) atSlot(lead Point, now time.Time) bool {
	v, f := &b.follow, &b.persona.Follow
	far := max(int64(f.MaxDist)+int64(f.Repath), 0)
	return !v.traveling && !v.stuck && v.at.IsZero() && dist2(b.world.Self.Position(now), lead) <= far*far
}

// mayPull reports whether id is a monster the member may pull at now: one
// it may fight within PullRange of the leader at lead, but one the
// repeated-death breaker shuns (mayFarm's tests, with the leader for the
// spot).
func (b *Brain) mayPull(id int32, lead Point, now time.Time) bool {
	if !b.world.monster(id) || !b.mayFight(id, now) || b.restrained(id) || b.deathShuns(b.world.Objects[id].NPCID, now) {
		return false
	}
	r := int64(b.persona.Party.PullRange)
	return dist2(b.world.Objects[id].Position(now), lead) <= r*r
}

// pullGathering reports whether a member of a bot party holds its fresh
// pulls the way its leader holds its farm target (gathering): a bot member
// of the slot farther than GatherRange from the leader at lead, at most
// GatherWait from when it fell behind; and a buff of a buffer member of
// the slot due on the party (slotBuffsDue, #949), each at most GatherWait
// on a clock of its own (buffHold). The member cannot read the leader's hold, so it
// measures from the leader's position itself.
func (b *Brain) pullGathering(lead Point, now time.Time) bool {
	l := b.cfg.link
	slot := l != nil && l.party.Kind == CommandJoin
	behind := b.holdSince(slot && b.botsBehind(l.party, lead, now, b.persona.Lead.withDefaults()), &b.pullGatherSince, now)
	var due []buffKey
	if slot {
		due = b.slotBuffsDue(l.party, now)
	}
	return b.buffHold(due, &b.pullBuffSince, now) || behind
}
