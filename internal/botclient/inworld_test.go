package botclient

import (
	"github.com/fatal10110/acis_golang/shared/model/location"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// The builders below write each packet as the server does, with the shared
// module's encoders. run and walk are the base speeds and mult the movement
// multiplier.

// sharedFrame is p as the server writes it.
func sharedFrame[P any](encode func(*wire.Writer, P), p P) []byte {
	var w wire.Writer
	encode(&w, p)
	return w.Bytes()
}

func serverLocation(p Point) location.Location {
	return location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}
}

// userInfoPacket writes UserInfo for u.
func userInfoPacket(u UserInfo, run, walk int32, mult float64) []byte {
	cubics := make([]int, len(u.Cubics))
	for i, id := range u.Cubics {
		cubics[i] = int(id)
	}
	return sharedFrame(gameserver.EncodeUserInfo, &gameserver.UserInfo{
		At: serverLocation(u.Pos), Heading: u.Heading, ObjectID: u.ObjectID, Name: u.Name,
		Race: u.Race, Sex: u.Sex, VisibleClassID: u.BaseClass, Level: u.Level, Exp: u.Exp,
		STR: u.STR, DEX: u.DEX, CON: u.CON, INT: u.INT, WIT: u.WIT, MEN: u.MEN,
		MaxHP: u.MaxHP, CurHP: u.HP, MaxMP: u.MaxMP, CurMP: u.MP, SP: u.SP,
		CurrentWeight: u.Load, WeightLimit: u.MaxLoad,
		PAtk: u.PAtk, PAtkSpd: u.PAtkSpd, PDef: u.PDef, Evasion: u.Evasion, Accuracy: u.Accuracy,
		CriticalRate: u.Critical, MAtk: u.MAtk, MAtkSpd: u.CastSpd, MDef: u.MDef,
		PvPFlag: u.PvPFlag, Karma: u.Karma, RunSpd: run, WalkSpd: walk, SwimSpd: 50,
		MoveMultiplier: mult, AtkSpdMultiplier: 1.1, CollisionRadius: u.CollisionRadius, CollisionHeight: 23.5,
		IsGM: u.IsGM, ClanID: u.ClanID, AllyID: u.AllyID, Relation: u.Relation, OperateType: u.StoreType,
		PKKills: u.PKKills, PvPKills: u.PvPKills, CubicIDs: cubics, AbnormalEffect: u.Abnormal,
		InventoryLimit: uint16(u.InvLimit), ClassID: u.ClassID, MaxCP: u.MaxCP, CurCP: u.CP,
		Noble: u.Noble, Running: u.Running,
	})
}

// charInfoPacket writes CharInfo for c, with cubics active cubics.
func charInfoPacket(c CharInfo, run, walk int32, mult float64, cubics int) []byte {
	ids := make([]int, cubics)
	for i := range ids {
		ids[i] = 1 + i
	}
	return sharedFrame(gameserver.EncodeCharInfo, &gameserver.CharInfo{
		At: serverLocation(c.Pos), ObjectID: c.ObjectID, Name: c.Name,
		// The hands are the third and fourth slots of the paperdoll.
		PaperdollTemplateIDs: [gameserver.CharInfoPaperdollSlots]int32{2: c.RHand, 3: c.LHand},
		PvPFlag:              c.PvPFlag, Karma: c.Karma, RunSpd: run, WalkSpd: walk, SwimSpd: 50,
		MoveMultiplier: mult, AtkSpdMultiplier: 1.1, CollisionRadius: c.CollisionRadius, CollisionHeight: 23.5,
		ClanID: c.ClanID, AllyID: c.AllyID,
		Standing: !c.Sitting, Running: c.Running, InCombat: c.InCombat, AlikeDead: c.Dead,
		OperateType: c.StoreType, CubicIDs: ids, AbnormalEffect: c.Abnormal,
		ClassID: c.ClassID, MaxCP: c.MaxCP, CurCP: c.CP, Team: c.DuelTeam, Heading: c.Heading,
	})
}

// npcInfoPacket writes NPCInfo for n.
func npcInfoPacket(n NPCInfo, run, walk int32, mult float64) []byte {
	return sharedFrame(gameserver.EncodeNPCInfo, &gameserver.NPCInfo{
		ObjectID: n.ObjectID, TemplateID: n.NPCID + npcTemplateOffset, Attackable: n.Attackable,
		At: serverLocation(n.Pos), Heading: n.Heading,
		RunSpd: run, WalkSpd: walk, SwimRunSpd: run, SwimWalkSpd: walk,
		MoveMultiplier: mult, AtkSpdMultiplier: 1.1, CollisionRadius: n.CollisionRadius, CollisionHeight: 23.5,
		Running: n.Running, InCombat: n.InCombat, AlikeDead: n.Dead,
		Name: n.Name, Title: n.Title, Summon: n.Summon, PvPFlag: n.PvPFlag, Karma: n.Karma,
	})
}

var testUserInfo = UserInfo{
	ObjectID: 0x10000001, Name: "bot7", Pos: Point{X: -71000, Y: 258000, Z: -3100}, Heading: 49152,
	Race: 1, Sex: 1, BaseClass: 25, ClassID: 26, Level: 20, Exp: 1 << 33, SP: 5000,
	HP: 300, MaxHP: 410, MP: 120, MaxMP: 150, CP: 90, MaxCP: 200, Load: 1500, MaxLoad: 80000, InvLimit: 100,
	PvPFlag: 1, Karma: 7, RunSpeed: 156, WalkSpeed: 104, SwimSpeed: 65, Running: true, PAtk: 300, PAtkSpd: 301, PDef: 302, Evasion: 303, Accuracy: 304, CollisionHeight: 23.5, StoreType: 3, IsGM: true,
	Abnormal: AbnormalStealth | 0x2000, ClanID: 0x0a000001, AllyID: 0x0a000002,
	CollisionRadius: 9, PKKills: 11, PvPKills: 12,
	STR: 40, DEX: 41, CON: 42, INT: 43, WIT: 44, MEN: 45, Critical: 305, MAtk: 306, CastSpd: 307, MDef: 309,
}

// npcTemplateOffset is what NPCInfo adds to an NPC's template id (botwire
// takes it off).
const npcTemplateOffset = 1000000
