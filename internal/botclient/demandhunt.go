package botclient

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The demand hunt (DH1, docs/demand-hunts.md): the workshops publish the
// recipe scrolls they want on the market board at a price they pay, and a
// bot with a scroll sale route hunts them at that price, its lower spots
// included, bounded by the units wanted, and sells what it finds to them.
// No packet of its own: the board is in memory, the sale is the scroll
// sale's hand-over (scrollsale.go).

const (
	// demandCheck is how often a bot reads the board's wants for a find,
	// a want claim's hold and its renewal (demandTick).
	demandCheck = 5 * time.Second
	// wantClaimTTL bounds a want claim the bot no longer renews
	// (claimWant): three times the gap it renews it at (demandGap).
	wantClaimTTL = 3 * demandGap
	// DemandWeightMax is the highest demand weight (-demand-weight).
	DemandWeightMax = 100
	// DemandSpanMax is the longest demand hold or cooldown, a week: the
	// panel's bound too (botregistry demand_hold, demand_cooldown).
	DemandSpanMax = 7 * 24 * time.Hour
)

// DemandSettings are the demand hunt's shared settings (-demand-weight,
// -demand-hold, -demand-cooldown, -demand-keep; SpotRegistry.SetDemand): a
// want's worth to a hunter is its price times Weight, 0 turning the hunt
// off; a want claim on a lower spot holds the bot there Hold at most, then
// the want is worth nothing to it for Cooldown. A carried item a buyer
// posts more for than a merchant pays is kept from the junk sale Keep at
// most from its loot (DH6, demandKept), 0 keeping none. Persona-like
// defaults (D6): the exp a demand hunt costs is bounded by them, not priced
// (D59).
type DemandSettings struct {
	Weight               float64
	Hold, Cooldown, Keep time.Duration
}

// DefaultDemand is the demand hunt's default: weight 1, an hour's hold, an
// hour's cooldown, two hours' keep.
func DefaultDemand() DemandSettings {
	return DemandSettings{Weight: 1, Hold: time.Hour, Cooldown: time.Hour, Keep: 2 * time.Hour}
}

// Check refuses a weight outside [0, DemandWeightMax] (NaN included), a
// hold under a minute, a cooldown or a keep below 0, any over DemandSpanMax
// or not in whole minutes: the panel keeps them in minutes.
func (d DemandSettings) Check() error {
	if err := CheckDemandWeight(d.Weight); err != nil {
		return err
	}
	for _, s := range []struct {
		name     string
		v, least time.Duration
	}{{"hold", d.Hold, time.Minute}, {"cooldown", d.Cooldown, 0}, {"keep", d.Keep, 0}} {
		if s.v < s.least || s.v > DemandSpanMax || s.v%time.Minute != 0 {
			return fmt.Errorf("demand %s %v: want whole minutes, %v to %v", s.name, s.v, s.least, DemandSpanMax)
		}
	}
	return nil
}

// CheckDemandWeight refuses a demand weight outside [0, DemandWeightMax],
// NaN included.
func CheckDemandWeight(w float64) error {
	if !(w >= 0 && w <= DemandWeightMax) {
		return fmt.Errorf("demand weight %s: want 0 to %d", strconv.FormatFloat(w, 'g', -1, 64), DemandWeightMax)
	}
	return nil
}

// demandHunt is the bot's side of the demand hunt, owned by the brain
// goroutine: a workshop's last published wants, and a hunter's want claims,
// cooldowns and the held counts it reads a find by.
type demandHunt struct {
	// next is the next demandTick check; pubNext the next want publish
	// (publishWants) and pubSent what it last sent.
	next, pubNext time.Time
	pubSent       []WantPiece
	// renewAt is when the claims are renewed next.
	renewAt time.Time
	// claims are the want claims the bot holds, by item.
	claims map[int32]demandClaim
	// cool are the wants worth nothing to the bot until a time, by item:
	// a lower spot's hold ran out (DemandSettings.Cooldown).
	cool map[int32]time.Time
	// held is the count of each wanted item the bot held at the last
	// check: a rise is a find.
	held map[int32]int32
	// kept are the carried items demandKept holds from the junk sale, by
	// template: since when the bot carries one (demandKeepTick).
	kept map[int32]time.Time
	// party are the want claims a demand party's leader holds for its
	// receiver, by item (partyClaims); partyAt is when they are renewed
	// next.
	party   map[int32]int32
	partyAt time.Time
	// wsHeld is the count of each tracked scroll a workshop carried at the
	// last check (workshopFinds), wsSeen set once it checked, wsHandUntil
	// the time before which a hand-over of its own may have brought one.
	wsHeld      map[int32]int32
	wsSeen      bool
	wsWhKnown   bool
	wsHandUntil time.Time
}

// demandClaim is a want claim the bot holds: since when, whether it holds a
// lower spot (DemandSettings.Hold bounds it), whether the bot found one,
// and whether a sale trip took it (demandFound).
type demandClaim struct {
	since                 time.Time
	lower, found, tripped bool
}

// demandSettings are the demand hunt's settings in effect: the spot
// registry's, the defaults without one.
func (b *Brain) demandSettings() DemandSettings {
	if r := b.cfg.Spots; r != nil {
		return r.Demand()
	}
	return DefaultDemand()
}

// demandTick runs the demand hunt's checks once per demandCheck: a
// workshop publishes its wants (publishWants); a hunter reads its finds,
// ends the lower spot holds past DemandSettings.Hold and renews its claims
// (wantChecks); a demand party's leader renews the claims it holds for its
// receiver (partyClaims), and every bot notes the items it keeps from the
// junk sale (demandKeepTick). Nothing without a market board.
func (b *Brain) demandTick(now time.Time) {
	d := &b.dem
	if b.cfg.Market == nil || b.world.Self.ObjectID == 0 || now.Before(d.next) {
		return
	}
	d.next = now.Add(demandCheck)
	b.publishWants(now)
	b.workshopFinds(now)
	if len(d.claims) > 0 || b.scrollSaleOn() || b.itemSaleOn() {
		b.wantChecks(now)
	}
	b.partyClaims(now)
	b.demandKeepTick(now)
}

// publishWants publishes a workshop's wants to the board at now
// (wantPieces), computed once per demandGap and sent only when they
// changed. The board drops them when the bot stops (StoreRegistry.leave).
func (b *Brain) publishWants(now time.Time) {
	d := &b.dem
	if !b.workshops() || now.Before(d.pubNext) {
		return
	}
	d.pubNext = now.Add(demandGap)
	pieces := b.wantPieces()
	if slices.Equal(pieces, d.pubSent) {
		return
	}
	b.cfg.Market.SetWants(b.world.Self.ObjectID, pieces)
	d.pubSent = pieces
}

// wantPieces are a workshop's wants, by item: one of each recipe scroll it
// hunts (huntScrolls) at its capped worth (recipeWorth), and one of each
// drop-only shortfall material (huntShortfall, no merchant sells it) at its
// reference price, each price at most the adena past its workshop tier's
// floor (salePays): what it pays a seller. None when that leaves nothing.
func (b *Brain) wantPieces() []WantPiece {
	m := b.cfg.Travel
	left := int64(b.carried(adenaID)) - b.floor(tierWorkshop)
	if left <= 0 {
		return nil
	}
	price := make(map[int32]int64)
	add := func(id int32, v int64) {
		if v = min(v, left); v > 0 && id != 0 {
			price[id] = max(price[id], v)
		}
	}
	for _, t := range b.huntScrolls() {
		add(t.Scroll, b.recipeWorth(t))
	}
	for id := range b.huntShortfall() {
		if _, sold := m.cheapest[id]; !sold {
			add(id, int64(m.prices[id]))
		}
	}
	var out []WantPiece
	for _, id := range slices.Sorted(maps.Keys(price)) {
		out = append(out, WantPiece{item: id, units: 1, price: price[id]})
	}
	return out
}

// demandWants are the board's wants a bot with a sale route hunts at now
// (docs/demand-hunts.md DH1, DH6), each at the highest price a buyer posted
// (huntTotals: a workshop's want price, a customer's pays): the items it
// would sell (demandRoute: a scroll to a workshop, any other item by a
// customer sale) and does not carry, none it found, cools down from or
// demands itself (demands), each with room for it (wantTotal.room). Nil
// with DemandSettings.Weight 0, for a bot with no sale route (scrollSaleOn,
// itemSaleOn: a workshop, a clan member whose crafters keep its loot) or no
// board.
func (b *Brain) demandWants(now time.Time) map[int32]int64 {
	if b.cfg.Market == nil || !b.scrollSaleOn() && !b.itemSaleOn() || b.demandSettings().Weight <= 0 {
		return nil
	}
	d, self := &b.dem, b.world.Self.ObjectID
	var out map[int32]int64
	for item, t := range b.readBoard(now).HuntTotals() {
		if t.price <= 0 || slices.Contains(t.found, self) || !t.Room(self) || now.Before(d.cool[item]) || b.carried(item) > 0 || !b.demandRoute(item) || b.demands(item) {
			continue
		}
		if out == nil {
			out = make(map[int32]int64)
		}
		out[item] = t.price
	}
	return out
}

// wantSources are the items of wants spot s's monsters give the bot, by
// template: a DROP category's, a SPOIL one's for a bot that spoils
// (spoilsKills).
func (b *Brain) wantSources(s *datapack.Spot, wants map[int32]int64) []int32 {
	if len(wants) == 0 {
		return nil
	}
	_, spoils := b.spoilsKills()
	var out []int32
	for _, mob := range s.Monsters {
		for _, d := range b.cfg.Travel.drops[mob.NPCID] {
			if _, ok := wants[d.item]; ok && (!d.spoil || spoils) && !slices.Contains(out, d.item) {
				out = append(out, d.item)
			}
		}
	}
	slices.Sort(out)
	return out
}

// demandCands are the lower spots (lowerFits: every check of the fallback
// stays) holding a source of a want the bot hunts (demandWants), as
// spotCands: claimSpot ranks them with the spots of its level for a solo
// bot. None for a bot in a bot party: DH5 owns a party's demand spot.
func (b *Brain) demandCands(here navPoint, now time.Time) []spotCand {
	if b.inBotParty() || b.leadsBotMembers() {
		return nil
	}
	wants := b.demandWants(now)
	if len(wants) == 0 {
		return nil
	}
	return b.candsWhere(here, now, func(s *datapack.Spot, now time.Time) bool {
		return b.lowerFits(s, now) && len(b.wantSources(s, wants)) > 0
	})
}

// claimWantsAt takes a board claim on each want whose source spot i holds
// (wantSources), the bot having just claimed it, lower for a lower spot
// (demandCands), and reports whether it took one. A found claim a sale trip
// took is over first: the bot is back from it.
func (b *Brain) claimWantsAt(i int, lower bool, now time.Time) bool {
	d, r, self := &b.dem, b.cfg.Market, b.world.Self.ObjectID
	for item, h := range d.claims {
		if h.found && h.tripped {
			b.dropWant(item)
		}
	}
	wants := b.demandWants(now)
	sp := &b.cfg.Spots.spots[i]
	took := false
	for _, item := range b.wantSources(sp, wants) {
		if !r.ClaimWant(self, item, false, wantClaimTTL, now) {
			continue
		}
		if d.claims == nil {
			d.claims = make(map[int32]demandClaim)
		}
		d.claims[item] = demandClaim{since: now, lower: lower}
		d.renewAt, took = now.Add(demandGap), true
		b.cfg.log.Info("hunt: demand spot", "spot", sp.Maker, "item", item, "price", wants[item], "lower", lower)
		b.noteScroll(item, scrollHunted, wants[item], now)
	}
	return took
}

// demandHolds reports whether a live want claim holds the bot's lower spot:
// the spotRetry re-pick passes over it (ruleSpot) until the claim's hold
// ends (wantChecks) or the bot finds the item.
func (b *Brain) demandHolds() bool {
	if !b.spot.demand {
		return false
	}
	for _, h := range b.dem.claims {
		if h.lower && !h.found {
			return true
		}
	}
	return false
}

// releaseWants gives back the want claims of the hunt the bot leaves with
// its spot (leaveSpot); a found one stays for its sale.
func (b *Brain) releaseWants() {
	b.spot.demand = false
	for item, h := range b.dem.claims {
		if !h.found {
			b.dropWant(item)
		}
	}
}

// dropWant gives back the bot's claim on the want of item.
func (b *Brain) dropWant(item int32) {
	delete(b.dem.claims, item)
	if r := b.cfg.Market; r != nil {
		r.ReleaseWant(b.world.Self.ObjectID, item)
	}
}

// wantSaleOver ends the found claim on scroll, or on a customer sale's
// item, once its sale settled or failed (dropHandover).
func (b *Brain) wantSaleOver(scroll int32) {
	if h, ok := b.dem.claims[scroll]; ok && h.found {
		b.dropWant(scroll)
	}
}

// wantChecks is a hunter's demandTick at now: the held count of an item it
// has a sale route for (demandRoute) and does not demand itself rising
// (loot, sweep, trade, a GM grant) is a find, its claim marked found
// (one taken if none) so its units count it and the finder stops hunting
// it; a found claim whose item is no longer carried ends; a lower spot's
// claim past DemandSettings.Hold ends and its want cools down for
// DemandSettings.Cooldown; and every demandGap the rest are renewed.
func (b *Brain) wantChecks(now time.Time) {
	d, r, self := &b.dem, b.cfg.Market, b.world.Self.ObjectID
	set := b.demandSettings()
	held := make(map[int32]int32)
	for item := range b.readBoard(now).HuntTotals() {
		if !b.demandRoute(item) || b.demands(item) {
			continue
		}
		n := b.carried(item)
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
			b.cfg.log.Info("hunt: demand found", "item", item, "held", n)
			b.noteScroll(item, scrollFound, r.ledgerWorth(item), now)
		}
	}
	d.held = held
	for item, h := range d.claims {
		switch {
		case h.found && b.carried(item) <= 0:
			b.dropWant(item)
		case h.lower && !h.found && now.Sub(h.since) >= set.Hold:
			b.dropWant(item)
			if d.cool == nil {
				d.cool = make(map[int32]time.Time)
			}
			d.cool[item] = now.Add(set.Cooldown)
			b.cfg.log.Info("hunt: demand hold over", "item", item, "cooldown", set.Cooldown)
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

// demandFound reports whether the bot carries a scroll it found for a want
// no sale trip took yet: the supply trip's sale cause (causeSale), which
// takes it to the workshop's town (saleTown) instead of waiting for a
// restock.
func (b *Brain) demandFound() bool {
	for item, h := range b.dem.claims {
		if h.found && !h.tripped && b.carried(item) > 0 {
			return true
		}
	}
	return false
}

// demandTripped marks the found claims taken by the sale trip starting.
func (b *Brain) demandTripped() {
	for item, h := range b.dem.claims {
		if h.found {
			h.tripped = true
			b.dem.claims[item] = h
		}
	}
}
