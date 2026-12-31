package shop

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// The refusals of a buy (#1727). The server answers a purchase refused for its
// quantity, weight, slots or adena with a system message and no item list
// (network/merchant.go requestBuyItem); every other refusal of a buy, and every
// refusal of a sale, is silent.

// System messages that refuse a buy (serverpackets/systemmessage.go).
const (
	msgSlotsFull        = 129
	msgNotEnoughAdena   = 279
	msgWeightLimit      = 422
	msgQuantityExceeded = 1036
)

var buyRefusals = []int32{msgSlotsFull, msgNotEnoughAdena, msgWeightLimit, msgQuantityExceeded}

// refusedMax is the longest hold after refusals in a row; the first holds for
// retryGap, so it asks again when the next visit would, and no sooner at another
// merchant, and each next one holds twice as long as the one before.
const refusedMax = time.Hour

// hold is the back-off after refusals in a row of one item's buy, or of a sale.
type hold struct {
	until time.Time
	fails int
}

func (h hold) held(now time.Time) bool { return now.Before(h.until) }

// next is h after one more refusal at now.
func (h hold) next(now time.Time) hold {
	h.fails++
	h.until = now.Add(min(retryGap<<min(h.fails-1, 6), refusedMax))
	return h
}

// Refused ends the buy the visit waits for when the server's system message id
// refuses it, rather than after replyTimeout. Any other message, and any one with
// no buy waited for, is none of the shop's. Off: nothing.
func (s *Shop) Refused(id int32, now time.Time) {
	if !s.Active() || s.vis.step != stepBuying || !slices.Contains(buyRefusals, id) {
		return
	}
	s.at = now
	s.failed(now, errand.ReasonRefused, id)
}

// failed gives up the request or link the visit waits for, refused by message msg
// (0: unanswered): that part of the visit is not tried again, the items of a buy
// and the sales after a sale are held (hold), and the merchant is talked to anew.
func (s *Shop) failed(now time.Time, why errand.Reason, msg int32) {
	vs := &s.vis
	v := &vs.v
	at, kind, items := errand.StepRequest, "", []int32(nil)
	switch vs.step {
	case stepAskSell:
		at, vs.sell = errand.StepLink, false
	case stepSelling:
		kind, vs.sell = "sell", false
		s.sale = s.sale.next(now)
		for _, r := range vs.sale {
			items = append(items, r.Item)
		}
	case stepAskBuy:
		at = errand.StepLink
		vs.dropList()
	case stepBuying:
		kind = "buy"
		if s.refused == nil {
			s.refused = make(map[int32]hold)
		}
		for _, r := range vs.buy {
			// A piece is a row a unit: one refusal holds it once.
			if !slices.Contains(items, r.Item) {
				items = append(items, r.Item)
				s.refused[r.Item] = s.refused[r.Item].next(now)
			}
		}
		vs.dropList()
	}
	if kind != "" && s.d.Log != nil {
		self := &s.d.World.Self
		s.d.Log.Info("shop: request refused", "request", kind, "list", vs.listID, "items", items,
			"message", msg, "load", self.Load, "max_load", self.MaxLoad,
			"slots", len(s.d.World.Inventory.Items), "slot_limit", self.InvLimit)
	}
	s.giveUp(at, why)
	vs.step = stepIdle
	v.Reopen(false)
	v.Await(time.Time{})
}

// bought ends the holds of the items of the buy the server just answered.
func (s *Shop) bought() {
	for _, r := range s.vis.buy {
		delete(s.refused, r.Item)
	}
}

// room is the load and the slots a purchase still has: the server refuses the
// whole buy whose weight passes the weight limit, or whose new stacks and pieces
// pass the slot limit (merchant.Service.Buy, ValidateWeight, ValidateCapacity).
// A limit the bot has not heard is no bound.
type room struct{ load, slots int64 }

func (s *Shop) room() room {
	w := s.d.World
	r := room{load: math.MaxInt64, slots: math.MaxInt64}
	if w.Self.MaxLoad > 0 {
		r.load = max(int64(w.Self.MaxLoad)-int64(w.Self.Load), 0)
	}
	if w.Self.InvLimit > 0 {
		r.slots = max(int64(w.Self.InvLimit)-int64(len(w.Inventory.Items)), 0)
	}
	return r
}

// cost is what one unit of item id takes: its weight, and whether it joins a
// stack, taking a slot only when the bot has none of it. A piece (Piece) takes a
// slot a unit.
func (s *Shop) cost(id int32) (weight int64, stacks bool) {
	if s.d.Travel == nil {
		return 0, true
	}
	return int64(s.d.Travel.Weights()[id]), !s.Piece(id)
}

// fit is the most of n units of item id the room takes.
func (r *room) fit(s *Shop, id int32, n int64) int64 {
	weight, stacks := s.cost(id)
	if weight > 0 {
		n = min(n, r.load/weight)
	}
	switch {
	case !stacks:
		n = min(n, r.slots)
	case r.slots < 1 && s.carried(id) == 0:
		n = 0
	}
	return n
}

// takes reports whether the room takes want w: one unit of it, or, for a Whole
// want, which is bought in full or not at all, its whole count.
func (r *room) takes(s *Shop, w needs.Want) bool {
	n := int64(1)
	if w.Whole {
		n = int64(w.Count)
	}
	return r.fit(s, w.Item, n) == n
}

// take uses up n units of item id.
func (r *room) take(s *Shop, id int32, n int64) {
	weight, stacks := s.cost(id)
	r.load -= n * weight
	switch {
	case !stacks:
		r.slots -= n
	case s.carried(id) == 0:
		r.slots--
	}
}
