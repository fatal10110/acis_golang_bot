package botclient

import (
	"slices"
	"testing"
	"time"
)

// TestWalkSpots: of an order's spots the bot reports those it can walk to:
// not one past a wall it has no way round, nor one past its spot reach.
func TestWalkSpots(t *testing.T) {
	b := newSpotBrain(t, 24,
		testSpot("near", 3000, 0, 22, 24, 9),
		testSpot("walled off", 12000, 0, 22, 24, 9),
		testSpot("far", 10_000_000, 0, 22, 24, 9),
	)
	here, ok := b.locate(b.standing(at(time.Second)))
	if !ok {
		t.Fatal("the bot is off walkable ground")
	}
	got := b.walkSpots(here, []OrderSpot{{Spot: 0}, {Spot: 1}, {Spot: 2}})
	if want := []string{"near"}; !slices.Equal(got, want) {
		t.Errorf("walkSpots = %v, want %v", got, want)
	}
}

// TestOrderKillsWalkSpots: the bot's kill time against a hunt order carries
// the spots holding it that the bot can walk to.
func TestOrderKillsWalkSpots(t *testing.T) {
	b := newDemandBrain(t, 27, dhSpot("turek", 3000, dhTurek, 24), dhSpot("turek walled off", 12000, dhTurek, 24))
	kills := b.orderKills(at(time.Second))
	if len(kills) != 1 || kills[0].NPC != dhTurek {
		t.Fatalf("orderKills = %+v, want one of the Turek", kills)
	}
	if want := []string{"turek"}; !slices.Equal(kills[0].Spots, want) {
		t.Errorf("spots = %v, want %v", kills[0].Spots, want)
	}
}
