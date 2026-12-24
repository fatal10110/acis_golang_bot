package crafting

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// steelInput is the planner's input of the steel recipe over what the workshop carries.
func (r *rig) steelInput(inv map[int32]int64) craftplan.Input {
	return view.WorkshopInput(r.w, &r.cfg.Persona, r.cfg.Travel, inv, nil)
}

// TestOwnStart: the workshop's starter sets the own cycle in its make phase and plans the make
// from the carried stock (two ore make a steel: ten ore, five crafts at most); it reports
// whether anything is left to make, and a plan with nothing leaves the cycle started for the
// workshop to end. Its next decision is the craft; OwnReset ends the cycle with the last book
// open kept.
func TestOwnStart(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		want  bool
	}{
		{name: "ore to make from", items: []botclient.Item{adena(1000), carriedOre}, want: true},
		{name: "nothing to make", items: []botclient.Item{adena(1000)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.items...)
			r.c.c.bookAt = at(time.Minute)
			if got := r.c.OwnStart(t0, r.steelInput); got != tt.want {
				t.Fatalf("OwnStart = %v, want %v", got, tt.want)
			}
			if !r.c.Own() || r.c.c.phase != craftMake || !r.c.c.bookAt.Equal(at(time.Minute)) {
				t.Fatalf("cycle own %v phase %v book %v, want the own make phase with the book open kept", r.c.Own(), r.c.c.phase, r.c.c.bookAt)
			}
			a, ok := r.c.OwnNext(at(time.Second))
			if crafted := ok && a.Kind() == botclient.ActCraft; crafted != tt.want || crafted && a.Item() != steelRecipe {
				t.Fatalf("OwnNext = %d %v, want a craft of the steel recipe: %v", a.Kind(), ok, tt.want)
			}
			r.c.OwnReset()
			if r.c.Own() || !r.c.c.bookAt.Equal(at(time.Minute)) {
				t.Fatalf("after the reset own %v book %v, want idle with the book open kept", r.c.Own(), r.c.c.bookAt)
			}
			if _, ok := r.c.OwnNext(at(2 * time.Second)); ok {
				t.Fatal("an idle cycle decided")
			}
		})
	}
}

// TestOwnStartNoInput: no input builder starts nothing, and a cycle that is not the workshop's
// own is neither stepped nor reset by the own entries.
func TestOwnStartNoInput(t *testing.T) {
	r := newRig(t, adena(1000), carriedOre)
	if r.c.OwnStart(t0, nil) || r.c.OwnPlan(t0, nil) || r.c.Own() {
		t.Fatal("a nil input started the own cycle")
	}
	r.c.c.phase = craftMake
	if _, ok := r.c.OwnNext(t0); ok {
		t.Fatal("OwnNext stepped a clan cycle")
	}
	r.c.OwnReset()
	if r.c.c.phase != craftMake {
		t.Fatal("OwnReset ended a clan cycle")
	}
}

// TestOwnCrystal: the craft step crystallizes what the workshop's Unwanted hook names among the
// unequipped items the bot carries, and every other item it carries is its own and stays.
func TestOwnCrystal(t *testing.T) {
	r := newRig(t, adena(1000),
		botclient.Item{ObjectID: 210, TemplateID: 7001, Count: 3},
		botclient.Item{ObjectID: 211, TemplateID: 7002, Count: 1, Equipped: true},
		botclient.Item{ObjectID: 212, TemplateID: 7003, Count: 1})
	r.c.Hooks().Workshop.Unwanted = func(it botclient.Item) bool { return it.TemplateID == 7001 || it.TemplateID == 7002 }
	cz := r.c.ownCrystal()
	if cz.want[7001] != 3 || len(cz.want) != 1 || cz.own[210] || !cz.own[211] || !cz.own[212] || !cz.own[100] {
		t.Fatalf("crystallizing %+v, want 7001 only; the equipped, the wanted and adena stay its own", cz)
	}
	r.c.Hooks().Workshop.Unwanted = nil
	if cz := r.c.ownCrystal(); len(cz.want) != 0 || len(cz.own) != 4 {
		t.Fatalf("with no Unwanted hook crystallizing %+v, want nothing", cz)
	}
}

// TestOwnBook: a page of the book is opened when the cycle needs it, once per reply timeout, and
// none while a recipe attempt's own open waits for its page.
func TestOwnBook(t *testing.T) {
	tests := []struct {
		name    string
		scroll  int32
		opening bool
		want    bool
	}{
		{name: "no recipe attempt", want: true},
		{name: "an attempt that opened the page", scroll: steelScroll, opening: true},
		{name: "an attempt that did not", scroll: steelScroll, want: true},
		{name: "an opening with no attempt", opening: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, rigOpts{noBook: true}, adena(1000))
			r.c.learn.scroll, r.c.learn.opening, r.c.learn.waitUntil = tt.scroll, tt.opening, at(time.Minute)
			a, ok := r.c.OwnBook(at(time.Second))
			if ok != tt.want || ok && a.Kind() != botclient.ActRecipeBook {
				t.Fatalf("OwnBook = %d %v, want the open of the book: %v", a.Kind(), ok, tt.want)
			}
		})
	}
	r := newRigWith(t, rigOpts{noBook: true}, adena(1000))
	if _, ok := r.c.OwnBook(t0); !ok {
		t.Fatal("no open")
	}
	if _, ok := r.c.OwnBook(at(time.Second)); ok {
		t.Fatal("a second open within the reply timeout")
	}
	if _, ok := r.c.OwnBook(t0.Add(recipeReplyTimeout)); !ok {
		t.Fatal("no open past the reply timeout")
	}
}

// TestOwnStartKeeps: the cycle's reset keeps the last end of the cycle, as it keeps the last book
// open.
func TestOwnStartKeeps(t *testing.T) {
	r := newRig(t, adena(1000), carriedOre)
	r.c.c.ended = botclient.NewCraftEnded(botclient.CraftCycleEnd{At: t0, Outcome: botclient.CraftCycleCrafted}, at(time.Hour))
	r.c.OwnStart(t0, r.steelInput)
	if got := r.c.c.ended; got.Last().Outcome != botclient.CraftCycleCrafted || !got.HoldUntil().Equal(at(time.Hour)) {
		t.Fatalf("the last end %+v after the start, want it kept", got)
	}
	r.c.OwnReset()
	if got := r.c.c.ended; got.Last().Outcome != botclient.CraftCycleCrafted {
		t.Fatalf("the last end %+v after the reset, want it kept", got)
	}
}

// TestClearShopGear: the note of the shop errand's purchase ends.
func TestClearShopGear(t *testing.T) {
	r := newRig(t, adena(1000))
	r.c.shopGear = shopGearBuy{items: []int32{7001}, held: map[int32]bool{210: true}}
	r.c.ClearShopGear()
	if len(r.c.shopGear.items) != 0 || len(r.c.shopGear.held) != 0 {
		t.Fatalf("the note %+v, want it cleared", r.c.shopGear)
	}
}

// TestOwnPlanResets: a plan again starts the walk of its chains over: the pending craft and the
// re-plan flag are cleared.
func TestOwnPlanResets(t *testing.T) {
	r := newRig(t, adena(1000), carriedOre)
	r.c.OwnStart(t0, r.steelInput)
	r.c.c.pending, r.c.c.replan, r.c.c.done = true, true, 4
	if !r.c.OwnPlan(at(time.Second), r.steelInput) {
		t.Fatal("nothing to make")
	}
	if y := &r.c.c; y.pending || y.replan || y.done != 0 || y.chain != 0 {
		t.Fatalf("cycle after the plan: pending %v replan %v done %d chain %d, want them cleared", y.pending, y.replan, y.done, y.chain)
	}
}

// TestOwnPlanCrystalsDue: the plan counts the crystals the crafts' own crystallizing will give:
// a chain that takes a Crystal D is planned from the unwanted D-grade weapon carried, with no
// Crystal D in the bag, and not without the weapon.
func TestOwnPlanCrystalsDue(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		want  bool
	}{
		{name: "a weapon to crystallize", items: []botclient.Item{adena(1000), ownWeapon}, want: true},
		{name: "no weapon", items: []botclient.Item{adena(1000)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, rigOpts{dp: func(dp *datapack.Datapack) {
				czData(dp)
				dp.Prices[steel] = 100000
			}}, tt.items...)
			r.w.Skills[skillCrystallize] = botclient.KnownSkill{ID: skillCrystallize, Level: 1}
			r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, 9010)
			r.c.Hooks().Workshop.Unwanted = func(it botclient.Item) bool { return it.TemplateID == czWeapon }
			r.c.OwnStart(t0, r.steelInput)
			if _, made := r.c.c.current(); made != tt.want {
				t.Fatalf("the plan holds a craft: %v, want %v", made, tt.want)
			}
		})
	}
}
