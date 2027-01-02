package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The heals of the Bishop's row (data/xml/skills): the Cleric's, which it keeps,
// and its own.
const (
	bishopHeal              int32 = 1011
	bishopBattleHeal        int32 = 1015
	bishopVitalize          int32 = 1020
	bishopGroupHeal         int32 = 1027
	bishopGreaterHeal       int32 = 1217
	bishopGreaterBattleHeal int32 = 1218
	bishopGreaterGroupHeal  int32 = 1219
	bishopMajorHeal         int32 = 1401
	bishopMajorGroupHeal    int32 = 1402
)

// bishopHealCase is a level 60 Bishop that knows skills, in a party Abel leads,
// with Abel and Beth at these percents of their HP.
type bishopHealCase struct {
	name       string
	skills     []int32
	abel, beth int32
	want       int32
}

// run plays c: the next heal is want, a party heal cast at once and any other on
// Abel once the bot has selected him.
func (c bishopHealCase) run(t *testing.T, party bool) {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Role = botclient.RoleSupport
	s := newSpec(t, cfg)
	s.enter(me(16, 60, 0), knows(c.skills...))
	abel, beth := member(abelID, "Abel"), member(bethID, "Beth")
	abel.HP, beth.HP = c.abel, c.beth
	s.feed(
		botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}},
		botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: botclient.Point{Y: 50}},
		botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{abel, beth}},
	)
	if !party {
		s.want(10*time.Second, "heal", botwire.ClientAction{ObjectID: abelID})
		s.feed(botclient.MyTargetSelected{ObjectID: abelID})
	}
	s.want(10*time.Second, "heal", castOf(c.want))
}

// Features: combat, party.
//
// A Bishop that knows only the Cleric's heals heals with them (#1761): a member
// under 60 % with Heal, under 35 % with Battle Heal, two members under 60 % with
// Group Heal.
func TestSpecBishopClericHeals(t *testing.T) {
	cleric := []int32{bishopHeal, bishopBattleHeal, bishopGroupHeal}
	for _, c := range []bishopHealCase{
		{name: "a member under 60 %", skills: cleric, abel: 50, beth: 100, want: bishopHeal},
		{name: "a member under 35 %", skills: cleric, abel: 30, beth: 100, want: bishopBattleHeal},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(t, false) })
	}
	t.Run("two members under 60 %", func(t *testing.T) {
		bishopHealCase{skills: cleric, abel: 50, beth: 50, want: bishopGroupHeal}.run(t, true)
	})
}

// Features: combat, party.
//
// A Bishop that knows its Greater and Major heals casts those ahead of the
// Cleric's.
func TestSpecBishopGreaterHealsFirst(t *testing.T) {
	know := func(ids ...int32) []int32 {
		return append([]int32{bishopHeal, bishopBattleHeal, bishopGroupHeal}, ids...)
	}
	greater := know(bishopGreaterHeal, bishopGreaterBattleHeal, bishopGreaterGroupHeal)
	for _, c := range []bishopHealCase{
		{name: "Greater Heal", skills: greater, abel: 50, beth: 100, want: bishopGreaterHeal},
		{name: "Greater Battle Heal", skills: greater, abel: 30, beth: 100, want: bishopGreaterBattleHeal},
		{name: "Major Heal", skills: know(bishopMajorHeal), abel: 50, beth: 100, want: bishopMajorHeal},
		{name: "Vitalize", skills: know(bishopVitalize), abel: 50, beth: 100, want: bishopVitalize},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(t, false) })
	}
	for _, c := range []bishopHealCase{
		{name: "Greater Group Heal", skills: greater, want: bishopGreaterGroupHeal},
		{name: "Major Group Heal", skills: know(bishopMajorGroupHeal), want: bishopMajorGroupHeal},
		// A party heal stays ahead of the single ones: Group Heal before
		// Greater Heal on two.
		{name: "Group Heal before Greater Heal", skills: know(bishopGreaterHeal), want: bishopGroupHeal},
	} {
		c.abel, c.beth = 50, 50
		t.Run(c.name, func(t *testing.T) { c.run(t, true) })
	}
}
