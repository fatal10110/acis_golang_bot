package project

import (
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/recipeindex"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The names of botclient's types, here for the signatures.
type (
	Point    = botclient.Point
	Row      = botclient.WarehouseRow
	Handover = botclient.MarketHandover
)

const (
	// Feature is the project's place in the layer order.
	Feature = "project"

	// rejudge is how long a verdict on a recipe's interest (judge) holds: the worn gear and the
	// grade jump's window move with the bot, so an open project is judged again this often and ends
	// once it no longer interests the bot.
	rejudge = 5 * time.Minute
	// tickCap caps the play time one decision adds to a project: a longer gap between decisions (a
	// stalled session) is not counted as play.
	tickCap = time.Minute
	// replan is how often the plan is made again without a cause (botclient's chainReplan).
	replan = 30 * time.Second
	// adenaID is adena's template id.
	adenaID int32 = 57
	// warehouseFee is the fee of a deposit, per requested row, and warehouseMaxRows the most rows
	// one request carries (network/warehouse.go on the server).
	warehouseFee     = 30
	warehouseMaxRows = 80
)

// Deps is what New takes. A nil package below is that feature off, and what the project reads of it
// is its off answer. There is no Hooks type: the only feature above the project is the store, which
// asks nothing of it.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map, the market board, the craft board.
	Cfg *botclient.BrainConfig
	// Book is the Bot's open project, which outlives a session.
	Book *botclient.ProjectBook
	Log  *slog.Logger

	Warehouse  *warehouse.Warehouse
	Gear       *gear.Gear
	Market     *market.Market
	Trade      *trade.Trade
	Clan       *clan.Clan
	Trip       *trip.Trip
	Shop       *shop.Shop
	SupplyTrip *supplytrip.SupplyTrip
	Spots      *spots.Spots
	Valuables  *valuables.Valuables
	Party      *party.Party
	Shots      *shots.Shots
}

// Deps are the collaborators the project was built with, so that the entry's test holds that each is
// the value its place holds (a Dep left out of the entry is a silent nil, that gate off). Nil: none.
func (p *Project) Deps() Deps {
	if p == nil {
		return Deps{}
	}
	return p.d
}

// score is the verdict on a recipe as a project: whether it interests the bot (ok), as a gear
// upgrade (gear) or by its margin, and its value: the product's reference value for gear, the chain
// margin otherwise.
type score struct {
	ok    bool
	gear  bool
	value int64
}

// over reports whether s ranks above o (D57 Q11): gear before margin, then value.
func (s score) over(o score) bool {
	if s.gear != o.gear {
		return s.gear
	}
	return s.value > o.value
}

// Project is a session's working state of the open project, owned by the brain's goroutine.
type Project struct {
	d Deps

	// keep are the templates the open project keeps (KeepSet), built for recipe keepFor.
	keep    map[int32]bool
	keepFor int32
	// judged are the verdicts on recipes (judge) since judgedAt.
	judged   map[int32]score
	judgedAt time.Time
	// book is every recipe id, the book a project's chain is planned with; scrolls maps each recipe
	// scroll template to the recipes it teaches. Both are the process's (recipeindex): read only.
	book    []int32
	scrolls map[int32][]int32
	// scrollSet is the templates of scrolls (recipeindex.Index.ScrollSet), which heldScrolls asks
	// about every item: the process's, read only.
	scrollSet recipeindex.Set
	// last is the previous decision, which play time counts from.
	last time.Time
	// due is set by a supply trip's arrival in town: the visit's private request (Queue) is due.
	due bool
	// hunt are the open project's drop-only ingredients: the spot choice hunts them at
	// SpotPolicy.ProjectHuntWeight (#788) for any preset. plan sets it; nil hunts none.
	hunt map[int32]bool
	// finds is what of the chain's materials only a find brings (plan).
	finds view.Finds
	// planFor is the recipe the plan below is for, 0 for none, planned again at nextPlan. capable
	// reports a known workshop covers every step of its chain (workshopPlan): only then does the bot
	// buy ingredients. lacks are the chain's base materials the inventory and the private warehouse
	// lacked then; carriedAt is what the bot carried of each, so what came since nets out (Lacks).
	// stockKnown reports the private warehouse's contents were known then: the plan is made again the
	// moment they become known.
	planFor    int32
	nextPlan   time.Time
	capable    bool
	lacks      []datapack.Ingredient
	carriedAt  map[int32]int32
	stockKnown bool
	// more is set while a withdrawal by steps (withdraw) left steps of the chain in the warehouse:
	// the step's orders or clan deposit done, the next request withdraws the next steps in the same
	// visit.
	more bool
	// clanStep is set while a clan member's project withdrawal runs: once it ended the member's clan
	// deposit is due (Tick). clanMoved is what the member's clan deposits moved of the project's stock
	// so far: the M9 order goes once it covers the chain (ClanTo).
	clanStep  bool
	clanMoved map[int32]int64
	// The scroll sale's visit (#1551, salewant.go): offered are the scrolls this visit posted, again
	// is set while the visit may post another, fetching while a withdrawal of a wanted stored scroll
	// runs, fetched once the visit asked for it, wanted the scrolls a workshop wants as of wantedAt.
	// passed are the workshops whose request for a post of the visit failed (#1658).
	offered  []int32
	passed   []int32
	again    bool
	fetching bool
	fetched  bool
	// saleReq is set while the request the visit last started is the sale's withdrawal (Unlinked).
	saleReq  bool
	wanted   map[int32]bool
	wantedAt time.Time
	// wantedRead is what wanted was made of; it holds only while wanted is non-nil.
	wantedRead wantedRead
	// pages are the full pages of the roster's books, by owner (bookFull).
	pages map[int32]pagesFull
	// The posts no workshop claimed (#1610, salememory.go), which outlive the visit: visitEnd ends the
	// visit's wait for its posts, pending is the post the board holds unclaimed, unsold what it said of
	// the workshops of the posts that expired.
	visitEnd time.Time
	pending  salePost
	unsold   map[saleAsk]saleAsked
}

// New is the project of the bot d describes.
func New(d Deps) *Project { return &Project{d: d} }

// on reports whether the value can run: a world, a persona, the configuration and the Bot's book.
func (p *Project) on() bool {
	return p != nil && p.d.World != nil && p.d.Persona != nil && p.d.Cfg != nil && p.d.Book != nil
}

// travel is the travel map, nil for none.
func (p *Project) travel() *botclient.TravelMap { return p.d.Cfg.Travel }

func (p *Project) log() *slog.Logger {
	if p.d.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return p.d.Log
}

// On reports whether the option plays: the persona has the feature and sets it, and the travel map
// has the recipes (trade's Hooks.ProjectsOn). Off: false.
func (p *Project) On() bool { return p.on() && view.ProjectsOn(p.d.Persona, p.d.Cfg) }

// Open is the open project's recipe and its product, 0 and 0 for none (market's Hooks.ProjectOpen).
// It answers while the option is off too, as the Bot's book holds the project across sessions. Off:
// none.
func (p *Project) Open() (recipe, product int32) {
	if !p.on() {
		return 0, 0
	}
	o := p.d.Book.Open()
	return o.Recipe, o.Product
}

// Recipe is the open project's recipe, 0 for none or the option off (trade's Hooks.ProjectRecipe).
// Off: 0.
func (p *Project) Recipe() int32 {
	if !p.On() {
		return 0
	}
	return p.d.Book.Open().Recipe
}

// Scroll is the open project's scroll template, 0 for none (trade's Hooks.ProjectScroll). Off: 0.
func (p *Project) Scroll() int32 {
	if id := p.Recipe(); id != 0 {
		return p.travel().Recipes()[id].ScrollID
	}
	return 0
}

// Status is the open project as Status publishes it, nil for none (status's Hooks.Project). Off: nil.
func (p *Project) Status() *botclient.Project {
	if !p.on() {
		return nil
	}
	return p.d.Book.Status()
}

// Tick runs on each decision ahead of the valuables' (so a scroll it keeps is never counted a
// valuable): it counts the open project's play time, abandons it (ProjectPolicy.MaxAge, no longer
// interesting, its scroll neither carried nor stored) and starts or replaces it from the carried
// scrolls: the best of them that interests the bot, when it ranks above the open one (score.over).
// Off: nothing.
func (p *Project) Tick(now time.Time) {
	p.saleTick(now)
	if !p.On() {
		return
	}
	pb, s := p.d.Book, p
	if pb.Open().Recipe != 0 && !s.last.IsZero() {
		if d := now.Sub(s.last); d > 0 {
			pb.AddPlayed(min(d, tickCap))
		}
	}
	s.last = now
	if s.clanStep && !p.d.Warehouse.Running() {
		// The withdrawal ended: the member's clan deposit carries it.
		s.clanStep = false
		p.d.Clan.MemberDue()
	}
	if s.judged == nil || now.Sub(s.judgedAt) >= rejudge {
		s.judged, s.judgedAt = make(map[int32]score), now
	}
	var cur score
	if id := pb.Open().Recipe; id != 0 {
		cur = p.judge(id)
		switch {
		case pb.Open().Played >= p.d.Persona.Project.MaxAge:
			p.end("max age", true)
		case !cur.ok:
			p.end("no longer interesting", false)
		case p.lost():
			p.end("scroll lost", false)
		}
		if pb.Open().Recipe == 0 {
			cur = score{}
		}
	}
	best := pb.Open().Recipe
	for _, id := range p.carriedRecipes() {
		if id == best || pb.Dropped(id) {
			continue
		}
		if sc := p.judge(id); sc.ok && (best == 0 || sc.over(cur)) {
			best, cur = id, sc
		}
	}
	if best != pb.Open().Recipe {
		if pb.Open().Recipe != 0 {
			p.end("replaced", false)
		}
		pb.SetOpen(botclient.Project{Recipe: best, Product: p.travel().Recipes()[best].Product.ItemID, Started: now})
		p.log().Info("recipe project started", "recipe", best, "product", pb.Open().Product)
	}
	p.plan(now)
}

// carriedRecipes are the recipes the carried scrolls teach, in id order.
func (p *Project) carriedRecipes() []int32 {
	scrolls := p.recipeScrolls()
	var out []int32
	for _, it := range p.d.World.Inventory.Items {
		out = append(out, scrolls[it.TemplateID]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// recipeScrolls maps the travel map's recipe scroll templates to the recipes each teaches: the
// process's table (recipeindex), read only.
func (p *Project) recipeScrolls() map[int32][]int32 {
	if p.scrolls == nil {
		p.scrolls = recipeindex.Of(p.travel()).Scrolls
	}
	return p.scrolls
}

// isRecipeScroll reports whether template t is a recipe scroll: a key of recipeScrolls, asked of a
// set, as every item of the bag and the warehouse is (#1613).
func (p *Project) isRecipeScroll(t int32) bool {
	if p.scrollSet == nil {
		p.scrollSet = recipeindex.Of(p.travel()).ScrollSet
	}
	return p.scrollSet.Has(t)
}

// End ends the open project as why says it completed (market's Hooks.EndProject: the order the
// bot placed made the product). Off: nothing.
func (p *Project) End(why string) {
	if p.on() {
		p.end(why, false)
	}
}

// end ends the open project for why; drop keeps its recipe from starting one again in this process.
// Its scroll and stock stay where they are and fall back to ordinary handling: only the keep mark goes.
func (p *Project) end(why string, drop bool) {
	pb := p.d.Book
	o := pb.Open()
	if o.Recipe == 0 {
		return
	}
	if drop {
		pb.Drop(o.Recipe)
	}
	p.log().Info("recipe project ended", "recipe", o.Recipe, "product", o.Product, "why", why, "played", o.Played)
	pb.SetOpen(botclient.Project{})
	p.keep, p.keepFor, p.more, p.clanStep, p.clanMoved = nil, 0, false, false, nil
	p.d.Trade.DropHandover("project ended")
	p.clearPlan()
}

// Abandon is a GM's "abandon": the open project ends and its recipe starts none again in this
// process (orders' Hooks.AbandonProject). Off: nothing.
func (p *Project) Abandon() {
	if p.on() {
		p.end("abandoned by a GM", true)
	}
}

// Arrived arms the project's private request at a town visit: a supply trip's arrival in town (the
// kernel's derived TownArrived, the present townArrival). Off: nothing.
func (p *Project) Arrived() {
	if p != nil {
		p.due = true
		p.offered, p.passed, p.again, p.fetched, p.saleReq = nil, nil, false, false, false
	}
}

// More is asked as a workshop visit ends for the open project's chain: it reports whether steps are
// still in the warehouse, and makes the next withdrawal due when so (market's Hooks.ProjectMore).
// Off: false.
func (p *Project) More() bool {
	if !p.on() || !p.more || p.d.Book.Open().Recipe == 0 {
		return false
	}
	p.due = true
	return true
}

// judge is the verdict on recipe id (section 7.4, "Interest"), cached until rejudge: a product that
// beats what the bot wears at its grade, or at the next grade within the grade jump's window, is a
// gear project worth its reference value; any other interests the bot when its chain margin at
// reference prices exceeds ProjectPolicy.MinGain.
func (p *Project) judge(id int32) score {
	if sc, ok := p.judged[id]; ok {
		return sc
	}
	var sc score
	m := p.travel()
	r, ok := m.Recipes()[id]
	if ok && r.Product.ItemID != 0 {
		if p.d.Gear.ProjectBeats(r.Product.ItemID) {
			sc = score{ok: true, gear: true, value: int64(m.Prices()[r.Product.ItemID]) * int64(max(r.Product.Count, 1))}
		} else if g, ok := p.margin(id); ok && g > p.d.Persona.Project.MinGain {
			sc = score{ok: true, value: g}
		}
	}
	if p.judged != nil {
		p.judged[id] = sc
	}
	return sc
}

// margin is recipe id's chain margin at reference prices: the product's value less the base
// materials' of its whole chain from nothing. ok is false when the chain does not plan or an item has
// no reference price.
func (p *Project) margin(id int32) (int64, bool) {
	need, ok := craftplan.Shortfall(p.input(nil, nil), craftplan.DefaultConfig(), id, 1)
	if !ok || need.Exhausted {
		return 0, false
	}
	m := p.travel()
	r := m.Recipes()[id]
	price := int64(m.Prices()[r.Product.ItemID])
	if price <= 0 {
		return 0, false
	}
	gain := price * int64(max(r.Product.Count, 1))
	for _, l := range need.Lacks {
		pr := int64(m.Prices()[l.ItemID])
		if l.ItemID == adenaID {
			pr = 1
		}
		if pr <= 0 {
			return 0, false
		}
		gain -= pr * int64(l.Count)
	}
	return gain, true
}

// input is the planner's input of a project's chain from inventory inv and private warehouse stock:
// every recipe in the book, at any level (botclient.ProjectCraftLevel), in the own-stock mode.
func (p *Project) input(inv, stock map[int32]int64) craftplan.Input {
	m := p.travel()
	if stock == nil {
		stock = map[int32]int64{}
	}
	return craftplan.Input{
		Inventory: inv, Stock: stock, Recipes: m.Recipes(), Prices: m.Prices(), Book: p.recipeBook(),
		DwarvenLevel: botclient.ProjectCraftLevel, CommonLevel: botclient.ProjectCraftLevel,
	}
}

// recipeBook is every recipe id of the datapack, ascending: the process's list (recipeindex), read
// only.
func (p *Project) recipeBook() []int32 {
	if p.book == nil {
		p.book = recipeindex.Of(p.travel()).IDs
	}
	return p.book
}

// carried is how many of item template the bot carries, every stack counted.
func (p *Project) carried(item int32) int32 {
	var n int32
	for _, it := range p.d.World.Inventory.Items {
		if it.TemplateID == item {
			n += it.Count
		}
	}
	return n
}

// atSpot reports whether the bot farms a spot it reached: held or beside, and arrived.
func (p *Project) atSpot() bool {
	f := p.d.Spots.Farm()
	return (f.Held || f.Beside) && f.Arrived
}
