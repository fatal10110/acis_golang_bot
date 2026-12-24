package workshop

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("workshop: a rule sets no timer") }

// leaving is a rig at the sessions step whose bot stands away from its town spell's anchor, in a
// town of the store registry, with a walker with no navigation: the walk back to the anchor.
func leaving(t *testing.T) *rig {
	t.Helper()
	r := hunter(t, time.Hour, time.Hour)
	reg := botclient.NewStoreRegistry([]Point{{X: 4300}}, r.cfg.Travel, 5, 150)
	r.cfg.Market, r.cfg.Stores = reg, reg
	r.ws.d.Walker = walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), testNav(t), walk.Hooks{})
	r.land()
	r.ws.Rotate(t0)
	r.ws.step = stepSessions
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 4300 + botclient.StoreTownRadius - 100}}, t0)
	return r
}

// TestWalkBack: the walk back to the spell's anchor starts only with the bot out of every town, to
// an anchor inside one, with a store registry and a walker, and no store active, shown or called, and
// before its deadline.
func TestWalkBack(t *testing.T) {
	away := Point{X: 4300 + botclient.StoreTownRadius + 500}
	tests := []struct {
		name string
		edit func(r *rig)
		walk bool
	}{
		{name: "out of every town, to an anchor in one", walk: true},
		{name: "in a town already", edit: func(r *rig) {
			r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 4300 + botclient.StoreTownRadius - 500}}, t0)
		}},
		{name: "an anchor out of every town", edit: func(r *rig) {
			r.ws.anchor = Point{X: 4300 + botclient.StoreTownRadius + 300}
			r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 100}}, t0)
		}},
		{name: "no store registry", edit: func(r *rig) { r.cfg.Stores = nil }},
		{name: "no walker", edit: func(r *rig) { r.ws.d.Walker = nil }},
		{name: "a store active", edit: func(r *rig) { r.ws.Hooks().Active = func() bool { return true } }},
		{name: "a store shown", edit: func(r *rig) { r.w.Self.StoreType = 1 }},
		{name: "called", edit: func(r *rig) { r.ws.Hooks().Called = func() bool { return true } }},
		{name: "given up", edit: func(r *rig) { r.ws.backBy = t0.Add(-time.Second) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := leaving(t)
			r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: away}, t0)
			if tt.edit != nil {
				tt.edit(r)
			}
			a, ok := r.ws.walkBack(t0)
			if ok != tt.walk || ok && a.Kind() != botclient.ActMove {
				t.Fatalf("walkBack = %d %v, want a walk: %v", a.Kind(), ok, tt.walk)
			}
			if tt.walk && !r.ws.backBy.Equal(t0.Add(stepTimeout)) {
				t.Fatalf("walk back by %v, want %v", r.ws.backBy, t0.Add(stepTimeout))
			}
		})
	}
}

// TestWalkBackEnds: a walk that goes on holds the turn within its deadline, one that arrived ends
// with the walk's end, and one past its deadline is given up (the sessions go on where the bot
// stands).
func TestWalkBackEnds(t *testing.T) {
	r := leaving(t)
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 4300 + botclient.StoreTownRadius + 500}}, t0)
	if _, ok := r.ws.walkBack(t0); !ok {
		t.Fatal("no walk")
	}
	if _, ok := r.ws.walkBack(t0.Add(time.Second)); !ok || !r.ws.backBy.Equal(t0.Add(stepTimeout)) {
		t.Fatalf("a second tick of the walk: held %v by %v, want it held until %v", ok, r.ws.backBy, t0.Add(stepTimeout))
	}
	if _, ok := r.ws.walkBack(t0.Add(stepTimeout)); ok {
		t.Fatal("the walk went on past its deadline")
	}
	// Arrived at the anchor: the walk ends and the deadline is cleared.
	r.ws.backBy = t0.Add(stepTimeout)
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: r.ws.anchor}, t0)
	if _, ok := r.ws.walkBack(t0.Add(2 * time.Second)); ok || !r.ws.backBy.IsZero() {
		t.Fatalf("arrived: held %v by %v, want the walk ended", ok, r.ws.backBy)
	}
}

// TestRuleSessionsStep: the sessions step walks the bot back to the anchor and holds the turn, and
// once it stands there asks the store to pick the next session.
func TestRuleSessionsStep(t *testing.T) {
	r := leaving(t)
	var picked []Kind
	h := r.ws.Hooks()
	h.Ready, h.Pick = func(time.Time) bool { return true }, func(k Kind, _ time.Time) { picked = append(picked, k) }
	r.ws.sessions.Register(Buy, func() bool { return true })
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 4300 + botclient.StoreTownRadius + 500}}, t0)
	if a, ok := r.ws.Rule(t0.Add(time.Second)); !ok || a.Kind() != botclient.ActMove || len(picked) != 0 {
		t.Fatalf("Rule away from the anchor = %d %v picked %v, want the walk back and no pick", a.Kind(), ok, picked)
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: r.ws.anchor}, t0)
	if _, ok := r.ws.Rule(t0.Add(2 * time.Second)); ok || len(picked) != 1 || picked[0] != Buy {
		t.Fatalf("Rule at the anchor held the turn %v and picked %v, want one buy session picked", ok, picked)
	}
}

// TestStockStates: the stock request goes in the queue once, is the errand's own while it runs,
// and a request the errand dropped (not queued, none running of ours) ends the step.
func TestStockStates(t *testing.T) {
	tests := []struct {
		name    string
		running bool
		from    warehouse.Source
		queued  bool
		want    step
	}{
		{name: "ours runs", running: true, from: warehouse.SourceWorkshop, want: stepStock},
		{name: "waiting its turn", queued: true, want: stepStock},
		{name: "another's runs and ours is gone", running: true, from: warehouse.SourceStash, want: stepSessions},
		{name: "none left", want: stepSessions},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.ws.Rotate(t0)
			r.ws.step, r.ws.queued, r.ws.deadline = stepStock, true, t0.Add(stepTimeout)
			r.wh.running, r.wh.from = tt.running, tt.from
			if tt.queued {
				r.wh.Put(warehouse.SourceWorkshop, Request{Look: true})
			}
			r.ws.Rule(t0.Add(time.Second))
			if r.ws.step != tt.want {
				t.Fatalf("step %d, want %d", r.ws.step, tt.want)
			}
		})
	}
}

// TestKeeperInSight: a keeper in sight within reach of the anchor serves the spell though none is
// spawned there; a dead one in sight does not.
func TestKeeperInSight(t *testing.T) {
	for _, dead := range []bool{false, true} {
		// The keeper spawns far from the anchor: only the one in sight is within reach.
		r := newRigWith(t, func(dp *datapack.Datapack) {
			dp.Spawnlist = &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
				{NPCID: keeperNPC, Positions: []datapack.Position{{X: 90000}}},
			}}}}
		})
		r.ws.anchor = Point{X: 4300}
		r.w.Apply(botclient.NPCInfo{ObjectID: 0x20000001, NPCID: keeperNPC, Pos: Point{X: 4400}}, t0)
		if dead {
			r.w.Apply(botclient.Die{ObjectID: 0x20000001}, t0)
		}
		if got := r.ws.keeper(t0); got == dead {
			t.Errorf("a keeper in sight (dead %v): keeper = %v, want %v", dead, got, !dead)
		}
	}
}

// TestKeeperReach: the reach is a distance, not its square or none: a keeper spawned beyond it
// serves no look.
func TestKeeperReach(t *testing.T) {
	r := newRig(t)
	r.cfg.Persona.Workshop.Reach = 100
	r.ws.anchor = Point{X: 4300 + 99}
	if !r.ws.keeper(t0) {
		t.Error("a keeper 99 away is out of a reach of 100")
	}
	r.ws.anchor = Point{X: 4300 + 101}
	if r.ws.keeper(t0) {
		t.Error("a keeper 101 away is within a reach of 100")
	}
}

// TestWalkBackUnreachable: a walk the walker could not make ends the walk back for the spell: the
// deadline is now, and the sessions go on where the bot stands.
func TestWalkBackUnreachable(t *testing.T) {
	r := leaving(t)
	r.ws.d.Walker = walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 4300 + botclient.StoreTownRadius + 500}}, t0)
	if _, ok := r.ws.walkBack(t0); ok || !r.ws.backBy.Equal(t0) {
		t.Fatalf("an unreachable walk: held %v by %v, want it ended at once", ok, r.ws.backBy)
	}
}
