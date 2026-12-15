package botwire

// The events of sharedUserInfo, sharedCharInfo and sharedNPCInfo
// (world_events_test.go).
var (
	testUserInfo = UserInfo{
		ObjectID: 0x10000001, Name: "bot7", Pos: Point{X: -71000, Y: 258000, Z: -3100}, Heading: 49152,
		Race: 1, Sex: 1, BaseClass: 25, ClassID: 26, Level: 20, Exp: 1 << 33, SP: 5000,
		HP: 300, MaxHP: 410, MP: 120, MaxMP: 150, CP: 90, MaxCP: 200, Load: 1500, MaxLoad: 80000, InvLimit: 100,
		PvPFlag: 1, Karma: 7, RunSpeed: 156, WalkSpeed: 104, SwimSpeed: 65, Running: true, Noble: true, PAtk: 300, PAtkSpd: 301, PDef: 302, Evasion: 303, Accuracy: 304, CollisionHeight: 23.5, StoreType: 3, IsGM: true,
		Abnormal: AbnormalStealth | 0x2000, ClanID: 0x0a000001, AllyID: 0x0a000002, Relation: UserRelationLeader,
		CollisionRadius: 9, PKKills: 11, PvPKills: 12,
		STR: 40, DEX: 41, CON: 42, INT: 43, WIT: 44, MEN: 45, Critical: 305, MAtk: 306, CastSpd: 307, MDef: 309,
	}
	testCharInfo = CharInfo{
		ObjectID: 0x10000002, Name: "other", Pos: Point{X: 1, Y: 2, Z: 3}, Heading: 1000, ClassID: 10,
		PvPFlag: 1, Karma: 50, RunSpeed: 156, WalkSpeed: 104, Sitting: true, InCombat: true, StoreType: 1,
		RHand: 2369, LHand: 626, CollisionRadius: 8.5, ClanID: 0x0a000003, AllyID: 0x0a000004,
		Abnormal: 0x2000, CP: 1100, MaxCP: 1200, DuelTeam: 2,
	}
	testNPCInfo = NPCInfo{
		ObjectID: 0x10000003, NPCID: 20001, Attackable: true, Pos: Point{X: 4, Y: 5, Z: 6}, Heading: 2000,
		RunSpeed: 195, WalkSpeed: 60, Running: true, Dead: true, Summon: true, PvPFlag: 2, Karma: 3,
		Name: "Gremlin", Title: "a title", CollisionRadius: 10.5,
	}
)

// withCubics is u with the active cubics ids, in grant order.
func withCubics(u UserInfo, ids ...int32) UserInfo {
	u.Cubics = ids
	return u
}
