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
// the whole payload and check it themselves.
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

// bare is the decoder of a packet that is its opcode alone, which decode
// checks. The reader picks it by that opcode, so a payload decode refuses is
// one that goes on after it.
func bare(ev Event, decode func([]byte) error) func([]byte) (Event, error) {
	return func(raw []byte) (Event, error) {
		if err := decode(raw); err != nil {
			return nil, fmt.Errorf("%w (%d): %w", ErrTrailingBytes, len(raw)-1, err)
		}
		return ev, nil
	}
}

// eventDecoders holds a decoder per further opcode the brain consumes; an
// opcode is in it or in sharedDecoders, and the reader drops frames of every
// other one. A decoder copies every field out of the frame and leaves error
// checks to DecodeEvent.
var eventDecoders = [256]func(*wire.Reader) Event{
	opcode.GameServerMoveToLocation:     decodeMoveToLocation,
	opcode.GameServerDeleteObject:       decodeDeleteObject,
	opcode.GameServerTeleportToLocation: decodeTeleportToLocation,
	opcode.GameServerStopMove:           decodeStopMove,
	opcode.GameServerValidateLocation:   decodeValidateLocation,

	opcode.GameServerUserInfo:         decodeUserInfoEvent,
	opcode.GameServerStatusUpdate:     decodeStatusUpdate,
	opcode.GameServerCharInfo:         decodeCharInfo,
	opcode.GameServerNPCInfo:          decodeNPCInfo,
	opcode.GameServerMoveToPawn:       decodeMoveToPawn,
	opcode.GameServerDie:              decodeDie,
	opcode.GameServerRevive:           func(r *wire.Reader) Event { return Revive{ObjectID: r.ReadInt32()} },
	opcode.GameServerMyTargetSelected: decodeMyTargetSelected,
	opcode.GameServerTargetUnselected: decodeTargetUnselected,
	opcode.GameServerSystemMessage:    decodeSystemMessage,
	opcode.GameServerCreatureSay:      decodeCreatureSay,
	opcode.GameServerChangeWaitType:   decodeChangeWaitType,
	opcode.GameServerAutoAttackStart:  func(r *wire.Reader) Event { return AutoAttackStart{ObjectID: r.ReadInt32()} },
	opcode.GameServerAutoAttackStop:   func(r *wire.Reader) Event { return AutoAttackStop{ObjectID: r.ReadInt32()} },
	opcode.GameServerDoorInfo:         decodeDoorInfo,
	opcode.GameServerDoorStatusUpdate: decodeDoorStatusUpdate,

	opcode.GameServerAttack:                    decodeAttack,
	opcode.GameServerMagicSkillUse:             decodeMagicSkillUse,
	opcode.GameServerMagicSkillLaunched:        decodeMagicSkillLaunched,
	opcode.GameServerMagicSkillCanceled:        func(r *wire.Reader) Event { return MagicSkillCanceled{CasterID: r.ReadInt32()} },
	opcode.GameServerSkillList:                 decodeSkillList,
	opcode.GameServerSkillCoolTime:             decodeSkillCoolTime,
	opcode.GameServerRelationChanged:           decodeRelationChanged,
	opcode.GameServerSiegeAttackerList:         decodeSiegeAttackerList,
	opcode.GameServerSiegeDefenderList:         decodeSiegeDefenderList,
	opcode.GameServerAbnormalStatusUpdate:      decodeAbnormalStatusUpdate,
	opcode.GameServerEtcStatusUpdate:           decodeEtcStatusUpdate,
	opcode.GameServerPartySpelled:              decodePartySpelled,
	opcode.GameServerAskJoinParty:              decodeAskJoinParty,
	opcode.GameServerPartyMatchList:            decodePartyMatchList,
	opcode.GameServerPartyMatchDetail:          decodePartyMatchDetail,
	opcode.GameServerConfirmDlg:                decodeConfirmDlg,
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
	opcode.GameServerBuyList:                   decodeBuyList,
	opcode.GameServerSellList:                  decodeSellList,
	opcode.GameServerMultiSellList:             decodeMultiSellList,
	opcode.GameServerWarehouseDepositList:      decodeWarehouseDepositList,
	opcode.GameServerWarehouseWithdrawList:     decodeWarehouseWithdrawList,
	opcode.GameServerRecipeBookItemList:        decodeRecipeBookItemList,
	opcode.GameServerRecipeItemMakeInfo:        decodeRecipeItemMakeInfo,
	opcode.GameServerHennaEquipList:            decodeHennaEquipList,
	opcode.GameServerHennaInfo:                 decodeHennaInfo,
	opcode.GameServerChooseInventoryItem:       decodeChooseInventoryItem,
	opcode.GameServerEnchantResult:             decodeEnchantResult,

	opcode.GameServerPrivateStoreManageListSell: decodePrivateStoreManageListSell,
	opcode.GameServerPrivateStoreListSell:       decodePrivateStoreListSell,
	opcode.GameServerPrivateStoreMsgSell:        decodePrivateStoreMsgSell,
	opcode.GameServerPrivateStoreManageListBuy:  decodePrivateStoreManageListBuy,
	opcode.GameServerPrivateStoreListBuy:        decodePrivateStoreListBuy,
	opcode.GameServerPrivateStoreMsgBuy:         decodePrivateStoreMsgBuy,
	opcode.GameServerRecipeShopManageList:       decodeRecipeShopManageList,
	opcode.GameServerRecipeShopSellList:         decodeRecipeShopSellList,
	opcode.GameServerRecipeShopItemInfo:         decodeRecipeShopItemInfo,
	opcode.GameServerRecipeShopMsg:              decodeRecipeShopMsg,

	opcode.GameServerItemList:        decodeItemList,
	opcode.GameServerInventoryUpdate: decodeInventoryUpdate,

	opcode.GameServerSpawnItem: decodeSpawnItem,
	opcode.GameServerDropItem:  decodeDropItem,
	opcode.GameServerGetItem:   decodeGetItem,

	opcode.GameServerSendTradeRequest:  func(r *wire.Reader) Event { return SendTradeRequest{SenderID: r.ReadInt32()} },
	opcode.GameServerTradeStart:        decodeTradeStart,
	opcode.GameServerTradeOwnAdd:       decodeTradeOwnAdd,
	opcode.GameServerTradeOtherAdd:     decodeTradeOtherAdd,
	opcode.GameServerTradeItemUpdate:   decodeTradeItemUpdate,
	opcode.GameServerTradePressOwnOk:   func(*wire.Reader) Event { return TradePressOwnOk{} },
	opcode.GameServerTradePressOtherOk: func(*wire.Reader) Event { return TradePressOtherOk{} },
	opcode.GameServerSendTradeDone:     func(r *wire.Reader) Event { return SendTradeDone{Success: r.ReadInt32() == 1} },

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
	opcode.GameServerExAutoSoulShot:     decodeExAutoSoulShot,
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

	opcode.GameServerExStorageMaxCount: decodeExStorageMaxCount,
}

// DecodeEvent decodes a non-empty frame; ok is false for an opcode, or an
// extended sub-opcode, the brain does not consume, and for an extended frame
// too short to carry its sub-opcode. A frame shorter or longer than its
// layout is an error: each decoder consumes exactly len(raw).
func DecodeEvent(raw []byte) (ev Event, ok bool, err error) {
	if shared := sharedDecoders[raw[0]]; shared != nil {
		if ev, err = shared(raw); err != nil {
			return nil, false, fmt.Errorf("decode opcode %s: %w", opcodeName(raw), err)
		}
		return ev, true, nil
	}
	decode := eventDecoders[raw[0]]
	if raw[0] == opcode.GameServerExtended && len(raw) >= 3 {
		decode = extEventDecoders[uint16(raw[1])|uint16(raw[2])<<8]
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

// decodeMoveToLocation: object id, destination, origin
// (serverpackets/movetolocation.go).
func decodeMoveToLocation(r *wire.Reader) Event {
	return MoveToLocation{ObjectID: r.ReadInt32(), Dest: readPoint(r), Origin: readPoint(r)}
}

// decodeStopMove: object id, position, heading
// (serverpackets/movement_control.go).
func decodeStopMove(r *wire.Reader) Event {
	return StopMove{ObjectID: r.ReadInt32(), Pos: readPoint(r), Heading: r.ReadInt32()}
}

// decodeValidateLocation has StopMove's layout
// (serverpackets/movement_control.go).
func decodeValidateLocation(r *wire.Reader) Event {
	return ValidateLocation{ObjectID: r.ReadInt32(), Pos: readPoint(r), Heading: r.ReadInt32()}
}

// decodeTeleportToLocation: object id, position, fast flag as int32
// (serverpackets/teleporttolocation.go).
func decodeTeleportToLocation(r *wire.Reader) Event {
	return TeleportToLocation{ObjectID: r.ReadInt32(), Pos: readPoint(r), Fast: r.ReadInt32() != 0}
}

// decodeDeleteObject: object id, then 0 for a seated character and 1
// otherwise (serverpackets/deleteobject.go).
func decodeDeleteObject(r *wire.Reader) Event {
	return DeleteObject{ObjectID: r.ReadInt32(), Seated: r.ReadInt32() == 0}
}
