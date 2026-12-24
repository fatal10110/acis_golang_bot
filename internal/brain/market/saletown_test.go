package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The towns of the sale town tests, 20000 apart and a third at 40000, each with its gatekeeper.
const (
	gateHome  = int32(30001)
	gateFar   = int32(30002)
	farGate   = int32(20000)
	shopFar   = int32(0x7001)
	shopHome  = int32(0x7002)
	shopFar2  = int32(0x7003)
	salePayer = int32(0x7004)
)

// saleTownDP is the cast with a gatekeeper in two towns, the home one's fare to the far one fare; a
// third town at 2*farGate with a fare of third from the home one when third is above 0.
func saleTownDP(fare, third int) *datapack.Datapack {
	dp := datapackOf()
	dp.InstantTeleports = travel.InstantTable{}
	dp.Teleports = travel.TeleportTable{}
	maker := dp.Spawnlist.Makers[0]
	gates := []struct {
		npc  int32
		at   int32
		dest int32
		fare int
	}{{gateHome, 0, farGate, fare}, {gateFar, farGate, 0, fare}}
	for _, g := range gates {
		dp.NPCs[g.npc] = datapack.NPC{ID: g.npc, Type: "Gatekeeper"}
		maker.Spawns = append(maker.Spawns, datapack.Spawn{NPCID: g.npc, Positions: []datapack.Position{{X: g.at}}})
		dp.Teleports[int(g.npc)] = []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: g.fare, Location: location.Location{X: int(g.dest)}}}
	}
	if third > 0 {
		const gateThird = int32(30003)
		dp.NPCs[gateThird] = datapack.NPC{ID: gateThird, Type: "Gatekeeper"}
		maker.Spawns = append(maker.Spawns, datapack.Spawn{NPCID: gateThird, Positions: []datapack.Position{{X: 2 * farGate}}})
		dp.Teleports[int(gateThird)] = []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: third, Location: location.Location{X: 0}}}
		dp.Teleports[int(gateHome)] = append(dp.Teleports[int(gateHome)], travel.Teleport{Kind: travel.KindStandard, PriceID: 57, PriceCount: third, Location: location.Location{X: int(2 * farGate)}})
	}
	return dp
}

// saleTownRig is a market with the real trip on the towns of dp, the bot standing in the home town
// carrying items, on a board of those towns.
func saleTownRig(t *testing.T, dp *datapack.Datapack, items ...botclient.Item) *rig {
	t.Helper()
	r := newRigDP(t, dp, nil, items...)
	st := status.New(status.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.cfg.Market = botclient.NewStoreRegistry(r.tm.Towns(), nil, 5, 150)
	r.rebuild()
	r.m.d.Trip = trip.New(trip.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Status: st})
	return r
}

// wants puts a workshop listing of owner at x on the board, with a want of one skin at price.
func (r *rig) wants(owner, x int32, price int64) {
	r.t.Helper()
	r.publishAt(workshopListing(owner, 0), x)
	var w botclient.WantPiece
	w.SetItem(skinTpl)
	w.SetUnits(1)
	w.SetPrice(price)
	r.cfg.Market.SetWants(owner, []botclient.WantPiece{w})
}

// TestSaleTown is the town a supply trip takes a found item to (DH6, the present saleTown's item half): another town of
// the board only when no buyer of the own town offers more than both the fare and what a merchant pays, a
// buyer there does, and the adena past the gear floor pays the fare.
func TestSaleTown(t *testing.T) {
	skin := botclient.Item{ObjectID: 10, TemplateID: skinTpl, Count: 1, SubCategory: 5}
	far := botclient.Point{X: farGate}
	tests := []struct {
		name  string
		fare  int
		items []botclient.Item
		setup func(r *rig)
		want  botclient.Point
	}{
		{name: "a far workshop wants it", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) { r.wants(shopFar, farGate+100, 1000) }, want: far},
		{name: "a want at the fare", fare: 1000, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) { r.wants(shopFar, farGate+100, 1000) }},
		{name: "a want at what a merchant pays", fare: 1, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) { r.wants(shopFar, farGate+100, 5) }},
		{name: "the own town's workshop wants it too", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {
			r.wants(shopFar, farGate+100, 1000)
			r.wants(shopHome, 100, 1000)
		}},
		{name: "a customer pays for it", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {
			r.wants(shopFar, farGate+100, 1000)
			var d botclient.DemandPiece
			d.SetItem(skinTpl)
			d.SetMost(9000)
			d.SetPays(600)
			d.SetUnits(1)
			r.cfg.Market.SetDemand(salePayer, []botclient.DemandPiece{d})
		}},
		{name: "a fare the adena past the floor does not pay", fare: 1000, items: []botclient.Item{adena(1500), skin}, setup: func(r *rig) { r.wants(shopFar, farGate+100, 1000000) }},
		{name: "a fare the adena past the floor pays", fare: 1000, items: []botclient.Item{adena(2500), skin}, setup: func(r *rig) { r.wants(shopFar, farGate+100, 1000000) }, want: far},
		{name: "a bot with karma", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {
			r.wants(shopFar, farGate+100, 1000)
			r.w.Self.Karma = 5
		}},
		{name: "no item", fare: 100, items: []botclient.Item{adena(5000)}, setup: func(r *rig) { r.wants(shopFar, farGate+100, 1000) }},
		{name: "kept for its own use", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {
			r.wants(shopFar, farGate+100, 1000)
			r.p.Shop.Keep = []int32{skinTpl}
		}},
		{name: "a workshop sells to no customer", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {
			r.wants(shopFar, farGate+100, 1000)
			r.p.Workshop.TownMax = 1
		}},
		{name: "no buyer anywhere", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {}},
		{name: "no board", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {
			r.wants(shopFar, farGate+100, 1000)
			r.cfg.Market = nil
		}},
		{name: "no trip", fare: 100, items: []botclient.Item{adena(5000), skin}, setup: func(r *rig) {
			r.wants(shopFar, farGate+100, 1000)
			r.m.d.Trip = nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := saleTownRig(t, saleTownDP(tt.fare, 0), tt.items...)
			tt.setup(r)
			if got := r.m.SaleTown(at(time.Minute)); got != tt.want {
				t.Fatalf("SaleTown = %v, want %v", got, tt.want)
			}
		})
	}
	if got := (*Market)(nil).SaleTown(at(time.Minute)); got != (botclient.Point{}) {
		t.Errorf("SaleTown of no market = %v", got)
	}
}

// TestSaleTownCheapest is the cheapest fare of the towns that take the item.
func TestSaleTownCheapest(t *testing.T) {
	r := saleTownRig(t, saleTownDP(3000, 1000), adena(50000), botclient.Item{ObjectID: 10, TemplateID: skinTpl, Count: 1, SubCategory: 5})
	r.wants(shopFar, farGate+100, 1000000)
	r.wants(shopFar2, 2*farGate+100, 1000000)
	if got := r.m.SaleTown(at(time.Minute)); got != (botclient.Point{X: 2 * farGate}) {
		t.Fatalf("SaleTown = %v, want the farthest town: its fare is the cheapest", got)
	}
}

// TestSaleTownWith is the other sale's half of the town test: with no item to carry, a town it takes at
// the fare is the goal, and the own town it takes keeps the trip there.
func TestSaleTownWith(t *testing.T) {
	r := saleTownRig(t, saleTownDP(100, 0), adena(5000))
	far := botclient.Point{X: farGate}
	takes := func(want map[int]bool) func(int, int64) bool {
		return func(town int, fare int64) bool { return want[town] && fare < 1000 }
	}
	home, _ := r.cfg.Market.Town(botclient.Point{})
	farTown, _ := r.cfg.Market.Town(far)
	for _, tt := range []struct {
		name  string
		takes func(int, int64) bool
		want  botclient.Point
	}{
		{"no other sale and no item", nil, botclient.Point{}},
		{"a far town takes it", takes(map[int]bool{farTown: true}), far},
		{"the own town takes it", takes(map[int]bool{home: true, farTown: true}), botclient.Point{}},
		{"no town takes it", takes(nil), botclient.Point{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.m.SaleTownWith(at(time.Minute), tt.takes); got != tt.want {
				t.Fatalf("SaleTownWith = %v, want %v", got, tt.want)
			}
		})
	}
}
