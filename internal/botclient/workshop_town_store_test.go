package botclient

import (
	"testing"
	"time"
)

// newTownStoreBrain is newManufactureBrain walking on the open ground east
// of the origin, the store registry's only town, with its town spell begun
// at the origin at t0 and one private keeper spawn at keeper.
func newTownStoreBrain(t *testing.T, keeper Point) *Brain {
	t.Helper()
	b := walkOn(t, newManufactureBrain(t))
	m := b.cfg.Travel
	m.keepers, m.spawns[keeperNPC] = map[int32]bool{keeperNPC: true}, []Point{keeper}
	b.townSpell(t0)
	return b
}

// landAtKeeper is the town spell's look done with the bot at keeper: the
// look request taken off the queue as rule "warehouse" takes it, the
// private warehouse known and empty.
func landAtKeeper(b *Brain, keeper Point) {
	b.wh.queue.take()
	b.wh.private = WarehouseStatus{Known: true}
	b.world.Self.move = stopAt(keeper)
}

// TestWorkshopTownStore replays a town spell in a town whose only private
// keeper stands 3900 from the gatekeeper, past storeTownRadius as Gludin's
// does (#835): the look goes to that keeper, the stock and craft steps end
// there, then rule "workshop" walks the bot back to where the spell began,
// past the town's edge, and only there does the town spell pick its session and rule "store"
// open the workshop, inside the town.
func TestWorkshopTownStore(t *testing.T) {
	keeper := Point{X: 3900}
	b := newTownStoreBrain(t, keeper)
	if _, ok := b.ruleWorkshop(t0); ok {
		t.Fatal("look step held the turn, want the queue to run it")
	}
	look := WarehouseRequest{Look: true, Private: true, Reach: 8000}
	if got := b.wh.queue[sourceWorkshop]; b.ws.step != wsLook || !equalRequest(got, look) {
		t.Fatalf("spell begun: step %d queued %+v, want the look %+v", b.ws.step, got, look)
	}
	landAtKeeper(b, keeper)
	if b.cfg.Stores.hasRoom(keeper, true) {
		t.Fatal("the store registry has room at the keeper, want none past storeTownRadius")
	}
	// The walk back: each segment the walker sends is answered as the
	// server answers it and run to its end; the session waits for the
	// anchor, also past the town's edge.
	now, edge := at(time.Second), false
	for i := 0; ; i++ {
		if i > 200 {
			t.Fatal("no arrival after 200 decisions")
		}
		rule, a := b.decide(now)
		if rule != "workshop" {
			break
		}
		if picked := b.store.kind != storeSell || b.store.products; picked || b.walk.dest != (Point{}) {
			t.Fatalf("decision %d: walk to %+v, session picked %v: want the walk to the anchor and no session", i, b.walk.dest, picked)
		}
		if a.kind == actHold {
			// The walker waits a position tick past a segment's end.
			now = now.Add(positionTick)
			continue
		}
		if a.kind != actMove || !a.walk {
			t.Fatalf("decision %d: action %d walk %v, want a walk segment or a hold", i, a.kind, a.walk)
		}
		if sent, err := b.send(a, now); err != nil || !sent {
			t.Fatalf("decision %d: send = %v, %v", i, sent, err)
		}
		from, to := moveOrigin(a.payload), moveTarget(a.payload)
		if _, in := b.cfg.Stores.town(from); in {
			edge = true
		}
		if err := b.handle([]Event{segAnswer(from, to)}, now); err != nil {
			t.Fatal(err)
		}
		now = now.Add(runFor(from, to))
	}
	if pos := b.world.Self.Position(now); !edge || horizontal2(pos, Point{}) > anchorArrive*anchorArrive {
		t.Fatalf("walk ended at %+v (a segment sent inside the town %v), want the anchor past the town's edge", pos, edge)
	}
	// The town spell picked the workshop at the anchor (the first of
	// manufactureOpenSteps); the opening follows.
	var steps []trainerStep
	for _, st := range manufactureOpenSteps()[1:] {
		st.at += now.Sub(at(time.Second))
		steps = append(steps, st)
	}
	runTrainerSteps(t, b, steps)
	if !b.store.claimed || b.world.Self.StoreType != storeTypeManufacture {
		t.Fatalf("store claimed %v type %d, want the workshop open in the town", b.store.claimed, b.world.Self.StoreType)
	}
}

// TestWorkshopTownSteps covers the town spell's steps around the keeper's
// place: a keeper in the town needs no walk back; one past the persona's
// Reach, or only a shunned one, skips the look and stock steps; a walk back
// that ends unreachable (no navigation) or runs workshopStepTimeout is given
// up for the spell and the session is picked where the bot stands, so the
// spell never hangs on it.
func TestWorkshopTownSteps(t *testing.T) {
	tests := []struct {
		name   string
		keeper Point
		noNav  bool
		// shun holds the keeper shunned; timeout decides again
		// workshopStepTimeout after the walk back began, the walk unfinished.
		shun, timeout bool
		// wantLook is whether the spell's first decision queues the look;
		// wantWalk whether, at the keeper with the stock done, the next
		// one walks back.
		wantLook, wantWalk bool
	}{
		{name: "keeper in the town", keeper: Point{X: 300}, wantLook: true},
		{name: "keeper past the town", keeper: Point{X: 3900}, wantLook: true, wantWalk: true},
		{name: "keeper past Reach", keeper: Point{X: 9000}},
		{name: "keeper shunned", keeper: Point{X: 300}, shun: true},
		{name: "walk back unreachable", keeper: Point{X: 3900}, noNav: true, wantLook: true},
		{name: "walk back times out", keeper: Point{X: 3900}, timeout: true, wantLook: true, wantWalk: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTownStoreBrain(t, tt.keeper)
			if tt.noNav {
				b.walk.nav = nil
			}
			if tt.shun {
				b.wh.shunned = map[int32]time.Time{keeperNPC: at(time.Hour)}
			}
			b.ruleWorkshop(t0)
			if looked := b.wh.queue[sourceWorkshop].Look; looked != tt.wantLook {
				t.Fatalf("first decision: look queued %v (step %d), want %v", looked, b.ws.step, tt.wantLook)
			}
			if tt.wantLook {
				landAtKeeper(b, tt.keeper)
			}
			now := at(time.Second)
			a, ok := b.ruleWorkshop(now)
			if walks := ok && a.kind == actMove; walks != tt.wantWalk {
				t.Fatalf("at the keeper: rule %v action %d, want a walk back %v", ok, a.kind, tt.wantWalk)
			}
			if b.ws.step != wsSessions {
				t.Fatalf("step %d, want the sessions step", b.ws.step)
			}
			walking := tt.wantWalk
			if tt.timeout {
				// The segment never ran: the walk back is still walking
				// when its deadline comes.
				now = now.Add(workshopStepTimeout)
				if a, ok := b.ruleWorkshop(now); ok || a.kind == actMove {
					t.Fatalf("at the deadline: rule %v action %d, want the walk back given up", ok, a.kind)
				}
				walking = false
			}
			if picked := b.store.kind != storeSell || b.store.products; picked == walking {
				t.Fatalf("session picked %v, want it picked only once no walk holds the turn", picked)
			}
			if tt.noNav && b.ws.backBy != now {
				t.Fatalf("walk back given up at %v, want %v", b.ws.backBy, now)
			}
			if tt.timeout {
				if a, ok := b.ruleWorkshop(now.Add(time.Second)); ok || a.kind == actMove {
					t.Fatalf("after the deadline: rule %v action %d, want no new walk back this spell", ok, a.kind)
				}
			}
		})
	}
}
