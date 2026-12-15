package botwire

// The events of the in-world packets the world model reads, made from the
// shared module's packets, and the two requests that enter and leave the
// world.

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// npcTemplateOffset is what NPCInfo adds to an NPC's template id.
const npcTemplateOffset = 1000000

// effectiveSpeed is a base speed times the movement multiplier, the speed
// the client moves the object at.
func effectiveSpeed(base int32, mult float64) int32 {
	return int32(float64(base) * mult)
}

// EncodeEnterWorld asks for the EnterWorld burst.
func EncodeEnterWorld() []byte {
	var w wire.Writer
	gameclient.EncodeEnterWorld(&w)
	return w.Bytes()
}

// EncodeLogout asks to leave the world.
func EncodeLogout() []byte {
	var w wire.Writer
	gameclient.EncodeLogout(&w)
	return w.Bytes()
}

func moveToLocationEvent(p gameserver.MoveToLocation) Event {
	return MoveToLocation{ObjectID: p.ObjectID, Dest: point(p.Destination), Origin: point(p.Origin)}
}

func stopMoveEvent(p gameserver.StopMove) Event {
	return StopMove{ObjectID: p.ObjectID, Pos: point(p.At), Heading: p.Heading}
}

func validateLocationEvent(p gameserver.ValidateLocation) Event {
	return ValidateLocation{ObjectID: p.ObjectID, Pos: point(p.At), Heading: p.Heading}
}

func teleportToLocationEvent(p gameserver.TeleportToLocation) Event {
	return TeleportToLocation{ObjectID: p.ObjectID, Pos: point(p.To), Fast: p.Fast}
}

func deleteObjectEvent(p gameserver.DeleteObject) Event {
	return DeleteObject{ObjectID: p.ObjectID, Seated: p.Seated}
}

func moveToPawnEvent(p gameserver.MoveToPawn) Event {
	return MoveToPawn{ObjectID: p.ObjectID, TargetID: p.TargetID, Distance: p.Distance, Origin: point(p.Origin)}
}

func changeWaitTypeEvent(p gameserver.ChangeWaitType) Event {
	return ChangeWaitType{ObjectID: p.ObjectID, Type: WaitType(p.WaitType), Pos: point(p.At)}
}

// cubics is a packet's cubic ids, in grant order; nil for none.
func cubics(ids []int) []int32 {
	if len(ids) == 0 {
		return nil
	}
	out := make([]int32, len(ids))
	for i, id := range ids {
		out[i] = int32(id)
	}
	return out
}

func userInfoEvent(p gameserver.UserInfo) Event {
	return UserInfo{
		ObjectID: p.ObjectID, Name: p.Name, Pos: point(p.At), Heading: p.Heading,
		Race: p.Race, Sex: p.Sex, BaseClass: p.VisibleClassID, ClassID: p.ClassID,
		Level: p.Level, Exp: p.Exp, SP: p.SP,
		HP: p.CurHP, MaxHP: p.MaxHP, MP: p.CurMP, MaxMP: p.MaxMP, CP: p.CurCP, MaxCP: p.MaxCP,
		Load: p.CurrentWeight, MaxLoad: p.WeightLimit,
		PvPFlag: p.PvPFlag, Karma: p.Karma,
		InvLimit:  int32(p.InventoryLimit),
		RunSpeed:  effectiveSpeed(p.RunSpd, p.MoveMultiplier),
		WalkSpeed: effectiveSpeed(p.WalkSpd, p.MoveMultiplier),
		SwimSpeed: effectiveSpeed(p.SwimSpd, p.MoveMultiplier),
		Running:   p.Running, Noble: p.Noble,
		PAtkSpd: p.PAtkSpd, PAtk: p.PAtk, PDef: p.PDef, Evasion: p.Evasion, Accuracy: p.Accuracy,
		STR: p.STR, DEX: p.DEX, CON: p.CON, INT: p.INT, WIT: p.WIT, MEN: p.MEN,
		Critical: p.CriticalRate, MAtk: p.MAtk, CastSpd: p.MAtkSpd, MDef: p.MDef,
		CollisionRadius: p.CollisionRadius, CollisionHeight: p.CollisionHeight,
		StoreType: p.OperateType, IsGM: p.IsGM,
		ClanID: p.ClanID, AllyID: p.AllyID, Relation: p.Relation, Abnormal: p.AbnormalEffect,
		PKKills: p.PKKills, PvPKills: p.PvPKills,
		Cubics: cubics(p.CubicIDs),
	}
}

// Places of the two hands in CharInfo's paperdoll, after the hair accessory
// and the head.
const (
	charInfoRHand = 2
	charInfoLHand = 3
)

func charInfoEvent(p gameserver.CharInfo) Event {
	return CharInfo{
		ObjectID: p.ObjectID, Name: p.Name, Pos: point(p.At), Heading: p.Heading,
		ClassID: p.ClassID, PvPFlag: p.PvPFlag, Karma: p.Karma,
		RunSpeed:  effectiveSpeed(p.RunSpd, p.MoveMultiplier),
		WalkSpeed: effectiveSpeed(p.WalkSpd, p.MoveMultiplier),
		Sitting:   !p.Standing, Running: p.Running, InCombat: p.InCombat, Dead: p.AlikeDead,
		StoreType: p.OperateType,
		RHand:     p.PaperdollTemplateIDs[charInfoRHand], LHand: p.PaperdollTemplateIDs[charInfoLHand],
		CollisionRadius: p.CollisionRadius,
		ClanID:          p.ClanID, AllyID: p.AllyID, Abnormal: p.AbnormalEffect,
		CP: p.CurCP, MaxCP: p.MaxCP, DuelTeam: p.Team,
	}
}

func npcInfoEvent(p gameserver.NPCInfo) Event {
	return NPCInfo{
		ObjectID: p.ObjectID, NPCID: p.TemplateID - npcTemplateOffset, Attackable: p.Attackable,
		Pos: point(p.At), Heading: p.Heading,
		RunSpeed:  effectiveSpeed(p.RunSpd, p.MoveMultiplier),
		WalkSpeed: effectiveSpeed(p.WalkSpd, p.MoveMultiplier),
		Running:   p.Running, InCombat: p.InCombat, Dead: p.AlikeDead, Summon: p.Summon,
		PvPFlag: p.PvPFlag, Karma: p.Karma,
		CollisionRadius: p.CollisionRadius,
		Name:            p.Name, Title: p.Title,
	}
}

// statusUpdateEvent keeps the attributes the model holds and drops the rest.
func statusUpdateEvent(p gameserver.StatusUpdate) Event {
	s := StatusUpdate{ObjectID: p.ObjectID}
	for _, a := range p.Attributes {
		v := int32(a.Value)
		var f StatusFields
		switch a.Type {
		case wireconst.StatusCurrentHP:
			f, s.HP = StatusHP, v
		case wireconst.StatusMaxHP:
			f, s.MaxHP = StatusMaxHP, v
		case wireconst.StatusCurrentMP:
			f, s.MP = StatusMP, v
		case wireconst.StatusMaxMP:
			f, s.MaxMP = StatusMaxMP, v
		case wireconst.StatusSP:
			f, s.SP = StatusSP, v
		case wireconst.StatusCurrentLoad:
			f, s.Load = StatusLoad, v
		case wireconst.StatusMaxLoad:
			f, s.MaxLoad = StatusMaxLoad, v
		case wireconst.StatusKarma:
			f, s.Karma = StatusKarma, v
		case wireconst.StatusCurrentCP:
			f, s.CP = StatusCP, v
		case wireconst.StatusMaxCP:
			f, s.MaxCP = StatusMaxCP, v
		}
		s.Set |= f
	}
	return s
}

// dieEvent: the village restart is the constant 1 the server writes in every
// Die, which the shared decoder checks and does not keep.
func dieEvent(p gameserver.Die) Event {
	return Die{
		ObjectID: p.ObjectID,
		Restart: RestartPoints{
			Village: true, ClanHall: p.Options.ClanHall, Castle: p.Options.Castle,
			SiegeHQ: p.Options.SiegeHQ, Fixed: p.Options.FixedRes,
		},
		Sweepable: p.Options.Sweep,
	}
}

func reviveEvent(p gameserver.Revive) Event { return Revive{ObjectID: p.ObjectID} }

func myTargetSelectedEvent(p gameserver.MyTargetSelected) Event {
	return MyTargetSelected{ObjectID: p.ObjectID, Color: uint16(p.Color)}
}

func targetUnselectedEvent(p gameserver.TargetUnselected) Event {
	return TargetUnselected{ObjectID: p.ObjectID, Pos: point(p.At)}
}

// systemMessageEvent keeps the first two texts, the first number (an item
// count is one) and the first item name.
func systemMessageEvent(p gameserver.SystemMessage) Event {
	m := SystemMessage{ID: p.ID}
	texts, numbered := 0, false
	for _, a := range p.Params {
		switch a.Type {
		case wireconst.SystemMessageParamText:
			if texts < len(m.Text) {
				m.Text[texts] = a.Text
				texts++
			}
		case wireconst.SystemMessageParamNumber, wireconst.SystemMessageParamItemNumber:
			if !numbered {
				m.Number, numbered = a.Value, true
			}
		case wireconst.SystemMessageParamItemName:
			if m.Item == 0 {
				m.Item = a.Value
			}
		}
	}
	return m
}

func creatureSayEvent(p gameserver.CreatureSay) Event {
	return CreatureSay{ObjectID: p.ObjectID, Type: p.SayType, Name: p.Name, Text: p.Text}
}
