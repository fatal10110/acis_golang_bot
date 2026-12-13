package botwire

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/testsupport/decodefuzz"
)

// FuzzDecodeEvent: any non-empty frame decodes or fails without panicking,
// within a heap budget bounded by its length, and an accepted frame decodes
// to the same event again.
func FuzzDecodeEvent(f *testing.F) {
	f.Add(moveToLocation(1, Point{X: 1}, Point{Y: 2}))
	f.Add(stopMove(1, Point{Z: 3}, 4))
	f.Add(packet(opcode.GameServerDeleteObject, 1, 0))
	f.Add(packet(opcode.GameServerDoorInfo, 0x10000001, 24190001, 0, 1, 1, 1000, 1000, 0, 0))
	f.Add(packet(opcode.GameServerDoorStatusUpdate, 0x10000001, 0, 0, 0, 24190001, 1000, 1000))
	f.Add(packet(opcode.GameServerTeleportToLocation, 1, 2, 3, 4))
	f.Add(packet(opcode.GameServerLeaveWorld))
	f.Add([]byte{opcode.GameServerUserInfo, 1})
	f.Add(userInfoPacket(withCubics(testUserInfo, 1, 3), 120, 80, 1.3))
	f.Add(charInfoPacket(testCharInfo, 120, 80, 1.3, 1))
	f.Add(npcInfoPacket(testNPCInfo, 130, 40, 1.5))
	f.Add(packet(opcode.GameServerStatusUpdate, 7, 2, 9, 300, 18, 333))
	f.Add(packet(opcode.GameServerEtcStatusUpdate, 0, 2, 0, 0, 0, 0, 3))
	f.Add(packet(opcode.GameServerSystemMessage, 1147, 3, 0, "text", 4, 1216, 2, 7, 1, 2, 3))
	f.Add(packet(opcode.GameServerCreatureSay, 7, 1, "bot7", "hello"))
	f.Add(packet(opcode.GameServerAskJoinParty, "GM", 1))
	f.Add(packet(opcode.GameServerAskJoinPledge, gmID, "Crafters"))
	f.Add(clanRoster(clanID, 0, "Crafters", "GM", "GM", "bot7"))
	f.Add(packet(opcode.GameServerConfirmDlg, 1842, 2, 0, "GM", 7, 1, 2, 3, 30000, gmID))
	f.Add(partyWindowAll(gmID, 1, []int32{0, 3}, gmRow, mateRow))
	f.Add(packet(opcode.GameServerPartySmallWindowUpdate, vitals(gmRow)...))
	f.Add(packet(opcode.GameServerPartyMemberPosition, 2, selfID, 1, 2, 3, gmID, -4, 5, -6))
	f.Add(packet(opcode.GameServerSendTradeRequest, pcID))
	f.Add(packet(opcode.GameServerTradeStart, append([]any{pcID, uint16(1)}, tradeRow(goodsRow)...)...))
	f.Add(packet(opcode.GameServerTradeOtherAdd, append([]any{uint16(1)}, tradeRow(adenaRow(500))...)...))
	f.Add(packet(opcode.GameServerTradeItemUpdate, append([]any{uint16(1), uint16(3)}, tradeRow(goodsRow)...)...))
	f.Add(packet(opcode.GameServerSendTradeDone, 1))
	f.Add(packet(opcode.GameServerNpcHtmlMessage, trainerObj, trainerPage(trainerObj), 0))
	f.Add(skillList(AcquirableSkill{1011, 1, 160}, AcquirableSkill{1068, 1, 470}))
	f.Add(packet(opcode.GameServerAcquireSkillInfo, 1011, 1, 160, 0, 1, 99, 1152, 1, 50))
	f.Add(itemList(1, potionRow, swordRow))
	f.Add(inventoryUpdate(ItemChange{ItemAdded, shotRow}, ItemChange{ItemRemoved, potionRow}))
	f.Add(exAutoSoulShot(1835, 1))
	f.Add(packet(opcode.GameServerSpawnItem, adenaDrop, 57, 1, 2, 3, 1, 120, 0))
	f.Add(packet(opcode.GameServerDropItem, npcID, junkDrop, junkTemplate, 950, 0, 0, 1, 3, 1))
	f.Add(packet(opcode.GameServerGetItem, pcID, adenaDrop, 900, 20, -5))
	f.Add(shopWindow(opcode.GameServerBuyList, 5000, 29, 3, bookOffer, potionOffer))
	f.Add(multiSellPage(500, 1, 1, 2, cpRow, greaterCPRow))
	f.Add(shopWindow(opcode.GameServerSellList, 300, 0, 1, skinRow))
	f.Add(manageList(selfID, 1000, []StoreItem{skinCand, swordCand}, []StoreItem{swordListed}))
	f.Add(packet(opcode.GameServerPrivateStoreListSell, append([]any{selfID, int32(0), int32(5000)}, storeRowFields(true, swordListed)...)...))
	f.Add(packet(opcode.GameServerPrivateStoreMsgSell, selfID, "Loot for sale"))
	f.Add(packet(opcode.GameServerHennaEquipList, int32(50000), int32(2), int32(1), int32(1), int32(4445), int32(10), int32(37000), int32(1)))
	f.Add(packet(opcode.GameServerHennaInfo, byte(0), byte(1), byte(0), byte(0), byte(0), byte(0), int32(2), int32(1), int32(1), int32(1)))
	f.Add(packet(opcode.GameServerChooseInventoryItem, int32(955)))
	f.Add(packet(opcode.GameServerEnchantResult, int32(0)))
	f.Add([]byte{0xfe, 0x1b, 0x00})
	f.Add(buyManageList(selfID, 5000, []BuyStoreItem{threadCand}, []BuyStoreItem{swordWant}))
	f.Add(buyListFrame(gmID, 70, threadOffer, swordUnfilled))
	f.Add(packet(opcode.GameServerPrivateStoreMsgBuy, gmID, "Buying thread"))
	f.Add(packet(opcode.GameServerRecipeShopManageList, selfID, int32(5000), int32(0), int32(1), recipeA, int32(1), int32(1), recipeA, int32(0), int32(100)))
	f.Add(packet(opcode.GameServerRecipeShopSellList, gmID, int32(180), int32(240), int32(900), int32(1), recipeB, int32(0), int32(300)))
	f.Add(packet(opcode.GameServerRecipeShopItemInfo, gmID, recipeB, int32(180), int32(240), int32(-1)))
	f.Add(packet(opcode.GameServerRecipeShopMsg, gmID, "Arrows made"))
	f.Add([]byte{0xfe, 0x2e, 0x00, 100, 0, 0, 0, 120, 0, 0, 0, 20, 0, 0, 0, 4, 0, 0, 0, 5, 0, 0, 0, 50, 0, 0, 0, 50, 0, 0, 0})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) == 0 {
			return // GameConn.Read rejects empty frames
		}
		decodefuzz.Bounded(t, "DecodeEvent", raw, func() { _, _, _ = DecodeEvent(raw) })
		ev, ok, err := DecodeEvent(raw)
		if err != nil || !ok {
			return
		}
		again, _, _ := DecodeEvent(raw)
		if !reflect.DeepEqual(again, ev) {
			t.Fatalf("DecodeEvent not repeatable: %v then %v", ev, again)
		}
	})
}
