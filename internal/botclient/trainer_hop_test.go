package botclient

import (
	"slices"
	"testing"
	"time"
)

// hopBrain is a level 15 human mystic at the fixture's home with adena, no
// trainer in sight, its trainer across the split navigation's wall
// (FixtureTrainerHop).
func hopBrain(t *testing.T, adena int32) *Brain {
	t.Helper()
	b := newTrainerBrain(t, 200)
	delete(b.world.Objects, trainerObj)
	_, b.cfg.Travel = FixtureTrainerHop(t, true)
	walkSplit(t, b)
	b.world.Self.move = StopAt(TrainerHopHome)
	b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: adena}}
	return b
}

// TestTrainerHopPlans checks what plans the hop and what keeps the errand
// on foot, as before it: the bot stays, its walk to the trainer shunned.
func TestTrainerHopPlans(t *testing.T) {
	tests := []struct {
		name  string
		setup func(b *Brain)
		want  bool
	}{
		{"hop", nil, true},
		{"karma", func(b *Brain) { b.world.Self.Karma = 10 }, false},
		{"gatekeeper trips off", func(b *Brain) { b.persona.Features = featureSet(FeatureTraining) }, false},
		{"in a party", func(b *Brain) { b.world.Party = Party{LeaderID: pcID, Members: map[int32]*PartyMate{pcID: {}}} }, false},
		{"told to follow", func(b *Brain) { b.orders.follow = pcID }, false},
		{"fare dearer than the persona allows", func(b *Brain) { b.persona.Travel.MaxPrice = 999 }, false},
		{"a hop already tried at this level", func(b *Brain) { b.train.hop.level = 15 }, false},
		{"the landing's walk failed before", func(b *Brain) {
			b.train.hop.futile = holds[Point]{TrainerHopLanding: at(time.Hour)}
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := hopBrain(t, 5000)
			if tt.setup != nil {
				tt.setup(b)
			}
			rule, _ := b.decide(at(10 * time.Second))
			if got := rule == "train" && b.train.hop.phase == hopOut; got != tt.want {
				t.Fatalf("decide = rule %q, hop phase %d: hop planned %v, want %v", rule, b.train.hop.phase, got, tt.want)
			}
			if tt.want && (b.trip.dest.price != 1000 || b.trip.dest.index != TrainerHopIndex || b.train.since.IsZero()) {
				t.Errorf("trip to %+v, errand since %v: want destination %d for 1000", b.trip.dest, b.train.since, TrainerHopIndex)
			}
		})
	}
}

// TestTrainerHopFutile checks that a walk to the trainers that ends
// unreachable from the landing leaves that landing out of the next plans.
func TestTrainerHopFutile(t *testing.T) {
	b := hopBrain(t, 5000)
	now := at(10 * time.Second)
	b.train.hop.phase, b.train.hop.landing = hopAway, TrainerHopLanding
	b.train.hop.place, _ = b.locatePlace(TrainerHopLanding)
	b.train.walkShunned.set(TrainerNPC, now.Add(visitShunFor))
	b.train.walkShunned.set(secondTrainer, now.Add(visitShunFor))
	if b.hopWanted(now) {
		t.Fatal("hopWanted from the landing planned a second hop")
	}
	if !b.train.hop.futile.held(TrainerHopLanding, now) {
		t.Fatalf("futile = %v, want the landing held", b.train.hop.futile)
	}
}

// secondTrainer is the other trainer of the mystics (testTrainers).
const secondTrainer = int32(30030)

// awayBrain is hopBrain landed at the fixture's landing (hopAway) with a
// second trainer spawned beside the first.
func awayBrain(t *testing.T) *Brain {
	t.Helper()
	b := hopBrain(t, 5000)
	b.cfg.Travel.spawns[secondTrainer] = []Point{{X: TrainerHopSpawn.X + 700}}
	h := &b.train.hop
	h.phase, h.landing = hopAway, TrainerHopLanding
	h.home, _ = b.locatePlace(TrainerHopHome)
	h.place, _ = b.locatePlace(TrainerHopLanding)
	b.world.Self.move = StopAt(TrainerHopLanding)
	b.train.since, b.train.sinceLevel = at(0), 15
	return b
}

// TestTrainerHopStaysForAnotherTrainer checks that the bot away on a hop
// goes home only when no trainer of its class is left to try there: a first
// trainer not at its spawn sends it to the second, and the landing is not
// marked futile meanwhile.
func TestTrainerHopStaysForAnotherTrainer(t *testing.T) {
	b := awayBrain(t)
	now := at(10 * time.Second)
	h := &b.train.hop
	// The first trainer's walk ended unreachable: shunned, as trainerLeg does.
	b.train.walkShunned.set(TrainerNPC, now.Add(visitShunFor))
	if b.hopWanted(now) || h.futile.held(TrainerHopLanding, now) {
		t.Fatalf("hopWanted with a trainer left: futile %v", h.futile)
	}
	rule, a := b.decide(now)
	if h.phase != hopAway {
		t.Fatalf("decide = rule %q %v: hop phase %d, want the bot to stay for the second trainer", rule, a.kind, h.phase)
	}
	if rule != "train" || b.train.walk.npcID != secondTrainer {
		t.Fatalf("rule %q, walk to %d, want the walk to trainer %d", rule, b.train.walk.npcID, secondTrainer)
	}
	// Both shunned: nothing left, the landing is futile, the bot goes home.
	b.train.reset()
	b.train.walkShunned.set(secondTrainer, now.Add(visitShunFor))
	if b.hopWanted(now) || !h.futile.held(TrainerHopLanding, now) {
		t.Fatalf("hopWanted with none left: futile %v, want the landing held", h.futile)
	}
	if rule, _ := b.decide(now.Add(time.Second)); rule != "train" || h.phase != hopBack {
		t.Fatalf("decide = rule %q, hop phase %d, want the trip home (phase %d)", rule, h.phase, hopBack)
	}
}

// TestTrainerHopLandingsByCost checks that a landing is asked of the plan
// when its label is the cheapest left: the dearer landing is not asked once
// the cheaper one passes, and is asked next when it does not.
func TestTrainerHopLandingsByCost(t *testing.T) {
	tests := []struct {
		name   string
		accept int32
		want   []int32
	}{
		{"the cheaper passes", 1000, []int32{1000}},
		{"none passes", -1, []int32{1000, 18000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := hopBrain(t, 50000)
			b.persona.Travel.MaxPrice = 20000
			here, ok := b.locate(TrainerHopHome)
			if !ok {
				t.Fatal("home is not walkable")
			}
			var asked []int32
			_, got := b.searchPath(here, at(time.Minute), pathQuery{maxHops: 1, noGap: true, budget: 20000, landing: func(l tripLabel) bool {
				asked = append(asked, l.price)
				return l.price == tt.accept
			}})
			if got != (tt.accept > 0) || !slices.Equal(asked, tt.want) {
				t.Fatalf("found %v after asking landings of %v, want %v after %v", got, asked, tt.accept > 0, tt.want)
			}
		})
	}
}

// TestTrainerHopSearchesPerDecision checks that a decision runs at most
// the hop's searches, keeps what they found, and that the plan goes on in
// the next decisions until it is made.
func TestTrainerHopSearchesPerDecision(t *testing.T) {
	b := hopBrain(t, 5000)
	h := &b.train.hop
	h.limit = 1
	now := at(10 * time.Second)
	kept := 0
	for i := range 20 {
		rule, _ := b.decide(now.Add(time.Duration(i) * time.Second))
		if n := len(h.walks); n > kept+1 {
			t.Fatalf("decision %d kept %d searches (had %d), want at most 1", i, n, kept)
		} else {
			kept = n
		}
		if rule == "train" && h.phase == hopOut {
			if i == 0 {
				t.Fatal("the hop was planned in one decision with one search a decision")
			}
			return
		}
	}
	t.Fatalf("no hop planned in 20 decisions: pending %v, %d searches kept", h.pending, len(h.walks))
}
