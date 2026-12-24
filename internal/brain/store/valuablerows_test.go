package store

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// vrig is a merchant carrying valuables over a real ledger: the sword and the helm released (their
// rounds went past MaxRounds), a stone unreleased, the floors and the budget left the valuables'.
type vrig struct {
	*srig
	book   *botclient.Valuables
	left   int64
	floors map[int32]int64
	sold   []int64
}

func valKey(t int32) botclient.ValuableKey { return botclient.NewValuableKey(t, 0) }

func newValuablesRig(t testing.TB, items ...botclient.Item) *vrig {
	t.Helper()
	s := newSessionRig(t, nil, items...)
	s.cfg.Persona.Valuables.Enabled = true
	s.cfg.Persona.Store.MaxRows = 5
	v := &vrig{srig: s, book: botclient.NewValuables(), left: 10000, floors: map[int32]int64{swordT: 1000, helmT: 400, stoneT: 50}}
	carried := map[botclient.ValuableKey]botclient.CarriedUnits{}
	for _, it := range items {
		if it.TemplateID != adenaID {
			carried[valKey(it.TemplateID)] = botclient.NewCarriedUnits(int64(it.Count), []int32{it.ObjectID})
		}
	}
	v.book.Sync(carried, func(botclient.ValuableKey) int64 { return 100 }, t0)
	for k, e := range v.book.Entries() {
		if k.Template() != stoneT {
			e.SetRounds(9)
		}
	}
	v.book.CapEntries(botclient.ValuablePolicy{MaxRounds: 3, HoldRows: 100, HoldValue: 1 << 40}, nil)
	h := s.rig.s.Hooks()
	h.Released = func(it botclient.Item) bool { return v.book.Released(valKey(it.TemplateID)) }
	h.ValuablesLeft = func() int64 { return v.left }
	s.ss.r.ByScore = func(keep func(*botclient.ValuableEntry) bool) []botclient.ValuableKey {
		var ks []botclient.ValuableKey
		for k, e := range v.book.Entries() {
			if keep(e) {
				ks = append(ks, k)
			}
		}
		// The sword scores over the helm: the lower template first.
		slices.SortFunc(ks, func(a, b botclient.ValuableKey) int { return cmp.Compare(a.Template(), b.Template()) })
		return ks
	}
	s.ss.r.ValuableFloor = func(k botclient.ValuableKey) int64 { return v.floors[k.Template()] }
	s.ss.r.AddSold = func(n int64) { v.sold = append(v.sold, n) }
	h.ValuableRows, h.ValuablesSold = s.ss.ValuableRows, s.ss.ValuablesSold
	return v
}

func (v *vrig) cands(items ...botclient.Item) []botclient.StoreItem {
	var out []botclient.StoreItem
	for _, it := range items {
		out = append(out, cand(it))
	}
	return out
}

// TestValuableRows: by score, each candidate of a released entry at the entry's floor, a row's units
// at most ceil(left / floor) of the valuables budget left, the listed value taken off the budget and
// the adena room; at most MaxRows, none once the budget is spent.
func TestValuableRows(t *testing.T) {
	sword2 := botclient.Item{ObjectID: 9701, TemplateID: swordT, Count: 4}
	helm2 := botclient.Item{ObjectID: 9702, TemplateID: helmT, Count: 3}
	stone := botclient.Item{ObjectID: 9706, TemplateID: stoneT, Count: 9}
	tests := []struct {
		name  string
		setup func(v *vrig)
		room  int64
		want  []Row
	}{
		{name: "the dearest entry first, each at its floor", room: 1 << 30, want: []Row{{Object: 9701, Count: 4, Price: 1000}, {Object: 9702, Count: 3, Price: 400}}},
		{name: "the budget cuts the units and is spent by the first", room: 1 << 30, setup: func(v *vrig) { v.left = 2500 }, want: []Row{{Object: 9701, Count: 3, Price: 1000}}},
		{name: "the last unit covers the rest of the budget in part", room: 1 << 30, setup: func(v *vrig) { v.left = 1001 }, want: []Row{{Object: 9701, Count: 2, Price: 1000}}},
		{name: "no budget left", room: 1 << 30, setup: func(v *vrig) { v.left = 0 }},
		{name: "the adena room cuts the units", room: 2500, want: []Row{{Object: 9701, Count: 2, Price: 1000}, {Object: 9702, Count: 1, Price: 400}}},
		{name: "no room for a unit", room: 399},
		{name: "MaxRows", room: 1 << 30, setup: func(v *vrig) { v.cfg.Persona.Store.MaxRows = 1 }, want: []Row{{Object: 9701, Count: 4, Price: 1000}}},
		{name: "an entry with no floor is skipped", room: 1 << 30, setup: func(v *vrig) { v.floors[swordT] = 0 }, want: []Row{{Object: 9702, Count: 3, Price: 400}}},
		{name: "the valuables off", room: 1 << 30, setup: func(v *vrig) { v.cfg.Persona.Valuables.Enabled = false }},
		{name: "no travel map", room: 1 << 30, setup: func(v *vrig) { v.cfg.Travel = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := newValuablesRig(t, adena(1000), sword2, helm2, stone)
			if tt.setup != nil {
				tt.setup(v)
			}
			room := tt.room
			got := v.ss.ValuableRows(v.cands(sword2, helm2, stone), &room)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
			var listed int64
			for _, r := range got {
				listed += int64(r.Count) * int64(r.Price)
			}
			if room != tt.room-listed {
				t.Errorf("room %d, want %d less the %d listed", room, tt.room, listed)
			}
		})
	}
	t.Run("a candidate of another enchant is no row", func(t *testing.T) {
		v := newValuablesRig(t, adena(1000), sword2)
		it := sword2
		it.Enchant = 3
		v.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), it}}, t0)
		room := int64(1 << 30)
		if got := v.ss.ValuableRows(v.cands(it), &room); got != nil {
			t.Errorf("rows %+v of an enchanted sword, want none: its entry is another one", got)
		}
	})
	t.Run("a candidate not carried is no row", func(t *testing.T) {
		v := newValuablesRig(t, adena(1000), sword2)
		room := int64(1 << 30)
		if got := v.ss.ValuableRows([]botclient.StoreItem{{ObjectID: 1, TemplateID: swordT, Count: 1}}, &room); got != nil {
			t.Errorf("rows %+v, want none", got)
		}
	})
	t.Run("a released entry no longer carried is no row", func(t *testing.T) {
		v := newValuablesRig(t, adena(1000), sword2)
		keys := 0
		v.ss.r.ByScore = func(keep func(*botclient.ValuableEntry) bool) []botclient.ValuableKey {
			for _, e := range v.book.Entries() {
				if keep(e) {
					keys++
				}
			}
			return nil
		}
		room := int64(1 << 30)
		v.ss.ValuableRows(nil, &room)
		if keys != 1 {
			t.Errorf("the keep test took %d entries, want the released one carried", keys)
		}
		stone := botclient.Item{ObjectID: 9706, TemplateID: stoneT, Count: 1}
		v.book.Sync(map[botclient.ValuableKey]botclient.CarriedUnits{valKey(stoneT): botclient.NewCarriedUnits(1, []int32{9706}), valKey(swordT): botclient.NewCarriedUnits(0, nil)}, func(botclient.ValuableKey) int64 { return 1 }, t0)
		_ = stone
		keys = 0
		v.ss.ValuableRows(nil, &room)
		if keys != 0 {
			t.Errorf("the keep test took %d entries once the released one is not carried, want none", keys)
		}
	})
}

// TestValuablesSold: the adena the valuable rows sold goes to the valuables budget and each row counts
// one store sale, none when the sales brought no adena.
func TestValuablesSold(t *testing.T) {
	reg := botmetrics.NewRegistry()
	v := newValuablesRig(t, adena(1000))
	v.rig.s.d.Metrics = reg.NewBot()
	v.ss.ValuablesSold(300, 2)
	if !slices.Equal(v.sold, []int64{300}) {
		t.Errorf("sold told %v, want 300 once", v.sold)
	}
	if got := reg.Collect(t0).ValuablesSold[botmetrics.ViaStore]; got != 2 {
		t.Errorf("store sales counted %d, want one a row", got)
	}
	v.ss.ValuablesSold(0, 3)
	if got := reg.Collect(t0).ValuablesSold[botmetrics.ViaStore]; got != 2 {
		t.Errorf("store sales counted %d after sales of no adena, want none more", got)
	}
	if len(v.sold) != 2 || v.sold[1] != 0 {
		t.Errorf("sold told %v, want the zero told too", v.sold)
	}
	var off *Sessions
	off.ValuablesSold(1, 1)
	off.ValuableRows(nil, new(int64))
}
