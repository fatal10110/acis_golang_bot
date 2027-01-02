package spots

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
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
	// Shelf is the workshop's recipe book against the board's roster (workshop's Shelf, #1614):
	// it takes every recipe.
	Shelf func() view.Shelf
	// ProjectHunt is the open recipe project's drop-only ingredients
	// (project's projectSession.hunt): none.
	ProjectHunt func() map[int32]bool
	// Stored is the private warehouse's contents (warehouse's
	// WarehouseStatus.Contents): empty.
	Stored func() []botclient.WarehouseRow
	// DemandWants is the scrolls the workshops want that the bot may hunt
	// (market's demandWants, an entry of the needs list): none.
	DemandWants func(now time.Time) map[int32]int64

	// The claim and the rule (the other half, docs/new-brain.md section 5):
	// each is a fact, an event or a D71 interface of the feature that owns it,
	// set by that feature's wire; the answer of a nil one is its comment's.

	// Anchor moves idle's anchor to p, where the bot arrived at its spot or was
	// held in town (idle): nothing moves.
	Anchor func(p Point)
	// NearestTown is the town nearest at (status's nearestTown): none, and a
	// bot given up on the earning mode holds where it stands.
	NearestTown func(at Point) *Point
	// StayArrive opens the spot stay the outcome log records at arrival, and
	// StayEnd ends it if it is open, when the spot is given up (outcome's
	// stayArrive and stayEnd): no stay is recorded.
	StayArrive func(now time.Time)
	StayEnd    func(now time.Time)
	// Left is called when the bot gives its spot up and Arrived when it arrived
	// at one: farming ends its idle stretch and the party its gathering holds
	// (spotVisit.idleSince, gatherSince and buffSince of the present brain,
	// which belong to those features): nothing.
	Left, Arrived func()
	// Preparing reports whether the town preparation gate holds the bot
	// (supplytrip's preparing): false.
	Preparing func() bool
	// Rotate and WorkshopRotate report whether the bot spends a town spell
	// (townhops, D71 row 22) or a workshop's cycle (workshop, row 24), which
	// leave no spot to claim: false.
	Rotate, WorkshopRotate func(now time.Time) bool
	// StarterTrip is the pre-nuke mystic's trip to a starter spot (trip, D71
	// row 23), taking the onward count the bot had: false.
	StarterTrip func(here walk.NavPoint, now time.Time, onward int) bool
	// LowerTrip is the trip to a spot under the bot's level window that passes the
	// model, for a bot whose spots of its level all fail it and that has none in
	// walking reach (trip's LowerTrip, #1425), taking the onward count the bot had:
	// false.
	LowerTrip func(here walk.NavPoint, now time.Time, onward int) bool
	// SpotTrip takes the gatekeeper to spot i, claimed for a want, where that costs less than the
	// walk from here (trip's SpotTrip, #1769): none, the claim is walked.
	SpotTrip func(here walk.NavPoint, now time.Time, i int) bool
	// PlanTrip plans the gatekeeper trip when the pick found no spot (trip's
	// planTrip); full is set for a leader that holds none of its band's. Nothing
	// is planned. TripActive reports whether a trip is under way, Onward is the
	// onward count and UnpaidUntil when a failed fare call may be tried again:
	// false, 0 and the zero time.
	PlanTrip    func(here walk.NavPoint, now time.Time, full bool)
	TripActive  func() bool
	Onward      func() int
	UnpaidUntil func() time.Time
	// Claimed ends the path a trip was on when a spot is claimed after a landing
	// (travelTrip.onward, a derived event of trip, which converts it): nothing.
	Claimed func()
	// KarmaWalkFailed is pvp's note of the walk to spot i that ended unreachable:
	// nothing.
	KarmaWalkFailed func(spot int)
	// FarmTarget is the monster the bot farms (farming's farmTarget): none.
	FarmTarget func(now time.Time) int32
	// ClaimHunt values the candidates of a workshop leading its bot party by its
	// hunt at the party's kill rate (party's claimHunt); PartyExpRates is the exp
	// an hour each pays the party the bot leads (party's partyExpRates); MemberDie
	// is the lowest-lived member's die time at a spot for members of level lo
	// (party's lowestDie); LogNoCarryTrip logs why a leader carrying a stranded
	// member took no trip: the bot's own hunt values (HuntValues), none, a band
	// that fits every spot its leader does, nothing.
	ClaimHunt      func(cands []Cand, now time.Time) map[int]float64
	PartyExpRates  func(cands []Cand, now time.Time) map[int]float64
	MemberDie      func(sp *datapack.Spot, lo int) (float64, bool)
	LogNoCarryTrip func(now time.Time)
	// DemandCands are the lower spots holding the source of a want a solo bot
	// ranks with those of its level (market's demandCands), DemandHolds whether a
	// live want claim holds the spot (demandHolds), HuntMoves whether the leader
	// of a demand party looks for its hunt spot (huntMoves), ClaimWantsAt claims
	// the wants of spot i and reports whether one was taken (claimWantsAt),
	// ReleaseWants gives the want claims back (releaseWants) and ClaimHuntSpot
	// claims the demand party's hunt spot (D71 row 21, claimHuntSpot): none,
	// false, false, nothing, nothing, false.
	DemandCands   func(here walk.NavPoint, now time.Time) []Cand
	DemandHolds   func() bool
	HuntMoves     func(now time.Time) bool
	ClaimWantsAt  func(i int, lower bool, now time.Time) bool
	ReleaseWants  func()
	ClaimHuntSpot func(here *walk.NavPoint, now time.Time) bool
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
	// Combat is the combat value the rule reads the stand point of the fight
	// from and the undead spots; nil with combat off.
	Combat *combat.Combat
	// Log is the logger of the spot lines; nil logs nothing. Clock stamps the
	// stay's end when the bot gives a spot up; nil is the zero time.
	Log   *slog.Logger
	Clock botclient.Clock
	Hooks Hooks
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
	combat *combat.Combat
	log    *slog.Logger
	clock  botclient.Clock
	hooks  Hooks
	// slotOf stands in for the party slot of the brain's link when set: a
	// BrainConfig's link is built only inside botclient, so the tests of a leader
	// set it. Nil in a brain.
	slotOf func() botclient.Command

	visit visit
	// price is what a spot's worth is paid for (payPrice): the defaults, but for the specs and the
	// replay of the rule.
	price payPrice
	// worth are the spots' worth a kill at the bot's level (spotWorth).
	worth spotWorths
	// targets and lacks are the hunt's caches (HuntTargets, huntShortfall).
	targets targetsCache
	lacks   huntLacks
	// finds is what of the shortfall only a find brings (huntWants).
	finds view.Finds
	// cut is CutOff's latest verdict.
	cut cutOff
	// reach is what the ground in no abstract SCC asked from last reaches
	// (reachFrom); nil before the first.
	reach *nav.Reach
}

// New returns the spots of the bot of world w.
func New(d Deps) *Spots {
	return &Spots{
		w: d.World, p: d.Persona, cfg: d.Cfg, build: d.Build, walker: d.Walker, combat: d.Combat, log: d.Log, clock: d.Clock, hooks: d.Hooks,
		visit: visit{avoid: make(kit.Holds[int]), hazard: make(kit.Holds[int]), wide: make(kit.Holds[int]), route: routePass{avoided: make(kit.Holds[int]), crowds: make(kit.Holds[int])}}, price: defaultPrice,
	}
}

// SetWalker gives the value the brain's walker, which the kernel builds in a
// wire call and the always part cannot: until then no spot has a point and the
// rule sends nothing. Nothing on a nil receiver.
func (s *Spots) SetWalker(w *walk.Walker) {
	if s != nil {
		s.walker = w
	}
}

// SetCombat gives the value combat's, set in the wire call for the same reason
// as SetWalker. Nothing on a nil receiver.
func (s *Spots) SetCombat(c *combat.Combat) {
	if s != nil {
		s.combat = c
	}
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

// deathBars reports whether a claim of sp is barred at now: by the breaker (the
// bot's own deaths, Hooks.DeathBars) or by the fleet's record (fleetBars).
func (s *Spots) deathBars(sp *datapack.Spot, now time.Time) bool {
	return s.barsVia(sp, now, fleetPick)
}

func (s *Spots) barsVia(sp *datapack.Spot, now time.Time, via string) bool {
	return s.hooks.DeathBars != nil && s.hooks.DeathBars(sp, now) || s.fleetBars(sp, now, via)
}

// NoteDeath records the bot's own death to the monster of template npc at now in
// the fleet's record (SpotRegistry.NoteDeath), before the world applies it, when
// it came while the bot held a spot's claim or farmed beside it, the way there
// included. The caller counts only a monster's death. Nothing for a feature that
// is off.
func (s *Spots) NoteDeath(npc int32, now time.Time) {
	if !s.active() || s.registry() == nil || !s.visit.farming() {
		return
	}
	self := &s.w.Self
	s.visit.killer = killer{npc: npc, at: now}
	s.registry().NoteDeath(s.visit.idx, self.Level, self.ObjectID, npc, s.w.Party.In(), now)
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
