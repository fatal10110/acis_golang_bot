package gear

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPlanBuysTheBetterPiece holds the plan to what merchants sell that beats what the
// bot wears, the adena past the gear tier's floor aside: the first of its pieces is the
// goal, and its price is the sum of the cheapest base prices.
func TestPlanBuysTheBetterPiece(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom), wear(303, swordB), adena(100000))
	ids, set := r.g.Plan()
	if !has(ids, strongTop) || has(ids, weakTop) || has(ids, heavyTop) || len(set) != 0 {
		t.Errorf("Plan = %v, %v, want the strong top alone", ids, set)
	}
	goal, _ := r.g.Goal()
	if !slices.Equal(goal, ids[:1]) {
		t.Errorf("Goal = %v, want the first of %v", goal, ids)
	}
	if got := r.g.Price([]int32{strongTop, weakTop}); got != 9500 {
		t.Errorf("Price = %d, want 9500", got)
	}
	if got := r.g.Spend([]int32{strongTop, weakTop}); got != 9500 {
		t.Errorf("Spend = %d, want 9500", got)
	}
	rows := r.g.Wants()
	if len(rows) != 1 || rows[0] != (BuyRow{Item: strongTop, Count: 1}) {
		t.Errorf("Wants = %v, want one strong top", rows)
	}
}

// TestPlanOff holds the plan to nothing without Buy, Equip or a travel map.
func TestPlanOff(t *testing.T) {
	for name, mod := range map[string]func(r *rig){
		"buy off":    func(r *rig) { r.p.Gear.Buy = false },
		"equip off":  func(r *rig) { r.p.Gear.Equip = false },
		"no travel":  func(r *rig) { r.cfg.Travel = nil },
		"no persona": func(r *rig) { r.rebuild(); r.g.d.Persona = nil },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom), adena(100000))
			mod(r)
			if ids, set := r.g.Plan(); ids != nil || set != nil {
				t.Errorf("Plan = %v, %v, want none", ids, set)
			}
			if r.g.Wants() != nil || r.g.Jump() != nil || r.g.ShopGoal() != nil {
				t.Error("an off plan buys or saves")
			}
		})
	}
}

// TestNoMarket holds the price hook's off answer: with no market, the pieces the plan
// ranks are the ones merchants sell and the shop plan is the plan. With a market that
// lists a store-only piece, it is ranked and priced, and the shop plan leaves it out.
func TestNoMarket(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom), adena(100000))
	m := r.cfg.Travel
	if got := r.g.PlanPieces(); !slices.Equal(got, m.ShopGear()) {
		t.Errorf("PlanPieces = %v, want what merchants sell %v", got, m.ShopGear())
	}
	if r.g.PiecePrice(storeLegs) != 0 {
		t.Error("a store-only piece is priced with no market")
	}
	plan, _ := r.g.Plan()
	shop, _ := r.g.ShopPlan()
	if !slices.Equal(plan, shop) {
		t.Errorf("ShopPlan = %v, Plan = %v: want the same with no market", shop, plan)
	}

	r.hook.Listings = func() (map[int32]int64, []int32) {
		return map[int32]int64{storeLegs: 3000}, []int32{storeLegs}
	}
	r.rebuild()
	if got := r.g.PlanPieces(); !has(got, storeLegs) || !slices.Equal(got[:len(m.ShopGear())], m.ShopGear()) {
		t.Errorf("PlanPieces with a market = %v, want merchants' first then the store's", got)
	}
	if got := r.g.PiecePrice(storeLegs); got != 3000 {
		t.Errorf("PiecePrice = %d, want the listing's 3000", got)
	}
	plan, _ = r.g.Plan()
	if !has(plan, storeLegs) {
		t.Errorf("Plan with a market = %v, want the store's legs", plan)
	}
	shop, _ = r.g.ShopPlan()
	if has(shop, storeLegs) {
		t.Errorf("ShopPlan = %v holds the store-only legs", shop)
	}
}

// TestExchangePrice holds the exchange hook: a piece no merchant sells is priced by its
// cheapest exchange row, the adena it takes (Spend) apart from the carried crystals'
// opportunity cost (Cost); the lower of the market's price and the exchange's wins.
func TestExchangePrice(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom))
	r.hook.ExchangeOffer = func(id int32) (Offer, bool) {
		if id == storeLegs {
			return Offer{Cost: 2500, Spend: 1200}, true
		}
		return Offer{}, false
	}
	r.hook.ViaExchange = func(id int32) bool { return id == storeLegs }
	r.rebuild()
	if got := r.g.PiecePrice(storeLegs); got != 2500 {
		t.Errorf("PiecePrice = %d, want the exchange's 2500", got)
	}
	if got := r.g.Spend([]int32{storeLegs}); got != 1200 {
		t.Errorf("Spend = %d, want the adena alone, 1200", got)
	}
	if got := r.g.PiecePrice(robeTop); got != 1000 {
		t.Errorf("PiecePrice of a merchant piece = %d, want its base price 1000", got)
	}
	r.hook.Listings = func() (map[int32]int64, []int32) { return map[int32]int64{storeLegs: 2000}, nil }
	r.rebuild()
	if got := r.g.PiecePrice(storeLegs); got != 2000 {
		t.Errorf("PiecePrice with a cheaper market = %d, want 2000", got)
	}
}

// TestPlanCache holds the plan cache to its inputs: the plan is computed once while
// every input holds, and again when one changes, each input in turn.
func TestPlanCache(t *testing.T) {
	tests := []struct {
		name   string
		replan bool
		setup  func(r *rig)
		change func(r *rig)
	}{
		{name: "nothing", change: func(r *rig) {}},
		{name: "another object's death", change: func(r *rig) { r.w.Apply(botclient.Die{ObjectID: 999}, t0) }},
		{name: "inventory", replan: true, change: func(r *rig) { r.bag(adena(100000), carry(401, weakTop)) }},
		{name: "skills", replan: true, change: func(r *rig) { r.know(botclient.ExpertiseSkill, 1) }},
		{name: "refused", replan: true, change: func(r *rig) { r.g.Refuse(strongTop) }},
		{name: "gear policy", replan: true, change: func(r *rig) { r.p.Gear.SetBonus++ }},
		{name: "travel map", replan: true, change: func(r *rig) {
			m := *r.cfg.Travel
			r.cfg.Travel = &m
		}},
		{
			name: "a book of the same size", replan: true, setup: func(r *rig) { r.w.Recipes.Dwarven = []int32{1} },
			change: func(r *rig) { r.w.Recipes.Dwarven = []int32{2} },
		},
		{name: "level", replan: true, change: func(r *rig) { r.w.Self.Level++ }},
		{name: "max load", replan: true, change: func(r *rig) { r.w.Self.MaxLoad += 10 }},
		{name: "clan", replan: true, change: func(r *rig) { r.w.Clan.ID = 7 }},
		{name: "listing price", replan: true, setup: func(r *rig) {
			prices := map[int32]int64{storeLegs: 3000}
			r.hook.Listings = func() (map[int32]int64, []int32) { return prices, []int32{storeLegs} }
			r.hook.ExchangeOffer = func(int32) (Offer, bool) { return Offer{}, false }
			r.rebuild()
			r.hook.Listings = func() (map[int32]int64, []int32) { return map[int32]int64{storeLegs: 3000}, []int32{storeLegs} }
		}, change: func(r *rig) {
			r.g.d.Hooks.Listings = func() (map[int32]int64, []int32) { return map[int32]int64{storeLegs: 2000}, []int32{storeLegs} }
		}},
		{name: "listing price of a shot or material", replan: true, setup: func(r *rig) {
			r.g.d.Hooks.Listings = func() (map[int32]int64, []int32) { return map[int32]int64{storeLegs: 3000, 1835: 10}, nil }
		}, change: func(r *rig) {
			r.g.d.Hooks.Listings = func() (map[int32]int64, []int32) { return map[int32]int64{storeLegs: 3000, 1835: 8}, nil }
		}},
		{name: "exchange refused", replan: true, change: func(r *rig) {
			r.g.d.Hooks.ExchangeRefused = func() map[botclient.MultisellSource]bool { return map[botclient.MultisellSource]bool{{}: true} }
		}},
		{name: "warehouse looked", replan: true, change: func(r *rig) {
			r.g.d.Hooks.Warehouse = func() botclient.WarehouseStatus { return botclient.WarehouseStatus{Known: true} }
		}},
		{name: "warehouse contents", replan: true, setup: func(r *rig) {
			r.g.d.Hooks.Warehouse = func() botclient.WarehouseStatus { return botclient.WarehouseStatus{Known: true} }
		}, change: func(r *rig) {
			r.g.d.Hooks.Warehouse = func() botclient.WarehouseStatus {
				return botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 5, TemplateID: setChest, Count: 1}}}
			}
		}},
		{name: "keep hook", replan: true, setup: func(r *rig) {
			r.p.Holds = func(*botclient.World, botclient.Item) botclient.Hold {
				return botclient.Hold{NoWear: r.w.Self.Load > 0}
			}
		}, change: func(r *rig) { r.w.Self.Load = 1 }},
		{name: "member inputs", replan: true, setup: func(r *rig) {
			r.p.Holds = func(*botclient.World, botclient.Item) botclient.Hold { return botclient.Hold{} }
			r.g.d.Hooks.OwnHold = func(botclient.Item) botclient.Hold { return botclient.Hold{} }
			r.g.d.Hooks.MemberInputs = func() MemberInputs { return MemberInputs{} }
		}, change: func(r *rig) {
			r.g.d.Hooks.MemberInputs = func() MemberInputs { return MemberInputs{Active: true, Materials: map[int32]bool{5: true}} }
		}},
		{name: "caller writes the plan", change: func(r *rig) {
			ids, _ := r.g.Plan()
			for i := range ids {
				ids[i] = 0
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom), carry(311, weakTop), adena(100000))
			if tt.setup != nil {
				tt.setup(r)
			}
			first, _ := r.g.Plan()
			base := r.g.Plans()
			if again, _ := r.g.Plan(); !slices.Equal(again, first) || r.g.Plans() != base {
				t.Fatalf("a second plan with nothing changed: plans %d -> %d, %v then %v", base, r.g.Plans(), first, again)
			}
			tt.change(r)
			r.g.Plan()
			if got := r.g.Plans() > base; got != tt.replan {
				t.Errorf("planned again = %v after %s, want %v", got, tt.name, tt.replan)
			}
			if tt.name == "caller writes the plan" {
				if again, _ := r.g.Plan(); !slices.Equal(again, first) {
					t.Errorf("a caller's write reached the cache: %v, want %v", again, first)
				}
			}
		})
	}
}

// TestPlanningFlag holds the recursion guard: while a plan is computed Planning is set,
// and LastPlan answers the last plan kept instead of planning again.
func TestPlanningFlag(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom), adena(100000))
	if _, ok := r.g.LastPlan(); ok {
		t.Error("a plan was kept before any")
	}
	var seen, asked bool
	r.p.Holds = func(*botclient.World, botclient.Item) botclient.Hold {
		seen = seen || r.g.Planning()
		_, ok := r.g.LastPlan()
		asked = asked || ok
		return botclient.Hold{}
	}
	ids, _ := r.g.Plan()
	if !seen {
		t.Error("the keep hook, asked by the plan, did not see it planning")
	}
	if r.g.Planning() {
		t.Error("Planning stays set after the plan")
	}
	if last, ok := r.g.LastPlan(); !ok || !slices.Equal(last, ids) {
		t.Errorf("LastPlan = %v, %v, want %v", last, ok, ids)
	}
	if asked {
		t.Error("LastPlan answered during the first plan, before any was kept")
	}
}
