package partypvp

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

// The party of the tests: the leader (a GM), the bot and its mates, and the three
// enemies: a Human Fighter, a Human Mystic and a Cleric (the healer prior).
const (
	selfID   = int32(0x10000001)
	leaderID = int32(0x10000010)
	knID     = int32(0x30000003)
	clID     = int32(0x30000004)
	foe1     = int32(0x20000005)
	foe2     = int32(0x20000006)

	sleepSkill  = int32(9202) // a magic sleep, hit 4000
	nukeSkill   = int32(9203)
	battleHeal  = int32(1015)
	deflectSkil = int32(112)
)

// Where the party stands: the bot at the origin, the leader behind it, the foes in front.
var (
	leaderPos = Point{Y: -200}
	foe1Pos   = Point{Y: 300}
	foe2Pos   = Point{X: 300, Y: 300}
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("partypvp: a test sets no timer") }

// rig is the party PvP as the kernel builds it: the bot of class in the leader's
// party, the combat and pvp it plays through wired the way feature_partypvp.go wires
// them, the persona and the kit the test edits, and the enemies in sight.
type rig struct {
	t       testing.TB
	w       *botclient.World
	c       *combat.Combat
	p       *pvp.Pvp
	pp      *PartyPvP
	persona *botclient.Persona
	build   facts.Build
}

// travelMap is a travel map of the skills the tests cast.
func travelMap() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: sleepSkill, Level: 1}:  {ID: sleepSkill, CastRange: 600, Type: "SLEEP", Target: "ONE", Magic: true, Offensive: true, HitTime: 4 * time.Second, Effects: []datapack.Effect{{Name: "Sleep", Time: 30}}},
			{ID: nukeSkill, Level: 1}:   {ID: nukeSkill, CastRange: 600, Type: "MDAM", Target: "ONE", Magic: true, Offensive: true, HitTime: time.Second, Power: 1},
			{ID: battleHeal, Level: 1}:  {ID: battleHeal, CastRange: 600, Type: "HEAL", Target: "ONE", Magic: true, HitTime: time.Second, Power: 100},
			{ID: deflectSkil, Level: 1}: {ID: deflectSkil, CastRange: -1, Type: "BUFF", Target: "SELF", HitTime: time.Second},
		},
	}, botclient.SupplyConfig{})
}

// newRig is a level 30 bot of class with kit as its build, in the leader's party of
// the leader and the KN, with the two enemies in sight, all flagged. Its persona
// fights flagged players.
func newRig(t testing.TB, class int32, k botclient.ClassKit) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 30, class
	var known []botclient.KnownSkill
	for _, st := range append(append([]botclient.Step{}, k.Rotation...), k.PvP...) {
		known = append(known, botclient.KnownSkill{ID: st.Skill, Level: 1})
	}
	for _, h := range k.Heals {
		known = append(known, botclient.KnownSkill{ID: h.Skill, Level: 1})
	}
	w.Apply(botclient.SkillList{Skills: known}, t0)
	persona := &botclient.Persona{BlacklistFor: time.Minute, PvP: botclient.PvPPolicy{FightFlagged: true, SupportFlagged: true}}
	cfg := &botclient.BrainConfig{Travel: travelMap(), PvPReactMin: 200 * time.Millisecond, PvPReactMax: 600 * time.Millisecond}
	cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	r := &rig{t: t, w: w, persona: persona}
	r.build.Kit = k
	stand := &kit.SitStand{}
	walker := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: stand.Action})
	r.c = combat.New(combat.Deps{
		World: w, Persona: persona, Travel: cfg.Travel, Markers: cfg.Markers(),
		Build:  func() facts.Build { return r.build },
		Walker: walker, Stand: stand, Rand: rand.New(rand.NewPCG(1, 2)),
	})
	r.p = pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: cfg, Combat: r.c, Walker: walker, Rand: rand.New(rand.NewPCG(3, 4)), Build: func() facts.Build { return r.build }})
	r.pp = New(Deps{
		World: w, Cfg: cfg, Build: func() facts.Build { return r.build },
		Combat: r.c, Pvp: r.p, Walker: walker, Stand: stand,
	})
	h := r.c.Hooks()
	h.Fight, h.StandIn, h.Archetype = r.p.Fight, r.p.StandIn, r.p.Archetype
	h.PartyFoes, h.SelfHealer, h.Peels = r.pp, r.pp.SelfHealer, r.pp.Peels
	ph := r.p.Hooks()
	ph.PartyStrike, ph.HealSeen, ph.PartyFight, ph.PartySleep, ph.Sleeps = r.pp.Strike, r.pp.HealSeen, r.pp.PartyFight, r.pp.PartySleep, r.pp.Sleeps
	ph.Forget, ph.ForgetPet, ph.ForgetAll = r.pp.Forget, r.pp.ForgetPet, r.pp.ForgetAll
	r.feed(botclient.CharInfo{ObjectID: leaderID, Name: "GM", ClassID: 88, Pos: leaderPos}, t0)
	r.feed(botclient.CharInfo{ObjectID: knID, Name: "kn", ClassID: 4, Pos: Point{X: 100}}, t0)
	r.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{row(leaderID, "GM", 88, 100), row(knID, "kn", 4, 100)}}, t0)
	r.feed(botclient.CharInfo{ObjectID: foe1, Name: "foe1", ClassID: 0, Pos: foe1Pos, PvPFlag: 1}, t0)
	r.feed(botclient.CharInfo{ObjectID: foe2, Name: "foe2", ClassID: 10, Pos: foe2Pos, PvPFlag: 1}, t0)
	return r
}

// row is a party window row: id named name of class at hp of 100.
func row(id int32, name string, class, hp int32) botclient.PartyMember {
	return botclient.PartyMember{ObjectID: id, Name: name, HP: hp, MaxHP: 100, ClassID: class}
}

// feed applies ev to the world and keeps it in the pvp, as the kernel does.
func (r *rig) feed(ev botclient.Event, now time.Time) {
	r.t.Helper()
	r.w.Apply(ev, now)
	r.p.Keep(ev, now)
}

// hit is attacker's hit on target at now.
func (r *rig) hit(attacker, target int32, now time.Time) {
	r.t.Helper()
	r.feed(botclient.Attack{AttackerID: attacker, Hits: []botclient.AttackHit{{TargetID: target, Damage: 10}}}, now)
}

// withNav gives the rig's healer a walker over n and the configuration that says
// there is navigation, as the home bots always have.
func (r *rig) withNav(n *botclient.Nav) {
	r.t.Helper()
	r.pp.d.Cfg.Nav = n
	r.pp.d.Walker = walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Stand: r.pp.d.Stand.Action})
}

// place puts the bot at self, the leader at lead and the two foes at a and b, at now.
func (r *rig) place(self, lead, a, b Point, now time.Time) {
	r.t.Helper()
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: self}, now)
	r.feed(botclient.CharInfo{ObjectID: leaderID, Name: "GM", ClassID: 88, Pos: lead}, now)
	r.feed(botclient.CharInfo{ObjectID: foe1, Name: "foe1", ClassID: 0, Pos: a, PvPFlag: 1}, now)
	r.feed(botclient.CharInfo{ObjectID: foe2, Name: "foe2", ClassID: 10, Pos: b, PvPFlag: 1}, now)
}
