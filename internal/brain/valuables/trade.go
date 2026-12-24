package valuables

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

const (
	// tradeRequestTimeout is how long the server keeps a trade request answerable (the request
	// book's RequestTimeout, 15 s).
	tradeRequestTimeout = botclient.TradeRequestTimeout
	// inviteArrive is how near the whisperer it asks for a trade the bot walks first
	// (docs/valuables/trades.md "Asking for a trade"): inside the trade range less its margin, so
	// the trade's confirm needs no second walk.
	inviteArrive = botclient.TradeInviteArrive
	// inviteAreaMargin keeps an asked whisperer inside the round's area: within RoundReach less it
	// of the round's anchor.
	inviteAreaMargin = 100
)

// TradeOffer and TradeItem are botclient's, named here for the signatures.
type (
	TradeOffer = botclient.TradeOffer
	TradeItem  = botclient.TradeItem
)

// unit is the price of one unit of entry k to partner: the agreed price, else the partner's current
// price, else the entry's ask; 0 with no entry.
func (v *Valuables) unit(partner int32, k Key) int64 {
	book := v.d.Book
	if d, ok := book.Talk().Deals()[botclient.NewWhisperDeal(partner, k)]; ok {
		return d.Current()
	}
	if e := book.Entry(k); e != nil {
		return e.Ask()
	}
	return 0
}

// Unit is the price of one unit of the valuable row offer to partner (trade's ValuableUnit): the
// agreed price, else the partner's current price, else the entry's ask. Off: 0.
func (v *Valuables) Unit(partner int32, offer TradeOffer) int64 {
	if !v.on() {
		return 0
	}
	return v.unit(partner, offer.Key())
}

// AgreedDeal reports whether partner has an agreed price in the open valuables round (trade's
// AgreedDeal). Off: false.
func (v *Valuables) AgreedDeal(partner int32) bool {
	if !v.on() || !v.d.Book.Round().Open() {
		return false
	}
	for dl, d := range v.d.Book.Talk().Deals() {
		if dl.Partner() == partner && d.Agreed() {
			return true
		}
	}
	return false
}

// Settling reports whether the round has ended and its deposit waits for the pending trade requests
// (trade's RoundSettle). Off: false.
func (v *Valuables) Settling() bool { return v.on() && v.round.phase == roundSettle }

// Goods is the valuables the bot offers partner in a trade (docs/valuables/trades.md "Trades"), only
// while a round is open and the budget has some left: a row of rows for every entry the partner
// agreed a price for, else for the one it named, else for the top-scored carried one, in the order
// of their scores (as the ads order them, adEntries: no released entry). As the store lists its
// rows (release.md "Valuables budget (D34)"), each row while the budget has some left, at most
// ceil(left / unit price) of its units, its price then taken off what is left (trade's
// ValuableGoods). Off: none.
func (v *Valuables) Goods(partner int32, rows []TradeItem) []TradeOffer {
	if !v.armed() || !v.d.Book.Round().Open() {
		return nil
	}
	left := v.Left()
	if left <= 0 {
		return nil
	}
	byKey := make(map[Key]TradeItem)
	for _, row := range rows {
		if row.Count <= 0 || row.SubCategory == botclient.SubCategoryQuest {
			continue
		}
		it, ok := v.d.World.Inventory.Items[row.ObjectID]
		if !ok || !v.Valuable(it) {
			continue
		}
		k := botclient.NewValuableKey(it.TemplateID, it.Enchant)
		if _, seen := byKey[k]; !seen {
			byKey[k] = row
		}
	}
	var carried []Key
	for _, k := range v.adEntries() {
		if _, ok := byKey[k]; ok {
			carried = append(carried, k)
		}
	}
	deals := v.d.Book.Talk().Deals()
	deal := func(k Key) (botclient.WhisperPrice, bool) {
		d, ok := deals[botclient.NewWhisperDeal(partner, k)]
		return d, ok
	}
	var keys []Key
	for _, k := range carried {
		if d, ok := deal(k); ok && d.Agreed() {
			keys = append(keys, k)
		}
	}
	if keys == nil {
		if i := slices.IndexFunc(carried, func(k Key) bool { _, ok := deal(k); return ok }); i >= 0 {
			keys = carried[i : i+1]
		} else if len(carried) > 0 {
			keys = carried[:1]
		}
	}
	var offer []TradeOffer
	for _, k := range keys {
		if left <= 0 {
			break
		}
		unit := v.unit(partner, k)
		if unit <= 0 {
			continue
		}
		row := byKey[k]
		row.Count = int32(min(int64(row.Count), botclient.CeilDiv(left, unit)))
		left -= unit * int64(row.Count)
		offer = append(offer, botclient.NewValuableOffer(row, k))
	}
	return offer
}

// Done counts a trade that settled with valuables in the session's valuables budget, at the price
// the bot confirmed (the trade's sale), and a sale in the metrics per entry it sold. It runs before
// the world applies ev, which clears the trade (the kernel's handler valuableSale). Off: nothing.
func (v *Valuables) Done(ev botclient.SendTradeDone) {
	if !v.on() {
		return
	}
	if t := &v.d.World.Trade; ev.Success && t.Open() && t.Valuable() {
		v.sold += t.Sale()
		for range t.Own {
			v.d.Metrics.ValuablesSold(botmetrics.ViaTrade)
		}
	}
}

// Answered ends the round's sent trade request on its answer: a trade window opening, or a refusal;
// the same answer ends one the round's end carried over (the kernel's handler invite, after the world
// applied a SystemMessage or a TradeStart). Off: nothing.
func (v *Valuables) Answered(ev botclient.Event) {
	if !v.on() {
		return
	}
	r := v.d.Book.Round()
	sent := r.Invite().Sent()
	if sent.IsZero() && v.round.request.IsZero() {
		return
	}
	switch e := ev.(type) {
	case botclient.TradeStart:
	case botclient.SystemMessage:
		if !botclient.TradeRequestRefused(e.ID) {
			return
		}
	default:
		return
	}
	if !sent.IsZero() {
		r.SetInvite(botclient.ValuableInvite{})
	}
	v.round.request = time.Time{}
}

// InviteSent records the round's trade request to partner sent at now (trade's InviteSent). Off:
// nothing.
func (v *Valuables) InviteSent(partner int32, now time.Time) {
	if !v.on() {
		return
	}
	r := v.d.Book.Round()
	if iv := r.Invite(); iv.Partner() == partner {
		r.SetInvite(iv.WithSent(now))
	}
}

// roundEnd is the open round's end as it stands: RoundWait after its first ad line, Grace later once
// the end was put off (roundOver); none before that line.
func (v *Valuables) roundEnd() (time.Time, bool) {
	r, p := v.d.Book.Round(), v.policy()
	if r.Ads() == 0 {
		return time.Time{}, false
	}
	end := r.First().Add(p.RoundWait)
	if r.Extended() {
		end = end.Add(p.Grace)
	}
	return end, true
}

// inviteGate reports whether the round may set out to ask a whisperer, or send the request, at now
// (docs/valuables/trades.md "Asking for a trade"): the round said its first line and ends more than
// the trade request timeout later, the store is neither open nor opening, no warehouse errand runs
// (the round's private request), the bot is out of combat with no trade open or trade request
// awaiting its answer, and it carries a valuable the budget lets it offer.
func (v *Valuables) inviteGate(now time.Time) bool {
	w := v.d.World
	end, ok := v.roundEnd()
	return ok && now.Before(end.Add(-tradeRequestTimeout)) &&
		!v.storeActive() && w.Self.StoreType == 0 && !v.d.Warehouse.Running() &&
		!w.Self.InCombat && !w.Trade.Open() && !w.Prompts.Trade.Pending(now) &&
		v.Left() > 0 && len(v.adEntries()) > 0
}

// startInvite picks the whisperer the round asks for a trade at now, the bot standing at the anchor:
// the nearest (then lowest id) partner the responder replied to this round, not asked yet, in sight
// as a player, within InviteReach of the bot and within RoundReach less inviteAreaMargin of the
// anchor. A partner outside the area gets only the whisper ("trade me"). It marks the partner asked
// whatever the request's fate and reports whether it picked one.
func (v *Valuables) startInvite(now time.Time) bool {
	r, p := v.d.Book.Round(), v.policy()
	if r.Invite().Partner() != 0 || !v.inviteGate(now) {
		return false
	}
	self := v.d.World.Self.Position(now)
	reach, area := int64(p.InviteReach), int64(p.RoundReach-inviteAreaMargin)
	var best int32
	var bestAt Point
	var bestD int64
	for partner := range v.d.Book.Talk().To() {
		o := v.d.World.Objects[partner]
		if r.Asked()[partner] || o == nil || o.Kind != botclient.KindPlayer {
			continue
		}
		at := o.Position(now)
		d := dist2(self, at)
		if d > reach*reach || dist2(r.Anchor(), at) > area*area {
			continue
		}
		if best == 0 || d < bestD || d == bestD && partner < best {
			best, bestAt, bestD = partner, at, d
		}
	}
	if best == 0 {
		return false
	}
	asked := r.Asked()
	if asked == nil {
		asked = make(map[int32]bool)
		r.SetAsked(asked)
	}
	asked[best] = true
	r.SetInvite(botclient.NewValuableInvite(best, bestAt))
	return true
}

// inviteTurn runs the round's trade request: it walks to within inviteArrive of where the partner
// stood, sends TradeRequest there and holds the turn until TradeStart, a refusal or the trade
// request timeout. A partner gone from sight, an unreachable walk or a closed gate (inviteGate)
// before the request ends it unsent. It reports false with none under way, so the walk back to the
// anchor comes next.
//
// Pacing: one TradeRequest a partner a round, at most one open, each awaited up to the trade request
// timeout (15 s, the server's RequestTimeout, trade/book.go); the server has no gate on
// TradeRequest, only the busy refusals (142, 153) and that expiry. The walk's segments are paced as
// every walk.
func (v *Valuables) inviteTurn(now time.Time) (Action, bool) {
	r := v.d.Book.Round()
	iv := r.Invite()
	switch {
	case iv.Partner() == 0:
		return Action{}, false
	case !iv.Sent().IsZero():
		if now.Sub(iv.Sent()) < tradeRequestTimeout {
			return Action{}, true
		}
		r.SetInvite(botclient.ValuableInvite{})
		return Action{}, false
	}
	if o := v.d.World.Objects[iv.Partner()]; o == nil || o.Kind != botclient.KindPlayer || !v.inviteGate(now) {
		r.SetInvite(botclient.ValuableInvite{})
		return Action{}, false
	}
	a, st := v.d.Walker.GoTo(iv.To(), inviteArrive, walk.Place, now)
	switch st {
	case walk.Walking:
		return a, true
	case walk.Arrived:
		return botclient.TradeRequestAction(iv.Partner()), true
	}
	r.SetInvite(botclient.ValuableInvite{})
	return Action{}, false
}
