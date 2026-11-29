package botclient

import "time"

// stuckEarning is Status.Stuck while the earning mode gave up (earnGaveUp).
const stuckEarning = "stuck: death penalty unaffordable"

// earnWindow is the earning mode's own measure of its kills (#772), owned by
// the brain goroutine on spotVisit. The window opens at the bot's first
// earning claim (claimEarn) and restarts at each kill of its own; it spans
// every earning spot of the mode, as one the bot moves on from (Idle,
// DeathAvoid) or dies at hands it the next: a window per spot would never
// run out. It is counted apart from the outcome log's stay (Outcome.Kills),
// which runs only with an OutcomeQueue.
type earnWindow struct {
	// since is when the window began, zero outside the mode.
	since time.Time
	// hits are the monsters the bot hit in the window that did not die yet:
	// one of them dying is a kill of its own.
	hits map[int32]struct{}
	// stuck is set once the window ran out with no kill (earnGaveUp), at
	// death penalty level penalty; home once the bot's walk to town
	// (holdInTown) ended.
	stuck, home bool
	penalty     int32
	// pause is how long the latest give-up holds the bot before it retries
	// the mode (#820), zero before the first or after a kill or a change of
	// penalty; resume is when that pause ends.
	pause  time.Duration
	resume time.Time
}

// open starts the window at now unless one runs.
func (w *earnWindow) open(now time.Time) {
	if w.since.IsZero() {
		w.since = now
	}
}

// close ends the window: the mode is over.
func (w *earnWindow) close() { w.since, w.hits = time.Time{}, nil }

// earnEvent feeds the earning window with ev, once the world applied it:
// the attackable NPCs the bot hits (a landed melee hit, a cast on them) and
// their deaths, each a kill that restarts the window at now. Outside the
// window it records nothing.
func (b *Brain) earnEvent(ev Event, now time.Time) {
	w, self := &b.spot.earn, b.world.Self.ObjectID
	if w.since.IsZero() {
		return
	}
	hit := func(id int32) {
		if o := b.world.object(id); o == nil || o.Kind != KindNPC || !o.Attackable || o.Summon {
			return
		}
		if w.hits == nil {
			w.hits = make(map[int32]struct{})
		}
		w.hits[id] = struct{}{}
	}
	switch e := ev.(type) {
	case Attack:
		if e.AttackerID != self {
			return
		}
		for _, h := range e.Hits {
			if !h.Missed() {
				hit(h.TargetID)
			}
		}
	case MagicSkillUse:
		if e.CasterID == self && e.TargetID != self {
			hit(e.TargetID)
		}
	case Die:
		if _, ok := w.hits[e.ObjectID]; ok {
			w.since, w.hits, w.pause = now, nil, 0
		}
	case DeleteObject:
		delete(w.hits, e.ObjectID)
	}
}

// earnGaveUp reports whether the earning mode gave up on the bot at now
// (#772): a bot with a death penalty that SpotPolicy.EarnGiveUp of earning
// (earnWindow) brought no kill of its own is too weak for every spot and too
// poor for a Scroll: Recovery, so it would walk between earning spots
// forever. It gives its spot back, claims none and reports itself stuck
// (Status.Stuck) until its death penalty changes, a Scroll: Recovery read
// (it buys one once it can pay, penaltyTrip) or a new death, or its pause
// ends (#820): after SpotPolicy.EarnRetry it retries the mode with a fresh
// window, no longer stuck, through the rules that claim as before. A retry
// that lands no kill either gives up again for twice the pause before,
// up to SpotPolicy.EarnRetryMax; a kill or a change of penalty starts the
// next give-up's pause at EarnRetry again. The window closes once the
// penalty is gone or the bot holds a spot that is not an earning one.
func (b *Brain) earnGaveUp(now time.Time) bool {
	v, s, p := &b.spot, &b.world.Self, &b.persona.Spots
	w := &v.earn
	if w.stuck {
		switch {
		case s.DeathPenalty != w.penalty:
			w.stuck, w.home, w.pause = false, false, 0
		case w.pause > 0 && !now.Before(w.resume):
			// The pause ran out: retry, the window running from now.
			w.stuck, w.home = false, false
			w.open(now)
			return false
		default:
			return true
		}
	}
	switch {
	case w.since.IsZero():
		return false
	case s.DeathPenalty <= 0 || v.farming() && !v.earning:
		w.close()
		w.pause = 0
		return false
	case p.EarnGiveUp <= 0 || now.Sub(w.since) < p.EarnGiveUp:
		return false
	}
	b.leaveSpot()
	w.close()
	prev := w.pause
	if s.DeathPenalty != w.penalty {
		// The penalty changed in the retry: the back-off starts over.
		prev = 0
	}
	w.pause = earnPause(prev, p.EarnRetry, p.EarnRetryMax)
	w.stuck, w.home, w.penalty, w.resume = true, false, s.DeathPenalty, now.Add(w.pause)
	return true
}

// earnPause is the pause of a give-up that follows one of prev (0 for the
// first): retry, then twice prev up to limit, or retry itself when limit is
// below it. A retry of 0 never ends the pause.
func earnPause(prev, retry, limit time.Duration) time.Duration {
	if retry <= 0 {
		return 0
	}
	if prev <= 0 {
		return retry
	}
	return min(2*prev, max(limit, retry))
}

// holdInTown walks a stuck bot (earnGaveUp) to the town nearest it, through
// the walker (goTo: one MoveBackwardToLocation per checked segment through
// the frame pacer), and holds it there: once the walk ended, arrived or not,
// it sends nothing more and leaves the turn to the rules after it. The idle
// drift (ruleIdle, idleCenter) then stays around the town: the walk's end
// moves the anchor there, which last stood at the spot given up. With no
// town known it holds where it stands.
func (b *Brain) holdInTown(now time.Time) (Action, bool) {
	w := &b.spot.earn
	if w.home {
		return Action{}, false
	}
	at := b.world.Self.Position(now)
	if t := b.nearestTown(at); t != nil {
		if a, st := b.goTo(*t, townArrive, walkPlace, now); st == walkWalking {
			return a, true
		}
		at = *t
	}
	w.home, b.anchor = true, at
	return Action{}, false
}
