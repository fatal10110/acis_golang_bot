package market

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The demand hunt (DH1, docs/demand-hunts.md): the workshops publish the recipe scrolls they
// want on the market board at a price they pay, and a bot with a scroll sale route hunts them
// at that price, its lower spots included, bounded by the units wanted, and sells what it
// finds to them. No packet of its own: the board is in memory, the sale is the scroll sale's
// hand-over (the trade's), and the hunt's walks are the spot rule's, paced by the kernel's
// frame pacer.

const (
	// demandCheck is how often a bot reads the board's wants for a find, a want claim's hold
	// and its renewal (DemandTick).
	demandCheck = 5 * time.Second
	// wantClaimTTL bounds a want claim the bot no longer renews: three times the gap it
	// renews it at (demandGap).
	wantClaimTTL = 3 * demandGap
)

// demandHunt is the bot's side of the demand hunt, owned by the brain goroutine: a workshop's
// last published wants, a hunter's want claims, cooldowns and the held counts it reads a find
// by, the items kept from the junk sale, the claims a demand party's leader holds for its
// receiver, and the leader's hunt spot's own clocks.
type demandHunt struct {
	// next is the next demand tick check; pubNext the next want publish (publishWants) and
	// pubSent what it last sent; bought the units of those wants a workshop bought since its
	// last publish, by item (ItemBought).
	next, pubNext time.Time
	pubSent       []botclient.WantPiece
	bought        map[int32]int32
	// lootWants are the items the loot takes before the rest of a corpse (LootWants):
	// the board's wants the bot hunts (DemandWants) and a workshop's own published wants,
	// refreshed by the demand tick, so a read per queued item is a map lookup.
	lootWants map[int32]bool
	// interScrolls are the scrolls of an ungraded intermediate (no gear, no grade) that a
	// workshop's want on the board names: the scroll sale's other scrolls (saleScroll, #1580),
	// refreshed by the demand tick (refreshInterScrolls) as lootWants is, since Keeps asks per
	// item.
	interScrolls map[int32]bool
	// heldSent are the recipe scrolls last reported held and heldAt when (NoteHeld, #1552).
	heldSent []int32
	heldAt   time.Time
	// partsSent are the units of the drive's parts last reported held and partsAt when
	// (noteHeldParts, #1587).
	partsSent map[int32]int32
	partsAt   time.Time
	// renewAt is when the claims are renewed next.
	renewAt time.Time
	// claims are the want claims the bot holds, by item.
	claims map[int32]demandClaim
	// cool are the wants worth nothing to the bot until a time, by item: a lower spot's hold
	// ran out (DemandSettings.Cooldown).
	cool map[int32]time.Time
	// held is the count of each wanted item the bot held at the last check: a rise is a find.
	held map[int32]int32
	// kept are the carried items DemandKept holds from the junk sale, by template: since when
	// the bot carries one (demandKeepTick).
	kept map[int32]time.Time
	// finds is what only a find brings (foundOnly, view.Finds).
	finds view.Finds
	// given are the items a monster drops or spoils (given), built on the first read.
	given map[int32]bool
	// party are the want claims a demand party's leader holds for its receiver, by item
	// (partyClaims); partyAt is when they are renewed next.
	party   map[int32]int32
	partyAt time.Time
	// huntAt is when the leader of a demand party looks for its hunt spot again, and refused
	// the hunt and why it last logged a refusal for (refuseHunt).
	huntAt     time.Time
	refused    *botclient.PartyHunt
	refusedWhy string
	// totals are the board's hunt totals as last worked out, totalPrices their price by item
	// and totalsOf what of (huntTotals); all zero for an empty board.
	totals      []huntTotal
	totalPrices map[int32]int64
	totalsOf    totalsKey
}

// huntTotal is one wanted item of the board's hunt totals (MarketView.HuntTotals) as the
// bot reads it: the highest price a buyer posted, and whether it is open to the bot, one it
// has not found and whose claims leave room for it.
type huntTotal struct {
	item  int32
	price int64
	open  bool
}

// totalsKey is what the hunt totals are made of: the version of the board's view and the
// bot's object id, whose own claims count.
type totalsKey struct {
	version uint64
	self    int32
}

// huntTotals are the board's hunt totals at now, worked out once for a version of the
// board: the demand tick asks for them twice, for its finds (wantChecks) and for the loot's
// set (DemandWants), and they cost a pass over every want, demand piece and claim of the
// board (#1613). A new slice each time they are worked out, so a caller keeps its own.
//
// For the hunters' room a workshop's want of a material is one unit, whatever its units
// (#1595): a want of 80 would let 160 bots hunt it. A part of the drive keeps its units (#1587).
func (m *Market) huntTotals(now time.Time) []huntTotal {
	v, self := m.readBoard(now), m.d.World.Self.ObjectID
	d := &m.hunt
	if key := (totalsKey{version: v.Version(), self: self}); key != d.totalsOf {
		d.totals, d.totalsOf = nil, key
		// Refilled in place, unlike totals: no caller keeps it.
		if d.totalPrices == nil {
			d.totalPrices = make(map[int32]int64)
		}
		clear(d.totalPrices)
		board, more := m.drive(), make(map[int32]int32)
		for _, w := range v.Wants() {
			if m.countable(w.Item()) && !board.HasPart(w.Item()) {
				more[w.Item()] += w.Units() - 1
			}
		}
		for item, t := range v.HuntTotals() {
			d.totals = append(d.totals, huntTotal{item: item, price: t.Price(), open: !slices.Contains(t.Found(), self) && t.RoomLess(self, more[item])})
			d.totalPrices[item] = t.Price()
		}
	}
	return d.totals
}

// bag is how many of each item template the bot carries, every stack counted (carried of
// every template at once, for a pass over the board's items).
func (m *Market) bag() map[int32]int32 {
	items := m.d.World.Inventory.Items
	out := make(map[int32]int32, len(items))
	for _, it := range items {
		out[it.TemplateID] += it.Count
	}
	return out
}

// demandClaim is a want claim the bot holds: since when, whether it holds a lower spot
// (DemandSettings.Hold bounds it), whether the bot found one, and whether a sale trip took it.
type demandClaim struct {
	since                 time.Time
	lower, found, tripped bool
}

// demandSettings are the demand hunt's settings in effect: the spot registry's, the defaults
// without one.
func (m *Market) demandSettings() botclient.DemandSettings { return view.DemandSettings(m.d.Cfg) }

// DemandTick runs the demand hunt's checks once per demandCheck: a workshop publishes its
// wants (publishWants) and notes its finds (Hooks.WorkshopFinds); a hunter reads its finds,
// ends the lower spot holds past DemandSettings.Hold and renews its claims (wantChecks); a
// demand party's leader renews the claims it holds for its receiver (partyClaims), and every
// bot notes the items it keeps from the junk sale (demandKeepTick). Nothing without a market
// board. Off: nothing.
func (m *Market) DemandTick(now time.Time) {
	if !m.on() {
		return
	}
	d := &m.hunt
	if m.registry() == nil || m.d.World.Self.ObjectID == 0 || now.Before(d.next) {
		return
	}
	d.next = now.Add(demandCheck)
	m.publishWants(now)
	if f := m.d.Hooks.WorkshopFinds; f != nil {
		f(now)
	}
	if len(d.claims) > 0 || m.scrollSaleOn() || m.itemSaleOn() {
		m.wantChecks(now)
	}
	m.partyClaims(now)
	m.noteHeldParts(now)
	m.demandKeepTick(now)
	m.refreshInterScrolls(now)
	m.refreshLootWants(now)
}

// publishWants publishes a workshop's wants to the board at now (wantPieces), computed once
// per demandGap and sent only when they changed, and logs when the first want goes past the
// load (WantPiece.Full) and when the last one fits again. The board drops them when the bot
// stops.
func (m *Market) publishWants(now time.Time) {
	d := &m.hunt
	if !m.workshops() || now.Before(d.pubNext) {
		return
	}
	d.pubNext = now.Add(demandGap)
	// The bag the wants are worked out of shows the bought units now.
	clear(d.bought)
	pieces := m.wantPieces()
	if slices.Equal(pieces, d.pubSent) {
		return
	}
	m.registry().SetWants(m.d.World.Self.ObjectID, pieces)
	if n := fullWants(pieces); (n > 0) != (fullWants(d.pubSent) > 0) {
		m.log().Info("demand: wants past the load", "full", n, "wants", len(pieces))
	}
	d.pubSent = pieces
}

// fullWants counts the wants of pieces past the workshop's load.
func fullWants(pieces []botclient.WantPiece) int {
	n := 0
	for _, w := range pieces {
		if w.Full() {
			n++
		}
	}
	return n
}

// ItemBought counts the units a workshop bought of item against its published want, at once:
// BuysUnits reads it, and a seller posts the same item again within the publish gap (#1667).
// The want stays on the board, where a seller's next post finds it, until the publish it
// brings demandCheck on, once the bag shows them, asks for what still lacks. It is the
// trade's Hooks.ItemBought. Off, or for an item it has not published: nothing.
func (m *Market) ItemBought(item, units int32, now time.Time) {
	if !m.on() {
		return
	}
	d := &m.hunt
	if !slices.ContainsFunc(d.pubSent, func(w botclient.WantPiece) bool { return w.Item() == item }) {
		return
	}
	if d.bought == nil {
		d.bought = make(map[int32]int32)
	}
	d.bought[item] += units
	d.pubNext = now.Add(demandCheck)
}

// wantPieces are a workshop's wants, by item: one of each recipe scroll it hunts
// (Hooks.HuntScrolls) at its capped worth (recipeWorth), the scroll of the intermediate its plan
// asks for (workshopBuys.chain) at the same, and one of each drop-only shortfall
// material (Hooks.HuntShortfall: no buylist names it, or only unspawned merchants' do and
// monsters give it, foundOnly) at its reference price, each price at
// most the adena past its workshop tier's floor: what it pays a seller. The part of a recipe the
// drive hunts (DriveBoard.Parts) is wanted in the units the parts of up to partPieces pieces lack
// (readyParts, #1587), and any other shortfall material in the units one craft lacks (craftLacks,
// #1595), each as many as that adena pays at its price. None when that leaves nothing.
func (m *Market) wantPieces() []botclient.WantPiece {
	t := m.travel()
	left := int64(m.carried(adenaID)) - m.floor(needs.TierWorkshop)
	if left <= 0 {
		return nil
	}
	price := make(map[int32]int64)
	add := func(id int32, v int64) {
		if v = min(v, left); v > 0 && id != 0 {
			price[id] = max(price[id], v)
		}
	}
	// A scroll is wanted only for a recipe the book still takes (#1614): none for a full page.
	shelf := m.shelf(m.now())
	// With the recipe drive on, the workshops ask for different recipes (docs/recipe-drive.md): a
	// scroll the drive manages is posted only by the workshops it assigned it to.
	board, mine := m.driveAsk(m.now())
	if f := m.d.Hooks.HuntScrolls; f != nil {
		for _, tg := range f() {
			if !shelf.Takes(tg.Recipe) {
				continue
			}
			if board.Managed(tg.Scroll) && (mine == nil || mine.Scroll != tg.Scroll) {
				continue
			}
			add(tg.Scroll, m.recipeWorth(tg))
			if mine != nil && mine.Scroll == tg.Scroll {
				mine = nil
			}
		}
	}
	if mine != nil && m.carried(mine.Scroll) == 0 && shelf.Takes(mine.Recipe) {
		add(mine.Scroll, min(mine.Worth, m.d.Persona.Spots.RecipeValueMax))
	}
	// The one intermediate recipe the plan asks for (#1580): the chain's scroll is no drive recipe,
	// so every workshop that lacks the intermediate of a gear recipe it knows may post it.
	// Not once the recipe is in the book: the plan that asked for it is a plan old (#1580).
	if w := m.buys.chain; w.Item != 0 && m.carried(w.Item) == 0 && !m.d.World.Recipes.Has(m.buys.chainRecipe) && shelf.Takes(m.buys.chainRecipe) {
		add(w.Item, w.Most)
	}
	// units are the parts' and the materials' units, by item: the rest is one unit.
	units := make(map[int32]int32)
	wantable := func(id int32) bool { return m.hunt.finds.Hunted(t, id) }
	if f := m.d.Hooks.HuntShortfall; f != nil {
		// A part of the drive is wanted only for a piece the craft step makes with it (readyParts,
		// #1575): a part nobody can craft with is worth no hunt. The parts come from the plan itself,
		// not from the hook's shortfall: that one plans a single craft (Spots.HuntShortfall), so the
		// stock that holds one piece's parts has dropped the part from it while the next two pieces
		// still lack it (#1587).
		if board != nil && len(board.Parts) > 0 {
			for id, n := range m.readyParts(board) {
				if wantable(id) && n > 0 {
					add(id, int64(t.Prices()[id]))
					units[id] = n
				}
			}
		}
		var lacks map[int32]int32
		for id := range f() {
			if !wantable(id) || board.HasPart(id) {
				continue
			}
			if lacks == nil {
				lacks = m.craftLacks()
			}
			add(id, int64(t.Prices()[id]))
			units[id] = lacks[id]
		}
	}
	var out []botclient.WantPiece
	for _, id := range slices.Sorted(maps.Keys(price)) {
		// The units lacked, as many as the adena past the floor pays at the unit price (#1587,
		// #1595): a unit is bought at its price, so the units times it stay within
		// what the workshop can pay (a price is at most left, so one unit is always paid).
		n := int32(min(int64(max(units[id], 1)), left/price[id]))
		w := wantPiece(id, n, price[id])
		// BuysUnits' own load test: a want it would claim no unit of says so (#1719).
		w.SetFull(!m.d.Gear.LoadFits([]gear.BuyRow{{Item: id, Count: 1}}))
		out = append(out, w)
	}
	return out
}

// DemandWants are the board's wants a bot with a sale route hunts at now (docs/demand-hunts.md
// DH1, DH6), each at the highest price a buyer posted (HuntTotals: a workshop's want price, a
// customer's pays): the items it would sell (demandRoute: a scroll to a workshop, any other
// item by a customer sale) and does not carry, none it found, cools down from or demands
// itself (demands), each with room for it (wantTotal.Room). Nil with DemandSettings.Weight 0,
// for a bot with no sale route (a workshop, a clan member whose crafters keep its loot) or no
// board. It is the spots' Hooks.DemandWants, an entry of the hunt's wants. Off: none.
func (m *Market) DemandWants(now time.Time) map[int32]int64 {
	if !m.on() {
		return nil
	}
	if m.registry() == nil || !m.scrollSaleOn() && !m.itemSaleOn() || m.demandSettings().Weight <= 0 {
		return nil
	}
	d := &m.hunt
	totals, bag := m.huntTotals(now), m.bag()
	var out map[int32]int64
	for _, t := range totals {
		if t.price <= 0 || !t.open || now.Before(d.cool[t.item]) || bag[t.item] > 0 || !m.demandRoute(t.item) || m.demands(t.item) {
			continue
		}
		if out == nil {
			out = make(map[int32]int64)
		}
		out[t.item] = t.price
	}
	return out
}

// nearLevel reports whether the bot takes its demand near its level (Persona.DemandNearLevel,
// #1501): a solo bot's rule, as DemandCands is, so a demand party's hunt (DH5) stays as
// it is. Off: false.
func (m *Market) nearLevel() bool {
	return m.on() && m.d.Persona.DemandNearLevel && !m.inBotParty() && !m.leadsBotMembers()
}

// wantSources are the items of wants spot s's monsters give the bot, by template: a DROP
// category's, a SPOIL one's for a bot that spoils. A monster is a source however far under the
// bot's level it is (owner decision on #1501 and #1365, 2026-12-28).
func (m *Market) wantSources(s *datapack.Spot, wants map[int32]int64) []int32 {
	if len(wants) == 0 {
		return nil
	}
	spoils := m.d.Spots.Spoils()
	var out []int32
	for _, mob := range s.Monsters {
		for _, d := range m.travel().Drops()[mob.NPCID] {
			if _, ok := wants[d.Item()]; ok && (!d.Spoil() || spoils) && !slices.Contains(out, d.Item()) {
				out = append(out, d.Item())
			}
		}
	}
	slices.Sort(out)
	return out
}

// DemandCands are the lower spots holding a source of a want the bot hunts (DemandWants)
// whose pack it lasts against with the neighbors added as attackers (DemandFits), as spot
// candidates the claim ranks with the spots of its level for a solo bot: every bot, with
// the demand near its level or not (#1659). None for a bot in a bot party: DH5 owns a
// party's demand spot. It is the spots' Hooks.DemandCands. Off: none.
func (m *Market) DemandCands(here walk.NavPoint, now time.Time) []spots.Cand {
	if !m.on() || m.inBotParty() || m.leadsBotMembers() {
		return nil
	}
	wants := m.DemandWants(now)
	if len(wants) == 0 {
		return nil
	}
	sp := m.d.Spots
	// The sources first, which are map lookups; the fight model last. It is asked here, at
	// the claim, and by DemandHolds only of a bot that takes its demand near its level.
	return sp.CandsNear(here, now, func(s *datapack.Spot, now time.Time) bool {
		return len(m.wantSources(s, wants)) > 0 && sp.DemandFits(s, now)
	})
}

// ClaimWantsAt takes a board claim on each want whose source spot i holds (wantSources), the
// bot having just claimed it, lower for a lower spot (DemandCands), and reports whether it
// took one. A found claim a sale trip took is over first: the bot is back from it. It is the
// spots' Hooks.ClaimWantsAt. Off: false.
func (m *Market) ClaimWantsAt(i int, lower bool, now time.Time) bool {
	if !m.on() {
		return false
	}
	r, sp := m.registry(), m.d.Spots.Spot(i)
	if r == nil || sp == nil {
		return false
	}
	d, self := &m.hunt, m.d.World.Self.ObjectID
	for item, h := range d.claims {
		if h.found && h.tripped {
			m.dropWant(item)
		}
	}
	wants := m.DemandWants(now)
	took := false
	for _, item := range m.wantSources(sp, wants) {
		if !r.ClaimWant(self, item, false, wantClaimTTL, now) {
			continue
		}
		if d.claims == nil {
			d.claims = make(map[int32]demandClaim)
		}
		d.claims[item] = demandClaim{since: now, lower: lower}
		d.renewAt, took = now.Add(demandGap), true
		m.log().Info("hunt: demand spot", "spot", sp.Maker, "item", item, "price", wants[item], "lower", lower)
		m.noteScroll(item, botclient.ScrollHunted, wants[item], now)
	}
	return took
}

// DemandHolds reports whether a live want claim holds the bot's lower spot: the spots' re-pick
// passes over it until the claim's hold ends (wantChecks) or the bot finds the item. It is
// the spots' Hooks.DemandHolds. Off: false.
func (m *Market) DemandHolds() bool {
	if !m.on() {
		return false
	}
	f := m.d.Spots.Farm()
	if !f.Demand {
		return false
	}
	for _, h := range m.hunt.claims {
		if h.lower && !h.found {
			return !m.nearLevel() || m.heldNear(f.Spot)
		}
	}
	return false
}

// heldNear reports whether the lower spot i the bot holds still passes what took it
// there with the demand near its level: a monster of it that gives a hunting claim's item
// (wantSources) and the pack read as DemandCands read it (DemandReadFits). Else the re-pick,
// not the hold, moves the bot, as it would have refused the spot from where it stands.
func (m *Market) heldNear(i int) bool {
	sp := m.d.Spots.Spot(i)
	if sp == nil {
		return false
	}
	items := make(map[int32]int64)
	for item, h := range m.hunt.claims {
		if h.lower && !h.found {
			items[item] = 0
		}
	}
	return len(m.wantSources(sp, items)) > 0 && m.d.Spots.DemandReadFits(sp, m.now())
}

// ReleaseWants gives back the want claims of the hunt the bot leaves with its spot; a found
// one stays for its sale. It is the spots' Hooks.ReleaseWants. Off: nothing.
func (m *Market) ReleaseWants() {
	if !m.on() {
		return
	}
	for item, h := range m.hunt.claims {
		if !h.found {
			m.dropWant(item)
		}
	}
}

// dropWant gives back the bot's claim on the want of item.
func (m *Market) dropWant(item int32) {
	delete(m.hunt.claims, item)
	if r := m.registry(); r != nil {
		r.ReleaseWant(m.d.World.Self.ObjectID, item)
	}
}

// WantSaleOver ends the found claim on scroll, or on a customer sale's item, once its sale
// settled or failed. It is the trade's Hooks.WantSaleOver. Off: nothing.
func (m *Market) WantSaleOver(scroll int32) {
	if !m.on() {
		return
	}
	if h, ok := m.hunt.claims[scroll]; ok && h.found {
		m.dropWant(scroll)
	}
}

// wantChecks is a hunter's demand tick at now: the held count of an item it has a sale route
// for (demandRoute) and does not demand itself rising (loot, sweep, trade, a GM grant) is a
// find, its claim marked found (one taken if none) so its units count it and the finder stops
// hunting it; a found claim whose item is no longer carried ends; a lower spot's claim past
// DemandSettings.Hold ends and its want cools down for DemandSettings.Cooldown; and every
// demandGap the rest are renewed.
func (m *Market) wantChecks(now time.Time) {
	d, r, self := &m.hunt, m.registry(), m.d.World.Self.ObjectID
	set := m.demandSettings()
	held := make(map[int32]int32)
	totals, bag := m.huntTotals(now), m.bag()
	for _, t := range totals {
		item := t.item
		if !m.demandRoute(item) || m.demands(item) {
			continue
		}
		n := bag[item]
		held[item] = n
		if prev, seen := d.held[item]; !seen || n <= prev {
			continue
		}
		if h, ok := d.claims[item]; ok && h.found {
			continue
		}
		if r.ClaimWant(self, item, true, wantClaimTTL, now) {
			if d.claims == nil {
				d.claims = make(map[int32]demandClaim)
			}
			d.claims[item] = demandClaim{since: now, found: true}
			m.log().Info("hunt: demand found", "item", item, "held", n)
			m.noteScroll(item, botclient.ScrollFound, r.Ledger().HuntWorth(item), now)
		}
	}
	d.held = held
	for item, h := range d.claims {
		switch {
		case h.found && m.carried(item) <= 0:
			m.dropWant(item)
		case h.lower && !h.found && now.Sub(h.since) >= set.Hold:
			m.dropWant(item)
			if d.cool == nil {
				d.cool = make(map[int32]time.Time)
			}
			d.cool[item] = now.Add(set.Cooldown)
			m.log().Info("hunt: demand hold over", "item", item, "cooldown", set.Cooldown)
		}
	}
	if now.Before(d.renewAt) {
		return
	}
	d.renewAt = now.Add(demandGap)
	for item, h := range d.claims {
		if !r.ClaimWant(self, item, h.found, wantClaimTTL, now) {
			delete(d.claims, item)
		}
	}
	maps.DeleteFunc(d.cool, func(_ int32, until time.Time) bool { return !now.Before(until) })
}

// DemandFound reports whether the bot carries a scroll it found for a want no sale trip took
// yet: the supply trip's sale cause, which takes it to the workshop's town instead of waiting
// for a restock. A found-only material starts no trip, a drive part among them: monsters give
// it too often for a trip a find, so it is sold on the next trip that is due anyway (#1575). It
// is the supply trip's Hooks.DemandFound. Off: false.
func (m *Market) DemandFound() bool {
	if !m.on() {
		return false
	}
	for item, h := range m.hunt.claims {
		if h.found && !h.tripped && m.carried(item) > 0 && !m.foundOnly(item) {
			return true
		}
	}
	return false
}

// DemandTripped marks the found claims taken by the sale trip starting. It is the supply
// trip's Hooks.DemandTripped. Off: nothing.
func (m *Market) DemandTripped(time.Time) {
	if !m.on() {
		return
	}
	for item, h := range m.hunt.claims {
		if h.found {
			h.tripped = true
			m.hunt.claims[item] = h
		}
	}
}

// noteScroll tallies a hunt event of a tracked scroll and logs it, at worth adena a unit: a
// started hunt at most once a scrollLogGap for the swarm, a party formed or a find every time.
// The line says whether the bot leads a demand party and whether the event is a find.
func (m *Market) noteScroll(item int32, kind botclient.ScrollKind, worth int64, now time.Time) {
	r := m.registry()
	if r == nil || !r.ScrollTracked(item) {
		return
	}
	c, _ := r.NoteScroll(item, kind)
	if kind == botclient.ScrollHunted && !r.ScrollLogDue(item, now) {
		return
	}
	m.log().Info("hunt: scroll", "item", item, "name", c.Name, "worth", worth,
		"party", kind == botclient.ScrollParty || m.partyHunt() != nil, "found", kind == botclient.ScrollFound,
		"hunts", c.Hunts, "parties", c.Parties, "founds", c.Found)
}
