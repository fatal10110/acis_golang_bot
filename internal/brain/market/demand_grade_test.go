package market

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The next-grade fixture: a D-grade light armor set of a chest and legs a monster drops, and a head
// piece no source gives.
const (
	gradeChest = int32(92001)
	gradeLegs  = int32(92002)
	gradeHead  = int32(92003)
	gradeMob   = int32(92100)
)

// TestGradePieces holds the pieces a customer publishes for its next grade (DH3): the cheapest set of
// the class's armor kind at the grade past the Expertise skill, those with a reference price and a
// drop, spoil or craft source, each at its reference price as the most and the adena past the gear
// tier's floor as what it pays, lowest item first. None at the persona's top grade, with no
// travel map and with no board.
func TestGradePieces(t *testing.T) {
	const keep = 1000 // GearPolicy.KeepAdena, the gear tier's floor
	tests := []struct {
		name  string
		adena int32
		edit  func(r *rig)
		want  []botclient.GradePiece
	}{
		{name: "the set's hunted pieces", adena: keep + 2500, want: []botclient.GradePiece{gradePiece(gradeChest, 3000, 2500), gradePiece(gradeLegs, 400, 400)}},
		{name: "the adena past the floor bounds what it pays", adena: keep + 100, want: []botclient.GradePiece{gradePiece(gradeChest, 3000, 100), gradePiece(gradeLegs, 400, 100)}},
		{name: "below the floor it pays nothing", adena: keep - 1, want: []botclient.GradePiece{gradePiece(gradeChest, 3000, 0), gradePiece(gradeLegs, 400, 0)}},
		{name: "the persona's top grade is the current one", adena: keep + 2500, edit: func(r *rig) { r.p.Gear.MaxGrade = 0 }},
		{name: "no travel map", adena: keep + 2500, edit: func(r *rig) { r.cfg.Travel = nil }},
		{name: "no board", adena: keep + 2500, edit: func(r *rig) { r.cfg.Market = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dp := datapackOf()
			piece := func(id int32, part string, price int32) {
				dp.Items[id] = datapack.Item{ID: id, Type: "Armor", BodyPart: part, Kind: "LIGHT", Grade: 1, Price: price, Weight: 1}
				dp.Prices[id] = price
			}
			piece(gradeChest, "chest", 3000)
			piece(gradeLegs, "legs", 400)
			piece(gradeHead, "head", 200)
			dp.ArmorSets = map[int32]datapack.ArmorSet{gradeChest: {Name: "G", Chest: gradeChest, Legs: gradeLegs}}
			dp.NPCs[gradeMob] = datapack.NPC{ID: gradeMob, Type: "Monster", Drops: []datapack.DropCategory{
				// One category a drop: drops of 100 in one would leave the second none (#1556).
				{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: gradeChest, Min: 1, Max: 1, Chance: 100}}},
				{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: gradeLegs, Min: 1, Max: 1, Chance: 100}}},
			}}
			r := newRigDP(t, dp, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(tt.adena))
			r.p.Gear.MaxGrade = 5
			r.m.d.Build = func() facts.Build {
				return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}}}}}
			}
			r.cfg.Market = botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.m.gradePieces(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("gradePieces = %v, want %v", got, tt.want)
			}
		})
	}
}

// gradePiece is item at most, paid pays.
func gradePiece(item int32, most, pays int64) botclient.GradePiece {
	var p botclient.GradePiece
	p.SetItem(item)
	p.SetMost(most)
	p.SetPays(pays)
	return p
}
