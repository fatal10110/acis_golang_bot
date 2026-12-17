package brain

import (
	"fmt"
	"reflect"
	"time"
)

// The per-event record (facts.Record) is the kernel's: Brain.rec, reset by
// events to the zero Record at the start of each event, not of each batch. A
// derived event's list runs inside the list of the event that caused it, so
// it reads and writes the same record: the gatekeeper flag its own warp's
// handler sets is read by a later handler of the same list, and a session's
// end set from a derived handler (Record.Stop) ends the emitting list, the
// event's list and the batch.

// emit runs the list of the derived event v (a value of a type of
// derivedKinds) here, at the point of the handler that emits it, and returns
// when the list is done or the record's stop flag ended it. v takes no
// template. It panics for a type no derived list names: that is a feature's
// mistake the kernel test finds at once.
func (b *Brain) emit(v any, now time.Time) {
	hs, ok := b.lists.derived[reflect.TypeOf(v)]
	if !ok {
		panic(fmt.Sprintf("brain: %T is no derived event", v))
	}
	for _, h := range hs {
		h(v, now)
		if b.rec.Stop {
			return
		}
	}
}
