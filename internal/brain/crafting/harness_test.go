package crafting

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type (
	Item    = botclient.Item
	Point   = botclient.Point
	WhItem  = botclient.WarehouseItem
	WhRow   = botclient.WarehouseRow
	WhReply = botclient.WarehouseResult
	Event   = botclient.Event
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

// at is t0 plus d.
func at(d time.Duration) time.Time { return t0.Add(d) }

// The tests' players, and their clan.
const (
	selfID     = int32(0x10000001)
	leaderID   = int32(0x30000002)
	leaderName = "Lead"
	gmID       = int32(0x30000003)
	pcID       = int32(0x30000004)
	clanID     = int32(77)
)

// The crafter tests' recipes: two Iron Ore make one Steel (a test recipe over the
// datapack's item ids), 40 MP a craft; Mithril is a level 5 dwarven recipe the crafter's
// book does not hold. The scroll recipe is Soulshot (D-grade), recipes.xml recipe 20.
const (
	ironOre       int32 = 1869
	steel         int32 = 1880
	steelRecipe   int32 = 9001
	steelScroll   int32 = 9002
	steelMP       int32 = 40
	mithril       int32 = 1876
	mithrilRecipe int32 = 9003
	ssdRecipe     int32 = 20
	ssdScroll     int32 = 1804
)

var (
	whStoredOre = WhItem{ObjectID: 0x10000400, TemplateID: ironOre, Count: 10}
	carriedOre  = Item{ObjectID: 200, TemplateID: ironOre, Count: 10}
	ssdScrollIt = Item{ObjectID: 300, TemplateID: ssdScroll, Count: 1, Category: 5, SubCategory: 5}
)

// adena is a stack of n adena.
func adena(n int32) Item { return Item{ObjectID: 100, TemplateID: 57, Count: n} }

// rig is a crafter in clan 77 with Create Item 1 and the steel recipe in its book, carrying
// items, with a scripted warehouse errand: the tests tell it what the errand answered. The
// authority is a stand-in that takes the GM's order as the real one grants it.
type rig struct {
	t     testing.TB
	w     *botclient.World
	cfg   *botclient.BrainConfig
	c     *Crafting
	board *botclient.CraftBoard
	pace  botclient.Pacer

	// running and status are what the errand reports (Deps.Running, Deps.Clan).
	running bool
	status  Status
	// rests counts the rests the crafter keeps, reacts the wakes it asks for.
	rests, reacts int
	// jitter is the brain's draw between lo and hi: hi, so a gap is the longest it may be.
	jitter func(lo, hi time.Duration) time.Duration
	// sent are the frames that went out, in order.
	sent []Action
}

// rigOpts are the options of a rig.
type rigOpts struct {
	// shot makes Steel a shot, as Soulshot D is.
	shot bool
	// noBook leaves the book unknown.
	noBook bool
	// dp changes the datapack the travel map is built from.
	dp func(dp *datapack.Datapack)
}

// newRig is a crafter carrying items.
func newRig(t testing.TB, items ...Item) *rig { return newRigWith(t, rigOpts{}, items...) }

func newRigWith(t testing.TB, o rigOpts, items ...Item) *rig {
	t.Helper()
	p := botclient.CrafterPersona()
	p.IdleChance, p.AutoShots, p.Crafter.CheckJitter = 0, false, 0
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 30, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Clan.ID = clanID
	w.Recipes = botclient.RecipeBook{Dwarven: []int32{steelRecipe}, DwarvenKnown: true, CommonKnown: true, MaxMP: 100}
	if o.noBook {
		w.Recipes = botclient.RecipeBook{}
	}
	w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
	w.Apply(botclient.ItemList{Items: items}, t0)
	recipes := map[int32]datapack.Recipe{
		steelRecipe: {
			ID: steelRecipe, ScrollID: steelScroll, Level: 1, MPCost: steelMP, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: ironOre, Count: 2}}, Product: datapack.Ingredient{ItemID: steel, Count: 1},
		},
		mithrilRecipe: {
			ID: mithrilRecipe, Level: 5, MPCost: 10, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: ironOre, Count: 1}}, Product: datapack.Ingredient{ItemID: mithril, Count: 1},
		},
	}
	etc := map[int32]datapack.EtcItem{steel: {ID: steel, Name: "Steel"}, mithril: {ID: mithril, Name: "Mithril Ore"}}
	if o.shot {
		etc[steel] = datapack.EtcItem{ID: steel, Name: "Steel", Kind: datapack.EtcSoulshot, Sellable: true}
	}
	dp := &datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}, Recipes: recipes, EtcItems: etc,
		Prices: map[int32]int32{ironOre: 10, steel: 100},
	}
	if o.dp != nil {
		o.dp(dp)
	}
	travel := botclient.NewTravelMap(dp, botclient.SupplyConfig{})
	cfg := &botclient.BrainConfig{Persona: p, Travel: travel, CraftBoard: botclient.NewCraftBoard()}
	cfg.SetChat(botclient.NewChatLog())
	cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	cfg.AttachLink()
	r := &rig{t: t, w: w, cfg: cfg, board: cfg.CraftBoard, pace: botclient.NewPacer(t0)}
	r.jitter = func(_, hi time.Duration) time.Duration { return hi }
	r.c = New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg,
		Running: func() bool { return r.running },
		Clan:    func() Status { return r.status },
		Ask: func(t botclient.Tell, now time.Time) {
			if t.Sender() == gmID {
				r.c.CraftOrder(t, now)
			}
		},
		Allow:   func(a Action, now time.Time) bool { return r.pace.Allow(a.Gate(), now) },
		React:   func(time.Time) { r.reacts++ },
		Between: func(lo, hi time.Duration) time.Duration { return r.jitter(lo, hi) },
		Keep:    func() { r.rests++ },
	})
	return r
}

// decide is one decision at now: the rows of the kernel's table in their order (announce,
// recipe, craft); the first to match wins. A frame that matched is not sent.
func (r *rig) decide(now time.Time) (string, Action) {
	r.t.Helper()
	for _, row := range []struct {
		name string
		run  func(time.Time) (Action, bool)
	}{{"announce", r.c.Announce}, {"recipe", r.c.Recipe}, {"craft", r.c.Craft}} {
		// Rule "recipe" is a karma row: the kernel's karma filter skips it.
		if row.name == "recipe" && r.w.Self.Karma > 0 {
			continue
		}
		if a, ok := row.run(now); ok {
			return row.name, a
		}
	}
	return "", Action{}
}

// send is the kernel's send of a frame at now: the pacer's bucket and the three hooks.
func (r *rig) send(a Action, now time.Time) {
	r.t.Helper()
	if !r.pace.Allow(a.Gate(), now) {
		r.t.Fatalf("the pacer refuses the frame %d at %v", a.Kind(), now.Sub(t0))
	}
	r.pace.Sent(a.Gate(), now)
	r.sent = append(r.sent, a)
	r.c.AnnounceSent(a, now)
	r.c.LearnSent(a, now)
	r.c.CraftSent(a, now)
}

// run decides at now and sends the frame it wrote, if any: the rule and the action.
func (r *rig) run(now time.Time) (string, Action) {
	r.t.Helper()
	rule, a := r.decide(now)
	if a.Kind() != botclient.ActHold {
		r.send(a, now)
	}
	return rule, a
}

// feed hands events to the world and to the handlers of the entry, as the kernel does.
func (r *rig) feed(now time.Time, evs ...botclient.Event) {
	r.t.Helper()
	for _, ev := range evs {
		r.w.Apply(ev, now)
		switch e := ev.(type) {
		case botclient.SystemMessage:
			r.c.RecipeMessage(e, now)
			r.c.CraftMessage(e, now)
			r.c.CrystallizeMessage(e, now)
		case botclient.RecipeBookItemList:
			r.c.RecipePage(e, now)
		case botclient.RecipeItemMakeInfo:
			r.c.CraftMade(e, now)
		case botclient.CreatureSay:
			r.heard(e, now)
		}
	}
}

// heard is orders' Heard for the lines the crafting takes.
func (r *rig) heard(e botclient.CreatureSay, now time.Time) {
	if e.ObjectID == 0 || e.ObjectID == selfID {
		return
	}
	switch e.Type {
	case botclient.ChatClan:
		r.c.HeardClan(e, now)
	case botclient.ChatTell:
		if t, ok := botclient.ParseTell(e.ObjectID, e.Name, e.Text); ok && t.Cmd().Kind() == botclient.WhisperCraft {
			r.c.HeardCraft(t, now)
		}
	}
}

// known sets the last clan warehouse list to ore Iron Ore.
func (r *rig) known(ore int32) {
	r.status.Known, r.status.Contents = true, nil
	if ore > 0 {
		r.status.Contents = []WhItem{{ObjectID: 0x10000400, TemplateID: ironOre, Count: ore}}
	}
}

// making is the crafter carrying ten ore, crafting three steel, from t0.
func making(t testing.TB, items ...Item) *rig {
	t.Helper()
	r := newRig(t, append([]Item{adena(1000), carriedOre}, items...)...)
	r.c.c.plan = craftplan.Plan{Chains: []craftplan.Chain{{Product: steel, Count: 3, Order: -1, Steps: []craftplan.Step{{Recipe: steelRecipe, Times: 3}}}}}
	r.c.startMake(t0)
	return r
}

// madeInfo is the answer to a craft of the steel recipe.
func madeInfo(status int32) botclient.RecipeItemMakeInfo {
	return botclient.RecipeItemMakeInfo{RecipeID: steelRecipe, Dwarven: true, MP: 70, MaxMP: 100, Status: status}
}

// sendCraft decides and sends the next craft at now.
func (r *rig) sendCraft(now time.Time) {
	r.t.Helper()
	if rule, a := r.run(now); rule != "craft" || a.Kind() != botclient.ActCraft {
		r.t.Fatalf("decide at %v = %q %d, want a craft", now.Sub(t0), rule, a.Kind())
	}
}

// steelUpdate is the inventory change of a craft: the ore spent, steel gained.
func steelUpdate(n int32) botclient.InventoryUpdate {
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: Item{ObjectID: 200, TemplateID: ironOre}},
		{State: botclient.ItemAdded, Item: Item{ObjectID: 300, TemplateID: steel, Count: n}},
	}}
}
