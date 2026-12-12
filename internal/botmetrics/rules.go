package botmetrics

import "sync/atomic"

// ruleSlots are the dimensions of the rule counter. It is read-only once
// built.
type ruleSlots struct{ presets, rules labels }

func newRuleSlots(presets, rules []string) ruleSlots {
	return ruleSlots{newLabels(presets), newLabels(rules)}
}

// counters is a zero set of rule counters.
func (r *ruleSlots) counters() []atomic.Uint64 {
	return make([]atomic.Uint64, len(r.presets.names)*len(r.rules.names))
}

// sums is the hits counted in c twice over: by rule, every rule name
// present, and by "preset/rule", only those counted.
func (r *ruleSlots) sums(c []atomic.Uint64) (byRule, byPreset map[string]uint64) {
	byRule = make(map[string]uint64, len(r.rules.names))
	byPreset = make(map[string]uint64)
	for _, rule := range r.rules.names {
		byRule[rule] = 0
	}
	for i := range c {
		if n := c[i].Load(); n != 0 {
			preset, rule := r.presets.names[i/len(r.rules.names)], r.rules.names[i%len(r.rules.names)]
			byRule[rule] += n
			byPreset[preset+"/"+rule] = n
		}
	}
	return byRule, byPreset
}

// Rule records a decision the named rule made for a bot playing preset; ""
// for name (no rule matched) is not counted. The preset comes with every hit
// because a Bot outlives its runs, and a later run may play another one: a
// preset "" or not given to the registry counts as "other".
func (b *Bot) Rule(preset, name string) {
	if b == nil || name == "" {
		return
	}
	r := &b.reg.rules
	b.rules[r.presets.slot(preset)*len(r.rules.names)+r.rules.slot(name)].Add(1)
}
