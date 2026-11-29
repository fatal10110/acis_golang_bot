package botclient

import (
	"bytes"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The craft step's two-step chain: two ore make an ingot, the ingot and a
// gem make a blade.
const (
	wcBlade, wcIngot       int32 = 9106, 9114
	wcIngotRcp, wcBladeRcp int32 = 9126, 9127
	wcIngotScr, wcBladeScr int32 = 9136, 9137
	wcCzRcp                int32 = 9128
)

// craftBrain is newWorkshopBrain with the workshop persona's breaker and
// planner values, the blade chain's recipes only in its book, in its town
// spell at now.
func craftBrain(t *testing.T, now time.Time, items ...Item) *Brain {
	t.Helper()
	b := newWorkshopBrain(t, time.Hour, time.Hour, items...)
	b.persona.Crafter = WorkshopPersona().Crafter
	recipes := maps.Clone(wsRecipes)
	recipes[wcIngotRcp] = datapack.Recipe{
		ID: wcIngotRcp, ScrollID: wcIngotScr, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: wcIngot, Count: 1},
	}
	recipes[wcBladeRcp] = datapack.Recipe{
		ID: wcBladeRcp, ScrollID: wcBladeScr, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wcIngot, Count: 1}, {ItemID: wsGem, Count: 1}},
		Product:   datapack.Ingredient{ItemID: wcBlade, Count: 1},
	}
	m := b.cfg.Travel
	m.recipes, m.craftItems = recipes, indexCraftItems(recipes)
	m.gear[wcBlade] = gearItem{}
	m.prices[wcBlade], m.prices[wcIngot] = 50000, 100
	m.weights[wcIngot], m.weights[wcBlade], m.weights[wsOre], m.weights[wsGem] = 10, 100, 5, 5
	b.world.Recipes.Dwarven = []int32{wcIngotRcp, wcBladeRcp}
	b.townSpell(now)
	return b
}

// craftStep runs ruleWorkshop at now and sends what it decided.
func craftStep(t *testing.T, b *Brain, now time.Time) (Action, bool) {
	t.Helper()
	a, held := b.ruleWorkshop(now)
	if a.kind != actHold {
		if ok, err := b.send(a, now); err != nil || !ok {
			t.Fatalf("send at %v = %v, %v", now.Sub(t0), ok, err)
		}
	}
	return a, held
}

// wantCraft fails unless a is the craft of recipe.
func wantCraft(t *testing.T, a Action, recipe int32, what string) {
	t.Helper()
	if a.kind != actCraft || !bytes.Equal(a.payload, craftAction(recipe).payload) {
		t.Fatalf("%s: action %d % x, want the craft of recipe %d", what, a.kind, a.payload, recipe)
	}
}

// craftAnswer hands b the craft answer of recipe at now, then the inventory
// changes.
func craftAnswer(t *testing.T, b *Brain, now time.Time, msg int32, recipe, status int32, changes ...ItemChange) {
	t.Helper()
	evs := []Event{}
	if msg != 0 {
		evs = append(evs, SystemMessage{ID: msg})
	}
	evs = append(evs, InventoryUpdate{Changes: changes}, RecipeItemMakeInfo{RecipeID: recipe, Dwarven: true, Status: status})
	if err := b.handle(evs, now); err != nil {
		t.Fatal(err)
	}
}

// TestWorkshopCraftChain: the town spell stocks the gem its chain lacks,
// then crafts the two-step chain from the carried ore and the withdrawn gem,
// one craft per answer, the next craftGap plus jitter after the last, and
// moves on to its sessions with the blade carried.
func TestWorkshopCraftChain(t *testing.T) {
	spell := at(time.Second)
	ore := Item{ObjectID: 200, TemplateID: wsOre, Count: 2}
	b := craftBrain(t, spell, ore)
	b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{{ObjectID: 700, TemplateID: wsGem, Count: 5}}}
	if _, held := b.ruleWorkshop(spell); held {
		t.Fatal("stock step held the turn")
	}
	if got := b.wh.queue[sourceWorkshop].Withdraw; b.ws.step != wsStock || !slices.Equal(got, []WarehouseRow{{TemplateID: wsGem, Count: 1}}) {
		t.Fatalf("step %d withdraw %v, want the stock request for one gem", b.ws.step, got)
	}
	req, src, _ := b.wh.queue.take()
	b.wh.req, b.wh.from, b.wh.running = req, src, true
	gem := Item{ObjectID: 300, TemplateID: wsGem, Count: 1}
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: gem}}}, spell.Add(time.Minute))
	b.wh.running = false

	t1 := spell.Add(2 * time.Minute)
	a, held := craftStep(t, b, t1)
	wantCraft(t, a, wcIngotRcp, "stock landed")
	if !held || b.ws.step != wsCraft {
		t.Fatalf("held %v step %d, want the craft step holding the turn", held, b.ws.step)
	}
	if a, held := b.ruleWorkshop(t1.Add(time.Second)); !held || a.kind != actHold {
		t.Fatalf("awaiting the answer: %d held %v, want a hold", a.kind, held)
	}
	ingot := Item{ObjectID: 400, TemplateID: wcIngot, Count: 1}
	craftAnswer(t, b, t1.Add(time.Second), 0, wcIngotRcp, RecipeMadeSuccess,
		ItemChange{State: ItemRemoved, Item: ore}, ItemChange{State: ItemAdded, Item: ingot})
	if a, held := b.ruleWorkshop(t1.Add(craftGap - time.Millisecond)); !held || a.kind != actHold {
		t.Fatalf("inside craftGap: %d held %v, want a hold", a.kind, held)
	}
	t2 := t1.Add(craftGap + craftJitter)
	a, _ = craftStep(t, b, t2)
	wantCraft(t, a, wcBladeRcp, "ingot made")
	craftAnswer(t, b, t2.Add(time.Second), 0, wcBladeRcp, RecipeMadeSuccess,
		ItemChange{State: ItemRemoved, Item: ingot}, ItemChange{State: ItemRemoved, Item: gem},
		ItemChange{State: ItemAdded, Item: Item{ObjectID: 500, TemplateID: wcBlade, Count: 1}})
	if a, held := b.ruleWorkshop(t2.Add(craftGap + craftJitter)); held || a.kind != actHold {
		t.Fatalf("chain made: %d held %v, want the turn given back", a.kind, held)
	}
	if b.ws.step != wsSessions || b.craft.own || b.craft.phase != craftIdle {
		t.Fatalf("chain made: step %d own %v phase %d, want the sessions step with the cycle idle", b.ws.step, b.craft.own, b.craft.phase)
	}
	if _, ok := b.world.Inventory.ByTemplate(wcBlade); !ok {
		t.Fatal("blade not carried")
	}
}

// TestWorkshopCraftReplan: a failed roll re-plans from what the bot
// carries (the ingot again, not the blade the roll left without its
// ingot); a MissingS2S1 re-plans too, and with nothing left to craft the
// step ends.
func TestWorkshopCraftReplan(t *testing.T) {
	for _, tt := range []struct {
		name   string
		msg    int32
		ore    int32 // ore left after the answer
		want   int32 // the next craft's recipe, 0 for the step's end
		fails  int
		status int32
	}{
		{"failed roll", msgItemMixingFailed, 2, wcIngotRcp, 0, RecipeMadeFailed},
		{"missing material", msgMissingS2S1ToCreate, 0, 0, 1, RecipeMadeFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			now := at(time.Second)
			ore := Item{ObjectID: 200, TemplateID: wsOre, Count: 4}
			b := craftBrain(t, now, ore, Item{ObjectID: 300, TemplateID: wsGem, Count: 1})
			b.ws.step, b.ws.deadline = wsCraft, now.Add(workshopStepTimeout)
			a, _ := craftStep(t, b, now)
			wantCraft(t, a, wcIngotRcp, "first craft")
			ore.Count = tt.ore
			change := ItemChange{State: ItemModified, Item: ore}
			if tt.ore == 0 {
				change.State = ItemRemoved
			}
			craftAnswer(t, b, now.Add(time.Second), tt.msg, wcIngotRcp, tt.status, change)
			if b.craft.fails != tt.fails || !b.craft.replan {
				t.Fatalf("fails %d replan %v, want %d and a re-plan", b.craft.fails, b.craft.replan, tt.fails)
			}
			a, held := craftStep(t, b, now.Add(craftGap+craftJitter))
			if tt.want != 0 {
				wantCraft(t, a, tt.want, "re-planned")
				return
			}
			if held || b.ws.step != wsSessions || b.craft.own {
				t.Fatalf("nothing left: held %v step %d own %v, want the step's end", held, b.ws.step, b.craft.own)
			}
		})
	}
}

// TestWorkshopCraftBreaker: TimeoutStreak unanswered crafts end the step
// and hold the craft step of the next spells for BreakerHold.
func TestWorkshopCraftBreaker(t *testing.T) {
	now := at(time.Second)
	b := craftBrain(t, now, Item{ObjectID: 200, TemplateID: wsOre, Count: 20}, Item{ObjectID: 300, TemplateID: wsGem, Count: 10})
	b.ws.step, b.ws.deadline = wsCraft, now.Add(workshopStepTimeout)
	p := b.persona.Crafter
	for i := range p.TimeoutStreak {
		a, _ := craftStep(t, b, now)
		wantCraft(t, a, wcIngotRcp, "unanswered craft")
		now = now.Add(craftReplyTimeout)
		if i < p.TimeoutStreak-1 && b.ws.step != wsCraft {
			t.Fatalf("timeout %d: step %d, want the craft step on", i+1, b.ws.step)
		}
	}
	if _, held := b.ruleWorkshop(now); held || b.ws.step != wsSessions || b.ws.craftHold != now.Add(p.BreakerHold) {
		t.Fatalf("tripped: held %v step %d hold %v, want the sessions step held until %v", held, b.ws.step, b.ws.craftHold, now.Add(p.BreakerHold))
	}
	b.townSpell(now.Add(time.Minute))
	b.ws.step, b.ws.deadline = wsCraft, now.Add(workshopStepTimeout)
	if a, held := b.ruleWorkshop(now.Add(time.Minute)); held || a.kind != actHold || b.ws.step != wsSessions {
		t.Fatalf("next spell inside the hold: %d held %v step %d, want no craft", a.kind, held, b.ws.step)
	}
}

// crystalBrain is craftBrain with the crystallize tests' gear and prices,
// Crystallize at level.
func crystalBrain(t *testing.T, level int32, items ...Item) *Brain {
	t.Helper()
	b := craftBrain(t, at(time.Second), items...)
	cz, m := czMap(), b.cfg.Travel
	m.crystals = cz.crystals
	maps.Copy(m.prices, cz.prices)
	maps.Copy(m.weights, cz.weights)
	b.world.Skills[skillCrystallize] = KnownSkill{ID: skillCrystallize, Level: level}
	return b
}

// TestWorkshopUnwantedGear: the workshop crystallizes only gear worth more
// as crystals, within its Crystallize grade, that no target, sale or
// equipped slot wants.
func TestWorkshopUnwantedGear(t *testing.T) {
	for _, tt := range []struct {
		name  string
		item  Item
		level int32
		setup func(b *Brain)
		want  bool
	}{
		{"unwanted D weapon at Artisan", Item{TemplateID: czWeapon}, 1, nil, true},
		{"worth less as crystals", Item{TemplateID: czBoots}, 1, nil, false},
		{"unpriced", Item{TemplateID: czUnpriced}, 1, nil, false},
		{"C weapon at Artisan", Item{TemplateID: czCWeapon}, 1, nil, false},
		{"C weapon at Warsmith", Item{TemplateID: czCWeapon}, 2, nil, true},
		{"no Crystallize", Item{TemplateID: czWeapon}, 0, nil, false},
		{"a learned target's product", Item{TemplateID: czWeapon}, 1, func(b *Brain) {
			m := b.cfg.Travel
			m.recipes[wcCzRcp] = datapack.Recipe{
				ID: wcCzRcp, Level: 1, SuccessRate: 100, Dwarven: true,
				Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: czWeapon, Count: 1},
			}
			m.gear[czWeapon] = gearItem{}
			b.world.Recipes.Dwarven = append(b.world.Recipes.Dwarven, wcCzRcp)
		}, false},
		{"the market board's demand", Item{TemplateID: czWeapon}, 1, func(b *Brain) {
			b.board.demand = []marketDemand{{demandPiece: demandPiece{item: czWeapon, most: 1}}}
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := crystalBrain(t, tt.level)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.unwantedGear(tt.item); got != tt.want {
				t.Fatalf("unwantedGear = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWorkshopCrystallize: the stock request withdraws the private
// warehouse's unwanted gear only; the craft step crystallizes the carried
// unwanted weapon, never the equipped one nor the boots worth less, one
// RequestCrystallizeItem per answer, then ends.
func TestWorkshopCrystallize(t *testing.T) {
	spare := Item{ObjectID: 301, TemplateID: czWeapon, Count: 1}
	worn := Item{ObjectID: 302, TemplateID: czCWeapon, Count: 1, Equipped: true}
	boots := Item{ObjectID: 303, TemplateID: czBoots, Count: 1}
	b := crystalBrain(t, 2, spare, worn, boots)
	b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{
		{ObjectID: 701, TemplateID: czWeapon, Count: 1}, {ObjectID: 702, TemplateID: czBoots, Count: 1}, {ObjectID: 703, TemplateID: czCWeapon, Count: 1},
	}}
	rows := b.workshopStock().Withdraw
	if want := []WarehouseRow{{TemplateID: czWeapon, Count: 1}, {TemplateID: czCWeapon, Count: 1}}; !slices.Equal(rows, want) {
		t.Fatalf("stock withdraw %v, want the unwanted gear %v", rows, want)
	}

	now := at(time.Minute)
	b.ws.step, b.ws.deadline = wsCraft, now.Add(workshopStepTimeout)
	a, held := craftStep(t, b, now)
	if !held || a.kind != actCrystallize || a.object != spare.ObjectID {
		t.Fatalf("craft step: %d object %d held %v, want the spare weapon crystallized", a.kind, a.object, held)
	}
	crystals := Item{ObjectID: 600, TemplateID: crystalD, Count: 1170}
	if err := b.handle([]Event{
		SystemMessage{ID: msgItemCrystallized},
		InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: spare}, {State: ItemAdded, Item: crystals}}},
	}, now.Add(100*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if a, held := b.ruleWorkshop(now.Add(craftGap + craftJitter)); held || a.kind != actHold || b.ws.step != wsSessions {
		t.Fatalf("crystallized: %d held %v step %d, want the step's end", a.kind, held, b.ws.step)
	}
}
