package gear

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSetPieceBeats holds a set's pieces to the set: with the chest and legs carried the
// bot wears the set over its robes, each piece beating the worn one, and the bonus of
// the set's skill is what the model adds for it.
func TestSetPieceBeats(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom), carry(311, setChest), carry(312, setLegs))
	if !r.g.Beats(setChest) || !r.g.Beats(setLegs) {
		t.Errorf("Beats(chest) = %v, Beats(legs) = %v, want both", r.g.Beats(setChest), r.g.Beats(setLegs))
	}
	w := r.g.Worn()
	if r.g.SetBonus(&w) != 0 {
		t.Error("a bonus for a set the bot does not wear")
	}
	whole := w
	whole[slotBody], whole[slotLegs] = r.w.Inventory.Items[311], r.w.Inventory.Items[312]
	if got := r.g.SetBonus(&whole); got <= 0 {
		t.Errorf("SetBonus of the set worn = %v, want above 0", got)
	}
	if r.g.Beats(robeTop) {
		t.Error("the worn robe beats itself")
	}
}

// TestKeepsForSet holds the piece of the set the bot buys towards: a carried chest is
// kept while the legs are sold, though it beats nothing alone; with Buy off, or for a
// piece of no set, nothing is kept.
func TestKeepsForSet(t *testing.T) {
	items := []botclient.Item{wear(301, robeTop), wear(302, robeBottom), carry(311, setChest), carry(313, weakTop), adena(100000)}
	r := newRig(t, mystic, mysticClass, items...)
	if !r.g.KeepsForSet(r.w.Inventory.Items[311]) {
		t.Error("the chest of the set the bot buys towards is not kept")
	}
	if r.g.KeepsForSet(r.w.Inventory.Items[313]) {
		t.Error("a piece of no set is kept for one")
	}
	if r.g.KeepsForSet(wear(301, robeTop)) {
		t.Error("a worn piece is kept for a set")
	}
	r.p.Gear.Buy = false
	if r.g.KeepsForSet(r.w.Inventory.Items[311]) {
		t.Error("a piece is kept for a set the bot does not buy")
	}
}

// TestPlanBuysTheSet holds the plan to the set whole: the missing legs are the goal, the
// set to buy, once the adena pays for them; the second call is the cached plan.
func TestPlanBuysTheSet(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom), carry(311, setChest), adena(100000))
	goal, set := r.g.Goal()
	if !slices.Equal(goal, []int32{setLegs}) || !slices.Equal(set, []int32{setLegs}) {
		t.Errorf("Goal = %v, %v, want the set's legs", goal, set)
	}
	// Past the reserve floor the set is not within reach: the plan saves for nothing.
	r = newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom), carry(311, setChest), adena(1500))
	if _, set := r.g.Goal(); len(set) != 0 {
		t.Errorf("a set the adena does not reach is planned: %v", set)
	}
}

// TestRowSets holds the bot's sets: its best set is the first, and the second needs
// another set the model values higher against a harmless monster.
func TestRowSets(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom), carry(311, setChest), carry(312, setLegs))
	w := r.g.Worn()
	sets, n := r.g.rowSets(&w)
	if n != 1 || sets[0].pieces[slotBody] != setChest || sets[0].pieces[slotLegs] != setLegs {
		t.Errorf("rowSets = %v, %d, want the one set", sets, n)
	}
	if !r.g.isSet(&sets[0]) {
		t.Error("the set is no set")
	}
	if r.g.SpareSetPiece(r.w.Inventory.Items[311]) {
		t.Error("a piece is spare with a single set")
	}
}

// TestSecondSetBuy holds the second set's purchase: none while the warehouse is unknown,
// or the first set is not owned, or the adena does not pay; else its missing pieces.
func TestSecondSetBuy(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom))
	w := r.g.Worn()
	var sets [2]setPlan
	sets[0].pieces[slotBody] = setChest
	sets[1].pieces[slotBody], sets[1].missing[slotBody] = 92201, true
	if got := r.g.secondBuy(&w, &sets, 2, 100000, 0); got != nil {
		t.Errorf("secondBuy with the warehouse unknown = %v", got)
	}
	r.hook.Warehouse = func() botclient.WarehouseStatus { return botclient.WarehouseStatus{Known: true} }
	r.rebuild()
	if got := r.g.secondBuy(&w, &sets, 1, 100000, 0); got != nil {
		t.Errorf("secondBuy with one set = %v", got)
	}
	first := sets
	first[0].missing[slotBody] = true
	if got := r.g.secondBuy(&w, &first, 2, 100000, 0); got != nil {
		t.Errorf("secondBuy with the first set not owned = %v", got)
	}
	if got := r.g.secondBuy(&w, &sets, 2, 100000, 0); !slices.Equal(got, []int32{92201}) {
		t.Errorf("secondBuy = %v, want the missing piece", got)
	}
	if got := missingOf(&sets[1]); !slices.Equal(got, []int32{92201}) {
		t.Errorf("missingOf = %v", got)
	}
}

// TestStoredPieces holds the warehouse's set pieces: unknown, none; known, each set piece
// of a grade the bot wears once, by template, and no other item.
func TestStoredPieces(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom))
	if got := r.g.storedPieces(); got != nil {
		t.Errorf("storedPieces with the warehouse unknown = %v", got)
	}
	r.hook.Warehouse = func() botclient.WarehouseStatus {
		return botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{
			{ObjectID: 5, TemplateID: setChest, Count: 1},
			{ObjectID: 6, TemplateID: setChest, Count: 1},
			{ObjectID: 7, TemplateID: robeTop, Count: 1},
			{ObjectID: 8, TemplateID: setLegs, Count: 1, Augmentation: 1},
		}}
	}
	r.rebuild()
	got := r.g.storedPieces()
	if len(got) != 1 || got[setChest].ObjectID != 5 || got[setChest].BodySlot != part(setChest) {
		t.Errorf("storedPieces = %v, want the one set chest, object 5", got)
	}
	r.g.Refuse(setChest)
	if got := r.g.storedPieces(); len(got) != 0 {
		t.Errorf("a refused piece is stored: %v", got)
	}
}

// TestSetsUnknown holds the look the second set waits for: unknown while one of two sets
// is held whole and the other not.
func TestSetsUnknown(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(301, robeTop), carry(311, setChest), carry(312, setLegs))
	w := r.g.Worn()
	var sets [2]setPlan
	sets[0].pieces[slotBody], sets[0].pieces[slotLegs] = setChest, setLegs
	sets[1].pieces[slotBody] = 92201
	if !r.g.setsUnknown(&w, &sets, 2) {
		t.Error("two sets, one held whole and the other not, with the warehouse unknown: not unknown")
	}
	if r.g.setsUnknown(&w, &sets, 1) {
		t.Error("one set is unknown")
	}
}

// TestSpotMobs holds the monsters a set model values against: those with combat stats,
// by template, each by how many the spot declares.
func TestSpotMobs(t *testing.T) {
	mon := func(npc int32, n int, hp, pdef float64) datapack.Mob {
		return datapack.Mob{NPCID: npc, Count: n, Level: 20, Combat: datapack.Combat{HP: hp, PDef: pdef, PAtk: 5}}
	}
	sp := datapack.Spot{Monsters: []datapack.Mob{mon(1, 3, 100, 50), mon(2, 0, 100, 50), mon(3, 2, 0, 50), mon(1, 4, 100, 50), mon(4, 1, 100, 0), mon(5, 2, 200, 60)}}
	got := spotMobs(&sp)
	if len(got) != 2 || got[0].n != 7 || got[1].n != 2 {
		t.Errorf("spotMobs = %v, want two kinds of 7 and 2", got)
	}
	var zero charmodel.Profile
	if got[0].p == zero {
		t.Error("a monster kind has no profile")
	}
}
