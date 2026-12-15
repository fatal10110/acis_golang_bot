package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
)

// Values the in-world client packets carry (the server's
// internal/gameserver/network/client_loop.go and handler/chat/chat.go).
const (
	// ActionSitStand is the RequestActionUse id that toggles sitting.
	ActionSitStand int32 = 0
	// ActionWalkRun is the RequestActionUse id that toggles running.
	ActionWalkRun int32 = 1
	// ActionServitorAttack orders the servitor onto its owner's target,
	// ActionServitorStop sends it idle, back to following its owner
	// (network/summon.go actionServitorAttack, actionServitorStop). The
	// follow toggle (21) and the unsummon (52) are never sent
	// (docs/servitors.md section 2).
	ActionServitorAttack int32 = 22
	ActionServitorStop   int32 = 23
	// ActionDwarvenManufacture and ActionCommonManufacture open the
	// workshop (private manufacture store) set-up on the dwarven or the
	// common recipe book page; the server refuses one it cannot open with
	// ActionFailed (network/privatestore.go storeActionUse).
	ActionDwarvenManufacture int32 = 37
	ActionCommonManufacture  int32 = 51
	// ChatAll is the Say2 channel heard around the speaker; ChatShout and
	// ChatTrade the ones the server delivers to the players of a region.
	ChatAll   int32 = wireconst.SayTypeAll
	ChatShout int32 = wireconst.SayTypeShout
	ChatTrade int32 = wireconst.SayTypeTrade
	// MoveByMouse is the MoveBackwardToLocation movement field of a click.
	MoveByMouse int32 = 1
	// RestartVillage is the RequestRestartPoint type of the nearest town
	// (restart_selection.go).
	RestartVillage int32 = 0
)

// EncodeMoveBackwardToLocation asks to walk or run to to from origin, as a
// mouse click: target first, then origin, then the movement field.
func EncodeMoveBackwardToLocation(to, origin Point) []byte {
	return clientFrame(gameclient.EncodeMoveBackwardToLocation, gameclient.MoveBackwardToLocation{
		TargetX: to.X, TargetY: to.Y, TargetZ: to.Z,
		OriginX: origin.X, OriginY: origin.Y, OriginZ: origin.Z,
		MoveMovement: MoveByMouse,
	})
}

// EncodeAction clicks objectID from origin: the first click selects it, a
// click on the selected object acts on it (attack, talk, pick up).
func EncodeAction(objectID int32, origin Point) []byte {
	return clientFrame(gameclient.EncodeAction, gameclient.Action{ObjectID: objectID, OriginX: origin.X, OriginY: origin.Y, OriginZ: origin.Z})
}

// EncodeRequestActionUse runs action-bar command id with ctrl and shift
// released.
func EncodeRequestActionUse(id int32) []byte {
	return clientFrame(gameclient.EncodeRequestActionUse, gameclient.RequestActionUse{ActionID: id})
}

// EncodeRequestSocialAction plays emote id (the server accepts 2-13).
func EncodeRequestSocialAction(id int32) []byte {
	return clientFrame(gameclient.EncodeRequestSocialAction, gameclient.RequestSocialAction{ActionID: id})
}

// EncodeSay2 says text on channel; a tell (channel 2) would add the
// recipient, which no caller sends yet.
func EncodeSay2(text string, channel int32) []byte {
	return clientFrame(gameclient.EncodeSay2, gameclient.Say2{Text: text, Type: channel})
}

// EncodeValidatePosition reports the character at p facing heading, not on
// a boat.
func EncodeValidatePosition(p Point, heading int32) []byte {
	return clientFrame(gameclient.EncodeValidatePosition, gameclient.ValidatePosition{X: p.X, Y: p.Y, Z: p.Z, Heading: heading})
}

// EncodeAppearing tells the server the client has loaded the destination of
// a teleport, which puts the character back in the world.
func EncodeAppearing() []byte {
	return clientFrame(gameclient.EncodeAppearing, gameclient.Appearing{})
}

// EncodeRequestRestartPoint asks a dead character to restart at the point
// of type kind.
func EncodeRequestRestartPoint(kind int32) []byte {
	return clientFrame(gameclient.EncodeRequestRestartPoint, gameclient.RequestRestartPoint{RequestType: kind})
}

// EncodeAttackRequest force-attacks objectID from origin, as a ctrl-click:
// on the selected object the server attacks it whatever its PvP state, on
// any other object it only selects it (client_ingame.go
// handleAttackRequest). It has Action's layout.
func EncodeAttackRequest(objectID int32, origin Point) []byte {
	return clientFrame(gameclient.EncodeAttackRequest, gameclient.AttackRequest{ObjectID: objectID, OriginX: origin.X, OriginY: origin.Y, OriginZ: origin.Z})
}

// EncodeRequestMagicSkillUse casts skill id at the selected target, ctrl
// held for a forced cast, shift released (magic_skill_use.go).
func EncodeRequestMagicSkillUse(id int32, ctrl bool) []byte {
	return clientFrame(gameclient.EncodeRequestMagicSkillUse, gameclient.RequestMagicSkillUse{SkillID: id, CtrlPressed: ctrl})
}

// EncodeSay2Tell whispers text to the player named target.
func EncodeSay2Tell(target, text string) []byte {
	return clientFrame(gameclient.EncodeSay2, gameclient.Say2{Text: text, Type: ChatTell, Target: target})
}

// ChatTell is the Say2 channel of a whisper (say2.go say2Tell): the
// server answers a whisper with CreatureSay of that type to its target
// and an echo to the speaker, named "->" and the target's name
// (chat.go chatTell).
const ChatTell int32 = wireconst.SayTypeTell
