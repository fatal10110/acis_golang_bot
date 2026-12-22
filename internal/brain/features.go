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
	wire    func(b *Brain)
	// always is the part of the feature that runs for every set, named or
	// not: its rows and stops, which the present brain runs whatever the
	// persona holds ("command", "stay", "duel", "siege leave", "store", and
	// the stop calls of the rows that hold a registry). It runs first, may
	// supply rows (supplyRule, supplyStoreRule) and stops (supplyStop) of the
	// entry's feature and nothing else, and builds for itself what they
	// read: the feature's value is not built when the set does not name it
	// (docs/new-brain.md, "A feature that is off"). A package with no feature
	// has none.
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
	"deathpenalty", "partyclaim", "prompts", "goal", "idle", "partybuffer", "party", "partyrooms", "shop",
	"supplytrip", "trade", "market", "warehouse", "gear", "dyes", "enchant", "multisell", "newbie", "sevensigns",
	"townhops", "training", "classchange", "crafting", "clan", "valuables", "workshop", "project", "store",
	"duels", "olympiad", "playerhunting", "partypvp", "arena", "siege", "kernel",
}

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
// layerOrder, two entries for a place, or an always part for a package that
// has no feature.
func layered(entries []featureEntry) []featureEntry {
	at := make(map[string]int, len(entries))
	for _, e := range entries {
		i := slices.Index(layerOrder, e.place)
		switch {
		case i < 0:
			panic(fmt.Sprintf("brain: the entry for place %q has no place in the layer order of docs/new-brain.md", e.place))
		case e.wire == nil && e.always == nil:
			panic(fmt.Sprintf("brain: the entry for place %q wires nothing", e.place))
		case e.feature == 0 && e.always != nil:
			panic(fmt.Sprintf("brain: the entry for place %q has no feature, so no always part", e.place))
		}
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

// wire builds the entries of the table in its order: the always part of an
// entry for every set, then the entry's wire when the persona names its
// feature (a package with no feature always). It leaves the lists of the
// features the persona does not name empty but for their always rows and
// stops.
func (b *Brain) wire(table []featureEntry) {
	for _, e := range table {
		if e.always != nil {
			b.rules.always = true
			e.always(b)
			b.rules.always = false
		}
		if e.wire != nil && (e.feature == 0 || b.cfg.Persona.Has(e.feature)) {
			e.wire(b)
		}
	}
}
