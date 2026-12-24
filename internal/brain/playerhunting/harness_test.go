package playerhunting

import (
	"bytes"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID  = int32(0x10000001)
	foeID   = int32(0x10000002)
	foeName = "foe"
	mobID   = int32(0x20000001)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("playerhunting: a test sets no timer")
}

// box is a cuboid zone from (x0, y0) to (x1, y1) between heights -1000 and 1000.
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

// rig is the player hunting as the kernel builds it: a world at t0 with the bot
// at the origin, the combat and pvp it plays, and the persona the test edits.
type rig struct {
	t       testing.TB
	w       *botclient.World
	c       *combat.Combat
	p       *pvp.Pvp
	h       *PlayerHunting
	persona *botclient.Persona
	cfg     *botclient.BrainConfig
}

// newRig is the player hunting of a bot of the PvP policy, on a travel map of the
// zones z and the NPCs npcs.
func newRig(t testing.TB, policy botclient.PvPPolicy, z datapack.Zones, npcs map[int32]datapack.NPC) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 40, 10
	persona := &botclient.Persona{BlacklistFor: time.Minute, PvP: policy}
	tm := botclient.NewTravelMap(&datapack.Datapack{Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}, Zones: z, NPCs: npcs}, botclient.SupplyConfig{})
	cfg := &botclient.BrainConfig{Travel: tm, PvPReactMin: 200 * time.Millisecond, PvPReactMax: 600 * time.Millisecond}
	cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	stand := &kit.SitStand{}
	walker := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: stand.Action})
	c := combat.New(combat.Deps{
		World: w, Persona: persona, Travel: tm, Markers: cfg.Markers(),
		Build:  func() facts.Build { return facts.Build{} },
		Walker: walker, Stand: stand, Rand: rand.New(rand.NewPCG(1, 2)),
	})
	p := pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: cfg, Combat: c, Walker: walker, Rand: rand.New(rand.NewPCG(3, 4))})
	p.Wire()
	c.Hooks().Fight = p.Fight
	c.Hooks().StandIn = p.StandIn
	h := New(Deps{
		World: w, Persona: persona, Cfg: cfg, Pvp: p, Combat: c, Rand: rand.New(rand.NewPCG(5, 6)),
		Build: func() facts.Build { return facts.Build{} }, Stand: stand,
	})
	ph := p.Hooks()
	ph.DuelRefused, ph.UnableToDuel, ph.WhisperDropped = h.DuelRefused, h.UnableToDuel, h.WhisperDropped
	return &rig{t: t, w: w, c: c, p: p, h: h, persona: persona, cfg: cfg}
}

// feed applies ev to the world and keeps it in the pvp, as the kernel does.
func (r *rig) feed(ev botclient.Event, now time.Time) {
	r.t.Helper()
	r.w.Apply(ev, now)
	r.p.Keep(ev, now)
}

// player puts a player id named name at pos at t0.
func (r *rig) player(id int32, name string, pos botclient.Point) {
	r.t.Helper()
	r.feed(botclient.CharInfo{ObjectID: id, Name: name, Pos: pos, RunSpeed: 100, Running: true, CollisionRadius: 9}, t0)
}

// whisper has the player name whisper the bot a duel at t0 and returns the time
// its reaction is due.
func (r *rig) whisper(name string) time.Time {
	r.t.Helper()
	var tell botclient.Tell
	tell.SetName(name)
	r.h.HeardDuel(tell, t0)
	return r.h.find.whisper.due
}

// isStart reports whether a is the RequestDuelStart of name, a party duel's when
// party.
func isStart(a botclient.Action, name string, party bool) bool {
	return a.Kind() == botclient.ActDuelStart && a.Yes() == party && bytes.Equal(a.Payload(), botwire.EncodeRequestDuelStart(name, party))
}

// isAnswer reports whether a is the RequestDuelAnswerStart of the party kind, with
// yes.
func isAnswer(a botclient.Action, party, yes bool) bool {
	return a.Kind() == botclient.ActDuelAnswer && a.Yes() == yes && bytes.Equal(a.Payload(), botwire.EncodeRequestDuelAnswerStart(party, yes))
}
