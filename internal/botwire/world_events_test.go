package botwire

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// serverFrame is p as the server writes it, with the shared module's encoder.
func serverFrame[P any](encode func(*wire.Writer, P), p P) []byte {
	var w wire.Writer
	encode(&w, p)
	return w.Bytes()
}

// The server's side of testUserInfo, testCharInfo and testNPCInfo: base
// speeds and the movement multiplier, and, in the fields the brain does not
// keep, values no kept field holds.
var (
	sharedUserInfo = gameserver.UserInfo{
		At: location.Location{X: -71000, Y: 258000, Z: -3100}, Heading: 49152, ObjectID: 0x10000001, Name: "bot7",
		Race: 1, Sex: 1, VisibleClassID: 25, ClassID: 26, Level: 20, Exp: 1 << 33, SP: 5000,
		STR: 40, DEX: 41, CON: 42, INT: 43, WIT: 44, MEN: 45,
		MaxHP: 410, CurHP: 300, MaxMP: 150, CurMP: 120, MaxCP: 200, CurCP: 90,
		CurrentWeight: 1500, WeightLimit: 80000,
		PaperdollObjectIDs: [17]int32{5000, 5001, 5002}, PaperdollTemplateIDs: [17]int32{5017, 5018, 5019},
		RightHandAugmentation: 7777, LeftHandAugmentation: 8888,
		PAtk: 300, PAtkSpd: 301, PDef: 302, Evasion: 303, Accuracy: 304, CriticalRate: 305,
		MAtk: 306, MAtkSpd: 307, MDef: 309, PvPFlag: 1, Karma: 7,
		RunSpd: 120, WalkSpd: 80, SwimSpd: 50, FlyRunSpd: 61, FlyWalkSpd: 62,
		MoveMultiplier: 1.3, AtkSpdMultiplier: 1.1, CollisionRadius: 9, CollisionHeight: 23.5,
		HairStyle: 2, HairColor: 3, Face: 4, IsGM: true, Title: "a title",
		ClanID: 0x0a000001, ClanCrestID: 601, AllyID: 0x0a000002, AllyCrestID: 603,
		Relation: UserRelationLeader, MountType: 2, OperateType: 3, CanCrystallize: true,
		PKKills: 11, PvPKills: 12, PartyRoom: true, AbnormalEffect: AbnormalStealth | 0x2000,
		ClanPrivileges: 0x7f, RecommendationsLeft: 3, RecommendationsHave: 4, MountNPCID: 1012526,
		InventoryLimit: 100, EnchantEffect: 16, Team: 1, ClanCrestLargeID: 900,
		Noble: true, Hero: true, Fishing: true, Bait: location.Location{X: 100, Y: 200, Z: 300},
		NameColor: 0xffffff, Running: true, PledgeClass: 700, PledgeType: 701, TitleColor: 702, CursedWeaponStage: 703,
	}
	sharedCharInfo = gameserver.CharInfo{
		At: location.Location{X: 1, Y: 2, Z: 3}, BoatObjectID: 55, ObjectID: 0x10000002, Name: "other",
		Race: 2000, Sex: 1, VisibleClassID: 2002,
		PaperdollTemplateIDs: [12]int32{2003, 2004, 2369, 626, 2007, 2008, 2009, 2010, 2011, 2369, 2013, 2014},
		PvPFlag:              1, Karma: 50, MAtkSpd: 333, PAtkSpd: 444,
		RunSpd: 120, WalkSpd: 80, SwimSpd: 50, MoveMultiplier: 1.3, AtkSpdMultiplier: 1.1,
		CollisionRadius: 8.5, CollisionHeight: 23.5, Title: "a title",
		ClanID: 0x0a000003, ClanCrestID: 601, AllyID: 0x0a000004, AllyCrestID: 603,
		InCombat: true, Hidden: true, MountType: 2, OperateType: 1, CubicIDs: []int{1, 2}, PartyRoom: true,
		AbnormalEffect: 0x2000, ClassID: 10, MaxCP: 1200, CurCP: 1100, EnchantEffect: 16, Team: 2,
		Noble: true, Hero: true, Fishing: true, Heading: 1000,
	}
	sharedNPCInfo = gameserver.NPCInfo{
		ObjectID: 0x10000003, TemplateID: 20001 + npcTemplateOffset, Attackable: true,
		At: location.Location{X: 4, Y: 5, Z: 6}, Heading: 2000, MAtkSpd: 333, PAtkSpd: 444,
		RunSpd: 130, WalkSpd: 40, SwimRunSpd: 51, SwimWalkSpd: 52,
		MoveMultiplier: 1.5, AtkSpdMultiplier: 1.1, CollisionRadius: 10.5, CollisionHeight: 23.5,
		RightHand: 2369, LeftHand: 626, Running: true, AlikeDead: true, SummonAnimation: 2,
		Name: "Gremlin", Title: "a title", Summon: true, PvPFlag: 2, Karma: 3, AbnormalEffect: 600,
		ClanID: 601, ClanCrestID: 602, AllyID: 603, AllyCrestID: 604, MoveType: 1, Team: 2, EnchantEffect: 3, Flying: true,
	}
)

// withSharedCubics is sharedUserInfo with the active cubics ids, in grant
// order.
func withSharedCubics(ids ...int) *gameserver.UserInfo {
	u := sharedUserInfo
	u.CubicIDs = ids
	return &u
}

// worldCases are well-formed frames of the character, world, movement and
// combat packets, and the events the brain gets for them.
func worldCases() []struct {
	name string
	raw  []byte
	want Event
} {
	at := location.Location{X: 81000, Y: 148000, Z: -3400}
	to := location.Location{X: 81200, Y: 148100, Z: -3410}
	pt, ptTo := Point{X: 81000, Y: 148000, Z: -3400}, Point{X: 81200, Y: 148100, Z: -3410}
	standing := gameserver.CharInfo{ObjectID: 9, Standing: true, Running: true, AlikeDead: true, MoveMultiplier: 1}
	master := gameserver.NPCInfo{ObjectID: 7, TemplateID: 31228 + npcTemplateOffset, Name: "Hasha"}
	var statuses []gameserver.StatusAttribute
	for i, typ := range []wireconst.StatusType{
		wireconst.StatusCurrentHP, wireconst.StatusMaxHP, wireconst.StatusCurrentMP, wireconst.StatusMaxMP,
		wireconst.StatusSP, wireconst.StatusCurrentLoad, wireconst.StatusMaxLoad, wireconst.StatusKarma,
		wireconst.StatusCurrentCP, wireconst.StatusMaxCP, wireconst.StatusAttackSpeed, wireconst.StatusCastSpeed,
	} {
		statuses = append(statuses, gameserver.StatusAttribute{Type: typ, Value: 100 + i})
	}
	return []struct {
		name string
		raw  []byte
		want Event
	}{
		{"MoveToLocation", serverFrame(gameserver.EncodeMoveToLocation, gameserver.MoveToLocation{ObjectID: 7, Destination: to, Origin: at}), MoveToLocation{ObjectID: 7, Dest: ptTo, Origin: pt}},
		{"StopMove", serverFrame(gameserver.EncodeStopMove, gameserver.StopMove{ObjectID: 7, At: at, Heading: 49152}), StopMove{ObjectID: 7, Pos: pt, Heading: 49152}},
		{"ValidateLocation", serverFrame(gameserver.EncodeValidateLocation, gameserver.ValidateLocation{ObjectID: 7, At: at, Heading: 100}), ValidateLocation{ObjectID: 7, Pos: pt, Heading: 100}},
		{"TeleportToLocation", serverFrame(gameserver.EncodeTeleportToLocation, gameserver.TeleportToLocation{ObjectID: 7, To: at}), TeleportToLocation{ObjectID: 7, Pos: pt}},
		{"TeleportToLocation fast", serverFrame(gameserver.EncodeTeleportToLocation, gameserver.TeleportToLocation{ObjectID: 7, To: at, Fast: true}), TeleportToLocation{ObjectID: 7, Pos: pt, Fast: true}},
		{"DeleteObject", serverFrame(gameserver.EncodeDeleteObject, gameserver.DeleteObject{ObjectID: 7}), DeleteObject{ObjectID: 7}},
		{"DeleteObject seated", serverFrame(gameserver.EncodeDeleteObject, gameserver.DeleteObject{ObjectID: 7, Seated: true}), DeleteObject{ObjectID: 7, Seated: true}},
		{"MoveToPawn", serverFrame(gameserver.EncodeMoveToPawn, gameserver.MoveToPawn{ObjectID: 7, TargetID: 8, Distance: 40, Origin: at}), MoveToPawn{ObjectID: 7, TargetID: 8, Distance: 40, Origin: pt}},
		{"ChangeWaitType", serverFrame(gameserver.EncodeChangeWaitType, gameserver.ChangeWaitType{ObjectID: 7, WaitType: wireconst.WaitType(WaitFakeDeathStart), At: at}), ChangeWaitType{ObjectID: 7, Type: WaitFakeDeathStart, Pos: pt}},

		{"UserInfo", serverFrame(gameserver.EncodeUserInfo, &sharedUserInfo), testUserInfo},
		{"UserInfo one cubic", serverFrame(gameserver.EncodeUserInfo, withSharedCubics(1)), withCubics(testUserInfo, 1)},
		{"UserInfo two cubics", serverFrame(gameserver.EncodeUserInfo, withSharedCubics(5, 2)), withCubics(testUserInfo, 5, 2)},
		{"CharInfo", serverFrame(gameserver.EncodeCharInfo, &sharedCharInfo), testCharInfo},
		{"CharInfo standing", serverFrame(gameserver.EncodeCharInfo, &standing), CharInfo{ObjectID: 9, Running: true, Dead: true}},
		{"NPCInfo", serverFrame(gameserver.EncodeNPCInfo, &sharedNPCInfo), testNPCInfo},
		{"NPCInfo class master", serverFrame(gameserver.EncodeNPCInfo, &master), NPCInfo{ObjectID: 7, NPCID: 31228, Name: "Hasha"}},
		{
			"StatusUpdate",
			serverFrame(gameserver.EncodeStatusUpdate, gameserver.StatusUpdate{ObjectID: 7, Attributes: statuses}),
			StatusUpdate{ObjectID: 7, Set: StatusHP | StatusMaxHP | StatusMP | StatusMaxMP | StatusSP | StatusLoad | StatusMaxLoad | StatusKarma | StatusCP | StatusMaxCP, HP: 100, MaxHP: 101, MP: 102, MaxMP: 103, SP: 104, Load: 105, MaxLoad: 106, Karma: 107, CP: 108, MaxCP: 109},
		},
		{"StatusUpdate empty", serverFrame(gameserver.EncodeStatusUpdate, gameserver.StatusUpdate{ObjectID: 7}), StatusUpdate{ObjectID: 7}},

		// Every Die carries the village restart.
		{"Die", serverFrame(gameserver.EncodeDie, gameserver.Die{ObjectID: 7}), Die{ObjectID: 7, Restart: RestartPoints{Village: true}}},
		{"Die clan hall and siege HQ", serverFrame(gameserver.EncodeDie, gameserver.Die{ObjectID: 7, Options: gameserver.DieOptions{ClanHall: true, SiegeHQ: true}}), Die{ObjectID: 7, Restart: RestartPoints{Village: true, ClanHall: true, SiegeHQ: true}}},
		{"Die castle, sweepable and fixed", serverFrame(gameserver.EncodeDie, gameserver.Die{ObjectID: 7, Options: gameserver.DieOptions{Castle: true, Sweep: true, FixedRes: true}}), Die{ObjectID: 7, Restart: RestartPoints{Village: true, Castle: true, Fixed: true}, Sweepable: true}},
		{"Revive", serverFrame(gameserver.EncodeRevive, gameserver.Revive{ObjectID: 7}), Revive{ObjectID: 7}},
		{"MyTargetSelected", serverFrame(gameserver.EncodeMyTargetSelected, gameserver.MyTargetSelected{ObjectID: 7, Color: -5}), MyTargetSelected{ObjectID: 7, Color: 0xfffb}},
		{"TargetUnselected", serverFrame(gameserver.EncodeTargetUnselected, gameserver.TargetUnselected{ObjectID: 7, At: at}), TargetUnselected{ObjectID: 7, Pos: pt}},
		{"AutoAttackStart", serverFrame(gameserver.EncodeAutoAttackStart, gameserver.AutoAttackStart{ObjectID: 7}), AutoAttackStart{ObjectID: 7}},
		{"AutoAttackStop", serverFrame(gameserver.EncodeAutoAttackStop, gameserver.AutoAttackStop{ObjectID: 7}), AutoAttackStop{ObjectID: 7}},

		{"SystemMessage no params", serverFrame(gameserver.EncodeSystemMessage, gameserver.SystemMessage{ID: 212}), SystemMessage{ID: 212}},
		{
			"SystemMessage keeps the first of each",
			serverFrame(gameserver.EncodeSystemMessage, gameserver.SystemMessage{ID: 1147, Params: []gameserver.SystemMessageParam{
				{Type: wireconst.SystemMessageParamText, Text: "one"},
				{Type: wireconst.SystemMessageParamSkillName, Value: 1216, Level: 2},
				{Type: wireconst.SystemMessageParamNumber, Value: 5},
				{Type: wireconst.SystemMessageParamItemName, Value: 57},
				{Type: wireconst.SystemMessageParamText, Text: "two"},
				{Type: wireconst.SystemMessageParamItemNumber, Value: 100},
				{Type: wireconst.SystemMessageParamItemName, Value: 58},
				{Type: wireconst.SystemMessageParamText, Text: "three"},
				{Type: wireconst.SystemMessageParamZoneName, X: 1, Y: 2, Z: 3},
			}}),
			SystemMessage{ID: 1147, Text: [2]string{"one", "two"}, Number: 5, Item: 57},
		},
		{
			"SystemMessage item count before a number",
			serverFrame(gameserver.EncodeSystemMessage, gameserver.SystemMessage{ID: 53, Params: []gameserver.SystemMessageParam{
				{Type: wireconst.SystemMessageParamItemNumber, Value: 40},
				{Type: wireconst.SystemMessageParamNumber, Value: 8},
			}}),
			SystemMessage{ID: 53, Number: 40},
		},
		{"CreatureSay", serverFrame(gameserver.EncodeCreatureSay, gameserver.CreatureSay{ObjectID: 7, SayType: 1, Name: "bot7", Text: "hello"}), CreatureSay{ObjectID: 7, Type: 1, Name: "bot7", Text: "hello"}},

		{
			"ConfirmDlg resurrection",
			serverFrame(gameserver.EncodeConfirmDlg, gameserver.ConfirmDlg{ID: 1510, Params: []gameserver.SystemMessageParam{{Type: wireconst.SystemMessageParamText, Text: "GM"}}}),
			ConfirmDlg{MessageID: 1510, Name: "GM"},
		},
		{
			"ConfirmDlg summon friend",
			serverFrame(gameserver.EncodeConfirmDlg, gameserver.ConfirmDlg{ID: 1842, Params: []gameserver.SystemMessageParam{
				{Type: wireconst.SystemMessageParamText, Text: "GM"},
				{Type: wireconst.SystemMessageParamZoneName, X: 1, Y: 2, Z: 3},
				{Type: wireconst.SystemMessageParamText, Text: "second"},
			}, Time: 30000, RequesterID: gmID}),
			ConfirmDlg{MessageID: 1842, Name: "GM", Time: 30000, RequesterID: gmID},
		},
		{"ConfirmDlg gate", serverFrame(gameserver.EncodeConfirmDlg, gameserver.ConfirmDlg{ID: 1140}), ConfirmDlg{MessageID: 1140}},

		{"DoorInfo closed", serverFrame(gameserver.EncodeDoorInfo, gameserver.DoorInfo{ObjectID: 7, DoorID: 24190001, Closed: true, MaxHP: 1000, HP: 900}), DoorInfo{ObjectID: 7, DoorID: 24190001, Closed: true}},
		{"DoorInfo open with HP bar", serverFrame(gameserver.EncodeDoorInfo, gameserver.DoorInfo{ObjectID: 7, DoorID: 21170001, ShowHP: true}), DoorInfo{ObjectID: 7, DoorID: 21170001}},
		{"DoorStatusUpdate closed", serverFrame(gameserver.EncodeDoorStatusUpdate, gameserver.DoorStatusUpdate{ObjectID: 7, Closed: true, Damage: 3, DoorID: 21170001, MaxHP: 500, HP: 100}), DoorStatusUpdate{ObjectID: 7, DoorID: 21170001, Closed: true}},
		{"DoorStatusUpdate open with HP bar", serverFrame(gameserver.EncodeDoorStatusUpdate, gameserver.DoorStatusUpdate{ObjectID: 7, ShowHP: true, DoorID: 21170001}), DoorStatusUpdate{ObjectID: 7, DoorID: 21170001}},

		{
			"Attack one hit",
			serverFrame(gameserver.EncodeAttack, gameserver.Attack{AttackerID: npcID, At: location.Location{X: 10, Y: 20, Z: 30}, Hits: []gameserver.AttackHit{{TargetID: selfID, Damage: 37, Flags: HitCritical}}}),
			Attack{AttackerID: npcID, Pos: Point{X: 10, Y: 20, Z: 30}, Hits: []AttackHit{{TargetID: selfID, Damage: 37, Flags: HitCritical}}},
		},
		{
			"Attack three hits",
			serverFrame(gameserver.EncodeAttack, gameserver.Attack{AttackerID: selfID, At: location.Location{X: 1, Y: 2, Z: 3}, Hits: []gameserver.AttackHit{
				{TargetID: npcID, Damage: 5}, {TargetID: pcID, Flags: HitMiss}, {TargetID: 7, Damage: 9, Flags: HitShield | HitSoulshot},
			}}),
			Attack{AttackerID: selfID, Pos: Point{X: 1, Y: 2, Z: 3}, Hits: []AttackHit{
				{TargetID: npcID, Damage: 5}, {TargetID: pcID, Flags: HitMiss}, {TargetID: 7, Damage: 9, Flags: HitShield | HitSoulshot},
			}},
		},
		{
			"MagicSkillUse",
			serverFrame(gameserver.EncodeMagicSkillUse, gameserver.MagicSkillUse{
				Caster:  gameserver.SkillCastObject{ObjectID: selfID, Location: location.Location{X: 1, Y: 2, Z: 3}},
				Target:  gameserver.SkillCastObject{ObjectID: npcID, Location: location.Location{X: 4, Y: 5, Z: 6}},
				SkillID: 1177, Level: 3, HitTime: 1500, ReuseDelay: 4000, Success: true,
			}),
			MagicSkillUse{
				CasterID: selfID, TargetID: npcID, SkillID: 1177, Level: 3, HitTime: 1500 * time.Millisecond, Reuse: 4 * time.Second,
				CasterPos: Point{X: 1, Y: 2, Z: 3}, TargetPos: Point{X: 4, Y: 5, Z: 6},
			},
		},
		{
			"MagicSkillLaunched with targets",
			serverFrame(gameserver.EncodeMagicSkillLaunched, gameserver.MagicSkillLaunched{ObjectID: selfID, SkillID: 1177, Level: 3, TargetIDs: []int32{npcID, pcID}}),
			MagicSkillLaunched{CasterID: selfID, SkillID: 1177, Level: 3, Targets: []int32{npcID, pcID}},
		},
		{
			"MagicSkillLaunched with no target",
			serverFrame(gameserver.EncodeMagicSkillLaunched, gameserver.MagicSkillLaunched{ObjectID: selfID, SkillID: 1177, Level: 3}),
			MagicSkillLaunched{CasterID: selfID, SkillID: 1177, Level: 3},
		},
		{"MagicSkillCanceled", serverFrame(gameserver.EncodeMagicSkillCanceled, gameserver.MagicSkillCanceled{ObjectID: selfID}), MagicSkillCanceled{CasterID: selfID}},
		{
			"SkillList",
			serverFrame(gameserver.EncodeSkillList, gameserver.SkillList{Skills: []gameserver.SkillListEntry{{ID: 1177, Level: 3}, {ID: 141, Level: 1, Passive: true, Disabled: true}}}),
			SkillList{Skills: []KnownSkill{{ID: 1177, Level: 3}, {ID: 141, Level: 1, Passive: true, Disabled: true}}},
		},
		{"SkillList empty", serverFrame(gameserver.EncodeSkillList, gameserver.SkillList{}), SkillList{Skills: []KnownSkill{}}},
		{
			"SkillCoolTime",
			serverFrame(gameserver.EncodeSkillCoolTime, gameserver.SkillCoolTime{Entries: []gameserver.SkillCoolTimeEntry{{SkillID: 1177, Level: 3, ReuseSeconds: 6, RemainingSeconds: 4}}}),
			SkillCoolTime{Timers: []SkillTimer{{SkillID: 1177, Level: 3, Reuse: 6 * time.Second, Remaining: 4 * time.Second}}},
		},
		{
			"RelationChanged",
			serverFrame(gameserver.EncodeRelationChanged, gameserver.RelationChanged{ObjectID: pcID, Relation: 0x2, IsAutoAttackable: true, Karma: 120, PvPFlag: 1}),
			RelationChanged{ObjectID: pcID, Relation: 0x2, AutoAttackable: true, Karma: 120, PvPFlag: 1},
		},
		{
			"AbnormalStatusUpdate timed and toggle",
			serverFrame(gameserver.EncodeAbnormalStatusUpdate, gameserver.AbnormalStatusUpdate{Effects: []gameserver.EffectIcon{{SkillID: skillMight, Level: 2, Seconds: 1150}, {SkillID: 312, Level: 1, Seconds: -1}}}),
			AbnormalStatusUpdate{Effects: []Effect{{SkillID: skillMight, Level: 2, Left: 1150 * time.Second}, {SkillID: 312, Level: 1, Permanent: true}}},
		},
		{"AbnormalStatusUpdate none", serverFrame(gameserver.EncodeAbnormalStatusUpdate, gameserver.AbnormalStatusUpdate{}), AbnormalStatusUpdate{Effects: []Effect{}}},
		{
			"EtcStatusUpdate",
			serverFrame(gameserver.EncodeEtcStatusUpdate, gameserver.EtcStatusUpdate{Charges: 2, WeightPenalty: 4, Blocked: true, GradePenalty: true, DeathPenaltyLevel: 3}),
			EtcStatusUpdate{Charges: 2, WeightPenalty: 4, GradePenalty: 1, DeathPenalty: 3},
		},
	}
}

// TestDecodeWorldEvent: each packet's fields reach the event the brain gets,
// and a frame one byte short or long is refused.
func TestDecodeWorldEvent(t *testing.T) {
	for _, tt := range worldCases() {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := DecodeEvent(tt.raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v, %v", got, ok, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("DecodeEvent = %#v, want %#v", got, tt.want)
			}
			if _, _, err := DecodeEvent(tt.raw[:len(tt.raw)-1]); err == nil {
				t.Error("a frame one byte short decoded")
			}
			if _, _, err := DecodeEvent(append(bytes.Clone(tt.raw), 0)); err == nil {
				t.Error("a frame one byte long decoded")
			}
		})
	}
}

// An Attack that is its opcode alone, which the shared decoder reads as one
// with no hit, is an error: the brain reads the first hit of every Attack.
func TestDecodeAttackWithoutHit(t *testing.T) {
	raw := serverFrame(gameserver.EncodeAttack, gameserver.Attack{})
	if len(raw) != 1 {
		t.Fatalf("frame = % x, want the opcode alone", raw)
	}
	if ev, ok, err := DecodeEvent(raw); ok || !errors.Is(err, errAttackWithoutHit) {
		t.Fatalf("DecodeEvent = %v, %v, %v; want %v", ev, ok, err, errAttackWithoutHit)
	}
}

// A mutual war carries both war bits (network/relations.go relationTo), a
// one-sided war only 0x10000 (docs/pvp/war.md, D40).
func TestRelationChangedBits(t *testing.T) {
	for relation, mutual := range map[int32]bool{0x18000: true, 0x8000: true, 0x10002: false, 0x80: false} {
		if got := (RelationChanged{Relation: relation}).MutualWar(); got != mutual {
			t.Errorf("relation %#x: MutualWar = %v, want %v", relation, got, mutual)
		}
	}
}

func TestDecodeUserInfo(t *testing.T) {
	raw := serverFrame(gameserver.EncodeUserInfo, &sharedUserInfo)
	got, err := DecodeUserInfo(raw)
	want := Self{ObjectID: 0x10000001, X: -71000, Y: 258000, Z: -3100, Heading: 49152}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("DecodeUserInfo = %+v, %v; want %+v", got, err, want)
	}
	for name, bad := range map[string][]byte{"short": raw[:len(raw)-1], "long": append(bytes.Clone(raw), 0)} {
		if _, err := DecodeUserInfo(bad); err == nil {
			t.Errorf("a %s UserInfo decoded without error", name)
		}
	}
}
