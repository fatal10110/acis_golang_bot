package crafting

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

type (
	// Action is botclient's, named here for the signatures.
	Action = botclient.Action
	// Request, Row and Status are the warehouse errand's: what the cycle asks of it and
	// what it knows of the clan warehouse.
	Request = botclient.WarehouseRequest
	Row     = botclient.WarehouseRow
	Status  = botclient.WarehouseStatus
)

// Skill ids of the crafts (data/xml/classes/dwarfFighter.xml): Create Item, the dwarven
// craft a Dwarven Fighter learns at its trainer from level 5, and Create Common Item,
// granted with the levels. Second copies of botclient's, the ones the present brain keeps.
const (
	skillCreateItem  int32 = 172
	skillCommonCraft int32 = 1320
)

// Items the cycle leaves out of the crafting stock as the bot's own supplies: adena and
// the Scroll of Escape (view.CraftStock's, which keeps its own copy of the rule).
const (
	adenaID        int32 = 57
	scrollOfEscape int32 = 736
)

// Crafter cycle limits.
const (
	// recipeBookRoom is the room of each recipe book page before stat bonuses
	// (craft/craft.go: 50 dwarven, 50 common): the planner's lower bound.
	recipeBookRoom = 50
	// craftReplyTimeout is how long a craft waits for its RecipeItemMakeInfo or its
	// combat refusal. The server drops a craft inside ManufactureDelay in silence
	// (client_ingame.go handleRequestRecipeItemMakeSelf); botclient.CraftGap keeps clear
	// of it, so an unanswered craft is a timeout of the breaker's.
	craftReplyTimeout = 5 * time.Second
	// craftJitter is the most added to botclient.CraftGap between two crafts
	// (docs/crafting.md, "Pacing": 500 ms plus jitter).
	craftJitter = 250 * time.Millisecond
	// crafterPhaseTimeout bounds a warehouse step of the cycle (the errand never
	// started: no keeper, no lease); past it the cycle ends.
	crafterPhaseTimeout = 10 * time.Minute
	// crafterWeightPercent is the weight percent at which the cycle deposits before
	// crafting on (docs/crafting.md section 5: before 50 %).
	crafterWeightPercent = 50
	// openGap is the warehouse errand's MinOpenGap, the least time between two clan
	// warehouse opens: a check is never due sooner than that after a cycle, and a
	// breaker's hold is never shorter. A second copy of the warehouse package's.
	openGap = 60 * time.Second
)

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the cycle's policy (Crafter), the recipe policy
	// (Recipes), the chat caps (Chat) and the shots and potions it keeps.
	Persona *botclient.Persona
	// Cfg holds the craft board, the travel map the planner reads, the chat log and
	// the markers of the bots' names, and the link that keeps the cycle's end across
	// sessions.
	Cfg *botclient.BrainConfig
	// Running reports whether the warehouse errand runs a request and Clan is the clan
	// warehouse as that errand last knew it (the warehouse package's Running and
	// Clan). nil: the errand is off, which runs nothing and knows nothing.
	Running func() bool
	Clan    func() Status
	// Private is the bot's own warehouse as the errand last knew it (the warehouse's
	// Private). nil: unknown and empty.
	Private func() Status
	// Planned is the exchange the bot plans now and Refused the exchange rows the server
	// refused (multisell's Planned and Refused): the Crystal D supply counts the planned
	// batch's crystals. nil: no exchange planned, no row refused.
	Planned func() (multisell.Offer, bool)
	Refused func() map[botclient.MultisellSource]bool
	// KeepsFallback reports whether carried item it is the one weapon the bot holds to fall
	// back to (multisell's KeepsFallback): the Crystal C batch and its stock floor leave it
	// out. nil: none held.
	KeepsFallback func(it botclient.Item) bool
	// Floor is the workshop tier's reserve floor (shop's Floor of the workshop tier): the
	// adena the workshop's purchases leave. nil: 0.
	Floor func() int64
	// Ask asks the authority about a whispered order of a player the bot has no word of
	// (orders' Ask). nil: no authority, so no order of a player is taken.
	Ask func(t botclient.Tell, now time.Time)
	// Allow reports whether the pacer lets a frame of the action's gate out at now (the
	// chat gate for the order lines). nil: never, so no line goes out.
	Allow func(a Action, now time.Time) bool
	// React brings the next decision forward by a reaction delay, the kernel's
	// wakeBy(now + reactDelay): it draws from the brain's rng once.
	React func(now time.Time)
	// Between is a uniform random duration in lo to hi, both ends included, drawn from
	// the brain's rng once whatever the bounds (the kernel's between). nil: lo.
	Between func(lo, hi time.Duration) time.Duration
	// Keep starts the rest the crafter keeps when its MP is short of a recipe's cost
	// (rest's Keep). nil: the rest is off, and nothing sits.
	Keep func()
	Log  *slog.Logger
}

// Hooks are what the cycle takes from features above it (docs/new-brain.md section 5):
// each is set by the feature that owns it, in its own wire, and read when it is called,
// not when crafting is wired. A nil one is that feature off, and its comment gives the
// answer then.
type Hooks struct {
	// WorkshopLearn is the workshop's recipe scroll for rule "recipe", asked after the
	// plan's own (workshop's workshopLearn): 0, none.
	WorkshopLearn func(last botclient.LearnResult) int32
	// WorkshopRoom is asked before the recipe errand's scroll is used, the book's pages known
	// (workshop's Room): the recipe to delete first, on the dwarven (else common) page, 0 for
	// none needed; ok false: no place and none to make, so the scroll is not used. WorkshopForgot
	// tells how that deletion went, gone once the server's page lacks the recipe (#1614). Nil:
	// none needed, nothing told.
	WorkshopRoom   func(scroll int32) (victim int32, dwarven, ok bool)
	WorkshopForgot func(victim, scroll int32, gone bool)
	// OwnReplan, OwnTrip and OwnEnd are the workshop's craft step's re-plan, breaker and
	// end, which the make loop calls while the cycle is the workshop's own (workshop's
	// workshopReplan, tripWorkshopCraft, endWorkshopCraft): nothing. The workshop starts the
	// own cycle (OwnStart); nothing else in this package does.
	OwnReplan func(now time.Time)
	OwnTrip   func(now time.Time)
	OwnEnd    func()
	// ShotGrades are the crystal grades of the shots the crafter can make from in, which
	// its board entry publishes (clan's shotGradesNow): none.
	ShotGrades func(in craftplan.Input) []int
	// Workshop is what the crystal supply (crystal_supply.go, crystal_c.go) reads of the
	// workshop and the store; every field is set by the workshop's port, and none is set
	// while it is off: the supply then answers as a bot with no workshop.
	Workshop WorkshopReads
}

// WorkshopKeep is the workshop's keep sets (workshopKeep): the materials of its learned
// targets' chains, their products, and the units of each sold crystal one craft of each chain
// takes.
type WorkshopKeep struct {
	Materials, Products map[int32]bool
	Crystals            map[int32]int64
}

// WorkshopReads are the workshop's and the store's facts the crystal supply reads, each with
// its off answer.
type WorkshopReads struct {
	// On reports whether the brain plays the workshop (workshops): false, and every answer
	// of the supply is the one of a bot with none.
	On func() bool
	// Keep is the workshop's keep sets (workshopKeep): none.
	Keep func() WorkshopKeep
	// Loot reports whether gear item it is kept to crystallize (crystalLoot): worth it (Worth)
	// and no planned exchange takes it; Worth the same but for the planned exchange (crystalWorth:
	// no customer asks for it); Unwanted whether the craft step crystallizes it (unwantedGear:
	// Loot, kept by no hold and worn next by no one). All false.
	Loot, Worth, Unwanted func(it botclient.Item) bool
	// Aged and Bought are the workshop's marks of an object: a D-grade product the sell store
	// left unsold for ProductAge, and a piece its buy store or the shop errand bought to
	// crystallize (ws.aged, ws.bought); MarkBought sets the second (NoteShopGear). All
	// false and nothing.
	Aged, Bought func(object int32) bool
	MarkBought   func(object int32)
	// BuyListable reports whether the buy store lists template t (buyListable): false.
	BuyListable func(t int32) bool
}

// Crafting is the crafter's part of one bot, owned by the brain's goroutine: its cycle
// (rule "craft"), its recipe learning (rule "recipe") and the lines it says to answer the
// craft orders (rule "announce"). The three share state: the recipe row and the craft row
// wait on each other's book open, so they are one value.
type Crafting struct {
	d     Deps
	hooks Hooks
	c     cycle
	learn recipeLearn
	// announce are the craft order lines still to say, in order: orders' answers and
	// finished GM orders' clan chat lines. The kernel's send hook pops the head once its
	// frame is out (AnnounceSent).
	announce []Action
	// shopGear is the shop errand's last buy of the crystal supply's gear (NoteBuy).
	shopGear shopGearBuy
}

// New is the crafting of the bot d describes.
func New(d Deps) *Crafting { return &Crafting{d: d} }

// Hooks are the hooks of the value, which the features above set in their own wire
// calls; nil on a nil receiver, the feature off, where there is nothing to set.
func (c *Crafting) Hooks() *Hooks {
	if c == nil {
		return nil
	}
	return &c.hooks
}

// on reports whether the value can run.
func (c *Crafting) on() bool { return c != nil && c.d.World != nil && c.d.Persona != nil }

// plays reports whether the brain plays the crafter's cycle: its persona has the feature
// and a cycle, and there is a craft board and the recipes (view.Crafting).
func (c *Crafting) plays() bool {
	return c.on() && c.d.Cfg != nil && view.Crafting(c.d.Persona, c.d.Cfg)
}

// makes reports whether the make loop's frames and answers count: the clan cycle's plays,
// or the workshop's own cycle, which runs the loop for a persona with no clan cycle
// (WorkshopPersona keeps Crafter.CheckEvery at 0).
func (c *Crafting) makes() bool {
	return c.on() && c.d.Cfg != nil && (c.c.own || view.Crafting(c.d.Persona, c.d.Cfg))
}

// Plays reports whether the brain plays the crafter's cycle (the warehouse's
// Hooks.Crafting). Off: false.
func (c *Crafting) Plays() bool { return c.plays() }

// Busy reports whether a cycle is under way, in any phase but idle (the valuables'
// busy check). Off: false.
func (c *Crafting) Busy() bool { return c.on() && c.c.phase != craftIdle }

// running reports whether the warehouse errand runs a request.
func (c *Crafting) running() bool { return c.d.Running != nil && c.d.Running() }

// clan is the clan warehouse as the errand last knew it.
func (c *Crafting) clan() Status {
	if c.d.Clan == nil {
		return Status{}
	}
	return c.d.Clan()
}

// between is the kernel's jittered duration, lo with no rng wired.
func (c *Crafting) between(lo, hi time.Duration) time.Duration {
	if c.d.Between == nil {
		return lo
	}
	return c.d.Between(lo, hi)
}

// Frames of the crafter, built as botclient's recipeBookAction, learnBookAction,
// craftAction and useItemAction do.

// recipeBookAction opens the dwarven or the common page of the book.
func recipeBookAction(dwarven bool) Action {
	var a Action
	a.SetKind(botclient.ActRecipeBook)
	a.SetPayload(botwire.EncodeRequestRecipeBookOpen(dwarven))
	return a
}

// learnBookAction is the recipe errand's own open of a page (rule "recipe"), the one its
// attempt waits on (LearnSent).
func learnBookAction(dwarven bool) Action {
	a := recipeBookAction(dwarven)
	a.SetLearn(true)
	return a
}

// craftAction crafts recipeID for the bot. It passes the craft gate (botclient.CraftGap).
func craftAction(recipeID int32) Action {
	var a Action
	a.SetKind(botclient.ActCraft)
	a.SetPayload(botwire.EncodeRequestRecipeItemMakeSelf(recipeID))
	a.SetItem(recipeID)
	return a
}

// forgetAction deletes recipeID from the book. It is a recipe book frame of the errand's (Learn),
// told from its page opens by the recipe it names (LearnSent).
func forgetAction(recipeID int32) Action {
	var a Action
	a.SetKind(botclient.ActRecipeBook)
	a.SetPayload(botwire.EncodeRequestRecipeBookDestroy(recipeID))
	a.SetItem(recipeID)
	a.SetLearn(true)
	return a
}

// useItemAction uses carried item it: the recipe scroll.
func useItemAction(it botclient.Item) Action {
	var a Action
	a.SetKind(botclient.ActUseItem)
	a.SetPayload(botwire.EncodeUseItem(it.ObjectID))
	a.SetItem(it.TemplateID)
	return a
}
