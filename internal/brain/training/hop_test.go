package training

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

func at(d time.Duration) time.Time { return t0.Add(d) }

// pcID is a player's object id.
const pcID = int32(0x10000009)

// TestHopPlans holds what plans the hop and what keeps the errand on foot, its
// trainer's walk shunned: the bot stays.
func TestHopPlans(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{"hop", nil, true},
		{"a way back that costs more than the adena left", func(r *rig) {
			r.world.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaID, Count: 1500}}}, t0)
		}, false},
		{"no way back", func(r *rig) { r.cfg.Travel = hopMap(false) }, false},
		{"karma", func(r *rig) { r.world.Self.Karma = 10 }, false},
		{"gatekeeper trips off", func(r *rig) { r.rebuild(splitNav(t), nil) }, false},
		{"in a party", func(r *rig) {
			r.world.Party = botclient.Party{LeaderID: pcID, Members: map[int32]*botclient.PartyMate{pcID: {}}}
		}, false},
		{"told to follow", func(r *rig) { r.following = true }, false},
		{"fare dearer than the persona allows", func(r *rig) { r.persona.Travel.MaxPrice = 999 }, false},
		{"a hop already tried at this level", func(r *rig) { r.tr.hop.level = 15 }, false},
		{"the landing's walk failed before", func(r *rig) { r.tr.hop.futile = kit.Holds[Point]{hopLanding: at(time.Hour)} }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newHopRig(t, 5000, true)
			if tt.setup != nil {
				tt.setup(r)
			}
			r.rule(at(10 * time.Second))
			h := &r.tr.hop
			if got := h.phase == hopOut; got != tt.want {
				t.Fatalf("hop phase %d: hop planned %v, want %v", h.phase, got, tt.want)
			}
			if tt.want && (r.trip.Price() != 1000 || r.trip.Dest().Index() != hopIndex || r.tr.since.IsZero()) {
				t.Errorf("trip to %+v for %d, errand since %v: want destination %d for 1000", r.trip.Dest(), r.trip.Price(), r.tr.since, hopIndex)
			}
		})
	}
}

// TestHopFutile holds that a walk to the trainers that ends unreachable from the
// landing leaves that landing out of the next plans.
func TestHopFutile(t *testing.T) {
	r := newHopRig(t, 5000, true)
	now := at(10 * time.Second)
	r.away()
	r.tr.walkShunned.Set(trainerNPC, now.Add(errand.ShunFor))
	r.tr.walkShunned.Set(secondTrainer, now.Add(errand.ShunFor))
	if r.tr.hopWanted(now) {
		t.Fatal("hopWanted from the landing planned a second hop")
	}
	if !r.tr.hop.futile.Held(hopLanding, now) {
		t.Fatalf("futile = %v, want the landing held", r.tr.hop.futile)
	}
}

// TestHopStaysForAnotherTrainer holds that the bot away on a hop goes home only
// when no trainer of its class is left to try there: a first trainer not at its
// spawn sends it to the second, and the landing is not marked futile meanwhile.
func TestHopStaysForAnotherTrainer(t *testing.T) {
	r := newHopRig(t, 5000, true)
	r.away()
	now := at(10 * time.Second)
	h := &r.tr.hop
	// The first trainer's walk ended unreachable: shunned, as leg does.
	r.tr.walkShunned.Set(trainerNPC, now.Add(errand.ShunFor))
	if r.tr.hopWanted(now) || h.futile.Held(hopLanding, now) {
		t.Fatalf("hopWanted with a trainer left: futile %v", h.futile)
	}
	a, ok := r.rule(now)
	if !ok || a.Kind() != botclient.ActMove || h.phase != hopAway || r.tr.walk.NPCID() != secondTrainer {
		t.Fatalf("rule = %v %v, hop phase %d, walk to %d: want the walk to trainer %d and the bot to stay", a.Kind(), ok, h.phase, r.tr.walk.NPCID(), secondTrainer)
	}
	// Both shunned: nothing left, the landing is futile, the bot goes home.
	r.tr.reset()
	r.tr.walkShunned.Set(secondTrainer, now.Add(errand.ShunFor))
	if r.tr.hopWanted(now) || !h.futile.Held(hopLanding, now) {
		t.Fatalf("hopWanted with none left: futile %v, want the landing held", h.futile)
	}
	if _, ok := r.rule(now.Add(time.Second)); !ok || h.phase != hopBack || !r.trip.Active() {
		t.Fatalf("rule ok %v, hop phase %d, trip active %v, want the trip home (phase %d)", ok, h.phase, r.trip.Active(), hopBack)
	}
	// The teleport back lands it: the hop is over.
	r.tr.Teleported(true)
	r.tr.Rule(now.Add(2 * time.Second))
	if h.phase != hopNone {
		t.Errorf("hop phase %d after the landing home, want none", h.phase)
	}
}

// TestHopSearchesPerDecision holds that a decision runs at most the hop's
// searches, keeps what they found, and that the plan goes on in the next
// decisions until it is made.
func TestHopSearchesPerDecision(t *testing.T) {
	r := newHopRig(t, 5000, true)
	h := &r.tr.hop
	h.limit = 1
	now := at(10 * time.Second)
	kept := 0
	for i := range 20 {
		r.rule(now.Add(time.Duration(i) * time.Second))
		if n := len(h.walks); n > kept+1 {
			t.Fatalf("decision %d kept %d searches (had %d), want at most 1", i, n, kept)
		} else {
			kept = n
		}
		if h.phase == hopOut {
			if i == 0 {
				t.Fatal("the hop was planned in one decision with one search a decision")
			}
			return
		}
	}
	t.Fatalf("no hop planned in 20 decisions: pending %v, %d searches kept", h.pending, len(h.walks))
}

// TestHopPendingDropped holds that a plan the searches left pending is dropped
// when the errand is no longer under way.
func TestHopPendingDropped(t *testing.T) {
	r := newHopRig(t, 5000, true)
	h := &r.tr.hop
	h.pending = true
	r.tr.doneLevel = 15
	r.none(at(10 * time.Second))
	if h.pending || h.phase != hopNone {
		t.Errorf("pending %v phase %d, want the plan dropped", h.pending, h.phase)
	}
}

// TestHopStand holds the visit's stand point of a trainer in sight away on a hop:
// the bot at the landing leaves the visit's own stand point (a line stand point
// the walker routes to) alone, and takes the ground the planner routes to beside
// the trainer when the walker finds no route to that line stand point, which the
// abstract graph does not rule out (the Rune guild halls, #1411).
func TestHopStand(t *testing.T) {
	tests := []struct {
		name string
		// noRoute is the planner's answer for the line stand point: it finds no
		// route to it, kept as hopRoute keeps the answers.
		noRoute bool
		away    bool
		given   Point
		want    bool
	}{
		{"the line stand point routes", false, true, Point{}, false},
		{"the line stand point does not route", true, true, Point{}, true},
		{"not away on a hop", true, false, Point{}, false},
		{"a stand point is given already", true, true, Point{X: 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newHopRig(t, 5000, true)
			r.away()
			now := at(10 * time.Second)
			r.world.Apply(botclient.NPCInfo{ObjectID: trainerObj, NPCID: trainerNPC, Pos: hopSpawn}, now)
			if !tt.away {
				r.tr.hop.phase = hopNone
			}
			sp, ok := r.wk.StandPoint(hopLanding, hopSpawn, errand.TalkRange, nav.StandLine, 0)
			if !ok || within3(hopLanding, hopSpawn, errand.TalkReach) {
				t.Fatalf("the fixture has no line stand point (%v %v) or the bot is within reach already", sp, ok)
			}
			if tt.noRoute {
				r.tr.hop.walks = map[hopPair]hopRoute{{from: hopLanding, to: sp}: {sp, false}}
			}
			v := errand.NewVisitOf(trainerNPC, hopSpawn, trainerObj)
			if tt.given != (Point{}) {
				v.SetStand(tt.given, hopSpawn, false)
			}
			r.tr.hopStand(&v, now)
			if got := v.Stand() != tt.given; got != tt.want {
				t.Fatalf("stand %v, want a stand point given: %v", v.Stand(), tt.want)
			}
			if tt.want && (!within3(v.Stand(), hopSpawn, errand.TalkReach) || !r.tr.routes(hopLanding, v.Stand())) {
				t.Errorf("stand %v, want ground within %d of the trainer that the walker routes to", v.Stand(), errand.TalkReach)
			}
		})
	}
	// A bot within reach of the trainer already is given none.
	r := newHopRig(t, 5000, true)
	r.away()
	r.world.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: hopSpawn.X - 10}}, t0)
	r.world.Apply(botclient.NPCInfo{ObjectID: trainerObj, NPCID: trainerNPC, Pos: hopSpawn}, t0)
	v := errand.NewVisitOf(trainerNPC, hopSpawn, trainerObj)
	r.tr.hopStand(&v, t0)
	if v.Stand() != (Point{}) {
		t.Errorf("stand %v for a bot within reach", v.Stand())
	}
}

// TestHopWalkAt holds that the errand's walk to a spawn away on a hop ends at the
// ground the planner routes to beside it, and not where one was given or off a
// hop.
func TestHopWalkAt(t *testing.T) {
	for _, tt := range []struct {
		name  string
		phase hopPhase
		given Point
		want  bool
	}{
		{"away", hopAway, Point{}, true},
		{"not away", hopNone, Point{}, false},
		{"given", hopAway, Point{X: 1}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newHopRig(t, 5000, true)
			r.away()
			r.tr.hop.phase, r.tr.hop.left = tt.phase, hopSearches
			v := errand.NewVisit(trainerNPC, hopSpawn)
			if tt.given != (Point{}) {
				v.SetWalkAt(tt.given)
			}
			r.tr.hopWalkAt(&v)
			if got := v.WalkAt() != tt.given; got != tt.want {
				t.Errorf("walk aim %v, want it given: %v", v.WalkAt(), tt.want)
			}
		})
	}
}

// TestHopReturn holds the ends of the errand away: a bot far from the landing has
// no hop to undo, a walk home is left to the other rules, and a landing with no
// way back by gatekeeper leaves the bot where it is.
func TestHopReturn(t *testing.T) {
	tests := []struct {
		name string
		// wayBack gives the landing the gatekeeper that sells the way home.
		wayBack bool
		setup   func(r *rig)
		// back is the trip home planned.
		back bool
	}{
		{"the way back by gatekeeper", true, nil, true},
		{"far from the landing", true, func(r *rig) {
			r.world.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 100}}, t0)
		}, false},
		{"a walk home", true, func(r *rig) { r.tr.hop.home, _ = r.tr.locatePlace(Point{X: 8800}) }, false},
		{"no way back", false, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newHopRig(t, 5000, tt.wayBack)
			r.away()
			r.tr.since, r.tr.doneLevel = time.Time{}, 15
			if tt.setup != nil {
				tt.setup(r)
			}
			a, ok := r.rule(at(10 * time.Second))
			h := &r.tr.hop
			if tt.back != (h.phase == hopBack) || tt.back != r.trip.Active() || (!tt.back && (ok || a.Kind() != 0)) || (!tt.back && h.phase != hopNone) {
				t.Errorf("rule = %v %v, hop phase %d, trip active %v, want the trip home: %v and the hop over otherwise", a.Kind(), ok, h.phase, r.trip.Active(), tt.back)
			}
		})
	}
}

// TestHopTripEndsNoTeleport holds that a hop whose trip ended with no teleport is
// over: the trip ended elsewhere, or its own rule gave up on the gatekeeper.
func TestHopTripEndsNoTeleport(t *testing.T) {
	t.Run("ended elsewhere", func(t *testing.T) {
		r := newHopRig(t, 5000, true)
		r.rule(at(10 * time.Second))
		if r.tr.hop.phase != hopOut {
			t.Fatalf("hop phase %d, want the hop planned", r.tr.hop.phase)
		}
		r.trip.End(at(11*time.Second), 0)
		r.rule(at(12 * time.Second))
		if r.tr.hop.phase != hopNone {
			t.Errorf("hop phase %d, want none after a trip that ended with no teleport", r.tr.hop.phase)
		}
	})
	t.Run("the trip gives up", func(t *testing.T) {
		r := newHopRig(t, 5000, true)
		now := at(10 * time.Second)
		r.rule(now)
		if r.tr.hop.phase != hopOut {
			t.Fatalf("hop phase %d, want the hop planned", r.tr.hop.phase)
		}
		// The gatekeeper stands by the bot and never answers its clicks: the
		// trip's visit runs out of them and ends.
		r.world.Apply(botclient.NPCInfo{ObjectID: gatekeeperObj, NPCID: gatekeeperNPC, Pos: Point{X: hopHome.X + 50}}, now)
		for i := 1; i <= 30 && r.tr.hop.phase == hopOut; i++ {
			now = now.Add(5 * time.Second)
			a, ok := r.tr.Rule(now)
			r.sendTrip(a, ok, now)
		}
		if r.tr.hop.phase != hopNone || r.trip.Active() {
			t.Errorf("hop phase %d, trip active %v, want both over after the trip gave up", r.tr.hop.phase, r.trip.Active())
		}
	})
}

// TestHopHeldDropsTheHop holds that the party's hook ends the hop's drive of the
// errand: the hop is dropped, not the trip below it.
func TestHopHeldDropsTheHop(t *testing.T) {
	r := newHopRig(t, 5000, true)
	r.rule(at(10 * time.Second))
	if r.tr.hop.phase != hopOut {
		t.Fatalf("hop phase %d, want the hop planned", r.tr.hop.phase)
	}
	r.held = true
	r.rule(at(11 * time.Second))
	if r.tr.hop.phase != hopNone || r.tr.since != (time.Time{}) {
		t.Errorf("hop phase %d since %v, want the hop and the errand dropped", r.tr.hop.phase, r.tr.since)
	}
}
