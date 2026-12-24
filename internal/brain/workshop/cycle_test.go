package workshop

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// hunter is a rig with a spot registry (a bot out of every town hunts) and the town the rotation
// tests land in: its spells are hunt and town.
func hunter(t *testing.T, hunt, town time.Duration, items ...Item) *rig {
	t.Helper()
	return hunterWith(t, hunt, town, nil, items...)
}

// hunterWith is hunter over a datapack the edit changes.
func hunterWith(t *testing.T, hunt, town time.Duration, edit func(dp *datapack.Datapack), items ...Item) *rig {
	t.Helper()
	r := newRigWith(t, edit, items...)
	r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	r.cfg.Persona.Workshop = spells(hunt, town)
	r.ws.towns = []Point{{X: 4300}}
	return r
}

func (r *rig) land() {
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 4300}}, r.now)
}

// TestRotation walks a workshop through one rotation: the hunting spell at its spot is over after
// HuntMin (the supply trip's cause, HuntOver, and the party's call); landed in town, the town spell
// queues the look, then the stock request, which runs and ends; the spell over, the hunting spell
// starts.
func TestRotation(t *testing.T) {
	const hunt, town = 30 * time.Minute, 20 * time.Minute
	r := hunter(t, hunt, town)
	start := at(time.Second)
	if r.ws.Call(start) != true {
		t.Fatal("before its first decision the workshop does not call its bot to town")
	}
	if r.ws.Rotate(start) || r.ws.town || !r.ws.until.Equal(start.Add(hunt)) {
		t.Fatalf("first decision at the spot: town %v until %v, want the hunting spell until %v", r.ws.town, r.ws.until, start.Add(hunt))
	}
	if r.ws.Call(start) || r.ws.HuntOver(start.Add(hunt-time.Second)) {
		t.Fatal("a hunting spell under way calls its bot or is over")
	}
	over := start.Add(hunt)
	if !r.ws.HuntOver(over) || !r.ws.Call(over) {
		t.Fatal("the hunting spell's end is no supply trip's cause, nor a call")
	}
	// Out of town at the end: the town spell waits for the landing.
	if r.ws.Rotate(over) {
		t.Fatal("the town spell began away from town")
	}
	r.now = over
	r.land()
	if !r.ws.Rotate(r.now) || !r.ws.town || r.ws.step != stepLook || !r.ws.until.Equal(r.now.Add(town)) {
		t.Fatalf("landed in town: town %v step %d until %v, want the town spell's look until %v", r.ws.town, r.ws.step, r.ws.until, r.now.Add(town))
	}
	if !r.ws.Call(r.now) || r.ws.HuntOver(r.now) {
		t.Fatal("in the town spell the bot is called and the hunt is not over")
	}
	// The look is queued each tick until it ran.
	if _, ok := r.ws.Rule(r.now); ok {
		t.Fatal("the rule wrote an action, want the queue to run its request")
	}
	look := Request{Look: true, Anchor: Point{X: 4300}, Reach: 8000}
	if got := r.wh.queue[warehouse.SourceWorkshop]; !got.Look || got.Anchor != look.Anchor || got.Reach != look.Reach {
		t.Fatalf("queued %+v, want the look %+v", got, look)
	}
	// The look ran: the stock request follows, then it runs and ends.
	r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 5}}}
	delete(r.wh.queue, warehouse.SourceWorkshop)
	r.now = r.now.Add(time.Minute)
	r.ws.Rule(r.now)
	if got := r.wh.queue[warehouse.SourceWorkshop]; r.ws.step != stepStock || len(got.Withdraw) != 1 || got.Withdraw[0] != (Row{TemplateID: wsOre, Count: 2}) {
		t.Fatalf("looked: step %d queued %+v, want the stock request of two ore", r.ws.step, got)
	}
	r.wh.running, r.wh.from = true, warehouse.SourceWorkshop
	delete(r.wh.queue, warehouse.SourceWorkshop)
	r.ws.Rule(r.now.Add(time.Minute))
	if r.ws.step != stepStock {
		t.Fatalf("stock request running: step %d, want it awaited", r.ws.step)
	}
	r.wh.running = false
	r.ws.Rule(r.now.Add(2 * time.Minute))
	if r.ws.step != stepSessions {
		t.Fatalf("stock request ended: step %d, want the sessions step (the craft step has nothing carried to make)", r.ws.step)
	}
	end := r.now.Add(town)
	r.wh.Put(warehouse.SourceWorkshop, Request{Look: true})
	if r.ws.Rotate(end) || r.ws.town || !r.ws.until.Equal(end.Add(hunt)) || r.wh.Queued(warehouse.SourceWorkshop) {
		t.Fatalf("town spell over: town %v until %v, want the hunting spell until %v with no request queued", r.ws.town, r.ws.until, end.Add(hunt))
	}
}

// TestRotationNoSpots: with no spot registry a workshop stays in its town spells: the spell over
// starts the next town spell, and it is never called by a hunting spell's end.
func TestRotationNoSpots(t *testing.T) {
	r := newRig(t)
	if !r.ws.Rotate(t0) || !r.ws.town {
		t.Fatal("the first decision of a bot with no spots is no town spell")
	}
	end := t0.Add(time.Hour)
	r.ws.step = stepSessions
	if !r.ws.Rotate(end) || !r.ws.town || !r.ws.until.Equal(end.Add(time.Hour)) {
		t.Fatalf("town spell over: town %v until %v, want the next town spell", r.ws.town, r.ws.until)
	}
	if r.ws.HuntOver(end.Add(24 * time.Hour)) {
		t.Fatal("a workshop with no spots takes the supply trip")
	}
}

// TestRotationFirstInTown: the first decision in town starts the town spell, not a hunting one.
func TestRotationFirstInTown(t *testing.T) {
	r := hunter(t, time.Hour, time.Hour)
	r.land()
	if !r.ws.Rotate(t0) || !r.ws.town {
		t.Fatalf("the first decision in town: town %v, want the town spell", r.ws.town)
	}
}

// TestRotationEndsWithoutClaim: with no hand-over claim held the town spell ends at its end.
func TestRotationEndsWithoutClaim(t *testing.T) {
	r := hunter(t, time.Hour, time.Hour)
	r.land()
	r.ws.Rotate(t0)
	r.ws.step = stepSessions
	if r.ws.Rotate(t0.Add(time.Hour)) {
		t.Fatal("the town spell outlived its end with no claim")
	}
}

// TestFarms checks the farm path's predicate (#901): a workshop with no target's recipe in its book
// and no scroll it can register in reach farms; a learned target, or a learnable scroll carried or
// stored, keeps the rotation; a scroll above its craft level, or one refused, does not.
func TestFarms(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		want bool
	}{
		{name: "an empty book", want: true},
		{name: "a learned target", edit: func(r *rig) { r.w.Recipes.Dwarven = []int32{wsSwordRcp} }},
		{name: "a learnable scroll carried", edit: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{stack(0x2a01, wsHelmScroll, 1)}}, t0)
		}},
		{name: "a learnable scroll stored", edit: func(r *rig) {
			r.wh.private.Contents = []botclient.WarehouseItem{{TemplateID: wsSwordScroll, Count: 1}}
		}},
		{name: "a scroll above the craft level carried", edit: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{stack(0x2a01, wsShieldScroll, 1)}}, t0)
		}, want: true},
		{name: "a refused scroll carried", edit: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{stack(0x2a01, wsHelmScroll, 1)}}, t0)
			r.ws.refused = map[int32]bool{wsHelmScroll: true}
		}, want: true},
		{name: "no workshop", edit: func(r *rig) { r.cfg.Persona.Workshop = botclient.WorkshopPolicy{} }},
		{name: "no recipes", edit: func(r *rig) {
			r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}}, botclient.SupplyConfig{})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.w.Recipes.Dwarven = nil
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.ws.Farms(at(time.Second)); got != tt.want {
				t.Fatalf("Farms = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestFarmPath: an empty-book workshop in town with no store session to run ends its town spell at
// the sessions step at once, its hunting spell over takes no supply trip; a book with a target
// keeps the spell.
func TestFarmPath(t *testing.T) {
	for _, tt := range []struct {
		name string
		book []int32
		farm bool
	}{{"empty book", nil, true}, {"a target", []int32{wsSwordRcp}, false}} {
		t.Run(tt.name, func(t *testing.T) {
			r := hunter(t, time.Hour, time.Hour)
			r.land()
			r.w.Recipes.Dwarven = tt.book
			r.ws.Rotate(t0)
			r.ws.step = stepSessions
			now := t0.Add(time.Minute)
			if got := !r.ws.Rotate(now); got != tt.farm {
				t.Fatalf("town spell ended at the sessions step = %v, want %v", got, tt.farm)
			}
			if tt.farm && !r.ws.until.Equal(now.Add(time.Hour)) {
				t.Fatalf("hunting spell until %v, want %v", r.ws.until, now.Add(time.Hour))
			}
			if tt.farm && r.ws.HuntOver(now.Add(2*time.Hour)) {
				t.Fatal("a farming workshop's hunting spell over takes the supply trip")
			}
		})
	}
}

// TestSessionsStepIdle: the town spell's sessions are idle with nothing registered, with no store
// open or opening and the loot sell kind; a store active, a products store, another kind or a
// kind with work are not.
func TestSessionsStepIdle(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig, h *Hooks)
		want bool
	}{
		{name: "nothing", want: true},
		{name: "a store active", edit: func(_ *rig, h *Hooks) { h.Active = func() bool { return true } }},
		{name: "a products store", edit: func(_ *rig, h *Hooks) { h.Products = func() bool { return true } }},
		{name: "a buy store picked", edit: func(_ *rig, h *Hooks) { h.Kind = func() Kind { return Buy } }},
		{name: "a kind with work", edit: func(r *rig, _ *Hooks) { r.ws.Sessions().Register(Buy, func() bool { return true }) }},
		{name: "a store type shown", edit: func(r *rig, _ *Hooks) { r.w.Self.StoreType = 1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.edit != nil {
				tt.edit(r, r.ws.Hooks())
			}
			if got := r.ws.sessionsIdle(); got != tt.want {
				t.Fatalf("sessionsIdle = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPickSession: the sessions step picks the next kind when the store is ready and no claim holds
// the workshop, and tells the store; a store not ready, a store type shown, or no kind with work
// picks none.
func TestPickSession(t *testing.T) {
	tests := []struct {
		name  string
		ready bool
		typ   uint8
		work  bool
		want  bool
	}{
		{name: "ready with work", ready: true, work: true, want: true},
		{name: "not ready", work: true},
		{name: "a store shown", ready: true, typ: 1, work: true},
		{name: "no work", ready: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			var picked []Kind
			h := r.ws.Hooks()
			h.Ready = func(time.Time) bool { return tt.ready }
			h.Pick = func(k Kind, _ time.Time) { picked = append(picked, k) }
			r.ws.Sessions().Register(Buy, func() bool { return tt.work })
			r.w.Self.StoreType = tt.typ
			r.ws.pickSession(t0)
			if got := len(picked) == 1 && picked[0] == Buy; got != tt.want {
				t.Fatalf("picked %v, want a buy store: %v", picked, tt.want)
			}
		})
	}
}

// TestKeeper: the look needs a private keeper within Reach of the anchor, in sight or spawned,
// not one marked to keep no private warehouse nor shunned; without one the spell skips the look.
func TestKeeper(t *testing.T) {
	tests := []struct {
		name  string
		reach int32
		edit  func(r *rig)
		want  bool
	}{
		{name: "in reach", reach: 8000, want: true},
		{name: "beyond reach", reach: 4000},
		{name: "marked no private", reach: 8000, edit: func(r *rig) { r.wh.noPriv = map[int32]bool{keeperNPC: true} }},
		{name: "shunned", reach: 8000, edit: func(r *rig) { r.wh.shunt = map[int32]bool{keeperNPC: true} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.cfg.Persona.Workshop.Reach = tt.reach
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.ws.keeper(t0); got != tt.want {
				t.Fatalf("keeper = %v, want %v", got, tt.want)
			}
		})
	}
}

// ownCraft is a rig at the craft step carrying four ore: the sword is the craft.
func ownCraft(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, stack(200, wsOre, 4))
	r.ws.Rotate(t0)
	r.ws.step, r.ws.deadline = stepCraft, t0.Add(stepTimeout)
	return r
}

// TestCraftStep: the craft step opens the pages of the book it does not know, then crafts the
// sword of the carried ore: RequestRecipeItemMakeSelf, and holds the turn while the answer is
// awaited; with nothing left to make it ends on the sessions step.
func TestCraftStep(t *testing.T) {
	r := ownCraft(t)
	a, ok := r.ws.craftStep(at(time.Second))
	if !ok || a.Kind() != botclient.ActCraft || a.Item() != wsSwordRcp {
		t.Fatalf("craft step = %d %v item %d, want a craft of the sword", a.Kind(), ok, a.Item())
	}
	if !r.cr.Own() {
		t.Fatal("the make loop is not the workshop's own")
	}
	r.cr.CraftSent(a, at(time.Second))
	if _, ok := r.ws.craftStep(at(2 * time.Second)); !ok {
		t.Fatal("the craft step let the turn go while its answer is awaited")
	}
	made := botclient.RecipeItemMakeInfo{RecipeID: wsSwordRcp, Dwarven: true, MP: 60, MaxMP: 100, Status: botclient.RecipeMadeSuccess}
	r.cr.CraftMade(made, at(2*time.Second))
	// Four ore make two swords: the second craft goes out once the gate allows it.
	a, ok = r.ws.craftStep(at(time.Minute))
	if !ok || a.Kind() != botclient.ActCraft {
		t.Fatalf("second craft step = %d %v, want a craft of the second sword", a.Kind(), ok)
	}
	r.cr.CraftSent(a, at(time.Minute))
	r.cr.CraftMade(made, at(time.Minute+time.Second))
	// The step that ends gives the turn back (the decision goes on to the walk back and the
	// session pick): crafting answers (Action{}, true) once the plan is done, and the step reads
	// the end from Own, not from that answer.
	if _, held := r.ws.craftStep(at(2 * time.Minute)); held || r.ws.step != stepSessions || r.cr.Own() {
		t.Fatalf("ended craft step: held %v step %d own %v, want the turn given back on the sessions step", held, r.ws.step, r.cr.Own())
	}
}

// TestCraftStepNothing: no ore, nothing to make or crystallize: the step ends on the first try and
// the spell goes on to its sessions.
func TestCraftStepNothing(t *testing.T) {
	r := newRig(t)
	r.ws.Rotate(t0)
	r.ws.step, r.ws.deadline = stepCraft, t0.Add(stepTimeout)
	if _, ok := r.ws.craftStep(at(time.Second)); ok || r.ws.step != stepSessions || r.cr.Own() {
		t.Fatalf("empty craft step: held %v step %d own %v, want the sessions step and no own cycle", ok, r.ws.step, r.cr.Own())
	}
}

// TestCraftStepGates: the craft step is skipped for a breaker that would trip on the first answer,
// no recipes, or a hold the breaker set; a book not known yet opens its page and is given up past
// the step's deadline; a dead bot ends the step.
func TestCraftStepGates(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		now  time.Duration
		kind botclient.ActionKind
		step step
	}{
		{name: "no fail streak", edit: func(r *rig) { r.cfg.Persona.Crafter.FailStreak = 0 }, step: stepSessions},
		{name: "no timeout streak", edit: func(r *rig) { r.cfg.Persona.Crafter.TimeoutStreak = 0 }, step: stepSessions},
		{name: "a hold", edit: func(r *rig) { r.ws.craftHold = at(time.Hour) }, step: stepSessions},
		{name: "a hold over", edit: func(r *rig) { r.ws.craftHold = at(time.Second) }, kind: botclient.ActCraft, step: stepCraft},
		{name: "the book unknown", edit: func(r *rig) { r.w.Recipes.DwarvenKnown = false }, kind: botclient.ActRecipeBook, step: stepCraft},
		{name: "the book unknown past the deadline", edit: func(r *rig) { r.w.Recipes.DwarvenKnown = false }, now: stepTimeout, step: stepSessions},
		{name: "dead", edit: func(r *rig) { r.w.Self.Dead = true }, step: stepSessions},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := ownCraft(t)
			tt.edit(r)
			a, _ := r.ws.craftStep(at(time.Second + tt.now))
			if a.Kind() != tt.kind && !(tt.kind == 0 && a.Kind() == botclient.ActHold) || r.ws.step != tt.step {
				t.Fatalf("craft step = %d step %d, want %d step %d", a.Kind(), r.ws.step, tt.kind, tt.step)
			}
		})
	}
}

// TestTripAndStart: the breaker's trip ends the step, holds the next spells' crafting for
// BreakerHold and keeps the hold in the Bot's link, which a new session's workshop takes at its
// start (#233).
func TestTripAndStart(t *testing.T) {
	r := ownCraft(t)
	if _, ok := r.ws.craftStep(at(time.Second)); !ok {
		t.Fatal("no craft")
	}
	r.cfg.Persona.Crafter.BreakerHold = 10 * time.Minute
	now := at(2 * time.Second)
	r.ws.Trip(now)
	hold := now.Add(10 * time.Minute)
	if !r.ws.craftHold.Equal(hold) || !r.cfg.Link().WorkshopHold().Equal(hold) || r.cr.Own() || r.ws.step != stepSessions {
		t.Fatalf("after the trip: hold %v link %v own %v step %d, want the hold %v kept, the step ended", r.ws.craftHold, r.cfg.Link().WorkshopHold(), r.cr.Own(), r.ws.step, hold)
	}
	next := New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	next.Start(now)
	if !next.craftHold.Equal(hold) {
		t.Fatalf("a new session's hold %v, want %v", next.craftHold, hold)
	}
}

// TestReplan: the make loop's re-plan plans again from what the bot carries, and ends the step when
// nothing is left.
func TestReplan(t *testing.T) {
	r := ownCraft(t)
	if _, ok := r.ws.craftStep(at(time.Second)); !ok {
		t.Fatal("no craft")
	}
	r.ws.Replan(at(2 * time.Second))
	if !r.cr.Own() || r.ws.step != stepCraft {
		t.Fatalf("a re-plan with ore ended the step: own %v step %d", r.cr.Own(), r.ws.step)
	}
	r.w.Apply(botclient.ItemList{}, at(3*time.Second))
	r.ws.Replan(at(3 * time.Second))
	if r.cr.Own() || r.ws.step != stepSessions {
		t.Fatalf("a re-plan with nothing left: own %v step %d, want the step ended", r.cr.Own(), r.ws.step)
	}
}

// TestStepDeadlines: a look never answered is given up at the step's deadline and the spell goes on
// to the craft step; so is a stock request that waits its turn too long; and a town without a
// keeper in reach skips both.
func TestStepDeadlines(t *testing.T) {
	t.Run("the look is never answered", func(t *testing.T) {
		r := newRig(t)
		r.ws.Rule(t0)
		r.ws.Rule(t0.Add(stepTimeout - time.Second))
		if r.ws.step != stepLook {
			t.Fatalf("step %d before the deadline, want the look", r.ws.step)
		}
		r.ws.Rule(t0.Add(stepTimeout))
		if r.ws.step == stepLook || r.wh.Queued(warehouse.SourceWorkshop) {
			t.Fatalf("step %d queued %v at the deadline, want the look given up", r.ws.step, r.wh.Queued(warehouse.SourceWorkshop))
		}
	})
	t.Run("a stock request waits its turn", func(t *testing.T) {
		r := newRig(t)
		r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 5}}}
		r.ws.Rule(t0)
		r.ws.Rule(t0.Add(time.Second))
		if r.ws.step != stepStock || !r.wh.Queued(warehouse.SourceWorkshop) {
			t.Fatalf("step %d queued %v, want the stock request queued", r.ws.step, r.wh.Queued(warehouse.SourceWorkshop))
		}
		r.ws.Rule(t0.Add(2 * time.Second))
		if r.ws.step != stepStock {
			t.Fatalf("step %d while the request waits its turn", r.ws.step)
		}
		r.ws.Rule(t0.Add(time.Second + stepTimeout))
		if r.ws.step == stepStock || r.wh.Queued(warehouse.SourceWorkshop) {
			t.Fatalf("step %d queued %v after the deadline, want the request given up", r.ws.step, r.wh.Queued(warehouse.SourceWorkshop))
		}
	})
	t.Run("no keeper, no look", func(t *testing.T) {
		r := newRig(t)
		r.cfg.Persona.Workshop.Reach = 100
		r.ws.Rule(t0)
		if r.ws.step == stepLook || r.wh.Queued(warehouse.SourceWorkshop) {
			t.Fatalf("step %d queued %v, want no look with no keeper in reach", r.ws.step, r.wh.Queued(warehouse.SourceWorkshop))
		}
	})
	t.Run("an empty stock request skips the step", func(t *testing.T) {
		r := newRig(t)
		r.wh.private = botclient.WarehouseStatus{Known: true}
		r.ws.Rule(t0)
		r.ws.Rule(t0.Add(time.Second))
		if r.ws.step == stepStock || r.ws.queued {
			t.Fatalf("step %d queued %v, want nothing queued for an empty stock", r.ws.step, r.ws.queued)
		}
	})
	t.Run("in combat the rule stays out", func(t *testing.T) {
		r := newRig(t)
		r.w.Self.InCombat = true
		if _, ok := r.ws.Rule(t0); ok || r.ws.town {
			t.Fatal("the rule ran in combat")
		}
	})
}

// TestWorkshopSessions: the workshop's call reads the town spell and the sessions step.
func TestWorkshopSessions(t *testing.T) {
	r := newRig(t)
	r.ws.Rotate(t0)
	if r.ws.WorkshopSessions() {
		t.Fatal("the look is the sessions step")
	}
	r.ws.step = stepSessions
	if !r.ws.WorkshopSessions() {
		t.Fatal("the sessions step is not the sessions step")
	}
	r.ws.ForceWorkshop()
	r.ws.Sessions().Register(Manufacture, func() bool { return false })
	if k, ok := r.ws.Sessions().Next(); !ok || k != Manufacture {
		t.Fatalf("forced pick = %d %v, want the manufacture kind", k, ok)
	}
}

// TestSpell: a spell is a random length between its bounds, the shortest with no rng.
func TestSpell(t *testing.T) {
	r := newRig(t)
	lo, hi := 10*time.Minute, 30*time.Minute
	if got := r.ws.spell(lo, hi); got != lo {
		t.Fatalf("spell with no rng = %v, want %v", got, lo)
	}
	r.ws.d.Rand = rand.New(rand.NewPCG(1, 2))
	longer := false
	for range 50 {
		got := r.ws.spell(lo, hi)
		if got < lo || got > hi {
			t.Fatalf("spell %v outside %v..%v", got, lo, hi)
		}
		longer = longer || got > lo
	}
	if !longer {
		t.Fatalf("50 spells all %v, want the draw", lo)
	}
}

// TestKeep: the keep sets crafting's supply reads: the chains' materials, the learned targets'
// products.
func TestKeep(t *testing.T) {
	r := newRig(t)
	k := r.ws.Keep()
	if !k.Materials[wsOre] || !k.Products[wsSword] || k.Products[wsOre] || k.Materials[wsStone] {
		t.Fatalf("keep %+v, want the ore a material and the sword a product", k)
	}
}

// TestCraftStepCrystallizes: the craft step crystallizes the unwanted gear it carries, which the
// own cycle's start names from the workshop's keep hook, before it makes anything; gear a learned
// target's product is left to the sell store.
func TestCraftStepCrystallizes(t *testing.T) {
	r := newRigWith(t, dGear, stack(40, wsSword, 1))
	r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: 1}
	r.w.Recipes.Dwarven = []int32{wsHelmRcp}
	r.ws.Rotate(t0)
	r.ws.step, r.ws.deadline = stepCraft, t0.Add(stepTimeout)
	a, ok := r.ws.craftStep(at(time.Second))
	if !ok || a.Kind() != botclient.ActCrystallize || a.Object() != 40 {
		t.Fatalf("craft step = %d %v object %d, want the crystallizing of the sword", a.Kind(), ok, a.Object())
	}
	r = newRigWith(t, dGear, stack(40, wsSword, 1))
	r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: 1}
	r.ws.Rotate(t0)
	r.ws.step, r.ws.deadline = stepCraft, t0.Add(stepTimeout)
	if a, ok := r.ws.craftStep(at(time.Second)); ok || r.ws.step != stepSessions {
		t.Fatalf("craft step = %d %v step %d, want the product kept and the step ended", a.Kind(), ok, r.ws.step)
	}
}
