package brain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ErrMissingFeature is what New returns for a persona whose feature set names
// a feature the brain does not have (docs/new-brain.md, "A feature that is
// off": the constructor refuses it). It wraps the first such feature's name.
var ErrMissingFeature = errors.New("the brain lacks a feature the persona names")

// featureEntry is a package of the brain, as the feature table holds it: its
// place in the wiring order, the feature of the persona's set it is, and the
// calls that build its value and register its handlers, rules, filters, send
// hooks and stop calls on the brain. The kernel runs wire only for a feature
// the persona's set names, so the handlers of a feature that is off are
// absent from every list.
type featureEntry struct {
	// place is the package's name in the layer order (layerOrder): the table
	// is wired in that order whatever order the entries were registered in.
	place string
	// feature is the feature of the persona's set the entry is. The zero
	// Feature is none: a package that every brain holds (status, inspect,
	// outcome, usemeter, partyclaim) has no feature, and its wire runs for
	// every set.
	feature botclient.Feature
	// also is a second feature whose set wires the entry too: the place counts
	// as wired, and wire runs, when the persona names feature or also. Only the
	// store has one (the workshop, #1531): the workshop's stores are the
	// store's, and the present brain runs them whatever the set holds of the
	// store. Zero is none.
	also botclient.Feature
	wire func(b *Brain)
	// always is the part of the feature that runs for every set, named or
	// not: its rows and stops, which the present brain runs whatever the
	// persona holds ("command", "stay", "duel", "siege leave", "store", and
	// the stop calls of the rows that hold a registry). It runs first, may
	// supply rows (supplyRule, supplyStoreRule), stops (supplyStop) and the
	// store's fact (supplyStoreFact) of the entry's feature and nothing else,
	// and builds what they read with valueOf, so that wire, when the set
	// names the feature, finds the same value: a brain holds one value for a
	// place. The stop of a row the always part supplies is the always part's
	// (supplyStop, or the stop of the row it supplies); wire's row for it has
	// none, and the stop runs once. A package with no feature has no always
	// part (docs/new-brain.md, "A feature that is off").
	always func(b *Brain)
	// tags are the names the entry's feature packages carry in their specs'
	// "Features:" line (docs/new-brain.md section 2): the suite registers a
	// spec on the brain when each of its tags is one of the brain's (Tags).
	tags []string
}

// layerOrder is the place of every package in the wiring order: the layer
// order of docs/new-brain.md section 1 ("Layers"), lowest first, so a feature
// that calls a lower one finds it built. A test holds it to that section's
// line. The order comes from here and not from the files an entry sits in
// (Go loads them alphabetically).
var layerOrder = []string{
	"view", "walk", "errand", "combat", "spots", "rest", "servitor", "spoil", "chat", "inspect", "outcome",
	"orders", "status", "trip", "usemeter", "buffs", "shots", "pvp", "death", "farming", "loot", "corpse",
	"deathpenalty", "partyclaim", "prompts", "goal", "idle", "shop", "supplytrip", "warehouse", "gear", "dyes",
	"enchant", "multisell", "newbie", "sevensigns", "townhops", "training", "classchange", "partybuffer", "party",
	"partyrooms", "trade", "market", "crafting", "clan", "valuables", "workshop", "project", "store",
	"duels", "olympiad", "playerhunting", "partypvp", "arena", "siege", "kernel",
}

// noFeaturePlaces are the five packages every brain holds (docs/new-brain.md
// section 1): the only places whose entry has no feature, and the places
// that must have none.
var noFeaturePlaces = []string{"status", "inspect", "outcome", "usemeter", "partyclaim"}

// registered holds the entries the files of the package registered, in the
// order Go loaded them: not the wiring order (layered gives that).
var registered []featureEntry

// register adds a feature to the brain: a feature package lands as the file
// feature_<name>.go, whose init calls register with its entry, so no list in
// another file changes. The place is checked when the table is first used
// (features), by the first test that builds a brain.
func register(e featureEntry) { registered = append(registered, e) }

// features is the table of the features the brain has, in the order they are
// wired: the entries registered, in the layer order of layerOrder. The
// kernel itself covers no feature: the table is empty until the first one is
// written, and the constructor then refuses every set that names a feature.
var features = sync.OnceValue(func() []featureEntry { return layered(registered) })

// layered returns entries in the order of layerOrder, and panics for what is
// a wiring error: an entry with no wire and no always, a place that is not in
// layerOrder, two entries for a place, a feature that two entries carry, an
// always part for a package that has no feature, and a feature missing from
// an entry that is not one of the five packages every brain holds (it would
// be wired for every set), or given to one that is.
func layered(entries []featureEntry) []featureEntry {
	at := make(map[string]int, len(entries))
	owner := make(map[botclient.Feature]string, len(entries))
	for _, e := range entries {
		i := slices.Index(layerOrder, e.place)
		switch {
		case i < 0:
			panic(fmt.Sprintf("brain: the entry for place %q has no place in the layer order of docs/new-brain.md", e.place))
		case e.wire == nil && e.always == nil:
			panic(fmt.Sprintf("brain: the entry for place %q wires nothing", e.place))
		case e.feature == 0 && e.always != nil:
			panic(fmt.Sprintf("brain: the entry for place %q has no feature, so no always part", e.place))
		case e.feature == 0 && !slices.Contains(noFeaturePlaces, e.place):
			panic(fmt.Sprintf("brain: the entry for place %q has no feature, so it would be wired for every set; only %v have none", e.place, noFeaturePlaces))
		case e.feature != 0 && slices.Contains(noFeaturePlaces, e.place):
			panic(fmt.Sprintf("brain: the entry for place %q is a package every brain holds and has no feature", e.place))
		}
		if other, taken := owner[e.feature]; taken && e.feature != 0 {
			panic(fmt.Sprintf("brain: places %q and %q both carry %s", other, e.place, e.feature))
		}
		owner[e.feature] = e.place
		if _, dup := at[e.place]; dup {
			panic(fmt.Sprintf("brain: place %q has two entries", e.place))
		}
		at[e.place] = i
	}
	return slices.SortedFunc(slices.Values(entries), func(a, b featureEntry) int { return at[a.place] - at[b.place] })
}

// maxFeature is the width of a FeatureSet: bit n is Feature(n).
const maxFeature = 64

// namedFeatures lists the features set names, in ascending order, or every
// real feature for an empty set (a persona no part composed names none and
// plays all: Persona.Has). A feature is real when it has a name: a set bit
// that names none (bit 0 or one past the last feature) is listed too, so the
// constructor refuses it as a feature the brain lacks.
func namedFeatures(set botclient.FeatureSet) []botclient.Feature {
	var all []botclient.Feature
	for i := range maxFeature {
		f := botclient.Feature(i)
		named := !strings.HasPrefix(f.String(), "Feature(")
		if set.Has(f) || (set == 0 && named) {
			all = append(all, f)
		}
	}
	return all
}

// lacking returns an error naming the first feature of p's set that table
// has no entry for, and how many more lack one; nil when the table covers the
// set.
func lacking(p *botclient.Persona, table []featureEntry) error {
	have := make(map[botclient.Feature]bool, len(table))
	for _, e := range table {
		if e.feature != 0 {
			have[e.feature] = true
		}
	}
	var missing []botclient.Feature
	for _, f := range namedFeatures(p.Features) {
		if !have[f] {
			missing = append(missing, f)
		}
	}
	switch len(missing) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("%w: %s", ErrMissingFeature, missing[0])
	}
	return fmt.Errorf("%w: %s and %d more", ErrMissingFeature, missing[0], len(missing)-1)
}

// featureValues are the values the entries built for a brain, by place: one
// for a place, shared by the entry's always part and wire and read by the
// entries of later places (valueOf, peek). Nothing of it is shared between
// brains.
type featureValues struct {
	// placing is the place of the entry being wired, "" outside one: only the
	// entry of a place builds the value of it.
	placing string
	// values holds the value of each place built.
	values map[string]any
	// wired is the places whose feature is on (the zero feature or one the
	// persona names), whether or not the entry has a wire.
	wired map[string]bool
}

// valueOf returns the value of the entry being wired, built by build on the
// first call and the same for every call after it, so that the entry's always
// part and its wire act on one value of one brain. It panics outside the
// entry's own calls for another place's value (a feature builds its own
// value only), and when the value held is not a T.
func valueOf[T any](b *Brain, place string, build func() T) T {
	p := &b.parts
	if p.placing != place {
		panic(fmt.Sprintf("brain: the value of place %q is built by its own entry, not by the entry of %q", place, p.placing))
	}
	if v, ok := p.values[place]; ok {
		t, ok := v.(T)
		if !ok {
			panic(fmt.Sprintf("brain: the value of place %q is a %T, not the type asked", place, v))
		}
		return t
	}
	t := build()
	if p.values == nil {
		p.values = make(map[string]any)
	}
	p.values[place] = t
	return t
}

// peek returns the value of a place a lower layer built, for the entry that
// calls it: the zero T (nil for a pointer) when the place's feature is off
// (the set does not name it, nor the entry's also feature) or the place has no entry in the table yet. A
// feature that is off has no value to the others, even when its always part
// built one. It panics for a place that is not in layerOrder, and, while an
// entry is wired, for a place that is not below it (a layer-order mistake is
// not a feature that is off), and when the value held is not a T.
func peek[T any](b *Brain, place string) (t T) {
	p := &b.parts
	at := slices.Index(layerOrder, place)
	if at < 0 {
		panic(fmt.Sprintf("brain: peek of place %q, which has no place in the layer order", place))
	}
	if p.placing != "" && at >= slices.Index(layerOrder, p.placing) {
		panic(fmt.Sprintf("brain: the entry of %q reads the value of place %q, which is not below it in the layer order", p.placing, place))
	}
	v, ok := p.values[place]
	if !ok || !p.wired[place] {
		return t
	}
	t, ok = v.(T)
	if !ok {
		panic(fmt.Sprintf("brain: the value of place %q is a %T, not the type asked", place, v))
	}
	return t
}

// wire builds the entries of the table in its order: the always part of an
// entry for every set, then the entry's wire when the persona names its
// feature (a package with no feature always). It leaves the lists of the
// features the persona does not name empty but for their always rows and
// stops.
func (b *Brain) wire(table []featureEntry) {
	p := &b.parts
	p.wired = make(map[string]bool, len(table))
	for _, e := range table {
		p.placing = e.place
		named := e.feature == 0 || b.cfg.Persona.Has(e.feature) || e.also != 0 && b.cfg.Persona.Has(e.also)
		if named {
			p.wired[e.place] = true
		}
		if e.always != nil {
			b.rules.always = e.feature
			e.always(b)
			b.rules.always = 0
		}
		if e.wire != nil && named {
			e.wire(b)
		}
	}
	p.placing = ""
}
