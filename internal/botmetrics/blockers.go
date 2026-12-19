package botmetrics

import "sync/atomic"

// blockerSlots are the fixed names of the exchange blockers a registry
// counts (Names.ExchangeBlockers), "other" for any other. It is read-only
// once built.
type blockerSlots struct{ names labels }

func newBlockerSlots(names []string) blockerSlots { return blockerSlots{newLabels(names)} }

// counters is a zero set of blocker counters.
func (s *blockerSlots) counters() []atomic.Uint64 {
	return make([]atomic.Uint64, len(s.names.names))
}

// sums is the blockers counted in c, keyed by name, only those counted.
func (s *blockerSlots) sums(c []atomic.Uint64) map[string]uint64 {
	m := make(map[string]uint64)
	for i := range c {
		if n := c[i].Load(); n != 0 {
			m[s.names.names[i]] = n
		}
	}
	return m
}

// ExchangeBlocked records that a bot whose class could get a gear exchange
// (a dual sword at list 1001) is not ready for one, and the first condition
// in its way by name; a name the registry was not given counts as "other".
// The brain records a bot once per window of its log line, never per tick.
func (b *Bot) ExchangeBlocked(blocker string) {
	if b == nil {
		return
	}
	b.blocked[b.reg.blockers.names.slot(blocker)].Add(1)
}
