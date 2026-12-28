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
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// Object ids the party, clan and dialog frames below carry.
const (
	gmID       = int32(0x30000001)
	mateID     = int32(0x30000002)
	clanID     = int32(0x0a000001)
	trainerObj = int32(0x20000010)
)

// socialCase is a well-formed frame of a party, match room, command channel,
// servitor, clan, duel, Olympiad, siege, trainer, henna or dialog packet,
// written by the shared encoder, and the event the brain gets for it. bare
// marks a packet that is its opcode (and sub-opcode) alone.
type socialCase struct {
	name string
	raw  []byte
	want Event
	bare bool
}

// socialCases are the frames of the packets the shared module reads for the
// brain's party, social and pet windows, and the events the brain gets for
// them, empty lists in both of their forms.
func socialCases() []socialCase {
	gmVitals := gameserver.PartyMemberVitals{ObjectID: gmID, Name: "GM", CP: 100, MaxCP: 200, HP: 300, MaxHP: 400, MP: 50, MaxMP: 60, Level: 40, ClassID: 88}
	mateVitals := gameserver.PartyMemberVitals{ObjectID: mateID, Name: "mate", CP: 1, MaxCP: 2, HP: 3, MaxHP: 4, MP: 5, MaxMP: 6, Level: 7, ClassID: 18}
	gmRow := PartyMember{ObjectID: gmID, Name: "GM", CP: 100, MaxCP: 200, HP: 300, MaxHP: 400, MP: 50, MaxMP: 60, Level: 40, ClassID: 88}
	mateRow := PartyMember{ObjectID: mateID, Name: "mate", CP: 1, MaxCP: 2, HP: 3, MaxHP: 4, MP: 5, MaxMP: 6, Level: 7, ClassID: 18}
	icons := []gameserver.EffectIcon{{SkillID: skillShield, Level: 3, Seconds: 45}, {SkillID: 312, Level: 1, Seconds: -1}}
	effects := []Effect{{SkillID: skillShield, Level: 3, Left: 45 * time.Second}, {SkillID: 312, Level: 1, Permanent: true}}
	at := location.Location{X: 82000, Y: 148000, Z: -3400}
	pt := Point{X: 82000, Y: 148000, Z: -3400}
	pet := gameserver.PetInfo{
		SummonType: wireconst.SummonTypeServitor, ObjectID: 0x10000123, TemplateID: 14111 + npcTemplateOffset,
		At: at, Heading: 1234, MAtkSpd: 333, PAtkSpd: 278, RunSpd: 155, WalkSpd: 60,
		MoveMultiplier: 1.1, AtkSpdMultiplier: 1.05, CollisionRadius: 11.5, CollisionHeight: 21.5,
		InCombat: true, Name: "Kat the Cat", Title: "Master", PvpFlag: 1, Karma: 7,
		CurHP: 1200, MaxHP: 1500, CurMP: 300, MaxMP: 450, SP: 9, Level: 40,
		Exp: 1 << 33, ExpForThisLevel: 1 << 32, ExpForNextLevel: 1 << 34, TotalWeight: 13, WeightLimit: 14,
		PAtk: 401, PDef: 402, MAtk: 403, MDef: 404, Accuracy: 405, EvasionRate: 406, CriticalHit: 407,
		MoveSpeed: 408, AbnormalEffect: 0x2010, Mountable: true, MoveType: 1, Team: 2, SoulShotsPerHit: 3, SpiritShotsPerHit: 4,
	}
	deadPet := pet
	deadPet.InCombat, deadPet.AlikeDead = false, true
	siegeClan := gameserver.SiegeClan{ClanID: 0x0a000001, Name: "A", LeaderName: "L", CrestID: 7}
	allied := gameserver.SiegeClan{ClanID: 0x0a000002, Name: "Own", LeaderName: "Lord", AllyID: 0x0b000001, AllyName: "Al", AllyCrestID: 3}
	waiting := gameserver.SiegeClan{ClanID: 0x0a000003, Name: "W", LeaderName: "X"}
	roster := []gameserver.PledgeRosterRow{
		{PledgeMember: gameserver.PledgeMember{Name: "GM", Level: 20, ClassID: 18, OnlineObjectID: gmID}},
		{PledgeMember: gameserver.PledgeMember{Name: "bot7", Level: 21, ClassID: 18}, HasSponsor: true},
	}
	header := gameserver.PledgeRosterHeader{PledgeName: "Crafters", LeaderName: "GM", Level: 3, ClanHallID: 63, Rank: 7, Reputation: 120}
	subHeader := gameserver.PledgeRosterHeader{PledgeName: "Guard", LeaderName: "Captain"}
	room := gameserver.PartyRoom{ID: 3, Title: "Cruma", Location: 5, MinLevel: 20, MaxLevel: 40, Members: 2, MaxMembers: 8, LeaderName: "GM"}
	return []socialCase{
		{name: "AskJoinParty", raw: serverFrame(gameserver.EncodeAskJoinParty, gameserver.AskJoinParty{Requester: "GM", Loot: 1}), want: AskJoinParty{Requester: "GM", Loot: 1}},
		{name: "JoinParty", raw: serverFrame(gameserver.EncodeJoinParty, gameserver.JoinParty{Response: 1}), want: JoinParty{Response: 1}},
		{
			name: "PartySmallWindowAll",
			raw: serverFrame(gameserver.EncodePartySmallWindowAll, gameserver.PartySmallWindowAll{LeaderID: gmID, Loot: 1, Members: []gameserver.PartyWindowMember{
				{PartyMemberVitals: gmVitals, Race: 3}, {PartyMemberVitals: mateVitals, Race: 1},
			}}),
			want: PartySmallWindowAll{LeaderID: gmID, Loot: 1, Members: []PartyMember{gmRow, mateRow}},
		},
		{
			name: "PartySmallWindowAll alone",
			raw:  serverFrame(gameserver.EncodePartySmallWindowAll, gameserver.PartySmallWindowAll{LeaderID: gmID, Loot: 3}),
			want: PartySmallWindowAll{LeaderID: gmID, Loot: 3},
		},
		{
			name: "PartySmallWindowAdd",
			raw:  serverFrame(gameserver.EncodePartySmallWindowAdd, gameserver.PartySmallWindowAdd{LeaderID: gmID, Loot: 2, Member: mateVitals}),
			want: PartySmallWindowAdd{LeaderID: gmID, Loot: 2, Member: mateRow},
		},
		{name: "PartySmallWindowDelete", raw: serverFrame(gameserver.EncodePartySmallWindowDelete, gameserver.PartySmallWindowDelete{ObjectID: mateID, Name: "mate"}), want: PartySmallWindowDelete{ObjectID: mateID, Name: "mate"}},
		{name: "PartySmallWindowDeleteAll", raw: bareFrame(gameserver.EncodePartySmallWindowDeleteAll), want: PartySmallWindowDeleteAll{}, bare: true},
		{name: "PartySmallWindowUpdate", raw: serverFrame(gameserver.EncodePartySmallWindowUpdate, gameserver.PartySmallWindowUpdate{Member: gmVitals}), want: PartySmallWindowUpdate{Member: gmRow}},
		{
			name: "PartyMemberPosition",
			raw: serverFrame(gameserver.EncodePartyMemberPosition, gameserver.PartyMemberPosition{Members: []gameserver.PartyMemberAt{
				{ObjectID: selfID, X: 1, Y: 2, Z: 3}, {ObjectID: gmID, X: -4, Y: 5, Z: -6},
			}}),
			want: PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: selfID, Pos: Point{X: 1, Y: 2, Z: 3}}, {ObjectID: gmID, Pos: Point{X: -4, Y: 5, Z: -6}}}},
		},
		{name: "PartyMemberPosition none", raw: serverFrame(gameserver.EncodePartyMemberPosition, gameserver.PartyMemberPosition{}), want: PartyMemberPosition{}},
		{name: "PartySpelled player", raw: serverFrame(gameserver.EncodePartySpelled, gameserver.PartySpelled{ObjectID: pcID, Effects: icons}), want: PartySpelled{ObjectID: pcID, Effects: effects}},
		{name: "PartySpelled servitor none", raw: serverFrame(gameserver.EncodePartySpelled, gameserver.PartySpelled{Kind: 2, ObjectID: npcID}), want: PartySpelled{Kind: 2, ObjectID: npcID, Effects: []Effect{}}},
		{
			name: "NpcHtmlMessage",
			raw:  serverFrame(gameserver.EncodeNpcHtmlMessage, gameserver.NpcHtmlMessage{ObjectID: trainerObj, HTML: "<html><body>Trainer</body></html>", ItemID: 5}),
			want: NpcHtmlMessage{ObjectID: trainerObj, HTML: "<html><body>Trainer</body></html>", ItemID: 5},
		},
		{
			name: "AcquireSkillList",
			raw: serverFrame(gameserver.EncodeAcquireSkillList, gameserver.AcquireSkillList{Type: wireconst.AcquireSkillTypeClan, Skills: []gameserver.AcquireSkillListEntry{
				{ID: skillShield, Level: 1, Cost: 160, Unknown: 0}, {ID: skillMight, Level: 2, Cost: 470},
			}}),
			want: AcquireSkillList{Type: 2, Skills: []AcquirableSkill{{skillShield, 1, 160}, {skillMight, 2, 470}}},
		},
		{name: "AcquireSkillList none", raw: serverFrame(gameserver.EncodeAcquireSkillList, gameserver.AcquireSkillList{}), want: AcquireSkillList{Skills: []AcquirableSkill{}}},
		{
			name: "AcquireSkillInfo",
			raw: serverFrame(gameserver.EncodeAcquireSkillInfo, gameserver.AcquireSkillInfo{ID: skillShield, Level: 1, SPCost: 160, Mode: 1, Requirements: []gameserver.SkillRequirement{
				{Type: wireconst.AcquireSkillRequirementSpellbook, ItemID: 1152, Count: 1, Unknown: 50},
			}}),
			want: AcquireSkillInfo{ID: skillShield, Level: 1, Cost: 160, Type: 1, Requirements: []SkillRequirement{{Type: 99, ItemID: 1152, Count: 1}}},
		},
		{name: "AcquireSkillInfo no requirement", raw: serverFrame(gameserver.EncodeAcquireSkillInfo, gameserver.AcquireSkillInfo{ID: skillMight, Level: 2, SPCost: 470}), want: AcquireSkillInfo{ID: skillMight, Level: 2, Cost: 470}},
		{name: "AcquireSkillDone", raw: bareFrame(gameserver.EncodeAcquireSkillDone), want: AcquireSkillDone{}, bare: true},
		{
			name: "HennaEquipList",
			raw: serverFrame(gameserver.EncodeHennaEquipList, gameserver.HennaEquipList{Adena: 50000, MaxSlots: 2, Hennas: []gameserver.HennaOffer{
				{SymbolID: 1, DyeID: 4445, DyeAmount: 10, Price: 37000},
			}}),
			want: HennaEquipList{Adena: 50000, MaxSlots: 2, Symbols: []HennaRow{{SymbolID: 1, DyeID: 4445, Dyes: 10, Price: 37000}}},
		},
		{name: "HennaEquipList none", raw: serverFrame(gameserver.EncodeHennaEquipList, gameserver.HennaEquipList{Adena: 5, MaxSlots: 3}), want: HennaEquipList{Adena: 5, MaxSlots: 3, Symbols: []HennaRow{}}},
		{
			name: "HennaInfo",
			raw: serverFrame(gameserver.EncodeHennaInfo, gameserver.HennaInfo{HennaSummary: gameserver.HennaSummary{
				INT: 1, STR: 2, CON: 3, MEN: 4, DEX: 5, WIT: 6, MaxSlots: 3,
				Equipped: []gameserver.HennaSlot{{SymbolID: 7, ActiveSymbolID: 7}, {SymbolID: 8}},
			}}),
			want: HennaInfo{INT: 1, STR: 2, CON: 3, MEN: 4, DEX: 5, WIT: 6, MaxSlots: 3, Worn: []WornSymbol{{7, 7}, {8, 0}}},
		},
		{name: "HennaInfo none", raw: serverFrame(gameserver.EncodeHennaInfo, gameserver.HennaInfo{}), want: HennaInfo{Worn: []WornSymbol{}}},

		{name: "PetStatusShow", raw: serverFrame(gameserver.EncodePetStatusShow, gameserver.PetStatusShow{SummonType: 2}), want: PetStatusShow{SummonType: SummonPet}},
		{
			name: "PetInfo", raw: serverFrame(gameserver.EncodePetInfo, pet),
			want: PetInfo{
				SummonType: SummonServitor, ObjectID: 0x10000123, TemplateID: 14111, Pos: pt, PAtkSpd: 278, CollisionRadius: 11.5,
				InCombat: true, CurHP: 1200, MaxHP: 1500, CurMP: 300, MaxMP: 450, Level: 40,
				PAtk: 401, PDef: 402, MAtk: 403, MDef: 404, AbnormalMask: 0x2010, MoveSpeed: 408,
			},
		},
		{
			name: "PetInfo dead", raw: serverFrame(gameserver.EncodePetInfo, deadPet),
			want: PetInfo{
				SummonType: SummonServitor, ObjectID: 0x10000123, TemplateID: 14111, Pos: pt, PAtkSpd: 278, CollisionRadius: 11.5, Dead: true,
				CurHP: 1200, MaxHP: 1500, CurMP: 300, MaxMP: 450, Level: 40,
				PAtk: 401, PDef: 402, MAtk: 403, MDef: 404, AbnormalMask: 0x2010, MoveSpeed: 408,
			},
		},
		{
			name: "PetStatusUpdate",
			raw: serverFrame(gameserver.EncodePetStatusUpdate, gameserver.PetStatusUpdate{
				SummonType: 1, ObjectID: 0x10000123, At: at, Title: "Master", CurFed: 5, MaxFed: 6,
				CurHP: 1100, MaxHP: 1500, CurMP: 200, MaxMP: 450, Level: 41, Exp: 9, ExpForThisLevel: 8, ExpForNextLevel: 10,
			}),
			want: PetStatusUpdate{SummonType: 1, ObjectID: 0x10000123, Pos: pt, CurHP: 1100, MaxHP: 1500, CurMP: 200, MaxMP: 450, Level: 41},
		},
		{name: "PetDelete", raw: serverFrame(gameserver.EncodePetDelete, gameserver.PetDelete{SummonType: 1, ObjectID: 0x10000123}), want: PetDelete{SummonType: SummonServitor, ObjectID: 0x10000123}},
		{
			name: "SetSummonRemainTime", raw: serverFrame(gameserver.EncodeSetSummonRemainTime, gameserver.SetSummonRemainTime{Total: 1200000, Remaining: 90500}),
			want: SetSummonRemainTime{Total: 20 * time.Minute, Remaining: 90500 * time.Millisecond},
		},

		{name: "AskJoinPledge", raw: serverFrame(gameserver.EncodeAskJoinPledge, gameserver.AskJoinPledge{RequesterID: gmID, PledgeName: "Crafters"}), want: AskJoinPledge{RequesterID: gmID, Clan: "Crafters"}},
		{name: "JoinPledge", raw: serverFrame(gameserver.EncodeJoinPledge, gameserver.JoinPledge{ClanID: clanID}), want: JoinPledge{ClanID: clanID}},
		{
			name: "PledgeShowMemberListAll",
			raw:  serverFrame(gameserver.EncodePledgeShowMemberListAll, gameserver.PledgeShowMemberListAll{ClanID: clanID, PledgeRosterHeader: header, Members: roster}),
			want: PledgeShowMemberListAll{ClanID: clanID, Name: "Crafters", Leader: "GM", ClanHallID: 63},
		},
		{
			name: "PledgeShowMemberListAll sub-unit",
			raw:  serverFrame(gameserver.EncodePledgeShowMemberListAll, gameserver.PledgeShowMemberListAll{ClanID: clanID, PledgeType: 100, PledgeRosterHeader: subHeader}),
			want: PledgeShowMemberListAll{ClanID: clanID, PledgeType: 100, Name: "Guard", Leader: "Captain"},
		},
		{name: "PledgeShowMemberListDeleteAll", raw: bareFrame(gameserver.EncodePledgeShowMemberListDeleteAll), want: PledgeShowMemberListDeleteAll{}, bare: true},

		{
			name: "PartyMatchList", raw: serverFrame(gameserver.EncodePartyMatchList, gameserver.PartyMatchList{Rooms: []gameserver.PartyRoom{room}}),
			want: PartyMatchList{Rooms: []PartyRoom{{ID: 3, Title: "Cruma", Location: 5, MinLevel: 20, MaxLevel: 40, Members: 2, MaxMembers: 8, Leader: "GM"}}},
		},
		{name: "PartyMatchList none", raw: serverFrame(gameserver.EncodePartyMatchList, gameserver.PartyMatchList{}), want: PartyMatchList{}},
		{
			name: "PartyMatchDetail", raw: serverFrame(gameserver.EncodePartyMatchDetail, gameserver.PartyMatchDetail{ID: 3, MaxMembers: 8, MinLevel: 20, MaxLevel: 40, Loot: 2, Location: 5, Title: "Cruma"}),
			want: PartyMatchDetail{RoomID: 3, MaxMembers: 8, MinLevel: 20, MaxLevel: 40, Loot: 2, Location: 5, Title: "Cruma"},
		},
		{name: "ExClosePartyRoom", raw: bareFrame(gameserver.EncodeExClosePartyRoom), want: ExClosePartyRoom{}, bare: true},
		{name: "ExAskJoinPartyRoom", raw: serverFrame(gameserver.EncodeExAskJoinPartyRoom, gameserver.ExAskJoinPartyRoom{Requester: "GM"}), want: ExAskJoinPartyRoom{Requester: "GM"}},

		{name: "ExOpenMPCC", raw: bareFrame(gameserver.EncodeExOpenMPCC), want: ExOpenMPCC{}, bare: true},
		{name: "ExCloseMPCC", raw: bareFrame(gameserver.EncodeExCloseMPCC), want: ExCloseMPCC{}, bare: true},
		{
			name: "ExMPCCPartyInfoUpdate added", raw: serverFrame(gameserver.EncodeExMPCCPartyInfoUpdate, gameserver.ExMPCCPartyInfoUpdate{LeaderName: "Lead", LeaderID: 0x20000101, Members: 4, Added: true}),
			want: ExMPCCPartyInfoUpdate{LeaderName: "Lead", LeaderID: 0x20000101, Count: 4, Added: true},
		},
		{
			name: "ExMPCCPartyInfoUpdate removed", raw: serverFrame(gameserver.EncodeExMPCCPartyInfoUpdate, gameserver.ExMPCCPartyInfoUpdate{LeaderName: "Lead", LeaderID: 0x20000101, Members: 4}),
			want: ExMPCCPartyInfoUpdate{LeaderName: "Lead", LeaderID: 0x20000101, Count: 4},
		},
		{
			name: "ExMPCCShowPartyMemberInfo",
			raw: serverFrame(gameserver.EncodeExMPCCShowPartyMemberInfo, gameserver.ExMPCCShowPartyMemberInfo{Members: []gameserver.PartyChannelMember{
				{Name: "Lead", ObjectID: 0x20000101, ClassID: 10}, {Name: "mate", ObjectID: mateID, ClassID: 18},
			}}),
			want: ExMPCCShowPartyMemberInfo{Members: []ChannelMember{{Name: "Lead", ObjectID: 0x20000101, ClassID: 10}, {Name: "mate", ObjectID: mateID, ClassID: 18}}},
		},
		{name: "ExMPCCShowPartyMemberInfo none", raw: serverFrame(gameserver.EncodeExMPCCShowPartyMemberInfo, gameserver.ExMPCCShowPartyMemberInfo{}), want: ExMPCCShowPartyMemberInfo{}},
		{
			name: "ExMultiPartyCommandChannelInfo",
			raw: serverFrame(gameserver.EncodeExMultiPartyCommandChannelInfo, gameserver.ExMultiPartyCommandChannelInfo{LeaderName: "Lead", Members: 7, Parties: []gameserver.ChannelParty{
				{LeaderName: "Lead", LeaderID: 0x20000101, Members: 4}, {LeaderName: "Third", LeaderID: 0x20000201, Members: 3},
			}}),
			want: ExMultiPartyCommandChannelInfo{LeaderName: "Lead", Count: 7, Parties: []ChannelPartyRow{{"Lead", 0x20000101, 4}, {"Third", 0x20000201, 3}}},
		},
		{name: "ExMultiPartyCommandChannelInfo none", raw: serverFrame(gameserver.EncodeExMultiPartyCommandChannelInfo, gameserver.ExMultiPartyCommandChannelInfo{LeaderName: "Lead"}), want: ExMultiPartyCommandChannelInfo{LeaderName: "Lead"}},

		{name: "ExDuelAskStart", raw: serverFrame(gameserver.EncodeExDuelAskStart, gameserver.ExDuelAskStart{Requester: "GM", Party: true}), want: ExDuelAskStart{Requester: "GM", Party: true}},
		{name: "ExDuelReady", raw: serverFrame(gameserver.EncodeExDuelReady, gameserver.ExDuelReady{Party: true}), want: ExDuelReady{Party: true}},
		{name: "ExDuelStart", raw: serverFrame(gameserver.EncodeExDuelStart, gameserver.ExDuelStart{}), want: ExDuelStart{}},
		{name: "ExDuelEnd", raw: serverFrame(gameserver.EncodeExDuelEnd, gameserver.ExDuelEnd{Party: true}), want: ExDuelEnd{Party: true}},
		{
			name: "ExDuelUpdateUserInfo",
			raw:  serverFrame(gameserver.EncodeExDuelUpdateUserInfo, gameserver.ExDuelUpdateUserInfo{Name: "GM", ObjectID: gmID, ClassID: 88, Level: 40, HP: 1, MaxHP: 2, MP: 3, MaxMP: 4, CP: 5, MaxCP: 6}),
			want: ExDuelUpdateUserInfo{Name: "GM", ObjectID: gmID, ClassID: 88, Level: 40, HP: 1, MaxHP: 2, MP: 3, MaxMP: 4, CP: 5, MaxCP: 6},
		},

		{name: "ExOlympiadMode", raw: serverFrame(gameserver.EncodeExOlympiadMode, gameserver.ExOlympiadMode{Mode: wireconst.OlympiadModeSide2}), want: ExOlympiadMode{Mode: OlympiadModeSide2}},
		{name: "ExOlympiadMatchEnd", raw: bareFrame(gameserver.EncodeExOlympiadMatchEnd), want: ExOlympiadMatchEnd{}, bare: true},
		{
			name: "ExOlympiadUserInfo",
			raw:  serverFrame(gameserver.EncodeExOlympiadUserInfo, gameserver.ExOlympiadUserInfo{Side: 2, ObjectID: gmID, Name: "GM", ClassID: 90, HP: 1, MaxHP: 2, CP: 3, MaxCP: 4}),
			want: ExOlympiadUserInfo{Side: 2, ObjectID: gmID, Name: "GM", ClassID: 90, HP: 1, MaxHP: 2, CP: 3, MaxCP: 4},
		},

		{
			name: "SiegeAttackerList", raw: serverFrame(gameserver.EncodeSiegeAttackerList, gameserver.SiegeAttackerList{ID: 5, Attackers: []gameserver.SiegeClan{siegeClan}}),
			want: SiegeAttackerList{CastleID: 5, Clans: []SiegeClan{{ClanID: 0x0a000001, Name: "A", Leader: "L", CrestID: 7}}},
		},
		{name: "SiegeAttackerList none", raw: serverFrame(gameserver.EncodeSiegeAttackerList, gameserver.SiegeAttackerList{ID: 9}), want: SiegeAttackerList{CastleID: 9, Clans: []SiegeClan{}}},
		{
			name: "SiegeDefenderList",
			raw: serverFrame(gameserver.EncodeSiegeDefenderList, gameserver.SiegeDefenderList{ID: 2, Defenders: []gameserver.SiegeDefender{
				{SiegeClan: allied, Side: wireconst.SiegeDefenderOwner}, {SiegeClan: waiting, Side: wireconst.SiegeDefenderPending},
			}}),
			want: SiegeDefenderList{CastleID: 2, Clans: []SiegeClan{
				{ClanID: 0x0a000002, Name: "Own", Leader: "Lord", Side: SiegeDefenderOwner, AllyID: 0x0b000001, AllyName: "Al", AllyCrest: 3},
				{ClanID: 0x0a000003, Name: "W", Leader: "X", Side: SiegeDefenderPending},
			}},
		},
		{name: "SiegeDefenderList none", raw: serverFrame(gameserver.EncodeSiegeDefenderList, gameserver.SiegeDefenderList{ID: 2}), want: SiegeDefenderList{CastleID: 2, Clans: []SiegeClan{}}},
	}
}

// TestDecodeSocialEvents: each packet's fields reach the event the brain
// gets, and a frame one byte short or long is refused.
func TestDecodeSocialEvents(t *testing.T) {
	for _, tt := range socialCases() {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := DecodeEvent(tt.raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v, %v", got, ok, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("DecodeEvent = %#v, want %#v", got, tt.want)
			}
			long := append(bytes.Clone(tt.raw), 0)
			if _, _, err := DecodeEvent(long); err == nil {
				t.Error("a frame one byte long decoded")
			} else if tt.bare && !errors.Is(err, ErrTrailingBytes) {
				t.Errorf("long frame error = %v, want %v", err, ErrTrailingBytes)
			}
			if tt.bare {
				return // its opcode is all it has: one byte short is no frame, or no sub-opcode
			}
			if _, _, err := DecodeEvent(tt.raw[:len(tt.raw)-1]); err == nil {
				t.Error("a frame one byte short decoded")
			}
		})
	}
}

// A short frame wraps wire.ErrShortPacket, and every frame is cut at every
// length without a panic.
func TestDecodeSocialEventsShort(t *testing.T) {
	raw := serverFrame(gameserver.EncodeAskJoinPledge, gameserver.AskJoinPledge{RequesterID: gmID, PledgeName: "Crafters"})
	if _, _, err := DecodeEvent(raw[:len(raw)-1]); !errors.Is(err, wire.ErrShortPacket) {
		t.Errorf("a short AskJoinPledge: error = %v, want %v", err, wire.ErrShortPacket)
	}
	for _, tt := range socialCases() {
		for n := 1; n < len(tt.raw); n++ {
			if _, ok, err := DecodeEvent(tt.raw[:n]); err == nil && ok && !tt.bare {
				t.Errorf("%s cut to %d of %d bytes decoded", tt.name, n, len(tt.raw))
			}
		}
	}
}

// The shared decoders read more strictly than the bot's did: a frame that
// breaks a fixed field, a flag the server writes as 0 or 1, a count the
// frame cannot hold or a repeated field is refused, where the bot skipped or
// accepted it.
func TestDecodeSocialEventsRefused(t *testing.T) {
	pet := serverFrame(gameserver.EncodePetInfo, gameserver.PetInfo{SummonType: 1, ObjectID: 7})
	pet[len(pet)-14] = 2 // the mountable flag, 0 or 1 on the wire
	ext := func(sub uint16, fields ...any) []byte {
		return packet(opcode.GameServerExtended, append([]any{sub}, fields...)...)
	}
	for name, raw := range map[string][]byte{
		"PartyMatchList flag with no room":          packet(opcode.GameServerPartyMatchList, 1, 0),
		"PartyMatchList room under no flag":         packet(opcode.GameServerPartyMatchList, 0, 1, 3, "R", 5, 20, 40, 2, 8, "L"),
		"PartySmallWindowAll count past the frame":  packet(opcode.GameServerPartySmallWindowAll, gmID, 1, 0x7fffffff),
		"PartyMemberPosition count past the frame":  packet(opcode.GameServerPartyMemberPosition, 0x7fffffff),
		"PartySpelled count past the frame":         packet(opcode.GameServerPartySpelled, 0, pcID, 0x7fffffff),
		"AcquireSkillList level repeated otherwise": packet(opcode.GameServerAcquireSkillList, 0, 1, int32(skillShield), 1, 2, 160, 0),
		"PledgeShowMemberListAll flag and type":     packet(opcode.GameServerPledgeShowMemberListAll, 1, clanID, 0, "C", "L", 0, 0, 0, 0, 0, 0, 0, 0, 0, "", 0, 0, 0),
		"PetInfo mountable flag 2":                  pet,
		"SiegeAttackerList count repeated":          packet(opcode.GameServerSiegeAttackerList, 9, 0, 1, 0, 0, 1),
		"SiegeAttackerList count past the frame":    packet(opcode.GameServerSiegeAttackerList, 9, 0, 1, 0, 0x7fffffff, 0x7fffffff),
		"ExDuelEnd flag 2":                          ext(opcode.GameServerExDuelEnd, 2),
		"ExMPCCPartyInfoUpdate flag 2":              ext(opcode.GameServerExMPCCPartyInfoUpdate, "L", 1, 2, 2),
	} {
		ev, _, err := DecodeEvent(raw)
		if err == nil {
			t.Errorf("%s: decoded as %#v", name, ev)
		} else if errors.Is(err, wire.ErrShortPacket) {
			t.Errorf("%s: refused as a short packet, not for the stated reason: %v", name, err)
		}
	}
}
