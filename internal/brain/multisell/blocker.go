package multisell

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Why a bot whose class could get a gear exchange is not ready for one (#776, #901): the
// first condition of the chain from the persona to the visit that is not met. The home run
// of 091417a found the exchange errand never ran in 29 hours, with nothing to say which
// condition held it: the bot logs the name at INFO (note) and the dashboard counts it
// (botmetrics.Snapshot.ExchangeBlocked). The names are copies of botclient's
// (exchange_blocker.go), held equal to ExchangeBlockerNames by a test.
const (
	// blockPersona: GearPolicy.Buy or Equip is off, so the gear plan ranks no exchange.
	blockPersona = "persona_gear_off"
	// blockNoIndex: the travel map indexed no dual sword of list 1001: the datapack lacks
	// the list or the html pages that reach it.
	blockNoIndex = "no_dual_index"
	// blockCrystalsUnpriced: every row of list 1001 takes Crystal D or C the bot does not
	// carry past what its recipes take, and no store lists it, so no row is priced (no
	// price, no plan, docs/multisell.md section 3). The fleet's blocker on 091417a: no
	// merchant sells a crystal (D49), no store listed one, no bot carried one.
	blockCrystalsUnpriced = "crystals_unpriced"
	// blockPiecesUnpriced: no row is priced for want of a gear ingredient no spawned
	// merchant sells and no store lists.
	blockPiecesUnpriced = "pieces_unpriced"
	// blockRefused: the server refused every priced row of list 1001.
	blockRefused = "rows_refused"
	// blockNotPlanned: some row is priced, but the gear plan holds no dual by exchange: a
	// worn or carried weapon at least as good, one a merchant or a store sells for less, or
	// the adena short of the plan.
	blockNotPlanned = "not_in_plan"
	// blockMerchantBuy: the plan's exchange waits for the gear tier to buy its swords at
	// merchants (Wants).
	blockMerchantBuy = "swords_to_buy"
	// blockStoreGear: it waits for the market errand to buy gear ingredients from stores.
	blockStoreGear = "gear_at_stores"
	// blockStoreCrystals: it waits for the market errand to buy its crystals from stores.
	blockStoreCrystals = "crystals_at_stores"
	// blockAdena: the adena past the gear tier's floor does not pay the row's adena.
	blockAdena = "adena_short"
	// blockRest: ready, the visit's rest after the last one not over.
	blockRest = "resting"
	// blockShunned: ready, every NPC opening the list shunned.
	blockShunned = "npcs_shunned"
	// blockNoNPC: ready, no NPC opening the list in sight or spawned within Shop.Reach, or
	// the bot's leash (a party, an order) keeps it off.
	blockNoNPC = "no_npc_in_reach"
	// blockNoRow is priceExchange's answer for a row that is no exchange of the template
	// asked: never a blocker.
	blockNoRow = "no_row"
)

// blockerNames are the blockers the dashboard counts apart, in the order of the chain.
var blockerNames = []string{
	blockPersona, blockNoIndex, blockCrystalsUnpriced, blockPiecesUnpriced, blockRefused, blockNotPlanned,
	blockMerchantBuy, blockStoreGear, blockStoreCrystals, blockAdena, blockRest, blockShunned, blockNoNPC,
}

// BlockerNames are the exchange blockers a metrics registry counts, a copy of
// botclient.ExchangeBlockerNames.
func BlockerNames() []string { return slices.Clone(blockerNames) }

const (
	// blockEvery is how often note repeats an unchanged blocker at INFO, and counts it
	// again; in between it logs at DEBUG.
	blockEvery = 10 * time.Minute
	// blockCheck is how often note walks the chain: it reads the gear plan, which the keep
	// set's reads cache.
	blockCheck = time.Minute
)

// block is what note last found. The brain goroutine owns it.
type block struct {
	// why is the blocker last logged at INFO, at when.
	why  string
	when time.Time
	// checkAt is when the chain is walked next.
	checkAt time.Time
}

// blocker is the first condition keeping the exchange errand from starting for a bot whose
// class wields duals (list 1001 is its exchange), in the order startExchange and its inputs
// read them; "" for a bot no exchange serves, or none in its way (a visit is due or going
// on). It changes nothing.
func (m *Multisell) blocker(now time.Time) string {
	tm := m.travel()
	if tm == nil || !slices.Contains(m.class().Weapons, botclient.KindDual) {
		return ""
	}
	switch p := &m.d.Persona.Gear; {
	case !p.Buy || !p.Equip:
		return blockPersona
	case len(tm.DualGear()) == 0:
		return blockNoIndex
	}
	o, ok := m.Planned()
	if !ok {
		return m.unplannedBlocker()
	}
	switch {
	case len(o.Buy) > 0:
		return blockMerchantBuy
	case len(o.Store) > 0:
		return blockStoreGear
	case o.Short != [2]int64{}:
		return blockStoreCrystals
	case o.Spend > 0 && o.Spend > m.left():
		return blockAdena
	}
	r := &m.ex
	if now.Before(r.restUntil) {
		return blockRest
	}
	npcs := m.exchangeNPCs(&o, now)
	if len(npcs) == 0 {
		return blockShunned
	}
	if _, ok := m.d.Visitor.Pick(npcs, m.d.Persona.Shop.Reach, now); !ok {
		return blockNoNPC
	}
	return ""
}

// unplannedBlocker is blocker's answer when the gear plan holds no exchange: why no row of
// list 1001 is priced, the nearest to a price first (a row missing only crystals over one
// missing a piece), else that the plan has a priced row it does not take.
func (m *Multisell) unplannedBlocker() string {
	tm := m.travel()
	why, priced, refused := "", false, false
	for _, id := range tm.DualGear() {
		for _, src := range tm.MultisellSources(id) {
			if src.ListName() != botclient.DualList {
				continue
			}
			if m.ex.refused[src] {
				refused = true
				continue
			}
			switch _, w := m.priceExchange(id, src); w {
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

// note logs why no exchange visit started and counts it, for the bots of a class that
// wields duals (blocker): at INFO when the blocker changed or blockEvery passed since the
// last INFO line, else at DEBUG; the dashboard counts each INFO line, so a bot is counted
// once per window and never per tick. It walks the chain once per blockCheck.
func (m *Multisell) note(now time.Time) {
	n := &m.ex.block
	if now.Before(n.checkAt) {
		return
	}
	n.checkAt = now.Add(blockCheck)
	why := m.blocker(now)
	if why == "" || m.d.Log == nil {
		return
	}
	s := &m.d.World.Self
	args := []any{"blocker", why, "character", s.Name, "char_level", s.Level, "class", s.ClassID, "adena", m.carried(adenaID)}
	if why != n.why || now.Sub(n.when) >= blockEvery {
		n.why, n.when = why, now
		m.d.Log.Info("exchange: not ready", args...)
		m.d.Metrics.ExchangeBlocked(why)
		return
	}
	m.d.Log.Debug("exchange: not ready", args...)
}

// exchangeDone logs the exchange the server confirmed: the template the row made.
func (m *Multisell) exchangeDone() {
	if m.d.Log == nil {
		return
	}
	s := &m.d.World.Self
	o := &m.ex.offer
	m.d.Log.Info("exchange: traded", "item", o.Item, "list", o.Src.ListName(), "character", s.Name, "char_level", s.Level)
}

// rentalDone logs the shadow rental the server confirmed.
func (m *Multisell) rentalDone() {
	if m.d.Log == nil {
		return
	}
	s := &m.d.World.Self
	o := &m.rent.offer
	m.d.Log.Info("shadow: rented", "item", o.item, "list", o.src.ListName(), "character", s.Name, "char_level", s.Level)
}
