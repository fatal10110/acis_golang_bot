package botclient

import (
	"iter"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// cutEpsilon is the float noise, in percent, a running sum of chances may
// carry past 100 before a drop counts as cut: 0.1 and 0.2 steps of a datapack
// category sum to 100.00000000000001 without any drop being cut.
const cutEpsilon = 1e-9

// dropChances yields each drop of cat with its chance in percent of the
// category's roll, as the server's roll gives it: SPOIL drops roll each on
// their own, so a spoil drop keeps its chance; any other kind makes one pick a
// roll over the running sum of the drops' chances in file order (item.
// DropCategory), so a drop past a sum of 100 never drops and the one that
// crosses it gets what is left. A category whose chances sum to 100 or less
// yields them untouched, bit for bit.
func dropChances(cat datapack.DropCategory) iter.Seq2[datapack.Drop, float64] {
	return func(yield func(datapack.Drop, float64) bool) {
		sum := 0.0
		for _, d := range cat.Drops {
			chance := d.Chance
			if cat.Kind != datapack.DropKindSpoil {
				if sum+chance > 100+cutEpsilon {
					chance = max(100-sum, 0)
				}
				sum += d.Chance
			}
			if !yield(d, chance) {
				return
			}
		}
	}
}
