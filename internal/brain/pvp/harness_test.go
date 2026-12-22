package pvp

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID   = int32(0x10000001)
	foeID    = int32(0x10000002)
	thirdID  = int32(0x10000003)
	summonID = int32(0x20000004)
	mobID    = int32(0x20000001)
	foeName  = "foe"

	// The skills of the tests' datapack: a nuke, a wide area damage skill, a
	// heal and a long heal, an aura skill and a self buff.
	windStrike = int32(1177)
	wildSweep  = int32(48)
	healSkill  = int32(1011)
	longHeal   = int32(1217)
	deflect    = int32(112)
	// stunSkill lands a stun for 9 s, rootSkill a root for 10 s that kites,
	// dotSkill a poison ticking five times, 3 s apart, and sealSkill is an
	// offensive aura skill.
	stunSkill = int32(100)
	rootSkill = int32(1100)
	dotSkill  = int32(1200)
	sealSkill = int32(1300)
	// slamSkill is a stun the server follows with a swing (NextActionAttack).
	slamSkill = int32(1400)

	bowItem  = int32(14)
	arrow    = int32(17)
	poleItem = int32(9201)
	rhand    = int32(0x0080)
	lrhand   = int32(0x4000)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("pvp: a test sets no timer") }

// rig is a pvp as the kernel builds it: a world at t0 with the bot at the
// origin, the combat it is the fight rule of (set the way feature_pvp.go sets
// it), the walker, and the persona the test edits.
type rig struct {
	t       testing.TB
	w       *botclient.World
	c       *combat.Combat
	p       *Pvp
	cfg     *botclient.BrainConfig
	persona *botclient.Persona
}

// zones are the zones of the tests' travel map, and the skills and class
// templates a test adds to its datapack.
type zones struct {
	arenas  []datapack.Zone
	skills  map[datapack.SkillRef]datapack.Skill
	classes map[int32]datapack.Class
	// peace, towns, derby (Derby tracks) and sieges are the duel ground's forbidden zones (ground_test.go),
	// npcs the NPC templates (an aggro range) and etc the weights of etc items.
	peace, towns, derby, sieges []datapack.Zone
	npcs                        map[int32]datapack.NPC
	etc                         map[int32]datapack.EtcItem
}

// box is a cuboid arena from (x0, y0) to (x1, y1) between heights -1000 and
// 1000.
func box(x0, x1, y0, y1 int) datapack.Zone {
	f, err := zone.NewCuboid(x0, x1, y0, y1, -1000, 1000)
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		panic(err)
	}
	return z
}

// travelMap is a travel map of the skills the tests cast, a bow with its
// arrows, a pole and the arenas in z.
func travelMap(z zones) *botclient.TravelMap {
	skills := map[datapack.SkillRef]datapack.Skill{
		{ID: windStrike, Level: 1}: {ID: windStrike, CastRange: 600, Magic: true, Target: "ONE", Offensive: true, Type: "MDAM"},
		{ID: wildSweep, Level: 1}:  {ID: wildSweep, CastRange: 40, Target: "AREA", Type: "PDAM", Offensive: true, Radius: 150},
		{ID: healSkill, Level: 1}:  {ID: healSkill, CastRange: 600, Target: "ONE", Type: "HEAL", HitTime: 1500 * time.Millisecond},
		{ID: longHeal, Level: 1}:   {ID: longHeal, CastRange: 600, Target: "ONE", Type: "HEAL", HitTime: 5 * time.Second},
		{ID: deflect, Level: 1}:    {ID: deflect, CastRange: -1, Target: "SELF", Type: "BUFF"},
		{ID: stunSkill, Level: 1}:  {ID: stunSkill, CastRange: 40, Target: "ONE", Type: "STUN", Effects: []datapack.Effect{{Name: "Stun", Time: 9, Count: 1}}},
		{ID: rootSkill, Level: 1}:  {ID: rootSkill, CastRange: 600, Target: "ONE", Type: "ROOT", Effects: []datapack.Effect{{Name: "Root", Time: 10, Count: 1}}},
		{ID: dotSkill, Level: 1}:   {ID: dotSkill, CastRange: 600, Target: "ONE", Type: "DOT", Effects: []datapack.Effect{{Name: "DamOverTime", Time: 3, Count: 5}}},
		{ID: sealSkill, Level: 1}:  {ID: sealSkill, CastRange: 0, Target: "AURA", Type: "DEBUFF", Offensive: true},
		{ID: slamSkill, Level: 1}:  {ID: slamSkill, CastRange: 40, Target: "ONE", Type: "STUN", Offensive: true, NextActionAttack: true},
	}
	for ref, sk := range z.skills {
		skills[ref] = sk
	}
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		Zones:   datapack.Zones{Arenas: z.arenas, Peace: z.peace, Towns: z.towns, DerbyTracks: z.derby, Sieges: z.sieges},
		Classes: z.classes, NPCs: z.npcs, EtcItems: z.etc,
		Items: map[int32]datapack.Item{
			bowItem:  {Type: "Weapon", Kind: "BOW", BodyPart: "lrhand", Price: 100},
			arrow:    {Type: "EtcItem", Kind: "ARROW"},
			poleItem: {Type: "Weapon", Kind: "POLE", BodyPart: "rhand", Price: 100},
		},
		Skills: skills,
	}, botclient.SupplyConfig{})
}

// newRig is the PvP world model of a bot with persona policy, on a travel map
// with the arenas z, standing at the origin.
func newRig(t testing.TB, policy botclient.PvPPolicy, z zones, hooks Hooks) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 40, 10
	w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{
		{ID: windStrike, Level: 1}, {ID: wildSweep, Level: 1}, {ID: healSkill, Level: 1}, {ID: longHeal, Level: 1}, {ID: deflect, Level: 1}, {ID: slamSkill, Level: 1},
	}}, t0)
	persona := &botclient.Persona{BlacklistFor: time.Minute, PvP: policy}
	cfg := &botclient.BrainConfig{Travel: travelMap(z), PvPReactMin: 200 * time.Millisecond, PvPReactMax: 600 * time.Millisecond}
	cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	stand := &kit.SitStand{}
	walker := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: stand.Action})
	c := combat.New(combat.Deps{
		World: w, Persona: persona, Travel: cfg.Travel, Markers: cfg.Markers(),
		Build:  func() facts.Build { return facts.Build{} },
		Walker: walker, Stand: stand, Rand: rand.New(rand.NewPCG(1, 2)),
	})
	p := New(Deps{World: w, Persona: persona, Cfg: cfg, Combat: c, Walker: walker, Rand: rand.New(rand.NewPCG(3, 4)), Hooks: hooks})
	c.Hooks().Fight = p.Fight
	c.Hooks().StandIn = p.StandIn
	c.Hooks().Archetype = p.Archetype
	return &rig{t: t, w: w, c: c, p: p, cfg: cfg, persona: persona}
}

// feed applies ev to the world and keeps it in the pvp, as the kernel does,
// and returns when the PvP reaction is due.
func (r *rig) feed(ev botclient.Event, now time.Time) time.Time {
	r.t.Helper()
	r.w.Apply(ev, now)
	return r.p.Keep(ev, now)
}

// player puts a player id named name at pos with the flag and karma, at t0.
func (r *rig) player(id int32, name string, pos Point, flag, karma int32) {
	r.t.Helper()
	r.feed(botclient.CharInfo{ObjectID: id, Name: name, Pos: pos, RunSpeed: 100, Running: true, PvPFlag: flag, Karma: karma, CollisionRadius: 9}, t0)
}

// mob puts an attackable monster in sight at pos.
func (r *rig) mob(id int32, pos Point) {
	r.t.Helper()
	r.feed(botclient.NPCInfo{ObjectID: id, NPCID: 20001, Attackable: true, Pos: pos, CollisionRadius: 9}, t0)
}

// summon puts a summon of the player called owner in sight at pos.
func (r *rig) summon(id int32, owner string, pos Point, flag, karma int32) {
	r.t.Helper()
	r.feed(botclient.NPCInfo{ObjectID: id, NPCID: 12077, Summon: true, Attackable: true, Title: owner, Pos: pos, CollisionRadius: 9}, t0)
	r.feed(botclient.RelationChanged{ObjectID: id, PvPFlag: uint8(flag), Karma: karma}, t0)
}

// hit is player or summon id hitting the bot at now.
func (r *rig) hit(id int32, now time.Time) {
	r.t.Helper()
	r.feed(botclient.Attack{AttackerID: id, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, now)
}

// kind is the rule that lets the bot fight id at now.
func (r *rig) kind(id int32, now time.Time) FightKind {
	r.t.Helper()
	o := r.w.Object(id)
	if o == nil {
		r.t.Fatalf("object %d is not in sight", id)
	}
	return r.p.Kind(id, o, now)
}

// wield puts the item on the bot, as the server's InventoryUpdate does.
func (r *rig) wield(object, template, bodySlot int32) {
	if r.w.Inventory.Items == nil {
		r.w.Inventory.Items = make(map[int32]botclient.Item)
	}
	r.w.Inventory.Items[object] = botclient.Item{ObjectID: object, TemplateID: template, Count: 1, Equipped: true, BodySlot: bodySlot}
}
