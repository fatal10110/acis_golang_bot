package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecLootTakesScrollFirst, TestSpecLootFetchesScrollAfterTheFight)
}

// The specs of the wanted-first loot (#1550): the recipe scroll among a corpse's
// stacks, the fight that outlasts the time for the head. The bot's travel map
// holds the recipe of DemandScroll.

// wantedConfig is the default bot over a travel map whose one recipe is written
// by the scroll DemandScroll.
func wantedConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Travel = botclient.DemandTravel()
	return cfg
}

// lootClicks are the pickup clicks of frames written by rule loot, with when,
// in the order they went out.
func lootClicks(t *testing.T, sent []botclient.Sent) (ids []int32, at []time.Time) {
	t.Helper()
	for _, f := range sent {
		if f.Rule != "loot" {
			continue
		}
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			t.Fatal(err)
		}
		if a, ok := p.(botwire.ClientAction); ok {
			ids, at = append(ids, a.ObjectID), append(at, f.At)
		}
	}
	return ids, at
}

// Features: loot.
//
// A kill that drops ten stacks of adena and a recipe scroll, the scroll the
// eighth to fall: the present brain clicks the oldest stack first, as it always
// did, and the new one the scroll, a click every three seconds on it as before.
// Whatever the order, no frame breaks a send limit (the suite checks every one).
func TestSpecLootTakesScrollFirst(t *testing.T) {
	const scroll = lootA + 100
	cfg := wantedConfig()
	reg := botmetrics.NewRegistry(botclient.RuleNames()...)
	cfg.Metrics = reg.NewBot()
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), monster(wolfID, 20001, botclient.Point{X: 40}))
	s.feed(hitBy(wolfID)...)
	evs := []botclient.Event{botclient.Die{ObjectID: wolfID}}
	first := lootA
	for i := range int32(10) {
		it := lies(lootA+i, adenaTemplate, 20)
		if i == 7 {
			it = lies(scroll, botclient.DemandScroll, 20)
		}
		evs = append(evs, dropped(wolfID, it))
	}
	s.feed(evs...)
	if onNewBrain(t) {
		first = scroll
	}
	ids, at := lootClicks(t, s.played(8*time.Second))
	if len(ids) == 0 || ids[0] != first {
		t.Fatalf("clicked %x first, want %x", ids, first)
	}
	if !slices.Equal(ids, slices.Repeat([]int32{first}, len(ids))) {
		t.Fatalf("clicked %x within 8 s, want the first item alone", ids)
	}
	for i := 1; i < len(at); i++ {
		if d := at[i].Sub(at[i-1]); d < 3*time.Second {
			t.Errorf("click %d came %v after the one before, want 3 s", i, d)
		}
	}
	// The new brain counts the drops: ten of the kill, a scroll among them.
	snap := reg.Collect(s.now)
	want := uint64(0)
	if onNewBrain(t) {
		want = 10
	}
	if got := snap.LootEvents["dropped"]; got != want {
		t.Errorf("loot_total dropped = %d, want %d", got, want)
	}
	if got := snap.LootScrolls["dropped"]; got != want/10 {
		t.Errorf("loot_scrolls_total dropped = %d, want %d", got, want/10)
	}
}

// Features: loot, combat.
//
// A recipe scroll the bot clicked and then left for a fight that outlasted its
// fifteen seconds: the new brain clicks it again once the fight is won, the
// present brain gave it up as it always did.
func TestSpecLootFetchesScrollAfterTheFight(t *testing.T) {
	s := newSpec(t, wantedConfig())
	s.enter(me(0, 20, 0), monster(wolfID, 20001, botclient.Point{X: 40}), monster(wolfID+1, 20001, botclient.Point{X: 60}))
	s.feed(hitBy(wolfID)...)
	s.feed(botclient.Die{ObjectID: wolfID}, dropped(wolfID, lies(lootA, botclient.DemandScroll, 20)))
	s.want(10*time.Second, "loot", click(lootA))
	// A second monster takes the bot for 30 s.
	for range 6 {
		s.feed(hitBy(wolfID + 1)...)
		s.played(5 * time.Second)
	}
	s.feed(botclient.Die{ObjectID: wolfID + 1})
	ids, _ := lootClicks(t, s.played(20*time.Second))
	if got := slices.Contains(ids, lootA); got != onNewBrain(t) {
		t.Errorf("clicked %x after the fight, the scroll again: %v, want %v", ids, got, onNewBrain(t))
	}
}
