package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// decodeExDuelAskStart: requester name, int32 party flag.
func decodeExDuelAskStart(r *wire.Reader) Event {
	return ExDuelAskStart{Requester: r.ReadString(), Party: r.ReadInt32() != 0}
}

// decodeExDuelUpdateUserInfo: name, object id, class id, level, then HP, max
// HP, MP, max MP, CP, max CP, each an int32.
func decodeExDuelUpdateUserInfo(r *wire.Reader) Event {
	u := ExDuelUpdateUserInfo{Name: r.ReadString(), ObjectID: r.ReadInt32()}
	u.ClassID, u.Level = r.ReadInt32(), r.ReadInt32()
	u.HP, u.MaxHP = r.ReadInt32(), r.ReadInt32()
	u.MP, u.MaxMP = r.ReadInt32(), r.ReadInt32()
	u.CP, u.MaxCP = r.ReadInt32(), r.ReadInt32()
	return u
}

// EncodeRequestDuelStart challenges the player named name to a duel, or its
// party to a party duel. Its sender's pacing lands with its rule (X4); the
// per-connection frame bucket bounds it meanwhile.
func EncodeRequestDuelStart(name string, party bool) []byte {
	return clientFrame(gameclient.EncodeRequestDuelStart, gameclient.RequestDuelStart{Target: name, Party: party})
}

// EncodeRequestDuelAnswerStart answers an ExDuelAskStart: party echoes the
// kind of duel asked, accepted takes it. The middle int32 is unused by the
// server.
func EncodeRequestDuelAnswerStart(party, accepted bool) []byte {
	return clientFrame(gameclient.EncodeRequestDuelAnswerStart, gameclient.RequestDuelAnswerStart{Party: party, Accepted: accepted})
}

// EncodeRequestTargetCancel is the Esc key: unselect 0 stops the bot's cast
// inside its interrupt window and keeps the target, else clears the target
// (network/targeting.go). The brain's guards send one per own cast
// (botclient guardState.escFor), within the per-connection frame limits
// (network/floodprotector.go).
func EncodeRequestTargetCancel() []byte {
	return clientFrame(gameclient.EncodeRequestTargetCancel, gameclient.RequestTargetCancel{Unselect: 0})
}

func exDuelAskStartEvent(p gameserver.ExDuelAskStart) Event {
	return ExDuelAskStart{Requester: p.Requester, Party: p.Party}
}

func exDuelReadyEvent(p gameserver.ExDuelReady) Event { return ExDuelReady{Party: p.Party} }

func exDuelStartEvent(p gameserver.ExDuelStart) Event { return ExDuelStart{Party: p.Party} }

func exDuelEndEvent(p gameserver.ExDuelEnd) Event { return ExDuelEnd{Party: p.Party} }

func exDuelUpdateUserInfoEvent(p gameserver.ExDuelUpdateUserInfo) Event {
	return ExDuelUpdateUserInfo{
		Name: p.Name, ObjectID: p.ObjectID, ClassID: p.ClassID, Level: p.Level,
		HP: p.HP, MaxHP: p.MaxHP, MP: p.MP, MaxMP: p.MaxMP, CP: p.CP, MaxCP: p.MaxCP,
	}
}
