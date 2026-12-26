package botclient_test

import (
	"testing"
	"time"
)

func init() {
	registerSpecs(TestSpecGroundPileNearestFirst)
}

// Features: loot.
//
// A bot comes upon stacks of adena others left. Under a pile it clicks the
// oldest first, as ever. In a pile (#1391) the new brain clicks the nearest
// first, so that it is not walked from one end of the pile to the other; the
// present brain keeps the oldest. Whatever the order, no frame breaks a send
// limit (the suite checks every one).
func TestSpecGroundPileNearestFirst(t *testing.T) {
	// The first stack to come into sight is in reach of a click, the second
	// nearer.
	const oldest, nearest = lootA, lootA + 1
	for _, tt := range []struct {
		name   string
		stacks int32
		pile   bool
	}{
		{name: "a few stacks", stacks: 10},
		{name: "a pile", stacks: 60, pile: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, specConfig())
			s.enter(me(0, 20, 0))
			s.feed(seen(lies(oldest, adenaTemplate, 25)), seen(lies(nearest, adenaTemplate, 2)))
			for i := int32(2); i < tt.stacks; i++ {
				s.feed(seen(lies(lootA+i, adenaTemplate, 20)))
			}
			want := oldest
			if tt.pile && onNewBrain(t) {
				want = nearest
			}
			ids, _ := lootClicks(t, s.played(20*time.Second))
			if len(ids) == 0 || ids[0] != want {
				t.Fatalf("clicked %x first, want %x", ids, want)
			}
		})
	}
}
