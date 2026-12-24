package arena

import (
	"log/slog"
	"math"
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Action and Point are botclient's, named here for the signatures.
type (
	Action = botclient.Action
	Point  = botclient.Point
)

// ErrandName is the arena trip's name as an errand: the kernel's list holds it among
// the counted errands (the status shows none for it, and the party's town hold reads
// the trip through Hooks.ArenaTrip).
const ErrandName = "arena"

// The arena trip's figures, copies of botclient's (pvp_arena.go): every arenaEvery,
// give or take arenaJitter, the bot goes to an arena; it leaves after arenaAlone
// alone or arenaStay in all. arenaArrive is how close to the arena's middle a walk
// there ends; arenaLanding how far from it a gatekeeper's landing may lie: the
// Colosseum's (Aden's gatekeeper, 146440 46723) lies about 3060 from its middle, past
// the store town's radius.
const (
	arenaEvery   = 90 * time.Minute
	arenaJitter  = 15 * time.Minute
	arenaAlone   = 5 * time.Minute
	arenaStay    = 20 * time.Minute
	arenaArrive  = 100
	arenaLanding = 3500
)

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the Arenas mode and the spots' reach are read when
	// a rule runs. Cfg is the brain's configuration: the travel map's arenas and the
	// first trip's delay.
	Persona *botclient.Persona
	Cfg     *botclient.BrainConfig
	// Rand draws the trip's jitter, the brain's own source (D35): nil draws none.
	Rand *rand.Rand
	// Walker is the kernel's walker; nil is a walk that goes nowhere.
	Walker *walk.Walker
	// Trip is the gatekeeper trip the arena plans and runs, SupplyTrip and Spots the
	// errands the arena waits for, Status the nearest town, Combat the fight, Pvp the
	// arena ground and the guard's Esc, Party whether a party carries the bot. Each nil
	// is that feature off: no trip planned, none under way, no spot, no town, no
	// fight, no ground, none carried.
	Trip       *trip.Trip
	SupplyTrip *supplytrip.SupplyTrip
	Spots      *spots.Spots
	Status     *status.Status
	Combat     *combat.Combat
	Pvp        *pvp.Pvp
	Party      *party.Party
	// Build is the kernel's build fact, which the stand levels are read from; nil is
	// the empty build.
	Build func() facts.Build
	// Stand is the brain's one sit/stand toggle, nil for none.
	Stand *kit.SitStand
	Log   *slog.Logger
}

// tripState is the bot's arena trip: when the next one is due, when this one started
// (zero for none), its arena (1-based, the travel map's arenas), the arena's middle
// and where the bot set out from, whether the travel errand carries it by gatekeeper
// now (gate) or did (gated), when it got inside by pvp.ArenaEdge, since when it is
// alone there, and its leave: leaving from the decision to go, stopAt the stop
// move's time. died is set by an arena death that keeps the trip: the restart's
// teleport does not end it, the bot walks back.
type tripState struct {
	due, since time.Time
	arena      int
	to, from   Point
	gate       bool
	gated      bool
	inside     time.Time
	alone      time.Time
	leaving    bool
	stopAt     time.Time
	died       bool
}

// Arena is the arena trip of one bot, owned by the brain's goroutine.
type Arena struct {
	d Deps
	t tripState
}

// New returns the arena trip of a bot. A Deps with no world, persona or
// configuration is a trip that never starts.
func New(d Deps) *Arena { return &Arena{d: d} }

// on reports whether the arena has what it reads.
func (a *Arena) on() bool {
	return a != nil && a.d.World != nil && a.d.Persona != nil && a.d.Cfg != nil
}

// info logs a line of the arena, none without a log.
func (a *Arena) info(msg string, args ...any) {
	if a.d.Log != nil {
		a.d.Log.Info(msg, args...)
	}
}

// Active reports whether an arena trip is under way: pvp's ArenaActive and the party's
// ArenaTrip. Off: no.
func (a *Arena) Active() bool { return a != nil && !a.t.since.IsZero() }

// End ends the arena trip at now and arms the next one: pvp's ArenaEnd (the fifth
// death in an hour, a karma bot outside its arena) and the trip's own end. Off:
// nothing.
func (a *Arena) End(now time.Time) {
	if !a.on() {
		return
	}
	a.t = tripState{}
	a.arm(now)
}

// Died keeps an arena death that keeps the trip: the restart's teleport does not end
// it, the bot walks back. Pvp's ArenaDied. Off: nothing.
func (a *Arena) Died() {
	if a != nil {
		a.t.died = true
	}
}

// arm arms the next arena trip arenaEvery from now, give or take arenaJitter.
func (a *Arena) arm(now time.Time) {
	var jitter time.Duration
	if a.d.Rand != nil {
		jitter = time.Duration(a.d.Rand.Int64N(int64(2*arenaJitter)+1)) - arenaJitter
	}
	a.t.due = now.Add(arenaEvery + jitter)
}

// zones are the travel map's arenas, none without a travel map.
func (a *Arena) zones() []datapack.Zone {
	if !a.on() || a.d.Cfg.Travel == nil {
		return nil
	}
	return a.d.Cfg.Travel.Zones().Arenas
}

// arenaAt is where p stands in the arenas: its 1-based arena (0 for none) and its edge.
func (a *Arena) arenaAt(p Point) (arena int, edge float64) { return a.d.Pvp.ArenaAt(p) }

// middle is the middle of arena z at height h: its vertex ring's mean, which for a box
// is its centre.
func middle(z datapack.Zone, h int32) Point {
	var x, y float64
	for _, v := range z.Ring {
		x += float64(v.X)
		y += float64(v.Y)
	}
	n := float64(max(len(z.Ring), 1))
	return Point{X: int32(math.Round(x / n)), Y: int32(math.Round(y / n)), Z: h}
}

// nearest is the travel map's arena whose middle lies nearest p (1-based, 0 for none)
// and that middle.
func (a *Arena) nearest(p Point) (int, Point) {
	best, at := 0, Point{}
	var bestD int64
	for i, z := range a.zones() {
		mid := middle(z, p.Z)
		if d := horizontal2(p, mid); best == 0 || d < bestD {
			best, at, bestD = i+1, mid, d
		}
	}
	return best, at
}

// deepest is the travel map's arena whose middle lies farthest from its edge (1-based,
// 0 for none) and that middle at height h: the Colosseum, about 1370 from an edge
// against about 490 for Dion, Gludin and Giran (docs/pvp/guards.md "Arena edge").
func (a *Arena) deepest(h int32) (int, Point) {
	best, at := 0, Point{}
	var bestEdge float64
	for i, z := range a.zones() {
		mid := middle(z, h)
		if e := pvp.ZoneEdge(z, mid); best == 0 || e > bestEdge {
			best, at, bestEdge = i+1, mid, e
		}
	}
	return best, at
}

// longCastRow reports whether the bot plays a row whose damage steps the arena-edge
// guard holds in a square arena (docs/pvp/guards.md "Arena edge"): the OM row, a mystic
// row with no spiritshot expected charged (its hit times 1/0.70 longer), or a row that
// shoots (a scout's bow branch, an archer row: Power Shot, Stunning Shot).
func (a *Arena) longCastRow() bool {
	row, ok := charmodel.ClassRow(a.d.World.Self.ClassID, view.BowEquipped(a.d.World, a.d.Cfg.Travel))
	switch {
	case !ok || row.Archetype() == charmodel.Melee:
		return false
	case row.ID == "OM" || row.Shoots():
		return true
	}
	return !a.d.Combat.SpiritshotCharged()
}

// pick sets the arena trip starting at now from from on its arena: a long-cast row's
// the deepest arena when its walk reaches it (walkReach) or a gatekeeper trip there
// plans now (planGate), else the nearest arena.
func (a *Arena) pick(from Point, now time.Time) {
	t, tr := &a.t, a.d.Trip
	i, to := a.nearest(from)
	if a.longCastRow() {
		if d, dto := a.deepest(from.Z); d != i {
			t.arena, t.to = d, dto
			if a.walkReach(from, dto) {
				return
			}
			onward := tr.Onward()
			if a.planGate(now) {
				return
			}
			tr.SetOnward(onward)
		}
	}
	t.arena, t.to = i, to
}

// walkReach reports whether the bot walks from at to to: both on the navigation, within
// SpotPolicy.MaxTravel in a straight line, in one SCC.
func (a *Arena) walkReach(at, to Point) bool {
	if a.d.Walker == nil {
		return false
	}
	from, ok := a.d.Walker.Locate(at)
	if !ok {
		return false
	}
	dst, ok := a.locatePlace(to)
	reach := int64(a.d.Persona.Spots.MaxTravel)
	if !ok || horizontal2(at, to) > reach*reach {
		return false
	}
	_, ok = a.d.Spots.NavDistance(from, dst)
	return ok
}

// onFoot reports whether the bot at at is in walking reach of town: both on the
// navigation, in one SCC and within Spots.MaxTravel in straight line, as the trip search
// walks. Off the navigation the walker decides.
func (a *Arena) onFoot(at, town Point) bool {
	if a.d.Walker == nil || a.d.Walker.Nav() == nil {
		return true
	}
	from, ok := a.d.Walker.Locate(at)
	if !ok {
		return true
	}
	to, ok := a.locatePlace(town)
	if !ok {
		return true
	}
	reach := int64(a.d.Persona.Spots.MaxTravel)
	if horizontal2(at, town) > reach*reach {
		return false
	}
	_, ok = a.d.Spots.NavDistance(from, to)
	return ok
}

// locatePlace is the walker's Locate for a static place, the same for every bot (a
// gatekeeper, a landing, an arena's middle): the hierarchy's place table answers it
// after the first time.
func (a *Arena) locatePlace(p Point) (walk.NavPoint, bool) {
	w := a.d.Walker
	if w == nil || w.Nav() == nil {
		return walk.NavPoint{}, false
	}
	cell, ok := w.Plan().Locate(location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)})
	if !ok {
		return walk.NavPoint{}, false
	}
	m, err := w.Nav().Hier.LocatePlace(cell)
	if err != nil {
		return walk.NavPoint{}, false
	}
	p.Z = int32(cell.Z)
	return walk.NavPoint{At: p, M: m}, true
}

// ready reports whether an arena trip may start at now: the bot farms at its spot,
// leads no party nor follows one, is carried by none (#957), is out of combat, has no
// karma (everyone's target there, docs/pvp/karma.md) and is on no other trip.
func (a *Arena) ready(now time.Time) bool {
	v, s := a.d.Spots.Farm(), &a.d.World.Self
	return (v.Held || v.Beside) && v.Arrived && !view.InBotParty(a.d.World, view.Slot(a.d.Cfg)) && !a.d.Party.Carried() &&
		!s.InCombat && s.Karma == 0 && !a.d.SupplyTrip.Active() && !a.d.Trip.Active() && a.d.Pvp.Duel(now).Phase == pvp.DuelIdle
}

// Rule is the arena trip (rule "arena"), a rule 9 errand after the supply trip: due and
// ready, the bot releases its spot (as a supply trip, D16) and goes to its arena
// (pick, walk), unless that arena is out of walking reach and its adena does not pay
// the fare there and the way back (pays, #947): then the trip is skipped until the next
// is due; inside it by pvp.ArenaEdge it holds every later rule while it stays (the fight
// rule attacks), and leaves after arenaAlone with no other player inside or arenaStay in
// all. Walks are the walker's (the frame pacer); a gatekeeper trip is the travel
// errand's (the bypass gate, Travel.Gap). Off: no match.
func (a *Arena) Rule(now time.Time) (Action, bool) {
	if !a.on() {
		return Action{}, false
	}
	t := &a.t
	if !a.d.Persona.PvP.Arenas || a.d.Cfg.Travel == nil || len(a.zones()) == 0 {
		return Action{}, false
	}
	if !t.active() {
		if t.due.IsZero() {
			if d := a.d.Cfg.ArenaFirst; d > 0 {
				t.due = now.Add(d)
			} else {
				a.arm(now)
			}
			return Action{}, false
		}
		if now.Before(t.due) || !a.ready(now) {
			return Action{}, false
		}
		from := a.d.World.Self.Position(now)
		*t = tripState{due: t.due, since: now, from: from}
		a.pick(from, now)
		if !t.gate && !a.onFoot(from, t.to) && !a.pays(from, t.to) {
			a.info("arena: skipped, its adena pays no way back from the arena's town to a spot of its level",
				"char_level", a.d.World.Self.Level, "adena", view.Adena(a.d.World))
			a.End(now)
			return Action{}, false
		}
		a.d.Spots.Leave()
	}
	if t.leaving {
		return a.leave(now)
	}
	if arena, edge := a.arenaAt(a.d.World.Self.Position(now)); arena == t.arena && edge >= pvp.ArenaEdge {
		// Back on its feet inside (a resurrection): no restart to walk back from.
		t.died = t.died && a.d.World.Self.Dead
		if t.inside.IsZero() {
			t.inside = now
		}
		if a.company(now) {
			t.alone = time.Time{}
		} else if t.alone.IsZero() {
			t.alone = now
		}
		if a.over(now) {
			t.leaving = true
			return a.leave(now)
		}
		return Action{}, true
	}
	return a.walk(now)
}

func (t *tripState) active() bool { return !t.since.IsZero() }

// over reports whether the arena trip's stay is over at now: inside arenaStay in all,
// or alone there arenaAlone.
func (a *Arena) over(now time.Time) bool {
	t := &a.t
	return t.active() && !t.inside.IsZero() && (now.Sub(t.inside) >= arenaStay || !t.alone.IsZero() && now.Sub(t.alone) >= arenaAlone)
}

// LeaveRule is the arena trip's leave once its stay is over (rule "arena leave"), ahead
// of the attacked rule: the leave stops the fight in flight, so an attack must not
// start it again. Off: no match.
func (a *Arena) LeaveRule(now time.Time) (Action, bool) {
	if !a.on() {
		return Action{}, false
	}
	t := &a.t
	if !t.leaving && !a.over(now) {
		return Action{}, false
	}
	t.leaving = true
	return a.leave(now)
}

// company reports whether another live player stands in the trip's arena at now.
func (a *Arena) company(now time.Time) bool {
	want := a.t.arena
	for id, o := range a.d.World.Objects {
		if o.Kind != botclient.KindPlayer || o.Dead || id == a.d.World.Self.ObjectID {
			continue
		}
		if at, _ := a.arenaAt(o.Position(now)); at == want {
			return true
		}
	}
	return false
}

// walk takes the bot to the trip's arena: by gatekeeper when the arena is out of walking
// reach (onFoot) or the walker answers it unreachable, once, through the travel errand,
// else on foot to its middle. A trip that can get nowhere ends.
func (a *Arena) walk(now time.Time) (Action, bool) {
	t, tr := &a.t, a.d.Trip
	if t.gate {
		if !tr.Active() && (tr.Onward() == 0 || !a.planGate(now)) {
			t.gate = false
		} else {
			return tr.Rule(now)
		}
	}
	if !t.gated && !a.onFoot(a.d.World.Self.Position(now), t.to) && a.planGate(now) {
		return tr.Rule(now)
	}
	act, st := a.goTo(t.to, now)
	switch st {
	case walk.Walking:
		return act, true
	case walk.Unreachable:
		if !t.gated && a.planGate(now) {
			return tr.Rule(now)
		}
	case walk.Arrived:
		if at, _ := a.arenaAt(a.d.World.Self.Position(now)); at == t.arena {
			return Action{}, true
		}
	}
	a.End(now)
	return Action{}, false
}

// goTo walks to dest by the kernel's walker, which a brain without one never reaches.
func (a *Arena) goTo(dest Point, now time.Time) (Action, walk.Status) {
	if a.d.Walker == nil {
		return Action{}, walk.Unreachable
	}
	return a.d.Walker.GoTo(dest, arenaArrive, walk.Place, now)
}

// planGate plans a gatekeeper trip toward the trip's arena from where the bot stands
// (Trip.PlanPath), only one that leaves it its way back (pays), and marks the trip a
// gatekeeper's.
func (a *Arena) planGate(now time.Time) bool {
	t := &a.t
	if a.d.Walker == nil {
		return false
	}
	at := a.d.World.Self.Position(now)
	here, ok := a.d.Walker.Locate(at)
	if !ok || !a.pays(at, t.to) || !a.d.Trip.PlanPath(here, now, []Point{t.to}, arenaLanding) {
		return false
	}
	t.gate, t.gated = true, true
	return true
}

// pays reports whether the bot's adena pays a gatekeeper trip from from to the arena at
// to and, on top of it, its way back from the arena's town to a spot of its level
// (Trip.WayBack, #947), as the gear town's trip pays: the fare between the travel-map
// towns nearest each (Trip.TownFare) plus the way back. The home run left 33 PvP bots at
// the Aden Coliseum, none of their level in walking reach and no fare left. Without a
// travel map's towns nothing strands the bot.
func (a *Arena) pays(from, to Point) bool {
	near, town := a.d.Status.NearestTown(from), a.d.Status.NearestTown(to)
	if near == nil || town == nil {
		return true
	}
	fare, ok := a.d.Trip.TownFare(*near, *town)
	if !ok {
		return false
	}
	back, ok := a.d.Trip.WayBack(*town)
	return ok && fare+back <= view.Adena(a.d.World)
}

// Warped is the handler "arenaWarp" of the bot's own warp: it ends the arena trip on a
// loading-screen teleport (a restart, a GM), unless it is the gatekeeper trip's landing
// (gk, Record.Gatekeeper), from which the walk or the next teleport goes on, or the
// restart after an arena death that keeps the trip (Died): from there the bot walks
// back (docs/pvp/karma.md "By fight"). A correction in place (Fast) is none. Off:
// nothing.
func (a *Arena) Warped(fast bool, now time.Time, gk bool) {
	if !a.on() || fast {
		return
	}
	t := &a.t
	switch {
	case !t.active() || t.gate && gk:
	case t.died:
		t.died, t.gate, t.gated, t.alone, t.leaving, t.stopAt = false, false, false, time.Time{}, false, time.Time{}
	default:
		a.End(now)
	}
}

// leave is the arena-edge leave (docs/pvp/guards.md "Arena edge"): an Esc for its damage
// cast while the server still honours it (else the cast lands first), a stop move that
// keeps pvp.ArenaEdge inside (Combat.Disengage, pvp's MoveOK), one swing's length after
// it, then the walk back out toward where the trip set out once Ultimate Defense ends;
// outside the arena the trip ends and the spot rule picks again.
func (a *Arena) leave(now time.Time) (Action, bool) {
	t, s := &a.t, &a.d.World.Self
	if t.stopAt.IsZero() {
		if s.Landing(now) || a.d.Combat.CastPending(now) {
			if a.d.Pvp.EscHonoured(now) {
				var esc Action
				esc.SetKind(botclient.ActTargetCancel)
				esc.SetPayload(botwire.EncodeRequestTargetCancel())
				return esc, true
			}
			return Action{}, true
		}
		t.stopAt = now
		return a.d.Combat.Disengage(now), true
	}
	if now.Sub(t.stopAt) < a.d.World.SwingLength() {
		return Action{}, true
	}
	if at, _ := a.arenaAt(s.Position(now)); at == 0 {
		a.End(now)
		return Action{}, false
	}
	if view.Immobile(a.d.World, now) {
		return Action{}, true
	}
	act, st := a.goTo(t.from, now)
	if st == walk.Walking {
		return act, true
	}
	a.End(now)
	return Action{}, false
}

// FightRule attacks arena targets on an arena trip (rule "arena fight",
// docs/pvp/targets.md "Arena targets"): inside the trip's arena, with no attacker and no
// leave under way. Under its stand levels it rests, first stepping at least
// pvp.ArenaEdge inside. Else it keeps its target while it stays one, or picks the
// nearest player of its tier rule 3 lets it fight, inside the same arena by
// pvp.ArenaEdge. No engage estimate; an attacker is the attacked rule's. Off: no match.
func (a *Arena) FightRule(now time.Time) (Action, bool) {
	if !a.on() {
		return Action{}, false
	}
	t, s := &a.t, &a.d.World.Self
	if !t.active() || t.leaving || a.over(now) || t.inside.IsZero() || s.InCombat || a.d.Pvp.InDuel(now) || len(a.d.Combat.Attackers(now)) > 0 {
		return Action{}, false
	}
	own, edge := a.arenaAt(s.Position(now))
	if own != t.arena {
		return Action{}, false
	}
	if !a.aboveStand() {
		if edge < pvp.ArenaEdge {
			if act, st := a.goTo(t.to, now); st == walk.Walking {
				return act, true
			}
		}
		if !s.Sitting {
			return a.d.Combat.SitDown(now), true
		}
		return Action{}, true
	}
	id := a.d.World.Target
	if !a.target(id, own, now) {
		id = view.NearestPlayer(a.d.World, now, func(id int32, _ *botclient.Object) bool { return a.target(id, own, now) })
	}
	if id == 0 {
		return Action{}, false
	}
	if s.Sitting {
		return a.toggle(now), true
	}
	return a.d.Combat.Fight(id, now), true
}

// target reports whether player id is an arena target in arena at now: one the bot may
// fight by rule 3, of its class tier, seen inside the same arena by at least
// pvp.ArenaEdge.
func (a *Arena) target(id int32, arena int, now time.Time) bool {
	o := a.d.World.Object(id)
	if o == nil || o.Kind != botclient.KindPlayer || !a.d.Combat.MayFight(id, now) || a.d.Pvp.Kind(id, o, now) != pvp.FightArena ||
		botclient.ClassTier(o.ClassID) != botclient.ClassTier(a.d.World.Self.ClassID) {
		return false
	}
	at, edge := a.arenaAt(o.Position(now))
	return at == arena && edge >= pvp.ArenaEdge
}

// aboveStand reports whether the bot's HP and MP are at least its stand levels
// (Thresholds.StandHP, StandMP): what arena targets need.
func (a *Arena) aboveStand() bool {
	s := &a.d.World.Self
	var th botclient.Thresholds
	if a.d.Build != nil {
		th = a.d.Build().Thresholds
	}
	return !below(s.HP, s.MaxHP, th.StandHP) && !below(s.MP, s.MaxMP, th.StandMP)
}

// below reports whether cur is under pct percent of maxV; never for an unknown maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// toggle is the sit/stand toggle, or nothing while an earlier one waits for the
// server's ChangeWaitType.
func (a *Arena) toggle(now time.Time) Action {
	if a.d.Stand == nil {
		return Action{}
	}
	return a.d.Stand.Action(now)
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// Errand returns the arena trip as the errand the kernel holds (errand.Errand): nil
// for a nil Arena, which holds none. It is no town errand (the party reads the trip
// through its own ArenaTrip hook, so the town hold and the kernel's fact agree), it
// holds no NPC visit, and the party's town drop does not end it (its Drop is none: the
// present dropTownErrands does not name the arena either).
func (a *Arena) Errand() errand.Errand {
	if a == nil {
		return nil
	}
	return arenaErrand{a}
}

type arenaErrand struct{ a *Arena }

func (e arenaErrand) Name() string            { return ErrandName }
func (e arenaErrand) Active() bool            { return e.a.Active() }
func (e arenaErrand) Town() bool              { return false }
func (e arenaErrand) Visits() []*errand.Visit { return nil }
func (e arenaErrand) Drop()                   {}
