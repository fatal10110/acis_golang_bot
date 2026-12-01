package botclient

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// mateKill is party mate pcID's swing at npcID, its death and its drop of
// items: a monster the bot never fought.
func mateKill(items ...GroundItem) []timed {
	evs := []timed{{0, Attack{AttackerID: pcID, Hits: []AttackHit{{TargetID: npcID, Damage: 30}}}}, {0, Die{ObjectID: npcID}}}
	for _, it := range items {
		evs = append(evs, timed{0, DropItem{DropperID: npcID, Item: it}})
	}
	return evs
}

// lootParty puts the bot in pcID's party under loot rule rule.
func lootParty(rule int32) func(b *Brain) {
	return func(b *Brain) {
		b.world.Party = Party{LeaderID: pcID, Loot: rule, Members: map[int32]*PartyMate{pcID: {}}}
	}
}

// TestLootPartyKill checks that a party member picks up the drops of a
// monster a mate hit, whose drops the server gives the party when the top
// damage dealer is in it (#940).
func TestLootPartyKill(t *testing.T) {
	loots := botwire.EncodeAction(adenaDrop, Point{})
	tests := []struct {
		name    string
		persona func(*Persona)
		setup   func(*Brain)
		evs     []timed
		want    []byte
	}{
		{name: "finders keepers member loots a mate's kill", setup: lootParty(partyLootFindersKeepers), evs: mateKill(adenaOnGround), want: loots},
		{name: "random loot member loots a mate's kill", setup: lootParty(1), evs: mateKill(adenaOnGround), want: loots},
		{
			name:  "a mate's hostile cast counts",
			setup: lootParty(partyLootFindersKeepers),
			evs: []timed{
				{0, MagicSkillUse{CasterID: pcID, TargetID: npcID, SkillID: 1177}},
				{0, Die{ObjectID: npcID}},
				{0, DropItem{DropperID: npcID, Item: adenaOnGround}},
			},
			want: loots,
		},
		{
			name: "the leader loots a member's kill",
			setup: func(b *Brain) {
				b.world.Party = Party{LeaderID: selfID, Loot: partyLootFindersKeepers, Members: map[int32]*PartyMate{pcID: {}}}
			},
			evs: mateKill(adenaOnGround), want: loots,
		},
		{name: "outside a party another's kill is not the bot's", evs: mateKill(adenaOnGround)},
		{
			name:  "a mate's hit too long ago",
			setup: lootParty(partyLootFindersKeepers),
			evs: []timed{
				{-lootFoughtFor - time.Millisecond, Attack{AttackerID: pcID, Hits: []AttackHit{{TargetID: npcID, Damage: 30}}}},
				{0, DropItem{DropperID: npcID, Item: adenaOnGround}},
			},
		},
		{
			name:  "a mate's heal on the bot is no hit",
			setup: lootParty(partyLootFindersKeepers),
			evs: []timed{
				{0, MagicSkillUse{CasterID: pcID, TargetID: selfID, SkillID: 1011}},
				{0, DropItem{DropperID: npcID, Item: adenaOnGround}},
			},
		},
		{
			name:  "the party left before the drop",
			setup: lootParty(partyLootFindersKeepers),
			evs: []timed{
				{0, Attack{AttackerID: pcID, Hits: []AttackHit{{TargetID: npcID, Damage: 30}}}},
				{0, Die{ObjectID: npcID}},
				{0, PartySmallWindowDeleteAll{}},
				{0, DropItem{DropperID: npcID, Item: adenaOnGround}},
			},
		},
		{
			name:    "finders keepers member leaves it when the persona says so",
			persona: func(p *Persona) { p.Loot.LeaveFindersKeepers = true },
			setup:   lootParty(partyLootFindersKeepers),
			evs:     mateKill(adenaOnGround),
		},
		{
			name: "another bot of the process is after the first drop",
			setup: func(b *Brain) {
				lootParty(partyLootFindersKeepers)(b)
				b.cfg.Ground = NewGroundClaims()
				b.cfg.Ground.claim(adenaDrop, pcID, t0)
			},
			evs:  mateKill(adenaOnGround, junkOnGround),
			want: botwire.EncodeAction(junkDrop, Point{}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := lootPersona()
			if tt.persona != nil {
				tt.persona(&p)
			}
			b, _ := newTestBrain(t, p)
			if tt.setup != nil {
				tt.setup(b)
			}
			handleAll(t, b, tt.evs)
			rule, a := b.decide(at(time.Second))
			if !bytes.Equal(a.payload, tt.want) || (tt.want != nil) != (rule == "loot") {
				t.Fatalf("decide = %q % x, want loot % x", rule, a.payload, tt.want)
			}
		})
	}
}

// TestLootPartyClaims checks that two bots of one process in a party, both
// seeing a mate's kill drop two items, walk to different ones
// (GroundClaims, #940).
func TestLootPartyClaims(t *testing.T) {
	claims := NewGroundClaims()
	var got [2][]byte
	for i := range got {
		b, _ := newTestBrain(t, lootPersona())
		b.cfg.Ground = claims
		b.world.Self.ObjectID = selfID + int32(i)
		lootParty(partyLootFindersKeepers)(b)
		handleAll(t, b, mateKill(adenaOnGround, junkOnGround))
		rule, a := b.decide(at(time.Second))
		if rule != "loot" {
			t.Fatalf("bot %d decide = %q, want loot", i, rule)
		}
		got[i] = a.payload
	}
	if bytes.Equal(got[0], got[1]) {
		t.Fatalf("both bots click % x", got[0])
	}
}
