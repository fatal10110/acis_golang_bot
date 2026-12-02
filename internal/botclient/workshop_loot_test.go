package botclient

import "testing"

// TestWorkshopKeepsLootToCrystallize (#948): the workshop's keep hook keeps
// the looted gear its craft step crystallizes, so the merchant's sale of
// junk never takes its Crystal D source first, and the craft step still
// crystallizes it; gear it cannot crystallize, worth less as crystals, or
// a customer asks for stays junk, and a bot of another preset keeps
// nothing for crystallizing.
func TestWorkshopKeepsLootToCrystallize(t *testing.T) {
	const obj int32 = 7300
	tests := []struct {
		name     string
		template int32
		level    int32
		demand   bool
		other    bool
		keep     bool
	}{
		{name: "D weapon at Artisan", template: czWeapon, level: 1, keep: true},
		{name: "no Crystallize", template: czWeapon},
		{name: "worth less as crystals", template: czBoots, level: 1},
		{name: "C weapon at Artisan", template: czCWeapon, level: 1},
		{name: "a customer asks for it", template: czWeapon, level: 1, demand: true},
		{name: "no workshop", template: czWeapon, level: 1, other: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			it := Item{ObjectID: obj, TemplateID: tt.template, Count: 1}
			b := crystalBrain(t, tt.level, it)
			if tt.demand {
				b.board.demand = []marketDemand{{demandPiece: demandPiece{item: tt.template, most: 1}}}
			}
			if tt.other {
				b.persona.Workshop.TownMax = 0
			}
			if got := b.hold(it).Keep; got != tt.keep {
				t.Errorf("hold keeps %v, want %v", got, tt.keep)
			}
			if _, junk := b.junk()[obj]; junk == tt.keep {
				t.Errorf("junk %v, want %v", junk, !tt.keep)
			}
			if got := b.unwantedGear(it); got != tt.keep {
				t.Errorf("unwantedGear %v, want %v: the craft step crystallizes what the hook keeps for it", got, tt.keep)
			}
		})
	}
}
