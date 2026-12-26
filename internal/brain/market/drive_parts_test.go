package market

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// wsPart is the boots' own part in the fixture: no merchant sells it, price 500.
const wsPart int32 = 9350

// partRig is the armor rig whose boots take eight of wsPart and the materials mats (chainX is the
// one a spawned merchant sells, wsOre one none sells), the part wanted by HuntShortfall, on a board
// whose drive holds the part (drive) or none.
func partRig(t *testing.T, mats []datapack.Ingredient, drive bool, edits ...func(*datapack.Datapack)) *rig {
	t.Helper()
	r := newArmorRigWith(t, func(dp *datapack.Datapack) {
		for _, e := range edits {
			e(dp)
		}
		rcp := dp.Recipes[wsBootsRcp]
		rcp.Materials = append([]datapack.Ingredient{{ItemID: wsPart, Count: 8}}, mats...)
		dp.Recipes[wsBootsRcp] = rcp
		dp.Prices[wsPart] = 500
	})
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
	r.cfg.Market = reg
	if drive {
		reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}})
	}
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{wsPart: true} }
	return r
}

// TestSpecWantPiecesPart: with the drive's board holding a part, a workshop wants it only when its
// target's chain lacks the part and nothing a merchant does not sell (the shop errand buys the
// rest): a part nobody can craft with is worth no hunt. With no board, or a board that holds no such
// part, it wants it as it did.
func TestSpecWantPiecesPart(t *testing.T) {
	sold := []datapack.Ingredient{{ItemID: chainX, Count: 3}}
	unsold := []datapack.Ingredient{{ItemID: wsOre, Count: 5}}
	// Another learned target that lacks a merchant's item only is no chain of the part's.
	other := func(dp *datapack.Datapack) {
		rcp := dp.Recipes[wsDearRcpA]
		rcp.Materials = []datapack.Ingredient{{ItemID: chainX, Count: 3}}
		dp.Recipes[wsDearRcpA] = rcp
	}
	tests := []struct {
		name  string
		mats  []datapack.Ingredient
		drive bool
		edits []func(*datapack.Datapack)
		want  bool
	}{
		{name: "the rest is a merchant's", mats: sold, drive: true, want: true},
		{name: "the rest no merchant sells", mats: unsold, drive: true},
		{name: "another target lacks only a merchant's item", mats: unsold, drive: true, edits: []func(*datapack.Datapack){other}},
		{name: "no drive: the want as it was", mats: unsold, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := partRig(t, tt.mats, tt.drive, tt.edits...)
			var got bool
			for _, w := range r.m.wantPieces() {
				got = got || w.Item() == wsPart
			}
			if got != tt.want {
				t.Fatalf("part wanted = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSpecDriveHuntPart: the claim's pack reading is a gate of every hunt that carries a recipe of
// the board or a part of it.
func TestSpecDriveHuntPart(t *testing.T) {
	r := partRig(t, nil, true)
	reg := r.cfg.Market
	reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}, Asks: []botclient.DriveAsk{{Scroll: 2203}}})
	for item, want := range map[int32]bool{wsPart: true, 2203: true, 1: false} {
		if got := r.m.driveHunt(&botclient.PartyHunt{Items: []int32{item}}); got != want {
			t.Errorf("driveHunt(%d) = %v, want %v", item, got, want)
		}
	}
}
