package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// AskJoinPledge invites the bot into the clan named Clan, by the player
// whose object id is RequesterID.
type AskJoinPledge struct {
	RequesterID int32
	Clan        string
}

// JoinPledge tells the bot it joined the clan ClanID.
type JoinPledge struct{ ClanID int32 }

// PledgeShowMemberListAll is one roster of the bot's clan: the main clan's
// when PledgeType is 0, else a sub-unit's, whose Name and Leader are the
// sub-unit's. The server sends the main roster first, on entering the world
// in a clan and on joining one (network/clan_view.go pledgeListFrames).
type PledgeShowMemberListAll struct {
	ClanID, PledgeType int32
	Name, Leader       string
	// ClanHallID is the clan hall the clan holds, 0 for none.
	ClanHallID int32
}

// PledgeShowMemberListDeleteAll clears and disables the clan window: the
// bot left its clan, or the clan was dissolved (network/clan.go
// sendLeftClan).
type PledgeShowMemberListDeleteAll struct{}

func (AskJoinPledge) IsEvent() {}

func (JoinPledge) IsEvent() {}

func (PledgeShowMemberListAll) IsEvent() {}

func (PledgeShowMemberListDeleteAll) IsEvent() {}

// EncodeRequestAnswerJoinPledge answers the pending clan invitation: 1
// accepts, 0 declines (clientpackets/pledge.go, any non-zero accepts).
func EncodeRequestAnswerJoinPledge(accept bool) []byte {
	return clientFrame(gameclient.EncodeRequestAnswerJoinPledge, gameclient.RequestAnswerJoinPledge{Answer: wire.BoolInt32(accept)})
}

// EncodeRequestJoinPledge invites the player whose object id is target
// into the sender's clan, sub-unit pledgeType (0 the main clan)
// (clientpackets/pledge.go).
func EncodeRequestJoinPledge(target, pledgeType int32) []byte {
	return clientFrame(gameclient.EncodeRequestJoinPledge, gameclient.RequestJoinPledge{TargetID: target, PledgeType: pledgeType})
}

func askJoinPledgeEvent(p gameserver.AskJoinPledge) Event {
	return AskJoinPledge{RequesterID: p.RequesterID, Clan: p.PledgeName}
}

func joinPledgeEvent(p gameserver.JoinPledge) Event { return JoinPledge{ClanID: p.ClanID} }

// pledgeShowMemberListAllEvent keeps the roster's header; the rows are not
// the brain's.
func pledgeShowMemberListAllEvent(p gameserver.PledgeShowMemberListAll) Event {
	return PledgeShowMemberListAll{ClanID: p.ClanID, PledgeType: p.PledgeType, Name: p.PledgeName, Leader: p.LeaderName, ClanHallID: p.ClanHallID}
}
