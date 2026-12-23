package sevensigns

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// weightMap is a travel map whose CP Potion weighs 25 and Greater CP Potion 100.
func weightMap() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		EtcItems: map[int32]datapack.EtcItem{},
		Items: map[int32]datapack.Item{
			itemCPPotion:        {Type: "EtcItem", Weight: 25},
			itemGreaterCPPotion: {Type: "EtcItem", Weight: 100},
		},
	}, botclient.SupplyConfig{})
}

// TestPriestAmount holds the units a CP row buys: what the stock lacks in whole
// units, bounded by the Ancient Adena, the adena past the shop's reserve (the tax
// ingredient), the weight left, and the server's caps (the priest stop's rows of
// multisell 500, the shop's list as shopPage has it).
func TestPriestAmount(t *testing.T) {
	ancient := func(n int32) botclient.Item { return stack(ancientObj, itemAncientAdena, n) }
	adena := func(n int32) botclient.Item { return stack(adenaObj, adenaID, n) }
	tests := []struct {
		name   string
		items  []botclient.Item
		setup  func(r *rig)
		page   func(l *botclient.MultiSellList)
		item   int32
		wantID int32
		want   int32
	}{
		{name: "Greater: the lack in whole Greater", items: []botclient.Item{ancient(100000), adena(100000)}, item: itemGreaterCPPotion, wantID: greaterRow, want: 10},
		{name: "Greater: bounded by Ancient Adena", items: []botclient.Item{ancient(1799), adena(100000)}, item: itemGreaterCPPotion, wantID: greaterRow, want: 2},
		{name: "Greater: bounded by the tax", items: []botclient.Item{ancient(100000), adena(149)}, item: itemGreaterCPPotion, wantID: greaterRow, want: 2},
		{
			name: "Greater: the adena past the shop's reserve", items: []botclient.Item{ancient(100000), adena(1149)}, item: itemGreaterCPPotion, wantID: greaterRow, want: 2,
			setup: func(r *rig) {
				r.persona.Shop.KeepAdena = 1000
				r.s.d.Shop = shop.New(shop.Deps{World: r.world, Persona: r.persona})
			},
		},
		{
			name: "plain: what is left", items: []botclient.Item{ancient(100000), adena(100000), stack(900, itemGreaterCPPotion, 9)},
			item: itemCPPotion, wantID: cpRow, want: 4,
		},
		{
			name: "plain: above the refill threshold still", items: []botclient.Item{ancient(100000), adena(100000), stack(900, itemCPPotion, 37)},
			item: itemCPPotion, wantID: cpRow, want: 3,
		},
		{
			name: "Greater: less than one Greater short", items: []botclient.Item{ancient(100000), adena(100000), stack(900, itemCPPotion, 37)},
			item: itemGreaterCPPotion, wantID: greaterRow,
		},
		{name: "no Ancient Adena", items: []botclient.Item{adena(100000)}, item: itemCPPotion, wantID: cpRow},
		{
			name: "weight under the limit", items: []botclient.Item{ancient(100000), adena(100000)}, item: itemCPPotion, wantID: cpRow, want: 8,
			setup: func(r *rig) {
				r.persona.Supply.BuyLoad = 0
				r.world.Self.Load, r.world.Self.MaxLoad = 1800, 2000
				r.s.d.Cfg.Travel = weightMap()
			},
		},
		{
			name: "the server's cap", items: []botclient.Item{ancient(1 << 30), adena(1 << 30)}, item: itemCPPotion, wantID: cpRow, want: multisell.MaxAmount,
			setup: func(r *rig) { r.persona.PvP.CPStock = 20000 },
		},
		{
			name: "a non-stackable row: one", items: []botclient.Item{ancient(100000), adena(100000)}, item: itemCPPotion, wantID: cpRow, want: 1,
			page: func(l *botclient.MultiSellList) {
				for i := range l.Entries {
					l.Entries[i].Stackable = false
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The stop starts on the holdings of a bot that lacks the whole stock;
			// the holdings under test are put in the bag once the list is in.
			r := stopRig(t, ancient(100000), adena(100000))
			if a, ok := r.rule(t0.Add(time.Second)); !ok || a.Kind() != botclient.ActBypass {
				t.Fatalf("rule = %v %v, want the link to multisell 500", a.Kind(), ok)
			}
			page := shopPage(priestListID)
			if tt.page != nil {
				tt.page(&page)
			}
			r.list(page, t0.Add(time.Second))
			clear(r.world.Inventory.Items)
			for _, it := range tt.items {
				r.carry(it.ObjectID, it.TemplateID, it.Count)
			}
			if tt.setup != nil {
				tt.setup(r)
			}
			e, n := r.s.priestAmount(tt.item)
			if n != tt.want || (e == nil || e.ID != tt.wantID) {
				t.Fatalf("priestAmount = entry %+v, %d, want entry %d, %d", e, n, tt.wantID, tt.want)
			}
		})
	}

	t.Run("no such row", func(t *testing.T) {
		r := stopRig(t, stack(ancientObj, itemAncientAdena, 100000), stack(adenaObj, adenaID, 100000))
		r.rule(t0.Add(time.Second))
		page := shopPage(priestListID)
		page.Entries = page.Entries[:2] // the CP Potion row and the soul packs
		r.list(page, t0.Add(time.Second))
		if e, n := r.s.priestAmount(itemGreaterCPPotion); e != nil || n != 0 {
			t.Fatalf("priestAmount = %+v, %d, want none", e, n)
		}
	})
}
