package market

import (
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// shippedWatch is the shipped datapack's spots and n of their monsters, evenly spread by id.
func shippedWatch(tb testing.TB, n int) ([]datapack.Spot, []int32) {
	tb.Helper()
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		tb.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		tb.Fatal(err)
	}
	spots := dp.Spots()
	var npcs []int32
	for i := range spots {
		for _, mob := range spots[i].Monsters {
			npcs = append(npcs, mob.NPCID)
		}
	}
	slices.Sort(npcs)
	npcs = slices.Compact(npcs)
	step := max(1, len(npcs)/n)
	var out []int32
	for i := 0; i < len(npcs) && len(out) < n; i += step {
		out = append(out, npcs[i])
	}
	return spots, out
}

// BenchmarkDriveKills is the spots of the drive's watched monsters over the shipped datapack's spots,
// every spot open (#1733): each monster has its kill time already and the bot has no navigation, so
// neither the fight model nor a path is in it.
func BenchmarkDriveKills(b *testing.B) {
	spots, watch := shippedWatch(b, 40)
	r := driveRig(b, nil, &botclient.DriveBoard{Watch: watch})
	open := make([]bool, len(spots))
	for i := range open {
		open[i] = true
	}
	var out []botclient.OrderKill
	for _, npc := range watch {
		out = append(out, botclient.OrderKill{NPC: npc, Seconds: 1})
	}
	b.ReportAllocs()
	for b.Loop() {
		r.m.driveKills(out, spots, open, map[int]bool{}, t0)
	}
}
