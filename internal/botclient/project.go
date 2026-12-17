package botclient

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Recipe projects (docs/crafter-market.md section 7.4, D56, D57): a bot
// that is no crafter and carries a recipe scroll whose product interests it
// keeps the scroll and the ingredients of the recipe's chain, deposits them
// in its private warehouse on each town visit and, in a clan with a clan
// crafter on the board, hands them to the clan warehouse with the M9 order
// once its stock covers the chain. One project is open at a time; it
// outlives the session in the bot registry (Status.Project). The priority
// of a project (#796) is in projectPlan and the budget's project tier; its
// completion (#797) withdraws the stock by steps (projectWithdraw), orders
// at a workshop listing every step (planChain) or hands the scroll over
// (handover.go).

const (
	// projectRejudge is how long a verdict on a recipe's interest
	// (judgeProject) holds: the worn gear and the grade jump's window move
	// with the bot, so an open project is judged again this often and ends
	// once it no longer interests the bot.
	projectRejudge = 5 * time.Minute
	// projectCraftLevel is the craft level a project's chain is planned at:
	// any. A workshop crafts every step, whatever the bot could craft
	// (section 7.4, "Ingredients").
	projectCraftLevel = 99
	// projectTickCap caps the play time one decision adds to a project: a
	// longer gap between decisions (a stalled session) is not counted as
	// play.
	projectTickCap = time.Minute
)

// ProjectPolicy is the recipe project option (docs/crafter-market.md
// section 7.4). The defaults are persona defaults (D6), not a safety
// boundary.
type ProjectPolicy struct {
	// Enabled lets a carried recipe scroll start a project.
	Enabled bool
	// MinGain is ProjectMinGain: the chain margin at reference prices a
	// recipe whose product is no gear upgrade must exceed to start one.
	MinGain int64
	// MaxAge is ProjectMaxAge: the play time after which an open project
	// is abandoned.
	MaxAge time.Duration
	// Share is ProjectShare: the percent of the adena past the project
	// tier's floor one shop or store visit spends on the project's
	// ingredients (the budget's project tier).
	Share int
	// SellScrolls keeps the recipe scrolls of SellGrade or above from
	// merchants and sells them to a workshop of the town by a sale
	// hand-over (#903, scrollsale.go): no spawned merchant sells a C-grade
	// piece nor a D-grade shot recipe's scroll, so a scroll a farmer loots
	// is a workshop's only way to one. It works
	// whether Enabled is on or off; the open project's scroll stays the
	// project's.
	SellScrolls bool
	// SellGrade is the lowest crystal grade, 1 D to 5 S, of a recipe's
	// product (its crystal_type, shots included) whose scroll SellScrolls
	// keeps and sells.
	SellGrade int32
}

// DefaultProjectPolicy is the option on, ProjectMinGain 100000 adena,
// ProjectMaxAge 7 days of play and ProjectShare 50 % (D57), and the scroll
// sale on from D-grade products (#903, #1003).
func DefaultProjectPolicy() ProjectPolicy {
	return ProjectPolicy{Enabled: true, MinGain: 100000, MaxAge: 7 * 24 * time.Hour, Share: 50, SellScrolls: true, SellGrade: 1}
}

// Project is a bot's open recipe project as its owner keeps it across
// restarts (Status.Project, BotConfig.Project).
type Project struct {
	// Recipe is the project's recipe id; Product the item it makes.
	Recipe  int32 `json:"recipe"`
	Product int32 `json:"product"`
	// Started is when the project started; Played the play time it has
	// been open, which ProjectPolicy.MaxAge bounds.
	Started time.Time     `json:"started"`
	Played  time.Duration `json:"played"`
}

// projectBook is a bot's open project, carried from session to session by
// its Bot; each session's brain owns it while it runs.
type projectBook struct {
	// open is the open project, its Recipe 0 for none.
	open Project
	// dropped are the recipes abandoned for age or by a GM in this
	// process: their scrolls start no project again.
	dropped map[int32]bool
}

// restoreProject is a book holding the kept project p, none for nil or a
// project with no recipe.
func restoreProject(p *Project) *projectBook {
	pb := &projectBook{dropped: make(map[int32]bool)}
	if p != nil && p.Recipe > 0 {
		pb.open = *p
	}
	return pb
}

// status is the open project as Status publishes it, nil for none.
func (pb *projectBook) status() *Project {
	if pb == nil || pb.open.Recipe == 0 {
		return nil
	}
	p := pb.open
	return &p
}

// projectSession is a session's working state of the open project, owned
// by the brain goroutine.
type projectSession struct {
	// keep are the templates the open project keeps (projectKeeps), built
	// for recipe keepFor.
	keep    map[int32]bool
	keepFor int32
	// judged are the verdicts on recipes (judgeProject) since judgedAt.
	judged   map[int32]projectScore
	judgedAt time.Time
	// book is every recipe id, the book a project's chain is planned with.
	book []int32
	// last is the previous decision, which play time counts from.
	last time.Time
	// due is set by a supply trip's arrival in town: the visit's private
	// request (queueProject) is due.
	due bool
	// hunt are the open project's drop-only ingredients: the spot choice
	// hunts them at SpotPolicy.ProjectHuntWeight (huntWants, #788) for any
	// preset. projectPlan sets it; nil hunts none.
	hunt map[int32]bool
	// planFor is the recipe the plan below is for (projectPlan), 0 for
	// none, planned again at nextPlan. capable reports a known workshop
	// covers every step of its chain (projectWorkshop): only then does
	// the bot buy ingredients. lacks are the chain's base materials the
	// inventory and the private warehouse lacked then; carriedAt is what
	// the bot carried of each, so what came since nets out (projectLacks).
	// stockKnown reports the private warehouse's contents were known then:
	// the plan is made again the moment they become known.
	planFor    int32
	nextPlan   time.Time
	capable    bool
	lacks      []datapack.Ingredient
	carriedAt  map[int32]int32
	stockKnown bool
	// more is set while a withdrawal by steps (projectWithdraw) left steps
	// of the chain in the warehouse: the step's orders or clan deposit
	// done, the next request withdraws the next steps in the same visit.
	more bool
	// clanStep is set while a clan member's project withdrawal runs: once
	// it ended the member's clan deposit is due (projectTick). clanMoved
	// is what the member's clan deposits moved of the project's stock so
	// far: the M9 order goes once it covers the chain (projectToClan).
	clanStep  bool
	clanMoved map[int32]int64
}

// projectScore is the verdict on a recipe as a project: whether it
// interests the bot (ok), as a gear upgrade (gear) or by its margin, and
// its value: the product's reference value for gear, the chain margin
// otherwise.
type projectScore struct {
	ok    bool
	gear  bool
	value int64
}

// over reports whether s ranks above o (D57 Q11): gear before margin, then
// value.
func (s projectScore) over(o projectScore) bool {
	if s.gear != o.gear {
		return s.gear
	}
	return s.value > o.value
}

// projectsOn reports whether the option plays: the persona has the feature
// and sets it, and the travel map has the recipes.
func (b *Brain) projectsOn() bool {
	return b.persona.Has(FeatureRecipeProject) && b.persona.Project.Enabled && b.cfg.projects != nil && b.cfg.Travel != nil && b.cfg.Travel.recipes != nil
}

// projectTick runs on each decision ahead of the valuables' (so a scroll it
// keeps is never counted a valuable): it counts the open project's play
// time, abandons it (ProjectPolicy.MaxAge, no longer interesting, its
// scroll neither carried nor stored) and starts or replaces it from the
// carried scrolls: the best of them that interests the bot, when it ranks
// above the open one (projectScore.over).
func (b *Brain) projectTick(now time.Time) {
	if !b.projectsOn() {
		return
	}
	pb, s := b.cfg.projects, &b.proj
	if pb.open.Recipe != 0 && !s.last.IsZero() {
		if d := now.Sub(s.last); d > 0 {
			pb.open.Played += min(d, projectTickCap)
		}
	}
	s.last = now
	if s.clanStep && !b.wh.running {
		// The withdrawal ended: the member's clan deposit carries it.
		s.clanStep = false
		if b.memberActive() {
			b.member.due = true
		}
	}
	if s.judged == nil || now.Sub(s.judgedAt) >= projectRejudge {
		s.judged, s.judgedAt = make(map[int32]projectScore), now
	}
	var cur projectScore
	if id := pb.open.Recipe; id != 0 {
		cur = b.judgeProject(id)
		switch {
		case pb.open.Played >= b.persona.Project.MaxAge:
			b.endProject("max age", true)
		case !cur.ok:
			b.endProject("no longer interesting", false)
		case b.projectLost():
			b.endProject("scroll lost", false)
		}
		if pb.open.Recipe == 0 {
			cur = projectScore{}
		}
	}
	best := pb.open.Recipe
	for _, id := range b.carriedRecipes() {
		if id == best || pb.dropped[id] {
			continue
		}
		if sc := b.judgeProject(id); sc.ok && (best == 0 || sc.over(cur)) {
			best, cur = id, sc
		}
	}
	if best != pb.open.Recipe {
		if pb.open.Recipe != 0 {
			b.endProject("replaced", false)
		}
		pb.open = Project{Recipe: best, Product: b.cfg.Travel.recipes[best].Product.ItemID, Started: now}
		b.cfg.log.Info("recipe project started", "recipe", best, "product", pb.open.Product)
	}
	b.projectPlan(now)
}

// carriedRecipes are the recipes the carried scrolls teach, in id order.
func (b *Brain) carriedRecipes() []int32 {
	scrolls := b.recipeScrolls()
	var out []int32
	for _, it := range b.world.Inventory.Items {
		out = append(out, scrolls[it.TemplateID]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// endProject ends the open project for why; drop keeps its recipe from
// starting one again in this process. Its scroll and stock stay where they
// are and fall back to ordinary handling: only the keep mark goes.
func (b *Brain) endProject(why string, drop bool) {
	pb := b.cfg.projects
	if pb.open.Recipe == 0 {
		return
	}
	if drop {
		pb.dropped[pb.open.Recipe] = true
	}
	b.cfg.log.Info("recipe project ended", "recipe", pb.open.Recipe, "product", pb.open.Product, "why", why, "played", pb.open.Played)
	pb.open = Project{}
	b.proj.keep, b.proj.keepFor, b.proj.more, b.proj.clanStep, b.proj.clanMoved = nil, 0, false, false, nil
	b.dropHandover("project ended")
	b.clearProjectPlan()
}

// abandonProject is a GM's "abandon": the open project ends and its recipe
// starts none again in this process.
func (b *Brain) abandonProject() {
	if b.cfg.projects != nil {
		b.endProject("abandoned by a GM", true)
	}
}

// judgeProject is the verdict on recipe id (section 7.4, "Interest"),
// cached until projectRejudge: a product that beats what the bot wears at
// its grade, or at the next grade within the grade jump's window
// (nextGrade), is a gear project worth its reference value; any other
// interests the bot when its chain margin at reference prices exceeds
// ProjectPolicy.MinGain.
func (b *Brain) judgeProject(id int32) projectScore {
	s := &b.proj
	if sc, ok := s.judged[id]; ok {
		return sc
	}
	var sc projectScore
	r, ok := b.cfg.Travel.recipes[id]
	if ok && r.Product.ItemID != 0 {
		if b.projectBeats(r.Product.ItemID) {
			sc = projectScore{ok: true, gear: true, value: int64(b.cfg.Travel.prices[r.Product.ItemID]) * int64(max(r.Product.Count, 1))}
		} else if m, ok := b.projectMargin(id); ok && m > b.persona.Project.MinGain {
			sc = projectScore{ok: true, value: m}
		}
	}
	if s.judged != nil {
		s.judged[id] = sc
	}
	return sc
}

// projectBeats reports whether gear template product beats what the bot
// wears (beats), at its grade or, in the grade jump's window (nextGrade),
// at the next one as jumpGoal plans it.
func (b *Brain) projectBeats(product int32) bool {
	if !b.persona.Gear.Equip {
		return false
	}
	if _, ok := b.gearItem(product); !ok {
		return false
	}
	w := b.worn()
	if b.beats(product, &w) {
		return true
	}
	if _, ok := b.nextGrade(); !ok {
		return false
	}
	b.gear.ahead = true
	defer func() { b.gear.ahead = false }()
	return b.beats(product, &w)
}

// projectMargin is recipe id's chain margin at reference prices: the
// product's value less the base materials' of its whole chain from
// nothing. ok is false when the chain does not plan or an item has no
// reference price.
func (b *Brain) projectMargin(id int32) (int64, bool) {
	need, ok := craftplan.Shortfall(b.projectInput(nil, nil), craftplan.DefaultConfig(), id, 1)
	if !ok || need.Exhausted {
		return 0, false
	}
	m := b.cfg.Travel
	r := m.recipes[id]
	price := int64(m.prices[r.Product.ItemID])
	if price <= 0 {
		return 0, false
	}
	gain := price * int64(max(r.Product.Count, 1))
	for _, l := range need.Lacks {
		p := int64(m.prices[l.ItemID])
		if l.ItemID == adenaID {
			p = 1
		}
		if p <= 0 {
			return 0, false
		}
		gain -= p * int64(l.Count)
	}
	return gain, true
}

// projectInput is the planner's input of a project's chain from inventory
// inv and private warehouse stock: every recipe in the book, at any level
// (projectCraftLevel), in the own-stock mode.
func (b *Brain) projectInput(inv, stock map[int32]int64) craftplan.Input {
	m := b.cfg.Travel
	if stock == nil {
		stock = map[int32]int64{}
	}
	return craftplan.Input{
		Inventory: inv, Stock: stock, Recipes: m.recipes, Prices: m.prices, Book: b.recipeBook(),
		DwarvenLevel: projectCraftLevel, CommonLevel: projectCraftLevel,
	}
}

// recipeBook is every recipe id of the datapack, ascending, built once.
func (b *Brain) recipeBook() []int32 {
	s := &b.proj
	if s.book == nil {
		s.book = slices.Sorted(maps.Keys(b.cfg.Travel.recipes))
	}
	return s.book
}

// projectKeeps reports whether the open project keeps item template id
// (the keep hook, section 7.4 "Warehouse"): its scroll and every material
// of its chain's steps, intermediates included. It wins over a valuable
// (D57 Q9): keeps asks it, and the valuable test leaves out what keeps
// keeps.
func (b *Brain) projectKeeps(id int32) bool {
	if !b.projectsOn() || b.cfg.projects.open.Recipe == 0 {
		return false
	}
	return b.projectKeepSet()[id]
}

// projectKeepSet is the templates the open project keeps, built once per
// recipe from its chain planned from nothing.
func (b *Brain) projectKeepSet() map[int32]bool {
	s, id := &b.proj, b.cfg.projects.open.Recipe
	if s.keepFor == id && s.keep != nil {
		return s.keep
	}
	m := b.cfg.Travel
	keep := map[int32]bool{m.recipes[id].ScrollID: true}
	if need, ok := craftplan.Shortfall(b.projectInput(nil, nil), craftplan.DefaultConfig(), id, 1); ok {
		for _, st := range need.Steps {
			for _, g := range m.recipes[st.Recipe].Materials {
				keep[g.ItemID] = true
			}
		}
	}
	delete(keep, 0)
	delete(keep, adenaID)
	s.keep, s.keepFor = keep, id
	return keep
}

// projectScroll is the open project's scroll template, 0 for none.
func (b *Brain) projectScroll() int32 {
	if !b.projectsOn() || b.cfg.projects.open.Recipe == 0 {
		return 0
	}
	return b.cfg.Travel.recipes[b.cfg.projects.open.Recipe].ScrollID
}

// projectLost reports whether the open project's scroll is neither carried
// nor stored: the private warehouse is known (the session's first look,
// or the project's own) and no request is running, whose moves the known
// contents could still lack. A scroll a clan deposit moved (clanMoved) or
// a hand-over gave a workshop (handoverHanded) is not lost.
func (b *Brain) projectLost() bool {
	e, scroll := &b.wh, b.projectScroll()
	if scroll == 0 || !e.private.Known || e.running || b.carried(scroll) > 0 || b.proj.clanMoved[scroll] > 0 || b.handoverHanded() {
		return false
	}
	return !slices.ContainsFunc(e.private.Contents, func(it WarehouseItem) bool { return it.TemplateID == scroll && it.Count > 0 })
}

// projectCarried is the project's movable carried stock: unequipped,
// unaugmented, non-quest stacks of the templates it keeps that the bot
// does not keep for its own use (uses), by object.
func (b *Brain) projectCarried() []WarehouseRow {
	keep := b.projectKeepSet()
	var rows []WarehouseRow
	for _, it := range b.world.Inventory.Items {
		if it.Equipped || it.Augmentation != 0 || it.SubCategory == subCategoryQuest || !keep[it.TemplateID] || b.uses(it.TemplateID) {
			continue
		}
		rows = append(rows, WarehouseRow{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
	}
	slices.SortFunc(rows, func(a, c WarehouseRow) int { return cmp.Compare(a.Object, c.Object) })
	return rows
}

// projectStored is the project's stock in the private warehouse as the
// bot knows it, by warehouse object.
func (b *Brain) projectStored() []WarehouseRow {
	return b.storedOf(b.projectKeepSet())
}

// storedOf are the private warehouse's rows of the templates keep holds, as
// the bot knows it, by warehouse object; none while it is unknown.
func (b *Brain) storedOf(keep map[int32]bool) []WarehouseRow {
	st := &b.wh.private
	if !st.Known {
		return nil
	}
	var rows []WarehouseRow
	for _, it := range st.Contents {
		if it.Count > 0 && keep[it.TemplateID] {
			rows = append(rows, WarehouseRow{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
		}
	}
	slices.SortFunc(rows, func(a, c WarehouseRow) int { return cmp.Compare(a.Object, c.Object) })
	return rows
}

// projectComplete reports whether the project's stock (carried, projectCarried,
// plus stored, projectStored) covers its chain (projectCovers).
func (b *Brain) projectComplete() bool {
	return b.projectCovers(rowCounts(b.projectCarried()), rowCounts(b.projectStored()))
}

// projectCovers reports whether inventory inv plus private warehouse stock
// cover the open project's chain: its scroll is in them and the chain
// planned from them lacks nothing.
func (b *Brain) projectCovers(inv, stock map[int32]int64) bool {
	_, ok := b.projectNeed(inv, stock)
	return ok
}

// projectNeed is the open project's chain planned from inventory inv and
// private warehouse stock; false when there is no project, its scroll is in
// neither, or the chain lacks something.
func (b *Brain) projectNeed(inv, stock map[int32]int64) (craftplan.Need, bool) {
	scroll := b.projectScroll()
	if scroll == 0 || inv[scroll]+stock[scroll] <= 0 {
		return craftplan.Need{}, false
	}
	need, ok := craftplan.Shortfall(b.projectInput(inv, stock), craftplan.DefaultConfig(), b.cfg.projects.open.Recipe, 1)
	return need, ok && !need.Exhausted && len(need.Lacks) == 0
}

// rowCounts sums rows' counts by template.
func rowCounts(rows []WarehouseRow) map[int32]int64 {
	out := make(map[int32]int64)
	for _, r := range rows {
		out[r.TemplateID] += int64(r.Count)
	}
	return out
}

// projectForClan reports whether the project goes to the clan warehouse
// (section 7.4, "Warehouse"): the bot is a clan member with a clan crafter
// on the board (memberActive) and its stock, with what its clan deposits
// moved so far (clanMoved), covers the chain.
func (b *Brain) projectForClan() bool {
	if b.projectScroll() == 0 || !b.memberActive() {
		return false
	}
	return b.projectCovers(b.projectHeld(), rowCounts(b.projectStored()))
}

// projectHeld is the project's carried stock by template (projectCarried)
// with what the member's clan deposits moved of it (clanMoved): the stock
// a withdrawal by steps needs no more of.
func (b *Brain) projectHeld() map[int32]int64 {
	inv := rowCounts(b.projectCarried())
	for id, n := range b.proj.clanMoved {
		inv[id] += n
	}
	return inv
}

// projectClanRows are the rows the member's clan warehouse visit deposits
// for the project (memberWant): its carried stock, once the bot is a clan
// member with a clan crafter on the board (memberActive) and the carried
// stock with what earlier deposits moved (clanMoved) covers the chain
// (projectCovers), or a withdrawal by steps is under way (more, clanMoved),
// whatever surplus is left in the private warehouse; none otherwise.
func (b *Brain) projectClanRows() []WarehouseRow {
	s := &b.proj
	if b.projectScroll() == 0 || !b.memberActive() {
		return nil
	}
	rows := b.projectCarried()
	stepping := s.more || len(s.clanMoved) > 0
	if len(rows) == 0 || !stepping && !b.projectCovers(rowCounts(rows), s.clanMoved) {
		return nil
	}
	return rows
}

// queueProject queues and starts the project's private request after a
// supply trip's arrival (due), under rule "warehouse", once the shop visit
// and the preparation gate are over, no request runs or is queued ahead of
// the project's (privateQueue) and an open is due. While collecting, it
// deposits the carried stock (projectCarried), with a look first while the
// private warehouse is unknown, as many rows as the adena past the
// valuables' fees pays warehouseFee for, at most warehouseMaxRows. Once the
// stock covers the chain it withdraws it by steps (projectWithdraw) when
// the project goes to the clan (projectForClan; the member's clan visit
// then deposits it, projectClanRows), or when a known workshop lists every
// step (projectOrderable) or a board workshop of the town could register
// the scroll (handoverTarget, the hand-over); else the project waits
// complete in the warehouse and the carried stock goes back there (section
// 7.4, "Completion"). Back at a spot (arrived at it, not only claimed),
// with no project or no keeper, nothing runs.
//
// Pacing: the errand's own (rule "warehouse"): opens MinOpenGap apart, one
// request per open, links through the bypass gate; a visit's requests are
// one, and one more per step a withdrawal by steps left (more).
func (b *Brain) queueProject(now time.Time) {
	e, s := &b.wh, &b.proj
	if !s.due || e.running || e.queue.ahead(sourceProject) || b.shop.v.active() || b.preparing() ||
		!e.openDue(now) || now.Before(e.retryAt) {
		return
	}
	s.due = false
	if b.projectScroll() == 0 || b.spot.atSpot() || len(b.cfg.Travel.keepers) == 0 {
		return
	}
	req := WarehouseRequest{Anchor: b.world.Self.Position(now), Reach: b.persona.Warehouse.Reach}
	switch {
	case b.projectForClan():
		req.Withdraw = b.projectWithdraw()
		s.clanStep = len(req.Withdraw) > 0
	case b.projectWorkable(now):
		req.Withdraw = b.projectWithdraw()
		if len(req.Withdraw) == 0 {
			return
		}
	default:
		s.more = false
		req.Look = !e.private.Known
		rows := b.projectCarried()
		n := max((int64(b.carried(adenaID))-b.valuableFees())/warehouseFee, 0)
		req.Deposit = rows[:min(int64(len(rows)), n, warehouseMaxRows)]
	}
	b.startPrivate(sourceProject, req, now)
}

// projectWorkable reports whether a complete project, outside the clan
// path, goes to a workshop now: one known listing every step of its chain
// (projectOrderable), else a board workshop of the bot's town that could
// register its scroll and lists every other step (handoverTarget).
func (b *Brain) projectWorkable(now time.Time) bool {
	if b.memberActive() || !b.projectComplete() {
		return false
	}
	inv, stock := b.chainStock()
	if b.projectOrderable(inv, stock, now) {
		return true
	}
	town, ok := b.boardTown(now)
	return ok && len(b.handoverTarget(town, inv, stock, now)) > 0
}

// projectOrderable reports whether a known workshop (knownWorkshops) lists
// every step of the open project's chain planned from inventory inv and
// private warehouse stock, and they cover it (section 7.4, "Completion",
// step 1): the customer orders it there (planChain).
func (b *Brain) projectOrderable(inv, stock map[int32]int64, now time.Time) bool {
	return b.projectWorkshopOrder(b.knownWorkshops(now), inv, stock)
}

// projectWorkshopOrder reports whether one of ws lists every step of the
// open project's chain over inv and stock, which cover it.
func (b *Brain) projectWorkshopOrder(ws []knownWorkshop, inv, stock map[int32]int64) bool {
	id := b.cfg.projects.open.Recipe
	for _, w := range ws {
		if need, ok := b.chainNeed(w, id, inv, stock); ok && covered(need.Lacks) {
			return true
		}
	}
	return false
}

// covered reports whether lacks hold nothing but adena, which no craft
// takes from the stock (D19).
func covered(lacks []datapack.Ingredient) bool {
	for _, g := range lacks {
		if g.ItemID != adenaID && g.Count > 0 {
			return false
		}
	}
	return true
}

// projectWithdraw is what the chain takes from the private warehouse
// (projectNeed's Takes less what the inventory covers), plus the scroll
// when it is not carried, a stack's count split where the chain needs
// less, so a surplus stays stored, in object order, at most
// warehouseMaxRows rows. When the whole chain would put the bot in the
// half-speed band it goes by steps (section 7.4, "Completion"): the
// longest run of the chain's steps, bottom-up, whose materials keep the bot
// out of the band, which sets more; a first step too heavy alone goes as
// far as its rows keep the bot out of it.
func (b *Brain) projectWithdraw() []WarehouseRow {
	s := &b.proj
	s.more = false
	stored := b.projectStored()
	inv := b.projectHeld()
	need, ok := b.projectNeed(inv, rowCounts(stored))
	if !ok {
		return nil
	}
	want := make(map[int32]int64)
	if scroll := b.projectScroll(); inv[scroll] <= 0 {
		want[scroll] = 1
	}
	rows, _ := b.withdrawRows(stored, want, false)
	for i, sh := range b.stepShares(need, inv) {
		next := maps.Clone(want)
		for id, n := range sh.take {
			next[id] += n
		}
		got, fits := b.withdrawRows(stored, next, false)
		if !fits {
			s.more = true
			if i == 0 {
				rows, _ = b.withdrawRows(stored, next, true)
			}
			break
		}
		want, rows = next, got
	}
	return rows
}

// stepShare is a chain step's share of what the chain takes from the
// private warehouse (take), and short when the inventory, the earlier
// steps' products and take do not cover its materials (a lack of the plan).
type stepShare struct {
	take  map[int32]int64
	short bool
}

// stepShares are need's steps' shares, bottom-up, of what the chain takes
// from the private warehouse: need's Takes less what inventory inv covers,
// the carried stock and the earlier steps' products used first. Adena is no
// step's share (D19).
func (b *Brain) stepShares(need craftplan.Need, inv map[int32]int64) []stepShare {
	left := make(map[int32]int64)
	for _, t := range need.Takes {
		left[t.ItemID] += max(int64(t.Count)-inv[t.ItemID], 0)
	}
	recipes, have := b.cfg.Travel.recipes, maps.Clone(inv)
	steps := make([]stepShare, 0, len(need.Steps))
	for _, st := range need.Steps {
		r := recipes[st.Recipe]
		sh := stepShare{take: make(map[int32]int64)}
		for _, g := range r.Materials {
			n := int64(g.Count) * st.Times
			use := min(n, have[g.ItemID])
			have[g.ItemID] -= use
			t := max(min(n-use, left[g.ItemID]), 0)
			if t > 0 {
				left[g.ItemID] -= t
				sh.take[g.ItemID] += t
			}
			if g.ItemID != adenaID && use+t < n {
				sh.short = true
			}
		}
		have[r.Product.ItemID] += int64(max(r.Product.Count, 1)) * st.Times
		steps = append(steps, sh)
	}
	return steps
}

// withdrawRows are the stored rows that withdraw want, in object order,
// and whether they keep the bot out of the half-speed band within
// warehouseMaxRows rows; prefix cuts them at the first row that would not,
// instead.
func (b *Brain) withdrawRows(stored []WarehouseRow, want map[int32]int64, prefix bool) ([]WarehouseRow, bool) {
	self, weights := &b.world.Self, b.cfg.Travel.weights
	load, left := int64(self.Load), maps.Clone(want)
	var rows []WarehouseRow
	for _, r := range stored {
		n := min(int64(r.Count), left[r.TemplateID])
		if n <= 0 {
			continue
		}
		add := int64(weights[r.TemplateID]) * n
		if len(rows) == warehouseMaxRows || self.MaxLoad > 0 && weightBand(int32(min(load+add, 1<<31-1)), self.MaxLoad) >= slowBand {
			if prefix {
				return rows, false
			}
			return nil, false
		}
		load, left[r.TemplateID] = load+add, left[r.TemplateID]-n
		rows = append(rows, WarehouseRow{TemplateID: r.TemplateID, Count: int32(n), Object: r.Object})
	}
	return rows, true
}

// projectToClan settles the member's clan deposit that carried the
// project's stock (memberState.project, ruleMember): what it moved adds to
// what earlier deposits moved (clanMoved), and once that covers the chain
// (projectCovers, the scroll in it) it posts the M9 order for the product,
// its materials in, and ends the project, handed to the clan crafter
// (docs/crafting.md sections 3 and 7). Short of the chain with steps left
// in the private warehouse (more), the next withdrawal is due (queueProject)
// in the same visit; short with none left posts nothing: projectLost ends
// the project once the scroll is neither carried, stored nor moved.
func (b *Brain) projectToClan(moved map[int32]int64) {
	st, pb, s := &b.member, b.cfg.projects, &b.proj
	if st.project == 0 || pb == nil || pb.open.Recipe != st.project {
		return
	}
	r := b.cfg.Travel.recipes[st.project]
	keep := b.projectKeepSet()
	for id, n := range moved {
		if n > 0 && keep[id] {
			if s.clanMoved == nil {
				s.clanMoved = make(map[int32]int64)
			}
			s.clanMoved[id] += n
		}
	}
	if s.clanMoved[r.ScrollID] <= 0 && !s.more {
		return
	}
	if !b.projectCovers(map[int32]int64{}, s.clanMoved) {
		if s.more {
			s.due = true
			return
		}
		b.cfg.log.Info("recipe project deposit short of its chain: no order", "recipe", st.project, "product", r.Product.ItemID)
		return
	}
	board, clan := b.cfg.CraftBoard, b.world.Clan.ID
	if id, ok := board.Post(clan, b.world.Self.Name, r.Product.ItemID, int64(max(r.Product.Count, 1))); ok {
		board.MaterialsIn(clan, id)
	}
	b.endProject("handed to the clan crafter", false)
}
