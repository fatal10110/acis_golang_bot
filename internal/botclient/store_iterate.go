package botclient

// storeUnsoldSessions is how many stores in a row that reached their
// deadline may list a loot template and sell none of it before the store
// gives it up to the NPC shop errand (#945, owner decision).
const storeUnsoldSessions = 3

// unsoldLoot is the store's memory of a loot template a store that
// reached its deadline listed and sold none of (expireStore), kept at its
// lowered markup while the bot carries the template.
type unsoldLoot struct {
	// markup is the markup in percent the next store lists it at.
	markup int
	// sessions is how many of those stores in a row listed it unsold;
	// storeUnsoldSessions of them hand it off (handedOff). A sale resets
	// it to 0 and keeps markup.
	sessions int
}

// handedOff reports whether the store gave loot template id up to the NPC
// shop errand: storeUnsoldSessions stores in a row listed it unsold. It
// stays junk (Brain.junk), so the errand sells it.
func (st *storeState) handedOff(id int32) bool {
	return st.unsold[id].sessions >= storeUnsoldSessions
}

// lootPrice is the store's unit price of loot template id whose reference
// price is ref: at its lowered markup once a store listed it unsold
// (unsoldLoot), else at the session's (storePrice); 0 sells it not.
func (b *Brain) lootPrice(id, ref int32) int32 {
	if u, ok := b.store.unsold[id]; ok {
		return markupPrice(ref, u.markup)
	}
	return b.storePrice(ref)
}

// lowerMarkup is markup m in percent after one more unsold session: a
// third of the way left to the NPC buy-back price (100) off, rounded up so
// it gets there, and never under it; a markup at or under it stays.
func lowerMarkup(m int) int {
	if m <= 100 {
		return m
	}
	return m - (m-100+2)/3
}

// expireStore is a loot store's work at its deadline, before its quit
// (ruleStore): each loot template its list carried that sold no unit is
// listed unsold once more (unsoldLoot) at a lower markup (lowerMarkup) and
// its price is dropped so the next list prices it anew; one that sold any
// keeps its price and markup and starts its unsold run over. Templates the bot carries no more are
// forgotten with their prices, so new loot of them lists at the session's markup. The next
// opening then waits for the bot to leave town and come back
// (awayFromTown). Only an open sell store of loot expires: a workshop's,
// a buy store's and a sell store of products keep their own rules, and
// released valuables theirs (docs/valuables/release.md).
func (b *Brain) expireStore() {
	st := &b.store
	if st.step != storeOpen || st.kind != storeSell || st.products {
		return
	}
	soldAny := make(map[int32]bool)
	for _, l := range st.listed {
		if b.listedValuable(l.row.Object) {
			continue
		}
		var kept int64
		if it, ok := b.world.Inventory.Items[l.row.Object]; ok {
			kept = int64(it.Count)
		}
		soldAny[l.item] = soldAny[l.item] || l.atList > kept
	}
	for id, sold := range soldAny {
		if sold {
			// The row keeps the markup it sold at, so a later unsold
			// session lowers it from there and never lists it dearer;
			// only its run of unsold sessions starts over.
			if u, ok := st.unsold[id]; ok {
				st.unsold[id] = unsoldLoot{markup: u.markup}
			}
			continue
		}
		u, ok := st.unsold[id]
		if !ok {
			u.markup = st.markup
		}
		u.markup, u.sessions = lowerMarkup(u.markup), u.sessions+1
		if st.unsold == nil {
			st.unsold = make(map[int32]unsoldLoot)
		}
		st.unsold[id] = u
		delete(st.prices, id)
	}
	for id := range st.unsold {
		if _, ok := b.world.Inventory.ByTemplate(id); !ok {
			delete(st.unsold, id)
		}
	}
	// A price goes with its template: one that sold out or went another way keeps none, whether or not
	// it was ever unsold (#1488).
	for id := range st.prices {
		if _, ok := b.world.Inventory.ByTemplate(id); !ok {
			delete(st.prices, id)
		}
	}
	st.awayFromTown = true
}

// listedValuable reports whether object id is a released valuable the
// store's list carried.
func (b *Brain) listedValuable(id int32) bool {
	for _, v := range b.store.valuables {
		if v.row.Object == id {
			return true
		}
	}
	return false
}
