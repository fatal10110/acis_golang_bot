package training

import (
	"bytes"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The classes, skills and the trainer the tests play (data/xml/classes,
// data/xml/npcs).
const (
	selfID     = int32(0x10000001)
	trainerObj = int32(0x20000010)
	trainerNPC = int32(30022)
	classMyst  = int32(10)
	skillHeal  = int32(1011)
	skillMight = int32(1068)
	healBook   = int32(1156)
)

// fakeClock is a botclient.Clock that never fires: a visit sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("training: a visit sets no timer")
}

// rig is a Training for a level 15 human mystic with sp SP whose kit wants
// Heal and Might, the trainer in sight 100 away, on a world with no navigation:
// every straight line is open.
type rig struct {
	t     testing.TB
	world *botclient.World
	tr    *Training
	build facts.Build
	held  bool
	// following is the orders' follow answer; log holds the errand's give-up
	// lines and the visit's own.
	following bool
	log       bytes.Buffer
	cfg       *botclient.BrainConfig
	persona   *botclient.Persona
	wk        *walk.Walker
	// trip is the hop's gatekeeper trip, nil without one.
	trip *trip.Trip
}

func newRig(t testing.TB, sp int32) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", ClassID: classMyst, BaseClass: classMyst, Level: 15, SP: sp, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: trainerObj, NPCID: trainerNPC, Pos: botclient.Point{X: 100}}, t0)
	r := &rig{t: t, world: w}
	r.build.Kit.Skills = []int32{skillHeal, skillMight}
	r.build.Kit.Trainers = []int32{trainerNPC}
	r.persona = &botclient.Persona{TrainerReach: 8000}
	r.cfg = &botclient.BrainConfig{}
	r.rebuild(nil, nil)
	return r
}

// rebuild builds the Training over the rig's world: the walker on navigation n
// (nil for none) and the trip and spots below it, which mk builds over the
// walker (nil for none: no hop).
func (r *rig) rebuild(n *botclient.Nav, mk func(wk *walk.Walker) (*trip.Trip, *spots.Spots)) {
	r.wk = walk.New(r.world, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{})
	var tp *trip.Trip
	var sp *spots.Spots
	if mk != nil {
		tp, sp = mk(r.wk)
	}
	r.trip = tp
	log := slog.New(slog.NewTextHandler(&r.log, nil))
	r.tr = New(Deps{
		World: r.world, Persona: r.persona, Cfg: r.cfg, Build: func() facts.Build { return r.build },
		Visitor:  errand.NewVisitor(errand.Config{World: r.world, Walker: r.wk, Cfg: r.cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(r.world, log, nil), Walker: r.wk, Trip: tp, Spots: sp,
		Following: func() bool { return r.following }, Log: log,
	})
	r.tr.Hooks().Held = func() bool { return r.held }
}

// rule is one decision at now, the frame it wrote told to the errand as the
// kernel's send does.
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.tr.Rule(now)
	if ok && a.Kind() != botclient.ActHold && a.Kind() != 0 {
		r.tr.Sent(a, now)
	}
	return a, ok
}

// want is a decision at now that must send a frame of kind.
func (r *rig) want(now time.Time, kind botclient.ActionKind) Action {
	r.t.Helper()
	a, ok := r.rule(now)
	if !ok || a.Kind() != kind {
		r.t.Fatalf("at %v: frame = %v %v, want kind %v", now.Sub(t0), a.Kind(), ok, kind)
	}
	return a
}

// none is a decision at now that must send nothing and leave the rule to the
// ones below it.
func (r *rig) none(now time.Time) {
	r.t.Helper()
	if a, ok := r.rule(now); ok {
		r.t.Fatalf("at %v: frame = %v, want none", now.Sub(t0), a.Kind())
	}
}

// event applies ev to the world and to the errand, as the kernel's handlers do.
func (r *rig) event(ev botclient.Event, now time.Time) {
	r.world.Apply(ev, now)
	r.tr.Event(ev, now)
}

// page is the trainer's first page as the server sends it (data/html/trainer).
func (r *rig) page(now time.Time) {
	html := `<html><body>Trainer:<br><a action="bypass -h npc_` + strconv.Itoa(int(trainerObj)) + `_SkillList">Learn</a></body></html>`
	r.event(botclient.NpcHtmlMessage{ObjectID: trainerObj, HTML: html}, now)
}

// atList is a rig whose visit got to the trainer's list of skills; it returns
// the time of the last frame.
func atList(t testing.TB, sp int32, skills ...botclient.AcquirableSkill) (*rig, time.Time) {
	t.Helper()
	r := newRig(t, sp)
	r.want(t0, botclient.ActSelect)
	r.world.Apply(botclient.MyTargetSelected{ObjectID: trainerObj}, t0)
	r.want(t0, botclient.ActTalk)
	r.page(t0)
	a := r.want(t0, botclient.ActBypass)
	if a.Object() != trainerObj {
		t.Fatalf("link on object %d, want the trainer", a.Object())
	}
	r.event(botclient.AcquireSkillList{Skills: skills}, t0)
	return r, t0
}

func infoReq(id, level int32) []byte {
	return botwire.EncodeSkillRequest(opcode.GameClientRequestAcquireSkillInfo, id, level, acquireSkillUsual)
}

func learnReq(id, level int32) []byte {
	return botwire.EncodeSkillRequest(opcode.GameClientRequestAcquireSkill, id, level, acquireSkillUsual)
}
