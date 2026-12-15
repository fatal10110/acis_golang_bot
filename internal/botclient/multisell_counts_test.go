package botclient

import "testing"

// TestMultisellCounts counts the dual list of newDualBrain's travel map:
// two rows, each making one gear template, both on the dual list; and
// nothing on a map without a reachable list.
func TestMultisellCounts(t *testing.T) {
	m := newDualBrain(t).cfg.Travel
	if got, want := m.MultisellCounts(), (MultisellCounts{Rows: 2, Items: 2, GearItems: 2, DualGear: len(m.dualGear)}); got != want || got.DualGear != 2 {
		t.Errorf("MultisellCounts = %+v, want %+v with 2 duals", got, want)
	}
	m.multisells = nil
	m.dualGear = nil
	if got := m.MultisellCounts(); got != (MultisellCounts{}) {
		t.Errorf("without lists MultisellCounts = %+v, want zero", got)
	}
}
