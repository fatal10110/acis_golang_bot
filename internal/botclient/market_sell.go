package botclient

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// buysFromBot reports whether player o runs a buy store the bot may click
// to sell to: store type buy, alive, and neither flagged nor attackable
// without force, whom the server attacks on the second click instead of
// opening its store (network/player_follow.go actOnPlayer).
func buysFromBot(o *Object) bool {
	return o != nil && o.Kind == KindPlayer && o.StoreType == storeTypeBuy && !o.Dead && !Flagged(o) && !o.Attackable
}

// startSale starts a market visit at a buy store in sight whose owner is
// not cooling down, to sell it junk (docs/crafter-market.md section 7.2),
// when selling is on (ShopPolicy.SellAt), the brain has a travel map and
// no shop visit runs. It reports whether it started one. A store the
// market board lists (readBoard) is visited, the nearest first, when one
// of its rows wants a junk template at a price over the merchant's
// buy-back (overBuyBack), and so is such a store the board lists out of
// sight in the town the bot stands in (townListings), walked to
// (walkListed) as a sell store is (docs/crafter-market.md 7.2), the
// listing replacing a peek; a store no listing names is peeked, the nearest
// first, when the bot carries junk and MarketPolicy.PeekGap has passed
// since the last peek, a peek at a sell store (startPeek) included, and
// restarts it. The visit is ruleMarket's:
// legs and clicks pass the frame pacer, at most visitClicks clicks; it
// sells what the list it opens wants (saleRows) with one request and
// leaves the owner alone for Cooldown. The junk is computed last, only with
// a store to visit (#493). The step runs ahead of the shop errand, so
// what a store pays more for than the merchant never reaches the merchant.
// Choosing a farther town only to sell is backlog.
func (b *Brain) startSale(now time.Time) bool {
	p, m, k := &b.persona, &b.market, &b.listings
	if p.Shop.SellAt <= 0 || b.cfg.Travel == nil || b.shop.v.active() {
		return false
	}
	var stores []int32
	for id, o := range b.world.Objects {
		if buysFromBot(o) && !m.cooled.held(id, now) {
			stores = append(stores, id)
		}
	}
	walks := b.townListings(now, storeBuy)
	if len(stores) == 0 && len(walks) == 0 {
		return false
	}
	listed := b.readBoard(now).BuyRows()
	peek := p.Market.PeekGap > 0 && !now.Before(k.nextPeek)
	from := b.world.Self.Position(now)
	var junk map[int32]Item
	var best, peeked int32
	var bestAt Point
	bestDist, peekDist := int64(math.MaxInt64), int64(math.MaxInt64)
	for _, id := range stores {
		d := dist2(from, b.world.Objects[id].Position(now))
		rows, ok := listed[id]
		switch {
		case ok:
			if junk == nil {
				junk = b.junk()
			}
			if (d < bestDist || d == bestDist && id < best) && b.boardBuys(rows, junk) {
				best, bestDist = id, d
			}
		case peek && (d < peekDist || d == peekDist && id < peeked):
			peeked, peekDist = id, d
		}
	}
	for _, l := range walks {
		d := dist2(from, l.at)
		if len(l.buy) == 0 || m.cooled.held(l.owner, now) || d > bestDist || d == bestDist && l.owner > best {
			continue
		}
		if junk == nil {
			junk = b.junk()
		}
		if b.boardBuys(l.buy, junk) {
			best, bestAt, bestDist = l.owner, l.at, d
		}
	}
	if best == 0 && peeked != 0 {
		if junk == nil {
			junk = b.junk()
		}
		if len(junk) == 0 {
			return false
		}
		best = peeked
		k.nextPeek = now.Add(p.Market.PeekGap)
	}
	if best == 0 {
		return false
	}
	m.v, m.buyer = npcVisit{obj: best, at: bestAt}, true
	return true
}

// readBoard is the brain's view of the market board at now, taken again
// only when the board's version moved (StoreRegistry.Snapshot; the view is
// shared with the other brains and read-only), its sell
// listings then taken into the listing cache (boardListings); empty
// without a board (Config.Market).
func (b *Brain) readBoard(now time.Time) *MarketView {
	if r := b.cfg.Market; r != nil {
		if v, ok := r.Snapshot(b.board.version, now); ok {
			b.board = v
			b.boardListings(now)
		}
	}
	return &b.board
}

// BuyRows are the rows of the buy store listings of v, by owner.
func (v *MarketView) BuyRows() map[int32][]MarketBuyRow {
	var out map[int32][]MarketBuyRow
	for _, l := range v.listings {
		if l.kind != storeBuy {
			continue
		}
		if out == nil {
			out = make(map[int32][]MarketBuyRow)
		}
		out[l.owner] = append(out[l.owner], l.buy...)
	}
	return out
}

// boardBuys reports whether a buy store listing rows still wants a
// template of junk at a price over the merchant's buy-back, priced at the
// travel map's reference price: a template it holds no price for is
// left to the list a click opens.
func (b *Brain) boardBuys(rows []MarketBuyRow, junk map[int32]Item) bool {
	for _, r := range rows {
		if r.wanted < 1 {
			continue
		}
		ref, ok := b.cfg.Travel.prices[r.item]
		if !ok || !overBuyBack(r.price, ref) {
			continue
		}
		for _, it := range junk {
			if it.TemplateID == r.item {
				return true
			}
		}
	}
	return false
}

// overBuyBack reports whether a store paying price for an item of
// reference price ref pays more than a merchant: the merchant's buy-back
// is half the reference price. A store paying nothing pays no more.
func overBuyBack(price, ref int32) bool {
	return price > 0 && price > ref/2
}

// saleRows is the sale to buy store window l (RequestPrivateStoreSell),
// shopMaxRows rows at most: per row, the junk stack the server filled it
// with (its object id, template and enchant as listed: a row holding none
// is skipped), at the row's price exactly and only over the merchant's
// buy-back (the row's reference price), as many as the row offers, the
// stack still holds and the store still wants at the first row of its
// item, enchant and price (the row the server counts), never more than
// the int32 total the server takes. The server refuses the whole sale for any row
// off its list (privatestore.Store.Sell), so object ids and prices come
// only from l. A kept item is not junk and is never sold.
func (b *Brain) saleRows(l PrivateStoreListBuy) []botwire.SaleRow {
	type wantKey struct {
		item    int32
		enchant uint16
		price   int32
	}
	junk := b.junk()
	// left is what the store still wants per (item, enchant, price): the
	// server counts every sale row against the first buy row of that key
	// (privatestore.Store.Sell, buyRowLocked), so a later duplicate row's
	// own Wanted does not count.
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
		if len(rows) == shopMaxRows {
			break
		}
	}
	return rows
}
