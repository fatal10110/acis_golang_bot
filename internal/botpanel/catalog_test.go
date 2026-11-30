package botpanel

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func TestCatalogFallsBackToInfos(t *testing.T) {
	cat := NewCatalog(&datapack.Datapack{
		Items:    map[int32]datapack.Item{1: {ID: 1, Name: "Short Sword", Weight: 1600}},
		EtcItems: map[int32]datapack.EtcItem{1060: {ID: 1060, Name: "Lesser Healing Potion", Weight: 20}},
		Infos: map[int32]datapack.ItemInfo{
			1:    {Name: "Info Sword", Weight: 1},
			1060: {Name: "Info Potion", Weight: 1},
			57:   {Name: "Adena", Weight: 0},
			9999: {Name: "Odd Trinket", Weight: 35},
		},
	})
	tests := []struct {
		id         int32
		name       string
		known      bool
		wantWeight int32
	}{
		{id: 1, name: "Short Sword", known: true, wantWeight: 1600},
		{id: 1060, name: "Lesser Healing Potion", known: true, wantWeight: 20},
		{id: 57, name: "Adena", known: true},
		{id: 9999, name: "Odd Trinket", known: true, wantWeight: 35},
		{id: 4242, name: "item #4242"},
	}
	for _, tc := range tests {
		it, ok := cat.item(tc.id)
		if ok != tc.known || it.weight != tc.wantWeight {
			t.Errorf("item(%d) = %+v, %v; want known %v, weight %d", tc.id, it, ok, tc.known, tc.wantWeight)
		}
		if got := cat.itemName(tc.id); got != tc.name {
			t.Errorf("itemName(%d) = %q, want %q", tc.id, got, tc.name)
		}
	}
}

func TestInspectViewNamesAdena(t *testing.T) {
	cat := NewCatalog(&datapack.Datapack{Infos: map[int32]datapack.ItemInfo{57: {Name: "Adena"}}})
	in := botclient.Inspection{
		At:    time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC),
		Items: []botclient.Item{{ObjectID: 1, TemplateID: 57, Count: 900}, {ObjectID: 2, TemplateID: 4242, Count: 1}},
	}
	items := inspectViewOf(in, inspectFresh, cat).Inventory.Items
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if a := items[0]; a.Name != "Adena" || a.Weight == nil || *a.Weight != 0 {
		t.Errorf("Adena view = %+v, want name Adena and weight 0", a)
	}
	if u := items[1]; u.Name != "item #4242" || u.Weight != nil {
		t.Errorf("unknown view = %+v, want item #4242 without weight", u)
	}
}
