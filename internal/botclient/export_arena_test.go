package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The seam of the specs of the arena trip (spec_arena_test.go).

// ArenaSpecZones gives m the arenas zones, which the arena trip visits.
func ArenaSpecZones(m *TravelMap, zones ...datapack.Zone) { m.zones.Arenas = zones }
