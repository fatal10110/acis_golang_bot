package partybuffer

import (
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

const (
	// buffRetry is how long a kit buff waits before the same one goes out again
	// on the same target, and a walk that ended unreachable before the next
	// (the present support.go's buffRetry; a copy of buffs').
	buffRetry = time.Minute
	// partyBuffReach is how far from the bot a party member takes its Party
	// buffs: the chants' skillRadius (data/xml/skills/1000-1099.xml, 1007 and
	// 1009). A third copy, with combat's and buffs'.
	partyBuffReach = 1000
	// buffWalkArrive is how near a member the buffer walks: inside
	// partyBuffReach with room for the member's own steps.
	buffWalkArrive = partyBuffReach / 2
	// lapseWindow is how far back BuffsLapsed counts lapsed buffs.
	lapseWindow = time.Hour
)

// Point and Action are botclient's, as in the other packages.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// Key is a buff on one member: what SlotBuffsDue lists as due and BuffHold
// keeps a clock for.
type Key struct{ Target, Skill int32 }

// Hooks are what the party buffer reads from features above it (docs/new-brain.md
// section 5, the upward pairs of partybuffer). Each is a fact of the feature that
// owns it, set by that feature's wire and read when it is called, not when the
// buffer is wired: a feature above is wired after it. A nil one is that feature
// off, and its comment gives the answer then.
type Hooks struct {
	// PartyTrip reports whether the bot's party is on a gatekeeper trip (the
	// party's partyTrip): false, so the buffer walks to a member at any time.
	PartyTrip func() bool
	// TownOf is the town that holds point at (the party's townOf, a town zone of
	// the travel map, else the circle around a town): none, which also ends the
	// stay of Stays, as no town is known to compare the leader's place with: a
	// brain with no party holds no errand back.
	TownOf func(at Point) (Point, bool)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map and the party slot.
	Cfg *botclient.BrainConfig
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Combat casts and answers the facts of the patients; nil is combat off, and
	// no rule then matches.
	Combat *combat.Combat
	// Buffs puts the kit buff up and keeps its record; nil is buffs off, and the
	// combat rebuff then casts nothing and the walk waits for nobody's retry.
	Buffs *buffs.Buffs
	// Rest says whether the gap holds a walk off; nil is rest off, never.
	Rest *rest.Rest
	// Orders says whom the bot assists, follows and whether it stays; nil is
	// orders off, none of them.
	Orders *orders.Orders
	// Walker walks the bot to a member out of reach; nil is no walk.
	Walker *walk.Walker
	// Stand is the brain's one sit/stand toggle, shared with every feature that
	// stands the bot up.
	Stand *kit.SitStand
	// Metrics counts the lapsed buffs; nil counts nothing.
	Metrics *botmetrics.Bot
	// Rand draws the assist delay; nil is the persona's shortest.
	Rand *rand.Rand
	// OnErrand reports whether the bot is on an errand of the kernel's list; nil
	// is none.
	OnErrand func() bool
}

// PartyBuffer is the party buffer of one bot. The brain's goroutine owns it.
type PartyBuffer struct {
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	travel *botclient.TravelMap
	build  func() facts.Build
	combat *combat.Combat
	buffs  *buffs.Buffs
	rest   *rest.Rest
	orders *orders.Orders
	walker *walk.Walker
	stand  *kit.SitStand
	// metrics is the bot's counters; nil counts nothing.
	metrics  *botmetrics.Bot
	rng      *rand.Rand
	onErrand func() bool
	hooks    Hooks

	// walk is the buffer's walk toward a member out of reach (BuffReach).
	walk buffWalk
	// plan is the creature the party leader last attacked (LeaderHit).
	plan plan
	// lapses are the times of the buffs that lapsed within lapseWindow.
	lapses []time.Time
}

// buffWalk is a buffer's walk toward a party member out of its buffs' reach.
type buffWalk struct {
	// id is the member walked to, 0 for none; anchor where it stood when the
	// walk set out, re-anchored once it moved past Follow.Repath.
	id     int32
	anchor Point
	// heldUntil holds the next walk after one ended unreachable.
	heldUntil time.Time
}

// New is the party buffer of the bot in d.World.
func New(d Deps) *PartyBuffer {
	f := &PartyBuffer{
		w: d.World, p: d.Persona, cfg: d.Cfg, build: d.Build, combat: d.Combat, buffs: d.Buffs, rest: d.Rest,
		orders: d.Orders, walker: d.Walker, stand: d.Stand, metrics: d.Metrics, rng: d.Rand, onErrand: d.OnErrand,
	}
	if d.Cfg != nil {
		f.travel = d.Cfg.Travel
	}
	return f
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (f *PartyBuffer) Hooks() *Hooks {
	if f == nil {
		return nil
	}
	return &f.hooks
}

// active reports whether f has what a decision needs: a world, a persona, a
// build and the configuration.
func (f *PartyBuffer) active() bool {
	return f != nil && f.w != nil && f.p != nil && f.build != nil && f.cfg != nil
}

// memberBuff reports whether kit buff bf goes on members other than the caster:
// neither a Self buff nor a cubic summon.
func memberBuff(bf botclient.Buff) bool { return !bf.Self && bf.Cubic == 0 }

// bufferMate reports whether party mate m is a living buffer: its class puts a
// buff on other members at its level (view.ClassBuffs).
func bufferMate(m *botclient.PartyMate) bool {
	return m.HP > 0 && len(view.ClassBuffs(m.ClassID, m.Level)) > 0
}

// slotNames reports whether slot names name: a join's leader or listed member,
// or a lead's listed member (a copy of view's).
func slotNames(slot botclient.Command, name string) bool {
	return slices.Contains(strings.Fields(slot.Arg), name)
}

// BuffsMembers reports whether the bot's kit puts a buff on other members: the
// bot is a buffer. Off: false.
func (f *PartyBuffer) BuffsMembers() bool {
	return f.active() && slices.ContainsFunc(f.build().Kit.Buffs, memberBuff)
}

// SlotBuffsDue lists the (member, skill) pairs where a buff of a living buffer
// member of the bot party slot names (view.ClassBuffs) is due at now (combat's
// BuffDue: missing, or ending within RebuffBefore), on the bot or on a living
// bot member of the slot: the party then waits for the buffer before a fresh
// pull. A buff for other classes (Buff.Members) is due only on those. Off: none.
func (f *PartyBuffer) SlotBuffsDue(slot botclient.Command, now time.Time) []Key {
	if !f.active() {
		return nil
	}
	var kit []botclient.Buff
	for _, m := range f.w.Party.Members {
		if slotNames(slot, m.Name) && bufferMate(m) {
			kit = append(kit, view.ClassBuffs(m.ClassID, m.Level)...)
		}
	}
	if len(kit) == 0 {
		return nil
	}
	var out []Key
	add := func(id, class int32) {
		for _, bf := range kit {
			k := Key{Target: id, Skill: bf.Skill}
			if (len(bf.Members) == 0 || slices.Contains(bf.Members, class)) && !slices.Contains(out, k) && f.combat.BuffDue(id, bf.Skill, now) {
				out = append(out, k)
			}
		}
	}
	s := &f.w.Self
	add(s.ObjectID, s.ClassID)
	for id, m := range f.w.Party.Members {
		if slotNames(slot, m.Name) && m.HP > 0 {
			add(id, m.ClassID)
		}
	}
	return out
}

// BuffHold reports whether a due (member, skill) pair holds the party's fresh
// pulls at now: each pair at most GatherWait from when it fell due, on a clock
// of its own in since, which drops the pairs no longer due. A buff that never
// lands (one the buffer has not learned, AutoLearnSkills off) so ends only its
// own hold, never a later strip's (#949). Off: no hold.
func (f *PartyBuffer) BuffHold(due []Key, since *map[Key]time.Time, now time.Time) bool {
	if !f.active() || since == nil {
		return false
	}
	maps.DeleteFunc(*since, func(k Key, _ time.Time) bool { return !slices.Contains(due, k) })
	if len(due) == 0 {
		return false
	}
	if *since == nil {
		*since = map[Key]time.Time{}
	}
	wait, hold := f.p.Lead.WithDefaults().GatherWait, false
	for _, k := range due {
		t, ok := (*since)[k]
		if !ok {
			t = now
			(*since)[k] = t
		}
		hold = hold || now.Sub(t) < wait
	}
	return hold
}

// Stays reports whether the bot is a buffer staying with its bot party at now,
// so it starts none of the errands the kernel marks stays (the filter
// "bufferStays"): a join member of its bot party, not leading, whose kit puts a
// buff on other members, on no errand already (one under way finishes), out of
// town while its leader is out of town too (in sight, else where it was last
// reported; a leader never reported counts as out of town). In town its errands
// cost the party no buff. Off, or with no TownOf hook (no party to hold it
// back): false.
func (f *PartyBuffer) Stays(now time.Time) bool {
	if !f.active() || f.hooks.TownOf == nil {
		return false
	}
	slot := view.Slot(f.cfg)
	if slot.Kind != botclient.CommandJoin || !view.InBotParty(f.w, slot) || view.Leading(f.w) ||
		f.onErrand != nil && f.onErrand() || f.inTown(f.w.Self.Position(now)) || !f.BuffsMembers() {
		return false
	}
	at, _, ok := f.MateAt(f.w.Party.LeaderID, now)
	return !ok || !f.inTown(at)
}

// inTown reports whether at lies in a town (Hooks.TownOf).
func (f *PartyBuffer) inTown(at Point) bool {
	_, ok := f.hooks.TownOf(at)
	return ok
}

// MateAt is where party member id stands at now: in sight (seen), else where
// PartyMemberPosition last reported it; ok false for neither. Off: none.
func (f *PartyBuffer) MateAt(id int32, now time.Time) (at Point, seen, ok bool) {
	if f == nil || f.w == nil {
		return Point{}, false, false
	}
	if o := f.w.Objects[id]; o != nil {
		return o.Position(now), true, true
	}
	if m := f.w.Party.Members[id]; m != nil && !m.PosAt.IsZero() {
		return m.Pos, false, true
	}
	return Point{}, false, false
}

// dist2 is the squared horizontal distance between two points.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// below reports whether cur is under pct percent of maxV.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(pct)*int64(maxV)
}
