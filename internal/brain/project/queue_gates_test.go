package project

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang/shared/opcode"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// escape is the Scroll of Escape, which the grocer sells here so that a bot with none has a shop visit
// to make and a supply short.
const escape = int32(736)

// gates is a project rig with the real packages whose state gates the project's visit under the
// warehouse: the shop (its visit), the supply trip (its preparation gate) and the spots (the spot the
// bot farms), built over the rig's world, persona and travel map, on the split navigation. The bot is out
// of Scrolls of Escape with adena to buy them. Each is the real package, as the project reads it.
type gates struct {
	*rig
	shop  *shop.Shop
	trip  *supplytrip.SupplyTrip
	spots *spots.Spots
}

func newGates(t *testing.T, items ...botclient.Item) *gates {
	t.Helper()
	dp := datapackOf()
	dp.Items[escape] = datapack.Item{ID: escape, Price: 400, Weight: 5}
	dp.Prices[escape] = 400
	dp.Stackable[escape] = true
	dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: escape, Price: 400})
	r := newRigDP(t, dp, &botclient.Project{Recipe: rProd, Product: prod, Started: t0}, func(p *botclient.Persona) {
		p.Supply = botclient.SupplyPolicy{Refill: 25, Escapes: 2}
		p.Shop.Reach = 8000
		p.Spots = botclient.DefaultPersona().Spots
	}, items...)
	r.w.SetGround(splitNav(t).Engine)
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 1500, Y: 2000}}, t0)
	r.w.Apply(botclient.NPCInfo{ObjectID: keeperObj, NPCID: keeperNPC, Pos: Point{X: 1600, Y: 2000}}, t0)
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "s", Center: datapack.Point{X: 1000, Y: 2000}, MinLevel: 14, MaxLevel: 16, MaximumNPCs: 3}}, 1)
	wk := walk.New(r.w, r.clock, nil, r.metrics, splitNav(t), walk.Hooks{})
	g := &gates{rig: r}
	g.shop = shop.New(shop.Deps{
		World: r.w, Persona: r.p, Travel: r.tm, Meter: r.meter,
		Visitor:  errand.NewVisitor(errand.Config{World: r.w, Walker: wk, Cfg: r.cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(r.w, nil, nil), Needs: &needs.List{},
	})
	g.spots = spots.New(spots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk, Clock: r.clock})
	g.trip = supplytrip.New(supplytrip.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Spots: g.spots, Meter: r.meter, Shop: g.shop})
	r.pj.d.Shop, r.pj.d.SupplyTrip, r.pj.d.Spots = g.shop, g.trip, g.spots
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
	g.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: g.spots.Farm().At}, now)
	for k := range 3 {
		g.spots.Rule(now.Add(time.Duration(k+1) * time.Second))
	}
	if f := g.spots.Farm(); !f.Held || !f.Arrived {
		g.t.Fatalf("the spot is not reached: farm %+v", f)
	}
}

// TestQueueGates holds the states that keep an arrival's project visit from starting, each read from the
// real package: a request queued ahead of the project's, a shop visit under way and the armed preparation
// gate with a supply short leave the visit due (it starts once they are over), a bot back at the spot it
// reached drops it, and one that only claimed the spot still goes.
func TestQueueGates(t *testing.T) {
	now := at(time.Hour)
	items := []botclient.Item{adena(5000), scrollOf(15, scProd)}
	tests := []struct {
		name  string
		items []botclient.Item
		setup func(g *gates)
		// due is whether the open is still due after the call, running whether it started.
		due, running bool
	}{
		{name: "no gate", running: true},
		{
			name: "a request queued ahead of the project's", due: true,
			setup: func(g *gates) {
				g.wh.Put(warehouse.SourceStash, warehouse.Request{Look: true, Reach: 5000})
				if !g.wh.Ahead(warehouse.SourceProject) {
					g.t.Fatal("nothing is queued ahead")
				}
			},
		},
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
			name: "the gate armed with nothing short", running: true, items: append([]botclient.Item{stack(30, escape, 5)}, items...),
			setup: func(g *gates) {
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
			its := tc.items
			if its == nil {
				its = items
			}
			g := newGates(t, its...)
			if tc.setup != nil {
				tc.setup(g)
			}
			g.pj.Arrived()
			g.pj.Queue(now)
			started := g.wh.Running() && g.wh.From() == warehouse.SourceProject
			if g.pj.due != tc.due || started != tc.running {
				t.Fatalf("due %v started %v, want %v %v", g.pj.due, started, tc.due, tc.running)
			}
		})
	}
}

// TestQueueValuablesFees keeps the deposit fees of the valuables the merchant's visits never spend: the
// rows the project deposits are paid from the adena past them, as the warehouse's other deposits (30 a
// row; HoldRows 6 keeps 180).
func TestQueueValuablesFees(t *testing.T) {
	row := func(obj, tmpl int32) botwire.WarehouseRow {
		return botwire.WarehouseRow{Object: obj, Item: tmpl, Count: 1}
	}
	tests := []struct {
		name  string
		adena int32
		fees  bool
		rows  []botwire.WarehouseRow
	}{
		{name: "no valuables: every row", adena: 269, rows: []botwire.WarehouseRow{row(10, matA), row(12, gem), row(15, scProd)}},
		{name: "the valuables keep their fees: two rows", adena: 269, fees: true, rows: []botwire.WarehouseRow{row(10, matA), row(12, gem)}},
		{name: "the valuables keep their fees: one row", adena: 215, fees: true, rows: []botwire.WarehouseRow{row(10, matA)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := open(t, rProd, prod, func(p *botclient.Persona) { p.Valuables = botclient.DefaultValuablePolicy() },
				adena(tt.adena), scrollOf(15, scProd), stack(10, matA, 1), stack(12, gem, 1))
			r.keeperInSight()
			r.know()
			if tt.fees {
				r.pj.d.Valuables = valuables.New(valuables.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Book: botclient.NewValuables(), Warehouse: r.wh})
			}
			r.pj.Arrived()
			r.pj.Queue(at(time.Hour))
			if !r.wh.Running() || r.wh.From() != warehouse.SourceProject {
				t.Fatalf("running %v from %v, want the project's deposit", r.wh.Running(), r.wh.From())
			}
			a, ok := r.drive(at(time.Hour))
			if want := requestOf(byte(opcode.GameClientSendWarehouseDeposit), tt.rows...); !ok || string(a.Payload()) != string(want) {
				t.Fatalf("deposit %x %v, want %x", a.Payload(), ok, want)
			}
		})
	}
}

// TestQueueEmptyWithdrawal is that a complete project whose chain the bot carries whole asks the
// warehouse for nothing: no request, the open spent. (The return is also guarded by the warehouse, which
// refuses an empty request; this holds the observable.)
func TestQueueEmptyWithdrawal(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd), stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 2))
	r.workshop(0x7001, 100, 99, rProd, rMid)
	r.keeperInSight()
	r.know()
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	if r.wh.Running() || r.pj.due {
		t.Fatalf("running %v due %v, want no request and the open spent", r.wh.Running(), r.pj.due)
	}
}

// useParty gives the project a real party that keeps a recipe scroll aside for a workshop after a
// hand-over that timed out (what its sale must leave): the bot a member of the workshop's finders keepers
// party, its scroll owed and the hand-over past its wait. The party is the real one, driven as its
// loot specs drive it.
func (r *rig) useParty(scroll int32) *party.Party {
	r.t.Helper()
	const ws = int32(0x100000c1)
	claims := botclient.NewGroundClaims()
	claims.Keep(ws, t0)
	r.cfg.Ground = claims
	p := party.New(party.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	p.Hooks().Trading = true
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: ws, Loot: int32(wireconst.LootFindersKeepers), Members: []botclient.PartyMember{
		{ObjectID: ws, Name: "Wsh", HP: 100, MaxHP: 100, Level: 20},
	}}, t0)
	r.w.Apply(botclient.CharInfo{ObjectID: ws, Name: "Wsh", Pos: Point{X: 20}, RunSpeed: 100, Running: true}, t0)
	p.KeeperTick(t0)
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x30000021, TemplateID: scroll, Count: 1},
	}}}, at(time.Second))
	r.w.Apply(botclient.PartySmallWindowDeleteAll{}, at(2*time.Second))
	claims.Unkeep(ws)
	p.KeeperTick(at(2 * time.Second))
	p.CraftGiveRule(at(2*time.Second + 3*time.Minute))
	if !p.CraftAside(scroll) {
		r.t.Fatal("the party keeps no scroll aside")
	}
	r.pj.d.Party = p
	return p
}

// TestSaleScrollsAside is that a scroll the party keeps aside for a workshop's later hand-over is no
// sale scroll (#1020), while another still is.
func TestSaleScrollsAside(t *testing.T) {
	r := newRig(t, nil, nil, adena(5000), scrollOf(10, scMid), scrollOf(11, scShirt))
	if got := r.pj.saleScrolls(); len(got) != 2 {
		t.Fatalf("saleScrolls %v, want both scrolls with no party", got)
	}
	r.useParty(scMid)
	if got := r.pj.saleScrolls(); len(got) != 1 || got[0] != scShirt {
		t.Fatalf("saleScrolls %v, want the scroll the party keeps aside left out", got)
	}
}

// TestQueueIncomplete is that a project whose scroll is neither carried nor stored is not complete
// though a known workshop lists every step: the visit collects (a look and the deposit of what the bot
// carries) instead of waiting on a withdrawal that has no rows.
func TestQueueIncomplete(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), stack(10, mid, 1), stack(12, gem, 2))
	r.workshop(0x7001, 100, 99, rProd)
	r.keeperInSight()
	inv, stock := r.mk.ChainStock()
	if !r.pj.Orderable(inv, stock, at(time.Hour)) || r.pj.Complete() {
		t.Fatalf("orderable %v complete %v, want a workshop that lists the chain and no scroll", r.pj.Orderable(inv, stock, at(time.Hour)), r.pj.Complete())
	}
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	if !r.wh.Running() || r.wh.From() != warehouse.SourceProject {
		t.Fatalf("running %v from %v, want the project's request: a look and a deposit", r.wh.Running(), r.wh.From())
	}
}
