package botmetrics

import "sync/atomic"

// GiveUpNames are the names of the errand give-ups a registry counts.
type GiveUpNames struct {
	Errands, Steps, Reasons []string
}

// labels are the fixed slots of one dimension of a counter: the names given,
// then "other", which counts every other name. It is read-only once built.
type labels struct {
	names []string
	index map[string]int
}

func newLabels(names []string) labels {
	l := labels{index: make(map[string]int, len(names))}
	for _, name := range names {
		if _, ok := l.index[name]; ok || name == otherLabel || name == "" {
			continue
		}
		l.index[name] = len(l.names)
		l.names = append(l.names, name)
	}
	l.names = append(l.names, otherLabel)
	return l
}

// slot is name's slot, the last one for a name not given.
func (l *labels) slot(name string) int {
	if i, ok := l.index[name]; ok {
		return i
	}
	return len(l.names) - 1
}

// giveUpSlots are the dimensions of the give-up counter.
type giveUpSlots struct{ errands, steps, reasons labels }

func newGiveUpSlots(n GiveUpNames) giveUpSlots {
	return giveUpSlots{newLabels(n.Errands), newLabels(n.Steps), newLabels(n.Reasons)}
}

// counters is a zero set of give-up counters.
func (g *giveUpSlots) counters() []atomic.Uint64 {
	return make([]atomic.Uint64, len(g.errands.names)*len(g.steps.names)*len(g.reasons.names))
}

// sums is the give-ups counted in c, keyed "errand/step/reason", only those
// counted.
func (g *giveUpSlots) sums(c []atomic.Uint64) map[string]uint64 {
	m := make(map[string]uint64)
	steps, reasons := len(g.steps.names), len(g.reasons.names)
	for i := range c {
		if n := c[i].Load(); n != 0 {
			m[g.errands.names[i/(steps*reasons)]+"/"+g.steps.names[i/reasons%steps]+"/"+g.reasons.names[i%reasons]] = n
		}
	}
	return m
}

// GiveUp records an errand that gave up at step, and why; a name the
// registry was not given counts as "other".
func (b *Bot) GiveUp(errand, step, reason string) {
	if b == nil {
		return
	}
	g := &b.reg.giveUps
	i := (g.errands.slot(errand)*len(g.steps.names)+g.steps.slot(step))*len(g.reasons.names) + g.reasons.slot(reason)
	b.giveUps[i].Add(1)
}
