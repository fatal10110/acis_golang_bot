package botclient

import (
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
	if b.hopWanted(now) {
		t.Fatal("hopWanted from the landing planned a second hop")
	}
	if !b.train.hop.futile.held(TrainerHopLanding, now) {
		t.Fatalf("futile = %v, want the landing held", b.train.hop.futile)
	}
}
