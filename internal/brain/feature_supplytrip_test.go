package brain

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSupplyTripEntry holds the entry to its form: the feature SupplyTrip at the
// place supplytrip with the tag supplytrip; on, the rows "escape" and "supply", the
// errand, the warp handler, the sent hook and the start are supplied and the hooks of
// combat, spots, status, usemeter, orders, death, the trip and the shop are set;
// off, none of it.
func TestSupplyTripEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "supplytrip" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureSupplyTrip || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"supplytrip"}) {
		t.Fatalf("the table holds %+v for supplytrip, want the SupplyTrip feature with a wire and the tag supplytrip", entry)
	}
	places := []string{"combat", "spots", "orders", "status", "trip", "usemeter", "death", "shop", "supplytrip"}
	on := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeaturePanelOrders, botclient.FeatureGatekeeperTrip,
		botclient.FeatureDeath, botclient.FeatureShop, botclient.FeatureSupplyTrip)
	s := peek[*supplytrip.SupplyTrip](on.b, "supplytrip")
	if s == nil {
		t.Fatal("the persona names supplytrip and the brain holds none")
	}
	for _, name := range []string{"escape", "supply"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %s is supplied", name)
		}
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == supplytrip.ErrandName }) {
		t.Errorf("errands %v, want the supply trip's among them", on.b.errands)
	}
	if _, ok := on.b.lists.handlers["supplyWarp"]; !ok {
		t.Error("no handler supplyWarp")
	}
	if h, ok := on.b.sends.hooks["supplyTripSent"]; !ok || !slices.Equal(h.kinds, []botclient.ActionKind{botclient.ActUseItem}) {
		t.Errorf("the sent hook supplyTripSent is %+v, want the item use's", h)
	}
	if h := peek[*combat.Combat](on.b, "combat").Hooks(); h == nil || h.Escaping == nil {
		t.Error("combat's Escaping is not the supply trip's")
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h == nil || h.Preparing == nil {
		t.Error("spots' Preparing is not the supply trip's")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.Preparing == nil {
		t.Error("status's Preparing is not the supply trip's")
	}
	if h := peek[*usemeter.Meter](on.b, "usemeter").Hooks(); h == nil || h.PrepArmed == nil {
		t.Error("usemeter's PrepArmed is not the supply trip's")
	}
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h == nil || h.ToSpot == nil {
		t.Error("orders' ToSpot is not the supply trip's")
	}
	if h := peek[*death.Death](on.b, "death").Hooks(); h == nil || h.TripActive == nil || h.Revived == nil || h.TripActive() {
		t.Error("death's TripActive or Revived is not the supply trip's, or a trip is under way with none")
	}
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h == nil || h.SupplyCause == nil || h.SupplyWalk == nil || h.SetGoal == nil || h.SetWalk == nil {
		t.Error("the trip's supply hooks are not the supply trip's")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h == nil || h.LoadSendsHome == nil || h.LoadSendsHome() {
		t.Error("the shop's LoadSendsHome is not the supply trip's, or the load sends a bot with none home")
	}
	// The start arms nothing without a spot registry, a travel map and the shop; it
	// runs after orders' (layer order), which a standing order to a spot ended the
	// gate through.
	if len(on.b.starts) == 0 {
		t.Error("no start is supplied")
	}
	for _, start := range on.b.starts {
		start(t0)
	}
	if s.PrepArmed() {
		t.Error("the gate is armed for a bot with no registry and no travel map")
	}
	// An order to a spot ends the gate.
	on.b.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	h := peek[*orders.Orders](on.b, "orders").Hooks()
	h.ToSpot(t0)
	if s.PrepArmed() {
		t.Error("the gate is armed after an order to a spot")
	}

	off := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeatureShop)
	if peek[*supplytrip.SupplyTrip](off.b, "supplytrip") != nil {
		t.Error("a brain whose set lacks supplytrip holds one")
	}
	for _, name := range []string{"escape", "supply"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %s is supplied with the feature off", name)
		}
	}
	if h := peek[*combat.Combat](off.b, "combat").Hooks(); h != nil && h.Escaping != nil {
		t.Error("combat's Escaping is set with the supply trip off")
	}
	if h := peek[*spots.Spots](off.b, "spots").Hooks(); h != nil && h.Preparing != nil {
		t.Error("spots' Preparing is set with the supply trip off")
	}
	if h := peek[*shop.Shop](off.b, "shop").Hooks(); h != nil && h.LoadSendsHome != nil {
		t.Error("the shop's LoadSendsHome is set with the supply trip off")
	}
}

// supplyRig is a join member of the bot party "Lead" out of town, its leader in sight,
// a Scroll of Escape in its bag, the places the supply trip's entry sets hooks of, and
// an orders entry that sets ToSpot to onToSpot before the supply trip's wire runs (a
// feature below it that set one).
func supplyRig(t *testing.T, onToSpot func(time.Time)) *rig {
	t.Helper()
	places := []string{"combat", "spots", "orders", "status", "trip", "usemeter", "death", "shop", "supplytrip"}
	var cfg botclient.BrainConfig
	for _, f := range []botclient.Feature{
		botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeaturePanelOrders,
		botclient.FeatureGatekeeperTrip, botclient.FeatureDeath, botclient.FeatureShop, botclient.FeatureSupplyTrip,
	} {
		cfg.Persona.Features |= 1 << f
	}
	cfg.AttachLink()
	cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}}, botclient.DefaultSupplyConfig())
	cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	cfg.Persona.Lead.GatherRange = 1000
	var table []featureEntry
	for _, e := range features() {
		if !slices.Contains(places, e.place) {
			continue
		}
		if e.place == "orders" {
			inner := e.wire
			e.wire = func(b *Brain) {
				inner(b)
				if h := valueOf(b, "orders", func() *orders.Orders { panic("orders built twice") }).Hooks(); h != nil {
					h.ToSpot = onToSpot
				}
			}
		}
		table = append(table, e)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	for _, ev := range []botclient.Event{
		botclient.PartySmallWindowAll{LeaderID: 50, Members: []botclient.PartyMember{{ObjectID: 50, Name: "Lead"}}},
		botclient.CharInfo{ObjectID: 50, Name: "Lead", Pos: botclient.Point{X: 100}},
		botclient.ItemList{Items: []botclient.Item{{ObjectID: 70, TemplateID: 736, Count: 1}}},
	} {
		w.Apply(ev, t0)
	}
	return r
}

// TestSupplyTripEntryDrives holds what the entry wires to what it reads: orders' ToSpot
// chained to the one set before it, a trip under way read by death's TripActive and the
// trip's SupplyCause and SupplyWalk, the warp handler told only of a loading-screen
// teleport and the arrival it tells as the derived event TownArrived, and the status's
// read of the gate, which opens none.
func TestSupplyTripEntryDrives(t *testing.T) {
	var told int
	r := supplyRig(t, func(time.Time) { told++ })
	b := r.b
	s := peek[*supplytrip.SupplyTrip](b, "supplytrip")
	death := peek[*death.Death](b, "death").Hooks()
	tr := peek[*trip.Trip](b, "trip").Hooks()
	var arrivals int
	typ := reflect.TypeOf(facts.TownArrived{})
	b.lists.derived[typ] = append(b.lists.derived[typ], func(any, time.Time) { arrivals++ })

	// An order to a spot runs the one before it and ends the gate.
	for _, start := range b.starts {
		start(t0)
	}
	if !s.PrepArmed() {
		t.Fatal("the start armed no gate for a bot with a registry, a map and the shop")
	}
	peek[*orders.Orders](b, "orders").Hooks().ToSpot(t0)
	if told != 1 || s.PrepArmed() {
		t.Errorf("ToSpot ran the previous one %d times and left the gate armed %v, want once and not", told, s.PrepArmed())
	}

	// The status reads the gate; the spot rule's own ask opens it.
	death.Revived(t0)
	status, spot := peek[*status.Status](b, "status").Hooks().Preparing, peek[*spots.Spots](b, "spots").Hooks().Preparing
	for range 2 {
		if !status() {
			t.Fatal("the status does not see the gate armed by a respawn, or its read opened it")
		}
	}
	if spot() || status() {
		t.Error("the spot rule's ask found a short supply with no merchant, or the gate stayed armed after it")
	}

	// A trip under way: the supply rule reads the Scroll of Escape.
	s.Hooks().DemandFound = func() bool { return true }
	if death.TripActive() || tr.SupplyWalk() {
		t.Fatal("a trip is under way before the rule ran")
	}
	a, ok := b.rules.play["supply"].run(t0)
	if !ok || a.Kind() != botclient.ActUseItem {
		t.Fatalf("supply rule = %v %v, want the Scroll of Escape's use", a.Kind(), ok)
	}
	if !death.TripActive() || tr.SupplyCause() != trip.CauseSale || tr.SupplyWalk() {
		t.Errorf("trip active %v cause %v walk %v, want active, the sale's, no walk", death.TripActive(), tr.SupplyCause(), tr.SupplyWalk())
	}
	tr.SetWalk()
	if !tr.SupplyWalk() {
		t.Error("the trip's SetWalk did not turn the supply trip into a walk")
	}

	// The recall goes out, then lands: a correction in place is no landing.
	b.sends.hooks["supplyTripSent"].run(a, t0)
	warp := b.lists.handlers["supplyWarp"].fn
	warp(facts.OwnWarp{Fast: true}, t0.Add(time.Second))
	if !death.TripActive() || arrivals != 0 {
		t.Errorf("a correction in place: trip active %v, arrivals %d, want it going, none", death.TripActive(), arrivals)
	}
	warp(facts.OwnWarp{}, t0.Add(2*time.Second))
	if death.TripActive() || arrivals != 1 {
		t.Errorf("the landing: trip active %v, arrivals %d, want it over, one", death.TripActive(), arrivals)
	}
}
