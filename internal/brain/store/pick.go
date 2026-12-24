package store

import "time"

// The picks of the workshop's town spell and the totals of its sessions
// (docs/new-brain/storesessions.md): what the workshop calls to start a session of a kind
// (Ready, Pick) and reads of the sessions' figures.

// MayPick reports whether the workshop may pick the next session's kind at now: no store opening
// or open, the loot sell store's kind and its next opening reached (the present pickSession's
// gate; the workshop checks the shown store and its hand-over claims itself). Off: false.
func (s *Store) MayPick(now time.Time) bool {
	return s.on() && !s.Active() && s.kind == Sell && !s.products && !now.Before(s.nextAt)
}

// Pick sets the kind of the next opening, which rule "store" starts (Hooks.Start): the sell kind
// is the sell store of the workshop's products. Off: nothing.
func (s *Store) Pick(k Kind) {
	if s.on() {
		s.kind, s.products = k, k == Sell
	}
}

// drop gives up a picked session that cannot open: the loot sell store is the next kind again
// and the claim goes back (the present startBuy and its kin).
func (s *Store) drop() {
	s.kind, s.products = Sell, false
	s.release()
}

// Bought and Spent are the units the buy stores took in over the bot's life and the adena they
// cost; Fees and Orders the adena its workshops brought in and the orders they took. Off: 0.
func (s *Store) Bought() int64 {
	if !s.on() {
		return 0
	}
	return s.bought
}

func (s *Store) Spent() int64 {
	if !s.on() {
		return 0
	}
	return s.spent
}

func (s *Store) Fees() int64 {
	if !s.on() {
		return 0
	}
	return s.fees
}

func (s *Store) Orders() int {
	if !s.on() {
		return 0
	}
	return s.orders
}

// ListedKey reports the price at which the open store lists a released valuable of template
// and enchant with units left of its row (valuables' StoreListed, the present storeListed).
// Off: none.
func (s *Store) ListedKey(template int32, enchant uint16) (int64, bool) {
	if !s.on() || s.step != open {
		return 0, false
	}
	for _, l := range s.valuables {
		if it, ok := s.d.World.Inventory.Items[l.row.Object]; ok && l.item == template && l.enchant == enchant && it.Count > 0 {
			return int64(l.row.Price), true
		}
	}
	return 0, false
}
