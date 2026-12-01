package botclient

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// freshGearPlan is gearPlan computed with no plan kept, the kept ones left
// as they were.
func freshGearPlan(b *Brain) (ids, set []int32) {
	kept := b.gear.plan
	b.gear.plan = [2]planCache{}
	ids, set = b.gearPlan()
	b.gear.plan = kept
	return ids, set
}

// TestPlanCacheInputs checks the kept gear plan (#881): an event that
// changes none of the plan's inputs keeps it, a change of any one input
// plans again, and the plan returned is the one a brain with no plan kept
// computes.
func TestPlanCacheInputs(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(b *Brain)
		change func(b *Brain)
		plans  bool // whether the change plans again
	}{
		{name: "another object's death", change: func(b *Brain) { b.world.Apply(Die{ObjectID: 999}, t0) }},
		{name: "own status", change: func(b *Brain) { b.world.Apply(StatusUpdate{ObjectID: b.world.Self.ObjectID}, t0) }},
		{name: "adena", plans: true, change: func(b *Brain) {
			b.world.Apply(ItemList{Items: []Item{wornItem(301, robeTop), wornItem(302, robeBottom), adenaStack(1000)}}, t0)
		}},
		{name: "worn items", plans: true, change: func(b *Brain) {
			b.world.Apply(ItemList{Items: []Item{wornItem(301, robeTop), adenaStack(1000000)}}, t0)
		}},
		{name: "inventory written directly", plans: true, change: func(b *Brain) {
			it := b.world.Inventory.Items[302]
			it.Equipped = false
			b.world.Inventory.Items[302] = it
		}},
		{name: "level", plans: true, change: func(b *Brain) { b.world.Self.Level++ }},
		{name: "class", plans: true, change: func(b *Brain) { b.world.Self.ClassID = classHumanFight + 1 }},
		{name: "load", plans: true, change: func(b *Brain) { b.world.Self.Load += 10 }},
		{name: "expertise", plans: true, change: func(b *Brain) { b.world.Skills[expertiseSkill] = KnownSkill{ID: expertiseSkill, Level: 1} }},
		{name: "market price", plans: true, change: func(b *Brain) {
			b.listings.faded = map[int32]fadedPrice{robeTop: {price: 1, until: at(time.Hour)}}
			b.priceListings()
		}},
		{name: "faded price over", plans: true, setup: func(b *Brain) {
			b.listings.faded = map[int32]fadedPrice{robeTop: {price: 1, until: at(time.Minute)}}
			b.priceListings()
		}, change: func(b *Brain) { b.listingsTick(at(2 * time.Minute)) }},
		{name: "faded price held", setup: func(b *Brain) {
			b.listings.faded = map[int32]fadedPrice{robeTop: {price: 1, until: at(time.Minute)}}
			b.priceListings()
		}, change: func(b *Brain) { b.listingsTick(at(time.Second)) }},
		{name: "refused", plans: true, change: func(b *Brain) { b.gear.refused = map[int32]bool{robeTop: true} }},
		{name: "gear policy", plans: true, change: func(b *Brain) { b.persona.Gear.SetBonus++ }},
		{name: "shop reserve", plans: true, change: func(b *Brain) { b.persona.Shop.KeepAdena = 900000 }},
		{name: "member fees", plans: true, change: func(b *Brain) { b.member.fees = 50000 }},
		{name: "travel map", plans: true, change: func(b *Brain) {
			m := *b.cfg.Travel
			b.cfg.Travel = &m
		}},
		{name: "use meter", plans: true, change: func(b *Brain) { b.meter.fought, b.meter.minutes = 1, 1 }},
		{name: "clan shot grades", plans: true, setup: func(b *Brain) {
			b.world.Clan.ID, b.persona.ClanMember = memberClan, true
			b.cfg.Travel.recipes = map[int32]datapack.Recipe{}
			b.cfg.CraftBoard = NewCraftBoard()
			b.cfg.CraftBoard.Publish(memberClan, CrafterEntry{Bot: memberCrafty, ShotGrades: []int{1}})
		}, change: func(b *Brain) {
			b.cfg.CraftBoard.Publish(memberClan, CrafterEntry{Bot: memberCrafty, ShotGrades: []int{1, 2}})
		}},
		{name: "keep hook", plans: true, setup: func(b *Brain) {
			b.persona.Holds = func(*World, Item) Hold { return Hold{NoWear: b.member.fees > 0} }
		}, change: func(b *Brain) { b.member.fees = 1 }},
		{name: "caller writes the plan", change: func(b *Brain) {
			ids, _ := b.gearPlan()
			for i := range ids {
				ids[i] = 0
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := marketPlanBrain(t)
			if tt.setup != nil {
				tt.setup(b)
			}
			if ids, _ := b.gearPlan(); len(ids) == 0 {
				t.Fatal("gearPlan is empty, want pieces to buy")
			}
			tt.change(b)
			plans := b.gear.plans
			ids, set := b.gearPlan()
			if got := b.gear.plans > plans; got != tt.plans {
				t.Fatalf("planned again = %v, want %v", got, tt.plans)
			}
			wantIDs, wantSet := freshGearPlan(b)
			if !slices.Equal(ids, wantIDs) || !slices.Equal(set, wantSet) {
				t.Fatalf("gearPlan = %v, %v; want the fresh plan %v, %v", ids, set, wantIDs, wantSet)
			}
		})
	}
}

// TestPlanCacheAhead checks that the plan one grade ahead (jumpGoal) and
// the plan priced against a jump goal are kept apart: neither displaces
// the other, and a new jump price plans again.
func TestPlanCacheAhead(t *testing.T) {
	b := marketPlanBrain(t)
	b.gearPlan()
	b.gear.ahead = true
	b.planGear(0)
	b.gear.ahead = false
	plans := b.gear.plans
	b.gearPlan()
	b.gear.ahead = true
	b.planGear(0)
	b.gear.ahead = false
	if b.gear.plans != plans {
		t.Fatalf("gear plans = %d, want %d: the two plans displaced each other", b.gear.plans, plans)
	}
	ids, set := b.planGear(1000000)
	if b.gear.plans != plans+1 {
		t.Fatalf("gear plans = %d after a new jump price, want %d", b.gear.plans, plans+1)
	}
	b.gear.plan = [2]planCache{}
	if wantIDs, wantSet := b.planGear(1000000); !slices.Equal(ids, wantIDs) || !slices.Equal(set, wantSet) {
		t.Fatalf("planGear = %v, %v; want the fresh plan %v, %v", ids, set, wantIDs, wantSet)
	}
}

// TestPlanCacheDecisions checks the gear plans of a market bot with a
// workshop chain (#881): each decision reads the gear goal three times, the
// workshop chain (planChain), the market (marketWants) and the board
// demand (demandPieces), with other players' events between them. With no
// plan kept each read plans; with the plan kept the first one does, and the
// later decisions plan nothing.
func TestPlanCacheDecisions(t *testing.T) {
	const decisions = 5
	run := func(b *Brain, forget bool) int {
		plans := b.gear.plans
		for i := range decisions {
			now := at(time.Duration(i) * time.Second)
			b.world.Apply(Die{ObjectID: 999}, now)
			b.world.Apply(DeleteObject{ObjectID: 998}, now)
			for _, read := range []func(){
				func() { b.planChain(now) },
				func() { b.marketWants() },
				func() { b.demandPieces() },
			} {
				if forget {
					b.gear.plan = [2]planCache{}
				}
				read()
			}
		}
		return b.gear.plans - plans
	}
	b := newChainBrain(t, allChainFee)
	b.gear.plan = [2]planCache{}
	if got := run(b, true); got < 3*decisions {
		t.Fatalf("gear plans with none kept = %d, want at least %d", got, 3*decisions)
	}
	b.gear.plan = [2]planCache{}
	if got := run(b, false); got != 1 {
		t.Fatalf("gear plans with the plan kept = %d over %d decisions, want 1", got, decisions)
	}
	if b.chain.recipe != chainTop {
		t.Fatalf("chain recipe = %d, want %d", b.chain.recipe, chainTop)
	}
}

// TestPlanCacheGearPolicyKey checks that gearPolicyKey holds every field of
// GearPolicy but Classes, so a policy field added later is not left out of
// the plan's key.
func TestPlanCacheGearPolicyKey(t *testing.T) {
	if got, want := reflect.TypeFor[gearPolicyKey]().NumField(), reflect.TypeFor[GearPolicy]().NumField()-1; got != want {
		t.Fatalf("gearPolicyKey has %d fields, want %d: every GearPolicy field but Classes", got, want)
	}
}

// BenchmarkGearPlan reads the gear goal of the market bot with a full shop
// pool after another player's event, with the plan kept and with none.
func BenchmarkGearPlan(bm *testing.B) {
	for _, bc := range []struct {
		name   string
		forget bool
	}{{"kept", false}, {"fresh", true}} {
		bm.Run(bc.name, func(bm *testing.B) {
			b := marketPlanBrain(bm)
			bm.ReportAllocs()
			for bm.Loop() {
				b.world.Apply(Die{ObjectID: 999}, t0)
				if bc.forget {
					b.gear.plan = [2]planCache{}
				}
				b.gearGoal()
			}
		})
	}
}
