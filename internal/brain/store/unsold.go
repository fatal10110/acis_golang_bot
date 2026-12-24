package store



// storeUnsoldSessions is how many stores in a row that reached their deadline may list a loot
// template and sell none of it before the store gives it up to the NPC shop errand (#945, owner
// decision).
const storeUnsoldSessions = 3

// unsoldLoot is the store's memory of a loot template a store that reached its deadline listed
// and sold none of (expire), kept at its lowered markup while the bot carries the template.
type unsoldLoot struct {
	// markup is the markup in percent the next store lists it at.
	markup int
	// sessions is how many of those stores in a row listed it unsold; storeUnsoldSessions of
	// them hand it off (handedOff). A sale resets it to 0 and keeps markup.
	sessions int
}

// handedOff reports whether the store gave loot template id up to the NPC shop errand:
// storeUnsoldSessions stores in a row listed it unsold. It stays junk, so the errand sells it.
func (s *Store) handedOff(id int32) bool {
	return s.unsold[id].sessions >= storeUnsoldSessions
}

// HandedOff is handedOff for the shop errand's junk test. Off: false.
func (s *Store) HandedOff(id int32) bool { return s.on() && s.handedOff(id) }

// LootPrice is the store's unit price of loot template id whose reference price is ref: at its
// lowered markup once a store listed it unsold (unsoldLoot), else at the session's (price); 0
// sells it not. It is trade's LootPrice. Off: 0.
func (s *Store) LootPrice(id, ref int32) int32 {
	if !s.on() {
		return 0
	}
	if u, ok := s.unsold[id]; ok {
		return markupPrice(ref, u.markup)
	}
	return s.price(ref)
}

// lowerMarkup is markup m in percent after one more unsold session: a third of the way left to
// the NPC buy-back price (100) off, rounded up so it gets there, and never under it; a markup at
// or under it stays.
func lowerMarkup(m int) int {
	if m <= 100 {
		return m
	}
	return m - (m-100+2)/3
}

// expire is a loot store's work at its deadline, before its quit: each loot template its list
// carried that sold no unit is listed unsold once more (unsoldLoot) at a lower markup
// (lowerMarkup) and its price is dropped so the next list prices it anew; one that sold any keeps
// its price and markup and starts its unsold run over. Templates the bot carries no more are
// forgotten with their prices, so new loot of them lists at the session's markup (#1488). The
// next opening then waits for the bot to leave town and come back (awayFromTown). Only an open
// sell store of loot expires: a workshop's, a buy store's and a sell store of products keep their
// own rules, and released valuables theirs (docs/valuables/release.md).
func (s *Store) expire() {
	if s.step != open || s.kind != Sell || s.products {
		return
	}
	soldAny := make(map[int32]bool)
	for _, l := range s.listed {
		if s.listedValuable(l.row.Object) {
			continue
		}
		soldAny[l.item] = soldAny[l.item] || l.atList > s.kept(l.row.Object)
	}
	for id, sold := range soldAny {
		if sold {
			// The row keeps the markup it sold at, so a later unsold session lowers it from
			// there and never lists it dearer; only its run of unsold sessions starts over.
			if u, ok := s.unsold[id]; ok {
				s.unsold[id] = unsoldLoot{markup: u.markup}
			}
			continue
		}
		u, ok := s.unsold[id]
		if !ok {
			u.markup = s.markup
		}
		u.markup, u.sessions = lowerMarkup(u.markup), u.sessions+1
		if s.unsold == nil {
			s.unsold = make(map[int32]unsoldLoot)
		}
		s.unsold[id] = u
		delete(s.prices, id)
	}
	for id := range s.unsold {
		if _, ok := s.d.World.Inventory.ByTemplate(id); !ok {
			delete(s.unsold, id)
		}
	}
	// A price goes with its template: one that sold out or went another way keeps none, whether
	// or not it was ever unsold (#1488).
	for id := range s.prices {
		if _, ok := s.d.World.Inventory.ByTemplate(id); !ok {
			delete(s.prices, id)
		}
	}
	s.awayFromTown = true
}

// kept is the units of carried object id, 0 for none.
func (s *Store) kept(id int32) int64 {
	if it, ok := s.d.World.Inventory.Items[id]; ok {
		return int64(it.Count)
	}
	return 0
}

// listedValuable reports whether object id is a released valuable the store's list carried.
func (s *Store) listedValuable(id int32) bool {
	for _, v := range s.valuables {
		if v.row.Object == id {
			return true
		}
	}
	return false
}

