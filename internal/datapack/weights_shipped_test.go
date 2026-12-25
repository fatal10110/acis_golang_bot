package datapack

import (
	"os"
	"slices"
	"testing"
)

// TestShippedItemInfosCoverTheTables checks, on the shipped datapack, that the
// weights the bots read from Infos (the travel map's table, #1560) agree with
// the ones Items and EtcItems carry: the loader copies one template weight into
// all three, and Infos holds every template of them.
func TestShippedItemInfosCoverTheTables(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	for id, it := range dp.Items {
		if got, ok := dp.Infos[id]; !ok || got.Weight != it.Weight {
			t.Errorf("Items[%d] weighs %d, Infos has %+v (%v)", id, it.Weight, got, ok)
		}
	}
	for id, it := range dp.EtcItems {
		if got, ok := dp.Infos[id]; !ok || got.Weight != it.Weight {
			t.Errorf("EtcItems[%d] weighs %d, Infos has %+v (%v)", id, it.Weight, got, ok)
		}
	}
	// The recipe scroll that dropped live on 2026-12-25, in neither table.
	if got, ok := dp.Infos[1786]; !ok || got.Weight != 30 {
		t.Errorf("Infos[1786] = %+v, %v; want the Recipe: Broad Sword weighing 30", got, ok)
	}
	if _, etc := dp.EtcItems[1786]; etc {
		t.Error("EtcItems holds recipe scroll 1786: the Infos fix is no longer needed")
	}
}

// TestShippedDropListsHaveWeights checks that every template an NPC drops,
// spoils, gives as a herb or as currency has a weight: the loot rule refuses
// an item whose template the weight table lacks, so a missing one is never
// picked up (#1560). It names the ones missing, and fails on any.
func TestShippedDropListsHaveWeights(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	var missing []int32
	seen, drops := make(map[int32]bool), 0
	for _, npc := range dp.NPCs {
		for _, cat := range npc.Drops {
			for _, d := range cat.Drops {
				drops++
				if _, ok := dp.Infos[d.ItemID]; !ok && !seen[d.ItemID] {
					missing = append(missing, d.ItemID)
				}
				seen[d.ItemID] = true
			}
		}
	}
	slices.Sort(missing)
	if drops == 0 {
		t.Fatal("the shipped datapack lists no drops")
	}
	if len(missing) > 0 {
		t.Errorf("%d of %d drop templates have no weight: %v", len(missing), len(seen), missing)
	}
	t.Logf("drop rows %d, templates %d", drops, len(seen))
}
