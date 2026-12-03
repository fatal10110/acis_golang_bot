package botclient

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// mateSummonID is a servitor or pet the bot sees as an NPCInfo; mateName is
// party mate pcID's character name.
const (
	mateSummonID = npcID + 100
	mateName     = "Mate"
)

// summonSeen is mateSummonID's NPCInfo titled owner, as the server shows
// another player's summon (visibility.go summonInfoSnapshot).
func summonSeen(owner string) timed {
	return timed{0, NPCInfo{ObjectID: mateSummonID, Summon: true, Title: owner}}
}

// summonKill is mateSummonID's swing at npcID, its death and its adena drop.
func summonKill() []timed {
	return []timed{
		{0, Attack{AttackerID: mateSummonID, Hits: []AttackHit{{TargetID: npcID, Damage: 30}}}},
		{0, Die{ObjectID: npcID}},
		{0, DropItem{DropperID: npcID, Item: adenaOnGround}},
	}
}

// TestLootPartyMateSummon checks that a party member picks up the drops of
// a monster a mate's servitor or pet hit, known by the owner's name in the
// summon's NPCInfo title, before lootGrace opens them to the ground policy
// (#955).
func TestLootPartyMateSummon(t *testing.T) {
	loots := botwire.EncodeAction(adenaDrop, Point{})
	tests := []struct {
		name  string
		owner string // the party mate's name; "" leaves it unnamed
		evs   []timed
		want  []byte
	}{
		{name: "a mate's summon hit counts", owner: mateName, evs: append([]timed{summonSeen(mateName)}, summonKill()...), want: loots},
		{
			name:  "a mate's summon cast counts",
			owner: mateName,
			evs: []timed{
				summonSeen(mateName),
				{0, MagicSkillUse{CasterID: mateSummonID, TargetID: npcID, SkillID: 1177}},
				{0, Die{ObjectID: npcID}},
				{0, DropItem{DropperID: npcID, Item: adenaOnGround}},
			},
			want: loots,
		},
		{name: "a stranger's summon does not count", owner: mateName, evs: append([]timed{summonSeen("Stranger")}, summonKill()...)},
		{name: "an untitled summon does not count", evs: append([]timed{summonSeen("")}, summonKill()...)},
		{name: "a summon never seen does not count", owner: mateName, evs: summonKill()},
		{
			name:  "a summon gone from sight does not count",
			owner: mateName,
			evs:   append([]timed{summonSeen(mateName), {0, DeleteObject{ObjectID: mateSummonID}}}, summonKill()...),
		},
		{
			name:  "a summon seen again as an npc does not count",
			owner: mateName,
			evs:   append([]timed{summonSeen(mateName), {0, NPCInfo{ObjectID: mateSummonID}}}, summonKill()...),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBrain(t, lootPersona())
			lootParty(partyLootFindersKeepers)(b)
			b.world.Party.Members[pcID].Name = tt.owner
			handleAll(t, b, tt.evs)
			rule, a := b.decide(at(time.Second))
			if !bytes.Equal(a.payload, tt.want) || (tt.want != nil) != (rule == "loot") {
				t.Fatalf("decide = %q % x, want loot % x", rule, a.payload, tt.want)
			}
		})
	}
}
