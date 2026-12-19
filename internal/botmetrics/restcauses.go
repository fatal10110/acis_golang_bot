package botmetrics

// RestCause records why a bot's rule rest decided: the cause by name, counted
// by the preset that played it as Rule is (a preset or cause the registry was
// not given counts as "other"). The brain calls it beside Rule for every
// decision of rule "rest", so the causes of a preset add up to its
// "preset/rest" count in Snapshot.RulesByPreset.
func (b *Bot) RestCause(preset, cause string) {
	if b == nil || cause == "" {
		return
	}
	r := &b.reg.restCauses
	b.restCauses[r.presets.slot(preset)*len(r.rules.names)+r.rules.slot(cause)].Add(1)
}
