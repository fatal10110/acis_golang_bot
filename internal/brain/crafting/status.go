package crafting

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// noteEnd records the end of the cycle y at now, its next check due at next.
func (y *cycle) noteEnd(now, next time.Time, ok bool) {
	out := botclient.CraftCycleNothing
	switch {
	case y.tripped:
		out = botclient.CraftCycleTripped
	case !ok:
		out = botclient.CraftCycleAborted
	case y.crafted:
		out = botclient.CraftCycleCrafted
	}
	var hold time.Time
	if y.tripped {
		hold = next
	}
	y.ended = botclient.NewCraftEnded(botclient.CraftCycleEnd{At: now, Outcome: out}, hold)
}

// Start starts a session's cycle from the last cycle end of an earlier session, which the
// Bot keeps in its link (the kernel's session start): a breaker's hold still holds the next
// check; past a cycle that did not trip, the new session checks at once. Off: nothing.
func (c *Crafting) Start(time.Time) {
	if !c.on() || c.d.Cfg == nil {
		return
	}
	if l := c.d.Cfg.Link(); l != nil {
		e := l.Crafter()
		c.c.ended, c.c.nextCheck = e, e.HoldUntil()
	}
}

// Stop gives back what the bot holds on the craft board, when the brain stops (the
// entry's rule stop): a lease it kept would block the withdrawals of the clan's other
// crafters. Off: nothing.
func (c *Crafting) Stop() {
	if c.on() && c.d.Cfg != nil && c.d.Cfg.CraftBoard != nil {
		c.d.Cfg.CraftBoard.ReleaseBot(c.d.World.Self.ObjectID)
	}
}

// Status is the crafter's part of the snapshot at now (status's Hooks.Crafter), nil when
// the brain plays no crafter's cycle. It is fresh on every call.
func (c *Crafting) Status(now time.Time) *botclient.CrafterStatus {
	if !c.plays() {
		return nil
	}
	y, w, book := &c.c, c.d.World, &c.d.World.Recipes
	st := &botclient.CrafterStatus{
		CreateItem: w.Skills[skillCreateItem].Level,
		Recipes:    len(book.Dwarven) + len(book.Common),
		BookKnown:  book.DwarvenKnown && book.CommonKnown,
		Phase:      y.phase.String(),
		Last:       y.ended.Last(),
	}
	if y.phase == craftIdle {
		st.NextCheck = y.nextCheck
		if hold := y.ended.HoldUntil(); now.Before(hold) {
			st.BreakerUntil = hold
		}
	} else {
		st.Chains, st.ChainsDone = len(y.plan.Chains), min(y.chain, len(y.plan.Chains))
	}
	for _, o := range c.d.Cfg.CraftBoard.Orders(w.Clan.ID, now) {
		st.Orders++
		if o.Crafter == w.Self.ObjectID && (o.State == botclient.OrderClaimed || o.State == botclient.OrderCrafted) {
			st.Claimed++
		}
	}
	return st
}
