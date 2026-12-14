package datapack

import (
	"fmt"
	"math"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
)

// LoadTeleports reads teleports.xml at path with the server's loader: every
// gatekeeper's destinations by NPC template id, in file order. The order is
// the server's: a destination's index in its list is the index of its
// "teleport <index>" link. PriceCount is the base price: the server halves
// an adena price in weekend core time and never raises it
// (travel.Teleport.CalculatedPrice).
//
// Bots keep positions and prices as the int32 the wire carries, so a number
// past it fails the load.
func LoadTeleports(path string, opts ...sharedxml.Option) (travel.TeleportTable, error) {
	table, err := sharedxml.LoadTeleports(path, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	for id, list := range table {
		for _, t := range list {
			if err := fitsInt32(t.X, t.Y, t.Z, t.PriceID, t.PriceCount); err != nil {
				return nil, fmt.Errorf("datapack: %s: npc %d: %w", path, id, err)
			}
		}
	}
	return table, nil
}

// LoadInstantTeleports reads instantTeleports.xml at path with the server's
// loader: the points each NPC template teleports its talker to with no list
// page, by template id, in file order (the Seven Signs dungeon gatekeepers
// take a talker to their first, server gatekeeper.Instant). A coordinate
// past int32 fails the load.
func LoadInstantTeleports(path string, opts ...sharedxml.Option) (travel.InstantTable, error) {
	table, err := sharedxml.LoadInstantTeleports(path, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	for id, list := range table {
		for _, l := range list {
			if err := fitsLocation(l); err != nil {
				return nil, fmt.Errorf("datapack: %s: npc %d: %w", path, id, err)
			}
		}
	}
	return table, nil
}

func fitsLocation(l location.Location) error { return fitsInt32(l.X, l.Y, l.Z) }

// fitsInt32 fails on the first of vs that an int32 would wrap.
func fitsInt32(vs ...int) error {
	for _, v := range vs {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return fmt.Errorf("%d is past int32", v)
		}
	}
	return nil
}
