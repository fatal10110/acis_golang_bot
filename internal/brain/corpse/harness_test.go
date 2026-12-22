package corpse

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spoil"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	// npcID is the template of the monsters of the tests; mobA, mobB and mobC
	// are their objects.
	npcID = int32(20001)
	// npcNoCorpseTime is a template whose corpse is never removed (CorpseTime 0).
	npcNoCorpseTime = int32(20002)
	mobA            = int32(0x20000001)
	mobB            = int32(0x20000071)
	mobC            = int32(0x20000072)

	crystalC = int32(1459)

	skillSummonCursedMan     = int32(1334)
	skillSummonReanimatedMan = int32(1129)
	skillCorpseLifeDrain     = int32(1151)
	skillCorpseBurst         = int32(1155)
	skillLifeScavenge        = int32(46)
	skillBlaze               = int32(1220)
)

// skills are the tests' skill levels, as the datapack writes their cast range,
// radius and target (skills/1100-1199.xml, 1300-1399.xml, 0000-0099.xml): the
// corpse summons (range 40, 1 Crystal C a cast and an upkeep step), Corpse
// Life Drain and Life Scavenge (range 400), Corpse Burst (range 400, radius
// 200); MP costs kept small.
var skills = map[datapack.SkillRef]datapack.Skill{
	{ID: skillSummonCursedMan, Level: 1}: {
		Type: "SUMMON", Target: "CORPSE_MOB", NPCID: 14074, CastRange: 40, MPInitialConsume: 5, MPConsume: 20,
		ItemConsumeID: crystalC, ItemConsumeCount: 1, ItemConsumeIDOT: crystalC, ItemConsumeCountOT: 1, ItemConsumeSteps: 14,
	},
	{ID: skillSummonReanimatedMan, Level: 1}: {
		Type: "SUMMON", Target: "CORPSE_MOB", NPCID: 14001, CastRange: 40, MPInitialConsume: 5, MPConsume: 20,
		ItemConsumeID: crystalC, ItemConsumeCount: 1, ItemConsumeIDOT: crystalC, ItemConsumeCountOT: 1, ItemConsumeSteps: 14,
	},
	{ID: skillCorpseLifeDrain, Level: 1}: {Type: "DRAIN", Target: "CORPSE_MOB", CastRange: 400, MPConsume: 10},
	{ID: skillCorpseBurst, Level: 1}:     {Type: "MDAM", Target: "AREA_CORPSE_MOB", CastRange: 400, Radius: 200, MPConsume: 10},
	{ID: skillLifeScavenge, Level: 1}:    {Type: "DRAIN", Target: "CORPSE_MOB", CastRange: 400, MPConsume: 10},
	{ID: skillBlaze, Level: 1}:           {Type: "MDAM", Target: "ONE", CastRange: 600, MPConsume: 10},
}

// necromancer is a row as the corpse casts: both summons, the drain and the
// burst, and a heal-and-drain rotation with the sustain bound 70 %.
var necromancer = botclient.ClassKit{
	Corpse: botclient.CorpseKit{
		Summons: []int32{skillSummonCursedMan, skillSummonReanimatedMan}, Drain: skillCorpseLifeDrain, Burst: skillCorpseBurst,
	},
	Rotation: []botclient.Step{{Skill: botclient.SkillDrainHealth, SelfHPBelow: 70}, {Skill: skillBlaze}},
}

// allCorpse are the Necromancer's corpse skills.
var allCorpse = []int32{skillSummonCursedMan, skillSummonReanimatedMan, skillCorpseLifeDrain, skillCorpseBurst}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("corpse: a test sets no timer") }

// rig is a corpse as the kernel builds it, over a real combat, spoil and pvp: a
// world at t0 with the bot standing at the origin running at 200 with full MP,
// carrying 10 Crystal C, and the build fact whose kit the test sets.
type rig struct {
	t     testing.TB
	w     *botclient.World
	kit   botclient.ClassKit
	stand *kit.SitStand
	c     *combat.Combat
	sp    *spoil.Spoil
	p     *pvp.Pvp
	k     *Corpse
}

// newRig is a rig with kit and the skills the bot knows at level 1, on a
// travel map where npcID's corpse lasts corpseTime (0: the 7 s default).
func newRig(t testing.TB, k botclient.ClassKit, corpseTime time.Duration, known ...int32) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 200, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 58, 13
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	r := &rig{t: t, w: w, kit: k, stand: &kit.SitStand{}}
	r.know(known...)
	r.carry(botclient.Item{ObjectID: 700 + crystalC, TemplateID: crystalC, Count: 10})
	if corpseTime == 0 {
		corpseTime = 7 * time.Second
	}
	tm := botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{}, Skills: skills,
		NPCs: map[int32]datapack.NPC{
			npcID:           {Type: "Monster", Level: 20, CorpseTime: corpseTime},
			npcNoCorpseTime: {Type: "Monster", Level: 20},
		},
	}, botclient.SupplyConfig{})
	build := func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit}} }
	persona := &botclient.Persona{BlacklistFor: time.Minute}
	cfg := &botclient.BrainConfig{Travel: tm}
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: r.stand.Action})
	r.c = combat.New(combat.Deps{World: w, Persona: persona, Travel: tm, Build: build, Walker: wk, Stand: r.stand})
	r.p = pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: cfg, Combat: r.c, Walker: wk})
	r.sp = spoil.New(spoil.Deps{World: w, Travel: tm, Build: build, Combat: r.c, Stand: r.stand})
	r.k = New(Deps{World: w, Travel: tm, Build: build, Combat: r.c, Spoil: r.sp, Pvp: r.p, Stand: r.stand})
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

// feed applies ev to the world and keeps it in the pvp, as the kernel does.
func (r *rig) feed(ev botclient.Event, now time.Time) {
	r.t.Helper()
	r.w.Apply(ev, now)
	r.p.Keep(ev, now)
}

// mob puts an attackable monster id in sight at p.
func (r *rig) mob(id int32, p botclient.Point) {
	r.t.Helper()
	r.feed(botclient.NPCInfo{ObjectID: id, NPCID: npcID, Attackable: true, Pos: p}, t0)
}

// kill has monster id die at p at now: the world applies the Die, then the
// corpse feature handles it.
func (r *rig) kill(id int32, p botclient.Point, now time.Time) {
	r.t.Helper()
	r.mob(id, p)
	r.die(botclient.Die{ObjectID: id}, now)
}

func (r *rig) die(e botclient.Die, now time.Time) {
	r.t.Helper()
	r.w.Apply(e, now)
	r.k.Died(e, now)
}

// hitByTwo has the monsters a and b hit the bot at t0.
func (r *rig) hitByTwo(a, b int32) {
	r.t.Helper()
	for _, id := range []int32{a, b} {
		r.w.Apply(botclient.Attack{AttackerID: id, Pos: r.w.Objects[id].Position(t0), Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 10}}}, t0)
	}
}

// send is a frame going out at now: the kernel's sent list through combat for
// a cast.
func (r *rig) send(a Action, now time.Time) {
	r.t.Helper()
	if a.Kind() == botclient.ActCast {
		r.c.CastSent(a, now)
	}
}

// answer is the server starting the bot's own cast, as the derived event
// reaches the handlers: combat clears its cast in flight first.
func (r *rig) answer(skill, id int32) {
	r.t.Helper()
	r.c.CastAnswered()
	r.k.OwnCast(facts.OwnCastAnswered{Use: botclient.MagicSkillUse{CasterID: selfID, TargetID: id, SkillID: skill, Level: 1}})
}

// spoilMark has the bot's Spoil on monster id answered with message m, so the
// spoil feature knows it (612: the bot's; 357: another player's).
func (r *rig) spoilMark(id, m int32, now time.Time) {
	r.t.Helper()
	r.c.CastSent(castAction(botclient.SkillSpoil, id), now)
	r.c.CastAnswered()
	r.sp.OwnCast(facts.OwnCastAnswered{Use: botclient.MagicSkillUse{CasterID: selfID, TargetID: id, SkillID: botclient.SkillSpoil, Level: 1}})
	r.sp.Message(botclient.SystemMessage{ID: m}, now)
}

// cast is the corpse cast the rule makes at now and its corpse, 0 and 0 for
// none.
func (r *rig) cast(now time.Time) (skill, id int32) {
	r.k.prune(now)
	return r.k.pick(now)
}
