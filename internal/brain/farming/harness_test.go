package farming

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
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
	f       *Farming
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
	tm := botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}}, botclient.SupplyConfig{})
	build := func() facts.Build { return facts.Build{} }
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: r.stand.Action})
	r.c = combat.New(combat.Deps{World: w, Persona: persona, Travel: tm, Build: build, Walker: wk, Stand: r.stand})
	r.p = pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: &botclient.BrainConfig{Travel: tm}, Combat: r.c, Walker: wk})
	r.rebuild()
	return r
}

// rebuild makes the Farming again from the rig's fields, before the test's
// first decision.
func (r *rig) rebuild() {
	r.f = New(Deps{
		World: r.w, Persona: r.persona, Place: r.place, Stand: r.stand, Combat: r.c, Pvp: r.p,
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
