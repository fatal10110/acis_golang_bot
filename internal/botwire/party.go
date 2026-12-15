package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// AskJoinParty invites the bot into the party of the player named
// Requester, under loot rule Loot.
type AskJoinParty struct {
	Requester string
	Loot      int32
}

// JoinParty tells the bot, as an inviter, its invitee's answer: 1 accepted.
type JoinParty struct{ Response int32 }

// PartyMember is one row of the party window: a member's vitals. Gauges are
// the server's values truncated toward zero.
type PartyMember struct {
	ObjectID       int32
	Name           string
	CP, MaxCP      int32
	HP, MaxHP      int32
	MP, MaxMP      int32
	Level, ClassID int32
}

// PartySmallWindowAll is the whole party window, sent to a member who joins
// and to every member on a leader change: the leader, the loot rule and
// every member but the receiver.
type PartySmallWindowAll struct {
	LeaderID, Loot int32
	Members        []PartyMember
}

// PartySmallWindowAdd adds Member to the window of the members already in
// the party.
type PartySmallWindowAdd struct {
	LeaderID, Loot int32
	Member         PartyMember
}

// PartySmallWindowDelete removes the member ObjectID, who left or was
// expelled, from the window of the members who stay.
type PartySmallWindowDelete struct {
	ObjectID int32
	Name     string
}

// PartySmallWindowDeleteAll clears the window: the receiver left, the party
// dispersed, or a new leader's PartySmallWindowAll follows.
type PartySmallWindowDeleteAll struct{}

// PartySmallWindowUpdate refreshes a member's row after one of its gauges
// crossed a segment of the window's bar, so the values are coarse.
type PartySmallWindowUpdate struct{ Member PartyMember }

// PartyMemberAt is one member's position in PartyMemberPosition.
type PartyMemberAt struct {
	ObjectID int32
	Pos      Point
}

// PartyMemberPosition reports where every member, the receiver included,
// is: 6 s after the party forms, then every 12 s
// (internal/gameserver/network/party_channel.go).
type PartyMemberPosition struct{ Members []PartyMemberAt }

func (AskJoinParty) IsEvent() {}

func (JoinParty) IsEvent() {}

func (PartySmallWindowAll) IsEvent() {}

func (PartySmallWindowAdd) IsEvent() {}

func (PartySmallWindowDelete) IsEvent() {}

func (PartySmallWindowDeleteAll) IsEvent() {}

func (PartySmallWindowUpdate) IsEvent() {}

func (PartyMemberPosition) IsEvent() {}

// decodeAskJoinParty: requester name, loot rule (serverpackets/party.go).
func decodeAskJoinParty(r *wire.Reader) Event {
	return AskJoinParty{Requester: r.ReadString(), Loot: r.ReadInt32()}
}

// readPartyMember reads the vitals row: object id, name, CP, max CP, HP,
// max HP, MP, max MP, level, class id (writePartyMemberVitals).
func readPartyMember(r *wire.Reader) PartyMember {
	return PartyMember{
		ObjectID: r.ReadInt32(), Name: r.ReadString(),
		CP: r.ReadInt32(), MaxCP: r.ReadInt32(),
		HP: r.ReadInt32(), MaxHP: r.ReadInt32(),
		MP: r.ReadInt32(), MaxMP: r.ReadInt32(),
		Level: r.ReadInt32(), ClassID: r.ReadInt32(),
	}
}

// decodePartySmallWindowAll: leader id, loot rule, member count, then per
// member its vitals row, a zero and its race, both dropped. The count comes
// off the wire, so the loop ends at the first short read.
func decodePartySmallWindowAll(r *wire.Reader) Event {
	e := PartySmallWindowAll{LeaderID: r.ReadInt32(), Loot: r.ReadInt32()}
	for n := r.ReadInt32(); n > 0 && r.Err() == nil; n-- {
		m := readPartyMember(r)
		r.Skip(2 * 4)
		e.Members = append(e.Members, m)
	}
	return e
}

// decodePartySmallWindowAdd: leader id, loot rule, the vitals row, then two
// zeros.
func decodePartySmallWindowAdd(r *wire.Reader) Event {
	e := PartySmallWindowAdd{LeaderID: r.ReadInt32(), Loot: r.ReadInt32(), Member: readPartyMember(r)}
	r.Skip(2 * 4)
	return e
}

// decodePartySmallWindowDelete: object id, name.
func decodePartySmallWindowDelete(r *wire.Reader) Event {
	return PartySmallWindowDelete{ObjectID: r.ReadInt32(), Name: r.ReadString()}
}

// decodePartyMemberPosition: member count, then per member object id and
// position. The count comes off the wire, so the loop ends at the first
// short read.
func decodePartyMemberPosition(r *wire.Reader) Event {
	var e PartyMemberPosition
	for n := r.ReadInt32(); n > 0 && r.Err() == nil; n-- {
		e.Members = append(e.Members, PartyMemberAt{ObjectID: r.ReadInt32(), Pos: readPoint(r)})
	}
	return e
}

// EncodeRequestOustPartyMember expels the member named name from the
// party the bot leads; the server ignores it from anyone else or for a
// name no member has (network/party.go requestOustPartyMember).
func EncodeRequestOustPartyMember(name string) []byte {
	return clientFrame(gameclient.EncodeRequestOustPartyMember, gameclient.TargetName{Name: name})
}

// EncodeRequestChangePartyLeader hands the party the bot leads to the
// member named name; a dueling member is refused in silence
// (party/party.go ChangeLeader).
func EncodeRequestChangePartyLeader(name string) []byte {
	return clientFrame(gameclient.EncodeRequestChangePartyLeader, gameclient.TargetName{Name: name})
}

// EncodeRequestJoinParty invites the player named target into the bot's
// party under loot rule loot (botclient's lootFindersKeepers to
// lootByTurnSpoil; the server invites nobody under another rule, and a
// leader's invitation carries its party's rule whatever loot says).
func EncodeRequestJoinParty(target string, loot int32) []byte {
	return clientFrame(gameclient.EncodeRequestJoinParty, gameclient.RequestJoinParty{Target: target, LootRule: loot})
}

// EncodeRequestAnswerJoinParty answers the pending party invitation: 1
// accepts, 0 declines.
func EncodeRequestAnswerJoinParty(accept bool) []byte {
	return clientFrame(gameclient.EncodeRequestAnswerJoinParty, gameclient.Response{Response: wire.BoolInt32(accept)})
}

// EncodeRequestWithdrawParty leaves the bot's party; in none it does
// nothing.
func EncodeRequestWithdrawParty() []byte {
	return wire.NewPacketWriter(opcode.GameClientRequestWithdrawParty).Bytes()
}

func askJoinPartyEvent(p gameserver.AskJoinParty) Event {
	return AskJoinParty{Requester: p.Requester, Loot: p.Loot}
}

func joinPartyEvent(p gameserver.JoinParty) Event { return JoinParty{Response: p.Response} }

func partyMemberOf(m gameserver.PartyMemberVitals) PartyMember {
	return PartyMember{
		ObjectID: m.ObjectID, Name: m.Name,
		CP: m.CP, MaxCP: m.MaxCP, HP: m.HP, MaxHP: m.MaxHP, MP: m.MP, MaxMP: m.MaxMP,
		Level: m.Level, ClassID: m.ClassID,
	}
}

// partySmallWindowAllEvent drops each member's race, which the window shows
// and the brain does not keep.
func partySmallWindowAllEvent(p gameserver.PartySmallWindowAll) Event {
	return PartySmallWindowAll{LeaderID: p.LeaderID, Loot: p.Loot, Members: rowsOrNil(p.Members, func(m gameserver.PartyWindowMember) PartyMember {
		return partyMemberOf(m.PartyMemberVitals)
	})}
}

func partySmallWindowAddEvent(p gameserver.PartySmallWindowAdd) Event {
	return PartySmallWindowAdd{LeaderID: p.LeaderID, Loot: p.Loot, Member: partyMemberOf(p.Member)}
}

func partySmallWindowDeleteEvent(p gameserver.PartySmallWindowDelete) Event {
	return PartySmallWindowDelete{ObjectID: p.ObjectID, Name: p.Name}
}

func partySmallWindowUpdateEvent(p gameserver.PartySmallWindowUpdate) Event {
	return PartySmallWindowUpdate{Member: partyMemberOf(p.Member)}
}

func partyMemberPositionEvent(p gameserver.PartyMemberPosition) Event {
	return PartyMemberPosition{Members: rowsOrNil(p.Members, func(m gameserver.PartyMemberAt) PartyMemberAt {
		return PartyMemberAt{ObjectID: m.ObjectID, Pos: Point{X: m.X, Y: m.Y, Z: m.Z}}
	})}
}
