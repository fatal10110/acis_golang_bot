package botclient

import (
	"maps"
	"slices"
	"sync"
	"time"
)

// lootClaimFor is how long a bot's claim on a ground item outlives the last
// decision that renewed it (GroundClaims.claim): a bot that stops looting,
// logs out or dies frees its item for the others this long after, and those
// that passed it over take it back (requeuePassed).
const lootClaimFor = 15 * time.Second

// GroundClaims are the ground items the bots of a process are after, so no
// two of them chase one item (#435); every bot of the process shares one.
// Bots of other processes are left to the server, which gives a contested
// item to the first pick-up (network/pickup.go, ground.Claim) and answers
// the others with ActionFailed. mu owns claims and k.
type GroundClaims struct {
	mu     sync.Mutex
	claims map[int32]groundClaim
	k      keeperClaims
}

// groundClaim is bot's claim on an item, held until until.
type groundClaim struct {
	bot   int32
	until time.Time
}

// NewGroundClaims returns an empty claim table.
func NewGroundClaims() *GroundClaims {
	return &GroundClaims{claims: make(map[int32]groundClaim)}
}

// Claim gives ground item id to bot until lootClaimFor after now, renewing
// a Claim bot holds, and reports whether bot holds it: false while another
// bot's Claim on it runs. Lapsed claims are dropped here, which bounds the
// table by the items the bots are after. A nil table gives every Claim.
func (c *GroundClaims) Claim(id, bot int32, now time.Time) bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	maps.DeleteFunc(c.claims, func(_ int32, g groundClaim) bool { return !now.Before(g.until) })
	if g, ok := c.claims[id]; ok && g.bot != bot {
		return false
	}
	c.claims[id] = groundClaim{bot: bot, until: now.Add(lootClaimFor)}
	return true
}

// HeldByOther reports whether another bot's claim on item id runs at now,
// which would refuse bot the claim. A nil table holds none.
func (c *GroundClaims) HeldByOther(id, bot int32, now time.Time) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.claims[id]
	return ok && g.bot != bot && now.Before(g.until)
}

// Release gives back bot's claim on item id, if it holds one.
func (c *GroundClaims) Release(id, bot int32) {
	if c == nil || id == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if g, ok := c.claims[id]; ok && g.bot == bot {
		delete(c.claims, id)
	}
}

// Drop ends every claim on item id: it left the ground.
func (c *GroundClaims) Drop(id int32) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.claims, id)
}

// The workshop's crafting loot in a finders keepers party (partyloot.go,
// #1008): GroundClaims routes a crafting-related drop to the party's
// workshop. keepers are the workshops of the process that collect it, each
// until its lease runs out (lootClaimFor after its last keep); left are the
// items a keeper gave up, too heavy for it (keeperFits), so its mates take
// them as before; gives are the members of the process handing the
// crafting items they hold to a keeper, by the giver's object id. orders
// are a demand party's receivers (DH6), each with its order's items, set by
// the party's leader (keepOrder): their mates leave those items for them.
type keeperClaims struct {
	keepers map[int32]time.Time
	left    map[int32]time.Time
	gives   map[int32]craftGiveClaim
	orders  map[int32]orderLease
}

// craftGiveClaim is a member's hand-over of items to keeper to, open until
// until.
type craftGiveClaim struct {
	to    int32
	items []int32
	until time.Time
}

// orderLease is a demand party receiver's lease on its order's items, until
// until. items is never changed in place.
type orderLease struct {
	items []int32
	until time.Time
}

// KeepOrder marks bot its demand party's receiver of items until
// lootClaimFor after now.
func (c *GroundClaims) KeepOrder(bot int32, items []int32, now time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.k.orders == nil {
		c.k.orders = make(map[int32]orderLease)
	}
	maps.DeleteFunc(c.k.orders, func(_ int32, l orderLease) bool { return !now.Before(l.until) })
	l := c.k.orders[bot]
	if !slices.Equal(l.items, items) {
		l.items = slices.Clone(items)
	}
	l.until = now.Add(lootClaimFor)
	c.k.orders[bot] = l
}

// OrderItems are the items bot receives for its demand party at now, nil
// for none.
func (c *GroundClaims) OrderItems(bot int32, now time.Time) []int32 {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.k.orders[bot]
	if !ok || !now.Before(l.until) {
		return nil
	}
	return l.items
}

// Keep marks bot a keeper until lootClaimFor after now.
func (c *GroundClaims) Keep(bot int32, now time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.k.keepers == nil {
		c.k.keepers = make(map[int32]time.Time)
	}
	maps.DeleteFunc(c.k.keepers, func(_ int32, until time.Time) bool { return !now.Before(until) })
	c.k.keepers[bot] = now.Add(lootClaimFor)
}

// Unkeep ends bot's keeper lease.
func (c *GroundClaims) Unkeep(bot int32) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.k.keepers, bot)
}

// Keeper reports whether bot is a Keeper at now.
func (c *GroundClaims) Keeper(bot int32, now time.Time) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	until, ok := c.k.keepers[bot]
	return ok && now.Before(until)
}

// Leave marks item id given up by its keeper until lootClaimFor after now:
// the members pick it up.
func (c *GroundClaims) Leave(id int32, now time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.k.left == nil {
		c.k.left = make(map[int32]time.Time)
	}
	maps.DeleteFunc(c.k.left, func(_ int32, until time.Time) bool { return !now.Before(until) })
	c.k.left[id] = now.Add(lootClaimFor)
}

// Left reports whether a keeper gave item id up at now.
func (c *GroundClaims) Left(id int32, now time.Time) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	until, ok := c.k.left[id]
	return ok && now.Before(until)
}

// Give opens bot's hand-over of items to keeper to until until.
func (c *GroundClaims) Give(bot, to int32, items []int32, until time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.k.gives == nil {
		c.k.gives = make(map[int32]craftGiveClaim)
	}
	c.k.gives[bot] = craftGiveClaim{to: to, items: slices.Clone(items), until: until}
}

// EndGive ends bot's hand-over.
func (c *GroundClaims) EndGive(bot int32) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.k.gives, bot)
}

// Giving is the keeper bot hands its crafting items to at now, 0 for none.
func (c *GroundClaims) Giving(bot int32, now time.Time) int32 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.k.gives[bot]
	if !ok || !now.Before(g.until) {
		return 0
	}
	return g.to
}

// GivingItems are the items bot's open hand-over hands at now, nil for
// none.
func (c *GroundClaims) GivingItems(bot int32, now time.Time) []int32 {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.k.gives[bot]
	if !ok || !now.Before(g.until) {
		return nil
	}
	return g.items
}
