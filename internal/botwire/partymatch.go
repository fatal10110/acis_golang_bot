package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// PartyRoom is one row of the rooms list.
type PartyRoom struct {
	ID         int32
	Title      string
	Location   int32
	MinLevel   int32
	MaxLevel   int32
	Members    int32
	MaxMembers int32
	Leader     string
}

// PartyMatchList answers RequestListPartyWaiting: the rooms the asker may
// browse, none full (partymatch Rooms).
type PartyMatchList struct{ Rooms []PartyRoom }

// PartyMatchDetail shows the terms of the room the receiver is in: sent
// when it enters one, and when the room's terms change.
type PartyMatchDetail struct {
	RoomID, MaxMembers, MinLevel, MaxLevel, Loot, Location int32
	Title                                                  string
}

// ExClosePartyRoom closes the receiver's room window: it left the room,
// was ousted, or the room was disbanded.
type ExClosePartyRoom struct{}

// ExAskJoinPartyRoom invites the receiver into the room of the player named
// Requester (FrameExAskJoinPartyRoom). The invitation holds the receiver's
// one request slot, shared with party, trade, duel and friend requests,
// until AnswerJoinPartyRoom takes it or it lapses after 15 s
// (request.RequestTimeout).
type ExAskJoinPartyRoom struct{ Requester string }

func (PartyMatchList) IsEvent() {}

func (PartyMatchDetail) IsEvent() {}

func (ExClosePartyRoom) IsEvent() {}

func (ExAskJoinPartyRoom) IsEvent() {}

// decodePartyMatchList: a flag (1 when rows follow), the row count, then
// per row id, title, location, min level, max level, members, max members
// and leader name (FramePartyMatchList). The count comes off the wire, so
// the loop ends at the first short read.
func decodePartyMatchList(r *wire.Reader) Event {
	var e PartyMatchList
	r.Skip(4)
	for n := r.ReadInt32(); n > 0 && r.Err() == nil; n-- {
		e.Rooms = append(e.Rooms, PartyRoom{
			ID: r.ReadInt32(), Title: r.ReadString(), Location: r.ReadInt32(),
			MinLevel: r.ReadInt32(), MaxLevel: r.ReadInt32(),
			Members: r.ReadInt32(), MaxMembers: r.ReadInt32(), Leader: r.ReadString(),
		})
	}
	return e
}

// decodePartyMatchDetail: room id, max members, min level, max level,
// loot, location, title (FramePartyMatchDetail).
func decodePartyMatchDetail(r *wire.Reader) Event {
	return PartyMatchDetail{
		RoomID: r.ReadInt32(), MaxMembers: r.ReadInt32(), MinLevel: r.ReadInt32(),
		MaxLevel: r.ReadInt32(), Loot: r.ReadInt32(), Location: r.ReadInt32(), Title: r.ReadString(),
	}
}

// EncodeRequestListPartyWaiting opens the rooms window: the server puts the
// asker on the waiting list and answers PartyMatchList with the rooms at
// location whose level range levelMode filters. auto is unused by the
// server.
func EncodeRequestListPartyWaiting(auto, location, levelMode int32) []byte {
	return clientFrame(gameclient.EncodeRequestListPartyWaiting, gameclient.RequestListPartyWaiting{Auto: auto, Location: location, LevelMode: levelMode})
}

// EncodeRequestManagePartyRoom opens a room (roomID 0) or revises the room
// roomID the sender leads.
func EncodeRequestManagePartyRoom(roomID, maxMembers, minLevel, maxLevel, loot int32, title string) []byte {
	return clientFrame(gameclient.EncodeRequestManagePartyRoom, gameclient.RequestManagePartyRoom{
		RoomID: roomID, MaxMembers: maxMembers, MinLevel: minLevel, MaxLevel: maxLevel, Loot: loot, Title: title,
	})
}

// EncodeRequestJoinPartyRoom enters the room roomID (0: the first room
// location and levelMode list). A refusal is system message 1413; a sender
// off the waiting list enters nothing and hears nothing.
func EncodeRequestJoinPartyRoom(roomID, location, levelMode int32) []byte {
	return clientFrame(gameclient.EncodeRequestJoinPartyRoom, gameclient.RequestJoinPartyRoom{RoomID: roomID, Location: location, LevelMode: levelMode})
}

// EncodeRequestWithdrawPartyRoom leaves the room roomID: the room id, then
// an int the server reads and drops (clientpackets decodePartyRoomRef). A
// member of the leader's party stays.
func EncodeRequestWithdrawPartyRoom(roomID int32) []byte {
	return clientFrame(gameclient.EncodeRequestWithdrawPartyRoom, gameclient.PartyRoomRef{RoomID: roomID})
}

// EncodeRequestExitPartyMatchingWaitingRoom takes the sender off the
// waiting list; it has no body and no answer.
func EncodeRequestExitPartyMatchingWaitingRoom() []byte {
	w := wire.NewPacketWriter(opcode.GameClientExtended)
	w.WriteUint16(opcode.GameClientRequestExitPartyMatchingWaitingRoom)
	return w.Bytes()
}

// EncodeRequestAskJoinPartyRoom invites the player named target into the
// sender's room: the name (clientpackets DecodeRequestAskJoinPartyRoom). A
// target not online answers system message 145, a busy one S1IsBusyTryLater;
// else the target gets ExAskJoinPartyRoom.
func EncodeRequestAskJoinPartyRoom(target string) []byte {
	return clientFrame(gameclient.EncodeRequestAskJoinPartyRoom, gameclient.TargetName{Name: target})
}

// EncodeAnswerJoinPartyRoom answers the pending room invitation: int32 1
// accepts, 0 declines (clientpackets DecodeAnswerJoinPartyRoom). An accepted
// invitation enters the room only while the sender is on the waiting list;
// a full room or a level out of its range answers system message 1413.
func EncodeAnswerJoinPartyRoom(accept bool) []byte {
	return clientFrame(gameclient.EncodeAnswerJoinPartyRoom, gameclient.Response{Response: wire.BoolInt32(accept)})
}

func partyMatchListEvent(p gameserver.PartyMatchList) Event {
	return PartyMatchList{Rooms: rowsOrNil(p.Rooms, func(r gameserver.PartyRoom) PartyRoom {
		return PartyRoom{
			ID: r.ID, Title: r.Title, Location: r.Location, MinLevel: r.MinLevel, MaxLevel: r.MaxLevel,
			Members: r.Members, MaxMembers: r.MaxMembers, Leader: r.LeaderName,
		}
	})}
}

func partyMatchDetailEvent(p gameserver.PartyMatchDetail) Event {
	return PartyMatchDetail{
		RoomID: p.ID, MaxMembers: p.MaxMembers, MinLevel: p.MinLevel, MaxLevel: p.MaxLevel,
		Loot: p.Loot, Location: p.Location, Title: p.Title,
	}
}

func exAskJoinPartyRoomEvent(p gameserver.ExAskJoinPartyRoom) Event {
	return ExAskJoinPartyRoom{Requester: p.Requester}
}
