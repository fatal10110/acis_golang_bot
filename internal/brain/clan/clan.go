package clan

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

type (
	// Item, Row, Status and Hold are botclient's, named here for the signatures.
	Item    = botclient.Item
	Row     = botclient.WarehouseRow
	Status  = botclient.WarehouseStatus
	Request = botclient.WarehouseRequest
	Hold    = botclient.Hold
)

const (
	// warehouseFee is the fee of a deposit, per requested row, and warehouseMaxRows the most
	// rows a request holds (network/warehouse.go depositFeePerItem, MaxItemInPacket): second
	// copies of the warehouse package's and botclient's.
	warehouseFee     = 30
	warehouseMaxRows = 80
	// maxInt32 bounds a row's count.
	maxInt32 = 1<<31 - 1
)

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the craft board, the travel map and the markers.
	Cfg *botclient.BrainConfig
	// Running reports whether the warehouse errand runs a request and Clan is the clan
	// warehouse as that errand last knew it (the warehouse's Running and Clan). nil: the
	// errand is off, which runs nothing and knows nothing.
	Running func() bool
	Clan    func() Status
	// Keeps reports whether the bot keeps template id for its own use (shop's Keeps). nil: it
	// keeps nothing.
	Keeps func(id int32) bool
	// Wears reports whether carried item it is gear the bot would wear, or keep to wear or
	// for a set: gear's Upgrade, FallsBack and KeepsForSet over the worn set. nil: never.
	Wears func(it Item) bool
	// Table is the shot templates (shots' Table). nil: none.
	Table func() map[int32]botclient.ShotItem
	// Supplies are the trip targets in priority order (usemeter's Supplies). nil: none.
	Supplies func() []usemeter.Supply
	// Now is the brain's clock. nil: the zero time.
	Now func() time.Time
}

// Hooks are what the member reads from features above it (docs/new-brain.md section 5), each
// set by the feature that owns it, in its own wire, and read when it is called. A nil one is
// that feature off, and its comment gives the answer then.
type Hooks struct {
	// Valuable reports whether carried item it is a valuable the bot never sells and so the
	// member never keeps (valuables' valuable, D31), and ValuableUnworn the same but for the
	// gear part of the test (valuableUnworn): false.
	Valuable, ValuableUnworn func(it Item) bool
	// ProjectRows are the rows the visit deposits for the open recipe project
	// (project's projectClanRows), ProjectOpen the project's recipe, whose M9 order is
	// posted once the deposit is in, and ProjectTo the project's note of what the deposit
	// moved (projectToClan): none, 0, nothing.
	ProjectRows func() []Row
	ProjectOpen func() int32
	ProjectTo   func(moved map[int32]int64)
}

// state is the clan member option's state (docs/crafting.md section 7, Persona.ClanMember).
// The brain's goroutine owns it: every hook Wire installs runs on it.
type state struct {
	// due is set by a supply trip's arrival in town until the warehouse visit it asks for is
	// handed to the errand.
	due bool
	// asked is set from the visit's request handed to the errand until it is settled (Rule);
	// askedAt is when. orders are the shot orders (template to count) whose ore the visit's
	// deposit carries, and lease is set when the visit took the board's warehouse lease to
	// withdraw.
	asked   bool
	askedAt time.Time
	orders  map[int32]int64
	lease   bool
	// project is the recipe project whose stock the visit's deposit carries to the clan
	// warehouse, 0 for none: its M9 order is posted once the deposit is in.
	project int32
	// skipWithdraw leaves the withdrawal out of the next visit after one the server left
	// unanswered (no warehouse privilege): a silent refusal fails the whole request, and the
	// deposit must not wait on a withdrawal that never comes.
	skipWithdraw bool
	// fees are the deposit fees the shop visit leaves (MemberFees): the planned visit's on the
	// trip's arrival in town, the asked visit's exact ones once handed to the errand, zero once
	// it is settled. They are fixed at those two points because reserve runs on every tick.
	fees int64
	// scrolls maps each recipe scroll template of the travel map to the recipes it teaches,
	// built on first use.
	scrolls map[int32][]int32
	// inHold and inShots guard the hooks against their own re-entry: the keep hook asks the gear
	// errand whether it would wear an item, which asks the keep hook back; the shot orders are
	// sized by trip targets, which read the extra supply hook that asks for their ore.
	inHold, inShots bool
	// holds is the persona's own keep hook, which Wire wraps; wired is set once it did. The
	// valuable test asks only the own hook (OwnHold): the member's hold comes after valuable
	// (D31).
	holds func(w *botclient.World, it Item) Hold
	wired bool
}

// Clan is the clan member option of one bot, owned by the brain's goroutine.
type Clan struct {
	d     Deps
	hooks Hooks
	st    state
}

// New is the clan member of the bot d describes.
func New(d Deps) *Clan { return &Clan{d: d} }

// Hooks are the hooks of the value, which the features above set in their own wire calls; nil
// on a nil receiver, the feature off, where there is nothing to set.
func (c *Clan) Hooks() *Hooks {
	if c == nil {
		return nil
	}
	return &c.hooks
}

// on reports whether the value can run.
func (c *Clan) on() bool {
	return c != nil && c.d.World != nil && c.d.Persona != nil && c.d.Cfg != nil
}

func (c *Clan) running() bool { return c.d.Running != nil && c.d.Running() }

func (c *Clan) clan() Status {
	if c.d.Clan == nil {
		return Status{}
	}
	return c.d.Clan()
}

func (c *Clan) now() time.Time {
	if c.d.Now == nil {
		return time.Time{}
	}
	return c.d.Now()
}

func (c *Clan) table() map[int32]botclient.ShotItem {
	if c.d.Table == nil {
		return nil
	}
	return c.d.Table()
}

func (c *Clan) valuable(it Item) bool {
	return c.hooks.Valuable != nil && c.hooks.Valuable(it)
}

func (c *Clan) projectRows() []Row {
	if c.hooks.ProjectRows == nil {
		return nil
	}
	return c.hooks.ProjectRows()
}

// MemberActive reports whether the clan member option plays: the persona has the feature and
// sets it, the bot is in a clan with a crafter on the board, and the travel map has the recipes
// (trade's Hooks.MemberActive). Off: false.
func (c *Clan) MemberActive() bool {
	return c.on() && view.MemberActive(c.d.World, c.d.Persona, c.d.Cfg)
}

// hold is the member option's keep hook answer for carried item it: keep every recipe scroll
// and every material of a recipe in a clan crafter's book or whose scroll the clan warehouse
// holds (as the bot last saw it); keep, and never wear, graded gear (gear the server
// crystallizes) the bot would not wear, kept to deposit for crystallizing. Worn and augmented
// items are none of these.
func (c *Clan) hold(it Item) Hold {
	if c.st.inHold || it.Equipped || it.Augmentation != 0 || !c.MemberActive() {
		return Hold{}
	}
	return c.keep(it, c.memberMaterials())
}

// keep is hold for an item none of its guards excludes, with the materials the member keeps
// (memberMaterials) built by the caller. A valuable is kept for none (D31): the member's hold
// comes after it, so deposit, hand-off and the fees leave it out. The valuable test and the gear
// errand ask the keep hook back, so both run under inHold.
func (c *Clan) keep(it Item, materials map[int32]bool) Hold {
	c.st.inHold = true
	defer func() { c.st.inHold = false }()
	if c.valuable(it) {
		return Hold{}
	}
	if _, ok := c.RecipeScrolls()[it.TemplateID]; ok || materials[it.TemplateID] {
		return Hold{Keep: true}
	}
	if _, graded := c.d.Cfg.Travel.Crystals()[it.TemplateID]; !graded {
		return Hold{}
	}
	if c.d.Wears != nil && c.d.Wears(it) {
		return Hold{}
	}
	return Hold{Keep: true, NoWear: true}
}

// RecipeScrolls maps the travel map's recipe scroll templates to the recipes each teaches
// (trade's Hooks.RecipeScrolls). Off: none.
func (c *Clan) RecipeScrolls() map[int32][]int32 {
	if !c.on() || c.d.Cfg.Travel == nil {
		return nil
	}
	st := &c.st
	if st.scrolls == nil {
		recipes := c.d.Cfg.Travel.Recipes()
		st.scrolls = make(map[int32][]int32)
		for _, id := range slices.Sorted(maps.Keys(recipes)) {
			if s := recipes[id].ScrollID; s != 0 {
				st.scrolls[s] = append(st.scrolls[s], id)
			}
		}
	}
	return st.scrolls
}

// memberMaterials are the material templates the member keeps: those of the recipes in the books
// of its clan's crafters, and of the recipes whose scrolls the clan warehouse holds as the bot
// last saw it.
func (c *Clan) memberMaterials() map[int32]bool {
	recipes := c.d.Cfg.Travel.Recipes()
	out := make(map[int32]bool)
	add := func(id int32) {
		for _, g := range recipes[id].Materials {
			out[g.ItemID] = true
		}
	}
	for _, e := range c.d.Cfg.CraftBoard.Crafters(c.d.World.Clan.ID) {
		for _, id := range e.Recipes {
			add(id)
		}
	}
	if st := c.clan(); st.Known {
		scrolls := c.RecipeScrolls()
		for _, it := range st.Contents {
			for _, id := range scrolls[it.TemplateID] {
				add(id)
			}
		}
	}
	return out
}

// OwnHold is the persona's own keep hook's answer for carried item it, never the clan member's
// hold that Wire wraps around it (gear's Hooks.OwnHold; set with MemberInputs).
func (c *Clan) OwnHold(it Item) Hold {
	switch {
	case !c.on():
		return Hold{}
	case !c.st.wired:
		return view.Hold(c.d.World, c.d.Persona, it)
	case c.st.holds == nil:
		return Hold{}
	}
	return c.st.holds(c.d.World, it)
}

// MemberInputs are what the member's keep hook reads beside the gear plan's other inputs, so its
// answers need no asking while they and those hold: each answer weighs the item against the gear
// the bot would wear, which is the plan's work over again (#881). Active is false while the hook
// is being asked (gear's Hooks.MemberInputs). Off: the zero inputs.
func (c *Clan) MemberInputs() gear.MemberInputs {
	if c == nil || c.st.inHold || !c.MemberActive() {
		return gear.MemberInputs{}
	}
	in := gear.MemberInputs{Active: true, Materials: c.memberMaterials()}
	unworn := c.hooks.ValuableUnworn
	for _, it := range c.d.World.Inventory.Items {
		if _, graded := c.d.Cfg.Travel.Crystals()[it.TemplateID]; graded && unworn != nil && unworn(it) {
			if in.Valued == nil {
				in.Valued = make(map[int32]bool)
			}
			in.Valued[it.ObjectID] = true
		}
	}
	return in
}
