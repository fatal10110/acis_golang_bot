package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

func init() {
	registerSpecs(TestSpecLootTakesDemandedItemFirst)
}

// Features: loot, market.
//
// A bot that sells to the board's buyers, over a board where a customer wants the D soulshot
// (an item, no recipe scroll), kills a monster that drops ten stacks of adena and a stack of
// that soulshot, the eighth to fall: the present brain clicks the oldest stack first, as it
// always did, and the new one the soulshot (the loot's DemandWants, which the market's demand
// tick keeps: #1555), a click every three seconds on it as before. With no want on the board
// the new brain takes the drop order too. Whatever the order, no frame breaks a send limit
// (the suite checks every one).
func TestSpecLootTakesDemandedItemFirst(t *testing.T) {
	const shot = lootA + 100
	for _, tt := range []struct {
		name   string
		wanted bool
	}{
		{name: "a customer wants it", wanted: true},
		{name: "no want on the board"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := botclient.DemandTravel()
			board := botclient.DemandBoard(m)
			if tt.wanted {
				botclient.BoardWant(board, botclient.DemandWorkshop, botclient.DemandShot, 1, botclient.DemandPrice, specStart)
			}
			cfg := specConfig()
			cfg.Travel, cfg.Market = m, board
			reg := botmetrics.NewRegistry(botclient.RuleNames()...)
			cfg.Metrics = reg.NewBot()
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), monster(wolfID, 20001, botclient.Point{X: 40}))
			// The demand tick reads the board before the kill.
			s.played(10 * time.Second)
			s.feed(hitBy(wolfID)...)
			evs := []botclient.Event{botclient.Die{ObjectID: wolfID}}
			for i := range int32(10) {
				it := lies(lootA+i, adenaTemplate, 20)
				if i == 7 {
					it = lies(shot, botclient.DemandShot, 20)
				}
				evs = append(evs, dropped(wolfID, it))
			}
			s.feed(evs...)
			first := lootA
			if tt.wanted && onNewBrain(t) {
				first = shot
			}
			ids, at := lootClicks(t, s.played(8*time.Second))
			if len(ids) == 0 || ids[0] != first {
				t.Fatalf("clicked %x first, want %x", ids, first)
			}
			for i := 1; i < len(at); i++ {
				if d := at[i].Sub(at[i-1]); d < 3*time.Second {
					t.Errorf("click %d came %v after the one before, want 3 s", i, d)
				}
			}
			// The new brain counts the item among the wanted ones, with no counter of its own.
			want := uint64(0)
			if tt.wanted && onNewBrain(t) {
				want = 1
			}
			if got := reg.Collect(s.now).LootWanted["dropped"]; got != want {
				t.Errorf("loot_wanted_total dropped = %d, want %d", got, want)
			}
		})
	}
}
