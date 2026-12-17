package errand

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

type (
	Point  = botclient.Point
	Action = botclient.Action
)

const (
	ActHold   = botclient.ActHold
	ActMove   = botclient.ActMove
	ActSelect = botclient.ActSelect
	ActTalk   = botclient.ActTalk
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	guide  = int32(0x20000001)
	// guideNPC is a Newbie Guide's template id.
	guideNPC = int32(30598)
)

// fakeClock is a botclient.Clock that moves only when a test sets it.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("errand: a visit sets no timer") }

// rig is the kernel's order around a visit, as the brain runs it: an event
// reaches the walker's answer before World.Apply, a packet passes the frame
// pacer before the walker and the visit are told it went out. The kernel's
// own writes (the bot's landing time, appearedAt) are the rig's fields.
type rig struct {
	t       testing.TB
	world   *botclient.World
	walker  *walk.Walker
	visitor *Visitor
	pace    botclient.Pacer
	// appeared is what the kernel's appearedAt holds; sent the frames sent.
	appeared time.Time
	sent     []Action
	standing int
}

// newRig is a visitor at t0 on n, the bot standing at pos, the travel map
// travel (nil for none).
func newRig(t testing.TB, n *botclient.Nav, pos Point, travel *botclient.TravelMap) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: pos, Fast: true}, t0)
	if n != nil {
		// As the brain's constructor sets the world up for walking.
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
	}
	r := &rig{t: t, world: w, pace: botclient.NewPacer(t0), appeared: t0}
	stand := func(time.Time) Action {
		r.standing++
		var a Action
		a.SetKind(botclient.ActSitStand)
		return a
	}
	r.walker = walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Stand: stand})
	r.visitor = NewVisitor(Config{
		World: w, Walker: r.walker, Cfg: &botclient.BrainConfig{Travel: travel},
		Stand: stand, AppearedAt: func() time.Time { return r.appeared },
	})
	return r
}

// handle applies events received at now: the walker's answer first (before
// World.Apply), then the world.
func (r *rig) handle(now time.Time, evs ...botclient.Event) {
	for _, ev := range evs {
		r.walker.Observe(ev, now)
		r.world.Apply(ev, now)
	}
}

// stopAt stands the bot at p at now, as a correction in place does.
func (r *rig) stopAt(p Point, now time.Time) {
	r.handle(now, botclient.TeleportToLocation{ObjectID: selfID, Pos: p, Fast: true})
}

// approach is one decision of the visit: Approach, then its packet through the
// pacer and the sent lists. A walker segment is answered as the server answers
// an open straight click.
func (r *rig) approach(v *Visit, now time.Time) (Action, bool) {
	r.t.Helper()
	r.walker.BeginDecision()
	a, ok := r.visitor.Approach(v, now)
	if a.Kind() == ActHold {
		return a, ok
	}
	g := a.Gate()
	if !r.pace.Allow(g, now) {
		r.t.Fatalf("pacer refused %v at %v", a.Kind(), now.Sub(t0))
	}
	r.pace.Sent(g, now)
	r.walker.Sent(a, now)
	v.Sent(a, now)
	r.sent = append(r.sent, a)
	return a, ok
}
