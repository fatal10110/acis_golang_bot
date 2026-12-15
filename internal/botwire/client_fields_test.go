package botwire

import (
	"reflect"
	"testing"

	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
)

// fields is the fields the shared decoder dec reads from frame.
func fields[T any](dec func([]byte) (T, error), frame []byte) func() (any, error) {
	return func() (any, error) { return dec(frame) }
}

// rows is fields for a decoder with a row cap.
func rows[T any](dec func([]byte, int) (T, error), frame []byte) func() (any, error) {
	return func() (any, error) { return dec(frame, 8) }
}

// TestClientEncoderFields checks that each encoder the specs' decoder does
// not read puts its arguments in the shared struct's matching fields. The
// values of one call differ, so a swapped pair fails.
func TestClientEncoderFields(t *testing.T) {
	tests := []struct {
		name string
		got  func() (any, error)
		want any
	}{
		{"RequestDuelStart", fields(gameclient.DecodeRequestDuelStart, EncodeRequestDuelStart("bot7", true)), gameclient.RequestDuelStart{Target: "bot7", Party: true}},
		{"RequestDuelAnswerStart", fields(gameclient.DecodeRequestDuelAnswerStart, EncodeRequestDuelAnswerStart(true, false)), gameclient.RequestDuelAnswerStart{Party: true}},
		{"RequestDuelAnswerStart accepted", fields(gameclient.DecodeRequestDuelAnswerStart, EncodeRequestDuelAnswerStart(false, true)), gameclient.RequestDuelAnswerStart{Accepted: true}},
		{"SetPrivateStoreMsgSell", fields(gameclient.DecodeStoreMessage, EncodeSetPrivateStoreMsgSell("sell")), gameclient.StoreMessage{Text: "sell"}},
		{"SetPrivateStoreMsgBuy", fields(gameclient.DecodeStoreMessage, EncodeSetPrivateStoreMsgBuy("buy")), gameclient.StoreMessage{Text: "buy"}},
		{"RequestRecipeShopMessageSet", fields(gameclient.DecodeStoreMessage, EncodeRequestRecipeShopMessageSet("craft")), gameclient.StoreMessage{Text: "craft"}},
		{
			"SetPrivateStoreListBuy", rows(gameclient.DecodeSetPrivateStoreListBuy, EncodeSetPrivateStoreListBuy([]BuyListRow{{TemplateID: 1, Enchant: 2, Count: 3, Price: 4}})),
			gameclient.SetPrivateStoreListBuy{Items: []gameclient.StoreBuyRow{{ItemID: 1, Enchant: 2, Count: 3, Price: 4}}},
		},
		{
			"RequestPrivateStoreSell", rows(gameclient.DecodeRequestPrivateStoreSell, EncodeRequestPrivateStoreSell(9, []SaleRow{{Object: 1, TemplateID: 2, Enchant: 3, Count: 4, Price: 5}})),
			gameclient.RequestPrivateStoreSell{StoreID: 9, Items: []gameclient.StoreSaleRow{{ObjectID: 1, ItemID: 2, Enchant: 3, Count: 4, Price: 5}}},
		},
		{
			"SetPrivateStoreListSell", rows(gameclient.DecodeSetPrivateStoreListSell, EncodeSetPrivateStoreListSell(true, []StoreRow{{Object: 1, Count: 2, Price: 3}})),
			gameclient.SetPrivateStoreListSell{Packaged: true, Items: []gameclient.StoreSellRow{{ObjectID: 1, Count: 2, Price: 3}}},
		},
		{
			"RequestPrivateStoreBuy", rows(gameclient.DecodeRequestPrivateStoreBuy, EncodeRequestPrivateStoreBuy(9, []StoreRow{{Object: 1, Count: 2, Price: 3}})),
			gameclient.RequestPrivateStoreBuy{StoreID: 9, Items: []gameclient.StorePurchaseRow{{ObjectID: 1, Count: 2, Price: 3}}},
		},
		{
			"SendWarehouseDepositList", rows(gameclient.DecodeSendWarehouseDepositList, EncodeWarehouseRequest(opcode.GameClientSendWarehouseDeposit, []WarehouseRow{{Object: 1, Count: 2}})),
			gameclient.SendWarehouseDepositList{Items: []gameclient.ItemRequest{{ObjectID: 1, Count: 2}}},
		},
		{
			"SendWarehouseWithdrawList", rows(gameclient.DecodeSendWarehouseWithdrawList, EncodeWarehouseRequest(opcode.GameClientSendWarehouseWithdraw, []WarehouseRow{{Object: 3, Count: 4}})),
			gameclient.SendWarehouseWithdrawList{Items: []gameclient.ItemRequest{{ObjectID: 3, Count: 4}}},
		},
		{
			"RequestRecipeShopListSet", rows(gameclient.DecodeRequestRecipeShopListSet, EncodeRequestRecipeShopListSet([]WorkshopOffer{{RecipeID: 1, Cost: 2}})),
			gameclient.RequestRecipeShopListSet{Items: []gameclient.RecipeShopRow{{RecipeID: 1, Cost: 2}}},
		},
		{"RequestRecipeShopMakeInfo", fields(gameclient.DecodeRequestRecipeShopMakeInfo, EncodeRequestRecipeShopMakeInfo(1, 2)), gameclient.RequestRecipeShopMakeInfo{CrafterID: 1, RecipeID: 2}},
		{"RequestRecipeShopMakeItem", fields(gameclient.DecodeRequestRecipeShopMakeItem, EncodeRequestRecipeShopMakeItem(1, 2)), gameclient.RequestRecipeShopMakeItem{CrafterID: 1, RecipeID: 2}},
		{"RequestRecipeBookOpen dwarven", fields(gameclient.DecodeRequestRecipeBookOpen, EncodeRequestRecipeBookOpen(true)), gameclient.RequestRecipeBookOpen{Dwarven: true}},
		{"RequestRecipeBookOpen common", fields(gameclient.DecodeRequestRecipeBookOpen, EncodeRequestRecipeBookOpen(false)), gameclient.RequestRecipeBookOpen{}},
		{"SendBypassBuildCmd", fields(gameclient.DecodeSendBypassBuildCmd, EncodeSendBypassBuildCmd("admin")), gameclient.SendBypassBuildCmd{Command: "admin"}},
		{"RequestJoinPledge", fields(gameclient.DecodeRequestJoinPledge, EncodeRequestJoinPledge(1, 2)), gameclient.RequestJoinPledge{TargetID: 1, PledgeType: 2}},
		{"RequestHennaEquip", fields(gameclient.DecodeRequestHennaEquip, EncodeRequestHennaEquip(5)), gameclient.RequestHennaSymbol{SymbolID: 5}},
		{"RequestHennaUnequip", fields(gameclient.DecodeRequestHennaUnequip, EncodeRequestHennaUnequip(6)), gameclient.RequestHennaSymbol{SymbolID: 6}},
		{"RequestCrystallizeItem", fields(gameclient.DecodeRequestCrystallizeItem, EncodeRequestCrystallizeItem(1, 2)), gameclient.RequestCrystallizeItem{ObjectID: 1, Count: 2}},
		{"RequestDestroyItem", fields(gameclient.DecodeRequestDestroyItem, EncodeRequestDestroyItem(1, 2)), gameclient.RequestDestroyItem{ObjectID: 1, Count: 2}},
		{"RequestEnchantItem", fields(gameclient.DecodeRequestEnchantItem, EncodeRequestEnchantItem(7)), gameclient.RequestEnchantItem{ObjectID: 7}},
		{"RequestOustPartyMember", fields(gameclient.DecodeRequestOustPartyMember, EncodeRequestOustPartyMember("bot7")), gameclient.TargetName{Name: "bot7"}},
		{"RequestChangePartyLeader", fields(gameclient.DecodeRequestChangePartyLeader, EncodeRequestChangePartyLeader("bot8")), gameclient.TargetName{Name: "bot8"}},
		{"RequestExMPCCShowPartyMembersInfo", fields(gameclient.DecodeRequestExMPCCShowPartyMembersInfo, EncodeRequestExMPCCShowPartyMembersInfo(11)), gameclient.RequestExMPCCShowPartyMembersInfo{PartyLeaderID: 11}},
		{"RequestListPartyWaiting", fields(gameclient.DecodeRequestListPartyWaiting, EncodeRequestListPartyWaiting(1, 2, 3)), gameclient.RequestListPartyWaiting{Auto: 1, Location: 2, LevelMode: 3}},
		{
			"RequestManagePartyRoom", fields(gameclient.DecodeRequestManagePartyRoom, EncodeRequestManagePartyRoom(1, 2, 3, 4, 5, "room")),
			gameclient.RequestManagePartyRoom{RoomID: 1, MaxMembers: 2, MinLevel: 3, MaxLevel: 4, Loot: 5, Title: "room"},
		},
		{"RequestJoinPartyRoom", fields(gameclient.DecodeRequestJoinPartyRoom, EncodeRequestJoinPartyRoom(1, 2, 3)), gameclient.RequestJoinPartyRoom{RoomID: 1, Location: 2, LevelMode: 3}},
		{"RequestWithdrawPartyRoom", fields(gameclient.DecodeRequestWithdrawPartyRoom, EncodeRequestWithdrawPartyRoom(4)), gameclient.PartyRoomRef{RoomID: 4}},
		{"RequestAskJoinPartyRoom", fields(gameclient.DecodeRequestAskJoinPartyRoom, EncodeRequestAskJoinPartyRoom("bot9")), gameclient.TargetName{Name: "bot9"}},
	}
	for _, tt := range tests {
		got, err := tt.got()
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: read %#v, %v, want %#v", tt.name, got, err, tt.want)
		}
	}
}
