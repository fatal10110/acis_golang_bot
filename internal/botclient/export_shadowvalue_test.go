package botclient

import "github.com/fatal10110/acis_golang_bot/internal/charmodel"

// ShadowModelTravel is ShadowTravel with the character model's data: class 0
// and its skills and a reference monster of the rental band's level, so the
// bot's gear is valued by the model (valuer) as it is on the shipped datapack,
// not by StatWeights alone.
func ShadowModelTravel() *TravelMap {
	m := ShadowTravel()
	m.classes, m.skills = modelClasses, modelSkills
	m.refMobs = map[int]charmodel.Profile{shadowBand: modelTarget}
	return m
}
