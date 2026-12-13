package botwire

import (
	"fmt"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// The client packets read back, each the inverse of the encoder named on it:
// the brain specs assert the frames a brain wrote by opcode and fields
// (docs/composition.md section 1, BT2), so every wire layout keeps one
// owner. Every field on the wire is kept, the ones the encoders hold
// constant too. The set is what the specs read; a spec set that reads
// another packet adds its decoder. The server's shared client-packet
// decoders replace these (fatal10110/acis_golang#5657).

// ClientPacket is a client packet DecodeClientPacket read.
type ClientPacket interface{ IsClientPacket() }

// ClientMoveBackwardToLocation reads EncodeMoveBackwardToLocation.
type ClientMoveBackwardToLocation struct {
	To, Origin Point
	Movement   int32
}

// ClientAction reads EncodeAction.
type ClientAction struct {
	ObjectID int32
	Origin   Point
	Shift    bool
}

// ClientAttackRequest reads EncodeAttackRequest.
type ClientAttackRequest struct {
	ObjectID int32
	Origin   Point
	Shift    bool
}

// ClientRequestMagicSkillUse reads EncodeRequestMagicSkillUse.
type ClientRequestMagicSkillUse struct {
	SkillID     int32
	Ctrl, Shift bool
}

// ClientRequestActionUse reads EncodeRequestActionUse.
type ClientRequestActionUse struct {
	ID          int32
	Ctrl, Shift bool
}

// ClientRequestSocialAction reads EncodeRequestSocialAction.
type ClientRequestSocialAction struct{ ID int32 }

// ClientSay2 reads EncodeSay2 and EncodeSay2Tell; Target is on the wire of a
// whisper (ChatTell) only.
type ClientSay2 struct {
	Text    string
	Channel int32
	Target  string
}

// ClientValidatePosition reads EncodeValidatePosition.
type ClientValidatePosition struct {
	Pos             Point
	Heading, BoatID int32
}

// ClientAppearing reads EncodeAppearing.
type ClientAppearing struct{}

// ClientRequestRestartPoint reads EncodeRequestRestartPoint.
type ClientRequestRestartPoint struct{ Kind int32 }

// ClientLogout reads EncodeLogout.
type ClientLogout struct{}

// ClientUseItem reads EncodeUseItem.
type ClientUseItem struct {
	ObjectID int32
	Ctrl     bool
}

// ClientRequestAutoSoulShot reads EncodeRequestAutoSoulShot.
type ClientRequestAutoSoulShot struct {
	TemplateID int32
	Enable     bool
}

// ClientRequestItemList reads EncodeRequestItemList.
type ClientRequestItemList struct{}

// ClientRequestDropItem reads EncodeRequestDropItem.
type ClientRequestDropItem struct {
	ObjectID, Count int32
	Pos             Point
}

// ClientRequestTargetCancel reads EncodeRequestTargetCancel: Unselect is 0
// for the Esc that stops a cast.
type ClientRequestTargetCancel struct{ Unselect uint16 }

// ClientRequestBypassToServer reads EncodeRequestBypassToServer.
type ClientRequestBypassToServer struct{ Command string }

// ClientDlgAnswer reads EncodeDlgAnswer.
type ClientDlgAnswer struct {
	MessageID   int32
	Accept      bool
	RequesterID int32
}

// ClientRequestJoinParty reads EncodeRequestJoinParty.
type ClientRequestJoinParty struct {
	Target string
	Loot   int32
}

// ClientRequestAnswerJoinParty reads EncodeRequestAnswerJoinParty.
type ClientRequestAnswerJoinParty struct{ Accept bool }

// ClientAnswerJoinPartyRoom reads EncodeAnswerJoinPartyRoom.
type ClientAnswerJoinPartyRoom struct{ Accept bool }

// ClientAnswerTradeRequest reads EncodeAnswerTradeRequest.
type ClientAnswerTradeRequest struct{ Accept bool }

// ClientTradeRequest reads EncodeTradeRequest.
type ClientTradeRequest struct{ ObjectID int32 }

// ClientAddTradeItem reads EncodeAddTradeItem.
type ClientAddTradeItem struct{ TradeID, ObjectID, Count int32 }

// ClientTradeDone reads EncodeTradeDone.
type ClientTradeDone struct{ Confirm bool }

// ClientRequestUserCommand reads EncodeRequestUserCommand.
type ClientRequestUserCommand struct{ ID int32 }

// ClientRequestWithdrawParty reads EncodeRequestWithdrawParty.
type ClientRequestWithdrawParty struct{}

// ClientRequestAnswerJoinPledge reads EncodeRequestAnswerJoinPledge.
type ClientRequestAnswerJoinPledge struct{ Accept bool }

// ClientSkillRequest reads EncodeSkillRequest: Op says which of
// RequestAcquireSkillInfo and RequestAcquireSkill it is.
type ClientSkillRequest struct {
	Op              byte
	ID, Level, Type int32
}

// ClientRequestBuyItem reads EncodeRequestBuyItem.
type ClientRequestBuyItem struct {
	ListID int32
	Rows   []BuyRow
}

// ClientRequestSellItem reads EncodeRequestSellItem.
type ClientRequestSellItem struct {
	ListID int32
	Rows   []SellRow
}

// ClientRequestSiegeAttackerList is what EncodeRequestSiegeAttackerList
// writes.
type ClientRequestSiegeAttackerList struct{ CastleID int32 }

// ClientRequestSiegeDefenderList is what EncodeRequestSiegeDefenderList
// writes.
type ClientRequestSiegeDefenderList struct{ CastleID int32 }

// ClientMultiSellChoose reads EncodeMultiSellChoose.
type ClientMultiSellChoose struct{ ListID, EntryID, Amount int32 }

// IsClientPacket marks a ClientPacket.
func (ClientMoveBackwardToLocation) IsClientPacket()  {}
func (ClientAction) IsClientPacket()                  {}
func (ClientAttackRequest) IsClientPacket()           {}
func (ClientRequestMagicSkillUse) IsClientPacket()    {}
func (ClientRequestActionUse) IsClientPacket()        {}
func (ClientRequestSocialAction) IsClientPacket()     {}
func (ClientSay2) IsClientPacket()                    {}
func (ClientValidatePosition) IsClientPacket()        {}
func (ClientAppearing) IsClientPacket()               {}
func (ClientRequestRestartPoint) IsClientPacket()     {}
func (ClientLogout) IsClientPacket()                  {}
func (ClientUseItem) IsClientPacket()                 {}
func (ClientRequestAutoSoulShot) IsClientPacket()     {}
func (ClientRequestItemList) IsClientPacket()         {}
func (ClientRequestDropItem) IsClientPacket()         {}
func (ClientRequestTargetCancel) IsClientPacket()     {}
func (ClientRequestBypassToServer) IsClientPacket()   {}
func (ClientDlgAnswer) IsClientPacket()               {}
func (ClientRequestJoinParty) IsClientPacket()        {}
func (ClientRequestAnswerJoinParty) IsClientPacket()  {}
func (ClientAnswerJoinPartyRoom) IsClientPacket()     {}
func (ClientAnswerTradeRequest) IsClientPacket()      {}
func (ClientTradeRequest) IsClientPacket()            {}
func (ClientRequestUserCommand) IsClientPacket()      {}
func (ClientAddTradeItem) IsClientPacket()            {}
func (ClientTradeDone) IsClientPacket()               {}
func (ClientRequestWithdrawParty) IsClientPacket()    {}
func (ClientRequestAnswerJoinPledge) IsClientPacket() {}
func (ClientSkillRequest) IsClientPacket()            {}
func (ClientRequestBuyItem) IsClientPacket()          {}
func (ClientRequestSellItem) IsClientPacket()         {}
func (ClientMultiSellChoose) IsClientPacket()         {}

func (ClientRequestSiegeAttackerList) IsClientPacket() {}
func (ClientRequestSiegeDefenderList) IsClientPacket() {}

func (ClientRequestRecipeItemMakeSelf) IsClientPacket() {}

// ClientRequestRecipeItemMakeSelf reads EncodeRequestRecipeItemMakeSelf.
type ClientRequestRecipeItemMakeSelf struct{ RecipeID int32 }

// DecodeClientPacket reads a client frame, opcode first. It consumes exactly
// the whole frame: a short one, one with bytes left over and an opcode with
// no decoder are errors.
func DecodeClientPacket(frame []byte) (ClientPacket, error) {
	r := wire.NewReader(frame)
	op := r.ReadUint8()
	if r.Err() != nil {
		return nil, fmt.Errorf("decode client packet: empty frame: %w", r.Err())
	}
	p := readClientPacket(r, op)
	switch {
	case p == nil:
		return nil, fmt.Errorf("decode client packet: no decoder for % x", frame[:min(len(frame), 3)])
	case r.Err() != nil:
		return nil, fmt.Errorf("decode client packet %#02x: %w", op, r.Err())
	case r.Remaining() != 0:
		return nil, fmt.Errorf("decode client packet %#02x: %d bytes left over", op, r.Remaining())
	}
	return p, nil
}

// readClientPacket reads the fields of packet op, nil when no decoder reads
// it.
func readClientPacket(r *wire.Reader, op byte) ClientPacket {
	switch op {
	case opcode.GameClientMoveBackwardToLocation:
		return ClientMoveBackwardToLocation{To: readPoint(r), Origin: readPoint(r), Movement: r.ReadInt32()}
	case opcode.GameClientAction:
		return ClientAction{ObjectID: r.ReadInt32(), Origin: readPoint(r), Shift: r.ReadUint8() != 0}
	case opcode.GameClientAttackRequest:
		return ClientAttackRequest{ObjectID: r.ReadInt32(), Origin: readPoint(r), Shift: r.ReadUint8() != 0}
	case opcode.GameClientRequestMagicSkillUse:
		return ClientRequestMagicSkillUse{SkillID: r.ReadInt32(), Ctrl: r.ReadInt32() != 0, Shift: r.ReadUint8() != 0}
	case opcode.GameClientRequestActionUse:
		return ClientRequestActionUse{ID: r.ReadInt32(), Ctrl: r.ReadInt32() != 0, Shift: r.ReadUint8() != 0}
	case opcode.GameClientRequestSocialAction:
		return ClientRequestSocialAction{ID: r.ReadInt32()}
	case opcode.GameClientSay2:
		p := ClientSay2{Text: r.ReadString(), Channel: r.ReadInt32()}
		if p.Channel == ChatTell {
			p.Target = r.ReadString()
		}
		return p
	case opcode.GameClientValidatePosition:
		return ClientValidatePosition{Pos: readPoint(r), Heading: r.ReadInt32(), BoatID: r.ReadInt32()}
	case opcode.GameClientAppearing:
		return ClientAppearing{}
	case opcode.GameClientRequestRestartPoint:
		return ClientRequestRestartPoint{Kind: r.ReadInt32()}
	case opcode.GameClientLogout:
		return ClientLogout{}
	case opcode.GameClientUseItem:
		return ClientUseItem{ObjectID: r.ReadInt32(), Ctrl: r.ReadInt32() != 0}
	case opcode.GameClientExtended:
		switch r.ReadUint16() {
		case opcode.GameClientRequestAutoSoulShot:
			return ClientRequestAutoSoulShot{TemplateID: r.ReadInt32(), Enable: r.ReadInt32() != 0}
		case opcode.GameClientAnswerJoinPartyRoom:
			return ClientAnswerJoinPartyRoom{Accept: r.ReadInt32() != 0}
		}
		return nil
	case opcode.GameClientRequestItemList:
		return ClientRequestItemList{}
	case opcode.GameClientRequestDropItem:
		return ClientRequestDropItem{ObjectID: r.ReadInt32(), Count: r.ReadInt32(), Pos: readPoint(r)}
	case opcode.GameClientRequestTargetCancel:
		return ClientRequestTargetCancel{Unselect: r.ReadUint16()}
	case opcode.GameClientRequestBypassToServer:
		return ClientRequestBypassToServer{Command: r.ReadString()}
	case opcode.GameClientDlgAnswer:
		return ClientDlgAnswer{MessageID: r.ReadInt32(), Accept: r.ReadInt32() != 0, RequesterID: r.ReadInt32()}
	case opcode.GameClientRequestJoinParty:
		return ClientRequestJoinParty{Target: r.ReadString(), Loot: r.ReadInt32()}
	case opcode.GameClientRequestAnswerJoinParty:
		return ClientRequestAnswerJoinParty{Accept: r.ReadInt32() != 0}
	case opcode.GameClientAnswerTradeRequest:
		return ClientAnswerTradeRequest{Accept: r.ReadInt32() != 0}
	case opcode.GameClientTradeRequest:
		return ClientTradeRequest{ObjectID: r.ReadInt32()}
	case opcode.GameClientAddTradeItem:
		return ClientAddTradeItem{TradeID: r.ReadInt32(), ObjectID: r.ReadInt32(), Count: r.ReadInt32()}
	case opcode.GameClientTradeDone:
		return ClientTradeDone{Confirm: r.ReadInt32() != 0}
	case opcode.GameClientRequestUserCommand:
		return ClientRequestUserCommand{ID: r.ReadInt32()}
	case opcode.GameClientRequestWithdrawParty:
		return ClientRequestWithdrawParty{}
	case opcode.GameClientRequestAnswerJoinPledge:
		return ClientRequestAnswerJoinPledge{Accept: r.ReadInt32() != 0}
	case opcode.GameClientRequestAcquireSkillInfo, opcode.GameClientRequestAcquireSkill:
		return ClientSkillRequest{Op: op, ID: r.ReadInt32(), Level: r.ReadInt32(), Type: r.ReadInt32()}
	case opcode.GameClientRequestBuyItem:
		p := ClientRequestBuyItem{ListID: r.ReadInt32()}
		for n := r.ReadInt32(); n != 0 && r.Err() == nil; n-- {
			p.Rows = append(p.Rows, BuyRow{Item: r.ReadInt32(), Count: r.ReadInt32()})
		}
		return p
	case opcode.GameClientRequestSellItem:
		p := ClientRequestSellItem{ListID: r.ReadInt32()}
		for n := r.ReadInt32(); n != 0 && r.Err() == nil; n-- {
			p.Rows = append(p.Rows, SellRow{Object: r.ReadInt32(), Item: r.ReadInt32(), Count: r.ReadInt32()})
		}
		return p
	case opcode.GameClientMultiSellChoose:
		return ClientMultiSellChoose{ListID: r.ReadInt32(), EntryID: r.ReadInt32(), Amount: r.ReadInt32()}
	case opcode.GameClientRequestSiegeAttackerList:
		return ClientRequestSiegeAttackerList{CastleID: r.ReadInt32()}
	case opcode.GameClientRequestSiegeDefenderList:
		return ClientRequestSiegeDefenderList{CastleID: r.ReadInt32()}
	case opcode.GameClientRequestRecipeItemMakeSelf:
		return ClientRequestRecipeItemMakeSelf{RecipeID: r.ReadInt32()}
	}
	return nil
}
