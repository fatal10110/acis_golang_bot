package errand

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// Leash is where a member of a player's party stands toward its leader's
// town (party's townLeash).
type Leash uint8

const (
	// LeashNone: not a member of a player's party, out of town, or its
	// leader's place unknown: the rules as before.
	LeashNone Leash = iota
	// LeashTown: it and its leader stand in one town.
	LeashTown
	// LeashLeft: it stands in a town its leader's place is outside of, in
	// the field or in another town.
	LeashLeft
)

// Party is what the approach asks the party feature (docs/new-brain.md
// section 5, D71 use 5): declared here, implemented by party, wired by the
// kernel. The Visitor's Party is nil while the party is off, and a nil one is
// no leash and every spawn allowed.
type Party interface {
	// TownLeash is where the bot stands toward its leader's town at now.
	TownLeash(now time.Time) Leash
	// SpawnWalk is the test of the NPC spawns the bot may walk to out of
	// sight at now: any for a bot that is no member of a player's party,
	// else only those of the town it and its leader stand in, none
	// elsewhere (#941).
	SpawnWalk(now time.Time) func(botclient.Point) bool
}

// Config is what the approach reads from the brain, which replaces the
// fields of botclient's Brain that visit.go reads (docs/new-brain.md section
// 5): each optional one nil is the feature that owns it off.
type Config struct {
	// World is the bot's world model, and Walker the walker the visit walks
	// through; both are required.
	World  *botclient.World
	Walker *walk.Walker
	// Cfg is the bot's configuration: its travel map (nil: no NPC is walked
	// to out of sight) and its party slot.
	Cfg *botclient.BrainConfig
	// Stand is the sit/stand toggle that stands the bot up (kit.SitStand's
	// Action); nil sends none.
	Stand func(now time.Time) botclient.Action
	// AppearedAt is when the bot last appeared at a landing point (the
	// kernel's appearedAt); nil is never.
	AppearedAt func() time.Time
	// Following reports whether the bot was told to follow a commander
	// (orders.follow is set); nil is not told. A bot told to follow stays
	// with its commander and walks to no NPC out of sight.
	Following func() bool
	// Party is the party's answers; nil while the party is off.
	Party Party
}

// Visitor is the approach to an NPC: it picks the NPC to visit and takes a
// Visit on to the NPC's page. It is owned by the brain's goroutine and holds
// no state of its own: what an approach remembers lives in its Visit.
type Visitor struct {
	c Config
}

// NewVisitor is the visitor of the brain c describes.
func NewVisitor(c Config) *Visitor { return &Visitor{c: c} }

// SetParty sets the party's answers once the party is wired, after the visitor
// was built (Config.Party is set at construction, before the party exists): the
// kernel's wire call. A nil party, or a nil *party.Party in it, is the party off.
func (r *Visitor) SetParty(p Party) {
	if r != nil {
		r.c.Party = p
	}
}

// leash is where the bot stands toward its leader's town at now, none without
// a party.
func (r *Visitor) leash(now time.Time) Leash {
	if r.c.Party == nil {
		return LeashNone
	}
	return r.c.Party.TownLeash(now)
}

// SpawnWalk is the test of the spawns the bot may walk to, any without a
// party: the shop's pick reads it too, which has no leash or follow check of
// its own. A nil Visitor walks to none.
func (r *Visitor) SpawnWalk(now time.Time) func(botclient.Point) bool {
	if r == nil {
		return func(botclient.Point) bool { return false }
	}
	if r.c.Party == nil {
		return func(botclient.Point) bool { return true }
	}
	return r.c.Party.SpawnWalk(now)
}

// Pick is a visit to the nearest NPC of the templates npcs in sight, else to
// the nearest of their spawns within reach (from the travel map), reporting
// whether there is one. A member of a party other than its own bot party
// stays with its party and a bot told to follow stays with its commander:
// neither walks to an NPC out of sight (docs/parties/members.md, "Errands in
// a bot party"), but for a member of a player's party standing in its
// leader's town, which walks to any of that town's (Party.SpawnWalk); one
// whose leader left its town visits none (#941).
func (r *Visitor) Pick(npcs []int32, reach int32, now time.Time) (Visit, bool) {
	if r == nil {
		return Visit{}, false
	}
	leash := r.leash(now)
	if leash == LeashLeft {
		return Visit{}, false
	}
	w := r.c.World
	from := w.Self.Position(now)
	var best Visit
	bestDist := int64(math.MaxInt64)
	for _, npcID := range npcs {
		if id := view.NearestNPC(w, npcID, from, now); id != 0 {
			at := w.Objects[id].Position(now)
			if d := horizontal2(from, at); d < bestDist || best.obj == 0 {
				best, bestDist = Visit{npcID: npcID, at: at, obj: id}, d
			}
		}
	}
	if !best.Active() && r.mayWalkOut(leash) {
		travel := r.c.Cfg.Travel
		reachSq := int64(reach) * int64(reach)
		walkable := r.SpawnWalk(now)
		for _, npcID := range npcs {
			for _, at := range travel.Spawns()[npcID] {
				if d := horizontal2(from, at); d <= reachSq && d < bestDist && walkable(at) {
					best, bestDist = Visit{npcID: npcID, at: at}, d
				}
			}
		}
	}
	return best, best.Active()
}

// mayWalkOut reports whether the bot may walk to an NPC out of sight: the
// travel map is there, and the bot is not a member of another party or told
// to follow, or it stands with its leader in town (leash).
func (r *Visitor) mayWalkOut(leash Leash) bool {
	c := &r.c
	if c.Cfg == nil || c.Cfg.Travel == nil {
		return false
	}
	slot := view.Slot(c.Cfg)
	free := (!c.World.Party.In() || view.InBotParty(c.World, slot)) && (c.Following == nil || !c.Following())
	return free || leash == LeashTown
}

// Approach is the next packet of visit v short of the NPC's page: a walk
// toward its spawn while it is out of sight, then a walk to a stand point
// with an open straight line to it when there is none yet, then a selection
// and a talk. It reports false when the visit is over without a page: the NPC
// is not at its spawn, the walk there is unreachable or the clicks ran out,
// which of the three in v.Why. The bot stands up first. Walks go through the
// walker (GoTo); clicks are bounded by visitClicks. While the answer to the
// last click is awaited it returns no packet and true; an answer that does
// not come ends the wait, and the click goes again (the server refused in
// silence; the errand's own timeout, ER2, is its give-up).
func (r *Visitor) Approach(v *Visit, now time.Time) (botclient.Action, bool) {
	if r == nil || v == nil {
		return botclient.Action{}, false
	}
	w := r.c.World
	s := &w.Self
	if v.obj != 0 {
		if o := w.Object(v.obj); o == nil || o.Dead {
			// Out of sight (a teleport clears the world): look again.
			v.obj, v.opened, v.waitUntil = 0, false, time.Time{}
			v.stand, v.standFor, v.noLine, v.failedAt = botclient.Point{}, botclient.Point{}, false, time.Time{}
		}
	}
	if v.obj == 0 {
		v.obj = view.NearestNPC(w, v.npcID, v.at, now)
	}
	if v.obj == 0 {
		return r.walkTo(v, now)
	}
	if !v.waitUntil.IsZero() && now.Before(v.waitUntil) {
		return botclient.Action{}, true
	}
	// Unanswered: the server refused in silence; click again.
	v.waitUntil = time.Time{}
	if a, ok := r.closeIn(v, visitArrive, now); ok {
		return a, true
	}
	if v.clicks >= visitClicks {
		v.why = ReasonClicks
		return botclient.Action{}, false
	}
	if s.Sitting {
		return r.stand(now), true
	}
	from := s.Position(now)
	if w.Target != v.obj {
		return selectAction(v.obj, from), true
	}
	r.c.Walker.Talking(w.Object(v.obj).Position(now), now)
	return talkAction(v.obj, from), true
}

// stand is the toggle that stands the bot up, none without Config.Stand.
func (r *Visitor) stand(now time.Time) botclient.Action {
	if r.c.Stand == nil {
		return botclient.Action{}
	}
	return r.c.Stand(now)
}

// appearedAt is when the bot last appeared at a landing point.
func (r *Visitor) appearedAt() time.Time {
	if r.c.AppearedAt == nil {
		return time.Time{}
	}
	return r.c.AppearedAt()
}

// walkTo is the next segment of visit v toward its NPC's spawn, through the
// walker. It reports false once the bot is within visitArrive of the spawn
// and visitLook passed since the bot appeared (the NPC is not there), or when
// the walk there is unreachable. A spawn off the bot's ground, in a pocket of
// a stall or counter no walk enters, is walked to by the bot's ground nearest
// it within talkReach, where a click still talks (#253).
func (r *Visitor) walkTo(v *Visit, now time.Time) (botclient.Action, bool) {
	wk := r.c.Walker.Size()
	if v.walkAt == (botclient.Point{}) {
		v.walkAt = v.at
		if g, ok := wk.GroundNear(r.c.World.Self.Position(now), v.at, talkReach); ok && horizontal2(g, v.at) > walk.Slop*walk.Slop {
			v.walkAt = g
		}
	}
	a, st := wk.GoTo(v.walkAt, visitArrive, walk.Place, now)
	switch st {
	case walk.Unreachable:
		v.why = ReasonUnreachable
		return botclient.Action{}, false
	case walk.Arrived:
		if now.Before(r.appearedAt().Add(visitLook)) {
			return botclient.Action{}, true
		}
		v.why = ReasonNotAtSpawn
		return botclient.Action{}, false
	}
	return a, true
}

// closeIn is the next segment toward a stand point of visit v's NPC in sight.
// A click on the NPC walks the bot straight at it, never routed, and a closed
// line ends that walk blocked (creature.go, MoveToPawn), so the bot clicks
// only from within arrive with the straight line open, and else walks first,
// through the walker, to the stand point nearest it within visitTalkRange
// with an open line (nav StandLine), or with none, to its talk point
// (Walker.TalkPoint). It reports false once the bot may click, or when no
// stand point or walk there holds: the clicks are tried then, bounded by
// visitClicks. A walk to a talk point that ends unreachable is not clicked
// past, since the straight approach from afar ends blocked: the visit waits
// out the walker's walkRetry and walks again, each failed walk (each
// unreachable end, by the walker's EndedAt) spending a click.
func (r *Visitor) closeIn(v *Visit, arrive float64, now time.Time) (botclient.Action, bool) {
	w := r.c.World
	from := w.Self.Position(now)
	to := w.Object(v.obj).Position(now)
	wk := r.c.Walker.Size()
	if !wk.TalkFailed() && float64(horizontal2(from, to)) <= arrive*arrive && wk.LineOpen(from, to) {
		return botclient.Action{}, false
	}
	if wk.TalkFailed() || v.stand == (botclient.Point{}) || horizontal2(to, v.standFor) > walk.SameDest*walk.SameDest {
		// A new stand point: none yet, the NPC moved, or the last click from
		// the old one ended blocked short of the NPC.
		wk.ClearTalkFailed()
		st, ok := wk.StandPoint(from, to, visitTalkRange, nav.StandLine, 0)
		v.noLine = !ok
		if !ok {
			// No open line: a click from within talkReach ends blocked
			// short of the NPC and still talks; one from further away
			// ends blocked across the town (#253).
			if st, ok = wk.TalkPoint(from, to, talkReach); !ok {
				return botclient.Action{}, false
			}
		}
		v.stand, v.standFor = st, to
	}
	a, st := wk.GoTo(v.stand, walk.Slop, walk.Talk, now)
	switch {
	case st == walk.Unreachable && v.noLine:
		// A retry whose plan fails at once ends within the same GoTo, with
		// no walking in between: its fresh EndedAt still spends a click.
		if ended := wk.EndedAt(); !ended.Equal(v.failedAt) {
			v.failedAt = ended
			v.clicks++
		}
		return botclient.Action{}, v.clicks < visitClicks
	case st != walk.Walking:
		return botclient.Action{}, false
	}
	return a, true
}
