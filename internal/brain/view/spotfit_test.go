package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	classWarrior  = int32(1)
	classClericX  = int32(15)
	classProphetX = int32(17)
)

// TestShareLevel holds the level a bot's spot values take the drop share at
// (D59): the highest level among the bot, unless its own order marks it a
// non-hitter, and its bot members not under restraint, a player member
// counting as a hitter; its own level for a bot leading no bot party.
func TestShareLevel(t *testing.T) {
	const mateID = int32(0x10000088)
	tests := []struct {
		name     string
		self     int32
		party    bool
		nonHit   bool
		hunt     bool
		restrain bool
		mate     botclient.PartyMember
		want     int
	}{
		{name: "solo 27", self: 27, restrain: true, want: 27},
		{name: "solo 37", self: 37, restrain: true, want: 37},
		{name: "hitters 27 and 37", self: 27, party: true, restrain: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classWarrior, Level: 37}, want: 37},
		{name: "hitter 27, restrained healer 37", self: 27, party: true, restrain: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classClericX, Level: 37}, want: 27},
		{name: "hitter 27, restrained buffer 37", self: 27, party: true, restrain: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classProphetX, Level: 37}, want: 27},
		{name: "restraint off", self: 27, party: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classClericX, Level: 37}, want: 37},
		{name: "a player healer of 37", self: 27, party: true, restrain: true, mate: botclient.PartyMember{Name: "Stranger", ClassID: classClericX, Level: 37}, want: 37},
		{name: "hitter 27, non-hitter fighter 37 of the hunt", self: 27, party: true, hunt: true, restrain: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classWarrior, Level: 37}, want: 27},
		{name: "hunt non-hitter, restraint off", self: 27, party: true, hunt: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classWarrior, Level: 37}, want: 37},
		{name: "non-hitter leader 37, hitter 27", self: 37, party: true, nonHit: true, restrain: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classWarrior, Level: 27}, want: 27},
		{name: "non-hitter leader 37, restrained healer 27", self: 37, party: true, nonHit: true, restrain: true, mate: botclient.PartyMember{Name: "Mate", ClassID: classClericX, Level: 27}, want: 37},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Self.Level = tt.self
			p := botclient.DefaultPersona()
			p.Party.Restrain = tt.restrain
			var slot botclient.Command
			if tt.party {
				slot = botclient.Command{Kind: botclient.CommandLead, Arg: "Mate", NonHitter: tt.nonHit}
				if tt.hunt {
					slot.Hunt = &botclient.PartyHunt{NPC: 1, Level: 24, Spot: "hounds", NonHitters: []string{"Mate"}}
				}
				m := tt.mate
				m.ObjectID, m.HP, m.MaxHP = mateID, 100, 100
				w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: 1, Members: []botclient.PartyMember{m}}, t0)
				if !LeadsBotParty(w, slot) {
					t.Fatal("the bot does not lead its bot party")
				}
			}
			if got := ShareLevel(w, &p, slot); got != tt.want {
				t.Fatalf("ShareLevel = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestRowHeals holds the rows that heal a party and the skill each needs.
func TestRowHeals(t *testing.T) {
	known := func(ids ...int32) map[int32]botclient.KnownSkill {
		m := make(map[int32]botclient.KnownSkill)
		for _, id := range ids {
			m[id] = botclient.KnownSkill{ID: id, Level: 1}
		}
		return m
	}
	for _, tt := range []struct {
		name   string
		class  int32
		skills map[int32]botclient.KnownSkill
		want   bool
	}{
		{"human mystic with Heal", classHumanMystic, known(skillHeal), true},
		{"Cleric with Battle Heal", classCleric, known(skillBattleHeal), true},
		{"Cleric with Group Heal", classCleric, known(botclient.SkillGroupHeal), true},
		{"Cleric before its heal", classCleric, known(), false},
		{"Orc Shaman with Chant of Life", classOrcShaman, known(botclient.SkillChantLife), true},
		{"Orc Shaman with Heal", classOrcShaman, known(skillHeal), false},
		{"a fighter", classWarrior, known(skillHeal), false},
	} {
		if got := RowHeals(tt.class, tt.skills); got != tt.want {
			t.Errorf("%s: RowHeals = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestClassBuffs holds the buffs a buffer's class puts on others: a Prophet's
// at its level, none for a fighter.
func TestClassBuffs(t *testing.T) {
	if got := ClassBuffs(classProphet, 40); len(got) == 0 {
		t.Error("a Prophet of 40 buffs no one")
	}
	if got := ClassBuffs(classWarrior, 40); len(got) != 0 {
		t.Errorf("a Warrior buffs %v", got)
	}
	if lo, hi := ClassBuffs(classProphet, 1), ClassBuffs(classProphet, 80); len(lo) > len(hi) {
		t.Errorf("a Prophet of 1 buffs %d, more than at 80 (%d)", len(lo), len(hi))
	}
}

// TestWorkshopShots holds what the workshop crafts as shots: the travel map's
// shots no spawned merchant sells and no beginner's, their demand at the
// product markup past 100 %, and a craft lacking its crystal.
func TestWorkshopShots(t *testing.T) {
	const crystalD, ore int32 = 1458, 1864
	soldD := botclient.BuiltinShots
	var id int32
	for k, s := range soldD {
		if !s.Beginner() {
			id = k
			break
		}
	}
	if id == 0 {
		t.Skip("no non-beginner shot in the builtin table")
	}
	m := botclient.NewTravelMap(&datapack.Datapack{Prices: map[int32]int32{id: 1000}, Spawnlist: &datapack.Spawnlist{}}, botclient.SupplyConfig{})
	if !WorkshopShot(m, id) || WorkshopShot(m, 1) {
		t.Error("WorkshopShot: a table shot is one, another item is not")
	}
	lacks := []datapack.Ingredient{{ItemID: crystalD, Count: 1}}
	if !ShotWithoutCrystal(m, id, lacks) || ShotWithoutCrystal(m, id, []datapack.Ingredient{{ItemID: ore, Count: 1}}) || ShotWithoutCrystal(m, 1, lacks) {
		t.Error("ShotWithoutCrystal: only a workshop shot lacking a crystal")
	}
	p := botclient.DefaultPersona()
	p.Workshop.TownMax, p.Workshop.ProductMarkupMax = 1, 150
	if got := ShotDemand(&p, m)[id]; got != 500 {
		t.Errorf("ShotDemand = %d, want 500", got)
	}
	p.Workshop.ProductMarkupMax = 100
	if got := ShotDemand(&p, m); got != nil {
		t.Errorf("ShotDemand = %v with no markup", got)
	}
	w := newWorld(t)
	w.Self.MaxMP = 77
	in := WorkshopInput(w, &p, m, map[int32]int64{ore: 1}, nil)
	if in.MaxMP != 77 || in.Inventory[ore] != 1 || in.DwarvenLimit <= 0 || in.CommonLimit <= 0 {
		t.Errorf("WorkshopInput = %+v", in)
	}
}
