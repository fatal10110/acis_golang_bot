package botwire

import (
	"errors"
	"fmt"

	"github.com/fatal10110/acis_golang/shared/model/location"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// ErrTrailingBytes reports a frame longer than its decoder's layout.
var ErrTrailingBytes = errors.New("trailing bytes")

// sharedDecoders holds the decoders built on the shared module's, which take
// the whole payload and check it themselves: a short payload, bytes after the
// packet and a fixed field or flag the server does not write are errors.
var sharedDecoders = [256]func(raw []byte) (Event, error){
	opcode.GameServerServerClose:  bare(ServerClose{}, gameserver.DecodeServerClose),
	opcode.GameServerLeaveWorld:   bare(LeaveWorld{}, gameserver.DecodeLeaveWorld),
	opcode.GameServerActionFailed: bare(ActionFailed{}, gameserver.DecodeActionFailed),

	opcode.GameServerMoveToLocation:     fromShared(gameserver.DecodeMoveToLocation, moveToLocationEvent),
	opcode.GameServerDeleteObject:       fromShared(gameserver.DecodeDeleteObject, deleteObjectEvent),
	opcode.GameServerTeleportToLocation: fromShared(gameserver.DecodeTeleportToLocation, teleportToLocationEvent),
	opcode.GameServerStopMove:           fromShared(gameserver.DecodeStopMove, stopMoveEvent),
	opcode.GameServerValidateLocation:   fromShared(gameserver.DecodeValidateLocation, validateLocationEvent),
	opcode.GameServerMoveToPawn:         fromShared(gameserver.DecodeMoveToPawn, moveToPawnEvent),
	opcode.GameServerChangeWaitType:     fromShared(gameserver.DecodeChangeWaitType, changeWaitTypeEvent),

	opcode.GameServerUserInfo:         fromShared(gameserver.DecodeUserInfo, userInfoEvent),
	opcode.GameServerCharInfo:         fromShared(gameserver.DecodeCharInfo, charInfoEvent),
	opcode.GameServerNPCInfo:          fromShared(gameserver.DecodeNPCInfo, npcInfoEvent),
	opcode.GameServerStatusUpdate:     fromShared(gameserver.DecodeStatusUpdate, statusUpdateEvent),
	opcode.GameServerDie:              fromShared(gameserver.DecodeDie, dieEvent),
	opcode.GameServerRevive:           fromShared(gameserver.DecodeRevive, reviveEvent),
	opcode.GameServerMyTargetSelected: fromShared(gameserver.DecodeMyTargetSelected, myTargetSelectedEvent),
	opcode.GameServerTargetUnselected: fromShared(gameserver.DecodeTargetUnselected, targetUnselectedEvent),
	opcode.GameServerSystemMessage:    fromShared(gameserver.DecodeSystemMessage, systemMessageEvent),
	opcode.GameServerCreatureSay:      fromShared(gameserver.DecodeCreatureSay, creatureSayEvent),
	opcode.GameServerConfirmDlg:       fromShared(gameserver.DecodeConfirmDlg, confirmDlgEvent),
	opcode.GameServerDoorInfo:         fromShared(gameserver.DecodeDoorInfo, doorInfoEvent),
	opcode.GameServerDoorStatusUpdate: fromShared(gameserver.DecodeDoorStatusUpdate, doorStatusUpdateEvent),

	opcode.GameServerAutoAttackStart:      fromShared(gameserver.DecodeAutoAttackStart, autoAttackStartEvent),
	opcode.GameServerAutoAttackStop:       fromShared(gameserver.DecodeAutoAttackStop, autoAttackStopEvent),
	opcode.GameServerAttack:               decodeSharedAttack,
	opcode.GameServerMagicSkillUse:        fromShared(gameserver.DecodeMagicSkillUse, magicSkillUseEvent),
	opcode.GameServerMagicSkillLaunched:   fromShared(gameserver.DecodeMagicSkillLaunched, magicSkillLaunchedEvent),
	opcode.GameServerMagicSkillCanceled:   fromShared(gameserver.DecodeMagicSkillCanceled, magicSkillCanceledEvent),
	opcode.GameServerSkillList:            fromShared(gameserver.DecodeSkillList, skillListEvent),
	opcode.GameServerSkillCoolTime:        fromShared(gameserver.DecodeSkillCoolTime, skillCoolTimeEvent),
	opcode.GameServerRelationChanged:      fromShared(gameserver.DecodeRelationChanged, relationChangedEvent),
	opcode.GameServerAbnormalStatusUpdate: fromShared(gameserver.DecodeAbnormalStatusUpdate, abnormalStatusUpdateEvent),
	opcode.GameServerEtcStatusUpdate:      fromShared(gameserver.DecodeEtcStatusUpdate, etcStatusUpdateEvent),

	opcode.GameServerBuyList:               fromShared(gameserver.DecodeBuyList, buyListEvent),
	opcode.GameServerSellList:              fromShared(gameserver.DecodeSellList, sellListEvent),
	opcode.GameServerMultiSellList:         fromShared(gameserver.DecodeMultiSellList, multiSellListEvent),
	opcode.GameServerWarehouseDepositList:  fromShared(gameserver.DecodeWarehouseDepositList, warehouseDepositListEvent),
	opcode.GameServerWarehouseWithdrawList: fromShared(gameserver.DecodeWarehouseWithdrawList, warehouseWithdrawListEvent),
	opcode.GameServerRecipeBookItemList:    fromShared(gameserver.DecodeRecipeBookItemList, recipeBookItemListEvent),
	opcode.GameServerRecipeItemMakeInfo:    fromShared(gameserver.DecodeRecipeItemMakeInfo, recipeItemMakeInfoEvent),
	opcode.GameServerChooseInventoryItem:   fromShared(gameserver.DecodeChooseInventoryItem, chooseInventoryItemEvent),
	opcode.GameServerEnchantResult:         fromShared(gameserver.DecodeEnchantResult, enchantResultEvent),

	opcode.GameServerPrivateStoreManageListSell: fromShared(gameserver.DecodePrivateStoreManageListSell, privateStoreManageListSellEvent),
	opcode.GameServerPrivateStoreListSell:       fromShared(gameserver.DecodePrivateStoreListSell, privateStoreListSellEvent),
	opcode.GameServerPrivateStoreMsgSell:        fromShared(gameserver.DecodePrivateStoreMsgSell, privateStoreMsgSellEvent),
	opcode.GameServerPrivateStoreManageListBuy:  fromShared(gameserver.DecodePrivateStoreManageListBuy, privateStoreManageListBuyEvent),
	opcode.GameServerPrivateStoreListBuy:        fromShared(gameserver.DecodePrivateStoreListBuy, privateStoreListBuyEvent),
	opcode.GameServerPrivateStoreMsgBuy:         fromShared(gameserver.DecodePrivateStoreMsgBuy, privateStoreMsgBuyEvent),
	opcode.GameServerRecipeShopManageList:       fromShared(gameserver.DecodeRecipeShopManageList, recipeShopManageListEvent),
	opcode.GameServerRecipeShopSellList:         fromShared(gameserver.DecodeRecipeShopSellList, recipeShopSellListEvent),
	opcode.GameServerRecipeShopItemInfo:         fromShared(gameserver.DecodeRecipeShopItemInfo, recipeShopItemInfoEvent),
	opcode.GameServerRecipeShopMsg:              fromShared(gameserver.DecodeRecipeShopMsg, recipeShopMsgEvent),

	opcode.GameServerItemList:        fromShared(gameserver.DecodeItemList, itemListEvent),
	opcode.GameServerInventoryUpdate: fromShared(gameserver.DecodeInventoryUpdate, inventoryUpdateEvent),

	opcode.GameServerSpawnItem: fromShared(gameserver.DecodeSpawnItem, spawnItemEvent),
	opcode.GameServerDropItem:  fromShared(gameserver.DecodeDropItem, dropItemEvent),
	opcode.GameServerGetItem:   fromShared(gameserver.DecodeGetItem, getItemEvent),

	opcode.GameServerSendTradeRequest:  fromShared(gameserver.DecodeSendTradeRequest, sendTradeRequestEvent),
	opcode.GameServerTradeStart:        fromShared(gameserver.DecodeTradeStart, tradeStartEvent),
	opcode.GameServerTradeOwnAdd:       fromShared(gameserver.DecodeTradeOwnAdd, tradeOwnAddEvent),
	opcode.GameServerTradeOtherAdd:     fromShared(gameserver.DecodeTradeOtherAdd, tradeOtherAddEvent),
	opcode.GameServerTradeItemUpdate:   fromShared(gameserver.DecodeTradeItemUpdate, tradeItemUpdateEvent),
	opcode.GameServerTradePressOwnOk:   bare(TradePressOwnOk{}, gameserver.DecodeTradePressOwnOk),
	opcode.GameServerTradePressOtherOk: bare(TradePressOtherOk{}, gameserver.DecodeTradePressOtherOk),
	opcode.GameServerSendTradeDone:     fromShared(gameserver.DecodeSendTradeDone, sendTradeDoneEvent),

	opcode.GameServerSiegeAttackerList: fromShared(gameserver.DecodeSiegeAttackerList, siegeAttackerListEvent),
	opcode.GameServerSiegeDefenderList: fromShared(gameserver.DecodeSiegeDefenderList, siegeDefenderListEvent),
	opcode.GameServerPartySpelled:      fromShared(gameserver.DecodePartySpelled, partySpelledEvent),
	opcode.GameServerNpcHtmlMessage:    fromShared(gameserver.DecodeNpcHtmlMessage, npcHtmlMessageEvent),

	opcode.GameServerAskJoinParty:              fromShared(gameserver.DecodeAskJoinParty, askJoinPartyEvent),
	opcode.GameServerJoinParty:                 fromShared(gameserver.DecodeJoinParty, joinPartyEvent),
	opcode.GameServerPartySmallWindowAll:       fromShared(gameserver.DecodePartySmallWindowAll, partySmallWindowAllEvent),
	opcode.GameServerPartySmallWindowAdd:       fromShared(gameserver.DecodePartySmallWindowAdd, partySmallWindowAddEvent),
	opcode.GameServerPartySmallWindowDeleteAll: bare(PartySmallWindowDeleteAll{}, gameserver.DecodePartySmallWindowDeleteAll),
	opcode.GameServerPartySmallWindowDelete:    fromShared(gameserver.DecodePartySmallWindowDelete, partySmallWindowDeleteEvent),
	opcode.GameServerPartySmallWindowUpdate:    fromShared(gameserver.DecodePartySmallWindowUpdate, partySmallWindowUpdateEvent),
	opcode.GameServerPartyMemberPosition:       fromShared(gameserver.DecodePartyMemberPosition, partyMemberPositionEvent),
	opcode.GameServerPartyMatchList:            fromShared(gameserver.DecodePartyMatchList, partyMatchListEvent),
	opcode.GameServerPartyMatchDetail:          fromShared(gameserver.DecodePartyMatchDetail, partyMatchDetailEvent),

	opcode.GameServerAcquireSkillList: fromShared(gameserver.DecodeAcquireSkillList, acquireSkillListEvent),
	opcode.GameServerAcquireSkillInfo: fromShared(gameserver.DecodeAcquireSkillInfo, acquireSkillInfoEvent),
	opcode.GameServerAcquireSkillDone: bare(AcquireSkillDone{}, gameserver.DecodeAcquireSkillDone),
	opcode.GameServerHennaEquipList:   fromShared(gameserver.DecodeHennaEquipList, hennaEquipListEvent),
	opcode.GameServerHennaInfo:        fromShared(gameserver.DecodeHennaInfo, hennaInfoEvent),

	opcode.GameServerPetStatusShow:       fromShared(gameserver.DecodePetStatusShow, petStatusShowEvent),
	opcode.GameServerPetInfo:             fromShared(gameserver.DecodePetInfo, petInfoEvent),
	opcode.GameServerPetStatusUpdate:     fromShared(gameserver.DecodePetStatusUpdate, petStatusUpdateEvent),
	opcode.GameServerPetDelete:           fromShared(gameserver.DecodePetDelete, petDeleteEvent),
	opcode.GameServerSetSummonRemainTime: fromShared(gameserver.DecodeSetSummonRemainTime, setSummonRemainTimeEvent),

	opcode.GameServerAskJoinPledge:              fromShared(gameserver.DecodeAskJoinPledge, askJoinPledgeEvent),
	opcode.GameServerJoinPledge:                 fromShared(gameserver.DecodeJoinPledge, joinPledgeEvent),
	opcode.GameServerPledgeShowMemberListAll:    fromShared(gameserver.DecodePledgeShowMemberListAll, pledgeShowMemberListAllEvent),
	opcode.GameServerPledgeShowMemberListDelAll: bare(PledgeShowMemberListDeleteAll{}, gameserver.DecodePledgeShowMemberListDeleteAll),
}

// sharedExtDecoders is sharedDecoders for the extended (0xfe) sub-opcodes.
var sharedExtDecoders = map[uint16]func(raw []byte) (Event, error){
	opcode.GameServerExAutoSoulShot:    fromShared(gameserver.DecodeExAutoSoulShot, exAutoSoulShotEvent),
	opcode.GameServerExStorageMaxCount: fromShared(gameserver.DecodeExStorageMaxCount, exStorageMaxCountEvent),

	opcode.GameServerExClosePartyRoom:   bare(ExClosePartyRoom{}, gameserver.DecodeExClosePartyRoom),
	opcode.GameServerExAskJoinPartyRoom: fromShared(gameserver.DecodeExAskJoinPartyRoom, exAskJoinPartyRoomEvent),

	opcode.GameServerExOpenMPCC:                     bare(ExOpenMPCC{}, gameserver.DecodeExOpenMPCC),
	opcode.GameServerExCloseMPCC:                    bare(ExCloseMPCC{}, gameserver.DecodeExCloseMPCC),
	opcode.GameServerExMPCCPartyInfoUpdate:          fromShared(gameserver.DecodeExMPCCPartyInfoUpdate, exMPCCPartyInfoUpdateEvent),
	opcode.GameServerExMPCCShowPartyMemberInfo:      fromShared(gameserver.DecodeExMPCCShowPartyMemberInfo, exMPCCShowPartyMemberInfoEvent),
	opcode.GameServerExMultiPartyCommandChannelInfo: fromShared(gameserver.DecodeExMultiPartyCommandChannelInfo, exMultiPartyCommandChannelInfoEvent),

	opcode.GameServerExDuelAskStart:       fromShared(gameserver.DecodeExDuelAskStart, exDuelAskStartEvent),
	opcode.GameServerExDuelReady:          fromShared(gameserver.DecodeExDuelReady, exDuelReadyEvent),
	opcode.GameServerExDuelStart:          fromShared(gameserver.DecodeExDuelStart, exDuelStartEvent),
	opcode.GameServerExDuelEnd:            fromShared(gameserver.DecodeExDuelEnd, exDuelEndEvent),
	opcode.GameServerExDuelUpdateUserInfo: fromShared(gameserver.DecodeExDuelUpdateUserInfo, exDuelUpdateUserInfoEvent),

	opcode.GameServerExOlympiadUserInfo: fromShared(gameserver.DecodeExOlympiadUserInfo, exOlympiadUserInfoEvent),
	opcode.GameServerExOlympiadMode:     fromShared(gameserver.DecodeExOlympiadMode, exOlympiadModeEvent),
	opcode.GameServerExOlympiadMatchEnd: bare(ExOlympiadMatchEnd{}, gameserver.DecodeExOlympiadMatchEnd),
}

// fromShared is the decoder of a packet the shared module reads: decode takes
// the whole payload and refuses one the server does not write, event makes
// the brain's event of the packet.
func fromShared[P any](decode func([]byte) (P, error), event func(P) Event) func([]byte) (Event, error) {
	return func(raw []byte) (Event, error) {
		p, err := decode(raw)
		if err != nil {
			return nil, err
		}
		return event(p), nil
	}
}

// rowsOf converts a shared packet's rows to an event's; no rows are an empty
// list. rowsOrNil converts no rows to nil.
func rowsOf[S, E any](rows []S, row func(S) E) []E {
	list := make([]E, len(rows))
	for i := range rows {
		list[i] = row(rows[i])
	}
	return list
}

func rowsOrNil[S, E any](rows []S, row func(S) E) []E {
	if len(rows) == 0 {
		return nil
	}
	return rowsOf(rows, row)
}

// bare is the decoder of a packet that is its opcode alone, which decode
// checks. The reader picks it by that opcode, so a payload decode refuses is
// one that goes on after it.
func bare(ev Event, decode func([]byte) error) func([]byte) (Event, error) {
	return func(raw []byte) (Event, error) {
		if err := decode(raw); err != nil {
			header := 1 // the opcode, and the sub-opcode of an extended packet
			if len(raw) > 0 && raw[0] == opcode.GameServerExtended {
				header = 3
			}
			return nil, fmt.Errorf("%w (%d): %w", ErrTrailingBytes, max(len(raw)-header, 0), err)
		}
		return ev, nil
	}
}

// eventDecoders holds a decoder per further opcode the brain consumes; an
// opcode is in it or in sharedDecoders, and the reader drops frames of every
// other one. A decoder copies every field out of the frame and leaves error
// checks to DecodeEvent.
var eventDecoders = [256]func(*wire.Reader) Event{
	opcode.GameServerSiegeAttackerList:         decodeSiegeAttackerList,
	opcode.GameServerSiegeDefenderList:         decodeSiegeDefenderList,
	opcode.GameServerPartySpelled:              decodePartySpelled,
	opcode.GameServerAskJoinParty:              decodeAskJoinParty,
	opcode.GameServerPartyMatchList:            decodePartyMatchList,
	opcode.GameServerPartyMatchDetail:          decodePartyMatchDetail,
	opcode.GameServerJoinParty:                 func(r *wire.Reader) Event { return JoinParty{Response: r.ReadInt32()} },
	opcode.GameServerPartySmallWindowAll:       decodePartySmallWindowAll,
	opcode.GameServerPartySmallWindowAdd:       decodePartySmallWindowAdd,
	opcode.GameServerPartySmallWindowDeleteAll: func(*wire.Reader) Event { return PartySmallWindowDeleteAll{} },
	opcode.GameServerPartySmallWindowDelete:    decodePartySmallWindowDelete,
	opcode.GameServerPartySmallWindowUpdate:    func(r *wire.Reader) Event { return PartySmallWindowUpdate{Member: readPartyMember(r)} },
	opcode.GameServerPartyMemberPosition:       decodePartyMemberPosition,
	opcode.GameServerNpcHtmlMessage:            decodeNpcHtmlMessage,
	opcode.GameServerAcquireSkillList:          decodeAcquireSkillList,
	opcode.GameServerAcquireSkillInfo:          decodeAcquireSkillInfo,
	opcode.GameServerAcquireSkillDone:          func(*wire.Reader) Event { return AcquireSkillDone{} },
	opcode.GameServerHennaEquipList:            decodeHennaEquipList,
	opcode.GameServerHennaInfo:                 decodeHennaInfo,

	opcode.GameServerPetStatusShow:       func(r *wire.Reader) Event { return PetStatusShow{SummonType: r.ReadInt32()} },
	opcode.GameServerPetInfo:             decodePetInfo,
	opcode.GameServerPetStatusUpdate:     decodePetStatusUpdate,
	opcode.GameServerPetDelete:           func(r *wire.Reader) Event { return PetDelete{SummonType: r.ReadInt32(), ObjectID: r.ReadInt32()} },
	opcode.GameServerSetSummonRemainTime: decodeSetSummonRemainTime,

	opcode.GameServerAskJoinPledge:              decodeAskJoinPledge,
	opcode.GameServerJoinPledge:                 func(r *wire.Reader) Event { return JoinPledge{ClanID: r.ReadInt32()} },
	opcode.GameServerPledgeShowMemberListAll:    decodePledgeShowMemberListAll,
	opcode.GameServerPledgeShowMemberListDelAll: func(*wire.Reader) Event { return PledgeShowMemberListDeleteAll{} },
}

// extEventDecoders holds a decoder per extended (0xfe) sub-opcode the brain
// consumes, like eventDecoders; every other extended frame is dropped.
var extEventDecoders = map[uint16]func(*wire.Reader) Event{
	opcode.GameServerExClosePartyRoom:   func(*wire.Reader) Event { return ExClosePartyRoom{} },
	opcode.GameServerExAskJoinPartyRoom: func(r *wire.Reader) Event { return ExAskJoinPartyRoom{Requester: r.ReadString()} },

	opcode.GameServerExOpenMPCC:                     func(*wire.Reader) Event { return ExOpenMPCC{} },
	opcode.GameServerExCloseMPCC:                    func(*wire.Reader) Event { return ExCloseMPCC{} },
	opcode.GameServerExMPCCPartyInfoUpdate:          decodeExMPCCPartyInfoUpdate,
	opcode.GameServerExMPCCShowPartyMemberInfo:      decodeExMPCCShowPartyMemberInfo,
	opcode.GameServerExMultiPartyCommandChannelInfo: decodeExMultiPartyCommandChannelInfo,

	opcode.GameServerExDuelAskStart:       decodeExDuelAskStart,
	opcode.GameServerExDuelReady:          func(r *wire.Reader) Event { return ExDuelReady{Party: r.ReadInt32() != 0} },
	opcode.GameServerExDuelStart:          func(r *wire.Reader) Event { return ExDuelStart{Party: r.ReadInt32() != 0} },
	opcode.GameServerExDuelEnd:            func(r *wire.Reader) Event { return ExDuelEnd{Party: r.ReadInt32() != 0} },
	opcode.GameServerExDuelUpdateUserInfo: decodeExDuelUpdateUserInfo,

	opcode.GameServerExOlympiadUserInfo: decodeExOlympiadUserInfo,
	opcode.GameServerExOlympiadMode:     func(r *wire.Reader) Event { return ExOlympiadMode{Mode: r.ReadUint8()} },
	opcode.GameServerExOlympiadMatchEnd: func(*wire.Reader) Event { return ExOlympiadMatchEnd{} },
}

// DecodeEvent decodes a non-empty frame; ok is false for an opcode, or an
// extended sub-opcode, the brain does not consume, and for an extended frame
// too short to carry its sub-opcode. A frame shorter or longer than its
// layout is an error: each decoder consumes exactly len(raw).
func DecodeEvent(raw []byte) (ev Event, ok bool, err error) {
	shared, decode := sharedDecoders[raw[0]], eventDecoders[raw[0]]
	if raw[0] == opcode.GameServerExtended && len(raw) >= 3 {
		sub := uint16(raw[1]) | uint16(raw[2])<<8
		shared, decode = sharedExtDecoders[sub], extEventDecoders[sub]
	}
	if shared != nil {
		if ev, err = shared(raw); err != nil {
			return nil, false, fmt.Errorf("decode opcode %s: %w", opcodeName(raw), err)
		}
		return ev, true, nil
	}
	if decode == nil {
		return nil, false, nil
	}
	r := wire.NewPacketReader(raw)
	if raw[0] == opcode.GameServerExtended {
		r.Skip(2) // the sub-opcode, read above
	}
	ev = decode(r)
	if err := r.Err(); err != nil {
		return nil, false, fmt.Errorf("decode opcode %s: %w", opcodeName(raw), err)
	}
	if n := r.Remaining(); n != 0 {
		return nil, false, fmt.Errorf("decode opcode %s: %w (%d)", opcodeName(raw), ErrTrailingBytes, n)
	}
	return ev, true, nil
}

// opcodeName names a decoded frame's opcode for an error as the bot's logs
// name it: the opcode byte, and the sub-opcode of an extended frame (an
// extended frame too short to carry it has sub-opcode 0).
func opcodeName(raw []byte) string {
	if raw[0] != opcode.GameServerExtended {
		return fmt.Sprintf("%#02x", raw[0])
	}
	var sub uint16
	if len(raw) >= 3 {
		sub = uint16(raw[1]) | uint16(raw[2])<<8
	}
	return fmt.Sprintf("%#02x:%#04x", raw[0], sub)
}

// point is a shared packet's location as the events carry it.
func point(l location.Location) Point {
	return Point{X: int32(l.X), Y: int32(l.Y), Z: int32(l.Z)}
}

func readPoint(r *wire.Reader) Point {
	return Point{X: r.ReadInt32(), Y: r.ReadInt32(), Z: r.ReadInt32()}
}
