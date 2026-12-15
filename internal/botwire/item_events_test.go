package botwire

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// bareFrame is a packet that is its opcode alone, as the server writes it.
func bareFrame(encode func(*wire.Writer)) []byte {
	var w wire.Writer
	encode(&w)
	return w.Bytes()
}

// itemCases are well-formed frames of the item, shop, store, trade,
// warehouse, multisell and workshop packets, and the events the brain gets
// for them. A list with no rows is nil for the inventory and the trade
// window and empty for every other window, as the brain has always had it.
func itemCases() []struct {
	name string
	raw  []byte
	want Event
} {
	at := location.Location{X: 900, Y: 20, Z: -5}
	pt := Point{X: 900, Y: 20, Z: -5}

	potion := gameserver.ItemRow{
		ItemInfo: gameserver.ItemInfo{Category: 4, ObjectID: 0x30000001, ItemID: 1061, Count: 20, SubCategory: 5},
		ManaLeft: -1,
	}
	sword := gameserver.ItemRow{
		ItemInfo: gameserver.ItemInfo{
			ObjectID: 0x30000002, ItemID: 2369, Count: 1, SubCategory: 1, CustomType1: 6,
			Equipped: true, BodyPart: 0x4000, Enchant: 3, CustomType2: 2,
		},
		Augmentation: 77, ManaLeft: 90,
	}
	potionItem := Item{ObjectID: 0x30000001, TemplateID: 1061, Count: 20, Category: 4, SubCategory: 5, ManaLeft: -1}
	swordItem := Item{
		ObjectID: 0x30000002, TemplateID: 2369, Count: 1, SubCategory: 1, CustomType1: 6,
		Equipped: true, BodySlot: 0x4000, Enchant: 3, CustomType2: 2, Augmentation: 77, ManaLeft: 90,
	}

	trade := gameserver.TradeItem{
		Category: 1, ObjectID: 0x40000004, ItemID: 2369, Count: 2, SubCategory: 3, CustomType1: 6,
		BodyPart: 128, Enchant: 7, CustomType2: 8,
	}
	tradeRow := TradeItem{
		Category: 1, ObjectID: 0x40000004, TemplateID: 2369, Count: 2, SubCategory: 3, CustomType1: 6,
		BodySlot: 128, Enchant: 7, CustomType2: 8,
	}

	book := gameserver.ShopItem{TradeItem: trade, Price: 110}
	shopRow := ShopItem{
		Category: 1, ObjectID: 0x40000004, TemplateID: 2369, Count: 2, SubCategory: 3,
		BodySlot: 128, Enchant: 7, Price: 110,
	}

	// The warehouse rows carry the augmentation as a low and a high int32.
	stored := []gameserver.WarehouseItem{
		{TradeItem: trade, Augmentation: 0x00020004},
		{TradeItem: trade, Augmentation: -0x0000fffc},
	}
	storedRow := WarehouseItem{
		Category: 1, ObjectID: 0x40000004, TemplateID: 2369, Count: 2, SubCategory: 3, CustomType1: 6,
		BodySlot: 128, Enchant: 7, CustomType2: 8,
	}
	augmented, negative := storedRow, storedRow
	augmented.Augmentation = 2<<32 | 4
	negative.Augmentation = -1<<32 | 4

	sellItem := gameserver.StoreSellItem{SubCategory: 5, ObjectID: 102, ItemID: 1867, Count: 10, Enchant: 3, BodyPart: 128, Price: 700}
	// A candidate row's one price is the template's reference price.
	candidate := StoreItem{Type2: 5, ObjectID: 102, TemplateID: 1867, Count: 10, Enchant: 3, BodySlot: 128, Price: 700, ReferencePrice: 700}
	listing := gameserver.StoreSellListing{StoreSellItem: sellItem, ReferencePrice: 1000}
	listed := candidate
	listed.ReferencePrice = 1000

	buyItem := gameserver.StoreBuyItem{ItemID: 2370, Enchant: 3, Count: 25, ReferencePrice: 1000, BodyPart: 128, SubCategory: 2}
	wantedCandidate := BuyStoreItem{TemplateID: 2370, Enchant: 3, Count: 25, ReferencePrice: 1000, BodySlot: 128, Type2: 2}
	wantedListed, offered := wantedCandidate, wantedCandidate
	wantedListed.Price = 900
	offered.ObjectID, offered.Price, offered.Wanted = 210, 900, 30

	offers := []gameserver.ManufactureRecipe{{RecipeID: 7, Cost: 300}, {RecipeID: 1, Cost: 100}}
	offerRows := []WorkshopOffer{{RecipeID: 7, Cost: 300}, {RecipeID: 1, Cost: 100}}

	return []struct {
		name string
		raw  []byte
		want Event
	}{
		{"ItemList", serverFrame(gameserver.EncodeItemList, gameserver.ItemList{ShowWindow: true, Items: []gameserver.ItemRow{potion, sword}}), ItemList{ShowWindow: true, Items: []Item{potionItem, swordItem}}},
		{"ItemList empty", serverFrame(gameserver.EncodeItemList, gameserver.ItemList{}), ItemList{}},
		{
			"InventoryUpdate",
			serverFrame(gameserver.EncodeInventoryUpdate, gameserver.InventoryUpdate{Changes: []gameserver.ItemChange{{State: 2, ItemRow: potion}, {State: 3, ItemRow: sword}}}),
			InventoryUpdate{Changes: []ItemChange{{ItemModified, potionItem}, {ItemRemoved, swordItem}}},
		},
		{"InventoryUpdate empty", serverFrame(gameserver.EncodeInventoryUpdate, gameserver.InventoryUpdate{}), InventoryUpdate{}},
		{"ExAutoSoulShot", serverFrame(gameserver.EncodeExAutoSoulShot, gameserver.ExAutoSoulShot{ItemID: 1835, Enabled: true}), ExAutoSoulShot{TemplateID: 1835, Enabled: true}},
		{"ExAutoSoulShot disabled", serverFrame(gameserver.EncodeExAutoSoulShot, gameserver.ExAutoSoulShot{ItemID: 2509}), ExAutoSoulShot{TemplateID: 2509}},
		{
			"ExStorageMaxCount",
			serverFrame(gameserver.EncodeExStorageMaxCount, gameserver.ExStorageMaxCount{Inventory: 100, Warehouse: 120, Freight: 20, PrivateSell: 4, PrivateBuy: 5, DwarfRecipe: 50, CommonRecipe: 60}),
			ExStorageMaxCount{Inventory: 100, Warehouse: 120, Freight: 20, SellStore: 4, BuyStore: 5, DwarfRecipe: 50, CommonRecipe: 60},
		},
		{"ChooseInventoryItem", serverFrame(gameserver.EncodeChooseInventoryItem, gameserver.ChooseInventoryItem{ItemID: 955}), ChooseInventoryItem{ScrollItemID: 955}},
		{"EnchantResult", serverFrame(gameserver.EncodeEnchantResult, gameserver.EnchantResult{Result: wireconst.EnchantResult(EnchantBrokenNoCrystals)}), EnchantResult{Code: EnchantBrokenNoCrystals}},

		{
			"SpawnItem",
			serverFrame(gameserver.EncodeSpawnItem, gameserver.SpawnItem{ObjectID: 0x40000001, ItemID: adenaID, At: at, Stackable: true, Count: 120}),
			SpawnItem{Item: GroundItem{ObjectID: 0x40000001, TemplateID: adenaID, Pos: pt, Stackable: true, Count: 120}},
		},
		{
			"DropItem",
			serverFrame(gameserver.EncodeDropItem, gameserver.DropItem{DropperID: npcID, ObjectID: 7, ItemID: 2369, At: at, Count: 1}),
			DropItem{DropperID: npcID, Item: GroundItem{ObjectID: 7, TemplateID: 2369, Pos: pt, Count: 1}},
		},
		{"GetItem", serverFrame(gameserver.EncodeGetItem, gameserver.GetItem{PickerID: pcID, ObjectID: 7, At: at}), GetItem{PickerID: pcID, ObjectID: 7, Pos: pt}},

		// A sold-out product of limited stock is counted, not written.
		{"BuyList", serverFrame(gameserver.EncodeBuyList, gameserver.BuyList{Money: 5000, ListID: 29, Count: 2, Items: []gameserver.ShopItem{book}}), BuyList{Money: 5000, ListID: 29, Items: []ShopItem{shopRow}}},
		{"BuyList empty", serverFrame(gameserver.EncodeBuyList, gameserver.BuyList{ListID: 14}), BuyList{ListID: 14, Items: []ShopItem{}}},
		{"SellList", serverFrame(gameserver.EncodeSellList, gameserver.SellList{Money: 300, Items: []gameserver.ShopItem{book}}), SellList{Money: 300, Items: []ShopItem{shopRow}}},
		{"SellList empty", serverFrame(gameserver.EncodeSellList, gameserver.SellList{Money: 300}), SellList{Money: 300, Items: []ShopItem{}}},
		{
			"MultiSellList",
			serverFrame(gameserver.EncodeMultiSellList, gameserver.MultiSellList{ListID: 52469, Page: 2, Last: true, Entries: []gameserver.MultiSellEntry{{
				Number: 34, Stackable: true,
				Products:    []gameserver.MultiSellProduct{{ItemID: 6579, BodyPart: 0x4000, SubCategory: 5, Count: 1, Enchant: 3}},
				Ingredients: []gameserver.MultiSellIngredient{{ItemID: 5575, SubCategory: 4, Count: 600, Enchant: 2}, {ItemID: 57, SubCategory: 4, Count: 50}},
			}}}),
			MultiSellList{ListID: 52469, Page: 2, Finished: true, PageSize: 40, Entries: []MultiSellEntry{{
				ID: 34, Stackable: true,
				Products:    []MultiSellItem{{ItemID: 6579, BodySlot: 0x4000, Type2: 5, Count: 1, Enchant: 3}},
				Ingredients: []MultiSellItem{{ItemID: 5575, Type2: 4, Count: 600, Enchant: 2}, {ItemID: 57, Type2: 4, Count: 50}},
			}}},
		},
		{"MultiSellList bare entry", serverFrame(gameserver.EncodeMultiSellList, gameserver.MultiSellList{ListID: 9, Page: 1, Entries: []gameserver.MultiSellEntry{{Number: 1}}}), MultiSellList{ListID: 9, Page: 1, PageSize: 40, Entries: []MultiSellEntry{{ID: 1, Products: []MultiSellItem{}, Ingredients: []MultiSellItem{}}}}},
		{"MultiSellList empty", serverFrame(gameserver.EncodeMultiSellList, gameserver.MultiSellList{ListID: 9, Page: 1, Last: true}), MultiSellList{ListID: 9, Page: 1, Finished: true, PageSize: 40, Entries: []MultiSellEntry{}}},

		{
			"WarehouseDepositList",
			serverFrame(gameserver.EncodeWarehouseDepositList, gameserver.WarehouseDepositList{Type: 2, Adena: 5000, Items: stored}),
			WarehouseDepositList{Type: 2, Adena: 5000, Items: []WarehouseItem{augmented, negative}},
		},
		{
			"WarehouseWithdrawList",
			serverFrame(gameserver.EncodeWarehouseWithdrawList, gameserver.WarehouseWithdrawList{Type: 1, Adena: 70, Items: stored[:1]}),
			WarehouseWithdrawList{Type: 1, Adena: 70, Items: []WarehouseItem{augmented}},
		},
		{"WarehouseWithdrawList empty", serverFrame(gameserver.EncodeWarehouseWithdrawList, gameserver.WarehouseWithdrawList{Type: 1}), WarehouseWithdrawList{Type: 1, Items: []WarehouseItem{}}},

		{
			"PrivateStoreManageListSell",
			serverFrame(gameserver.EncodePrivateStoreManageListSell, gameserver.PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []gameserver.StoreSellItem{sellItem}, Listed: []gameserver.StoreSellListing{listing}}),
			PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []StoreItem{candidate}, Listed: []StoreItem{listed}},
		},
		{
			"PrivateStoreManageListSell empty",
			serverFrame(gameserver.EncodePrivateStoreManageListSell, gameserver.PrivateStoreManageListSell{OwnerID: selfID, Packaged: true}),
			PrivateStoreManageListSell{OwnerID: selfID, Packaged: true, Candidates: []StoreItem{}, Listed: []StoreItem{}},
		},
		{
			"PrivateStoreListSell",
			serverFrame(gameserver.EncodePrivateStoreListSell, gameserver.PrivateStoreListSell{OwnerID: selfID, Packaged: true, BuyerAdena: 5000, Items: []gameserver.StoreSellListing{listing}}),
			PrivateStoreListSell{OwnerID: selfID, Packaged: true, BuyerAdena: 5000, Items: []StoreItem{listed}},
		},
		{"PrivateStoreMsgSell", serverFrame(gameserver.EncodePrivateStoreMsgSell, gameserver.PrivateStoreMsgSell{OwnerID: selfID, Title: "Loot for sale"}), PrivateStoreMsgSell{OwnerID: selfID, Title: "Loot for sale"}},
		{
			"PrivateStoreManageListBuy",
			serverFrame(gameserver.EncodePrivateStoreManageListBuy, gameserver.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 5000, Candidates: []gameserver.StoreBuyItem{buyItem}, Listed: []gameserver.StoreBuyListing{{StoreBuyItem: buyItem, Price: 900}}}),
			PrivateStoreManageListBuy{OwnerID: selfID, Adena: 5000, Candidates: []BuyStoreItem{wantedCandidate}, Listed: []BuyStoreItem{wantedListed}},
		},
		{
			"PrivateStoreManageListBuy empty",
			serverFrame(gameserver.EncodePrivateStoreManageListBuy, gameserver.PrivateStoreManageListBuy{OwnerID: selfID}),
			PrivateStoreManageListBuy{OwnerID: selfID, Candidates: []BuyStoreItem{}, Listed: []BuyStoreItem{}},
		},
		{
			"PrivateStoreListBuy",
			serverFrame(gameserver.EncodePrivateStoreListBuy, gameserver.PrivateStoreListBuy{OwnerID: gmID, SellerAdena: 70, Offers: []gameserver.StoreBuyOffer{{ObjectID: 210, StoreBuyItem: buyItem, Price: 900, Wanted: 30}}}),
			PrivateStoreListBuy{OwnerID: gmID, SellerAdena: 70, Items: []BuyStoreItem{offered}},
		},
		{"PrivateStoreListBuy empty", serverFrame(gameserver.EncodePrivateStoreListBuy, gameserver.PrivateStoreListBuy{OwnerID: gmID}), PrivateStoreListBuy{OwnerID: gmID, Items: []BuyStoreItem{}}},
		{"PrivateStoreMsgBuy", serverFrame(gameserver.EncodePrivateStoreMsgBuy, gameserver.PrivateStoreMsgBuy{OwnerID: gmID, Title: "Buying thread"}), PrivateStoreMsgBuy{OwnerID: gmID, Title: "Buying thread"}},

		{
			"RecipeShopManageList",
			serverFrame(gameserver.EncodeRecipeShopManageList, gameserver.RecipeShopManageList{OwnerID: selfID, Adena: 5000, Book: []int32{1, 7}, Offered: offers}),
			RecipeShopManageList{OwnerID: selfID, Adena: 5000, Dwarven: true, Book: []WorkshopRecipe{{1, 1}, {7, 2}}, Offered: offerRows},
		},
		{
			"RecipeShopManageList common, empty",
			serverFrame(gameserver.EncodeRecipeShopManageList, gameserver.RecipeShopManageList{OwnerID: selfID, Common: true}),
			RecipeShopManageList{OwnerID: selfID, Book: []WorkshopRecipe{}, Offered: []WorkshopOffer{}},
		},
		{
			"RecipeShopSellList",
			serverFrame(gameserver.EncodeRecipeShopSellList, gameserver.RecipeShopSellList{CrafterID: gmID, MP: 180, MaxMP: 240, Adena: 900, Recipes: offers}),
			RecipeShopSellList{CrafterID: gmID, MP: 180, MaxMP: 240, CustomerAdena: 900, Offered: offerRows},
		},
		{"RecipeShopItemInfo", serverFrame(gameserver.EncodeRecipeShopItemInfo, gameserver.RecipeShopItemInfo{CrafterID: gmID, RecipeID: 7, MP: 180, MaxMP: 240}), RecipeShopItemInfo{CrafterID: gmID, RecipeID: 7, MP: 180, MaxMP: 240}},
		{"RecipeShopMsg", serverFrame(gameserver.EncodeRecipeShopMsg, gameserver.RecipeShopMsg{OwnerID: gmID, Name: "Arrows made"}), RecipeShopMsg{OwnerID: gmID, Title: "Arrows made"}},
		{"RecipeBookItemList", serverFrame(gameserver.EncodeRecipeBookItemList, gameserver.RecipeBookItemList{MaxMP: 100, Recipes: []int32{1, 20}}), RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{1, 20}}},
		{"RecipeBookItemList common, empty", serverFrame(gameserver.EncodeRecipeBookItemList, gameserver.RecipeBookItemList{Common: true, MaxMP: 50}), RecipeBookItemList{MaxMP: 50, Recipes: []int32{}}},
		{
			"RecipeItemMakeInfo",
			serverFrame(gameserver.EncodeRecipeItemMakeInfo, gameserver.RecipeItemMakeInfo{RecipeID: 300, Common: true, MP: 10, MaxMP: 90, Status: RecipeMadeNone}),
			RecipeItemMakeInfo{RecipeID: 300, MP: 10, MaxMP: 90, Status: RecipeMadeNone},
		},

		{"SendTradeRequest", serverFrame(gameserver.EncodeSendTradeRequest, gameserver.SendTradeRequest{SenderID: pcID}), SendTradeRequest{SenderID: pcID}},
		{"TradeStart", serverFrame(gameserver.EncodeTradeStart, gameserver.TradeStart{PartnerID: pcID, Items: []gameserver.TradeItem{trade}}), TradeStart{PartnerID: pcID, Items: []TradeItem{tradeRow}}},
		{"TradeStart empty", serverFrame(gameserver.EncodeTradeStart, gameserver.TradeStart{PartnerID: pcID}), TradeStart{PartnerID: pcID}},
		{"TradeOwnAdd", serverFrame(gameserver.EncodeTradeOwnAdd, gameserver.TradeOwnAdd{Item: trade}), TradeOwnAdd{Item: tradeRow}},
		{"TradeOtherAdd", serverFrame(gameserver.EncodeTradeOtherAdd, gameserver.TradeOtherAdd{Item: trade}), TradeOtherAdd{Item: tradeRow}},
		{
			"TradeItemUpdate",
			serverFrame(gameserver.EncodeTradeItemUpdate, gameserver.TradeItemUpdate{Changes: []gameserver.TradeChange{{Mode: 3, Item: trade}, {Mode: 2, Item: trade}}}),
			TradeItemUpdate{Items: []TradeAvail{{Mode: 3, Item: tradeRow}, {Mode: 2, Item: tradeRow}}},
		},
		{"TradeItemUpdate empty", serverFrame(gameserver.EncodeTradeItemUpdate, gameserver.TradeItemUpdate{}), TradeItemUpdate{}},
		{"TradePressOwnOk", bareFrame(gameserver.EncodeTradePressOwnOk), TradePressOwnOk{}},
		{"TradePressOtherOk", bareFrame(gameserver.EncodeTradePressOtherOk), TradePressOtherOk{}},
		{"SendTradeDone settled", serverFrame(gameserver.EncodeSendTradeDone, gameserver.SendTradeDone{Success: true}), SendTradeDone{Success: true}},
		{"SendTradeDone cancelled", serverFrame(gameserver.EncodeSendTradeDone, gameserver.SendTradeDone{}), SendTradeDone{}},
	}
}

// TestDecodeItemEvent: each packet's fields reach the event the brain gets,
// and a frame one byte short or long is refused.
func TestDecodeItemEvent(t *testing.T) {
	for _, tt := range itemCases() {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := DecodeEvent(tt.raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v, %v", got, ok, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("DecodeEvent = %#v, want %#v", got, tt.want)
			}
			if len(tt.raw) > 1 {
				if _, _, err := DecodeEvent(tt.raw[:len(tt.raw)-1]); err == nil {
					t.Error("a frame one byte short decoded")
				}
			}
			if _, _, err := DecodeEvent(append(bytes.Clone(tt.raw), 0)); err == nil {
				t.Error("a frame one byte long decoded")
			}
		})
	}
}

// TestDecodeExtendedDropped: an extended frame with no decoder for its
// sub-opcode, or too short to carry one, is dropped unparsed.
func TestDecodeExtendedDropped(t *testing.T) {
	for _, raw := range [][]byte{
		{0xfe},
		{0xfe, 0x12},
		{0xfe, 0x1b, 0x00, 1, 2, 3}, // ExSendManorList's sub-opcode
		{0xfe, 0x49, 0x00},          // ExUseSharedGroupItem, too short for its layout
		{0xfe, 0x12, 0x01, 1, 2, 3}, // 0x0112: only the low byte matches
	} {
		if ev, ok, err := DecodeEvent(raw); ok || err != nil {
			t.Errorf("DecodeEvent(% x) = %v, %v, %v; want dropped", raw, ev, ok, err)
		}
	}
}
