package brain

import (
	"fmt"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// BenchmarkValuablesLoops is the two loops of the valuables over the bag of a
// bot that wears a shadow sword and carries a sword, two bows, supplies, loot
// and n treasures, the items the loops ask the shop's keep question about: the
// deposit fees the shop's reserve asks (Fees) and the ledger's units of each
// decision (Sync).
func BenchmarkValuablesLoops(b *testing.B) {
	for _, n := range []int{0, 1, 2, 4, 16} {
		br, _, v := passRig(b)
		br.cfg.Travel.Shadows()[junkSword2] = true
		bag := []botclient.Item{
			junkStack(1, 57, 50000), junkWorn(2, junkSword2, junkRHand), junkWorn(3, junkShirt, junkChest),
			junkStack(4, junkSword, 1), junkStack(5, junkBow, 1), junkStack(6, junkBow2, 1), junkStack(7, junkArrow, 500),
			junkStack(8, junkShot, 900), junkStack(9, junkPotion, 40), junkStack(10, junkEscape, 2),
		}
		for i := range junkBagPieces {
			bag = append(bag, junkStack(100+int32(i), junkLoot+int32(i), 3))
		}
		for i := range n {
			bag = append(bag, junkStack(200+int32(i), passTreasure+int32(i), 1))
		}
		br.world.Apply(botclient.ItemList{Items: bag}, t0)
		v.Sync(t0)
		if got, want := v.Fees(), int64(30*n); got != want || len(v.Held()) != n {
			b.Fatalf("%d treasures: fees %d and %d held, want %d and %d", n, got, len(v.Held()), want, n)
		}
		b.Run(fmt.Sprintf("Fees/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v.Fees()
			}
		})
		b.Run(fmt.Sprintf("Sync/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v.Sync(t0)
			}
		})
	}
}
