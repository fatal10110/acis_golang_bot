package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The cast of the follow side's tests: a leader that is a player (no panel slot), a
// monster and the mate it hits.
const (
	leaderID = int32(0x10000031)
	mobID    = int32(0x20000041)
	mobNPC   = int32(20001)
	mateID2  = int32(0x10000032)
)

// home is where the bot stands on the open ground of the navigation fixture.
var home = Point{X: 1000, Y: 2000}

// fakeClock is the walker's clock: the tests never wait on it.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }
func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("party: a test sets no timer")
}

// fakeErrand is an errand of the kernel's list.
type fakeErrand struct {
	name    string
	active  bool
	town    bool
	visits  []*errand.Visit
	dropped int
}

func (e *fakeErrand) Name() string            { return e.name }
func (e *fakeErrand) Active() bool            { return e.active }
func (e *fakeErrand) Town() bool              { return e.town && e.active }
func (e *fakeErrand) Visits() []*errand.Visit { return e.visits }
func (e *fakeErrand) Drop()                   { e.dropped++; e.active, e.visits = false, nil }

// fakeVisit is a visit errand whose rule runs below "follow" (errand.Below), as the
// Newbie Guide's and Seven Signs'.
type fakeVisit struct{ fakeErrand }

func (*fakeVisit) BelowFollow() bool { return true }

// frig is the follow side as the kernel builds it: a bot at home over a real
// walker, combat, orders, death and party buffer, its party a player's with the
// leader in sight.
type frig struct {
	t       testing.TB
	w       *botclient.World
	cfg     *botclient.BrainConfig
	stand   *kit.SitStand
	wk      *walk.Walker
	reg     *botmetrics.Registry
	c       *combat.Combat
	o       *orders.Orders
	death   *death.Death
	pb      *partybuffer.PartyBuffer
	trip    *trip.Trip
	p       *Party
	errands []errand.Errand
	arena   bool
}

// frigOpts are what a test changes of the frig.
type frigOpts struct {
	travel *botclient.TravelMap
	nav    bool
	split  bool // the navigation of two walled-off halves (splitNav), for nav
	trip   bool
	// on is a navigation of the spec's own, its walker told by spots which
	// ground has a way out.
	on *botclient.Nav
}

// newFrig is a frig whose bot, a Human Fighter of level 20, stands at home with
// full HP and MP.
func newFrig(t testing.TB, opt frigOpts) *frig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Bot", RunSpeed: 200, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level = 100, 100, 100, 100, 20
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: home, Fast: true}, t0)
	var n *botclient.Nav
	if opt.nav {
		n = openNav(t)
		if opt.split {
			n = splitNav(t)
		}
		if opt.on != nil {
			n = opt.on
		}
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
	}
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona(), Travel: opt.travel}
	cfg.AttachLink()
	cfg.SetChat(botclient.NewChatLog())
	cfg.Raises = botclient.NewRaiseClaims()
	cfg.Persona.AssistMin, cfg.Persona.AssistMax = time.Second, 3*time.Second
	f := &frig{t: t, w: w, cfg: cfg, stand: &kit.SitStand{}}
	build := func() facts.Build {
		return facts.Build{Build: botclient.Build{Thresholds: botclient.Thresholds{SitMP: 30}}}
	}
	f.reg = botmetrics.NewRegistry()
	var sp *spots.Spots
	hooks := walk.Hooks{Stand: f.stand.Action}
	if opt.on != nil {
		hooks.WayFrom = func(p walk.NavPoint) bool { return sp.WayFrom(p) }
		hooks.GateFrom = func(p walk.NavPoint) bool { return sp.GateFrom(p) }
	}
	f.wk = walk.New(w, &fakeClock{now: t0}, nil, f.reg.NewBot(), n, hooks)
	f.c = combat.New(combat.Deps{World: w, Persona: &cfg.Persona, Travel: opt.travel, Build: build, Walker: f.wk, Stand: f.stand})
	f.o = orders.New(orders.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	f.death = death.New(death.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	f.pb = partybuffer.New(partybuffer.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Build: build, Combat: f.c, Orders: f.o, Walker: f.wk, Stand: f.stand})
	sp = spots.New(spots.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: f.wk})
	if opt.trip {
		st := status.New(status.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
		f.trip = trip.New(trip.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: f.wk, Spots: sp, Status: st})
	}
	f.p = New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Orders: f.o, Spots: sp, Death: f.death, Trip: f.trip,
		FollowDeps: FollowDeps{
			Walker: f.wk, Combat: f.c, PartyBuffer: f.pb, Stand: f.stand,
			Build:   build,
			Errand:  func() facts.Errand { return errand.Fact(f.errands) },
			Errands: func() []errand.Errand { return f.errands },
		},
	})
	f.p.Hooks().ArenaTrip = func() bool { return f.arena }
	return f
}

// join puts the bot in the party of the player leader at leaderAt, in sight, with
// the mates ids besides it (dead ones with HP 0).
func (f *frig) join(leaderAt Point, mates ...int32) {
	f.t.Helper()
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: leaderAt, Running: true, ClassID: 0}, t0)
	rows := []botclient.PartyMember{{ObjectID: leaderID, Name: "Lead", HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}}
	for _, id := range mates {
		rows = append(rows, botclient.PartyMember{ObjectID: id, Name: names[id], HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20})
	}
	ev := botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: byTurn, Members: rows}
	f.w.Apply(ev, t0)
	f.death.Event(ev, t0)
}

// feed runs ev through the world and then death's handler, as the kernel does.
func (f *frig) feed(ev botclient.Event, now time.Time) {
	f.t.Helper()
	f.w.Apply(ev, now)
	f.death.Event(ev, now)
}

// follows runs rule "follow" at each offset and returns the last answer.
func (f *frig) follows(ds ...time.Duration) (a Action, ok bool) {
	f.t.Helper()
	for _, d := range ds {
		a, ok = f.p.Follow(at(d))
	}
	return a, ok
}

// useNav swaps the frig's walker for one on n.
func (f *frig) useNav(n *botclient.Nav) {
	f.w.SetGround(n.Engine)
	f.w.SetWater(n.Water)
	f.reg = botmetrics.NewRegistry()
	*f.wk = *walk.New(f.w, &fakeClock{now: t0}, nil, f.reg.NewBot(), n, walk.Hooks{Stand: f.stand.Action})
}
