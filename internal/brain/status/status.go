package status

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Point is botclient's, named here for the signatures.
type Point = botclient.Point

// every is the least time between two snapshots a session's brain publishes
// (statusEvery of the present brain).
const every = time.Second

// Hooks are what the snapshot reads from features above it (docs/new-brain.md
// section 5, the upward pairs of status). Each is a fact of the feature that
// owns it, set by the kernel when that feature is on, and read when a
// snapshot is taken, not when status is wired: a feature above status is wired
// after it. A nil one is the feature off, and its comment gives the field's
// value then.
type Hooks struct {
	// PvP is the bot's PvP view (pvp's pvpStatus): Status.PvP is nil.
	PvP func() *botclient.PvPStatus
	// BuffsMissing are a buffer's kit buffs missing on each member of its
	// party by name, and BuffsLapsed counts the kit buffs that lapsed within
	// the last hour (partybuffer's buffsMissing and len(lapsesWithin)): nil
	// and 0.
	BuffsMissing func(now time.Time) map[string][]int32
	BuffsLapsed  func(now time.Time) int
	// Stranded reports a bot stranded where it stands (party's stranded), the
	// snapshot publishes it for a bot in no party; Carried reports one
	// carried by the party it joined stranded (partyStrand.carried), published
	// for a bot in a party; CarryTrip a leader's gatekeeper trip carrying a
	// stranded member (party's carryTrip): false.
	Stranded, Carried, CarryTrip func() bool
	// PartyCall is why the bot's preset holds it out of its farming phase
	// (party's partyCall): "".
	PartyCall func(now time.Time) string
	// TownSpell reports whether a rotating town bot is in its town spell
	// (townhops: the present rotates() && !rota.farm, which has no side
	// effect, unlike the rotation's advance): false.
	TownSpell func() bool
	// Preparing reports whether the town preparation gate holds the bot
	// (supplytrip's armed flag, read without opening the gate: the present
	// b.prep.armed) and TripActive whether its own gatekeeper trip
	// is planned or under way (trip's active): false.
	Preparing, TripActive func() bool
	// Errand is the first town errand of those that hold a visit or a trip
	// of the bot, in the present order: "train", "classchange", "shop",
	// "dyes", "supply" or "store" (the party's statusErrand without its own
	// rule, the store's own state and the trip and the preparation, which
	// status judges). It waits for the kernel's errand fact (facts.Errand, whose
	// Name is the first errand under way): "".
	Errand func() string
	// Demand writes the seven fields an organizer plans a demand party by
	// (market's demandStatus: Spoils, Attacks, SignsEvents, EarnHour,
	// OrderKills, Sells, Found) into st, on every call, as st starts from the
	// zero Status: all zero.
	Demand func(st *botclient.Status, now time.Time)
	// Stash is how the last half-speed stash ended (warehouse's
	// warehouseErrand.stashed); the snapshot clones its rows: the zero result.
	Stash func() botclient.WarehouseResult
	// PaidTowns are the towns other than near the bot's adena pays a
	// gatekeeper trip to (gear's paidTowns): none.
	PaidTowns func(near *Point) []Point
	// Crafter is the crafter's cycle (crafting's crafterStatus): nil.
	Crafter func(now time.Time) *botclient.CrafterStatus
	// Ledger is the bot's valuables ledger as its owner keeps it
	// (valuables' ledger) and Project its open recipe project (project's
	// status): none.
	Ledger  func() []botclient.LedgerEntry
	Project func() *botclient.Project
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the status board, the party slot, the
	// spot registry and the travel map.
	Cfg *botclient.BrainConfig
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Walk is the walker's "unreachable: <reason>" once its latest walk ended
	// with no route that holds, "" for none (walk.Walker.Failed); nil is "".
	Walk func() string
	// Stays reports whether rule is one of the errands a buffer staying with
	// its bot party skips (the kernel's staysRows, facts.Decision.Stays); nil
	// is none.
	Stays func(rule string) bool
	// Spots is the farming spot and the reasons the bot holds none; nil is
	// spots off, no spot held and no reason of the pick.
	Spots *spots.Spots
	// Orders is the panel's standing order and the GM's whispered one; nil is
	// panel orders off, a whisper that holds nothing.
	Orders *orders.Orders
	Hooks  Hooks
}

// Status publishes the bot's snapshot (botclient.Status), and gives the
// features above the town nearest to a point. The brain's goroutine owns it.
type Status struct {
	w     *botclient.World
	p     *botclient.Persona
	cfg   *botclient.BrainConfig
	build func() facts.Build
	walk  func() string
	stays func(rule string) bool
	spots *spots.Spots
	ords  *orders.Orders
	hooks Hooks

	// rule is the rule of the latest decision, "" before the first.
	rule string
	// towns are the travel map's towns, read on first use.
	towns []Point
}

// New returns a status over d.
func New(d Deps) *Status {
	return &Status{
		w: d.World, p: d.Persona, cfg: d.Cfg, build: d.Build, walk: d.Walk, stays: d.Stays,
		spots: d.Spots, ords: d.Orders, hooks: d.Hooks,
	}
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls (docs/new-brain.md section 5); nil on a nil receiver, the feature
// off, where there is nothing to set.
func (s *Status) Hooks() *Hooks {
	if s == nil {
		return nil
	}
	return &s.hooks
}

// Start publishes the first snapshot of a session at now, whatever the board's
// last one was (the present start's publishStatus(now, true)): the bot is
// online. It runs after the starts of the layers below, the orders' standing
// order among them.
func (s *Status) Start(now time.Time) { s.publish(now, true) }

// Publish is the call after every decision (the present brain's publishStatus
// before the send): rule is the rule that held, "" for none. The snapshot is
// taken at most once every second.
func (s *Status) Publish(rule string, _ botclient.Action, now time.Time) {
	if s == nil {
		return
	}
	s.rule = rule
	s.publish(now, false)
}

// NearestTown is the town of the travel map nearest to at, nil without a
// travel map or towns; the point is a copy (nearestTown). Nil on a nil Status.
func (s *Status) NearestTown(at Point) *Point {
	if s == nil || s.cfg == nil {
		return nil
	}
	if s.towns == nil && s.cfg.Travel != nil {
		s.towns = s.cfg.Travel.Towns()
	}
	var best *Point
	for i := range s.towns {
		if best == nil || botclient.Dist2D(at, s.towns[i]) < botclient.Dist2D(at, *best) {
			best = &s.towns[i]
		}
	}
	if best == nil {
		return nil
	}
	t := *best
	return &t
}

// publish stores the snapshot of the bot at now on the board: at once when
// force, else when every has passed since the last. A brain with no link
// publishes none. The snapshot is built whole, as a literal, so no field of an
// earlier one survives but the three the board keeps between sessions: the
// preset, the reconnect count and the error of the last attempt.
func (s *Status) publish(now time.Time, force bool) {
	if s == nil || s.cfg == nil || s.w == nil {
		return
	}
	l := s.cfg.Link()
	if l == nil {
		return
	}
	board := l.Board()
	if !force && now.Sub(board.At()) < every {
		return
	}
	board.SetAt(now)
	prev := board.Load()
	w, h, self := s.w, &s.hooks, &s.w.Self
	farm := s.spots.Farm()
	farming := farm.Held || farm.Beside

	// Spot and Earning, and the stash, are values here and keys of the literal:
	// a selector on a Status field that nothing outside the brain reads would
	// count as a reader (TestSpecStatusReaders).
	var spot string
	var earning bool
	if sp := s.spots.Spot(farm.Spot); farming && sp != nil {
		spot, earning = sp.Maker, farm.Earning
	}
	var stash botclient.WarehouseResult
	if h.Stash != nil {
		stash = h.Stash()
		stash.Rows = slices.Clone(stash.Rows)
	}

	st := botclient.Status{
		At: now, State: botclient.StateOnline, Rule: s.rule,
		Preset: prev.Preset, Reconnects: prev.Reconnects, Err: prev.Err,
		Character: self.Name, ClassID: self.ClassID, Level: self.Level,
		HP: self.HP, MaxHP: self.MaxHP, MP: self.MP, MaxMP: self.MaxMP, CP: self.CP, MaxCP: self.MaxCP,
		Position: self.Position(now), RunSpeed: self.RunSpeed, Running: self.Running,
		Load: self.Load, MaxLoad: self.MaxLoad, Weight: weight(self.Load, self.MaxLoad),
		WeightPenalty: botclient.WeightBand(self.Load, self.MaxLoad), GradePenalty: w.GradePenalty(),
		DeathPenalty: self.DeathPenalty,
		PartyOff:     !s.p.Has(botclient.FeatureParty),
		Order:        l.Order().Cmd(), Whispered: s.ords.Whispered(),
		Party: view.Slot(s.cfg).String(), PartyLeft: l.PartyLeft(),
		ClanID: w.Clan.ID, ClanLeader: w.Clan.Leader,
		Heals: view.RowHeals(self.ClassID, w.Skills),
		Walk:  s.walkFailed(),
		Spot:  spot, Earning: earning, Stash: stash,
	}
	if s.spots.Stuck() {
		st.Stuck = stuckEarning
	}
	tripActive := call(h.TripActive)
	st.NoSpot = s.why(farming, tripActive)
	st.NoWayOut = noWayOut(st.NoSpot)
	st.Stranded = !w.Party.In() && call(h.Stranded)
	st.Carried = w.Party.In() && call(h.Carried)
	if h.PartyCall != nil {
		st.PartyCall = h.PartyCall(now)
	}
	st.CarryTrip = call(h.CarryTrip)
	st.Errand = s.errand(tripActive, st.CarryTrip)
	view.TownStatus(&st, s.townZones(), s.NearestTown(st.Position))
	if h.PaidTowns != nil {
		st.PaidTowns = h.PaidTowns(st.Town)
	}
	if h.BuffsMissing != nil {
		st.BuffsMissing = h.BuffsMissing(now)
	}
	if h.BuffsLapsed != nil {
		st.BuffsLapsed = h.BuffsLapsed(now)
	}
	if h.Crafter != nil {
		st.Crafter = h.Crafter(now)
	}
	if s.p.Role != botclient.RoleNone && s.build != nil {
		st.Build = buildStatus(s.build().Build)
	}
	if h.PvP != nil {
		st.PvP = h.PvP()
	}
	if h.Ledger != nil {
		st.Ledger = h.Ledger()
	}
	if h.Project != nil {
		st.Project = h.Project()
	}
	st.HuntTargets, st.HuntSpoils = s.spots.HuntTargets(now)
	if h.Demand != nil {
		h.Demand(&st, now)
	}
	if p := &w.Party; p.In() {
		if p.LeaderID == self.ObjectID {
			st.Leader = self.Name
			if farming {
				st.SpotDrops, st.SpotSpoils = s.spots.SpotItems(farm.Spot)
			}
		} else if m := p.Members[p.LeaderID]; m != nil {
			st.Leader = m.Name
		}
		for _, m := range p.Members {
			st.Members = append(st.Members, m.Name)
		}
		slices.Sort(st.Members)
	}
	st.Sighted = sightedPlayers(w.Objects)
	board.Store(st)
}

// weight is load in percent of maxLoad, 0 while the limit is unknown.
func weight(load, maxLoad int32) int32 {
	if maxLoad <= 0 {
		return 0
	}
	return int32(int64(load) * 100 / int64(maxLoad))
}

// call reports f, false for none.
func call(f func() bool) bool { return f != nil && f() }

// walkFailed is the walker's failure, "" for none.
func (s *Status) walkFailed() string {
	if s.walk == nil {
		return ""
	}
	return s.walk()
}
