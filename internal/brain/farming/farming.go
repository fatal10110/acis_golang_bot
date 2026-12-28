package farming

import (
	"cmp"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Point and Action are botclient's, as in the other packages.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// idleGap is the longest pause between two decisions that find the bot at its
// spot with no farm target within one idle stretch: a longer one means a rule
// ahead held the turn (a fight, a rest, a supply trip) and the stretch starts
// over (farm.go's idleGap).
const idleGap = 30 * time.Second

// Hooks are what farming reads from the features above it (docs/new-brain.md
// section 5, the upward pairs of farming). Each is a fact of the feature that
// owns it, set by the kernel when that feature is on and read when it is
// called; a nil one is that feature off, and its comment gives the answer.
type Hooks struct {
	// Gathering reports whether a leader waits at now for a bot member behind
	// it (party's gathering): it picks no new target and its wait is no idle
	// stretch. Off: false, no party waits.
	Gathering func(now time.Time) bool
}

// Place is the spot the bot farms and what farming does to it: *spots.Spots,
// which answers as a feature that is off when it is nil. It is an interface
// so that a test holds the bot at a spot without the claim that puts it
// there.
type Place interface {
	// Farm is the spot held or farmed beside.
	Farm() spots.Farm
	// Spot is registered spot i, nil for none.
	Spot(i int) *datapack.Spot
	// MoveOn gives the spot up and avoids it for d.
	MoveOn(now time.Time, d time.Duration)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Place is the spot the bot farms; nil is spots off, and the rule never
	// matches.
	Place Place
	// Stand is the brain's one sit/stand toggle, shared with every feature that
	// stands the bot up.
	Stand *kit.SitStand
	// Combat is the combat the fight goes through; nil is combat off, and the
	// rule never matches (no monster is a farm target).
	Combat *combat.Combat
	// Servitor, Pvp and Death are the features it reads down: nil is the
	// feature off (no upkeep gate, no duel, no breaker).
	Servitor *servitor.Servitor
	Pvp      *pvp.Pvp
	Death    *death.Death
	Hooks    Hooks
}

// Farming is the farming of one bot.
type Farming struct {
	d Deps
	// idleSince is when the bot's idle stretch at the spot began, zero outside
	// one, and idleSeen the last decision in it (idleOut).
	idleSince, idleSeen time.Time
}

// New returns the farming of a bot.
func New(d Deps) *Farming { return &Farming{d: d} }

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (f *Farming) Hooks() *Hooks {
	if f == nil {
		return nil
	}
	return &f.d.Hooks
}

// on reports whether the rule can run: a world and the combat it fights with.
func (f *Farming) on() bool {
	return f != nil && f.d.World != nil && f.d.Persona != nil && f.d.Place != nil && f.d.Combat != nil
}

func (f *Farming) gathering(now time.Time) bool {
	return f.d.Hooks.Gathering != nil && f.d.Hooks.Gathering(now)
}

// Left ends the idle stretch and forgets its last decision: the bot gave its
// spot up (spots' Hooks.Left, the present leaveSpot). Nothing for a feature
// that is off.
func (f *Farming) Left() {
	if f != nil {
		f.idleSince, f.idleSeen = time.Time{}, time.Time{}
	}
}

// Arrived ends the idle stretch: the bot arrived at a spot (spots'
// Hooks.Arrived). Its last decision stays, as the present brain leaves it.
// Nothing for a feature that is off.
func (f *Farming) Arrived() {
	if f != nil {
		f.idleSince = time.Time{}
	}
}

// Rule is rule "farm", the errand: a bot that arrived at its farming spot and
// is out of combat attacks a creature that hit it lately, else its target while
// that one is still a farm target, else the nearest farm target. The fight
// itself goes on under rule 5 once the server reports the bot in combat. With
// no farm target the turn goes to the persona's goal, until the bot has gone
// Persona.Spots.Idle with none: then it moves on and avoids the spot for
// AvoidFor (idleOut, #360). A leader waiting for a bot member behind
// (gathering) picks no new target and its wait is no idle stretch.
//
// While its servitor's next upkeep checkpoint is due and the bot cannot pay it
// (UpkeepBlocks), it starts no fight on a fresh target (FreshPull): it goes on
// with a fight the bot or its servitor is in.
//
// It sends what Fight sends, a selection or one attack per target paced by the
// brain's decision tick and the frame pacer, plus the stand-up toggle of a bot
// that sat down idling. Off: no match.
func (f *Farming) Rule(now time.Time) (Action, bool) {
	if !f.on() {
		return Action{}, false
	}
	s := &f.d.World.Self
	farm := f.d.Place.Farm()
	if !(farm.Held || farm.Beside) || !farm.Arrived || s.InCombat {
		return Action{}, false
	}
	if f.d.Pvp.Duel(now).Phase != pvp.DuelIdle {
		// From a challenge until idle no monster fight starts: a hit on an NPC
		// cancels the duel (docs/pvp/finding.md "Clear of monsters").
		return Action{}, true
	}
	id := f.Target(now)
	if id != 0 && f.d.Servitor.UpkeepBlocks() && f.d.Servitor.FreshPull(id, now) {
		// No new pull: the servitor's next checkpoint is due and unpaid, so it
		// would leave mid-fight; it runs out first.
		return Action{}, false
	}
	if id == 0 {
		if f.gathering(now) {
			f.idleSince = time.Time{}
			return Action{}, false
		}
		if f.idleOut(now) {
			f.d.Place.MoveOn(now, f.d.Persona.Spots.AvoidFor)
			return Action{}, true
		}
		return Action{}, false
	}
	f.idleSince = time.Time{}
	if s.Sitting {
		return f.d.Stand.Action(now), true
	}
	return f.d.Combat.Fight(id, now), true
}

// Target is the creature the farming bot attacks at now, 0 for none: its
// hardest hitter restraint leaves it first, so attackers come before fresh
// targets, then its target and then the nearest monster that is a farm target,
// unless it leads a party whose bot member it waits for (gathering). It is
// spots' Hooks.FarmTarget. Off: none.
func (f *Farming) Target(now time.Time) int32 {
	if !f.on() {
		return 0
	}
	for _, id := range f.d.Combat.Attackers(now) {
		if !f.d.Combat.Restrained(id) {
			return id
		}
	}
	sp := f.d.Place.Spot(f.d.Place.Farm().Spot)
	if sp == nil {
		return 0
	}
	w := f.d.World
	centre := Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}
	if t := w.Target; f.mayFarm(t, sp, centre, now) {
		return t
	}
	if f.gathering(now) {
		return 0
	}
	from := w.Self.Position(now)
	var (
		id int32
		d  int64
	)
	for k, o := range w.Objects {
		if !f.mayFarm(k, sp, centre, now) {
			continue
		}
		if dk := dist2(from, o.Position(now)); id == 0 || cmp.Or(cmp.Compare(dk, d), cmp.Compare(k, id)) < 0 {
			id, d = k, dk
		}
	}
	return id
}

// mayFarm reports whether id is a farm target at now: a monster the bot may
// fight within the leash of spot sp's centre or inside sp's territory
// (inTerritory), but one the repeated-death breaker shuns (Shuns, #773) or
// restraint holds it off (Restrained, D59): a spot of only those idles out
// (idleOut) instead of stalling a non-hitter leader. Nor is one that calls more
// monsters when hit (datapack.CallsHelpers, #1628): one that attacks the bot is
// still Target's first answer, as an attacker. A monster another player
// is fighting is a target all the same: kill stealing is allowed (owner
// decision on #138, plan "Shared behavior").
func (f *Farming) mayFarm(id int32, sp *datapack.Spot, centre Point, now time.Time) bool {
	w := f.d.World
	if !w.Monster(id) || !f.d.Combat.MayFight(id, now) || f.d.Death.Shuns(w.Objects[id].NPCID, now) || f.d.Combat.Restrained(id) ||
		datapack.CallsHelpers(w.Objects[id].NPCID) {
		return false
	}
	leash := int64(f.d.Persona.Spots.Leash)
	at := w.Objects[id].Position(now)
	return dist2(at, centre) <= leash*leash || inTerritory(sp, at)
}

// inTerritory reports whether p lies inside spot sp's territory, within its
// height band: the maker spreads its monsters over the whole territory, which
// can be far wider than the leash (oren23_2018_04 spans about 4000 by 6000), so
// a bot held at the centre would see them fought and never reach one (#447).
// The leash still bounds a spot with no territory. It is a second copy of
// spots' own.
func inTerritory(sp *datapack.Spot, p Point) bool {
	t := sp.Territory
	return t != nil && p.Z >= t.MinZ && p.Z <= t.MaxZ && t.Contains(datapack.Point{X: p.X, Y: p.Y})
}

// idleOut records a decision at now that finds the bot at its spot, out of
// combat, with no farm target, and reports whether such decisions have run on
// for Persona.Spots.Idle: the spot gives it nothing to fight, every monster in
// reach killed by others or none coming near (#360). A farm target ends the
// stretch (Rule), as does leaving the spot (Left).
func (f *Farming) idleOut(now time.Time) bool {
	d := f.d.Persona.Spots.Idle
	if d <= 0 {
		return false
	}
	if f.idleSince.IsZero() || now.Sub(f.idleSeen) > idleGap {
		f.idleSince = now
	}
	f.idleSeen = now
	return now.Sub(f.idleSince) >= d
}

// dist2 is the squared horizontal distance between a and b (botclient's
// dist2).
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
