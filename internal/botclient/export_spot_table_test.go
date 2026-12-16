package botclient

// The spot table's seam: the kill values a hunter ranks spots by.

// SetKillValues puts the worth in adena of a kill of NPC templates on m, as
// the spot value (huntValues) reads it.
func SetKillValues(m *TravelMap, values map[int32]float64) { m.killValues = values }
