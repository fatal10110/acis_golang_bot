package market

import (
	"slices"
	"time"
)

// How long a customer sale that only customers are named in is waited for (#1671, docs/new-brain/market.md
// "A sale only customers are named in"). The figures are the night run of 2026-12-28's: customers claimed
// 131 posts, 90 % of them within 10 minutes. Of the three dear pieces only customers buy, a seller's post
// sold 1 time in 10 while fewer than three of its posts of the piece before it expired unclaimed (in a
// row), and 1 in 100 after three, 5 of those 6 within 30 seconds: by a customer already in the town.
const (
	// itemCustomerWait is the longest a sale naming no workshop waits.
	itemCustomerWait = 10 * time.Minute
	// unclaimedPosts posts of an item in a row that expired unclaimed, every customer a post names
	// being one of theirs, cut its next one to unclaimedWait, long enough for one in the town.
	unclaimedPosts = 3
	unclaimedWait  = time.Minute
	// unclaimedForget is how long after the last of the first unclaimedPosts posts they are
	// forgotten: a customer away hunting is not written off for the session.
	unclaimedForget = 2 * time.Hour
	// itemCallLead is the least a posted sale has left to wait for it to call a customer to
	// another town (buyTown): the trip there takes a recall cast and a gatekeeper.
	itemCallLead = 2 * time.Minute
)

// postedSale is the customer sale posted last: its item, the buyers it names and whether a
// workshop of the town wants it.
type postedSale struct {
	item   int32
	buyers []int32
	shop   bool
}

// unclaimed is an item's posts that expired unclaimed, only customers named: how many in a row,
// every customer they named, and when they are forgotten.
type unclaimed struct {
	posts int
	named []int32
	until time.Time
}

// customerWait is the longest a sale of item naming buyers, no workshop among them, waits at now:
// itemCustomerWait, or unclaimedWait once unclaimedPosts posts of it went unclaimed and these name
// no other customer. A customer not named in them, or unclaimedForget, starts the count afresh.
func (m *Market) customerWait(item int32, buyers []int32, now time.Time) time.Duration {
	u, ok := m.unclaimed[item]
	if !ok {
		return itemCustomerWait
	}
	if !now.Before(u.until) || slices.ContainsFunc(buyers, func(b int32) bool { return !slices.Contains(u.named, b) }) {
		delete(m.unclaimed, item)
		return itemCustomerWait
	}
	if u.posts < unclaimedPosts {
		return itemCustomerWait
	}
	return unclaimedWait
}

// ItemSaleUnclaimed is the end of the posted customer sale that expired with no claim, told by the
// trade: it is counted for its item unless a workshop was named. It is the trade's
// Hooks.ItemSaleUnclaimed. Off: nothing.
func (m *Market) ItemSaleUnclaimed(now time.Time) {
	if !m.on() {
		return
	}
	p := m.posted
	m.posted = postedSale{}
	if p.item == 0 || p.shop {
		return
	}
	u := m.unclaimed[p.item]
	if u.posts < unclaimedPosts {
		u.posts, u.until = u.posts+1, now.Add(unclaimedForget)
	}
	for _, b := range p.buyers {
		if !slices.Contains(u.named, b) {
			u.named = append(u.named, b)
		}
	}
	if m.unclaimed == nil {
		m.unclaimed = make(map[int32]unclaimed)
	}
	m.unclaimed[p.item] = u
}
