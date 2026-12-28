package botwire

import (
	"bytes"
	"fmt"
	"math"

	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// The client packets read back, each the inverse of the encoder named on it:
// the brain specs assert the frames a brain wrote by opcode and fields
// (docs/composition.md section 1, BT2). The shared module's decoders read
// the fields, so every wire layout keeps one owner. What is here is the
// routing by opcode, which the module has none of, and the specs' view of
// each packet: every field on the wire is kept, the ones the encoders hold
// constant too. The set is what the specs read; a spec set that reads
// another packet adds its view.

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
func (ClientRequestRecipeBookDestroy) IsClientPacket()  {}

// ClientRequestRecipeBookDestroy reads EncodeRequestRecipeBookDestroy.
type ClientRequestRecipeBookDestroy struct{ RecipeID int32 }

// ClientRequestRecipeItemMakeSelf reads EncodeRequestRecipeItemMakeSelf.
type ClientRequestRecipeItemMakeSelf struct{ RecipeID int32 }

// DecodeClientPacket reads a client frame, opcode first. It consumes exactly
// the whole frame: a short one, one with bytes left over and an opcode with
// no decoder are errors.
func DecodeClientPacket(frame []byte) (ClientPacket, error) {
	if len(frame) == 0 {
		return nil, fmt.Errorf("decode client packet: empty frame")
	}
	p, err := readClientPacket(frame)
	if err != nil {
		return nil, fmt.Errorf("decode client packet % x: %w", frame[:min(len(frame), 3)], err)
	}
	if p == nil {
		return nil, fmt.Errorf("decode client packet: no decoder for % x", frame[:min(len(frame), 3)])
	}
	return p, nil
}

// readClientPacket reads the packet of frame, nil when no decoder reads it.
func readClientPacket(frame []byte) (ClientPacket, error) {
	switch op := frame[0]; op {
	case opcode.GameClientMoveBackwardToLocation:
		return exact(frame, decodeMove, gameclient.EncodeMoveBackwardToLocation, func(r gameclient.MoveBackwardToLocation) ClientPacket {
			return ClientMoveBackwardToLocation{
				To:       Point{X: r.TargetX, Y: r.TargetY, Z: r.TargetZ},
				Origin:   Point{X: r.OriginX, Y: r.OriginY, Z: r.OriginZ},
				Movement: r.MoveMovement,
			}
		})
	case opcode.GameClientAction:
		return exact(frame, gameclient.DecodeAction, gameclient.EncodeAction, func(r gameclient.Action) ClientPacket {
			return ClientAction{ObjectID: r.ObjectID, Origin: Point{X: r.OriginX, Y: r.OriginY, Z: r.OriginZ}, Shift: r.Shift}
		})
	case opcode.GameClientAttackRequest:
		return exact(frame, gameclient.DecodeAttackRequest, gameclient.EncodeAttackRequest, func(r gameclient.AttackRequest) ClientPacket {
			return ClientAttackRequest{ObjectID: r.ObjectID, Origin: Point{X: r.OriginX, Y: r.OriginY, Z: r.OriginZ}, Shift: r.Shift}
		})
	case opcode.GameClientRequestMagicSkillUse:
		return exact(frame, gameclient.DecodeRequestMagicSkillUse, gameclient.EncodeRequestMagicSkillUse, func(r gameclient.RequestMagicSkillUse) ClientPacket {
			return ClientRequestMagicSkillUse{SkillID: r.SkillID, Ctrl: r.CtrlPressed, Shift: r.ShiftPressed}
		})
	case opcode.GameClientRequestActionUse:
		return exact(frame, gameclient.DecodeRequestActionUse, gameclient.EncodeRequestActionUse, func(r gameclient.RequestActionUse) ClientPacket {
			return ClientRequestActionUse{ID: r.ActionID, Ctrl: r.CtrlPressed, Shift: r.ShiftPressed}
		})
	case opcode.GameClientRequestSocialAction:
		return exact(frame, gameclient.DecodeRequestSocialAction, gameclient.EncodeRequestSocialAction, func(r gameclient.RequestSocialAction) ClientPacket {
			return ClientRequestSocialAction{ID: r.ActionID}
		})
	case opcode.GameClientSay2:
		return exact(frame, gameclient.DecodeSay2, gameclient.EncodeSay2, func(r gameclient.Say2) ClientPacket {
			return ClientSay2{Text: r.Text, Channel: r.Type, Target: r.Target}
		})
	case opcode.GameClientValidatePosition:
		return exact(frame, gameclient.DecodeValidatePosition, gameclient.EncodeValidatePosition, func(r gameclient.ValidatePosition) ClientPacket {
			return ClientValidatePosition{Pos: Point{X: r.X, Y: r.Y, Z: r.Z}, Heading: r.Heading, BoatID: r.BoatID}
		})
	case opcode.GameClientAppearing:
		return exact(frame, gameclient.DecodeAppearing, gameclient.EncodeAppearing, func(gameclient.Appearing) ClientPacket {
			return ClientAppearing{}
		})
	case opcode.GameClientRequestRestartPoint:
		return exact(frame, gameclient.DecodeRequestRestartPoint, gameclient.EncodeRequestRestartPoint, func(r gameclient.RequestRestartPoint) ClientPacket {
			return ClientRequestRestartPoint{Kind: r.RequestType}
		})
	case opcode.GameClientLogout:
		return opcodeOnly(frame, ClientLogout{})
	case opcode.GameClientUseItem:
		return exact(frame, gameclient.DecodeUseItem, gameclient.EncodeUseItem, func(r gameclient.UseItem) ClientPacket {
			return ClientUseItem{ObjectID: r.ObjectID, Ctrl: r.CtrlPressed}
		})
	case opcode.GameClientExtended:
		return readExtendedClientPacket(frame)
	case opcode.GameClientRequestItemList:
		return opcodeOnly(frame, ClientRequestItemList{})
	case opcode.GameClientRequestDropItem:
		return exact(frame, gameclient.DecodeRequestDropItem, gameclient.EncodeRequestDropItem, func(r gameclient.RequestDropItem) ClientPacket {
			return ClientRequestDropItem{ObjectID: r.ObjectID, Count: r.Count, Pos: Point{X: r.X, Y: r.Y, Z: r.Z}}
		})
	case opcode.GameClientRequestTargetCancel:
		return exact(frame, gameclient.DecodeRequestTargetCancel, gameclient.EncodeRequestTargetCancel, func(r gameclient.RequestTargetCancel) ClientPacket {
			return ClientRequestTargetCancel{Unselect: r.Unselect}
		})
	case opcode.GameClientRequestBypassToServer:
		return exact(frame, gameclient.DecodeRequestBypassToServer, gameclient.EncodeRequestBypassToServer, func(r gameclient.RequestBypassToServer) ClientPacket {
			return ClientRequestBypassToServer{Command: r.Command}
		})
	case opcode.GameClientDlgAnswer:
		return exact(frame, gameclient.DecodeDlgAnswer, gameclient.EncodeDlgAnswer, func(r gameclient.DlgAnswer) ClientPacket {
			return ClientDlgAnswer{MessageID: r.MessageID, Accept: r.Answer != 0, RequesterID: r.RequesterID}
		})
	case opcode.GameClientRequestJoinParty:
		return exact(frame, gameclient.DecodeRequestJoinParty, gameclient.EncodeRequestJoinParty, func(r gameclient.RequestJoinParty) ClientPacket {
			return ClientRequestJoinParty{Target: r.Target, Loot: r.LootRule}
		})
	case opcode.GameClientRequestAnswerJoinParty:
		return exact(frame, gameclient.DecodeRequestAnswerJoinParty, gameclient.EncodeRequestAnswerJoinParty, func(r gameclient.Response) ClientPacket {
			return ClientRequestAnswerJoinParty{Accept: r.Response != 0}
		})
	case opcode.GameClientAnswerTradeRequest:
		return exact(frame, gameclient.DecodeAnswerTradeRequest, gameclient.EncodeAnswerTradeRequest, func(r gameclient.AnswerTradeRequest) ClientPacket {
			return ClientAnswerTradeRequest{Accept: r.Response != 0}
		})
	case opcode.GameClientTradeRequest:
		return exact(frame, gameclient.DecodeTradeRequest, gameclient.EncodeTradeRequest, func(r gameclient.TradeRequest) ClientPacket {
			return ClientTradeRequest{ObjectID: r.ObjectID}
		})
	case opcode.GameClientAddTradeItem:
		return exact(frame, gameclient.DecodeAddTradeItem, gameclient.EncodeAddTradeItem, func(r gameclient.AddTradeItem) ClientPacket {
			return ClientAddTradeItem{TradeID: r.TradeID, ObjectID: r.ObjectID, Count: r.Count}
		})
	case opcode.GameClientTradeDone:
		return exact(frame, gameclient.DecodeTradeDone, gameclient.EncodeTradeDone, func(r gameclient.TradeDone) ClientPacket {
			return ClientTradeDone{Confirm: r.Response != 0}
		})
	case opcode.GameClientRequestUserCommand:
		return exact(frame, gameclient.DecodeRequestUserCommand, gameclient.EncodeRequestUserCommand, func(r gameclient.RequestUserCommand) ClientPacket {
			return ClientRequestUserCommand{ID: r.CommandID}
		})
	case opcode.GameClientRequestWithdrawParty:
		return opcodeOnly(frame, ClientRequestWithdrawParty{})
	case opcode.GameClientRequestAnswerJoinPledge:
		return exact(frame, gameclient.DecodeRequestAnswerJoinPledge, gameclient.EncodeRequestAnswerJoinPledge, func(r gameclient.RequestAnswerJoinPledge) ClientPacket {
			return ClientRequestAnswerJoinPledge{Accept: r.Answer != 0}
		})
	case opcode.GameClientRequestAcquireSkillInfo:
		return exact(frame, gameclient.DecodeRequestAcquireSkillInfo, gameclient.EncodeRequestAcquireSkillInfo, func(r gameclient.RequestAcquireSkillInfo) ClientPacket {
			return ClientSkillRequest{Op: op, ID: r.SkillID, Level: r.Level, Type: r.SkillType}
		})
	case opcode.GameClientRequestAcquireSkill:
		return exact(frame, gameclient.DecodeRequestAcquireSkill, gameclient.EncodeRequestAcquireSkill, func(r gameclient.RequestAcquireSkill) ClientPacket {
			return ClientSkillRequest{Op: op, ID: r.SkillID, Level: r.Level, Type: r.SkillType}
		})
	case opcode.GameClientRequestBuyItem:
		return exact(frame, uncapped(gameclient.DecodeRequestBuyItem), gameclient.EncodeRequestBuyItem, func(r gameclient.RequestBuyItem) ClientPacket {
			p := ClientRequestBuyItem{ListID: r.ListID}
			for _, row := range r.Items {
				p.Rows = append(p.Rows, BuyRow{Item: row.ItemID, Count: row.Count})
			}
			return p
		})
	case opcode.GameClientRequestSellItem:
		return exact(frame, uncapped(gameclient.DecodeRequestSellItem), gameclient.EncodeRequestSellItem, func(r gameclient.RequestSellItem) ClientPacket {
			p := ClientRequestSellItem{ListID: r.ListID}
			for _, row := range r.Items {
				p.Rows = append(p.Rows, SellRow{Object: row.ObjectID, Item: row.ItemID, Count: row.Count})
			}
			return p
		})
	case opcode.GameClientMultiSellChoose:
		return exact(frame, gameclient.DecodeMultiSellChoose, gameclient.EncodeMultiSellChoose, func(r gameclient.MultiSellChoose) ClientPacket {
			return ClientMultiSellChoose{ListID: r.ListID, EntryID: r.EntryID, Amount: r.Amount}
		})
	case opcode.GameClientRequestSiegeAttackerList, opcode.GameClientRequestSiegeDefenderList:
		write := func(w *wire.Writer, r gameclient.RequestSiegeList) { gameclient.EncodeRequestSiegeList(w, r, op) }
		return exact(frame, gameclient.DecodeRequestSiegeList, write, func(r gameclient.RequestSiegeList) ClientPacket {
			if op == opcode.GameClientRequestSiegeAttackerList {
				return ClientRequestSiegeAttackerList{CastleID: r.ID}
			}
			return ClientRequestSiegeDefenderList{CastleID: r.ID}
		})
	case opcode.GameClientRequestRecipeItemMakeSelf:
		return exact(frame, gameclient.DecodeRequestRecipeItemMakeSelf, gameclient.EncodeRequestRecipeItemMakeSelf, func(r gameclient.RequestRecipeItemMakeSelf) ClientPacket {
			return ClientRequestRecipeItemMakeSelf{RecipeID: r.RecipeID}
		})
	case opcode.GameClientRequestRecipeBookDestroy:
		return exact(frame, gameclient.DecodeRequestRecipeBookDestroy, gameclient.EncodeRequestRecipeBookDestroy, func(r gameclient.RequestRecipeBookDestroy) ClientPacket {
			return ClientRequestRecipeBookDestroy{RecipeID: r.RecipeID}
		})
	}
	return nil, nil
}

// readExtendedClientPacket is readClientPacket for the two-opcode packets.
func readExtendedClientPacket(frame []byte) (ClientPacket, error) {
	r := wire.NewPacketReader(frame)
	sub := r.ReadUint16()
	if r.Err() != nil {
		return nil, r.Err()
	}
	switch sub {
	case opcode.GameClientRequestAutoSoulShot:
		return exact(frame, gameclient.DecodeRequestAutoSoulShot, gameclient.EncodeRequestAutoSoulShot, func(r gameclient.RequestAutoSoulShot) ClientPacket {
			return ClientRequestAutoSoulShot{TemplateID: r.ItemID, Enable: r.Type != 0}
		})
	case opcode.GameClientAnswerJoinPartyRoom:
		return exact(frame, gameclient.DecodeAnswerJoinPartyRoom, gameclient.EncodeAnswerJoinPartyRoom, func(r gameclient.Response) ClientPacket {
			return ClientAnswerJoinPartyRoom{Accept: r.Response != 0}
		})
	}
	return nil, nil
}

// exact is the view of the packet dec reads from frame. The shared decoders
// take more than a client sends: bytes left over, any int for a flag. So enc
// must write frame again from what dec read, which makes a spec see all of
// what the brain sent.
func exact[T any](frame []byte, dec func([]byte) (T, error), enc func(*wire.Writer, T), view func(T) ClientPacket) (ClientPacket, error) {
	req, err := dec(frame)
	if err != nil {
		return nil, err
	}
	if again := clientFrame(enc, req); !bytes.Equal(again, frame) {
		return nil, fmt.Errorf("frame of %d bytes, its fields write % x", len(frame), again)
	}
	return view(req), nil
}

// decodeMove is the shared decoder, refusing the frame with no movement
// field: the server takes it, and it writes back as it is.
func decodeMove(frame []byte) (gameclient.MoveBackwardToLocation, error) {
	req, err := gameclient.DecodeMoveBackwardToLocation(frame)
	if err == nil && req.MovementMissing {
		err = fmt.Errorf("no movement field")
	}
	return req, err
}

// uncapped is dec with no cap on its rows. The server's cap is its
// configuration's; the bot's own limits are checked elsewhere.
func uncapped[T any](dec func([]byte, int) (T, error)) func([]byte) (T, error) {
	return func(frame []byte) (T, error) { return dec(frame, math.MaxInt32) }
}

// opcodeOnly is p for a frame of its opcode and nothing else.
func opcodeOnly(frame []byte, p ClientPacket) (ClientPacket, error) {
	if len(frame) != 1 {
		return nil, fmt.Errorf("%d bytes after the opcode", len(frame)-1)
	}
	return p, nil
}
