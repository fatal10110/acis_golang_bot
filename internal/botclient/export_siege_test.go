package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The seam of the specs of the siege (spec_siege_test.go).

// SiegeSpecZones gives m the siege battlefields zones, each of the residence
// its ResidenceID names.
func SiegeSpecZones(m *TravelMap, zones ...datapack.Zone) { m.zones.Sieges = zones }
