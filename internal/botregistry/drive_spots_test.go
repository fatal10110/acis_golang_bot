package botregistry

import (
	"math/rand/v2"
	"os"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// scanDriveSpots is driveSpots as it found them before the index: by reading every spot's monsters.
func scanDriveSpots(spots []datapack.Spot, npc int32) []botparty.OrderSpot {
	var out []botparty.OrderSpot
	for i := range spots {
		sp := &spots[i]
		var n, c float64
		for _, mob := range sp.Monsters {
			n += float64(mob.Count)
			if mob.NPCID == npc {
				c += float64(mob.Count)
			}
		}
		if c == 0 {
			continue
		}
		out = append(out, botparty.OrderSpot{
			Spot: sp.Maker, Share: c / n, Event: sp.Event,
			Center: botparty.Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z},
		})
	}
	return out
}

// sameDriveSpots holds driveSpots to the scan for every template of spots and one none holds, and
// returns the spots it compared. Shipped spots list no monster of count 0 (datapack's spots keep
// only a positive total), the one entry the index and a scan by template could tell apart.
func sameDriveSpots(t *testing.T, spots []datapack.Spot) (n int) {
	t.Helper()
	npcs := map[int32]bool{-1: true}
	for i := range spots {
		for _, mob := range spots[i].Monsters {
			npcs[mob.NPCID] = true
		}
	}
	for npc := range npcs {
		got, want := driveSpots(spots, npc), scanDriveSpots(spots, npc)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("template %d: %+v, want %+v", npc, got, want)
		}
		n += len(got)
	}
	return n
}

// TestDriveSpotsAsScan (#1733): over random spots, driveSpots are the spots a read of every spot
// finds, in spot order, with their share, event and centre.
func TestDriveSpotsAsScan(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 7))
	var n int
	for range 100 {
		spots := make([]datapack.Spot, 1+rng.IntN(12))
		for i := range spots {
			spots[i] = datapack.Spot{
				Maker: string(rune('a' + i)), Event: []string{"", "ssq_event"}[rng.IntN(2)],
				Center: datapack.Point{X: rng.Int32N(9000), Y: rng.Int32N(9000)}, Z: rng.Int32N(90),
			}
			for range rng.IntN(5) {
				// A count of 0 too, which holds nothing of the template.
				spots[i].Monsters = append(spots[i].Monsters, datapack.Mob{NPCID: 1 + rng.Int32N(6), Count: rng.IntN(4)})
			}
		}
		n += sameDriveSpots(t, spots)
	}
	if n < 500 {
		t.Fatalf("%d spots compared: too few", n)
	}
}

// TestDriveSpotsShipped: the same over the shipped datapack's spots, none of which lists a monster
// of count 0.
func TestDriveSpotsShipped(t *testing.T) {
	xml := os.Getenv("BOT_DATAPACK_XML")
	if xml == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		t.Fatal(err)
	}
	spots := dp.Spots()
	for i := range spots {
		for _, mob := range spots[i].Monsters {
			if mob.Count <= 0 {
				t.Fatalf("spot %q lists template %d with count %d", spots[i].Maker, mob.NPCID, mob.Count)
			}
		}
	}
	if n := sameDriveSpots(t, spots); n < 5000 {
		t.Fatalf("%d spots compared: too few", n)
	}
}
