package botwire

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/testsupport/decodefuzz"
)

// FuzzDecodeEvent: any non-empty frame decodes or fails without panicking,
// within a heap budget bounded by its length, and an accepted frame decodes
// to the same event again.
func FuzzDecodeEvent(f *testing.F) {
	for _, tt := range worldCases() {
		f.Add(tt.raw)
	}
	for _, tt := range itemCases() {
		f.Add(tt.raw)
	}
	f.Add(packet(opcode.GameServerLeaveWorld))
	f.Add([]byte{opcode.GameServerUserInfo, 1})
	f.Add(packet(opcode.GameServerAskJoinParty, "GM", 1))
	f.Add(packet(opcode.GameServerAskJoinPledge, gmID, "Crafters"))
	f.Add(clanRoster(clanID, 0, "Crafters", "GM", "GM", "bot7"))
	f.Add(partyWindowAll(gmID, 1, []int32{0, 3}, gmRow, mateRow))
	f.Add(packet(opcode.GameServerPartySmallWindowUpdate, vitals(gmRow)...))
	f.Add(packet(opcode.GameServerPartyMemberPosition, 2, selfID, 1, 2, 3, gmID, -4, 5, -6))
	f.Add(packet(opcode.GameServerNpcHtmlMessage, trainerObj, trainerPage(trainerObj), 0))
	f.Add(skillList(AcquirableSkill{1011, 1, 160}, AcquirableSkill{1068, 1, 470}))
	f.Add(packet(opcode.GameServerAcquireSkillInfo, 1011, 1, 160, 0, 1, 99, 1152, 1, 50))
	f.Add(packet(opcode.GameServerHennaEquipList, int32(50000), int32(2), int32(1), int32(1), int32(4445), int32(10), int32(37000), int32(1)))
	f.Add(packet(opcode.GameServerHennaInfo, byte(0), byte(1), byte(0), byte(0), byte(0), byte(0), int32(2), int32(1), int32(1), int32(1)))
	f.Add([]byte{0xfe, 0x1b, 0x00})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) == 0 {
			return // GameConn.Read rejects empty frames
		}
		decodefuzz.Bounded(t, "DecodeEvent", raw, func() { _, _, _ = DecodeEvent(raw) })
		ev, ok, err := DecodeEvent(raw)
		if err != nil || !ok {
			return
		}
		again, _, _ := DecodeEvent(raw)
		if !reflect.DeepEqual(again, ev) {
			t.Fatalf("DecodeEvent not repeatable: %v then %v", ev, again)
		}
	})
}
