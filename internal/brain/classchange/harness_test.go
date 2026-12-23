package classchange

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

type Point = botclient.Point

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The classes the tests play (data/xml/classes) and the master's object.
const (
	selfID        = int32(0x10000001)
	masterObj     = int32(0x20000050)
	classFighter  = int32(0)
	classMystic   = int32(10)
	classCleric   = int32(15)
	classBishop   = int32(16)
	classCardinal = int32(97)
)

// fakeClock is a botclient.Clock that never fires: a visit sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("classchange: a visit sets no timer")
}

// rig is a ClassChange on a bot standing at the world's origin with no
// navigation: every straight line is open. changed counts the derived events
// the package asked the kernel to emit.
type rig struct {
	t       testing.TB
	world   *botclient.World
	c       *ClassChange
	persona *botclient.Persona
	changed []time.Time
}

// newRig is a bot of class and level whose build takes the classes of
// professions, the master in sight 100 away.
func newRig(t testing.TB, class, level int32, professions map[int32]int32) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", ClassID: class, BaseClass: class, Level: level, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: masterObj, NPCID: botclient.ClassMaster, Pos: Point{X: 100}}, t0)
	r := &rig{t: t, world: w, persona: &botclient.Persona{}}
	r.persona.ClassChange = botclient.ClassChangePolicy{Masters: []int32{botclient.ClassMaster}, Reach: 3000, RetryAfter: 10 * time.Minute}
	cfg := &botclient.BrainConfig{}
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	build := facts.Build{}
	build.Race.Professions = professions
	r.c = New(Deps{
		World: w, Persona: r.persona, Build: func() facts.Build { return build },
		Visitor:  errand.NewVisitor(errand.Config{World: w, Walker: wk, Cfg: cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(w, nil, nil),
		Changed:  func(now time.Time) { r.changed = append(r.changed, now) },
	})
	return r
}

// rule is one decision at now, the frame it wrote told to the errand as the
// kernel's send does.
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.c.Rule(now)
	if ok && a.Kind() != botclient.ActHold && a.Kind() != 0 {
		r.c.Sent(a, now)
	}
	return a, ok
}

// atPage is a rig whose bot clicked the master and talked to it: its page is
// awaited. It returns the time of the last frame. prep runs on the rig before
// the first decision.
func atPage(t testing.TB, class, level int32, professions map[int32]int32, prep ...func(*rig)) (*rig, time.Time) {
	t.Helper()
	r := newRig(t, class, level, professions)
	for _, f := range prep {
		f(r)
	}
	if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActSelect {
		t.Fatalf("first frame = %v %v, want a selection of the master", a.Kind(), ok)
	}
	r.world.Apply(botclient.MyTargetSelected{ObjectID: masterObj}, t0)
	if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("second frame = %v %v, want a talk to the master", a.Kind(), ok)
	}
	return r, t0
}

// link is the master's link cmd.
func link(cmd string) string { return "npc_" + strconv.Itoa(int(masterObj)) + "_" + cmd }

// page is the master's page with the links cmds, applied to the world and to
// the errand as the kernel's handlers do.
func (r *rig) page(now time.Time, cmds ...string) {
	r.t.Helper()
	html := `<html><body>Class Manager:<br>`
	for _, c := range cmds {
		html += `<a action="bypass -h ` + link(c) + `">link</a><br>`
	}
	ev := botclient.NpcHtmlMessage{ObjectID: masterObj, HTML: html + `</body></html>`}
	r.world.Apply(ev, now)
	r.c.Page(ev, now)
}
