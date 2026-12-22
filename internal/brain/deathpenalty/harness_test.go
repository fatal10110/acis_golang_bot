package deathpenalty

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	mobID  = int32(0x20000001)
	// The Scrolls: Recovery of the bands the tests use (data/xml/items/8500-8599.xml).
	recoveryNoGrade = int32(8594) // levels 0 to 19
	recoveryD       = int32(8595) // levels 20 to 39
	// recoveryPrice is a Scroll: Recovery's base price at the merchants
	// (buyLists.xml, 2300 at the cheapest); merchant is the template selling it.
	recoveryPrice = int32(2300)
	merchant      = int32(30001)
	// floor is the adena the supplies tier keeps back in the tests.
	floor = int64(5000)
)

// town is where the trip starts: the merchant's spawn lies 500 from it.
var town = botclient.Point{X: 10000}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("deathpenalty: a test sets no timer")
}

// rig is a Deathpenalty over a world at t0 with a level 10 bot standing at the
// origin, a persona that lifts its penalty and has the shop, a real combat, and
// a travel map whose merchant sells the no-grade scroll at recoveryPrice.
type rig struct {
	t       testing.TB
	w       *botclient.World
	persona *botclient.Persona
	tm      *botclient.TravelMap
	c       *combat.Combat
	start   *botclient.Point
	// noFloor leaves Hooks.Floor unset, as a brain with no shop does.
	noFloor bool
	noTrip  bool
	d       *Deathpenalty
}

func newRig(t testing.TB) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 200, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.Level, w.Self.ClassID = 10, 0
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	persona := &botclient.Persona{}
	persona.Features |= 1<<botclient.FeatureDeathPenalty | 1<<botclient.FeatureShop
	persona.Recover.LiftDeathPenalty = true
	persona.Shop.Reach = 1000
	tm := botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "town", Spawns: []datapack.Spawn{
			{NPCID: merchant, Positions: []datapack.Position{{X: town.X + 500}}},
		}}}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: recoveryNoGrade, Price: recoveryPrice}}}},
	}, botclient.SupplyConfig{})
	stand := &kit.SitStand{}
	build := func() facts.Build { return facts.Build{} }
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: stand.Action})
	r := &rig{t: t, w: w, persona: persona, tm: tm, start: &town}
	r.c = combat.New(combat.Deps{World: w, Persona: persona, Travel: tm, Build: build, Walker: wk, Stand: stand})
	r.rebuild()
	return r
}

// rebuild makes the Deathpenalty again from the rig's fields, before the test's
// first decision.
func (r *rig) rebuild() {
	d := Deps{World: r.w, Persona: r.persona, Travel: r.tm, Combat: r.c}
	if !r.noTrip {
		d.TripStart = func() *botclient.Point { return r.start }
	}
	if !r.noFloor {
		d.Hooks.Floor = func() int64 { return floor }
	}
	r.d = New(d)
}

// rebuildNoTrip is the Deathpenalty of a brain whose set lacks trip.
func (r *rig) rebuildNoTrip() { r.noTrip = true }

// penalty gives the bot death penalty level n.
func (r *rig) penalty(n int32) {
	r.t.Helper()
	r.w.Apply(botclient.EtcStatusUpdate{DeathPenalty: n}, t0)
}

// carry gives the bot the items, as its inventory.
func (r *rig) carry(items ...botclient.Item) {
	r.t.Helper()
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

func scroll(object, template, count int32) botclient.Item {
	return botclient.Item{ObjectID: object, TemplateID: template, Count: count}
}

func adenaStack(n int32) botclient.Item { return scroll(0x30000099, adena, n) }
