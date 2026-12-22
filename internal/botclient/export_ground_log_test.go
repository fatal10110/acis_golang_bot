package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The seam of the ground-pile line's spec (spec_ground_log_test.go).

// The line's bounds, and the template its spec's travel map wears.
const (
	GroundLogOver  = groundLogOver
	GroundLogEvery = groundLogEvery
	GroundLogTop   = groundLogTop
	// GroundLogGear is a template the spec's travel map knows as wearable.
	GroundLogGear int32 = 9001
)

// AdenaTemplate is the adena item's template.
const AdenaTemplate = adenaID

// GroundLogTravel is game data whose only gear is template GroundLogGear.
func GroundLogTravel() *TravelMap {
	gear, _ := indexGear(map[int32]datapack.Item{
		GroundLogGear: {ID: GroundLogGear, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 100},
	}, nil)
	return &TravelMap{gear: gear}
}
