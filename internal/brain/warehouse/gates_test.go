package warehouse

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// gates is a stash rig with the real packages whose state gates the stash under
// the warehouse: the shop (its visit), the supply trip (its preparation gate) and
// the spots (the spot the bot farms), built over the rig's world, persona and
// travel map. The bot is out of Scrolls of Escape with adena to buy them, so the
// shop has a visit to make and the gate a supply short.
type gates struct {
	*rig
	shop  *shop.Shop
	trip  *supplytrip.SupplyTrip
	spots *spots.Spots
}

func newGates(t *testing.T) *gates {
	t.Helper()
	r := stashRig(t, item(100, adena, 100000), item(102, skins, 10))
	r.persona.Supply = botclient.SupplyPolicy{Refill: 25, Escapes: 2}
	r.persona.Shop.Reach = 8000
	r.persona.Spots = botclient.DefaultPersona().Spots
	r.persona.Warehouse.Reach = 1000
	r.world.SetGround(splitNav(t).Engine)
	r.world.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 1500, Y: 2000}}, t0)
	r.world.Apply(botclient.NPCInfo{ObjectID: objB, NPCID: keeperA, Pos: Point{X: 1600, Y: 2000}}, t0)
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "s", Center: datapack.Point{X: 1000, Y: 2000}, MinLevel: 38, MaxLevel: 42, MaximumNPCs: 3}}, 1)
	wk := walk.New(r.world, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), splitNav(t), walk.Hooks{})
	meter := usemeter.New(usemeter.Deps{World: r.world, Persona: r.persona, Travel: r.cfg.Travel})
	g := &gates{rig: r}
	g.shop = shop.New(shop.Deps{
		World: r.world, Persona: r.persona, Travel: r.cfg.Travel, Meter: meter,
		Visitor:  errand.NewVisitor(errand.Config{World: r.world, Walker: wk, Cfg: r.cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(r.world, nil, nil), Needs: &needs.List{},
	})
	g.spots = spots.New(spots.Deps{World: r.world, Persona: r.persona, Cfg: r.cfg, Walker: wk, Clock: &fakeClock{now: t0}})
	g.trip = supplytrip.New(supplytrip.Deps{World: r.world, Persona: r.persona, Cfg: r.cfg, Spots: g.spots, Meter: meter, Shop: g.shop})
	r.w.d.Shop, r.w.d.Trip, r.w.d.Spots = g.shop, g.trip, g.spots
	return g
}

// claim has the bot claim its spot and, if arrive, walk to it and reach it.
func (g *gates) claim(now time.Time, arrive bool) {
	g.t.Helper()
	if _, ok := g.spots.Rule(now); !ok || !g.spots.Farm().Held {
		g.t.Fatalf("no spot claimed: farm %+v (%s)", g.spots.Farm(), g.spots.Why())
	}
	if !arrive {
		return
	}
	g.world.Apply(botclient.StopMove{ObjectID: selfID, Pos: g.spots.Farm().At}, now)
	for k := range 3 {
		g.spots.Rule(now.Add(time.Duration(k+1) * time.Second))
	}
	if f := g.spots.Farm(); !f.Held || !f.Arrived {
		g.t.Fatalf("the spot is not reached: farm %+v", f)
	}
}

// TestQueueStashGates holds the three states that keep an arrival's stash from
// starting, each read from the real package: a shop visit under way and the
// armed preparation gate with a supply short leave the stash due (it starts once
// they are over), a bot back at the spot it reached drops it, and one that only
// claimed the spot still stashes.
func TestQueueStashGates(t *testing.T) {
	now := t0.Add(time.Hour)
	tests := []struct {
		name  string
		setup func(g *gates)
		// due is whether the stash is still due after the call, running whether it
		// started.
		due, running bool
	}{
		{name: "no gate", running: true},
		{
			name: "a shop visit under way", due: true,
			setup: func(g *gates) {
				g.shop.DueNow()
				if _, ok := g.shop.Rule(now); !ok || !g.shop.Active() {
					g.t.Fatal("the shop has no visit under way")
				}
			},
		},
		{
			name: "the preparation gate armed with a supply short", due: true,
			setup: func(g *gates) {
				g.trip.Arm(now)
				if !g.trip.Preparing() {
					g.t.Fatal("the gate holds nothing")
				}
			},
		},
		{
			name: "the gate armed with nothing short", running: true,
			setup: func(g *gates) {
				g.world.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: item(110, scroll, 5)}}}, t0)
				g.trip.Arm(now)
				if g.trip.Preparing() {
					g.t.Fatal("the gate holds with nothing short")
				}
			},
		},
		{name: "at a spot it reached", setup: func(g *gates) { g.claim(now, true) }},
		{name: "a spot claimed, not reached", running: true, setup: func(g *gates) { g.claim(now, false) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := newGates(t)
			if tc.setup != nil {
				tc.setup(g)
			}
			g.w.queueStash(now)
			if g.w.stashDue != tc.due || g.w.Running() != tc.running {
				t.Fatalf("stashDue %v running %v, want %v %v", g.w.stashDue, g.w.Running(), tc.due, tc.running)
			}
			if g.w.Stash().Outcome != botclient.WarehouseNone {
				t.Errorf("stash %+v, want none recorded", g.w.Stash())
			}
		})
	}
}
