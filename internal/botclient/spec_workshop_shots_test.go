package botclient_test

// The spec of a workshop past its load through its own shots (#1725,
// docs/new-brain/workshop.md "Unload"), on the new brain: the present brain
// unloads nothing.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() { registerSpecs(TestSpecWorkshopBanksShots) }

const (
	shotStockShot      int32 = 1463
	shotStockShotObj   int32 = 231
	shotStockWeaponObj int32 = 230
	shotStockWeight    int32 = 3
)

// Features: workshop, warehouse, shots.
//
// A workshop past the half-speed band through the shots of its own weapon
// deposits as many as bring it under two fifths of its weight limit, so its town
// spell ends under the band, but keeps a trip's worth (6551 of a D blunt of two
// soulshots) where the weight under 45 % of the limit holds it, else what that
// holds, and never under a quarter of the trip; one under the band banks no shot.
func TestSpecWorkshopBanksShots(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain unloads nothing")
	}
	for _, tt := range []struct {
		name  string
		load  int32
		shots int32
		want  int32
	}{
		{name: "past the band", load: 70000, shots: 20000, want: 10001},
		{name: "what the weight leaves room for", load: 56000, shots: 8000, want: 3667},
		{name: "never under a quarter of a trip", load: 70000, shots: 8000, want: 6363},
		{name: "under the band", load: 49000, shots: 20000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			at := botclient.Point{X: 7000}
			cfg := loadConfig(&at)
			botclient.SetShotStockWeapon(cfg.Travel)
			botclient.SetWeights(cfg.Travel, map[int32]int32{shotStockShot: shotStockWeight})
			weapon := stack(shotStockWeaponObj, botclient.ShotStockWeapon, 1)
			weapon.Equipped, weapon.BodySlot = true, 0x0080
			bag := []botclient.Item{weapon, stack(shotStockShotObj, shotStockShot, tt.shots)}
			s := workshopLooks(t, cfg, at, bag, nil, loadSelf(tt.load))
			if tt.want == 0 {
				for _, f := range s.played(3 * time.Minute) {
					if f.Rule == "warehouse" {
						t.Fatalf("the warehouse rule wrote %x under the band", f.Frame)
					}
				}
				return
			}
			s.keeperVisit(3*time.Minute, "DepositP")
			s.feed(botclient.WarehouseDepositList{Type: 1, Items: depositItems(bag[1:])})
			depositWant(t, s.withdrawFrame(time.Minute), botwire.WarehouseRow{Object: shotStockShotObj, Count: tt.want})
		})
	}
}
