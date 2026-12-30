package market

import (
	"maps"
	"time"
)

// foundOnly reports whether template id is a material a bot gets only by finding it
// (view.Finds.Only, #1575). A workshop wants it, and only a bot that found it can bring it.
func (m *Market) foundOnly(id int32) bool { return m.hunt.finds.Only(m.travel(), id) }

// storeJunk is what a buy store may be sold at now: the junk, the items DemandKept holds
// among it (#1674), but for what the town visit's customer sales may still take (storeRoom).
// room bounds, by template, the units one sale takes of the kept ones; a template it does not
// name is junk, sold whole.
func (m *Market) storeJunk(now time.Time) (junk map[int32]Item, room map[int32]int64) {
	m.ownKeeps = true
	junk = m.d.Shop.Junk()
	m.ownKeeps = false
	room = m.storeRoom(junk, now)
	maps.DeleteFunc(junk, func(_ int32, it Item) bool {
		n, kept := room[it.TemplateID]
		return kept && n <= 0
	})
	return junk, room
}

// storeRoom is, for each template of junk that DemandKept holds, the units a buy store may be
// sold: what the bot carries of it less what the visit's customer sales may still take
// (visitHolds), and none while a supply trip is under way, whose town visit is still to come
// (a trip walking in sees the town's stores before it arrives). A found-only material is never
// held: a buy store takes it whole (#1575). A customer sale takes a post's units, at most
// itemVisitPosts posts a visit, and a buy store takes the stack at once, over the merchant's price.
func (m *Market) storeRoom(junk map[int32]Item, now time.Time) map[int32]int64 {
	room := make(map[int32]int64)
	for _, it := range junk {
		if t := it.TemplateID; !m.foundOnly(t) && m.demandKept(t) {
			room[t] += int64(it.Count)
		}
	}
	if len(room) == 0 {
		return room
	}
	if m.d.SupplyTrip.Active() {
		for t := range room {
			room[t] = 0
		}
		return room
	}
	for t, n := range m.visitHolds(now) {
		if have, ok := room[t]; ok {
			room[t] = max(have-n, 0)
		}
	}
	return room
}
