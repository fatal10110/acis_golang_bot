package botclient

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// A keeper is one the warehouse visit can use only if a page the visit reads
// links a warehouse: not a freightman, nor a keeper without a page (#1259).
// The pages are shaped as data/html/warehouse's.
func TestTravelMapKeepersByPage(t *testing.T) {
	link := func(cmd string) string { return `<a action="bypass -h npc_%objectId%_` + cmd + `">x</a>` }
	dir := t.TempDir()
	pages := map[string]string{
		// 30005: the links on the first page.
		"30005.htm": link("DepositP") + link("DepositC"),
		// 30083: behind a chat page.
		"30083.htm":   link("Chat 1") + link("Chat 2"),
		"30083-1.htm": link("TerritoryStatus") + link("Chat 0"),
		"30083-2.htm": link("WithdrawP") + link("Chat 0"),
		// 31225: private only, a sorted withdrawal.
		"31225.htm": link("WithdrawP_1"),
		// 30054: a freightman.
		"30054.htm":   link("Chat 1") + link("Quest"),
		"30054-1.htm": link("WithdrawF") + link("Chat 0"),
	}
	if err := os.Mkdir(filepath.Join(dir, "warehouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range pages {
		if err := os.WriteFile(filepath.Join(dir, "warehouse", name), []byte("<html><body>"+body+"</body></html>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dp := &datapack.Datapack{HTML: loadHTML(t, dir), NPCs: map[int32]datapack.NPC{}}
	spawns := make(map[int32][]Point)
	// 31374 has no page.
	for _, id := range []int32{30005, 30083, 31225, 30054, 31374} {
		dp.NPCs[id] = datapack.NPC{ID: id, Type: npcTypeWarehouseKeeper}
		spawns[id] = []Point{{}}
	}
	want := map[int32]bool{30005: true, 30083: true, 31225: true}
	if got := warehouseKeepers(dp, spawns); !maps.Equal(got, want) {
		t.Errorf("keepers = %v, want %v", got, want)
	}
}
