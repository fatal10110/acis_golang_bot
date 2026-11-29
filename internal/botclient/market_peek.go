package botclient

import (
	"math"
	"time"
)

// startPeek starts a peek: a market visit at the nearest sell store in
// sight whose owner is not cooling down, only to read its list into the
// listing cache (readListing), when the bot wants nothing a visit would buy
// (startMarket) yet has an Expertise grade, adena past the reserve and no
// merchant gear that beats what it wears (shopPlan), no shop visit runs
// and MarketPolicy.PeekGap has passed since the last peek. It reports
// whether it started one. A store the market board lists is not peeked
// at: its listing replaces the peek (boardListings). The visit is
// ruleMarket's: legs and clicks pass the frame pacer, at most visitClicks
// clicks; it buys what the list it reads makes a goal, and leaves the
// owner alone for Cooldown. The merchant
// plan is computed last, only with a store to peek at (#493).
func (b *Brain) startPeek(now time.Time) bool {
	p, k := &b.persona.Market, &b.listings
	if p.MaxOverReference <= 0 || p.PeekGap <= 0 || p.ListingTTL <= 0 || b.cfg.Travel == nil || b.shop.v.active() {
		return false
	}
	if g := &b.persona.Gear; !g.Buy || !g.Equip || now.Before(k.nextPeek) || b.gearGrade() < 1 {
		return false
	}
	if int64(b.carried(adenaID)) <= b.reserve() {
		return false
	}
	m := &b.market
	from := b.world.Self.Position(now)
	var best int32
	bestDist := int64(math.MaxInt64)
	for id, o := range b.world.Objects {
		if !sellsToBot(o) || m.cooled.held(id, now) {
			continue
		}
		if _, listed := b.board.listing(id, storeSell); listed {
			continue
		}
		if d := dist2(from, o.Position(now)); d < bestDist || d == bestDist && id < best {
			best, bestDist = id, d
		}
	}
	if best == 0 {
		return false
	}
	if ids, _ := b.shopPlan(); len(ids) > 0 {
		return false
	}
	m.v = npcVisit{obj: best}
	k.nextPeek = now.Add(p.PeekGap)
	b.metrics.MarketPeek()
	return true
}
