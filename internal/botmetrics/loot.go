package botmetrics

import "sync/atomic"

// The loot counters (#1550): what became of the items the bots' kills dropped
// and of the ground items they queued. Every count is of items (objects), not
// of stack sizes, and each event is counted once per item.
var lootEvents = [...]string{LootDropped, LootQueued, LootPicked, LootTimedOut, LootLeft}

// The event labels of Snapshot.LootEvents, LootScrolls and LootWanted.
const (
	// LootDropped is a drop of a creature the bot fought, or a party mate hit:
	// counted when it falls, whether the bot's loot policy queues it or not.
	LootDropped = "dropped"
	// LootQueued is an item the bot put in its pickup queue, a drop of its
	// own kill or a ground item the policy takes.
	LootQueued = "queued"
	// LootPicked is an item the bot picked up.
	LootPicked = "picked"
	// LootTimedOut is a queued item the bot clicked for the loot timeout
	// without a pickup, and gave up.
	LootTimedOut = "timed_out"
	// LootLeft is an item that left the bot's reach without its pickup: it
	// was taken by another, decayed, or the bot left it lying.
	LootLeft = "left"
)

// lootCounters are one bot's loot counters: every item, the recipe scrolls
// among them, and the wanted items (scrolls included), each indexed like
// lootEvents.
type lootCounters struct {
	all, scrolls, wanted [len(lootEvents)]atomic.Uint64
}

// lootSums are the loot counters summed over the bots.
type lootSums struct {
	all, scrolls, wanted [len(lootEvents)]uint64
}

func (s *lootSums) add(c *lootCounters) {
	for i := range c.all {
		s.all[i] += c.all[i].Load()
		s.scrolls[i] += c.scrolls[i].Load()
		s.wanted[i] += c.wanted[i].Load()
	}
}

// fold adds src's counters to c.
func (c *lootCounters) fold(src *lootCounters) {
	for i := range src.all {
		c.all[i].Add(src.all[i].Load())
		c.scrolls[i].Add(src.scrolls[i].Load())
		c.wanted[i].Add(src.wanted[i].Load())
	}
}

// fill stores the sums in snap, every label present.
func (s *lootSums) fill(snap *Snapshot) {
	snap.LootEvents = labeled(lootEvents[:], s.all[:])
	snap.LootScrolls = labeled(lootEvents[:], s.scrolls[:])
	snap.LootWanted = labeled(lootEvents[:], s.wanted[:])
}

// Loot records event (LootDropped ... LootLeft) of one item: always in the
// count of every item, and in the count of the recipe scrolls when scroll,
// and of the wanted items when wanted (a scroll is wanted). Another event
// counts nothing.
func (b *Bot) Loot(event string, scroll, wanted bool) {
	if b == nil {
		return
	}
	count(lootEvents[:], b.loot.all[:], event)
	if scroll {
		count(lootEvents[:], b.loot.scrolls[:], event)
	}
	if wanted {
		count(lootEvents[:], b.loot.wanted[:], event)
	}
}
