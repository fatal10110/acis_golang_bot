package valuables

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

type (
	// Item, Hold, Point, Row, Action and Key are botclient's, named here for the signatures.
	Item   = botclient.Item
	Hold   = botclient.Hold
	Point  = botclient.Point
	Row    = botclient.WarehouseRow
	Action = botclient.Action
	Key    = botclient.ValuableKey
)

const (
	// ErrandName is the valuables round as the kernel's list of errands names it.
	ErrandName = "valuables"
	// warehouseFee is the fee of a deposit a requested row (network/warehouse.go
	// depositFeePerItem): a second copy of the warehouse package's and botclient's.
	warehouseFee = 30
)

// The errands the checks below read by name, as the kernel's list names them
// (errandOrder).
var (
	// visits are the NPC visits the state checks of tradeReady refuse: the shop, the gatekeeper
	// trip, the Newbie Guide, the class master, the dyes and the trainer.
	visits = [...]string{"shop", "travel", "newbie", "classchange", "dyes", "train"}
	// running are the errands the look and the round start no request beside, the warehouse
	// request (the errand's own Running) and the store's (Hooks.StoreActive) apart: a market
	// visit, a gear UseItem, a crafter cycle, an enchant exchange and an unsettled clan visit.
	running = [...]string{"market", "gear", "craft", "enchant", "member"}
)

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map, the store registry, the ad board and the name markers.
	Cfg *botclient.BrainConfig
	// Book is the bot's valuables value the ledger, the round and the keeper marks live in
	// (the Bot's, which outlives the session). nil: the package is off.
	Book *botclient.Valuables
	// Walker walks the bot back to the anchor and to the whisperer a trade request asks.
	Walker *walk.Walker
	// Warehouse is the errand the look's and the round's private requests run on.
	Warehouse *warehouse.Warehouse
	// Metrics counts the lines, replies, sales and releases; nil counts none.
	Metrics *botmetrics.Bot
	// Rand draws the whisper delay and the session's store markup; nil takes the shortest delay
	// and the lowest markup.
	Rand *rand.Rand
	// Gate reports whether the chat gate lets a line out at now (the frame bucket included); nil:
	// it does.
	Gate func(now time.Time) bool
	// KeepPass is a new keep question: whether the bot keeps template id for its own use
	// (shop's KeepPass). One question's answers share one reading of what they scan the bag for,
	// so it serves one item or one loop over the bag and is dropped with it: nothing it reads may
	// change while it is used. nil: the bot keeps nothing.
	KeepPass func() func(id int32) bool
	// OwnHold is the persona's own keep hook's answer for carried item it, never the clan
	// member's hold that wraps it; nil: no hold.
	OwnHold func(it Item) Hold
	// Wears reports whether carried item it is gear the bot would wear, or keep to wear or for a
	// set: gear's Upgrade, FallsBack and KeepsForSet over the worn set; nil: never.
	Wears func(it Item) bool
	// CastPending reports whether a cast asked for waits for its answer (combat's CastPending);
	// nil: none does.
	CastPending func(now time.Time) bool
	// Followed and Assisted are whom the bot follows and assists (the orders'); nil: nobody.
	Followed, Assisted func() int32
	// LeaderCalls is set with the panel orders off: the party leader another than the bot calls it
	// away, as the store's called reads it, and Followed and Assisted are not read (D71 row 32).
	LeaderCalls bool
	// Errand reports whether the errand called name is under way (the kernel's list); nil: none
	// is.
	Errand func(name string) bool
}

// Hooks are what the package reads from features above it (docs/new-brain.md section 5), each set
// by the feature that owns it, in its own wire, and read when it is called. A nil one is that
// feature off, and its comment gives the answer then.
type Hooks struct {
	// ProjectKeeps reports whether the open recipe project keeps template id (project's
	// projectKeeps): false.
	ProjectKeeps func(id int32) bool
	// SaleWanted reports whether template id is a recipe scroll a workshop wants on the board and the
	// bot sells (project's Wanted, #1551): it is no valuable, carried or stored, so no round deposits
	// or advertises it: false.
	SaleWanted func(id int32) bool
	// StoreActive reports whether a private store is opening or open (the store's active): false.
	StoreActive func() bool
	// StorePrice is the store's price of one unit of a template of reference price ref at the
	// session's markup (storePrice), 0 for one it sells not: the package draws its own markup
	// from the persona's Store range once a session.
	StorePrice func(ref int32) int32
	// StoreListed is the price at which the open store lists entry k, a released valuable with
	// units left of its row (storeListed): none.
	StoreListed func(k Key) (int64, bool)
	// TradeReady holds the state checks a store opening and the valuables errands share (the
	// store's tradeReady, D71 row 32), which count a party leader another than the bot as a call
	// away with the panel orders off: the package's own copy of the checks.
	TradeReady func(now time.Time) bool
}

// Valuables is the valuables option of one bot, owned by the brain's goroutine.
type Valuables struct {
	d     Deps
	hooks Hooks

	// look is the session's look at the private warehouse, round this session's part of the
	// round, held the pending round's hold on the store and queue the whisper replies waiting.
	look  look
	round session
	held  storeHold
	queue queue
	// out is the reply the last Whisper decided, for WhisperSent.
	out whisperOut
	// sold is the session's valuable sales in adena, counted against the policy's Budget.
	sold int64
	// markup is the session's store markup in percent, drawn on the first floor.
	markup int
}

// New is the valuables option of the bot d describes.
func New(d Deps) *Valuables { return &Valuables{d: d} }

// Hooks are the hooks of the value, which the features above set in their own wire calls; nil on a
// nil receiver, the feature off, where there is nothing to set.
func (v *Valuables) Hooks() *Hooks {
	if v == nil {
		return nil
	}
	return &v.hooks
}

// on reports whether the value can run: a world, a persona, the configuration and the Bot's value.
func (v *Valuables) on() bool {
	return v != nil && v.d.World != nil && v.d.Persona != nil && v.d.Cfg != nil && v.d.Book != nil
}

// policy is the persona's valuables policy.
func (v *Valuables) policy() *botclient.ValuablePolicy { return &v.d.Persona.Valuables }

// travel is the travel map, nil for none.
func (v *Valuables) travel() *botclient.TravelMap { return v.d.Cfg.Travel }

// rates are the server's drop rates in effect (view.DropRates): the rarity of an item follows the
// supply they make (TravelMap.RatedValueScore, #1556), so an item the item rate floods is less rare by
// the factor.
func (v *Valuables) rates() botclient.DropRates { return view.DropRates(v.d.Cfg) }

// armed reports whether the policy is enabled and a travel map is known: what every decision of
// the option needs.
func (v *Valuables) armed() bool {
	return v.on() && v.policy().Enabled && v.travel() != nil
}

// Wire hands the Bot's value to this session's brain: its stored-units accessor reads this
// session's private status, and the warehouse errand shares its noPrivate marks, so marks survive
// a reconnect (docs/valuables/warehouse.md "Keeper marks"). A round still open from an earlier
// session is marked stale for this session's first decision to end (EndStale).
func (v *Valuables) Wire() {
	if !v.on() {
		return
	}
	v.d.Book.SetStored(v.storedValuables)
	v.d.Warehouse.AdoptNoPrivate(v.d.Book.NoPrivate())
	v.round.stale = v.d.Book.Round().Open()
}

// Ledger is the ledger's entries as kept across restarts (status's Ledger). Off: none.
func (v *Valuables) Ledger() []botclient.LedgerEntry {
	if !v.on() {
		return nil
	}
	return v.d.Book.Ledger()
}

// Held are the ledger's entries by template and enchant, none while the policy is off
// (inspect's Valuables).
func (v *Valuables) Held() []botclient.HeldValuable {
	if !v.on() || !v.policy().Enabled || len(v.d.Book.Entries()) == 0 {
		return nil
	}
	entries := v.d.Book.Entries()
	held := make([]botclient.HeldValuable, 0, len(entries))
	for k, e := range entries {
		held = append(held, botclient.HeldValuable{
			TemplateID: k.Template(), Enchant: int32(k.Enchant()), Carried: e.Carried(), Stored: e.Stored(),
			Rounds: e.Rounds(), Ask: e.Ask(), Released: e.Released(),
		})
	}
	slices.SortFunc(held, func(a, b botclient.HeldValuable) int {
		return cmp.Or(cmp.Compare(a.TemplateID, b.TemplateID), cmp.Compare(a.Enchant, b.Enchant))
	})
	return held
}

// Valuable reports whether carried item it is a valuable (docs/valuables/score.md "Valuable test",
// D31): it passes the persona's numeric test (ValuablePolicy.Valuable) and is not equipped, a quest
// item, augmented, a shadow item or sold by a counted buylist, nor kept for the bot's use (Keeps),
// by the persona's own keep hook (OwnHold), worn next or fallen back to by the gear errand, nor a
// piece of the set it buys towards. The bot's keeps, the hook and the gear errand go first; the
// clan member's hold comes after it. The zero policy finds none. Off: false.
func (v *Valuables) Valuable(it Item) bool { return v.valuable(it, v.keepsAlone) }

// valuable is Valuable with keeps for the bot's keep question.
func (v *Valuables) valuable(it Item, keeps func(id int32) bool) bool {
	if !v.valuableUnworn(it, keeps) {
		return false
	}
	return v.d.Wears == nil || !v.d.Wears(it)
}

// ValuableUnworn is the valuable test but its gear errand part: what the bot's keeps and the
// persona's own keep hook leave of it. The kept gear plan keys it (clan's Hooks.ValuableUnworn).
// Off: false.
func (v *Valuables) ValuableUnworn(it Item) bool { return v.valuableUnworn(it, v.keepsAlone) }

// valuableUnworn is ValuableUnworn with keeps for the bot's keep question, nil for a bot that
// keeps nothing.
func (v *Valuables) valuableUnworn(it Item, keeps func(id int32) bool) bool {
	if !v.on() {
		return false
	}
	if it.Equipped || it.SubCategory == botclient.SubCategoryQuest || it.Augmentation != 0 || !v.template(it.TemplateID, it.Enchant) {
		return false
	}
	if keeps != nil && keeps(it.TemplateID) || v.saleWanted(it.TemplateID) {
		return false
	}
	return v.d.OwnHold == nil || !v.d.OwnHold(it).Keep
}

// keepPass is a new keep question (Deps.KeepPass), nil for a bot that keeps nothing. A loop
// over the bag takes one for all its items, in a local: the question may ask the gear plan,
// which asks Fees back, and that loop takes its own.
func (v *Valuables) keepPass() func(id int32) bool {
	if v.d.KeepPass == nil {
		return nil
	}
	return v.d.KeepPass()
}

// keepsAlone is the keep question of one item asked alone, with a pass of its own.
func (v *Valuables) keepsAlone(id int32) bool {
	keeps := v.keepPass()
	return keeps != nil && keeps(id)
}

// template reports whether template at enchant passes the parts of the valuable test that read
// neither the bot's carry nor the unit's own classes: the persona's numeric test, not a shadow
// item, not a dye and not sold by a counted buylist. The zero policy passes none. A dye is a supply
// of the dye errand: the keep test asks the dye plan about it, and the plan's budget asks the
// valuables back (Fees), so a dye that passed would recurse without end (#622).
func (v *Valuables) template(id int32, enchant uint16) bool {
	m, p := v.travel(), v.policy()
	if m == nil || !p.Enabled || m.Shadows()[id] || m.Dyes()[id] {
		return false
	}
	if _, shopSells := m.Cheapest()[id]; shopSells {
		return false
	}
	return p.Valuable(m.RatedValueScore(v.rates(), *p, id, int(enchant)))
}

// row reports whether private warehouse row r passes the warehouse row test (docs/valuables/
// ledger.md "Stored rows with no entry"): the valuable test at the row's enchant without the carry
// checks, which decide what the bot wants to carry, not what it stored.
func (v *Valuables) row(r botclient.WarehouseItem) bool {
	return r.SubCategory != botclient.SubCategoryQuest && r.Augmentation == 0 && !v.projectKeeps(r.TemplateID) && !v.saleWanted(r.TemplateID) && v.template(r.TemplateID, r.Enchant)
}

func (v *Valuables) saleWanted(id int32) bool {
	f := v.hooks.SaleWanted
	return f != nil && f(id)
}

func (v *Valuables) projectKeeps(id int32) bool {
	f := v.hooks.ProjectKeeps
	return f != nil && f(id)
}

// carriedValuables are the units of every valuable the bot carries, by entry key, their objects in
// object order.
func (v *Valuables) carriedValuables() map[Key]botclient.CarriedUnits {
	type units struct {
		count   int64
		objects []int32
	}
	acc := make(map[Key]*units)
	keeps := v.keepPass()
	for _, it := range v.d.World.Inventory.Items {
		if !v.valuable(it, keeps) {
			continue
		}
		k := botclient.NewValuableKey(it.TemplateID, it.Enchant)
		u := acc[k]
		if u == nil {
			u = new(units)
			acc[k] = u
		}
		u.count += int64(it.Count)
		u.objects = append(u.objects, it.ObjectID)
	}
	out := make(map[Key]botclient.CarriedUnits, len(acc))
	for k, u := range acc {
		slices.Sort(u.objects)
		out[k] = botclient.NewCarriedUnits(u.count, u.objects)
	}
	return out
}

// storedValuables are the units of every valuable the private warehouse holds, by entry key, from
// the private status's rows that pass the warehouse row test, and whether the status is known.
func (v *Valuables) storedValuables() (map[Key]int64, bool) {
	st := v.d.Warehouse.Private()
	if !st.Known {
		return nil, false
	}
	out := make(map[Key]int64)
	for _, r := range st.Contents {
		if r.Count > 0 && v.row(r) {
			out[botclient.NewValuableKey(r.TemplateID, r.Enchant)] += int64(r.Count)
		}
	}
	return out, true
}

// Sync derives the ledger's units on each decision of a persona whose ValuablePolicy is enabled,
// and sets the held valuables gauge from it (the kernel's call syncValuables). Off: nothing.
func (v *Valuables) Sync(now time.Time) {
	if !v.armed() {
		return
	}
	v.d.Book.Sync(v.carriedValuables(), v.firstAsk, now)
	v.d.Metrics.ValuablesHeld(v.d.Book.HeldUnits())
}

// firstAsk is the first ask of one unit of entry k (docs/valuables/whispers.md "Prices", D32): the
// reference price times min(MaxAsk, 100 + AskPerRarity × R) percent, plus the enchant scrolls at
// their reference price, never below the floor.
func (v *Valuables) firstAsk(k Key) int64 {
	p := v.policy()
	sc := v.travel().RatedValueScore(v.rates(), *p, k.Template(), int(k.Enchant()))
	pct := min(p.MaxAsk, 100+p.AskPerRarity*sc.R())
	ask := int64(math.Ceil(float64(sc.Ref())*pct/100)) + int64(sc.W()) - int64(sc.Ref())
	return max(ask, v.floor(k))
}

// floor is the least price of one unit of entry k (D32): its worth W times FloorPct percent or the
// store's price of the bare template, whichever is higher.
func (v *Valuables) floor(k Key) int64 {
	p := v.policy()
	sc := v.travel().RatedValueScore(v.rates(), *p, k.Template(), int(k.Enchant()))
	return max(int64(math.Ceil(sc.W()*float64(p.FloorPct)/100)), int64(v.storePrice(sc.Ref())))
}

// storePrice is the store's price of one unit of a template of reference price ref: the store's
// own while it is on (Hooks.StorePrice), else at the session's markup, drawn once from the
// persona's Store range.
func (v *Valuables) storePrice(ref int32) int32 {
	if f := v.hooks.StorePrice; f != nil {
		return f(ref)
	}
	if v.markup == 0 {
		p := &v.d.Persona.Store
		lo, hi := max(p.MinMarkup, 1), max(p.MaxMarkup, p.MinMarkup, 1)
		v.markup = lo
		if v.d.Rand != nil {
			v.markup += v.d.Rand.IntN(hi - lo + 1)
		}
	}
	return markupPrice(ref, v.markup)
}

// markupPrice is markup percent of the NPC buy-back price of reference price ref (half of it),
// under ref; 0 sells it not (the store's markupPrice).
func markupPrice(ref int32, markup int) int32 {
	price := int64(ref/2) * int64(markup) / 100
	if price <= 0 || price >= int64(ref) {
		return 0
	}
	return int32(price)
}

// Fees is the deposit fees a merchant's shop visits never spend (docs/valuables/warehouse.md "Fees
// and slots"): warehouseFee a row for the larger of HoldRows and the rows its carried valuables
// take, the released ones only once the valuables budget is spent (the off-round deposit then takes
// them); none with the policy disabled (shop's and warehouse's ValuableFees). Off: 0.
func (v *Valuables) Fees() int64 {
	if !v.armed() {
		return 0
	}
	rows := v.keptRows()
	if v.Left() <= 0 {
		rows = v.carriedRows()
	}
	return int64(warehouseFee) * int64(max(v.policy().HoldRows, len(rows)))
}

// Left is what the session's valuables budget has left (docs/valuables/release.md "Valuables
// budget (D34)"). Off: 0.
func (v *Valuables) Left() int64 {
	if !v.on() {
		return 0
	}
	return v.policy().Budget - v.sold
}

// Sold is the session's valuable sales in adena, counted against the budget (the store counts the
// units its rows sold, countSold). Off: 0.
func (v *Valuables) Sold() int64 {
	if v == nil {
		return 0
	}
	return v.sold
}

// AddSold counts n adena of valuable sales in the session's budget. Off: nothing.
func (v *Valuables) AddSold(n int64) {
	if v != nil {
		v.sold += n
	}
}

// Released reports whether carried item it is a valuable of an entry the cap released to the store
// (the store's releasedValuable). Off: false.
func (v *Valuables) Released(it Item) bool {
	if !v.armed() {
		return false
	}
	return v.d.Book.Released(botclient.NewValuableKey(it.TemplateID, it.Enchant)) && v.Valuable(it)
}

// byScore are the entries keep keeps, by score V (then template and enchant), highest first.
func (v *Valuables) byScore(keep func(*botclient.ValuableEntry) bool) []Key {
	m, p := v.travel(), *v.policy()
	type scored struct {
		k Key
		v float64
	}
	var es []scored
	for k, e := range v.d.Book.Entries() {
		if keep(e) {
			es = append(es, scored{k, m.RatedValueScore(v.rates(), p, k.Template(), int(k.Enchant())).V()})
		}
	}
	slices.SortFunc(es, func(x, y scored) int {
		return cmp.Or(cmp.Compare(y.v, x.v), cmp.Compare(x.k.Template(), y.k.Template()), cmp.Compare(x.k.Enchant(), y.k.Enchant()))
	})
	keys := make([]Key, len(es))
	for i, e := range es {
		keys[i] = e.k
	}
	return keys
}

// ByScore are the entries keep keeps, by score V, highest first (the store's rows read the released
// ones). Off: none.
func (v *Valuables) ByScore(keep func(*botclient.ValuableEntry) bool) []Key {
	if !v.armed() {
		return nil
	}
	return v.byScore(keep)
}

// Floor is the least price of one unit of entry k (the store's valuableFloor). Off: 0.
func (v *Valuables) Floor(k Key) int64 {
	if !v.armed() {
		return 0
	}
	return v.floor(k)
}

func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
