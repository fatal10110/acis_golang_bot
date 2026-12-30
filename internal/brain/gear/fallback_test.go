package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestKeepsFallback: of the copies gear falls back to, one object is held.
func TestKeepsFallback(t *testing.T) {
	shots := []botclient.Item{wear(301, shotSword), stack(401, soulshotNone, 100)}
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		want  int32
	}{
		{name: "no shot source to run out", items: []botclient.Item{wear(301, swordA), carry(311, swordB)}},
		{name: "two copies for the carried shots: the lower object id", items: append([]botclient.Item{carry(312, swordB), carry(311, swordB)}, shots...), want: 311},
		{name: "two weapons for the carried shots: the better one", items: append([]botclient.Item{carry(311, swordA), carry(312, swordB)}, shots...), want: 312},
		{name: "two copies for a worn shadow weapon", items: []botclient.Item{shadowWorn(301), carry(312, swordB), carry(311, swordB)}, want: 311},
		{name: "a worn shadow weapon with none carried", items: []botclient.Item{shadowWorn(301)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, tt.items...)
			r.withShots(nil)
			var got []int32
			for id, it := range r.w.Inventory.Items {
				if r.g.KeepsFallback(it) {
					got = append(got, id)
				}
			}
			if tt.want == 0 && len(got) != 0 || tt.want != 0 && (len(got) != 1 || got[0] != tt.want) {
				t.Errorf("held %v, want %d", got, tt.want)
			}
			// A warehouse row has no object id and is never the one held.
			if r.g.KeepsFallback(botclient.Item{TemplateID: swordB, Count: 1}) {
				t.Error("an item with no object id is held")
			}
		})
	}
	var off *Gear
	if off.KeepsFallback(botclient.Item{ObjectID: 311, TemplateID: swordB}) {
		t.Error("the gear off holds a weapon")
	}
}
