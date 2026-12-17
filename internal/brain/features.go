package brain

import (
	"errors"
	"fmt"
	"strings"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ErrMissingFeature is what New returns for a persona whose feature set names
// a feature the brain does not have (docs/new-brain.md, "A feature that is
// off": the constructor refuses it). It wraps the first such feature's name.
var ErrMissingFeature = errors.New("the brain lacks a feature the persona names")

// featureEntry is a feature the brain has: its place in the wiring order and
// the call that builds its value and registers its handlers, rules, filters,
// send hooks and stop calls on the brain. The kernel runs wire only for a
// feature the persona's set names, so the handlers of a feature that is off
// are absent from every list.
type featureEntry struct {
	feature botclient.Feature
	wire    func(b *Brain)
	// tags are the names the entry's feature packages carry in their specs'
	// "Features:" line (docs/new-brain.md section 2): the suite registers a
	// spec on the brain when each of its tags is one of the brain's (Tags).
	tags []string
}

// features is the table of the features the brain has, in the order they are
// wired: the layer order of docs/new-brain.md section 1 ("Layers"), lowest
// first, so a feature that calls a lower one finds it built. A feature
// package lands as one entry here. The kernel itself covers no feature: the
// table is empty until the first one is written, and the constructor then
// refuses every set that names a feature.
var features []featureEntry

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
		have[e.feature] = true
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

// wire builds the features the persona names, in the table's order, and
// leaves the lists of the others empty.
func (b *Brain) wire(table []featureEntry) {
	for _, e := range table {
		if b.cfg.Persona.Has(e.feature) {
			e.wire(b)
		}
	}
}
