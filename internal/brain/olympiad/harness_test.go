package olympiad

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// t0 is the fixed start of every test's clock, inside the window the persona
// opens (11:00 for six hours, UTC); no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID    = int32(0x10000001)
	foeID     = int32(0x10000030)
	managerID = int32(0x20000060)
	cardinal  = int32(97)
	bishop    = int32(16)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("olympiad: a visit sets no timer")
}

// rig is an Olympiad on a noble Cardinal standing at the world's origin with the
// manager in sight 100 away and no navigation: every straight line is open.
type rig struct {
	t       testing.TB
	w       *botclient.World
	o       *Olympiad
	persona *botclient.Persona
}

// newRig is a bot of class that plays Olympiad (noble, the mode on).
func newRig(t testing.TB, class int32, noble bool) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{
		ObjectID: selfID, Name: "bot7", ClassID: class, BaseClass: class, Level: 78, Noble: noble,
		RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100,
	}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: managerID, NPCID: 31688, Pos: botclient.Point{X: 100}}, t0)
	persona := botclient.DefaultPersona()
	persona.PvP.Olympiad = true
	persona.Olympiad.Zone, persona.Olympiad.Start, persona.Olympiad.Period = time.UTC, 11*time.Hour, 6*time.Hour
	r := &rig{t: t, w: w, persona: &persona}
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	r.o = New(Deps{
		World: w, Persona: r.persona,
		Visitor:  errand.NewVisitor(errand.Config{World: w, Walker: wk, Cfg: &botclient.BrainConfig{}, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(w, nil, nil), ClassChange: classchange.New(classchange.Deps{}),
	})
	return r
}

// entry is one decision of the rule "olympiad entry" at now, the frame it wrote told
// to the errand as the kernel's send does.
func (r *rig) entry(now time.Time) (botclient.Action, bool) {
	r.t.Helper()
	a, ok := r.o.EntryRule(now)
	if ok && a.Kind() != botclient.ActHold {
		r.o.Sent(a, now)
	}
	return a, ok
}

// feed applies ev to the world and the Olympiad as pvp's world model does, and
// returns the reaction time the Olympiad asks for.
func (r *rig) feed(ev botclient.Event, now time.Time) time.Time {
	r.t.Helper()
	r.w.Apply(ev, now)
	return r.o.Wake(ev, now)
}

// link is the manager's link cmd.
func link(cmd string) string { return "npc_" + strconv.Itoa(int(managerID)) + "_" + cmd }

// page is the manager's page with the links cmds, applied to the world and to the
// Olympiad as the kernel's handlers do.
func (r *rig) page(now time.Time, cmds ...string) {
	r.t.Helper()
	html := `<html><body>Grand Olympiad Manager:<br>`
	for _, c := range cmds {
		html += `<a action="bypass -h ` + link(c) + `">link</a><br>`
	}
	ev := botclient.NpcHtmlMessage{ObjectID: managerID, HTML: html + `</body></html>`}
	r.w.Apply(ev, now)
	r.o.Page(ev, now)
}

// atPage is a rig whose bot clicked the manager and talked to it: its page is
// awaited.
func atPage(t testing.TB, class int32) *rig {
	t.Helper()
	r := newRig(t, class, true)
	if a, ok := r.entry(t0); !ok || a.Kind() != botclient.ActSelect {
		t.Fatalf("first frame = %v %v, want a selection of the manager", a.Kind(), ok)
	}
	r.w.Apply(botclient.MyTargetSelected{ObjectID: managerID}, t0)
	if a, ok := r.entry(t0); !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("second frame = %v %v, want a talk to the manager", a.Kind(), ok)
	}
	return r
}

// registered is a rig that sent OlympiadNoble 5 at t0 and got 1503 for it.
func registered(t testing.TB) *rig {
	t.Helper()
	r := atPage(t, cardinal)
	r.page(t0, "OlympiadNoble 5")
	if a, ok := r.entry(t0); !ok || a.Kind() != botclient.ActBypass {
		t.Fatalf("frame = %v %v, want the registration's bypass", a.Kind(), ok)
	}
	r.feed(botclient.SystemMessage{ID: msgRegisteredClassed}, at(time.Second))
	return r
}
