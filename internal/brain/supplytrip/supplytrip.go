package supplytrip

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Point is botclient's, named here for the signatures.
type Point = botclient.Point

const (
	// supplyCheck is how often a farmer at its spot reads the supply trip's
	// triggers (due).
	supplyCheck = 5 * time.Second
	// supplyTripGap is how long after a trip ended no other starts: a bot back at
	// its spot no better off (the town had nothing for it) farms for a while
	// instead of turning round at once.
	supplyTripGap = 10 * time.Minute
	// townArrive is how close to the town's gatekeeper a walk home has arrived.
	townArrive = 600
	// escapeRetry is how long after the Scroll of Escape went out, its recall cast
	// being over, the teleport is waited for: the hold of rule "escape" and the wait
	// before the trip walks instead (death's and the walker's copy).
	escapeRetry = 30 * time.Second
	// storeStandSettle is how long an item cast waits behind a stand-up from a
	// private store: the server queues it (network/targeting.go,
	// inPostureTransition).
	storeStandSettle = 3 * time.Second
	// scrollOfEscape is the Scroll of Escape's template id, adenaID adena's.
	scrollOfEscape int32 = 736
	adenaID        int32 = 57
)

// Cause is what started a supply trip.
type Cause uint8

const (
	CauseNone Cause = iota
	// CauseRunOut: a consumable runs out within Supply.ReturnMinutes of fighting.
	CauseRunOut
	// CausePotions: the HP potions the bot carried at its spot (a join member: by
	// its leader) are gone.
	CausePotions
	// CauseLoad: the load is past Supply.ReturnLoad and a town visit sheds at least
	// Supply.ShedMin of the limit.
	CauseLoad
	// CauseGear: the adena past the gear floor pays the gear goal.
	CauseGear
	// CauseLeader: the bot leader of a join member teleported away (a restart, its
	// own supply trip), the member carrying a Scroll of Escape with nothing
	// attacking it (docs/parties/members.md, "Events").
	CauseLeader
	// CausePenalty: the bot has a death penalty and no Scroll: Recovery of its
	// band, and the town sells one its adena pays.
	CausePenalty
	// CauseStash: the load is in the half-speed band past Supply.ReturnLoad, a town
	// visit sheds nothing, and the bot carries kept items it does not use to
	// deposit in its own warehouse.
	CauseStash
	// CauseRotation: a town bot's farming spell is over.
	CauseRotation
	// CauseWorkshop: a workshop's hunting spell is over; its arrival in town starts
	// the town spell.
	CauseWorkshop
	// CauseSale: the bot found a scroll a workshop wants and takes it to the sale.
	CauseSale
	// CauseBuy: a customer sale posted in a board town names the bot, a customer,
	// which goes there to claim it.
	CauseBuy
)

// Hooks are what the supply trip reads from the features above it (docs/new-brain.md
// section 5, the upward pairs of supplytrip). Each is a fact, an event or a D71
// interface of the feature that owns it, set by the kernel when that feature is on and
// read when it is called, not when the trip is wired: a feature above is wired
// after it. A nil one is that feature off, and its comment gives the answer then. The
// party's pieces (the slot, the leader's place, the party trip) are not here: they
// come from view, the leader watch (Deps.Death) and the trip.
type Hooks struct {
	// DemandFound reports whether the bot found a scroll a workshop wants (market's
	// demandFound, a fact): false.
	DemandFound func() bool
	// BuyCalled reports whether a customer sale posted in a board town names the
	// bot (market's buyTown, a fact; trip's Hooks.BuyTown is the town): false.
	BuyCalled func(now time.Time) bool
	// DemandTripped is told a trip for CauseSale started (market's demandTripped,
	// an event): nothing.
	DemandTripped func(now time.Time)
	// GearPaid reports whether the adena past the gear tier's floor pays the gear
	// goal, or a shadow rental or a ready exchange with the fare to its NPC's town
	// (gear's gearTown, a fact; trip's Hooks.GearTown is the town): false.
	GearPaid func() bool
	// FarmOver reports whether a town bot's farming spell is over (townhops'
	// farmOver, a fact): false.
	FarmOver func(now time.Time) bool
	// HuntOver reports whether a workshop's hunting spell is over (workshop's
	// huntOver, D71 row 25): false.
	HuntOver func(now time.Time) bool
	// Stash reports whether the bot carries kept items it does not use to deposit
	// in its own warehouse (warehouse's stashRows), and StashOpen whether the stash
	// may start now (warehouse's stashOpen): false and false.
	Stash     func() bool
	StashOpen func(now time.Time) bool
}

// Deps is what New takes. A nil package is that feature off.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map, the spot registry and the party slot's link. A brain
	// with no travel map takes no trip.
	Cfg *botclient.BrainConfig
	// Walker walks home and places a point on the navigation; Spots gives the spot
	// held back and the walking distance; Status the town nearest; Trip the
	// gatekeeper trip and the plans.
	Walker *walk.Walker
	Spots  *spots.Spots
	Status *status.Status
	Trip   *trip.Trip
	// Meter, Shots, Shop, Deathpenalty and Death are the packages below the trip
	// reads: the rates and the wants, the reagents and the junk, the Scroll:
	// Recovery and the leader watch.
	Meter        *usemeter.Meter
	Shots        *shots.Shots
	Shop         *shop.Shop
	Deathpenalty *deathpenalty.Deathpenalty
	Death        *death.Death
	// Recorder records a give-up (errand's); nil records none.
	Recorder *errand.Recorder
	// Stand is the sit/stand toggle (kit.SitStand.Action) and StoodAt when the bot
	// last stood up (the kernel's, refined by the store's): the item cast waits
	// behind both.
	Stand   func(now time.Time) botclient.Action
	StoodAt func() time.Time
	// Arrived is told of a supply trip's arrival in town, once per arrival (the
	// derived event TownArrived, which the stash, the recipe project, the chain's
	// withdrawal, the hand-over and the second set's fetch handle); nil tells none.
	Arrived func(now time.Time)
	Hooks   Hooks
}

// SupplyTrip is the supply trip of one bot (rules "escape" and "supply", D16,
// docs/items.md section 7) and the town preparation gate that follows its arrival,
// the bot's respawn and its login. The brain goroutine owns it.
//
// Pacing: the Scroll of Escape's UseItem has no server gate but the item's own
// (network/item_use_gate.go): it goes out once, and no other before the recall ends
// or escapeRetry (Escaping). Walks are the walker's (GoTo, the frame pacer); a
// gatekeeper trip is the travel errand's (Trip.Rule: the bypass gate,
// TravelPolicy.Gap). The trip adds no sender of its own.
type SupplyTrip struct {
	d Deps

	// checkAt is when the triggers are read next (supplyCheck).
	checkAt time.Time
	// potions is set once the bot carried its HP potions at its spot since the last
	// trip: only then does their running out send it home, so a bot that could not
	// buy any farms all the same.
	potions bool
	// since is when the trip started, zero for none; endedAt is when the last one
	// ended (supplyTripGap).
	since, endedAt time.Time
	cause          Cause
	// walk is set once the trip walks home instead (no Scroll of Escape, no safe
	// moment within Supply.SafeWait, a recall that took it nowhere), and town is
	// the town it walks to.
	walk bool
	town Point
	// goal is the gear goal's town when it is not the nearest one, or, for a
	// restock or load trip, the board town where a workshop buys a carried sale
	// scroll none of the nearest one buys; zero otherwise: the trip goes on there
	// from the town it reaches (towardGoal).
	goal Point
	// gate is set once the trip takes a gatekeeper instead of the walk (planTown):
	// the travel errand's trip carries it, and its last teleport ends the trip in
	// town.
	gate bool
	// escapeAt is when the Scroll of Escape went out, zero before it: the escaping
	// hold runs from it.
	escapeAt time.Time

	// prep is the town preparation gate (docs/items.md section 7).
	prep prep

	// towns are the travel map's towns, read on the first use.
	towns []Point
}

// New returns the supply trip of a bot.
func New(d Deps) *SupplyTrip { return &SupplyTrip{d: d} }

// Hooks are the hooks of the value, which the features above set in their own wire
// calls; nil on a nil receiver, the feature off, where there is nothing to set.
func (s *SupplyTrip) Hooks() *Hooks {
	if s == nil {
		return nil
	}
	return &s.d.Hooks
}

// on reports whether s has a world and a persona to read.
func (s *SupplyTrip) on() bool { return s != nil && s.d.World != nil && s.d.Persona != nil }

// Active reports whether a trip is under way. Off: false.
func (s *SupplyTrip) Active() bool { return s != nil && !s.since.IsZero() }

// end ends the trip at now.
func (s *SupplyTrip) end(now time.Time) {
	*s = SupplyTrip{d: s.d, endedAt: now, checkAt: s.checkAt, prep: s.prep, towns: s.towns}
}

// TripCause is the cause of the trip under way as the trip's goal town reads it
// (trip.Hooks.SupplyCause): the gear goal's, the sale's, the buy town's, and none
// for the other causes. Off: none.
func (s *SupplyTrip) TripCause() trip.Cause {
	if s == nil {
		return trip.CauseNone
	}
	switch s.cause {
	case CauseGear:
		return trip.CauseGear
	case CauseRunOut, CausePotions, CauseLoad, CauseStash, CauseSale:
		return trip.CauseSale
	case CauseBuy:
		return trip.CauseBuy
	}
	return trip.CauseNone
}

// Walks reports whether the trip walks home instead of reading a scroll
// (trip.Hooks.SupplyWalk). Off: false.
func (s *SupplyTrip) Walks() bool { return s != nil && s.walk }

// SetGoal sets the goal town of the trip (trip.Hooks.SetGoal). Off: nothing.
func (s *SupplyTrip) SetGoal(town Point) {
	if s != nil {
		s.goal = town
	}
}

// SetWalk turns the trip into a walk (trip.Hooks.SetWalk). Off: nothing.
func (s *SupplyTrip) SetWalk() {
	if s != nil {
		s.walk = true
	}
}

// walkInstead turns the trip into a walk, its scroll not read or gone nowhere,
// and plans its goal again from where the walk ends (Trip.WalkInstead). With no
// gatekeeper trip feature the walk flag is set here.
func (s *SupplyTrip) walkInstead(now time.Time) {
	if s.d.Trip == nil {
		s.walk = true
		return
	}
	s.d.Trip.WalkInstead(now)
}

// nearestTown is the town of the travel map nearest to at: the trip's own start town
// where the gatekeeper trip feature is off (Status.NearestTown).
func (s *SupplyTrip) nearestTown(at Point) *Point { return s.d.Status.NearestTown(at) }

// giveUp records that the supply trip stopped at step, and why.
func (s *SupplyTrip) giveUp(step errand.Step, why errand.Reason) {
	s.d.Recorder.GiveUp(errand.Supply, step, why)
}

// Errand returns the supply trip as the errand the kernel holds
// (docs/new-brain/errand.md): nil for a nil SupplyTrip, which holds none. now reads
// the brain's clock for Drop; nil reads the zero time.
func (s *SupplyTrip) Errand(now func() time.Time) errand.Errand {
	if s == nil {
		return nil
	}
	return supplyErrand{s: s, now: now}
}

// ErrandName is the supply trip's name as an errand, and as the status shows it.
const ErrandName = "supply"

// supplyErrand is the supply trip as an errand. It is a town errand: a member of a
// player's party standing in a town its leader left drops it (party_town.go
// townErrandUp), and the veto of the fact while its own gatekeeper trip is up is
// the kernel's (errandFact), as townErrandUp's.
type supplyErrand struct {
	s   *SupplyTrip
	now func() time.Time
}

func (e supplyErrand) Name() string { return ErrandName }

func (e supplyErrand) Active() bool { return e.s.Active() }

func (e supplyErrand) Town() bool { return true }

// Visits is none: the gatekeeper visit of the trip it carries is the trip's.
func (e supplyErrand) Visits() []*errand.Visit { return nil }

// Drop ends a trip under way, and the gatekeeper trip it carries, as a teleport that
// cut it short would: no gatekeeper is shunned for it and no give-up is recorded;
// the next trip waits supplyTripGap from now.
func (e supplyErrand) Drop() {
	s := e.s
	if !s.Active() {
		return
	}
	var now time.Time
	if e.now != nil {
		now = e.now()
	}
	if s.gate && s.d.Trip.Active() {
		s.d.Trip.End(now, 0)
	}
	s.end(now)
}
