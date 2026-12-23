package brain

import (
	"fmt"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// needsList returns the brain's list of what the bot wants (NB7), building
// the empty list on first use. It is held in the values of the brain's parts
// apart from any place's (it is no entry of the table, and no place of the
// layer order), so two brains never share it. A feature adds to it on wiring;
// a reader reads it when it decides, all on the brain's goroutine.
func (b *Brain) needsList() *needs.List {
	const key = "needs"
	if v, ok := b.parts.values[key]; ok {
		return v.(*needs.List)
	}
	l := &needs.List{}
	if b.parts.values == nil {
		b.parts.values = make(map[string]any)
	}
	b.parts.values[key] = l
	return l
}

// needsAdd registers the provider of the feature at place in the brain's list
// on wiring: the provider's feature and layer are the place and its index in
// the layer order, which the base package cannot see. A place not in the
// layer order is a wiring bug and panics, as peek does. A Layer the caller
// sets is replaced: a lane that needs another order inside a tier registers
// with needsList().Add and its own Feature and Layer instead.
func (b *Brain) needsAdd(place string, p needs.Provider) {
	i := slices.Index(layerOrder, place)
	if i < 0 {
		panic(fmt.Sprintf("brain: needs from place %q, which is not in the layer order", place))
	}
	p.Feature, p.Layer = place, i
	b.needsList().Add(p)
}
