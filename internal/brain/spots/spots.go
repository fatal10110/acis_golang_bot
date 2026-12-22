package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type (
	// Point is botclient's, named here for the signatures.
	Point = botclient.Point
	// Build is the kernel's build fact.
	Build = facts.Build
)

// Crew is what the bot members present add to a leader's fight, in the form
// the fight model takes (charmodel.PackFight): the zero Crew is a bot leading
// none.
type Crew struct {
	Attackers []charmodel.CrewAttacker
	Healers   []charmodel.CrewHealer
}

// Hooks are what the spots read from features above them (docs/new-brain.md
// section 5, the upward pairs of spots). Each is a fact of the feature that
// owns it, set by the kernel when that feature is on; a nil one is the
// feature off, and its comment gives the answer then.
type Hooks struct {
	// Profile is the bot's profile as its UserInfo reports it, with the stats
	// UserInfo does not carry modeled from the travel map (combat's reported):
	// the zero Profile, which no fight can be judged by.
	Profile func() charmodel.Profile
	// Servitor is the servitor the model counts as the bot's second attacker,
	// out or one it can summon (servitor's servitorModel): none.
	Servitor func() (charmodel.Profile, bool)
	// Crew is the bot members present in the party the bot leads (party's
	// partyCrew): none.
	Crew func(now time.Time) Crew
	// DeathBars reports whether the repeated-death breaker bars spot s at now
	// (death's deathBars), DeathsBroke whether it is broken at all
	// (deathsBroke): false.
	DeathBars   func(s *datapack.Spot, now time.Time) bool
	DeathsBroke func(now time.Time) bool
	// SignsFarms reports whether the bot's Seven Signs membership opens the
	// dungeon spot of event (sevensigns): false, the spot stays shut.
	SignsFarms func(event string, now time.Time) bool
	// SiegeBlocks reports whether a running battlefield the bot does not
	// fight in covers p (siege): false.
	SiegeBlocks func(p Point, now time.Time) bool
	// WorkshopGear is the workshop's candidate products with their weights
	// (workshop's workshopGear: the market board's demand is in it): none.
	WorkshopGear func() map[int32]int64
	// ProjectHunt is the open recipe project's drop-only ingredients
	// (project's projectSession.hunt): none.
	ProjectHunt func() map[int32]bool
	// Stored is the private warehouse's contents (warehouse's
	// WarehouseStatus.Contents): empty.
	Stored func() []botclient.WarehouseRow
	// DemandWants is the scrolls the workshops want that the bot may hunt
	// (market's demandWants, an entry of the needs list): none.
	DemandWants func(now time.Time) map[int32]int64
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the spot registry (Cfg.Spots), the travel map, the spot table
	// and the party slot's link; without a registry no spot is registered.
	Cfg *botclient.BrainConfig
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Walker is the brain's walker, which answers where a spot's centre lies on
	// walkable ground; nil is none, and no spot has a point.
	Walker *walk.Walker
	Hooks  Hooks
}

// Spots is the fit and value state of one bot: its farming spot (the visit),
// the running pick's fight memo, the worth of each spot a kill, and the
// caches of the hunt's targets and shortfall.
type Spots struct {
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	build  func() facts.Build
	walker *walk.Walker
	hooks  Hooks

	visit visit
	// worth are the spots' worth a kill at the bot's level (spotWorth).
	worth spotWorths
	// targets and lacks are the hunt's caches (HuntTargets, huntShortfall).
	targets targetsCache
	lacks   huntLacks
}

// New returns the spots of the bot of world w.
func New(d Deps) *Spots {
	return &Spots{w: d.World, p: d.Persona, cfg: d.Cfg, build: d.Build, walker: d.Walker, hooks: d.Hooks}
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls (docs/new-brain.md section 5); nil on a nil receiver, the feature
// off, where there is nothing to set.
func (s *Spots) Hooks() *Hooks {
	if s == nil {
		return nil
	}
	return &s.hooks
}

// active reports whether s has a world, a persona and a configuration to
// judge by.
func (s *Spots) active() bool { return s != nil && s.w != nil && s.p != nil && s.cfg != nil }

// registry is the spot registry, nil for none.
func (s *Spots) registry() *botclient.SpotRegistry { return s.cfg.Spots }

// travel is the travel map, nil for none.
func (s *Spots) travel() *botclient.TravelMap { return s.cfg.Travel }

// built is the build fact; the zero Build without one.
func (s *Spots) built() Build {
	if s.build == nil {
		return Build{}
	}
	return s.build()
}

// spotAt is registered spot i.
func (s *Spots) spotAt(i int) *datapack.Spot { return &s.registry().Spots()[i] }

// crew is the party crew at now: none without the hook.
func (s *Spots) crew(now time.Time) Crew {
	if s.hooks.Crew == nil {
		return Crew{}
	}
	return s.hooks.Crew(now)
}

// deathsBroke and deathBars are the breaker's facts; false without it.
func (s *Spots) deathsBroke(now time.Time) bool {
	return s.hooks.DeathsBroke != nil && s.hooks.DeathsBroke(now)
}

func (s *Spots) deathBars(sp *datapack.Spot, now time.Time) bool {
	return s.hooks.DeathBars != nil && s.hooks.DeathBars(sp, now)
}

// Spot is registered spot i, nil for an index out of the registry or no
// registry.
func (s *Spots) Spot(i int) *datapack.Spot {
	if !s.active() || s.registry() == nil || i < 0 || i >= s.registry().Len() {
		return nil
	}
	return s.spotAt(i)
}

// Farm is the spot the bot farms, as the features above read it (outcome's
// stay record, rest's heldFight, status): the zero Farm farms none.
type Farm struct {
	// Spot is the index of the spot held or farmed beside, meaningful while
	// Held or Beside.
	Spot int
	// Held is set while the bot holds the spot's claim, Beside while it farms
	// it with none (never both).
	Held, Beside bool
	// Lower, Demand and Earning say what the spot held is: a fallback under
	// the bot's level window, a lower spot claimed for a want, an earning spot.
	Lower, Demand, Earning bool
	// Arrived is set once the bot reached the spot's centre.
	Arrived bool
	// Weight is how many places of the spot the bot took, at least 1.
	Weight int
	// At is where the bot walks and stays at the spot.
	At Point
}

// Farm returns the spot the bot farms.
func (s *Spots) Farm() Farm {
	if !s.active() {
		return Farm{}
	}
	v := &s.visit
	return Farm{
		Spot: v.idx, Held: v.held, Beside: v.beside, Lower: v.lower, Demand: v.demand, Earning: v.earning,
		Arrived: v.arrived, Weight: v.claimWeight(), At: v.at,
	}
}
