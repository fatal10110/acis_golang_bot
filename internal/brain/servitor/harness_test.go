package servitor

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	// npcID is a monster of the tests' travel map, in sight at 30 from the bot.
	npcID = int32(0x20000001)
	// pcID is a player in sight.
	pcID = int32(0x30000001)
	// ownServitor is the servitor of the order tests; kaiServitor Kai the Cat's.
	ownServitor = int32(0x10000123)
	kaiServitor = int32(0x10000888)

	windStrike = int32(1177)
	crystalC   = int32(1459)
	crystalD   = int32(1458)

	skillSummonKai    = int32(1276)
	skillSummonKat    = int32(1111)
	skillSummonMew    = int32(1225)
	skillServitorHeal = int32(1127)
	skillServitorPDef = int32(1140)
	skillServitorHast = int32(1139)
)

// kaiCat is Kai the Cat's template (npcs/14000-14999.xml 14207), the servitor
// Summon Kai the Cat (1276) level 1 names.
var kaiCat = datapack.NPC{ID: 14207, Name: "Kai the Cat", Type: "Servitor", Level: 42, Combat: datapack.Combat{
	HP: 1050.81652, PAtk: 198.34591, PDef: 164.88513, MAtk: 135.44454, MDef: 120.65578, AtkSpd: 253, Crit: 4,
	STR: 40, INT: 21, DEX: 30, WIT: 20, CON: 43, MEN: 25,
}}

// skills are the tests' skill levels, as the datapack writes them: Kai the Cat
// level 1 (1 Crystal C a cast and an upkeep step, 14 steps), a Kat the Cat
// level of 5 Crystal D a cast and 1 a step, Mew the Cat (0.9 XP penalty),
// Servitor Heal (range 600) and two servitor buffs (range 400, 1200 s).
var skills = map[datapack.SkillRef]datapack.Skill{
	{ID: skillSummonKai, Level: 1}: {
		Type: "SUMMON", Target: "SELF", NPCID: kaiCat.ID, MPInitialConsume: 14, MPConsume: 56, ExpPenalty: 0.1,
		ItemConsumeID: crystalC, ItemConsumeCount: 1, ItemConsumeIDOT: crystalC, ItemConsumeCountOT: 1, ItemConsumeSteps: 14,
		SummonLifetime: 1200 * time.Second,
	},
	{ID: skillSummonKat, Level: 1}: {
		Type: "SUMMON", Target: "SELF", NPCID: 14115, MPInitialConsume: 14, MPConsume: 56, ExpPenalty: 0.3,
		ItemConsumeID: crystalD, ItemConsumeCount: 5, ItemConsumeIDOT: crystalD, ItemConsumeCountOT: 1, ItemConsumeSteps: 14,
		SummonLifetime: 1200 * time.Second,
	},
	{ID: skillSummonMew, Level: 1}: {
		Type: "SUMMON", Target: "SELF", NPCID: 14301, MPConsume: 30, ExpPenalty: 0.9,
		ItemConsumeID: crystalD, ItemConsumeCount: 1, SummonLifetime: 1200 * time.Second,
	},
	{ID: skillServitorHeal, Level: 1}: {Type: "HEAL", Target: "SUMMON", CastRange: 600, MPConsume: 10},
	{ID: skillServitorPDef, Level: 1}: {Type: "BUFF", Target: "SUMMON", CastRange: 400, MPConsume: 10, Effects: []datapack.Effect{{Name: "Buff", Time: 1200}}},
	{ID: skillServitorHast, Level: 1}: {Type: "BUFF", Target: "SUMMON", CastRange: 400, MPConsume: 10, Effects: []datapack.Effect{{Name: "Buff", Time: 1200}}},
	{ID: windStrike, Level: 1}:        {Type: "MDAM", Target: "ONE", CastRange: 600, MPConsume: 10},
}

// summonerKit is a summoner row as #761 ships it: Kai the Cat, then the
// Crystal D fallback, then Mew (which the gate never casts), its heal and two
// servitor buffs.
var summonerKit = botclient.ClassKit{
	Summons:       []int32{skillSummonKai, skillSummonKat, skillSummonMew},
	ServitorHeal:  skillServitorHeal,
	ServitorBuffs: []int32{skillServitorPDef, skillServitorHast},
}

// allSkills are the skills of summonerKit.
var allSkills = []int32{skillSummonKai, skillSummonKat, skillSummonMew, skillServitorHeal, skillServitorPDef, skillServitorHast}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("servitor: a test sets no timer") }

// rig is a servitor as the kernel builds it, over a real combat: a world at t0
// with the bot standing at the origin with 100 MP, out of combat, the monster
// npcID in sight, the persona's servitor numbers (ServitorLead 1.5 s,
// ServitorHealHP 50, ServitorDeathWindow 10 min) and the build fact whose kit
// the test sets.
type rig struct {
	t     testing.TB
	w     *botclient.World
	p     *botclient.Persona
	kit   botclient.ClassKit
	c     *combat.Combat
	s     *Servitor
	farm  spots.Farm
	diedN int
}

// newRig is a rig with kit and the skills the bot knows at level 1; combatOn
// false is combat off.
func newRig(t testing.TB, k botclient.ClassKit, combatOn bool, known ...int32) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 40, 10
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	r := &rig{t: t, w: w, kit: k, p: &botclient.Persona{
		BlacklistFor: time.Minute, ServitorLead: 1500 * time.Millisecond, ServitorHealHP: 50, ServitorDeathWindow: 10 * time.Minute,
		RebuffBefore: time.Minute,
	}}
	r.p.PvP.FightFlagged = true
	r.know(known...)
	tm := botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{}, Skills: skills,
		NPCs: map[int32]datapack.NPC{20001: {Type: "Monster", Level: 20}, kaiCat.ID: kaiCat, 14000: {ID: 14000, Type: "Monster"}},
	}, botclient.SupplyConfig{})
	build := func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit}} }
	stand := &kit.SitStand{}
	if combatOn {
		wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: stand.Action})
		r.c = combat.New(combat.Deps{World: w, Persona: r.p, Travel: tm, Build: build, Walker: wk, Stand: stand})
	}
	r.s = New(Deps{World: w, Persona: r.p, Travel: tm, Build: build, Combat: r.c})
	r.s.farm = func() spots.Farm { return r.farm }
	r.s.died = func(time.Time) { r.diedN++ }
	w.Apply(botclient.NPCInfo{ObjectID: npcID, NPCID: 20001, Attackable: true, Pos: botclient.Point{X: 30}}, t0)
	w.Objects[npcID].HP, w.Objects[npcID].MaxHP = 50, 50
	w.Apply(botclient.CharInfo{ObjectID: pcID, Name: "foe", Pos: botclient.Point{X: 30}, PvPFlag: 1}, t0)
	return r
}

// know gives the bot the skills at level 1.
func (r *rig) know(ids ...int32) {
	known := make([]botclient.KnownSkill, len(ids))
	for i, id := range ids {
		known[i] = botclient.KnownSkill{ID: id, Level: 1}
	}
	r.w.Apply(botclient.SkillList{Skills: known}, t0)
}

// carry gives the bot the items, as its inventory.
func (r *rig) carry(items ...botclient.Item) {
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

func stack(id, n int32) botclient.Item {
	return botclient.Item{ObjectID: 700 + id, TemplateID: id, Count: n}
}

// out puts the servitor out as its PetInfo reports it.
func (r *rig) out(info botclient.PetInfo) *botclient.Servitor {
	r.w.Apply(info, t0)
	return r.w.Servitor
}

// ownInfo is a summoned Kat the Cat (npc 14111) beside the bot.
func ownInfo() botclient.PetInfo {
	return botclient.PetInfo{
		SummonType: botclient.SummonServitor, ObjectID: ownServitor, TemplateID: 14111,
		Pos: botclient.Point{X: 50, Y: 50}, PAtkSpd: 278, CurHP: 1200, MaxHP: 1500, CurMP: 300, MaxMP: 450, Level: 40,
	}
}

// kaiInfo is Kai the Cat (Summon Kai the Cat level 1) out next to the bot at hp
// of its 1000 HP.
func kaiInfo(hp int32) botclient.PetInfo {
	return botclient.PetInfo{
		SummonType: botclient.SummonServitor, ObjectID: kaiServitor, TemplateID: kaiCat.ID, Level: 42,
		Pos: botclient.Point{X: 50, Y: 50}, CurHP: hp, MaxHP: 1000, CurMP: 300, MaxMP: 300,
	}
}

// send is a frame going out at now: the kernel's sent hooks, combat's for a
// cast, then the servitor's.
func (r *rig) send(a Action, now time.Time) {
	r.t.Helper()
	switch a.Kind() {
	case botclient.ActCast:
		if r.c != nil {
			r.c.CastSent(a, now)
		}
		r.s.UpkeepSent(a, now)
	case botclient.ActServitorAttack, botclient.ActServitorStop:
		r.s.OrderSent(a, now)
	}
}

var (
	attackFrame = botwire.EncodeRequestActionUse(botwire.ActionServitorAttack)
	stopFrame   = botwire.EncodeRequestActionUse(botwire.ActionServitorStop)
)

func castFrame(skill int32) []byte { return botwire.EncodeRequestMagicSkillUse(skill, false) }

func is(a Action, ok bool, frame []byte) bool { return ok && bytes.Equal(a.Payload(), frame) }
