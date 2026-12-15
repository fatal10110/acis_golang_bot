package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

// EncodeRequestSiegeAttackerList asks for the attacking clans of castle id
// (clientpackets/siege.go: one int32). The server answers without a
// dialog (network/siege.go requestSiegeAttackerList); the brain sends one
// per bypassGap, at most nine per siege state change.
func EncodeRequestSiegeAttackerList(castle int32) []byte {
	return siegeListFrame(gameclient.OpcodeRequestSiegeAttackerList, castle)
}

// EncodeRequestSiegeDefenderList asks for the defending clans of castle id,
// paced like EncodeRequestSiegeAttackerList.
func EncodeRequestSiegeDefenderList(castle int32) []byte {
	return siegeListFrame(gameclient.OpcodeRequestSiegeDefenderList, castle)
}

func siegeClanOf(c gameserver.SiegeClan) SiegeClan {
	return SiegeClan{
		ClanID: c.ClanID, Name: c.Name, Leader: c.LeaderName, CrestID: c.CrestID,
		AllyID: c.AllyID, AllyName: c.AllyName, AllyCrest: c.AllyCrestID,
	}
}

func siegeAttackerListEvent(p gameserver.SiegeAttackerList) Event {
	return SiegeAttackerList{CastleID: p.ID, Clans: rowsOf(p.Attackers, siegeClanOf)}
}

func siegeDefenderListEvent(p gameserver.SiegeDefenderList) Event {
	return SiegeDefenderList{CastleID: p.ID, Clans: rowsOf(p.Defenders, func(d gameserver.SiegeDefender) SiegeClan {
		c := siegeClanOf(d.SiegeClan)
		c.Side = d.Side
		return c
	})}
}
