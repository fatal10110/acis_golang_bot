package botclient

import "time"

// The seam of the specs of a customer sale's count (spec_sale_count_test.go).

// SetStackable makes template stack on m.
func SetStackable(m *TravelMap, template int32) {
	if m.stackable == nil {
		m.stackable = make(map[int32]bool)
	}
	m.stackable[template] = true
}

// StandReadyUnits is StandReady of a claimer that takes units of customer's
// posted sale: it reports the units the claim hands.
func (r *StoreRegistry) StandReadyUnits(customer, crafter, units int32, at Point, now time.Time) (int32, bool) {
	town, ok := r.Town(at)
	if !ok {
		return 0, false
	}
	for _, id := range r.postedHandovers(customer) {
		if n, ok := r.ClaimHandoverUnits(id, crafter, town, units, now); ok {
			return n, r.ReadyHandover(id, crafter, at, now)
		}
	}
	return 0, false
}
