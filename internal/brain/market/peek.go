package market

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// startPeek starts a peek: a market visit at the nearest sell store in sight whose owner
// is not cooling down, only to read its list into the listing cache (Listing), when the
// bot wants nothing a visit would buy (startMarket) yet has an Expertise grade, adena past
// the reserve and no merchant gear that beats what it wears (the gear's ShopPlan), no
// shop visit runs and MarketPolicy.PeekGap has passed since the last peek. It reports
// whether it started one. A store the market board lists is not peeked at: its listing
// replaces the peek (boardListings). The visit is Rule's: legs and clicks pass the frame
// pacer, at most visitClicks clicks; it buys what the list it reads makes a goal, and
// leaves the owner alone for Cooldown. The merchant plan is computed last, only with a
// store to peek at (#493).
func (m *Market) startPeek(now time.Time) bool {
	p := m.policy()
	if p.MaxOverReference <= 0 || p.PeekGap <= 0 || p.ListingTTL <= 0 || m.travel() == nil || m.d.Shop.Active() {
		return false
	}
	if g := &m.d.Persona.Gear; !g.Buy || !g.Equip || now.Before(m.nextPeek) || m.d.Gear.Grade() < 1 {
		return false
	}
	if int64(m.carried(adenaID)) <= m.reserve() {
		return false
	}
	from := m.d.World.Self.Position(now)
	var best int32
	bestDist := int64(math.MaxInt64)
	for id, o := range m.d.World.Objects {
		if !sellsToBot(o) || m.cooled.Held(id, now) {
			continue
		}
		if _, listed := m.board.Listing(id, botclient.StoreKindSell); listed {
			continue
		}
		if d := dist2(from, o.Position(now)); d < bestDist || d == bestDist && id < best {
			best, bestDist = id, d
		}
	}
	if best == 0 {
		return false
	}
	if ids, _ := m.d.Gear.ShopPlan(); len(ids) > 0 {
		return false
	}
	m.begin(best, Point{})
	m.nextPeek = now.Add(p.PeekGap)
	m.d.Metrics.MarketPeek()
	return true
}
