package crafting

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The crystallize tests' gear: a D weapon whose 1170 crystals (650 each) are worth more than its
// 644000 adena, D boots worth less as crystals, and a C weapon worth it at Crystallize 2.
const (
	czWeapon  int32 = 69
	czBoots   int32 = 40
	czCWeapon int32 = 71
)

// czData adds the crystallize test gear to the datapack the travel map is built from.
func czData(dp *datapack.Datapack) {
	dp.Items = map[int32]datapack.Item{
		czWeapon:  {ID: czWeapon, Type: "Weapon", Grade: 1, CrystalCount: 1170, Price: 644000, Weight: 1500},
		czBoots:   {ID: czBoots, Type: "Armor", Grade: 1, CrystalCount: 38, Price: 30000, Weight: 1000},
		czCWeapon: {ID: czCWeapon, Type: "Weapon", Grade: 2, CrystalCount: 300, Price: 500000, Weight: 1500},
	}
	// A recipe out of the crafter's book that takes Crystal D, which makes the crystals the crafting stock
	// (craft items): the deposit takes them.
	dp.Recipes[9010] = datapack.Recipe{
		ID: 9010, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: botclient.CrystalD, Count: 1}}, Product: datapack.Ingredient{ItemID: steel, Count: 1},
	}
	dp.Prices[czWeapon], dp.Prices[czBoots], dp.Prices[czCWeapon] = 644000, 30000, 500000
	dp.Prices[botclient.CrystalD], dp.Prices[botclient.CrystalC] = 650, 3000
}

var (
	ownWeapon = Item{ObjectID: 400, TemplateID: czWeapon, Count: 1}
	gotWeapon = Item{ObjectID: 500, TemplateID: czWeapon, Count: 1}
	gotOther  = Item{ObjectID: 501, TemplateID: czWeapon, Count: 1}
	bothWhole = []Row{{TemplateID: czWeapon, Count: 1, Object: gotWeapon.ObjectID}, {TemplateID: czWeapon, Count: 1, Object: gotOther.ObjectID}}
)

// czRig is a crafter with Crystallize at level, carrying items, over the crystallize gear.
func czRig(t testing.TB, level int32, items ...Item) *rig {
	t.Helper()
	r := newRigWith(t, rigOpts{dp: czData}, items...)
	r.w.Skills[skillCrystallize] = botclient.KnownSkill{ID: skillCrystallize, Level: level}
	return r
}

// crystallizing is a crafter that planned from a warehouse holding two D weapons and withdrew
// them; it carries a spare of its own.
func crystallizing(t testing.TB) *rig {
	t.Helper()
	r := czRig(t, 1, adena(1000), ownWeapon)
	r.status.Known = true
	r.status.Contents = []WhItem{
		{ObjectID: 0x10000500, TemplateID: czWeapon, Count: 1}, {ObjectID: 0x10000501, TemplateID: czWeapon, Count: 1},
	}
	r.c.c.begin(craftLook, Request{Look: true}, t0)
	r.c.plan(t0, true)
	r.feed(t0, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemAdded, Item: gotWeapon}, {State: botclient.ItemAdded, Item: gotOther},
	}})
	r.c.startMake(t0)
	return r
}

// sendCz decides and sends the crystallizing of object at now.
func sendCz(t testing.TB, r *rig, now time.Time, object int32) {
	t.Helper()
	rule, a := r.run(now)
	if rule != "craft" || a.Kind() != botclient.ActCrystallize || a.Object() != object {
		t.Fatalf("decide at %v = %q %d %d, want a crystallize of %d", now.Sub(t0), rule, a.Kind(), a.Object(), object)
	}
}

// TestCrystallizeAction: the frame is one RequestCrystallizeItem for count 1 (the server drops a
// count of 0 in silence), through the craft gate the crafts share.
func TestCrystallizeAction(t *testing.T) {
	a := crystallizeAction(500)
	if a.Kind() != botclient.ActCrystallize || a.Object() != 500 || !bytes.Equal(a.Payload(), botwire.EncodeRequestCrystallizeItem(500, 1)) {
		t.Fatalf("crystallizeAction = %+v, want a crystallize of 500", a)
	}
	// The craft gate: a crystallize waits CraftGap after a craft, as a craft after a crystallize.
	pace := botclient.NewPacer(t0)
	pace.Sent(craftAction(steelRecipe).Gate(), t0)
	if pace.Allow(a.Gate(), t0.Add(botclient.CraftGap-time.Millisecond)) || !pace.Allow(a.Gate(), t0.Add(botclient.CraftGap)) {
		t.Fatal("a crystallize is not held to the craft gate")
	}
}

// TestCrystallizePlan checks the look's plan: the weapons withdrawn with the plan, their crystals
// planned with as carried and gone from the warehouse the planner reads.
func TestCrystallizePlan(t *testing.T) {
	r := czRig(t, 1, adena(1000), ownWeapon)
	r.status.Known = true
	r.status.Contents = []WhItem{{ObjectID: 0x10000500, TemplateID: czWeapon, Count: 2}}
	r.c.c.begin(craftLook, Request{Look: true}, t0)
	r.c.plan(t0, true)
	y := &r.c.c
	if y.phase != craftWithdraw || !reflect.DeepEqual(y.req.Withdraw, []Row{{TemplateID: czWeapon, Count: 2}}) {
		t.Fatalf("phase %v withdraw %+v, want the two weapons", y.phase, y.req.Withdraw)
	}
	y.phase = craftLook
	in := r.c.input(nil, true, t0)
	if in.Inventory[botclient.CrystalD] != 2*1170 || in.Warehouse[czWeapon] != 0 {
		t.Fatalf("planner inventory %v warehouse %v, want 2340 crystals carried and no weapon", in.Inventory, in.Warehouse)
	}
}

// TestCrystallize crystallizes the withdrawn weapons one per answer, CraftGap apart, never the
// bot's own spare, then deposits the crystals.
func TestCrystallize(t *testing.T) {
	r := crystallizing(t)
	sendCz(t, r, t0, gotWeapon.ObjectID)
	if rule, a := r.decide(t0.Add(time.Second)); rule != "craft" || a.Kind() != botclient.ActHold {
		t.Fatalf("waiting for the answer: %q %d, want a hold", rule, a.Kind())
	}
	crystals := Item{ObjectID: 600, TemplateID: botclient.CrystalD, Count: 1170}
	r.feed(t0.Add(100*time.Millisecond), botclient.SystemMessage{ID: msgItemCrystallized},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemRemoved, Item: gotWeapon}, {State: botclient.ItemAdded, Item: crystals},
		}})
	if rule, a := r.decide(t0.Add(botclient.CraftGap - time.Millisecond)); rule != "craft" || a.Kind() != botclient.ActHold {
		t.Fatalf("inside CraftGap: %q %d, want a hold", rule, a.Kind())
	}
	next := t0.Add(botclient.CraftGap + craftJitter)
	sendCz(t, r, next, gotOther.ObjectID)
	crystals.Count = 2340
	r.feed(next.Add(100*time.Millisecond), botclient.SystemMessage{ID: msgItemCrystallized},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemRemoved, Item: gotOther}, {State: botclient.ItemModified, Item: crystals},
		}})
	r.decide(next.Add(botclient.CraftGap + craftJitter))
	y := &r.c.c
	if y.phase != craftDeposit || !reflect.DeepEqual(y.req.Deposit, []Row{{TemplateID: botclient.CrystalD, Count: 2340}}) {
		t.Fatalf("phase %v deposit %+v, want the crystals deposited, the spare kept", y.phase, y.req.Deposit)
	}
}

// TestCrystallizeAnswers takes the other answers: the skill too low stops the crystallizing and
// deposits the weapons whole; an unanswered request moves on to the next weapon and never asks
// again; TimeoutStreak of them trip the breaker.
func TestCrystallizeAnswers(t *testing.T) {
	t.Run("level too low", func(t *testing.T) {
		r := crystallizing(t)
		sendCz(t, r, t0, gotWeapon.ObjectID)
		r.feed(t0.Add(100*time.Millisecond), botclient.SystemMessage{ID: msgCrystallizeLevelTooLow})
		r.decide(t0.Add(time.Second))
		y := &r.c.c
		if y.fails != 1 || y.phase != craftDeposit || !reflect.DeepEqual(y.req.Deposit, bothWhole) {
			t.Fatalf("fails %d phase %v deposit %+v, want both weapons deposited whole", y.fails, y.phase, y.req.Deposit)
		}
	})
	t.Run("timeouts", func(t *testing.T) {
		r := crystallizing(t)
		r.cfg.Persona.Crafter.TimeoutStreak = 2
		sendCz(t, r, t0, gotWeapon.ObjectID)
		if rule, a := r.decide(t0.Add(crystallizeTimeout - time.Millisecond)); rule != "craft" || a.Kind() != botclient.ActHold {
			t.Fatalf("before the timeout: %q %d, want a hold", rule, a.Kind())
		}
		later := t0.Add(crystallizeTimeout)
		sendCz(t, r, later, gotOther.ObjectID)
		r.decide(later.Add(crystallizeTimeout))
		y := &r.c.c
		if !y.tripped || y.phase != craftDeposit || !reflect.DeepEqual(y.req.Deposit, bothWhole) {
			t.Fatalf("tripped %v phase %v deposit %+v, want the breaker and both weapons deposited", y.tripped, y.phase, y.req.Deposit)
		}
	})
	t.Run("an answer with nothing asked", func(t *testing.T) {
		r := crystallizing(t)
		r.feed(t0, botclient.SystemMessage{ID: msgCrystallizeLevelTooLow})
		if y := &r.c.c; y.crystal.stopped || y.fails != 0 {
			t.Fatalf("stopped %v fails %d after an answer to no request, want none", y.crystal.stopped, y.fails)
		}
	})
}

// TestCrystallizePoolGear checks the clan's gear a cycle withdrew and ended without depositing
// (a deadline, then a reconnect): the board keeps it, and the next session's cycle crystallizes
// it, or deposits it whole when it cannot, never keeping it as the bot's own.
func TestCrystallizePoolGear(t *testing.T) {
	first := crystallizing(t)
	first.c.endCycle(t0, false)
	board := first.board
	if got, want := board.PoolGear(clanID, selfID), map[int32]bool{gotWeapon.ObjectID: true, gotOther.ObjectID: true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("pool gear %v, want %v", got, want)
	}
	next := t0.Add(time.Hour)
	reconnect := func(t *testing.T, level int32) *rig {
		t.Helper()
		r := czRig(t, level, adena(1000), ownWeapon, gotWeapon, gotOther)
		r.cfg.CraftBoard, r.c.d.Cfg = board, r.cfg
		r.board = board
		r.status.Known = true
		r.c.c.begin(craftLook, Request{Look: true}, next)
		r.c.plan(next, true)
		return r
	}
	t.Run("crystallized", func(t *testing.T) {
		r := reconnect(t, 1)
		sendCz(t, r, next, gotWeapon.ObjectID)
	})
	t.Run("deposited whole", func(t *testing.T) {
		r := reconnect(t, 0)
		y := &r.c.c
		if y.phase != craftDeposit || !reflect.DeepEqual(y.req.Deposit, bothWhole) {
			t.Fatalf("phase %v deposit %+v, want both pool weapons deposited, the spare kept", y.phase, y.req.Deposit)
		}
		r.feed(next, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemRemoved, Item: gotWeapon}, {State: botclient.ItemRemoved, Item: gotOther},
		}})
		r.c.endCycle(next, true)
		if got := board.PoolGear(clanID, selfID); got != nil {
			t.Fatalf("pool gear %v after the deposit, want none", got)
		}
	})
}
