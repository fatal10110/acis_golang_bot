package botclient

import (
	"slices"
	"time"
)

// Why a bot whose class could get a gear exchange is not ready for one
// (#776, #901): the first condition of the chain from the persona to the
// visit that is not met. The home run of 091417a found the exchange errand
// never ran in 29 hours, with nothing to say which condition held it: the
// bot logs the name at INFO (exchangeNote) and the dashboard counts it
// (botmetrics.Snapshot.ExchangeBlocked).
const (
	// blockPersona: GearPolicy.Buy or Equip is off, so the gear plan ranks
	// no exchange (dualsOn).
	blockPersona = "persona_gear_off"
	// blockNoIndex: the travel map indexed no dual sword of list 1001
	// (TravelMap.dualGear): the datapack lacks the list or the html pages
	// that reach it.
	blockNoIndex = "no_dual_index"
	// blockCrystalsUnpriced: every row of list 1001 takes Crystal D or C
	// the bot does not carry past what its recipes take, and no store lists
	// it, so no row is priced (priceExchange: no price, no plan, docs/
	// multisell.md section 3). The fleet's blocker on 091417a: no
	// merchant sells a crystal (D49), no store listed one, no bot carried
	// one.
	blockCrystalsUnpriced = "crystals_unpriced"
	// blockPiecesUnpriced: no row is priced for want of a gear ingredient
	// no spawned merchant sells and no store lists.
	blockPiecesUnpriced = "pieces_unpriced"
	// blockRefused: the server refused every priced row of list 1001
	// (exchangeErrand.refused).
	blockRefused = "rows_refused"
	// blockNotPlanned: some row is priced, but the gear plan holds no
	// dual by exchange: a worn or carried weapon at least as good, one a
	// merchant or a store sells for less, or the adena short of the plan.
	blockNotPlanned = "not_in_plan"
	// blockMerchantBuy: the plan's exchange waits for the gear tier to buy
	// its swords at merchants (exchangeWants).
	blockMerchantBuy = "swords_to_buy"
	// blockStoreGear: it waits for the market errand to buy gear
	// ingredients from stores.
	blockStoreGear = "gear_at_stores"
	// blockStoreCrystals: it waits for the market errand to buy its
	// crystals from stores.
	blockStoreCrystals = "crystals_at_stores"
	// blockAdena: the adena past the gear tier's floor does not pay the
	// row's adena.
	blockAdena = "adena_short"
	// blockRest: ready, the visit's rest after the last one not over.
	blockRest = "resting"
	// blockShunned: ready, every NPC opening the list shunned.
	blockShunned = "npcs_shunned"
	// blockNoNPC: ready, no NPC opening the list in sight or spawned
	// within Shop.Reach, or the bot's leash (a party, an order) keeps it
	// off.
	blockNoNPC = "no_npc_in_reach"
	// blockNoRow is priceExchangeWhy's answer for a row that is no
	// exchange of the template asked: never a blocker.
	blockNoRow = "no_row"
)

// exchangeBlockerNames are the blockers the dashboard counts apart, in the
// order of the chain.
var exchangeBlockerNames = []string{
	blockPersona, blockNoIndex, blockCrystalsUnpriced, blockPiecesUnpriced, blockRefused, blockNotPlanned,
	blockMerchantBuy, blockStoreGear, blockStoreCrystals, blockAdena, blockRest, blockShunned, blockNoNPC,
}

// ExchangeBlockerNames are the exchange blockers a metrics registry counts
// (botmetrics.Names.ExchangeBlockers).
func ExchangeBlockerNames() []string { return slices.Clone(exchangeBlockerNames) }

const (
	// exchangeBlockEvery is how often exchangeNote repeats an unchanged
	// blocker at INFO, and counts it again; in between it logs at DEBUG.
	exchangeBlockEvery = 10 * time.Minute
	// exchangeBlockCheck is how often exchangeNote walks the chain: it
	// reads the gear plan, which the keep set's reads cache.
	exchangeBlockCheck = time.Minute
)

// exchangeBlock is what exchangeNote last found. It is owned by the brain
// goroutine.
type exchangeBlock struct {
	// why is the blocker last logged at INFO, at when.
	why  string
	when time.Time
	// checkAt is when the chain is walked next.
	checkAt time.Time
}

// exchangeBlocker is the first condition keeping the exchange errand from
// starting for a bot whose class wields duals (list 1001 is its exchange),
// in the order startExchange and its inputs read them; "" for a bot no
// exchange serves, or none in its way (a visit is due or going on). It
// changes nothing.
func (b *Brain) exchangeBlocker(now time.Time) string {
	m := b.cfg.Travel
	if m == nil || !slices.Contains(b.gearClass().Weapons, kindDual) {
		return ""
	}
	switch p := &b.persona.Gear; {
	case !p.Buy || !p.Equip:
		return blockPersona
	case len(m.dualGear) == 0:
		return blockNoIndex
	}
	o, ok := b.plannedExchange()
	if !ok {
		return b.unplannedBlocker()
	}
	switch {
	case len(o.buy) > 0:
		return blockMerchantBuy
	case len(o.store) > 0:
		return blockStoreGear
	case o.short != [2]int64{}:
		return blockStoreCrystals
	case o.spend > 0 && o.spend > int64(b.carried(adenaID))-b.floor(tierGear):
		return blockAdena
	}
	r := &b.exchange
	if now.Before(r.restUntil) {
		return blockRest
	}
	var npcs []int32
	for _, reach := range o.src.list.reach {
		if !r.shunned.held(reach.npc, now) {
			npcs = append(npcs, reach.npc)
		}
	}
	if len(npcs) == 0 {
		return blockShunned
	}
	if _, ok := b.pickVisit(npcs, b.persona.Shop.Reach, now); !ok {
		return blockNoNPC
	}
	return ""
}

// unplannedBlocker is exchangeBlocker's answer when the gear plan holds no
// exchange: why no row of list 1001 is priced, the nearest to a price first
// (a row missing only crystals over one missing a piece), else that the
// plan has a priced row it does not take.
func (b *Brain) unplannedBlocker() string {
	m := b.cfg.Travel
	why, priced, refused := "", false, false
	for _, id := range m.dualGear {
		for _, src := range m.MultisellSources(id) {
			if src.list.name != dualList {
				continue
			}
			if b.exchange.refused[src] {
				refused = true
				continue
			}
			switch _, w := b.priceExchangeWhy(id, src); w {
			case "":
				priced = true
			case blockCrystalsUnpriced:
				why = w
			case blockPiecesUnpriced:
				if why == "" {
					why = w
				}
			}
		}
	}
	switch {
	case priced:
		return blockNotPlanned
	case why != "":
		return why
	case refused:
		return blockRefused
	}
	return blockNoIndex
}

// exchangeNote logs why no exchange visit started and counts it, for the
// bots of a class that wields duals (exchangeBlocker): at INFO when the
// blocker changed or exchangeBlockEvery passed since the last INFO line,
// else at DEBUG; the dashboard counts each INFO line, so a bot is counted
// once per window and never per tick. It walks the chain once per
// exchangeBlockCheck.
func (b *Brain) exchangeNote(now time.Time) {
	n := &b.exchange.block
	if now.Before(n.checkAt) {
		return
	}
	n.checkAt = now.Add(exchangeBlockCheck)
	why := b.exchangeBlocker(now)
	if why == "" {
		return
	}
	s := &b.world.Self
	args := []any{"blocker", why, "character", s.Name, "char_level", s.Level, "class", s.ClassID, "adena", b.carried(adenaID)}
	if why != n.why || now.Sub(n.when) >= exchangeBlockEvery {
		n.why, n.when = why, now
		b.log.Info("exchange: not ready", args...)
		b.metrics.ExchangeBlocked(why)
		return
	}
	b.log.Debug("exchange: not ready", args...)
}

// exchangeDone logs the exchange the server confirmed: the template the
// row made.
func (b *Brain) exchangeDone() {
	s := &b.world.Self
	o := &b.exchange.offer
	b.log.Info("exchange: traded", "item", o.item, "list", o.src.list.name, "character", s.Name, "char_level", s.Level)
}

// rentalDone logs the shadow rental the server confirmed.
func (b *Brain) rentalDone() {
	s := &b.world.Self
	o := &b.shadow.offer
	b.log.Info("shadow: rented", "item", o.item, "list", o.src.list.name, "character", s.Name, "char_level", s.Level)
}
