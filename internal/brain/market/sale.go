package market

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// startSale starts a market visit at a buy store in sight whose owner is not cooling
// down, to sell it junk (docs/crafter-market.md section 7.2), when selling is on
// (ShopPolicy.SellAt), the brain has a travel map and no shop visit runs. It reports
// whether it started one. A store the market board lists (readBoard) is visited, the
// nearest first, when one of its rows wants a junk template at a price over the
// merchant's buy-back (overBuyBack), and so is such a store the board lists out of sight
// in the town the bot stands in (townListings), walked to (walkListed) as a sell store is
// (docs/crafter-market.md 7.2), the listing replacing a peek; a store no listing names is
// peeked, the nearest first, when the bot carries junk and MarketPolicy.PeekGap has passed
// since the last peek, a peek at a sell store (startPeek) included, and restarts it. The
// visit is Rule's: legs and clicks pass the frame pacer, at most visitClicks clicks; it
// sells what the list it opens wants (saleRows) with one request and leaves the owner
// alone for Cooldown. The junk is computed last, only with a store to visit (#493). The
// step runs ahead of the shop errand, so what a store pays more for than the merchant
// never reaches the merchant. Choosing a farther town only to sell is backlog.
func (m *Market) startSale(now time.Time) bool {
	p := m.d.Persona
	if p.Shop.SellAt <= 0 || m.travel() == nil || m.d.Shop.Active() {
		return false
	}
	var stores []int32
	for id, o := range m.d.World.Objects {
		if buysFromBot(o) && !m.cooled.Held(id, now) {
			stores = append(stores, id)
		}
	}
	walks := m.townListings(now, botclient.StoreKindBuy)
	if len(stores) == 0 && len(walks) == 0 {
		return false
	}
	listed := buyRows(m.readBoard(now))
	peek := p.Market.PeekGap > 0 && !now.Before(m.nextPeek)
	from := m.d.World.Self.Position(now)
	var junk map[int32]Item
	var best, peeked int32
	var bestAt Point
	bestDist, peekDist := int64(math.MaxInt64), int64(math.MaxInt64)
	for _, id := range stores {
		d := dist2(from, m.d.World.Objects[id].Position(now))
		rows, ok := listed[id]
		switch {
		case ok:
			if junk == nil {
				junk = m.d.Shop.Junk()
			}
			if (d < bestDist || d == bestDist && id < best) && m.boardBuys(rows, junk) {
				best, bestDist = id, d
			}
		case peek && (d < peekDist || d == peekDist && id < peeked):
			peeked, peekDist = id, d
		}
	}
	for _, l := range walks {
		d := dist2(from, l.At())
		if len(l.Buy()) == 0 || m.cooled.Held(l.Owner(), now) || d > bestDist || d == bestDist && l.Owner() > best {
			continue
		}
		if junk == nil {
			junk = m.d.Shop.Junk()
		}
		if m.boardBuys(l.Buy(), junk) {
			best, bestAt, bestDist = l.Owner(), l.At(), d
		}
	}
	if best == 0 && peeked != 0 {
		if junk == nil {
			junk = m.d.Shop.Junk()
		}
		if len(junk) == 0 {
			return false
		}
		best = peeked
		m.nextPeek = now.Add(p.Market.PeekGap)
	}
	if best == 0 {
		return false
	}
	m.begin(best, bestAt)
	m.v.buyer = true
	return true
}

// buyRows are the rows of the buy store listings of v, by owner (the present
// MarketView.BuyRows, which stays with the board's view).
func buyRows(v *botclient.MarketView) map[int32][]botclient.MarketBuyRow {
	return v.BuyRows()
}

// boardBuys reports whether a buy store listing rows still wants a template of junk at a
// price over the merchant's buy-back, priced at the travel map's reference price: a
// template it holds no price for is left to the list a click opens.
func (m *Market) boardBuys(rows []botclient.MarketBuyRow, junk map[int32]Item) bool {
	for _, r := range rows {
		if r.Wanted() < 1 {
			continue
		}
		ref, ok := m.travel().Prices()[r.Item()]
		if !ok || !overBuyBack(r.Price(), ref) {
			continue
		}
		for _, it := range junk {
			if it.TemplateID == r.Item() {
				return true
			}
		}
	}
	return false
}

// overBuyBack reports whether a store paying price for an item of reference price ref pays
// more than a merchant: the merchant's buy-back is half the reference price. A store
// paying nothing pays no more.
func overBuyBack(price, ref int32) bool {
	return price > 0 && price > ref/2
}

// saleRows is the sale to buy store window l (RequestPrivateStoreSell), maxRows rows at
// most: per row, the junk stack the server filled it with (its object id, template and
// enchant as listed: a row holding none is skipped), at the row's price exactly and only
// over the merchant's buy-back (the row's reference price), as many as the row offers, the
// stack still holds and the store still wants at the first row of its item, enchant and
// price (the row the server counts), never more than the int32 total the server takes. The
// server refuses the whole sale for any row off its list (privatestore.Store.Sell), so
// object ids and prices come only from l. A kept item is not junk and is never sold.
func (m *Market) saleRows(l botclient.PrivateStoreListBuy) []botwire.SaleRow {
	type wantKey struct {
		item    int32
		enchant uint16
		price   int32
	}
	junk := m.d.Shop.Junk()
	// left is what the store still wants per (item, enchant, price): the server counts
	// every sale row against the first buy row of that key (privatestore.Store.Sell,
	// buyRowLocked), so a later duplicate row's own Wanted does not count.
	left := make(map[wantKey]int64)
	used := make(map[int32]int64)
	var total int64
	var rows []botwire.SaleRow
	for _, it := range l.Items {
		j, ok := junk[it.ObjectID]
		if it.ObjectID < 1 || !ok || j.TemplateID != it.TemplateID || j.Enchant != it.Enchant || !overBuyBack(it.Price, it.ReferencePrice) {
			continue
		}
		key := wantKey{it.TemplateID, it.Enchant, it.Price}
		want, seen := left[key]
		if !seen {
			want = int64(it.Wanted)
			left[key] = want
		}
		n := min(int64(it.Count), int64(j.Count)-used[it.ObjectID], want, (math.MaxInt32-total)/int64(it.Price))
		if n < 1 {
			continue
		}
		left[key] -= n
		used[it.ObjectID] += n
		total += n * int64(it.Price)
		rows = append(rows, botwire.SaleRow{Object: it.ObjectID, TemplateID: it.TemplateID, Enchant: it.Enchant, Count: int32(n), Price: it.Price})
		if len(rows) == maxRows {
			break
		}
	}
	return rows
}
