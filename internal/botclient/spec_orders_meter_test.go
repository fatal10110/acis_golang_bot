package botclient_test

// The orders of the use meter and of a spot's stay (docs/brain-orders.md).

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// stayed is a farming bot whose stays' records go to the queue.
func stayed(t *testing.T) (*spec, *botclient.OutcomeQueue) {
	t.Helper()
	q := botclient.NewOutcomeQueue()
	cfg := specConfig()
	cfg.Outcomes = q
	cfg.Persona.Potions = []int32{botclient.LesserPotion}
	return farming(t, cfg, newSpec), q
}

// stayRecord is the record of the stay that just ended.
func stayRecord(t *testing.T, q *botclient.OutcomeQueue) botclient.Outcome {
	t.Helper()
	select {
	case o := <-q.Records():
		return o
	default:
		t.Fatal("no stay record")
		return botclient.Outcome{}
	}
}

var (
	fightStart = botclient.AutoAttackStart{ObjectID: selfID}
	fightStop  = botclient.AutoAttackStop{ObjectID: selfID}
)

// Features: use meter, spot outcomes.
//
// A potion drunk is the fall of its stack, counted against the stack the
// update overwrites.
func TestSpecOrderMeterBeforeApply(t *testing.T) {
	const potion int32 = 0x30000001
	s, q := stayed(t)
	s.feed(itemGained(potion, botclient.LesserPotion, 5))
	s.feed(fightStart)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: botclient.Item{ObjectID: potion, TemplateID: botclient.LesserPotion, Count: 4}}}})
	s.feed(selfDie)
	if got := stayRecord(t, q).Potions; got != 1 {
		t.Fatalf("%d potions in the stay, want 1", got)
	}
}

// Features: use meter, combat.
//
// The time between two events is fighting time when the bot was in combat
// over it, not by what the second event says.
func TestSpecOrderMeterBeforeCombatState(t *testing.T) {
	s, q := stayed(t)
	s.feed(fightStart)
	s.framesFor(time.Minute)
	s.feed(fightStop)
	s.framesFor(time.Minute)
	s.feed(selfDie)
	if got := stayRecord(t, q).Combat; got < 0.9 || got > 1.1 {
		t.Fatalf("%.2f combat minutes, want the one minute of the fight", got)
	}
}

// Features: use meter, spot outcomes.
//
// The fighting that ends a stay is in its record: it is counted before the
// death gives the spot up.
func TestSpecOrderMeterBeforeStayEnd(t *testing.T) {
	s, q := stayed(t)
	s.feed(fightStart)
	s.framesFor(time.Minute)
	s.feed(selfDie)
	if got := stayRecord(t, q).Combat; got < 0.9 {
		t.Fatalf("%.2f combat minutes, want the minute fought before the death", got)
	}
}

// Features: spot outcomes, panel orders.
//
// The HP a stay lost is read from the HP an event left: a stay a decision
// ends right after has it.
func TestSpecOrderStayAfterApply(t *testing.T) {
	q := botclient.NewOutcomeQueue()
	cfg := specConfig()
	cfg.Outcomes, cfg.Nav = q, botclient.FixtureNav(t)
	there := datapack.Spot{Maker: "there", Center: datapack.Point{X: 3000}, MinLevel: 40, MaxLevel: 45, MaximumNPCs: 3}
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}, there}, 1)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	s.framesFor(10 * time.Second)
	s.feed(vitals(40, 100))
	s.slot(botclient.CommandGo, there.Maker)
	if got := stayRecord(t, q).HPLost; got != 60 {
		t.Fatalf("%d HP lost in the stay, want 60", got)
	}
}
