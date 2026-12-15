package botwire

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// TestSharedClientEncodersWriteTheSameBytes compares each client packet
// encoder, which now fills the shared module's struct, with the bot's copy of
// the layout it replaces, below, on the same input (#1144). Both go in the
// next commit.
func TestSharedClientEncodersWriteTheSameBytes(t *testing.T) {
	compared := 0
	same := func(name string, got, old []byte) {
		t.Helper()
		compared++
		if !bytes.Equal(got, old) {
			t.Errorf("%s: writes %x, the bot's copy wrote %x", name, got, old)
		}
	}
	ints := []int32{0, 1, 2, 57, 255, 256, 0x1234abcd, -1, math.MaxInt32, math.MinInt32}
	strs := []string{"", "bot7", "привет 世界 \U0001F600", "a b;c_d-e \"f\"", "nul\x00inside", strings.Repeat("x", 300)}
	bools := []bool{false, true}
	points := []Point{{}, {X: 1, Y: -2, Z: 3}, {X: math.MaxInt32, Y: math.MinInt32, Z: -1}}
	rowCounts := []int{0, 1, 2, 100}
	enchants := []uint16{0, 3, 255, 256, math.MaxUint16}

	// Packets of no field.
	same("Appearing", EncodeAppearing(), oldEncodeAppearing())
	same("RequestTargetCancel", EncodeRequestTargetCancel(), oldEncodeRequestTargetCancel())

	// Packets of one, two or three numbers: v, a and b run over ints, so every
	// field holds every value and neighbours differ.
	for i, v := range ints {
		a, b := ints[(i+1)%len(ints)], ints[(i+3)%len(ints)]
		same("RequestActionUse", EncodeRequestActionUse(v), oldEncodeRequestActionUse(v))
		same("RequestSocialAction", EncodeRequestSocialAction(v), oldEncodeRequestSocialAction(v))
		same("RequestRestartPoint", EncodeRequestRestartPoint(v), oldEncodeRequestRestartPoint(v))
		same("UseItem", EncodeUseItem(v), oldEncodeUseItem(v))
		same("TradeRequest", EncodeTradeRequest(v), oldEncodeTradeRequest(v))
		same("RequestUserCommand", EncodeRequestUserCommand(v), oldEncodeRequestUserCommand(v))
		same("RequestRecipeItemMakeSelf", EncodeRequestRecipeItemMakeSelf(v), oldEncodeRequestRecipeItemMakeSelf(v))
		same("RequestHennaEquip", EncodeRequestHennaEquip(v), oldEncodeRequestHennaEquip(v))
		same("RequestHennaUnequip", EncodeRequestHennaUnequip(v), oldEncodeRequestHennaUnequip(v))
		same("RequestSiegeAttackerList", EncodeRequestSiegeAttackerList(v), oldEncodeRequestSiegeAttackerList(v))
		same("RequestSiegeDefenderList", EncodeRequestSiegeDefenderList(v), oldEncodeRequestSiegeDefenderList(v))
		same("RequestEnchantItem", EncodeRequestEnchantItem(v), oldEncodeRequestEnchantItem(v))
		same("RequestExMPCCShowPartyMembersInfo", EncodeRequestExMPCCShowPartyMembersInfo(v), oldEncodeRequestExMPCCShowPartyMembersInfo(v))
		same("RequestWithdrawPartyRoom", EncodeRequestWithdrawPartyRoom(v), oldEncodeRequestWithdrawPartyRoom(v))
		same("AddTradeItem", EncodeAddTradeItem(v, a), oldEncodeAddTradeItem(v, a))
		same("RequestJoinPledge", EncodeRequestJoinPledge(v, a), oldEncodeRequestJoinPledge(v, a))
		same("RequestCrystallizeItem", EncodeRequestCrystallizeItem(v, a), oldEncodeRequestCrystallizeItem(v, a))
		same("RequestDestroyItem", EncodeRequestDestroyItem(v, a), oldEncodeRequestDestroyItem(v, a))
		same("RequestRecipeShopMakeInfo", EncodeRequestRecipeShopMakeInfo(v, a), oldEncodeRequestRecipeShopMakeInfo(v, a))
		same("RequestRecipeShopMakeItem", EncodeRequestRecipeShopMakeItem(v, a), oldEncodeRequestRecipeShopMakeItem(v, a))
		same("MultiSellChoose", EncodeMultiSellChoose(v, a, b), oldEncodeMultiSellChoose(v, a, b))
		same("RequestListPartyWaiting", EncodeRequestListPartyWaiting(v, a, b), oldEncodeRequestListPartyWaiting(v, a, b))
		same("RequestJoinPartyRoom", EncodeRequestJoinPartyRoom(v, a, b), oldEncodeRequestJoinPartyRoom(v, a, b))
		for _, op := range []byte{opcode.GameClientRequestAcquireSkillInfo, opcode.GameClientRequestAcquireSkill} {
			same("SkillRequest", EncodeSkillRequest(op, v, a, b), oldEncodeSkillRequest(op, v, a, b))
		}
		for _, p := range points {
			q := Point{X: p.Z, Y: p.X, Z: p.Y}
			same("MoveBackwardToLocation", EncodeMoveBackwardToLocation(p, q), oldEncodeMoveBackwardToLocation(p, q))
			same("Action", EncodeAction(v, p), oldEncodeAction(v, p))
			same("AttackRequest", EncodeAttackRequest(v, p), oldEncodeAttackRequest(v, p))
			same("ValidatePosition", EncodeValidatePosition(p, v), oldEncodeValidatePosition(p, v))
			same("RequestDropItem", EncodeRequestDropItem(v, a, p), oldEncodeRequestDropItem(v, a, p))
		}
		for _, f := range bools {
			same("RequestMagicSkillUse", EncodeRequestMagicSkillUse(v, f), oldEncodeRequestMagicSkillUse(v, f))
			same("RequestAutoSoulShot", EncodeRequestAutoSoulShot(v, f), oldEncodeRequestAutoSoulShot(v, f))
			same("DlgAnswer", EncodeDlgAnswer(v, f, a), oldEncodeDlgAnswer(v, f, a))
		}
	}

	for _, f := range bools {
		same("AnswerTradeRequest", EncodeAnswerTradeRequest(f), oldEncodeAnswerTradeRequest(f))
		same("TradeDone", EncodeTradeDone(f), oldEncodeTradeDone(f))
		same("RequestAnswerJoinPledge", EncodeRequestAnswerJoinPledge(f), oldEncodeRequestAnswerJoinPledge(f))
		same("RequestAnswerJoinParty", EncodeRequestAnswerJoinParty(f), oldEncodeRequestAnswerJoinParty(f))
		same("AnswerJoinPartyRoom", EncodeAnswerJoinPartyRoom(f), oldEncodeAnswerJoinPartyRoom(f))
		same("RequestRecipeBookOpen", EncodeRequestRecipeBookOpen(f), oldEncodeRequestRecipeBookOpen(f))
		same("RequestDuelAnswerStart", EncodeRequestDuelAnswerStart(f, !f), oldEncodeRequestDuelAnswerStart(f, !f))
		same("RequestDuelAnswerStart", EncodeRequestDuelAnswerStart(f, f), oldEncodeRequestDuelAnswerStart(f, f))
	}

	for i, s := range strs {
		v, other := ints[i], strs[(i+1)%len(strs)]
		// A Say2 of the whisper channel is left out: the copy wrote no
		// recipient, which the server cannot read, the shared layout writes
		// an empty one, and no caller says on it (a tell is Say2Tell).
		for _, channel := range []int32{ChatAll, ChatShout, ChatTrade, 4, -1} {
			same("Say2", EncodeSay2(s, channel), oldEncodeSay2(s, channel))
		}
		same("Say2 tell", EncodeSay2Tell(other, s), oldEncodeSay2Tell(other, s))
		same("RequestBypassToServer", EncodeRequestBypassToServer(s), oldEncodeRequestBypassToServer(s))
		same("SendBypassBuildCmd", EncodeSendBypassBuildCmd(s), oldEncodeSendBypassBuildCmd(s))
		same("SetPrivateStoreMsgBuy", EncodeSetPrivateStoreMsgBuy(s), oldEncodeSetPrivateStoreMsgBuy(s))
		same("SetPrivateStoreMsgSell", EncodeSetPrivateStoreMsgSell(s), oldEncodeSetPrivateStoreMsgSell(s))
		same("RequestRecipeShopMessageSet", EncodeRequestRecipeShopMessageSet(s), oldEncodeRequestRecipeShopMessageSet(s))
		same("RequestOustPartyMember", EncodeRequestOustPartyMember(s), oldEncodeRequestOustPartyMember(s))
		same("RequestChangePartyLeader", EncodeRequestChangePartyLeader(s), oldEncodeRequestChangePartyLeader(s))
		same("RequestAskJoinPartyRoom", EncodeRequestAskJoinPartyRoom(s), oldEncodeRequestAskJoinPartyRoom(s))
		same("RequestJoinParty", EncodeRequestJoinParty(s, v), oldEncodeRequestJoinParty(s, v))
		same("RequestManagePartyRoom", EncodeRequestManagePartyRoom(1, v, 3, 4, 5, s), oldEncodeRequestManagePartyRoom(1, v, 3, 4, 5, s))
		same("RequestManagePartyRoom", EncodeRequestManagePartyRoom(v, 2, v, 4, v, s), oldEncodeRequestManagePartyRoom(v, 2, v, 4, v, s))
		for _, f := range bools {
			same("RequestDuelStart", EncodeRequestDuelStart(s, f), oldEncodeRequestDuelStart(s, f))
		}
	}

	for _, n := range rowCounts {
		var buyList []BuyListRow
		var sales []SaleRow
		var buys []BuyRow
		var sells []SellRow
		var warehouse []WarehouseRow
		var store []StoreRow
		var offers []WorkshopOffer
		for i := range n {
			v := func(k int) int32 { return ints[(i+k)%len(ints)] }
			e := enchants[i%len(enchants)]
			buyList = append(buyList, BuyListRow{TemplateID: v(0), Enchant: e, Count: v(1), Price: v(2)})
			sales = append(sales, SaleRow{Object: v(0), TemplateID: v(1), Enchant: e, Count: v(2), Price: v(3)})
			buys = append(buys, BuyRow{Item: v(0), Count: v(1)})
			sells = append(sells, SellRow{Object: v(0), Item: v(1), Count: v(2)})
			warehouse = append(warehouse, WarehouseRow{Object: v(0), Count: v(1)})
			store = append(store, StoreRow{Object: v(0), Count: v(1), Price: v(2)})
			offers = append(offers, WorkshopOffer{RecipeID: v(0), Cost: v(1)})
		}
		same("SetPrivateStoreListBuy", EncodeSetPrivateStoreListBuy(buyList), oldEncodeSetPrivateStoreListBuy(buyList))
		same("RequestPrivateStoreSell", EncodeRequestPrivateStoreSell(9, sales), oldEncodeRequestPrivateStoreSell(9, sales))
		same("RequestBuyItem", EncodeRequestBuyItem(30001, buys), oldEncodeRequestBuyItem(30001, buys))
		same("RequestSellItem", EncodeRequestSellItem(30001, sells), oldEncodeRequestSellItem(30001, sells))
		for _, op := range []byte{opcode.GameClientSendWarehouseDeposit, opcode.GameClientSendWarehouseWithdraw} {
			same("WarehouseRequest", EncodeWarehouseRequest(op, warehouse), oldEncodeWarehouseRequest(op, warehouse))
		}
		for _, f := range bools {
			same("SetPrivateStoreListSell", EncodeSetPrivateStoreListSell(f, store), oldEncodeSetPrivateStoreListSell(f, store))
		}
		same("RequestPrivateStoreBuy", EncodeRequestPrivateStoreBuy(9, store), oldEncodeRequestPrivateStoreBuy(9, store))
		same("RequestRecipeShopListSet", EncodeRequestRecipeShopListSet(offers), oldEncodeRequestRecipeShopListSet(offers))
	}
	if compared < 500 {
		t.Fatalf("compared %d frames, want the whole sweep", compared)
	}
	t.Logf("compared %d frames", compared)
}

// The bot's copy of the layouts, as it was before this commit.

func oldEncodeMoveBackwardToLocation(to, origin Point) []byte {
	w := wire.NewPacketWriter(opcode.GameClientMoveBackwardToLocation)
	writePoint(w, to)
	writePoint(w, origin)
	w.WriteInt32(MoveByMouse)
	return w.Bytes()
}

func oldEncodeAction(objectID int32, origin Point) []byte {
	w := wire.NewPacketWriter(opcode.GameClientAction)
	w.WriteInt32(objectID)
	writePoint(w, origin)
	w.WriteUint8(0) // shift not held
	return w.Bytes()
}

func oldEncodeRequestActionUse(id int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestActionUse)
	w.WriteInt32(id)
	w.WriteInt32(0) // ctrl
	w.WriteUint8(0) // shift
	return w.Bytes()
}

func oldEncodeRequestSocialAction(id int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestSocialAction)
	w.WriteInt32(id)
	return w.Bytes()
}

func oldEncodeSay2(text string, channel int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientSay2)
	w.WriteString(text)
	w.WriteInt32(channel)
	return w.Bytes()
}

func oldEncodeValidatePosition(p Point, heading int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientValidatePosition)
	writePoint(w, p)
	w.WriteInt32(heading)
	w.WriteInt32(0) // boat id
	return w.Bytes()
}

func writePoint(w *wire.Writer, p Point) {
	w.WriteInt32(p.X)
	w.WriteInt32(p.Y)
	w.WriteInt32(p.Z)
}

func oldEncodeAppearing() []byte {
	return wire.NewPacketWriter(opcode.GameClientAppearing).Bytes()
}

func oldEncodeRequestRestartPoint(kind int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestRestartPoint)
	w.WriteInt32(kind)
	return w.Bytes()
}

func oldEncodeAttackRequest(objectID int32, origin Point) []byte {
	w := wire.NewPacketWriter(opcode.GameClientAttackRequest)
	w.WriteInt32(objectID)
	writePoint(w, origin)
	w.WriteUint8(0) // shift not held
	return w.Bytes()
}

func oldEncodeRequestMagicSkillUse(id int32, ctrl bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestMagicSkillUse)
	w.WriteInt32(id)
	var c int32
	if ctrl {
		c = 1
	}
	w.WriteInt32(c)
	w.WriteUint8(0) // shift
	return w.Bytes()
}

func oldEncodeSay2Tell(target, text string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientSay2)
	w.WriteString(text)
	w.WriteInt32(ChatTell)
	w.WriteString(target)
	return w.Bytes()
}

func oldEncodeRequestDuelStart(name string, party bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestDuelStart)
	w.WriteString(name)
	w.WriteInt32(wire.BoolInt32(party))
	return w.Bytes()
}

func oldEncodeRequestDuelAnswerStart(party, accepted bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestDuelAnswerStart)
	w.WriteInt32(wire.BoolInt32(party))
	w.WriteInt32(0)
	w.WriteInt32(wire.BoolInt32(accepted))
	return w.Bytes()
}

func oldEncodeRequestTargetCancel() []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestTargetCancel)
	w.WriteUint16(0) // unselect
	return w.Bytes()
}

func oldEncodeSetPrivateStoreMsgBuy(title string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientSetPrivateStoreMsgBuy)
	w.WriteString(title)
	return w.Bytes()
}

func oldEncodeSetPrivateStoreListBuy(rows []BuyListRow) []byte {
	w := wire.NewPacketWriter(opcode.GameClientSetPrivateStoreListBuy)
	w.WriteInt32(int32(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.TemplateID)
		w.WriteUint16(r.Enchant)
		w.WriteUint16(0)
		w.WriteInt32(r.Count)
		w.WriteInt32(r.Price)
	}
	return w.Bytes()
}

func oldEncodeRequestPrivateStoreSell(owner int32, rows []SaleRow) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestPrivateStoreSell)
	w.WriteInt32(owner)
	w.WriteInt32(int32(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.Object)
		w.WriteInt32(r.TemplateID)
		w.WriteUint16(r.Enchant)
		w.WriteUint16(0)
		w.WriteInt32(r.Count)
		w.WriteInt32(r.Price)
	}
	return w.Bytes()
}

func oldEncodeRequestBuyItem(listID int32, rows []BuyRow) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestBuyItem)
	w.WriteInt32(listID)
	w.WriteInt32(int32(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.Item)
		w.WriteInt32(r.Count)
	}
	return w.Bytes()
}

func oldEncodeRequestSellItem(listID int32, rows []SellRow) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestSellItem)
	w.WriteInt32(listID)
	w.WriteInt32(int32(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.Object)
		w.WriteInt32(r.Item)
		w.WriteInt32(r.Count)
	}
	return w.Bytes()
}

func oldEncodeWarehouseRequest(op byte, rows []WarehouseRow) []byte {
	w := wire.NewPacketWriter(op)
	w.WriteInt32(int32(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.Object)
		w.WriteInt32(r.Count)
	}
	return w.Bytes()
}

func oldEncodeTradeRequest(objectID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientTradeRequest)
	w.WriteInt32(objectID)
	return w.Bytes()
}

func oldEncodeAnswerTradeRequest(accept bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientAnswerTradeRequest)
	w.WriteInt32(boolInt32(accept))
	return w.Bytes()
}

func oldEncodeAddTradeItem(objectID, count int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientAddTradeItem)
	w.WriteInt32(0)
	w.WriteInt32(objectID)
	w.WriteInt32(count)
	return w.Bytes()
}

func oldEncodeTradeDone(confirm bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientTradeDone)
	w.WriteInt32(boolInt32(confirm))
	return w.Bytes()
}

func boolInt32(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

func oldEncodeDlgAnswer(msg int32, accept bool, requester int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientDlgAnswer)
	w.WriteInt32(msg)
	var v int32
	if accept {
		v = 1
	}
	w.WriteInt32(v)
	w.WriteInt32(requester)
	return w.Bytes()
}

func oldEncodeRequestUserCommand(id int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestUserCommand)
	w.WriteInt32(id)
	return w.Bytes()
}

func oldEncodeRequestBypassToServer(cmd string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestBypassToServer)
	w.WriteString(cmd)
	return w.Bytes()
}

func oldEncodeSendBypassBuildCmd(cmd string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientSendBypassBuildCmd)
	w.WriteString(cmd)
	return w.Bytes()
}

func oldEncodeRequestRecipeBookOpen(dwarven bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestRecipeBookOpen)
	page := RecipePageCommon
	if dwarven {
		page = RecipePageDwarven
	}
	w.WriteInt32(page)
	return w.Bytes()
}

func oldEncodeRequestRecipeItemMakeSelf(recipeID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestRecipeItemMakeSelf)
	w.WriteInt32(recipeID)
	return w.Bytes()
}

func oldEncodeRequestAnswerJoinPledge(accept bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestAnswerJoinPledge)
	w.WriteInt32(wire.BoolInt32(accept))
	return w.Bytes()
}

func oldEncodeRequestJoinPledge(target, pledgeType int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestJoinPledge)
	w.WriteInt32(target)
	w.WriteInt32(pledgeType)
	return w.Bytes()
}

func oldEncodeSkillRequest(op byte, id, level, typ int32) []byte {
	w := wire.NewPacketWriter(op)
	w.WriteInt32(id)
	w.WriteInt32(level)
	w.WriteInt32(typ)
	return w.Bytes()
}

func oldEncodeRequestHennaEquip(symbolID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestHennaEquip)
	w.WriteInt32(symbolID)
	return w.Bytes()
}

func oldEncodeRequestHennaUnequip(symbolID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestHennaUnequip)
	w.WriteInt32(symbolID)
	return w.Bytes()
}

func oldEncodeRequestSiegeAttackerList(castle int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestSiegeAttackerList)
	w.WriteInt32(castle)
	return w.Bytes()
}

func oldEncodeRequestSiegeDefenderList(castle int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestSiegeDefenderList)
	w.WriteInt32(castle)
	return w.Bytes()
}

func oldEncodeMultiSellChoose(listID, entryID, amount int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientMultiSellChoose)
	w.WriteInt32(listID)
	w.WriteInt32(entryID)
	w.WriteInt32(amount)
	return w.Bytes()
}

func oldEncodeUseItem(objectID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientUseItem)
	w.WriteInt32(objectID)
	w.WriteInt32(0) // ctrl not held
	return w.Bytes()
}

func oldEncodeRequestAutoSoulShot(templateID int32, enable bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestAutoSoulShot)
	w.WriteInt32(templateID)
	var v int32
	if enable {
		v = 1
	}
	w.WriteInt32(v)
	return w.Bytes()
}

func oldEncodeRequestCrystallizeItem(object, count int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestCrystallizeItem)
	w.WriteInt32(object)
	w.WriteInt32(count)
	return w.Bytes()
}

func oldEncodeRequestDestroyItem(objectID, count int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestDestroyItem)
	w.WriteInt32(objectID)
	w.WriteInt32(count)
	return w.Bytes()
}

func oldEncodeRequestOustPartyMember(name string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestOustPartyMember)
	w.WriteString(name)
	return w.Bytes()
}

func oldEncodeRequestChangePartyLeader(name string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestChangePartyLeader)
	w.WriteString(name)
	return w.Bytes()
}

func oldEncodeRequestJoinParty(target string, loot int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestJoinParty)
	w.WriteString(target)
	w.WriteInt32(loot)
	return w.Bytes()
}

func oldEncodeRequestAnswerJoinParty(accept bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestAnswerJoinParty)
	var v int32
	if accept {
		v = 1
	}
	w.WriteInt32(v)
	return w.Bytes()
}

func oldEncodeSetPrivateStoreMsgSell(title string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientSetPrivateStoreMsgSell)
	w.WriteString(title)
	return w.Bytes()
}

func oldEncodeSetPrivateStoreListSell(packaged bool, rows []StoreRow) []byte {
	w := wire.NewPacketWriter(opcode.GameClientSetPrivateStoreListSell)
	w.WriteInt32(boolInt32(packaged))
	writeStoreRows(w, rows)
	return w.Bytes()
}

func oldEncodeRequestPrivateStoreBuy(owner int32, rows []StoreRow) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestPrivateStoreBuy)
	w.WriteInt32(owner)
	writeStoreRows(w, rows)
	return w.Bytes()
}

func writeStoreRows(w *wire.Writer, rows []StoreRow) {
	w.WriteInt32(int32(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.Object)
		w.WriteInt32(r.Count)
		w.WriteInt32(r.Price)
	}
}

func oldEncodeRequestEnchantItem(objectID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestEnchantItem)
	w.WriteInt32(objectID)
	return w.Bytes()
}

func oldEncodeRequestRecipeShopMessageSet(title string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestRecipeShopMessageSet)
	w.WriteString(title)
	return w.Bytes()
}

func oldEncodeRequestRecipeShopListSet(rows []WorkshopOffer) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestRecipeShopListSet)
	w.WriteInt32(int32(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.RecipeID)
		w.WriteInt32(r.Cost)
	}
	return w.Bytes()
}

func oldEncodeRequestRecipeShopMakeInfo(crafter, recipe int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestRecipeShopMakeInfo)
	w.WriteInt32(crafter)
	w.WriteInt32(recipe)
	return w.Bytes()
}

func oldEncodeRequestRecipeShopMakeItem(crafter, recipe int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestRecipeShopMakeItem)
	w.WriteInt32(crafter)
	w.WriteInt32(recipe)
	w.WriteInt32(0)
	return w.Bytes()
}

func oldEncodeRequestExMPCCShowPartyMembersInfo(leaderID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestExMPCCShowPartyMembersInfo)
	w.WriteInt32(leaderID)
	return w.Bytes()
}

func oldEncodeRequestDropItem(objectID, count int32, p Point) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestDropItem)
	w.WriteInt32(objectID)
	w.WriteInt32(count)
	writePoint(w, p)
	return w.Bytes()
}

func oldEncodeRequestListPartyWaiting(auto, location, levelMode int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestListPartyWaiting)
	w.WriteInt32(auto)
	w.WriteInt32(location)
	w.WriteInt32(levelMode)
	return w.Bytes()
}

func oldEncodeRequestManagePartyRoom(roomID, maxMembers, minLevel, maxLevel, loot int32, title string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestManagePartyRoom)
	w.WriteInt32(roomID)
	w.WriteInt32(maxMembers)
	w.WriteInt32(minLevel)
	w.WriteInt32(maxLevel)
	w.WriteInt32(loot)
	w.WriteString(title)
	return w.Bytes()
}

func oldEncodeRequestJoinPartyRoom(roomID, location, levelMode int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientRequestJoinPartyRoom)
	w.WriteInt32(roomID)
	w.WriteInt32(location)
	w.WriteInt32(levelMode)
	return w.Bytes()
}

func oldEncodeRequestWithdrawPartyRoom(roomID int32) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestWithdrawPartyRoom)
	w.WriteInt32(roomID)
	w.WriteInt32(0)
	return w.Bytes()
}

func oldEncodeRequestAskJoinPartyRoom(target string) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestAskJoinPartyRoom)
	w.WriteString(target)
	return w.Bytes()
}

func oldEncodeAnswerJoinPartyRoom(accept bool) []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientAnswerJoinPartyRoom)
	var v int32
	if accept {
		v = 1
	}
	w.WriteInt32(v)
	return w.Bytes()
}
