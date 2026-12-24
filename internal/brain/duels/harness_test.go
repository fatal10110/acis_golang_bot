package duels

import (
	"bytes"
	"math/rand/v2"
	"testing"
	"time"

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
	foeB    = int32(0x10000003)
	mateID  = int32(0x10000004)
	foeName = "foe"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("duels: a test sets no timer") }

// rig is the duels as the kernel builds them: a world at t0 with the bot at the
// origin, the combat and pvp it plays, wired the way the entries wire them, and
// a persona that takes duels.
type rig struct {
	t     testing.TB
	w     *botclient.World
	c     *combat.Combat
	p     *pvp.Pvp
	d     *Duels
	stand *kit.SitStand
}

// newRig is the duels of a bot whose persona names the feature and takes duels
// when takes is set.
func newRig(t testing.TB, takes bool) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 40, 10
	persona := &botclient.Persona{BlacklistFor: time.Minute, Features: 1 << botclient.FeatureDuels}
	persona.PvP.Duels = takes
	tm := botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}}, botclient.SupplyConfig{})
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
	c.Hooks().Fight = p.Fight
	c.Hooks().StandIn = p.StandIn
	d := New(Deps{World: w, Persona: persona, Cfg: cfg, Pvp: p, Combat: c, Stand: stand})
	p.Hooks().PartyDuelLive = d.PartyDuelLive
	return &rig{t: t, w: w, c: c, p: p, d: d, stand: stand}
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

// duelFighting plays a duel for one with foeID to its first window and returns
// the time its fight starts at the latest.
func (r *rig) duelFighting() time.Time {
	r.t.Helper()
	r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, t0)
	r.feed(botclient.ExDuelStart{}, at(5*time.Second))
	r.feed(botclient.ExDuelUpdateUserInfo{Name: foeName, ObjectID: foeID, HP: 100, MaxHP: 100}, at(6*time.Second))
	return at(7 * time.Second)
}

// partyFighting plays a party duel to its first windows, of the foes foeID and
// foeB, and returns the time the fight starts at the latest.
func (r *rig) partyFighting() time.Time {
	r.t.Helper()
	r.feed(botclient.SystemMessage{ID: botclient.MsgTransportedToDuelSite}, t0)
	r.feed(botclient.ExDuelStart{}, at(5*time.Second))
	r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: foeID, HP: 100, MaxHP: 100}, at(5*time.Second))
	r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: foeB, HP: 100, MaxHP: 100}, at(5*time.Second))
	return at(7 * time.Second)
}

// isAnswer reports whether a is the RequestDuelAnswerStart of a duel for one
// (party false) or a party duel, with yes.
func isAnswer(a botclient.Action, party, yes bool) bool {
	return a.Kind() == botclient.ActDuelAnswer && bytes.Equal(a.Payload(), botwire.EncodeRequestDuelAnswerStart(party, yes))
}
