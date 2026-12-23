package botclient_test

// The slots of a warehouse (depositRows): while the contents are known from
// the withdrawal list of the same request, a deposit sends no row of a new
// kind past the slots free, and its rows that join a stack the warehouse
// holds always go. The limits are the server's (WarehouseLimit,
// ClanWarehouseSlots): 150 for a clan warehouse at least, 100 for a private
// one and 120 for a dwarf's.

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// whCrowded plays a request that withdraws five of the twenty animal skins a
// warehouse holds among held items in all, and then deposits rows, to the
// deposit list. The warehouse is private or the clan's.
func whCrowded(t *testing.T, private bool, self botclient.UserInfo, held int, deposit ...botclient.WarehouseRow) (*spec, *botmetrics.Registry) {
	t.Helper()
	asks := &whAsks{reqs: []botclient.WarehouseRequest{{
		Private: private, Reach: 1000, Withdraw: []botclient.WarehouseRow{{TemplateID: whSkins, Count: 5}}, Deposit: deposit,
	}, whLook}}
	kind, wlink, dlink := botclient.ClanWarehouse, "WithdrawC", "DepositC"
	if private {
		kind, wlink, dlink = whPrivate, "WithdrawP", "DepositP"
	}
	cfg, reg := whMetered(whConfig(t, asks))
	s := whBot(t, cfg, self, whItems()...)
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink(wlink))
	skins := botclient.WarehouseItem{ObjectID: 0x10000300, TemplateID: whSkins, Count: 20, SubCategory: 5}
	contents := []botclient.WarehouseItem{skins}
	for i := range held - 1 {
		contents = append(contents, botclient.WarehouseItem{ObjectID: 0x10001000 + int32(i), TemplateID: 30000 + int32(i), Count: 1})
	}
	s.feed(botclient.WarehouseWithdrawList{Type: kind, Adena: 1000, Items: contents})
	s.whWantRaw(10*time.Second, whWithdraw(botwire.WarehouseRow{Object: skins.ObjectID, Item: whSkins, Count: 5}))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 105, TemplateID: whSkins, Count: 5}}}})
	s.whWant(10*time.Second, botwire.ClientAction{ObjectID: whKeeper})
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink(dlink))
	s.feed(botclient.WarehouseDepositList{Type: kind, Adena: 1000, Items: []botclient.WarehouseItem{
		{ObjectID: 102, TemplateID: whSkins, Count: 10}, {ObjectID: 104, TemplateID: whShirt, Count: 1},
	}})
	return s, reg
}

// Features: warehouse.
//
// With the contents known and the warehouse full, a deposit of a kind it does
// not hold sends nothing and is counted as given up, full: at 150 kinds
// for a clan, 100 for a private warehouse and 120 for a dwarf's. One slot free
// takes it. A row that joins a stack the warehouse holds goes whatever the
// slots, the rows of new kinds with it left out.
func TestSpecWarehouseSlots(t *testing.T) {
	shirt := botclient.WarehouseRow{TemplateID: whShirt}
	skins := botclient.WarehouseRow{TemplateID: whSkins}
	dwarf := whSelf(true)
	dwarf.Race = botclient.RaceDwarf
	skinsRow := botwire.WarehouseRow{Object: 102, Item: whSkins, Count: 10}
	shirtRow := botwire.WarehouseRow{Object: 104, Item: whShirt, Count: 1}
	tests := []struct {
		name    string
		private bool
		self    botclient.UserInfo
		held    int
		deposit []botclient.WarehouseRow
		want    []botwire.WarehouseRow
	}{
		{name: "clan: a slot free", self: whSelf(true), held: 149, deposit: []botclient.WarehouseRow{shirt}, want: []botwire.WarehouseRow{shirtRow}},
		{name: "clan: full", self: whSelf(true), held: 150, deposit: []botclient.WarehouseRow{shirt}},
		{name: "clan: full, a stack joined", self: whSelf(true), held: 150, deposit: []botclient.WarehouseRow{shirt, skins}, want: []botwire.WarehouseRow{skinsRow}},
		{name: "private: a slot free", private: true, self: whSelf(true), held: 99, deposit: []botclient.WarehouseRow{shirt}, want: []botwire.WarehouseRow{shirtRow}},
		{name: "private: full", private: true, self: whSelf(true), held: 100, deposit: []botclient.WarehouseRow{shirt}},
		{name: "private dwarf: past a human's limit", private: true, self: dwarf, held: 100, deposit: []botclient.WarehouseRow{shirt}, want: []botwire.WarehouseRow{shirtRow}},
		{name: "private dwarf: full", private: true, self: dwarf, held: 120, deposit: []botclient.WarehouseRow{shirt}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := whCrowded(t, tt.private, tt.self, tt.held, tt.deposit...)
			if tt.want != nil {
				s.whWantRaw(10*time.Second, whDeposit(tt.want...))
				return
			}
			if !s.whSilent(30 * time.Second) {
				t.Fatal("a deposit into a full warehouse")
			}
			// The request ends there, and is counted as given up.
			if got := whGiveUps(reg, s.now); !maps.Equal(got, map[string]uint64{"warehouse/list/full": 1}) {
				t.Fatalf("give-ups = %v, want one full", got)
			}
		})
	}
}
