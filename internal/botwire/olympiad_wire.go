package botwire

import (
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

func exOlympiadModeEvent(p gameserver.ExOlympiadMode) Event { return ExOlympiadMode{Mode: p.Mode} }

func exOlympiadUserInfoEvent(p gameserver.ExOlympiadUserInfo) Event {
	return ExOlympiadUserInfo{
		Side: p.Side, ObjectID: p.ObjectID, Name: p.Name, ClassID: p.ClassID,
		HP: p.HP, MaxHP: p.MaxHP, CP: p.CP, MaxCP: p.MaxCP,
	}
}
