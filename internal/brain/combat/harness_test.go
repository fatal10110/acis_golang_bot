package combat

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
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
	selfID = int32(0x10000001)
	mobID  = int32(0x20000001)
	mob2ID = int32(0x20000002)
	// windStrike is a nuke of cast range 600 in the tests' datapack.
	windStrike = int32(1177)
	// shortNuke is a nuke of cast range 400, the common reach of a skill the map lacks.
	shortNuke = int32(1004)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("combat: a test sets no timer") }

// rig is a combat as the kernel builds it: a world at t0 with the bot at pos,
// a walker on n (nil for no geodata), the one sit/stand toggle, and the
// build fact the test sets.
type rig struct {
	t      testing.TB
	w      *botclient.World
	walker *walk.Walker
	stand  *kit.SitStand
	c      *Combat
	build  facts.Build
	p      *botclient.Persona
}

// newRig is a combat on n with the persona p (nil: the zero persona, a minute
// of blacklist) and the travel map travel (nil for none), the bot standing at
// pos with full HP and MP.
func newRig(t testing.TB, n *botclient.Nav, pos Point, p *botclient.Persona, travel *botclient.TravelMap, hooks Hooks) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 40, 10
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: pos, Fast: true}, t0)
	if n != nil {
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
	}
	if p == nil {
		p = &botclient.Persona{BlacklistFor: time.Minute}
	}
	r := &rig{t: t, w: w, stand: &kit.SitStand{}, p: p}
	r.walker = walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Stand: r.stand.Action})
	r.c = New(Deps{
		World: w, Persona: p, Travel: travel, Build: func() facts.Build { return r.build },
		Walker: r.walker, Stand: r.stand, Hooks: hooks, Rand: rand.New(rand.NewPCG(1, 2)),
	})
	return r
}

// mob puts an attackable monster in sight at pos.
func (r *rig) mob(id int32, pos Point) {
	r.w.Apply(botclient.NPCInfo{ObjectID: id, NPCID: 20001, Attackable: true, Pos: pos}, t0)
	r.w.Objects[id].HP, r.w.Objects[id].MaxHP = 50, 50
}

// know gives the bot the skills at level 1.
func (r *rig) know(skills ...int32) {
	known := make([]botclient.KnownSkill, len(skills))
	for i, id := range skills {
		known[i] = botclient.KnownSkill{ID: id, Level: 1}
	}
	r.w.Apply(botclient.SkillList{Skills: known}, t0)
}

// send is a frame going out at now: the walker is told first as the kernel's
// sent list orders it (and the toggle's window opens there), then the hooks
// combat supplies.
func (r *rig) send(a Action, now time.Time) {
	r.t.Helper()
	r.walker.Sent(a, now)
	if a.Kind() == botclient.ActSitStand {
		r.stand.Sent(now)
	}
	switch a.Kind() {
	case botclient.ActAttack:
		r.c.AttackSent(a, now)
	case botclient.ActCast:
		r.c.CastSent(a, now)
	case botclient.ActMove, botclient.ActSitStand:
		r.c.MoveSent(a, now)
	case botclient.ActUseItem:
		r.c.ItemSent(a, now)
	}
}

// travelMap is a travel map over a small datapack: a nuke of cast range 600,
// a touch-range skill, a no-approach skill, and a skill that consumes a
// reagent.
func travelMap() *botclient.TravelMap {
	return botclient.NewTravelMap(testDatapack(), botclient.SupplyConfig{})
}

const (
	// touchSkill is a skill that must touch its target (cast range 0), plainSkill
	// one cast with no approach (a negative cast range), costlySkill one that
	// consumes a reagent, crystal the reagent.
	touchSkill  = int32(1001)
	plainSkill  = int32(1002)
	costlySkill = int32(1003)
	crystal     = int32(1458)
	// chargedSkill is a skill that charges up to 7 force charges.
	chargedSkill = int32(1005)
)

func testDatapack() *datapack.Datapack {
	return &datapack.Datapack{
		Restarts:  &restart.Table{},
		Spawnlist: &datapack.Spawnlist{},
		NPCs:      map[int32]datapack.NPC{20001: {Type: "Monster", Level: 10}, 20002: {Type: "Monster", Level: 10, Undead: true}},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: windStrike, Level: 1}:   {ID: windStrike, CastRange: 600, Magic: true, Target: "ONE", MPConsume: 10},
			{ID: shortNuke, Level: 1}:    {ID: shortNuke, CastRange: 400, Magic: true, Target: "ONE"},
			{ID: touchSkill, Level: 1}:   {ID: touchSkill, CastRange: 0, Target: "ONE"},
			{ID: chargedSkill, Level: 1}: {ID: chargedSkill, CastRange: 400, Target: "ONE", MaxCharges: 7},
			{ID: plainSkill, Level: 1}:   {ID: plainSkill, CastRange: -1, Target: "SELF"},
			{ID: costlySkill, Level: 1}: {
				ID: costlySkill, CastRange: 400, Target: "ONE",
				ItemConsumeID: crystal, ItemConsumeCount: 2,
			},
		},
	}
}
