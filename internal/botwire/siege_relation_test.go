package botwire

import (
	"reflect"
	"testing"

	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
)

// TestUserInfoSiegeRelation decodes UserInfo's relation field into the
// bot's own siege state (userinfo.go userInfoRelation: attacker 0x180,
// defender 0x80, the clan leader bit 0x40 beside them) and RelationChanged's
// siege bits into the record (relationchanged.go: InSiege 0x200, Attacker
// 0x400, Ally 0x800, Enemy 0x1000; docs/pvp/siege.md). Each decoder
// consumes exactly len(payload).
func TestUserInfoSiegeRelation(t *testing.T) {
	users := []struct {
		name     string
		relation int32
		side     SiegeSide
	}{
		{"no siege", 0, SiegeNone},
		{"clan leader, no siege", 0x40, SiegeNone},
		{"attacker", 0x180, SiegeAttacker},
		{"defender", 0x80, SiegeDefender},
		{"attacking clan leader", 0x1c0, SiegeAttacker},
		{"defending clan leader", 0xc0, SiegeDefender},
	}
	for _, tc := range users {
		t.Run("UserInfo "+tc.name, func(t *testing.T) {
			u := sharedUserInfo
			u.Relation = tc.relation
			raw := serverFrame(gameserver.EncodeUserInfo, &u)
			ev, ok, err := DecodeEvent(raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v", ok, err)
			}
			got := ev.(UserInfo)
			if got.Relation != tc.relation {
				t.Fatalf("Relation = %#x, want %#x", got.Relation, tc.relation)
			}
			if s := got.SiegeSide(); s != tc.side {
				t.Errorf("SiegeSide = %d, want %d", s, tc.side)
			}
			if _, _, err := DecodeEvent(raw[:len(raw)-1]); err == nil {
				t.Error("a frame one byte short decoded")
			}
		})
	}
	relations := []struct {
		name string
		raw  []byte
		want RelationChanged
	}{
		{
			"an enemy attacker",
			[]byte{
				0xce,
				0x02, 0x00, 0x00, 0x20, // object id 0x20000002
				0x00, 0x16, 0x00, 0x00, // relation 0x1600: InSiege | Attacker | Enemy
				0x01, 0x00, 0x00, 0x00, // auto-attackable
				0x00, 0x00, 0x00, 0x00, // karma 0
				0x00, 0x00, 0x00, 0x00, // PvP flag 0
			},
			RelationChanged{ObjectID: pcID, Relation: RelationInSiege | RelationAttacker | RelationEnemy, AutoAttackable: true},
		},
		{
			"an allied defender",
			packet(opcode.GameServerRelationChanged, pcID, 0xa00, 0, 0, 0),
			RelationChanged{ObjectID: pcID, Relation: RelationInSiege | RelationAlly},
		},
		{
			"a defending clan leader",
			packet(opcode.GameServerRelationChanged, pcID, 0x1280, 1, 0, 0),
			RelationChanged{ObjectID: pcID, Relation: RelationInSiege | RelationEnemy | 0x80, AutoAttackable: true},
		},
	}
	for _, tc := range relations {
		t.Run("RelationChanged "+tc.name, func(t *testing.T) {
			ev, ok, err := DecodeEvent(tc.raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v", ok, err)
			}
			if !reflect.DeepEqual(ev, tc.want) {
				t.Fatalf("decoded\n got %+v\nwant %+v", ev, tc.want)
			}
		})
	}
}
