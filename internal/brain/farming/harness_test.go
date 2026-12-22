package farming

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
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
	pcID   = int32(0x10000002)
	// mobA and mobB are monsters of template npcA and npcB, 300 and 600 from the
	// spot's centre; peaceful is an NPC no one may attack.
	mobA     = int32(0x20000001)
	mobB     = int32(0x20000011)
	peaceful = int32(0x20000012)
	far      = int32(0x20000021)
	npcA     = int32(20001)
	npcB     = int32(20002)

	// kaiServitor is Kai the Cat out beside the bot (npc kaiNPC), summoned by
	// skill skillSummonKai, which costs 1 Crystal C a cast and a step.
	kaiServitor    = int32(0x10000888)
	kaiNPC         = int32(14207)
	skillSummonKai = int32(1276)
	crystalC       = int32(1459)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("farming: a test sets no timer") }

// place is the spot of a test: the farm the bot has, the spot it stands on and
// the calls of MoveOn.
type place struct {
	farm  spots.Farm
	spot  *datapack.Spot
	moved []time.Duration
}

func (p *place) Farm() spots.Farm        { return p.farm }
func (p *place) Spot(int) *datapack.Spot { return p.spot }
func (p *place) MoveOn(_ time.Time, d time.Duration) {
	p.moved = append(p.moved, d)
}

// rig is a Farming over a world at t0 with the bot standing at the origin at
// its spot's centre, a real combat, and two monsters and a peaceful NPC around
// it.
type rig struct {
	t       testing.TB
	w       *botclient.World
	persona *botclient.Persona
	place   *place
	stand   *kit.SitStand
	c       *combat.Combat
	p       *pvp.Pvp
	// s and d are the servitor and the death a test that needs them sets
	// (withServitor, withDeath) before its first decision; the defaults are
	// the features off.
	s   *servitor.Servitor
	d   *death.Death
	tm  *botclient.TravelMap
	kit botclient.ClassKit
	f   *Farming
	// gathering is what the Gathering hook answers.
	gathering bool
}

func newRig(t testing.TB) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 200, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.Level, w.Self.ClassID = 100, 100, 20, 0
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	persona := &botclient.Persona{}
	persona.Spots.Leash, persona.Spots.Idle, persona.Spots.AvoidFor = 1500, time.Minute, 10*time.Minute
	r := &rig{
		t: t, w: w, persona: persona, stand: &kit.SitStand{},
		place: &place{farm: spots.Farm{Held: true, Arrived: true}, spot: &datapack.Spot{Center: datapack.Point{}, Z: 0}},
	}
	w.Apply(botclient.CharInfo{ObjectID: pcID, Name: "other", Pos: Point{Y: 1000}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: peaceful, NPCID: 30001, Pos: Point{X: 100}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: mobA, NPCID: npcA, Attackable: true, Pos: Point{X: 300}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: mobB, NPCID: npcB, Attackable: true, Pos: Point{X: 600}}, t0)
	// npcA is a level 2 monster and npcB a level 18 one: below and near the
	// bot's level 20 for restraint (combat's restraintGap is 5).
	r.tm = botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		NPCs:      map[int32]datapack.NPC{npcA: {Type: "Monster", Level: 2}, npcB: {Type: "Monster", Level: 18}},
		Skills: map[datapack.SkillRef]datapack.Skill{{ID: skillSummonKai, Level: 1}: {
			Type: "SUMMON", Target: "SELF", NPCID: kaiNPC, MPInitialConsume: 14, MPConsume: 56,
			ItemConsumeID: crystalC, ItemConsumeCount: 1, ItemConsumeIDOT: crystalC, ItemConsumeCountOT: 1, ItemConsumeSteps: 14,
			SummonLifetime: 1200 * time.Second,
		}},
	}, botclient.SupplyConfig{})
	tm := r.tm
	build := r.build
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: r.stand.Action})
	r.c = combat.New(combat.Deps{World: w, Persona: persona, Travel: tm, Build: build, Walker: wk, Stand: r.stand})
	r.p = pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: &botclient.BrainConfig{Travel: tm}, Combat: r.c, Walker: wk})
	r.rebuild()
	return r
}

func (r *rig) build() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit}} }

// withServitor gives the farming a real servitor over the rig's combat, as
// the kernel builds it.
func (r *rig) withServitor() {
	r.s = servitor.New(servitor.Deps{World: r.w, Persona: r.persona, Travel: r.tm, Build: r.build, Combat: r.c})
	r.rebuild()
}

// withDeath gives the farming a real death, which the test then has the bot
// die in (diesTo).
func (r *rig) withDeath() {
	r.d = death.New(death.Deps{
		World: r.w, Persona: r.persona, Cfg: &botclient.BrainConfig{}, Build: r.build,
		Decision: func() string { return "farm" }, Stand: r.stand, Combat: r.c,
	})
	r.d.Settled()
	r.rebuild()
}

// rebuild makes the Farming again from the rig's fields, before the test's
// first decision.
func (r *rig) rebuild() {
	r.f = New(Deps{
		World: r.w, Persona: r.persona, Place: r.place, Stand: r.stand, Combat: r.c, Pvp: r.p, Servitor: r.s, Death: r.d,
		Hooks: Hooks{Gathering: func(time.Time) bool { return r.gathering }},
	})
}

// hit has monster id hit the bot at now.
func (r *rig) hit(id int32, now time.Time) {
	r.t.Helper()
	r.w.Apply(botclient.Attack{AttackerID: id, Pos: r.w.Objects[id].Position(now), Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, now)
}

// outsiderFights has another player swing at monster id at now.
func (r *rig) outsiderFights(id int32, now time.Time) {
	r.t.Helper()
	r.w.Apply(botclient.Attack{AttackerID: pcID, Hits: []botclient.AttackHit{{TargetID: id}}}, now)
}

// diesTo has monster id hit the bot at now, kill it and revive it a second
// later: the death the repeated-death breaker records.
func (r *rig) diesTo(id int32, now time.Time) {
	r.t.Helper()
	r.hit(id, now)
	e := botclient.Die{ObjectID: selfID}
	r.d.Record(e, now)
	r.w.Apply(e, now)
	r.w.Apply(botclient.Revive{ObjectID: selfID}, now.Add(time.Second))
}
