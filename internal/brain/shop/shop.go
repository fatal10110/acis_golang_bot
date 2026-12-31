package shop

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// Item is botclient's, named here for the signatures.
type Item = botclient.Item

const (
	// adenaID is adena's template id (botclient's adenaID).
	adenaID int32 = 57
	// scrollOfEscape is the Scroll of Escape's template id (botclient's).
	scrollOfEscape int32 = 736
	// subCategoryQuest is the item subcategory of quest items
	// (item.SubCategoryQuest on the server).
	subCategoryQuest = 3
	// maxRows bounds the rows of one buy or sell request: the server drops a
	// request of more than MaxItemInPacket rows, the larger base inventory size
	// (80 slots unless configured). It is a second copy of botclient's
	// shopMaxRows.
	maxRows = 80
)

// Hooks are what the shop reads from the features above it (docs/new-brain.md
// section 5, the upward pairs of shop). Each is a fact of the feature that owns
// it, set by the kernel when that feature is on and read when it is called, not
// when the shop is wired: a feature above is wired after it. A nil one is that
// feature off, and its comment gives the answer then. The features whose wants
// and keeps are a list (the project, the chain, the workshop, the party's raise
// scrolls, the exchange's wants) come through the needs list instead.
type Hooks struct {
	// MemberFees is the adena a clan member's deposit fees take (clan's
	// memberFees), which the reserve holds back: 0.
	MemberFees func() int64
	// ValuableFees is the adena a merchant's valuables deposit fees take
	// (valuables' valuableFees), which the reserve holds back: 0.
	ValuableFees func() int64
	// GearGoal is the gear goal's pieces and the planned set's (gear's gearGoal):
	// none, so a visit saves for no goal and buys no piece of a set.
	GearGoal func() (goal, set []int32)
	// JumpGoal is the grade jump's pieces (gear's jumpGoal), which replace the
	// goal in the jump's window: none.
	JumpGoal func() []int32
	// Spend is the adena the pieces ids still take (gear's spend): 0.
	Spend func(ids []int32) int64
	// Unsaved is a gear goal less its pieces of the slot the open project's
	// product fills (project's unsaved): the goal as it is.
	Unsaved func(goal []int32) []int32
	// NextWeapon is the weapon the gear errand wears next: the best carried
	// weapon that beats the wielded one (gear's model; D71 row 20, read by
	// shots through Wire): a zero Item for none.
	NextWeapon func() Item
	// ShadowNext is the carried shadow weapon the gear errand wears next
	// (multisell's shadowNext), which goes before a permanent one: a zero Item.
	ShadowNext func() Item
	// WearsNext reports whether the gear errand wears carried item it next, past
	// the pieces its jewelry slot takes (gear's wearsNext: an upgrade that is
	// not spare jewelry): never junk. false: none is worn next.
	WearsNext func(it Item) bool
	// FallsBack reports whether carried item it is a weapon the gear errand
	// falls back to (gear's fallsBack): false.
	FallsBack func(it Item) bool
	// KeepsForSet reports whether carried item it is a piece of the set the bot
	// buys towards (gear's keepsForSet): false.
	KeepsForSet func(it Item) bool
	// Valuable reports whether carried item it is a valuable the bot never sells
	// (valuables' valuable): false.
	Valuable func(it Item) bool
	// PlannedDye reports whether template id is a dye of a symbol the bot draws
	// next (dyes' plannedDye): false.
	PlannedDye func(id int32) bool
	// ExchangeKeeps reports whether template id is a piece or crystal of the
	// planned exchange (multisell's exchangeKeeps): false.
	ExchangeKeeps func(id int32) bool
	// LoadSendsHome reports whether the load sends the bot home on a supply trip,
	// which sheds the junk, so a visit sells what junk it has (supplytrip's
	// loadSendsHome; D71 row 19): false.
	LoadSendsHome func() bool
	// SupplyActive reports whether a supply trip is under way (supplytrip's
	// Active): after a landing that is one that goes on (#1451): false.
	SupplyActive func() bool
	// ShopGoal is the gear pieces the market's shop goal wants bought first
	// (market's shopGoal; D71 row 17): none.
	ShopGoal func() []int32
	// MerchantGoal narrows goal to the pieces the exchange's merchant sells
	// (multisell's merchantGoal): goal as it is.
	MerchantGoal func(goal []int32) []int32
	// Sheds reports whether the bot unloads its bag in its town spell (workshop's
	// Sheds), so a visit sells what junk it has: false.
	Sheds func() bool
	// NoteBuy is told of the rows a purchase is about to ask for (crafting's
	// noteShopBuy): nothing.
	NoteBuy func(rows []botwire.BuyRow)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Travel is the travel map, nil for none: no merchant is known and nothing
	// is bought.
	Travel *botclient.TravelMap
	// Meter, Shots, Deathpenalty, Buffs and Servitor are the packages the shop
	// reads down: the supplies' sizes, the shots, the Scroll: Recovery, the buff
	// potion and a summon's life. Each is nil-safe: nil is that feature off.
	Meter        *usemeter.Meter
	Shots        *shots.Shots
	Deathpenalty *deathpenalty.Deathpenalty
	Buffs        *buffs.Buffs
	Servitor     *servitor.Servitor
	// Needs is the brain's list of what the features above want and keep; nil is
	// the list with no provider.
	Needs *needs.List
	// Build is the kernel's build fact (the kit's skills); nil is the zero build.
	Build func() facts.Build
	// Visitor takes the visit to its merchant's page, and Recorder records a
	// give-up (errand's). Without a Visitor the shop starts no visit.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Log takes the line of a refused or unanswered request, nil for none.
	Log   *slog.Logger
	Hooks Hooks
}

// Shop is the shop of one bot: the spellbooks it waits for and holds, and the
// templates a sell window left out. The brain's goroutine owns it; the visit
// writes through its methods.
type Shop struct {
	d Deps
	// books are the spellbooks a trainer asked for and the bot lacks. held are the
	// bought ones the bot carries until a learn uses them: they are never junk.
	books, held map[int32]bool
	// unsellable are the item templates a sell window left out.
	unsellable map[int32]bool

	// vis is the visit under way (visit.go); nextAt is when the next may start,
	// armed that the gear errand wore a bow the visit under way does not buy
	// arrows for, and rounds counts the visits ended and the searches that found
	// no merchant. missAt is the nextAt a search that found no merchant set: a
	// teleport ends that wait (Teleported), unless another write has moved
	// nextAt since, as an ended visit's does.
	vis    visit
	nextAt time.Time
	missAt time.Time
	armed  bool
	rounds int
	// shunned are the merchants, by template id, not at their spawn or whose page
	// had none of the links the bot needed, until a time.
	shunned kit.Holds[int32]
	// towns are the travel map's towns, read on the first pick.
	towns []botclient.Point
	// refused are the items of a refused or unanswered buy, and sale the hold of
	// the sales after one (refused.go). at is the time of the last Rule or
	// refusal, which the holds are read at.
	refused map[int32]hold
	sale    hold
	at      time.Time
}

// New returns the shop of a bot.
func New(d Deps) *Shop { return &Shop{d: d} }

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (s *Shop) Hooks() *Hooks {
	if s == nil {
		return nil
	}
	return &s.d.Hooks
}

// Wire sets the hooks of the packages below that the shop owns: loot's Keeps
// (KeepsItem, the superset of its own), the death penalty's Floor (the floor of
// the supplies tier) and shots' NextWeapon. The shop's entry calls it from its
// wire; a nil package is that feature off, with no hook to set. Off: nothing.
func (s *Shop) Wire(l *loot.Loot, dp *deathpenalty.Deathpenalty, sh *shots.Shots) {
	if s == nil {
		return
	}
	if h := l.Hooks(); h != nil {
		h.Keeps = s.KeepsItem
	}
	if h := dp.Hooks(); h != nil {
		h.Floor = func() int64 { return s.Floor(needs.TierSupplies) }
	}
	if h := sh.Hooks(); h != nil {
		h.NextWeapon = s.NextWeapon
	}
}

// on reports whether s has a world and a persona to read.
func (s *Shop) on() bool { return s != nil && s.d.World != nil && s.d.Persona != nil }

// build is the kernel's build fact, the zero build without one.
func (s *Shop) build() facts.Build {
	if s.d.Build == nil {
		return facts.Build{}
	}
	return s.d.Build()
}

// carried is how many of item template the bot carries, every stack counted.
func (s *Shop) carried(item int32) int32 {
	var n int32
	for _, it := range s.d.World.Inventory.Items {
		if it.TemplateID == item {
			n += it.Count
		}
	}
	return n
}

// cheapest is the lowest base price of each item the merchants sell: nil with no
// travel map.
func (s *Shop) cheapest() map[int32]int32 {
	if s.d.Travel == nil {
		return nil
	}
	return s.d.Travel.Cheapest()
}

// NextWeapon is the weapon the gear errand wears next (D71 row 20, which shots
// reads at call time): Hooks.NextWeapon's. Off: a zero Item.
func (s *Shop) NextWeapon() Item {
	if s == nil || s.d.Hooks.NextWeapon == nil {
		return Item{}
	}
	return s.d.Hooks.NextWeapon()
}

// WantBook records spellbook item as wanted: a trainer asked for it and the bot
// lacks it (the training feature's call). Off: nothing.
func (s *Shop) WantBook(item int32) {
	if s == nil {
		return
	}
	if s.books == nil {
		s.books = make(map[int32]bool)
	}
	s.books[item] = true
}

// BooksArrived moves the wanted spellbooks the bot now carries to held, kept
// out of junk, and reports whether any arrived: the trainer's visit is then due
// again for them (the caller resets the trainer's state). A held book the bot
// no longer carries, used by a learn, is held no more. Off: false.
func (s *Shop) BooksArrived() bool {
	if !s.on() {
		return false
	}
	for id := range s.held {
		if s.carried(id) == 0 {
			delete(s.held, id)
		}
	}
	var arrived bool
	for id := range s.books {
		if s.carried(id) > 0 {
			delete(s.books, id)
			if s.held == nil {
				s.held = make(map[int32]bool)
			}
			s.held[id] = true
			arrived = true
		}
	}
	return arrived
}

// MarkUnsellable records the templates of the stacks of items a sell window left
// out: they are junk no more. Off: nothing.
func (s *Shop) MarkUnsellable(items map[int32]Item) {
	if s == nil {
		return
	}
	for _, it := range items {
		if s.unsellable == nil {
			s.unsellable = make(map[int32]bool)
		}
		s.unsellable[it.TemplateID] = true
	}
}
